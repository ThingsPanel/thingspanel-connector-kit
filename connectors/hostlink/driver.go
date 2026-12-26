package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"
)

// A Host Link adapter is a serial server that transparently forwards bytes to
// the PLC. One configured access point can expose multiple named DM ranges.
type dmPoint struct {
	ID      string
	Name    string
	Address int
	Words   int
}

func Schema() map[string]any {
	return map[string]any{"type": "object", "required": []string{"host", "port", "points"}, "properties": map[string]any{
		"source_id":  map[string]any{"type": "string", "title": "接入点唯一编号（运行层加入）"},
		"host":       map[string]any{"type": "string", "title": "串口服务器 TCP 地址"},
		"port":       map[string]any{"type": "integer", "minimum": 1, "maximum": 65535, "title": "TCP 端口"},
		"unit":       map[string]any{"type": "integer", "minimum": 0, "maximum": 99, "default": 0, "title": "Host Link 单元号"},
		"timeout_ms": map[string]any{"type": "integer", "minimum": 100, "maximum": 60000, "default": 3000, "title": "单次读超时（毫秒）"},
		"points": map[string]any{"type": "array", "minItems": 1, "items": map[string]any{"type": "object", "required": []string{"id", "name", "address"}, "properties": map[string]any{
			"id": map[string]any{"type": "string", "title": "稳定点位 ID"}, "name": map[string]any{"type": "string", "title": "遥测字段名"}, "address": map[string]any{"type": "integer", "minimum": 0, "maximum": 9999, "title": "DM 起始地址"}, "words": map[string]any{"type": "integer", "minimum": 1, "maximum": 30, "default": 1, "title": "连续字数"},
		}}},
	}}
}

func readConfig(cfg map[string]any) (string, int, int, time.Duration, []dmPoint, error) {
	host := value(cfg, "host")
	port, ok := integer(cfg["port"])
	if host == "" || !ok || port < 1 || port > 65535 {
		return "", 0, 0, 0, nil, errors.New("host and TCP port (1..65535) are required")
	}
	unit := 0
	if v, exists := cfg["unit"]; exists {
		n, valid := integer(v)
		if !valid || n < 0 || n > 99 {
			return "", 0, 0, 0, nil, errors.New("unit must be 0..99")
		}
		unit = n
	}
	timeout := 3000
	if v, exists := cfg["timeout_ms"]; exists {
		n, valid := integer(v)
		if !valid || n < 100 || n > 60000 {
			return "", 0, 0, 0, nil, errors.New("timeout_ms must be 100..60000")
		}
		timeout = n
	}
	arr, ok := cfg["points"].([]any)
	if !ok || len(arr) == 0 {
		return "", 0, 0, 0, nil, errors.New("points must be a non-empty array")
	}
	points := make([]dmPoint, 0, len(arr))
	seenID, seenName := map[string]bool{}, map[string]bool{}
	for i, raw := range arr {
		m, ok := raw.(map[string]any)
		if !ok {
			return "", 0, 0, 0, nil, fmt.Errorf("points[%d] must be an object", i)
		}
		p := dmPoint{ID: value(m, "id"), Name: value(m, "name"), Words: 1}
		p.Address, ok = integer(m["address"])
		if p.ID == "" || p.Name == "" || !ok || p.Address < 0 || p.Address > 9999 {
			return "", 0, 0, 0, nil, fmt.Errorf("points[%d] requires id, name, and address 0..9999", i)
		}
		if v, exists := m["words"]; exists {
			p.Words, ok = integer(v)
			if !ok || p.Words < 1 || p.Words > 30 {
				return "", 0, 0, 0, nil, fmt.Errorf("points[%d].words must be 1..30", i)
			}
		}
		if p.Address+p.Words > 10000 {
			return "", 0, 0, 0, nil, fmt.Errorf("points[%d] exceeds DM address 9999", i)
		}
		if seenID[p.ID] || seenName[p.Name] {
			return "", 0, 0, 0, nil, fmt.Errorf("point IDs and names must be unique (points[%d])", i)
		}
		seenID[p.ID], seenName[p.Name] = true, true
		points = append(points, p)
	}
	return host, port, unit, time.Duration(timeout) * time.Millisecond, points, nil
}

