package main

import (
	"context"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"time"
)

// FX Computer Link protocol, control procedure format 1. A TCP/serial server
// must transparently forward bytes to an FX serial port configured for this
// protocol. The connector itself never opens or configures a local serial port.
type registerPoint struct {
	Name  string
	Start int
	Count int
}

type fxConfig struct {
	Host        string
	Port        int
	Station     int
	Checksum    bool
	Timeout     time.Duration
	MessageWait int
	Points      []registerPoint
}

func Schema() map[string]any {
	return map[string]any{
		"type": "object", "title": "三菱 FX 串口透传 TCP 接入点",
		"required": []any{"host", "port", "station", "registers"},
		"properties": map[string]any{
			"host":         map[string]any{"type": "string", "title": "串口透传 TCP 地址", "description": "串口服务器或网关的 TCP 地址"},
			"port":         map[string]any{"type": "integer", "title": "TCP 端口", "minimum": 1, "maximum": 65535, "default": 4001},
			"station":      map[string]any{"type": "integer", "title": "FX 站号", "minimum": 0, "maximum": 15, "default": 0},
			"checksum":     map[string]any{"type": "boolean", "title": "启用和校验", "default": false, "description": "需与 PLC D8120/通信参数中的和校验设置一致"},
			"timeout_ms":   map[string]any{"type": "integer", "title": "请求超时（毫秒）", "minimum": 100, "maximum": 30000, "default": 3000},
			"message_wait": map[string]any{"type": "integer", "title": "报文等待时间（10 毫秒单位）", "minimum": 0, "maximum": 15, "default": 0},
			"registers": map[string]any{"type": "array", "title": "D 寄存器读取项", "minItems": 1, "items": map[string]any{"type": "object", "required": []any{"name", "address"}, "properties": map[string]any{
				"name":    map[string]any{"type": "string", "title": "遥测字段名"},
				"address": map[string]any{"type": "integer", "title": "D 寄存器起始地址", "minimum": 0, "maximum": 7999},
				"count":   map[string]any{"type": "integer", "title": "连续寄存器数量", "minimum": 1, "maximum": 64, "default": 1},
			}}},
			"source_id": map[string]any{"type": "string", "title": "接入点唯一编号（不同来源请填不同值，绑定后保持固定）"},
		},
	}
}

func parseConfig(cfg map[string]any) (fxConfig, error) {
	var out fxConfig
	out.Host = value(cfg, "host")
	if out.Host == "" {
		return out, fmt.Errorf("host is required")
	}
	var err error
	if out.Port, err = integer(cfg["port"], 4001); err != nil || out.Port < 1 || out.Port > 65535 {
		return out, fmt.Errorf("port must be an integer from 1 to 65535")
	}
	if out.Station, err = integer(cfg["station"], 0); err != nil || out.Station < 0 || out.Station > 15 {
		return out, fmt.Errorf("station must be an integer from 0 to 15")
	}
	out.Checksum, _ = cfg["checksum"].(bool)
	ms, err := integer(cfg["timeout_ms"], 3000)
	if err != nil || ms < 100 || ms > 30000 {
		return out, fmt.Errorf("timeout_ms must be an integer from 100 to 30000")
	}
	out.Timeout = time.Duration(ms) * time.Millisecond
	if out.MessageWait, err = integer(cfg["message_wait"], 0); err != nil || out.MessageWait < 0 || out.MessageWait > 15 {
		return out, fmt.Errorf("message_wait must be an integer from 0 to 15")
	}
	items, ok := cfg["registers"].([]any)
	if !ok || len(items) == 0 {
		return out, fmt.Errorf("registers must contain at least one D register item")
	}
	seen := make(map[string]bool)
	for i, raw := range items {
		m, ok := raw.(map[string]any)
		if !ok {
			return out, fmt.Errorf("registers[%d] must be an object", i)
		}
		p := registerPoint{Name: value(m, "name")}
		if p.Name == "" || seen[p.Name] {
			return out, fmt.Errorf("registers[%d] name must be non-empty and unique", i)
		}
		seen[p.Name] = true
		if p.Start, err = integer(m["address"], -1); err != nil || p.Start < 0 || p.Start > 7999 {
			return out, fmt.Errorf("registers[%d] address must be from 0 to 7999", i)
		}
		if p.Count, err = integer(m["count"], 1); err != nil || p.Count < 1 || p.Count > 64 || p.Start+p.Count-1 > 7999 {
			return out, fmt.Errorf("registers[%d] count/range exceeds supported D0-D7999 range", i)
		}
		out.Points = append(out.Points, p)
	}
	return out, nil
}

func integer(v any, fallback int) (int, error) {
	if v == nil {
		return fallback, nil
	}
	switch n := v.(type) {
	case int:
		return n, nil
	case int64:
		return int(n), nil
	case float64:
		if n == float64(int(n)) {
			return int(n), nil
		}
	case jsonNumber:
		return strconv.Atoi(string(n))
	}
	return 0, fmt.Errorf("not an integer")
}

// jsonNumber is kept local so test callers may pass json.Number without making
// JSON decoding part of the driver API.
type jsonNumber string

