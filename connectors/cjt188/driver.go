package main

import (
	"context"
	"encoding/hex"
	"fmt"
	"net"
	"sort"
	"strings"
	"time"
)

const readMeterDataDI0, readMeterDataDI1 = 0x90, 0x1f

type meterSpec struct{ address, name string }

// Schema describes a raw TCP serial-to-network bridge and the CJ/T 188 wire-order addresses to poll.
func Schema() map[string]any {
	return map[string]any{"type": "object", "required": []string{"source_id", "tcp_address", "meters"}, "properties": map[string]any{
		"source_id":   map[string]any{"type": "string", "title": "接入点唯一编号"},
		"tcp_address": map[string]any{"type": "string", "title": "串口透传 TCP 地址", "description": "例如 192.168.1.20:4001"},
		"timeout_ms":  map[string]any{"type": "integer", "default": 1500, "minimum": 100, "maximum": 10000},
		"meters": map[string]any{"type": "array", "title": "水表", "items": map[string]any{"type": "object", "required": []string{"address"}, "properties": map[string]any{
			"address": map[string]any{"type": "string", "title": "CJ/T 188 地址", "description": "14位十六进制，按报文A0到A6字节顺序填写"},
			"name":    map[string]any{"type": "string", "title": "名称"},
		}}},
	}}
}

