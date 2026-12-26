package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	defaultReadWindow = 2 * time.Second
	maxCandumpLine    = 4096
)

var candumpFrame = regexp.MustCompile(`(?i)(?:^|\s)([0-9a-f]{3}|[0-9a-f]{8})#([^\s]*)`)

// Schema describes a candump log file or a TCP stream carrying `candump -L` output.
func Schema() map[string]any {
	return map[string]any{
		"type":     "object",
		"title":    "SAE J1939 接入点",
		"required": []any{"source_type"},
		"properties": map[string]any{
			"source_type":    map[string]any{"type": "string", "title": "数据来源", "enum": []any{"candump_file", "candump_tcp"}, "default": "candump_file"},
			"file_path":      map[string]any{"type": "string", "title": "candump 日志路径", "description": "can-utils candump -L 生成的文本文件。source_type=candump_file 时必填。"},
			"tcp_address":    map[string]any{"type": "string", "title": "candump TCP 地址", "description": "实时 TCP 流地址，例如 192.0.2.10:29536。服务端应持续输出 candump -L 文本。"},
			"read_window_ms": map[string]any{"type": "integer", "title": "实时读取窗口（毫秒）", "minimum": 100, "maximum": 30000, "default": int(defaultReadWindow / time.Millisecond)},
		},
	}
}

// Discover identifies ECUs by the source address in a standard 29-bit J1939 identifier.
func Discover(ctx context.Context, cfg map[string]any) ([]Device, error) {
	frames, err := readFrames(ctx, cfg)
	if err != nil {
		return nil, err
	}
	seen := make(map[uint8]bool)
	for _, f := range frames {
		if supportedPGN(f.PGN) {
			seen[f.SourceAddress] = true
		}
	}
	devices := make([]Device, 0, len(seen))
	for sa := 0; sa < 256; sa++ {
		if seen[uint8(sa)] {
			id := fmt.Sprintf("sa-%02x", sa)
			devices = append(devices, Device{ID: id, Name: fmt.Sprintf("J1939 ECU %02X", sa), Description: fmt.Sprintf("SAE J1939 ECU，源地址 0x%02X", sa)})
		}
	}
	return devices, nil
}

// Collect decodes the supported standard SPNs and returns the latest observed value per ECU.
func Collect(ctx context.Context, cfg map[string]any) (map[string]map[string]any, error) {
	frames, err := readFrames(ctx, cfg)
	if err != nil {
		return nil, err
	}
	readings := make(map[string]map[string]any)
	for _, f := range frames {
		id := fmt.Sprintf("sa-%02x", f.SourceAddress)
		var name string
		var value float64
		var valid bool
		switch f.PGN {
		case 61444: // EEC1, SPN 190: bytes 4-5, 0.125 rpm/bit
			if len(f.Data) >= 5 {
				raw := uint16(f.Data[3]) | uint16(f.Data[4])<<8
				if raw <= 0xFAFF {
					name, value, valid = "engine_speed_rpm", float64(raw)*0.125, true
				}
			}
		case 65262: // ET1, SPN 110: byte 1, 1 deg C/bit, -40 deg C offset
			if len(f.Data) >= 1 && f.Data[0] <= 0xFA {
				name, value, valid = "engine_coolant_temperature_c", float64(f.Data[0])-40, true
			}
		case 65263: // EFL/P1, SPN 100: byte 4, 4 kPa/bit
			if len(f.Data) >= 4 && f.Data[3] <= 0xFA {
				name, value, valid = "engine_oil_pressure_kpa", float64(f.Data[3])*4, true
			}
		case 65265: // CCVS1, SPN 84: bytes 2-3, 1/256 km/h per bit
			if len(f.Data) >= 3 {
				raw := uint16(f.Data[1]) | uint16(f.Data[2])<<8
				if raw <= 0xFAFF {
					name, value, valid = "wheel_based_vehicle_speed_kph", float64(raw)/256, true
				}
			}
		}
		if valid {
			if readings[id] == nil {
				readings[id] = make(map[string]any)
			}
			readings[id][name] = value
		}
	}
	return readings, nil
}

type j1939Frame struct {
	PGN           uint32
	SourceAddress uint8
	Data          []byte
}