func integer(v any) (int, bool) {
	switch n := v.(type) {
	case int:
		return n, true
	case int32:
		return int(n), true
	case int64:
		return int(n), true
	case float64:
		if n == float64(int(n)) {
			return int(n), true
		}
	case jsonNumber:
		i, e := strconv.Atoi(string(n))
		return i, e == nil
	}
	return 0, false
}

// json.Number is accepted without making runtime configuration depend on a
// particular JSON decoder representation.
type jsonNumber string

func Discover(ctx context.Context, cfg map[string]any) ([]Device, error) {
	_, _, _, _, points, err := readConfig(cfg)
	if err != nil {
		return nil, err
	}
	devices := make([]Device, 0, len(points))
	for _, p := range points {
		devices = append(devices, Device{ID: p.ID, Name: p.Name, Description: fmt.Sprintf("Omron Host Link DM%04d-%04d (%d word)", p.Address, p.Address+p.Words-1, p.Words)})
	}
	return devices, nil
}

func Collect(ctx context.Context, cfg map[string]any) (map[string]map[string]any, error) {
	host, port, unit, timeout, points, err := readConfig(cfg)
	if err != nil {
		return nil, err
	}
	dialer := net.Dialer{Timeout: timeout}
	conn, err := dialer.DialContext(ctx, "tcp", net.JoinHostPort(host, strconv.Itoa(port)))
	if err != nil {
		return nil, fmt.Errorf("connect serial server: %w", err)
	}
	defer conn.Close()
	out := make(map[string]map[string]any, len(points))
	for _, p := range points {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		deadline := time.Now().Add(timeout)
		if d, ok := ctx.Deadline(); ok && d.Before(deadline) {
			deadline = d
		}
		_ = conn.SetDeadline(deadline)
		frame, err := readDM(ctx, conn, unit, p.Address, p.Words)
		if err != nil {
			return nil, fmt.Errorf("read %s (DM%04d): %w", p.ID, p.Address, err)
		}
		data := map[string]any{}
		for i, word := range frame {
			data[fmt.Sprintf("dm%04d", p.Address+i)] = word
		}
		out[p.ID] = data
	}
	return out, nil
}

func readDM(ctx context.Context, conn net.Conn, unit, address, words int) ([]uint16, error) {
	cmd := fmt.Sprintf("@%02dRD%04d%04d", unit, address, words)
	frame := append([]byte(cmd), []byte(fmt.Sprintf("%02X*\r", fcs([]byte(cmd))))...)
	if _, err := conn.Write(frame); err != nil {
		return nil, fmt.Errorf("write command: %w", err)
	}
	reader := bufio.NewReader(conn)
	response, err := reader.ReadString('\r')
	if err != nil {
		return nil, fmt.Errorf("read response: %w", err)
	}
	return parseDMResponse(strings.TrimSuffix(response, "\r"), unit, words)
}

func fcs(data []byte) byte {
	var x byte
	for _, b := range data {
		x ^= b
	}
	return x
}

func parseDMResponse(s string, unit, words int) ([]uint16, error) {
	if len(s) < 11 || s[0] != '@' || s[len(s)-1] != '*' {
		return nil, errors.New("malformed Host Link response framing")
	}
	if s[1:3] != fmt.Sprintf("%02d", unit) || s[3:5] != "RD" {
		return nil, errors.New("response unit or command does not match request")
	}
	if fcs([]byte(s[:len(s)-3])) != mustHexByte(s[len(s)-3:len(s)-1]) {
		return nil, errors.New("response FCS mismatch")
	}
	if s[5:7] != "00" {
		return nil, fmt.Errorf("PLC returned response code %s", s[5:7])
	}
	data := s[7 : len(s)-3]
	if len(data) != words*4 {
		return nil, fmt.Errorf("response has %d data characters, expected %d", len(data), words*4)
	}
	result := make([]uint16, words)
	for i := range result {
		n, err := strconv.ParseUint(data[i*4:i*4+4], 16, 16)
		if err != nil {
			return nil, fmt.Errorf("invalid word %d: %w", i, err)
		}
		result[i] = uint16(n)
	}
	return result, nil
}

func mustHexByte(s string) byte {
	n, err := strconv.ParseUint(s, 16, 8)
	if err != nil {
		return 0xff
	}
	return byte(n)
}