// Discover actively sends CJ/T 188 read-data commands and only returns meters that answer valid frames.
func Discover(ctx context.Context, cfg map[string]any) ([]Device, error) {
	addr, specs, timeout, err := parseConfig(cfg)
	if err != nil {
		return nil, err
	}
	out := make([]Device, 0, len(specs))
	for _, m := range specs {
		reading, err := readMeter(ctx, addr, m.address, timeout)
		if err != nil {
			continue
		}
		name := m.name
		if name == "" {
			name = "水表 " + strings.ToUpper(m.address)
		}
		out = append(out, Device{ID: strings.ToUpper(m.address), Name: name, Description: fmt.Sprintf("CJ/T 188 水表，当前累计量 %.2f %s", reading.current, reading.unit)})
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no configured CJ/T 188 meter returned a valid 0x901F response")
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

// Collect polls configured meters and returns readings keyed by the same stable wire-order address used by Discover.
func Collect(ctx context.Context, cfg map[string]any) (map[string]map[string]any, error) {
	addr, specs, timeout, err := parseConfig(cfg)
	if err != nil {
		return nil, err
	}
	out := make(map[string]map[string]any, len(specs))
	var errs []string
	for _, m := range specs {
		r, e := readMeter(ctx, addr, m.address, timeout)
		if e != nil {
			errs = append(errs, m.address+": "+e.Error())
			continue
		}
		out[strings.ToUpper(m.address)] = map[string]any{"total_volume": r.current, "unit": r.unit, "cjt188_meter_type": "0x10", "cjt188_address": strings.ToUpper(m.address), "data_identifier": "0x901F"}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("all CJ/T 188 reads failed: %s", strings.Join(errs, "; "))
	}
	return out, nil
}

type meterReading struct {
	current float64
	unit    string
}

func parseConfig(cfg map[string]any) (string, []meterSpec, time.Duration, error) {
	addr, _ := cfg["tcp_address"].(string)
	addr = strings.TrimSpace(addr)
	if _, _, e := net.SplitHostPort(addr); e != nil {
		return "", nil, 0, fmt.Errorf("tcp_address must be host:port: %w", e)
	}
	raw, ok := cfg["meters"].([]any)
	if !ok {
		return "", nil, 0, fmt.Errorf("meters must be an array")
	}
	seen := map[string]bool{}
	specs := make([]meterSpec, 0, len(raw))
	for i, v := range raw {
		m, ok := v.(map[string]any)
		if !ok {
			return "", nil, 0, fmt.Errorf("meters[%d] must be an object", i)
		}
		a, _ := m["address"].(string)
		a = strings.ToUpper(strings.TrimSpace(a))
		b, e := hex.DecodeString(a)
		if e != nil || len(b) != 7 {
			return "", nil, 0, fmt.Errorf("meters[%d].address must be exactly 14 hexadecimal digits in A0-A6 wire order", i)
		}
		if seen[a] {
			return "", nil, 0, fmt.Errorf("duplicate meter address %s", a)
		}
		seen[a] = true
		name, _ := m["name"].(string)
		specs = append(specs, meterSpec{a, strings.TrimSpace(name)})
	}
	if len(specs) == 0 {
		return "", nil, 0, fmt.Errorf("meters must contain at least one meter")
	}
	timeout := 1500 * time.Millisecond
	if n, ok := cfg["timeout_ms"].(float64); ok && n >= 100 && n <= 10000 {
		timeout = time.Duration(n) * time.Millisecond
	}
	if n, ok := cfg["timeout_ms"].(int); ok && n >= 100 && n <= 10000 {
		timeout = time.Duration(n) * time.Millisecond
	}
	return addr, specs, timeout, nil
}
func requestFrame(address string, ser byte) ([]byte, error) {
	a, e := hex.DecodeString(address)
	if e != nil || len(a) != 7 {
		return nil, fmt.Errorf("invalid address")
	}
	f := []byte{0x68, 0x10}
	f = append(f, a...)
	f = append(f, 0x01, 0x03, readMeterDataDI0, readMeterDataDI1, ser)
	f = append(f, checksum(f), 0x16)
	return append([]byte{0xfe, 0xfe, 0xfe}, f...), nil
}
func checksum(b []byte) byte {
	var s byte
	for _, v := range b {
		s += v
	}
	return s
}
func readMeter(ctx context.Context, tcpAddr, meterAddr string, timeout time.Duration) (meterReading, error) {
	c, e := (&net.Dialer{Timeout: timeout}).DialContext(ctx, "tcp", tcpAddr)
	if e != nil {
		return meterReading{}, e
	}
	defer c.Close()
	deadline := time.Now().Add(timeout)
	if d, ok := ctx.Deadline(); ok && d.Before(deadline) {
		deadline = d
	}
	_ = c.SetDeadline(deadline)
	frame, e := requestFrame(meterAddr, 0)
	if e != nil {
		return meterReading{}, e
	}
	if _, e = c.Write(frame); e != nil {
		return meterReading{}, e
	}
	response, e := readFrame(c)
	if e != nil {
		return meterReading{}, e
	}
	return parseReading(response, meterAddr)
}
func readFrame(c net.Conn) ([]byte, error) {
	// Skip optional 0xFE wake-up bytes and synchronize on 0x68.
	var one [1]byte
	for {
		if _, e := c.Read(one[:]); e != nil {
			return nil, e
		}
		if one[0] == 0x68 {
			break
		}
	}
	head := make([]byte, 10)
	if _, e := readFull(c, head); e != nil {
		return nil, e
	}
	if head[0] != 0x10 {
		return nil, fmt.Errorf("unexpected meter type 0x%02X", head[0])
	}
	l := int(head[9])
	if l < 3 || l > 100 {
		return nil, fmt.Errorf("invalid CJ/T 188 length %d", l)
	}
	tail := make([]byte, l+2)
	if _, e := readFull(c, tail); e != nil {
		return nil, e
	}
	frame := append([]byte{0x68}, head...)
	frame = append(frame, tail...)
	return frame, nil
}
func readFull(c net.Conn, b []byte) (int, error) {
	n := 0
	for n < len(b) {
		k, e := c.Read(b[n:])
		n += k
		if e != nil {
			return n, e
		}
	}
	return n, nil
}
func parseReading(f []byte, expected string) (meterReading, error) {
	if len(f) < 16 || f[0] != 0x68 || f[len(f)-1] != 0x16 {
		return meterReading{}, fmt.Errorf("malformed CJ/T 188 frame")
	}
	l := int(f[10])
	if len(f) != 13+l {
		return meterReading{}, fmt.Errorf("frame length mismatch")
	}
	if checksum(f[:len(f)-2]) != f[len(f)-2] {
		return meterReading{}, fmt.Errorf("bad CJ/T 188 checksum")
	}
	if f[1] != 0x10 || f[9] != 0x81 {
		return meterReading{}, fmt.Errorf("not a water-meter read-data response")
	}
	if !strings.EqualFold(hex.EncodeToString(f[2:9]), expected) {
		return meterReading{}, fmt.Errorf("response address mismatch")
	}
	if f[11] != readMeterDataDI0 || f[12] != readMeterDataDI1 {
		return meterReading{}, fmt.Errorf("unexpected data identifier")
	}
	// Vendor implementations commonly return either the 5-byte settlement + 5-byte current fields,
	// or a 4-byte current value + unit followed by a 4-byte auxiliary value + unit.
	p := f[14 : len(f)-2]
	if len(p) < 5 {
		return meterReading{}, fmt.Errorf("short 0x901F payload")
	}
	if len(p) >= 12 { // 5-byte settlement BCD+unit, then 5-byte current BCD+unit
		v, e := decodeBCD(p[6:11])
		if e == nil {
			return meterReading{v, unitName(p[11])}, nil
		}
	}
	if len(p) >= 10 { // 4-byte current BCD + unit, then a second 4-byte BCD + unit
		v, e := decodeBCD(p[:4])
		if e == nil {
			return meterReading{v, unitName(p[4])}, nil
		}
	}
	return meterReading{}, fmt.Errorf("unsupported 0x901F payload layout")
}
func decodeBCD(b []byte) (float64, error) {
	var n float64
	mul := 1.0
	// CJ/T 188 water-meter BCD places the least significant decimal pair first.
	for _, v := range b {
		lo, hi := v&15, v>>4
		if lo > 9 || hi > 9 {
			return 0, fmt.Errorf("invalid BCD digit")
		}
		n += float64(lo) * mul
		mul *= 10
		n += float64(hi) * mul
		mul *= 10
	}
	return n / 100, nil
}
func unitName(v byte) string {
	switch v {
	case 0x2c:
		return "m³"
	case 0x2d:
		return "L"
	case 0x2e:
		return "m³/h"
	default:
		return fmt.Sprintf("unit_0x%02X", v)
	}
}

// buildResponseFrame is intentionally kept small for offline protocol fixtures and tests.
func buildResponseFrame(address string, payload []byte) ([]byte, error) {
	a, e := hex.DecodeString(address)
	if e != nil || len(a) != 7 {
		return nil, fmt.Errorf("invalid address")
	}
	data := []byte{readMeterDataDI0, readMeterDataDI1, 0}
	data = append(data, payload...)
	f := []byte{0x68, 0x10}
	f = append(f, a...)
	f = append(f, 0x81, byte(len(data)))
	f = append(f, data...)
	f = append(f, checksum(f), 0x16)
	return f, nil
}
