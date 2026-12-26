package main

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"sort"
	"strings"
	"time"
)

const maxESP3Payload = 65535

// Schema describes one TCP endpoint carrying an unmodified ESP3 byte stream.
func Schema() map[string]any {
	return map[string]any{"type": "object", "required": []any{"host", "port", "source_id", "eep"}, "properties": map[string]any{
		"host":              map[string]any{"type": "string", "title": "ESP3 TCP 主机"},
		"port":              map[string]any{"type": "integer", "minimum": 1, "maximum": 65535, "title": "TCP 端口"},
		"source_id":         map[string]any{"type": "string", "title": "接入点唯一编号"},
		"eep":               map[string]any{"type": "string", "enum": []any{"A5-04-01", "A5-02-05"}, "title": "4BS EEP（此接入点设备共用）"},
		"listen_timeout_ms": map[string]any{"type": "integer", "minimum": 100, "maximum": 60000, "default": 1500, "title": "发现监听时间（毫秒）"},
	}}
}

func Discover(ctx context.Context, cfg map[string]any) ([]Device, error) {
	c, err := dialESP3(ctx, cfg)
	if err != nil {
		return nil, err
	}
	defer c.Close()
	byID := map[string]Device{}
	err = scanPackets(ctx, c, listenTimeout(cfg, 1500*time.Millisecond), func(p espPacket) {
		if p.packetType != 1 {
			return
		}
		r, ok := parseERP1(p.data)
		if !ok || r.org != 0xA5 {
			return
		}
		id := fmt.Sprintf("%08X", r.sender)
		byID[id] = Device{ID: id, Name: "EnOcean " + id, Description: fmt.Sprintf("ERP1 4BS / EEP %s", eepName(cfg))}
	})
	if err != nil && !errors.Is(err, errListenDeadline) {
		return nil, err
	}
	out := make([]Device, 0, len(byID))
	for _, d := range byID {
		out = append(out, d)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

func Collect(ctx context.Context, cfg map[string]any) (map[string]map[string]any, error) {
	c, err := dialESP3(ctx, cfg)
	if err != nil {
		return nil, err
	}
	defer c.Close()
	readings := map[string]map[string]any{}
	err = scanPackets(ctx, c, listenTimeout(cfg, 5*time.Second), func(p espPacket) {
		if p.packetType != 1 {
			return
		}
		r, ok := parseERP1(p.data)
		if !ok || r.org != 0xA5 {
			return
		}
		id := fmt.Sprintf("%08X", r.sender)
		vals, ok := decodeEEP(eepName(cfg), r.payload)
		if !ok {
			return
		}
		if value, ok := rssi(p.optional); ok {
			vals["rssi_dbm"] = -int(value)
		}
		vals["eep"] = eepName(cfg)
		readings[id] = vals
	})
	if err != nil && !errors.Is(err, errListenDeadline) {
		return nil, err
	}
	return readings, nil
}

type espPacket struct {
	packetType     byte
	data, optional []byte
}
type erp1 struct {
	org     byte
	payload []byte
	sender  uint32
}

var errListenDeadline = errors.New("ESP3 listen deadline")

// crc8 implements the EnOcean CRC-8 (poly 0x07, init 0, non-reflected).
func crc8(b []byte) byte {
	var crc byte
	for _, v := range b {
		crc ^= v
		for i := 0; i < 8; i++ {
			if crc&0x80 != 0 {
				crc = (crc << 1) ^ 0x07
			} else {
				crc <<= 1
			}
		}
	}
	return crc
}

func readESP3(r io.Reader) (espPacket, error) {
	var b [1]byte
	for {
		if _, err := io.ReadFull(r, b[:]); err != nil {
			return espPacket{}, err
		}
		if b[0] == 0x55 {
			break
		}
	}
	header := make([]byte, 5)
	if _, err := io.ReadFull(r, header); err != nil {
		return espPacket{}, err
	}
	if crc8(header[:4]) != header[4] {
		return espPacket{}, fmt.Errorf("ESP3 CRC8H mismatch")
	}
	dl := int(binary.BigEndian.Uint16(header[:2]))
	ol := int(header[2])
	if dl+ol > maxESP3Payload {
		return espPacket{}, fmt.Errorf("ESP3 payload length too large")
	}
	body := make([]byte, dl+ol+1)
	if _, err := io.ReadFull(r, body); err != nil {
		return espPacket{}, err
	}
	if crc8(body[:len(body)-1]) != body[len(body)-1] {
		return espPacket{}, fmt.Errorf("ESP3 CRC8D mismatch")
	}
	return espPacket{packetType: header[3], data: body[:dl], optional: body[dl : len(body)-1]}, nil
}

func scanPackets(ctx context.Context, c net.Conn, d time.Duration, fn func(espPacket)) error {
	deadline := time.Now().Add(d)
	if x, ok := ctx.Deadline(); ok && x.Before(deadline) {
		deadline = x
	}
	_ = c.SetReadDeadline(deadline)
	for {
		p, err := readESP3(c)
		if err != nil {
			var ne net.Error
			if errors.As(err, &ne) && ne.Timeout() {
				return errListenDeadline
			}
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return err
		}
		fn(p)
	}
}
func parseERP1(data []byte) (erp1, bool) {
	if len(data) < 10 || data[0] != 0xA5 {
		return erp1{}, false
	}
	return erp1{org: data[0], payload: append([]byte(nil), data[1:5]...), sender: binary.BigEndian.Uint32(data[5:9])}, true
}
func decodeEEP(eep string, p []byte) (map[string]any, bool) {
	if len(p) < 4 {
		return nil, false
	}
	db2, db1, db0 := p[1], p[2], p[3]
	if db0&0x08 == 0 { // LRNB=0 denotes a teach-in telegram, not sensor data.
		return nil, false
	}
	switch strings.ToUpper(strings.TrimSpace(eep)) {
	case "A5-02-05":
		if db1 > 250 {
			return nil, false
		}
		return map[string]any{"temperature_c": round2(40 - float64(db1)*40/250)}, true
	case "A5-04-01":
		// EEP 4BS A5-04-01: DB2 humidity, DB1 temperature, each 0..250 scaled linearly.
		if db2 > 250 || db1 > 250 {
			return nil, false
		}
		return map[string]any{"humidity_percent": round2(float64(db2) * 100 / 250), "temperature_c": round2(float64(db1) * 40 / 250)}, true
	default:
		return nil, false
	}
}
func round2(v float64) float64 { return math.Round(v*100) / 100 }
func rssi(optional []byte) (byte, bool) {
	if len(optional) >= 7 {
		return optional[5], true
	}
	return 0, false
}
func eepName(cfg map[string]any) string {
	s, _ := cfg["eep"].(string)
	return strings.ToUpper(strings.TrimSpace(s))
}
func listenTimeout(cfg map[string]any, fallback time.Duration) time.Duration {
	switch v := cfg["listen_timeout_ms"].(type) {
	case float64:
		if v >= 100 && v <= 60000 {
			return time.Duration(v) * time.Millisecond
		}
	case int:
		if v >= 100 && v <= 60000 {
			return time.Duration(v) * time.Millisecond
		}
	}
	return fallback
}
func dialESP3(ctx context.Context, cfg map[string]any) (net.Conn, error) {
	host, _ := cfg["host"].(string)
	port := 0
	switch v := cfg["port"].(type) {
	case float64:
		port = int(v)
	case int:
		port = v
	}
	host = strings.TrimSpace(host)
	if host == "" || port < 1 || port > 65535 {
		return nil, fmt.Errorf("host and valid TCP port are required")
	}
	d := net.Dialer{Timeout: 5 * time.Second}
	c, err := d.DialContext(ctx, "tcp", net.JoinHostPort(host, fmt.Sprint(port)))
	if err != nil {
		return nil, fmt.Errorf("connect ESP3 TCP %s:%d: %w", host, port, err)
	}
	return c, nil
}
