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

type canSignal struct {
	name           string
	start, size    int
	little, signed bool
	factor, offset float64
	unit           string
	mux            string
	muxValue       uint64
}
type canMessage struct {
	id      uint32
	name    string
	size    int
	signals []canSignal
	muxName string
}
type canFrame struct {
	id   uint32
	data []byte
}

var (
	boRE = regexp.MustCompile(`^BO_\s+(\d+)\s+([^\s:]+):\s+(\d+)`)
	sgRE = regexp.MustCompile(`^SG_\s+(\w+)(?:\s+(M|m[0-9]+))?\s*:\s*(\d+)\|(\d+)@(0|1)([+-])\s*\(([^,]+),([^)]*)\)\s*\[[^]]*\]\s*"([^"]*)"`)
)

func Schema() map[string]any {
	return map[string]any{"type": "object", "required": []any{"source_type", "dbc"}, "properties": map[string]any{
		"source_type":     map[string]any{"type": "string", "title": "报文来源", "enum": []any{"candump", "socketcan", "gateway"}, "default": "candump"},
		"candump_path":    map[string]any{"type": "string", "title": "candump 日志路径", "description": "source_type=candump 时读取的文本文件"},
		"gateway_addr":    map[string]any{"type": "string", "title": "SocketCAN 帧网关地址", "description": "gateway 模式的 TCP 地址，例如 sim-can-dbc:9100"},
		"interface":       map[string]any{"type": "string", "title": "SocketCAN 接口", "description": "source_type=socketcan 时使用，例如 can0"},
		"dbc":             map[string]any{"type": "string", "title": "DBC 内容", "description": "DBC 文本原文，含 BO_ 和 SG_ 定义"},
		"read_timeout_ms": map[string]any{"type": "integer", "title": "SocketCAN 单次读取超时毫秒", "default": 200, "minimum": 1, "maximum": 5000},
	}}
}

func Discover(ctx context.Context, cfg map[string]any) ([]Device, error) {
	db, err := parseDBC(value(cfg, "dbc"))
	if err != nil {
		return nil, err
	}
	frames, err := readFrames(ctx, cfg)
	if err != nil {
		return nil, err
	}
	seen := map[uint32]bool{}
	for _, f := range frames {
		if _, ok := db[f.id]; ok {
			seen[f.id] = true
		}
	}
	ids := make([]uint32, 0, len(seen))
	for id := range seen {
		ids = append(ids, id)
	}
	// Stable order independent of log order.
	for i := 0; i < len(ids); i++ {
		for j := i + 1; j < len(ids); j++ {
			if ids[j] < ids[i] {
				ids[i], ids[j] = ids[j], ids[i]
			}
		}
	}
	out := make([]Device, 0, len(ids))
	for _, id := range ids {
		m := db[id]
		out = append(out, Device{ID: fmt.Sprintf("0x%X", id), Name: m.name, Description: fmt.Sprintf("CAN ID 0x%X, %d byte DBC message", id, m.size)})
	}
	return out, nil
}

func Collect(ctx context.Context, cfg map[string]any) (map[string]map[string]any, error) {
	db, err := parseDBC(value(cfg, "dbc"))
	if err != nil {
		return nil, err
	}
	frames, err := readFrames(ctx, cfg)
	if err != nil {
		return nil, err
	}
	out := map[string]map[string]any{}
	for _, f := range frames {
		m, ok := db[f.id]
		if !ok {
			continue
		}
		if len(f.data) < m.size {
			continue
		}
		vals, e := decodeMessage(m, f.data)
		if e != nil {
			return nil, fmt.Errorf("decode CAN ID 0x%X: %w", f.id, e)
		}
		out[fmt.Sprintf("0x%X", f.id)] = vals
	}
	return out, nil
}