func Discover(ctx context.Context, cfg map[string]any) ([]Device, error) {
	c, err := parseConfig(cfg)
	if err != nil {
		return nil, err
	}
	// Discovery validates the live PLC path by reading configured points.
	if _, err := readConfigured(ctx, c); err != nil {
		return nil, err
	}
	id := fmt.Sprintf("fx-%s-%02d", value(cfg, "source_id"), c.Station)
	if value(cfg, "source_id") == "" {
		id = fmt.Sprintf("fx-%s-%02d", c.Host, c.Station)
	}
	return []Device{{ID: id, Name: fmt.Sprintf("Mitsubishi FX station %d", c.Station), Description: "FX Computer Link over transparent serial TCP"}}, nil
}

func Collect(ctx context.Context, cfg map[string]any) (map[string]map[string]any, error) {
	c, err := parseConfig(cfg)
	if err != nil {
		return nil, err
	}
	data, err := readConfigured(ctx, c)
	if err != nil {
		return nil, err
	}
	id := fmt.Sprintf("fx-%s-%02d", value(cfg, "source_id"), c.Station)
	if value(cfg, "source_id") == "" {
		id = fmt.Sprintf("fx-%s-%02d", c.Host, c.Station)
	}
	return map[string]map[string]any{id: data}, nil
}

func readConfigured(ctx context.Context, c fxConfig) (map[string]any, error) {
	result := make(map[string]any, len(c.Points))
	for _, p := range c.Points {
		values, err := readWords(ctx, c, p.Start, p.Count)
		if err != nil {
			return nil, fmt.Errorf("read %s (D%d, %d words): %w", p.Name, p.Start, p.Count, err)
		}
		if p.Count == 1 {
			result[p.Name] = values[0]
		} else {
			result[p.Name] = values
		}
	}
	return result, nil
}

func readWords(ctx context.Context, c fxConfig, start, count int) ([]uint16, error) {
	addr, err := net.ResolveTCPAddr("tcp", net.JoinHostPort(c.Host, strconv.Itoa(c.Port)))
	if err != nil {
		return nil, fmt.Errorf("resolve TCP endpoint: %w", err)
	}
	d := net.Dialer{Timeout: c.Timeout}
	conn, err := d.DialContext(ctx, "tcp", addr.String())
	if err != nil {
		return nil, fmt.Errorf("connect TCP serial bridge: %w", err)
	}
	defer conn.Close()
	deadline := time.Now().Add(c.Timeout)
	if ctxDeadline, ok := ctx.Deadline(); ok && ctxDeadline.Before(deadline) {
		deadline = ctxDeadline
	}
	_ = conn.SetDeadline(deadline)
	request := buildWRRequest(c.Station, c.MessageWait, start, count, c.Checksum)
	if _, err = conn.Write(request); err != nil {
		return nil, fmt.Errorf("write WR request: %w", err)
	}
	ack := make([]byte, 5)
	if _, err = io.ReadFull(conn, ack); err != nil {
		return nil, fmt.Errorf("read WR acknowledgment: %w", err)
	}
	wantACK := []byte{0x06, toHexByte(c.Station >> 4), toHexByte(c.Station), 'F', 'F'}
	if string(ack) != string(wantACK) {
		if len(ack) > 0 && ack[0] == 0x15 {
			return nil, fmt.Errorf("PLC NAK: %q", ack)
		}
		return nil, fmt.Errorf("invalid WR acknowledgment %q", ack)
	}
	// Format 1 read sequence returns a fixed ACK followed by STX...ETX data.
	var head [5]byte
	if _, err = io.ReadFull(conn, head[:]); err != nil {
		return nil, fmt.Errorf("read data frame header: %w", err)
	}
	if head[0] != 0x02 || head[1] != wantACK[1] || head[2] != wantACK[2] || string(head[3:5]) != "FF" {
		return nil, fmt.Errorf("invalid data frame header %q", head)
	}
	data := make([]byte, count*4+1)
	if _, err = io.ReadFull(conn, data); err != nil {
		return nil, fmt.Errorf("read data frame: %w", err)
	}
	if data[len(data)-1] != 0x03 {
		return nil, fmt.Errorf("expected ETX after %d data bytes", count*4)
	}
	if c.Checksum {
		var sum [2]byte
		if _, err = io.ReadFull(conn, sum[:]); err != nil {
			return nil, fmt.Errorf("read response checksum: %w", err)
		}
		frame := append(append([]byte{}, head[:]...), data...)
		if !validChecksum(frame[1:], sum[:]) {
			return nil, fmt.Errorf("response checksum mismatch")
		}
	}
	values := make([]uint16, count)
	for i := range values {
		v, parseErr := strconv.ParseUint(string(data[i*4:i*4+4]), 16, 16)
		if parseErr != nil {
			return nil, fmt.Errorf("invalid hexadecimal word at index %d: %q", i, data[i*4:i*4+4])
		}
		values[i] = uint16(v)
	}
	return values, nil
}

func buildWRRequest(station, messageWait, start, count int, checksum bool) []byte {
	body := fmt.Sprintf("%02XFFWR%X D%04d%02X", station, messageWait, start, count)
	body = strings.ReplaceAll(body, " ", "")
	frame := append([]byte{0x05}, []byte(body)...)
	if checksum {
		frame = append(frame, checksumCode([]byte(body))...)
	}
	return frame
}

func checksumCode(data []byte) []byte {
	sum := 0
	for _, b := range data {
		sum += int(b)
	}
	return []byte(fmt.Sprintf("%02X", sum&0xff))
}
func validChecksum(data, got []byte) bool {
	return strings.EqualFold(string(checksumCode(data)), string(got))
}
func toHexByte(n int) byte {
	if n < 10 {
		return byte('0' + n)
	}
	return byte('A' + n - 10)
}