func parseCandumpLine(line string) (j1939Frame, bool, error) {
	m := candumpFrame.FindStringSubmatch(line)
	if m == nil {
		return j1939Frame{}, false, nil
	}
	canID, err := strconv.ParseUint(m[1], 16, 32)
	if err != nil {
		return j1939Frame{}, false, fmt.Errorf("invalid CAN identifier: %w", err)
	}
	// A standard J1939 data frame uses the extended 29-bit CAN identifier.
	if len(m[1]) != 8 || canID > 0x1FFFFFFF {
		return j1939Frame{}, false, nil
	}
	if len(m[2])%2 != 0 || len(m[2]) > 16 {
		return j1939Frame{}, false, fmt.Errorf("invalid J1939 payload length")
	}
	data := make([]byte, len(m[2])/2)
	for i := range data {
		v, err := strconv.ParseUint(m[2][2*i:2*i+2], 16, 8)
		if err != nil {
			return j1939Frame{}, false, fmt.Errorf("invalid CAN payload: %w", err)
		}
		data[i] = byte(v)
	}
	pf := uint8(canID >> 16)
	ps := uint8(canID >> 8)
	rdp := uint32((canID >> 24) & 3)
	pgn := rdp<<16 | uint32(pf)<<8
	if pf >= 240 { // PDU2: PS is the group extension and part of the PGN.
		pgn |= uint32(ps)
	}
	return j1939Frame{PGN: pgn, SourceAddress: uint8(canID), Data: data}, true, nil
}

func supportedPGN(pgn uint32) bool {
	switch pgn {
	case 61444, 65262, 65263, 65265:
		return true
	default:
		return false
	}
}

func readFrames(ctx context.Context, cfg map[string]any) ([]j1939Frame, error) {
	switch strings.TrimSpace(configString(cfg, "source_type")) {
	case "candump_file":
		path := strings.TrimSpace(configString(cfg, "file_path"))
		if path == "" {
			return nil, errors.New("file_path is required when source_type is candump_file")
		}
		f, err := os.Open(path)
		if err != nil {
			return nil, fmt.Errorf("open candump log: %w", err)
		}
		defer f.Close()
		return parseCandump(f)
	case "candump_tcp":
		addr := strings.TrimSpace(configString(cfg, "tcp_address"))
		if addr == "" {
			return nil, errors.New("tcp_address is required when source_type is candump_tcp")
		}
		window := readWindow(cfg)
		dialer := net.Dialer{Timeout: window}
		conn, err := dialer.DialContext(ctx, "tcp", addr)
		if err != nil {
			return nil, fmt.Errorf("connect to candump TCP stream: %w", err)
		}
		defer conn.Close()
		deadline := time.Now().Add(window)
		if d, ok := ctx.Deadline(); ok && d.Before(deadline) {
			deadline = d
		}
		_ = conn.SetReadDeadline(deadline)
		return parseCandump(conn)
	default:
		return nil, errors.New("source_type must be candump_file or candump_tcp")
	}
}

func parseCandump(r io.Reader) ([]j1939Frame, error) {
	s := bufio.NewScanner(r)
	s.Buffer(make([]byte, 1024), maxCandumpLine)
	frames := make([]j1939Frame, 0)
	for s.Scan() {
		f, ok, err := parseCandumpLine(s.Text())
		if err != nil {
			return nil, err
		}
		if ok {
			frames = append(frames, f)
		}
	}
	if err := s.Err(); err != nil {
		if ne, ok := err.(net.Error); ok && ne.Timeout() {
			return frames, nil
		}
		return nil, fmt.Errorf("read candump stream: %w", err)
	}
	return frames, nil
}

func configString(cfg map[string]any, key string) string {
	s, _ := cfg[key].(string)
	return s
}

func readWindow(cfg map[string]any) time.Duration {
	var ms int64
	switch v := cfg["read_window_ms"].(type) {
	case int:
		ms = int64(v)
	case int64:
		ms = v
	case float64:
		ms = int64(v)
	}
	if ms < 100 || ms > 30000 {
		return defaultReadWindow
	}
	return time.Duration(ms) * time.Millisecond
}