func parseDBC(text string) (map[uint32]*canMessage, error) {
	if strings.TrimSpace(text) == "" {
		return nil, errors.New("dbc is required")
	}
	messages := map[uint32]*canMessage{}
	var current *canMessage
	for n, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if m := boRE.FindStringSubmatch(line); m != nil {
			raw, e := strconv.ParseUint(m[1], 10, 32)
			if e != nil {
				return nil, fmt.Errorf("DBC line %d: invalid message id", n+1)
			}
			id := uint32(raw) & 0x1fffffff
			size, e := strconv.Atoi(m[3])
			if e != nil || size < 1 || size > 64 {
				return nil, fmt.Errorf("DBC line %d: message size must be 1..64", n+1)
			}
			current = &canMessage{id: id, name: m[2], size: size}
			if _, dup := messages[id]; dup {
				return nil, fmt.Errorf("DBC line %d: duplicate CAN id 0x%X", n+1, id)
			}
			messages[id] = current
			continue
		}
		if strings.HasPrefix(line, "SG_") {
			if current == nil {
				return nil, fmt.Errorf("DBC line %d: signal before message", n+1)
			}
			m := sgRE.FindStringSubmatch(line)
			if m == nil {
				return nil, fmt.Errorf("DBC line %d: unsupported SG_ syntax", n+1)
			}
			start, _ := strconv.Atoi(m[3])
			size, _ := strconv.Atoi(m[4])
			if size < 1 || size > 64 || start < 0 || start >= current.size*8 {
				return nil, fmt.Errorf("DBC line %d: signal bit range invalid", n+1)
			}
			factor, e := strconv.ParseFloat(strings.TrimSpace(m[7]), 64)
			if e != nil {
				return nil, fmt.Errorf("DBC line %d: invalid factor", n+1)
			}
			offset, e := strconv.ParseFloat(strings.TrimSpace(m[8]), 64)
			if e != nil {
				return nil, fmt.Errorf("DBC line %d: invalid offset", n+1)
			}
			mux := m[2]
			sig := canSignal{name: m[1], start: start, size: size, little: m[5] == "1", signed: m[6] == "-", factor: factor, offset: offset, unit: m[9], mux: mux}
			if strings.HasPrefix(mux, "m") {
				sig.muxValue, _ = strconv.ParseUint(mux[1:], 10, 64)
			}
			if mux == "M" {
				current.muxName = sig.name
			}
			current.signals = append(current.signals, sig)
		}
	}
	if len(messages) == 0 {
		return nil, errors.New("DBC contains no BO_ messages")
	}
	return messages, nil
}

func decodeMessage(m *canMessage, data []byte) (map[string]any, error) {
	out := map[string]any{}
	var selector uint64
	if m.muxName != "" {
		found := false
		for _, s := range m.signals {
			if s.name == m.muxName {
				v, e := extract(data, s)
				if e != nil {
					return nil, e
				}
				selector = v
				out[s.name] = physical(s, v)
				found = true
				break
			}
		}
		if !found {
			return nil, errors.New("multiplexer signal missing")
		}
	}
	for _, s := range m.signals {
		if s.mux == "M" {
			continue
		}
		if strings.HasPrefix(s.mux, "m") && selector != s.muxValue {
			continue
		}
		raw, e := extract(data, s)
		if e != nil {
			return nil, fmt.Errorf("signal %s: %w", s.name, e)
		}
		out[s.name] = physical(s, raw)
	}
	return out, nil
}
func physical(s canSignal, raw uint64) any {
	if s.factor == 1 && s.offset == 0 {
		if s.signed {
			if s.size < 64 && raw&(uint64(1)<<(s.size-1)) != 0 {
				raw |= ^uint64(0) << s.size
			}
			return int64(raw)
		}
		if raw <= uint64(^uint64(0)>>1) {
			return int64(raw)
		}
		return raw
	}
	var x float64
	if s.signed {
		if s.size < 64 && raw&(uint64(1)<<(s.size-1)) != 0 {
			raw |= ^uint64(0) << s.size
		}
		x = float64(int64(raw))
	} else {
		x = float64(raw)
	}
	x = x*s.factor + s.offset
	if x >= -9223372036854775808 && x < 9223372036854775808 && x == float64(int64(x)) {
		return int64(x)
	}
	return x
}
func extract(data []byte, s canSignal) (uint64, error) {
	if s.little {
		if s.start+s.size > len(data)*8 {
			return 0, errors.New("signal exceeds frame")
		}
		var v uint64
		for i := 0; i < s.size; i++ {
			p := s.start + i
			if data[p/8]&(1<<uint(p%8)) != 0 {
				v |= uint64(1) << uint(i)
			}
		}
		return v, nil
	}
	var v uint64
	p := s.start
	for i := 0; i < s.size; i++ {
		if p < 0 || p >= len(data)*8 {
			return 0, errors.New("signal exceeds frame")
		}
		if data[p/8]&(1<<uint(7-p%8)) != 0 {
			v |= uint64(1) << uint(s.size-1-i)
		}
		if p%8 == 0 {
			p += 15
		} else {
			p--
		}
	}
	return v, nil
}

func readFrames(ctx context.Context, cfg map[string]any) ([]canFrame, error) {
	switch value(cfg, "source_type") {
	case "candump":
		path := value(cfg, "candump_path")
		if path == "" {
			return nil, errors.New("candump_path is required for source_type=candump")
		}
		f, e := os.Open(path)
		if e != nil {
			return nil, fmt.Errorf("open candump: %w", e)
		}
		defer f.Close()
		out := []canFrame{}
		sc := bufio.NewScanner(f)
		sc.Buffer(make([]byte, 4096), 1024*1024)
		line := 0
		for sc.Scan() {
			line++
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			fr, ok, e := parseCandumpLine(sc.Text())
			if e != nil {
				return nil, fmt.Errorf("candump line %d: %w", line, e)
			}
			if ok {
				out = append(out, fr)
			}
		}
		if e := sc.Err(); e != nil {
			return nil, e
		}
		return out, nil
	case "socketcan":
		return readSocketCAN(ctx, value(cfg, "interface"), intValue(cfg["read_timeout_ms"], 200))
	case "gateway":
		return readGateway(ctx, value(cfg, "gateway_addr"))
	default:
		return nil, errors.New("source_type must be candump, socketcan, or gateway")
	}
}
func parseCandumpLine(line string) (canFrame, bool, error) {
	fields := strings.Fields(strings.TrimSpace(line))
	if len(fields) == 0 || strings.HasPrefix(fields[0], "#") {
		return canFrame{}, false, nil
	}
	for i, token := range fields {
		if k := strings.Index(token, "#"); k >= 0 {
			id, e := strconv.ParseUint(token[:k], 16, 32)
			if e != nil {
				return canFrame{}, false, e
			}
			hex := token[k+1:]
			if strings.HasPrefix(hex, "#") {
				hex = token[k+2:]
			}
			if len(hex)%2 != 0 {
				return canFrame{}, false, errors.New("odd payload hex length")
			}
			b, e := hexDecode(hex)
			return canFrame{uint32(id) & 0x1fffffff, b}, e == nil, e
		}
		if i+1 < len(fields) && strings.HasPrefix(fields[i+1], "[") && strings.HasSuffix(fields[i+1], "]") {
			id, e := strconv.ParseUint(strings.TrimSuffix(token, ":"), 16, 32)
			if e != nil {
				continue
			}
			n, e := strconv.Atoi(strings.Trim(fields[i+1], "[]"))
			if e != nil || n < 0 || n > 64 {
				return canFrame{}, false, errors.New("invalid candump payload length")
			}
			if len(fields) < i+2+n {
				return canFrame{}, false, errors.New("short candump payload")
			}
			data := make([]byte, n)
			for j := 0; j < n; j++ {
				x, e := strconv.ParseUint(fields[i+2+j], 16, 8)
				if e != nil {
					return canFrame{}, false, e
				}
				data[j] = byte(x)
			}
			return canFrame{uint32(id) & 0x1fffffff, data}, true, nil
		}
	}
	return canFrame{}, false, fmt.Errorf("unrecognized candump line")
}

func hexDecode(s string) ([]byte, error) {
	b := make([]byte, len(s)/2)
	for i := range b {
		x, e := strconv.ParseUint(s[i*2:i*2+2], 16, 8)
		if e != nil {
			return nil, e
		}
		b[i] = byte(x)
	}
	return b, nil
}
func intValue(v any, d int) int {
	switch n := v.(type) {
	case int:
		return n
	case int64:
		return int(n)
	case float64:
		return int(n)
	}
	return d
}

// readGateway reads Linux classic CAN struct can_frame records (16 bytes) from an active TCP connection.
func readGateway(ctx context.Context, addr string) ([]canFrame, error) {
	if addr == "" {
		return nil, errors.New("gateway_addr is required for source_type=gateway")
	}
	conn, err := (&net.Dialer{Timeout: 750 * time.Millisecond}).DialContext(ctx, "tcp", addr)
	if err != nil {
		return nil, fmt.Errorf("connect CAN frame gateway: %w", err)
	}
	defer conn.Close()
	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
	}
	out := []canFrame{}
	rec := make([]byte, 16)
	for {
		_, err := io.ReadFull(conn, rec)
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("read CAN frame gateway record: %w", err)
		}
		dlc := int(rec[4])
		if dlc > 8 {
			return nil, fmt.Errorf("invalid classic CAN DLC %d", dlc)
		}
		id := uint32(rec[0]) | uint32(rec[1])<<8 | uint32(rec[2])<<16 | uint32(rec[3])<<24
		out = append(out, canFrame{id: id & 0x1fffffff, data: append([]byte(nil), rec[8:8+dlc]...)})
	}
	return out, nil
}
