package main

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"strconv"
	"strings"
	"time"
)

// This driver implements the plaintext, unfragmented DL/T 698.45-2017
// GET-Request-Normal / GET-Response-Normal exchange over an already reachable
// transparent TCP endpoint. It deliberately does not perform link login,
// security association, MAC, encryption, or address discovery.

type point struct {
	Name  string
	OAD   [4]byte
	Scale float64
}

type settings struct {
	Host           string
	Port           int
	ServerAddress  [6]byte // exact wire order, most-significant protocol octet first
	LogicalAddress byte
	ClientAddress  byte
	Timeout        time.Duration
	Points         []point
}

func Schema() map[string]any {
	return map[string]any{
		"type": "object", "title": "DL/T 698.45 透明 TCP 读表",
		"required": []any{"host", "port", "server_address", "points"},
		"properties": map[string]any{
			"host":            map[string]any{"type": "string", "title": "TCP 主机"},
			"port":            map[string]any{"type": "integer", "title": "TCP 端口", "default": 4059, "minimum": 1, "maximum": 65535},
			"server_address":  map[string]any{"type": "string", "title": "服务器地址", "description": "12 位十六进制，按 DL/T 698.45 地址域线上字节顺序填写"},
			"logical_address": map[string]any{"type": "integer", "title": "逻辑地址", "default": 0, "minimum": 0, "maximum": 7},
			"client_address":  map[string]any{"type": "integer", "title": "客户机地址", "default": 0, "minimum": 0, "maximum": 255},
			"timeout_ms":      map[string]any{"type": "integer", "title": "单次读超时（毫秒）", "default": 3000, "minimum": 100, "maximum": 60000},
			"points": map[string]any{"type": "array", "title": "读取点", "minItems": 1, "items": map[string]any{"type": "object", "required": []any{"name", "oad"}, "properties": map[string]any{
				"name":  map[string]any{"type": "string", "title": "遥测名称"},
				"oad":   map[string]any{"type": "string", "title": "OAD", "description": "8 位十六进制，例如 00100200"},
				"scale": map[string]any{"type": "number", "title": "倍率", "default": 1},
			}}},
		},
	}
}

func parseSettings(cfg map[string]any) (settings, error) {
	var s settings
	s.Host = str(cfg["host"])
	if s.Host == "" {
		return s, errors.New("host is required")
	}
	s.Port = intValue(cfg["port"], 4059)
	if s.Port < 1 || s.Port > 65535 {
		return s, errors.New("port must be in 1..65535")
	}
	addr := strings.TrimSpace(str(cfg["server_address"]))
	if len(addr) != 12 {
		return s, errors.New("server_address must contain exactly 12 hexadecimal digits in wire order")
	}
	b, err := hex.DecodeString(addr)
	if err != nil {
		return s, fmt.Errorf("invalid server_address: %w", err)
	}
	copy(s.ServerAddress[:], b)
	s.LogicalAddress = byte(intValue(cfg["logical_address"], 0))
	if s.LogicalAddress > 7 {
		return s, errors.New("logical_address must be in 0..7")
	}
	client := intValue(cfg["client_address"], 0)
	if client < 0 || client > 255 {
		return s, errors.New("client_address must be in 0..255")
	}
	s.ClientAddress = byte(client)
	ms := intValue(cfg["timeout_ms"], 3000)
	if ms < 100 || ms > 60000 {
		return s, errors.New("timeout_ms must be in 100..60000")
	}
	s.Timeout = time.Duration(ms) * time.Millisecond
	raw, ok := cfg["points"].([]any)
	if !ok { // also accept []map[string]any for callers outside JSON decoding
		if typed, yes := cfg["points"].([]map[string]any); yes {
			raw = make([]any, len(typed))
			for i := range typed {
				raw[i] = typed[i]
			}
		} else {
			return s, errors.New("points must be an array")
		}
	}
	if len(raw) == 0 {
		return s, errors.New("at least one point is required")
	}
	seen := map[string]bool{}
	for _, item := range raw {
		m, ok := item.(map[string]any)
		if !ok {
			return s, errors.New("each point must be an object")
		}
		name := strings.TrimSpace(str(m["name"]))
		if name == "" {
			return s, errors.New("point name is required")
		}
		if seen[name] {
			return s, fmt.Errorf("duplicate point name %q", name)
		}
		seen[name] = true
		oad := strings.TrimSpace(str(m["oad"]))
		if len(oad) != 8 {
			return s, fmt.Errorf("point %q OAD must contain 8 hex digits", name)
		}
		oadBytes, err := hex.DecodeString(oad)
		if err != nil {
			return s, fmt.Errorf("point %q has invalid OAD: %w", name, err)
		}
		p := point{Name: name, Scale: floatValue(m["scale"], 1)}
		copy(p.OAD[:], oadBytes)
		if math.IsNaN(p.Scale) || math.IsInf(p.Scale, 0) {
			return s, fmt.Errorf("point %q scale must be finite", name)
		}
		s.Points = append(s.Points, p)
	}
	return s, nil
}

func Discover(ctx context.Context, cfg map[string]any) ([]Device, error) {
	s, err := parseSettings(cfg)
	if err != nil {
		return nil, err
	}
	if _, err = readPoint(ctx, s, s.Points[0]); err != nil {
		return nil, fmt.Errorf("DL/T 698.45 GET-Normal probe failed: %w", err)
	}
	addr := hex.EncodeToString(s.ServerAddress[:])
	return []Device{{ID: "dlt698-" + addr, Name: "DL/T 698.45 " + addr, Description: fmt.Sprintf("透明 TCP %s:%d，服务器地址 %s", s.Host, s.Port, addr)}}, nil
}

func Collect(ctx context.Context, cfg map[string]any) (map[string]map[string]any, error) {
	s, err := parseSettings(cfg)
	if err != nil {
		return nil, err
	}
	values := make(map[string]any, len(s.Points))
	for _, p := range s.Points {
		v, err := readPoint(ctx, s, p)
		if err != nil {
			return nil, fmt.Errorf("read OAD %x (%s): %w", p.OAD, p.Name, err)
		}
		if p.Scale != 1 {
			n := numeric(v)
			if math.IsNaN(n) {
				return nil, fmt.Errorf("scale is only supported for numeric point %q", p.Name)
			}
			v = n * p.Scale
		}
		values[p.Name] = v
	}
	id := "dlt698-" + hex.EncodeToString(s.ServerAddress[:])
	return map[string]map[string]any{id: values}, nil
}

func readPoint(ctx context.Context, s settings, p point) (any, error) {
	conn, err := (&net.Dialer{Timeout: s.Timeout}).DialContext(ctx, "tcp", net.JoinHostPort(s.Host, strconv.Itoa(s.Port)))
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	deadline := time.Now().Add(s.Timeout)
	if d, ok := ctx.Deadline(); ok && d.Before(deadline) {
		deadline = d
	}
	if err := conn.SetDeadline(deadline); err != nil {
		return nil, err
	}
	request := makeRequest(s, p.OAD, 1)
	if _, err := conn.Write(request); err != nil {
		return nil, err
	}
	frame, err := readFrame(conn)
	if err != nil {
		return nil, err
	}
	return parseResponse(frame, p.OAD, 1, s.ServerAddress)
}

func makeRequest(s settings, oad [4]byte, piid byte) []byte {
	// C=0x43 is a client request using the application service function code.
	body := []byte{0x43, byte(0x05 | s.LogicalAddress<<4)}
	body = append(body, s.ServerAddress[:]...)
	body = append(body, s.ClientAddress)
	hcs := crc16(body)
	body = append(body, byte(hcs), byte(hcs>>8))
	body = append(body, 0x05, 0x01, piid)
	body = append(body, oad[:]...)
	body = append(body, 0x00) // no time tag
	fcs := crc16(body)
	body = append(body, byte(fcs), byte(fcs>>8))
	frame := []byte{0x68, byte(len(body)), byte(len(body) >> 8)}
	frame = append(frame, body...)
	return append(frame, 0x16)
}

func readFrame(r io.Reader) ([]byte, error) {
	var start [1]byte
	for {
		if _, err := io.ReadFull(r, start[:]); err != nil {
			return nil, err
		}
		if start[0] == 0x68 {
			break
		}
	}
	var lengthBytes [2]byte
	if _, err := io.ReadFull(r, lengthBytes[:]); err != nil {
		return nil, err
	}
	n := int(lengthBytes[0]) | int(lengthBytes[1])<<8
	if n < 13 || n > 4096 {
		return nil, fmt.Errorf("invalid DL/T 698 frame length %d", n)
	}
	frame := []byte{0x68, lengthBytes[0], lengthBytes[1]}
	data := make([]byte, n+1)
	if _, err := io.ReadFull(r, data); err != nil {
		return nil, err
	}
	frame = append(frame, data...)
	if frame[len(frame)-1] != 0x16 {
		return nil, errors.New("DL/T 698 frame has no 0x16 terminator")
	}
	if err := validateFrame(frame); err != nil {
		return nil, err
	}
	return frame, nil
}

func validateFrame(frame []byte) error {
	if len(frame) < 16 || frame[0] != 0x68 || frame[len(frame)-1] != 0x16 {
		return errors.New("invalid DL/T 698 frame envelope")
	}
	n := int(frame[1]) | int(frame[2])<<8
	if n != len(frame)-4 {
		return fmt.Errorf("DL/T 698 length mismatch: says %d, got %d", n, len(frame)-4)
	}
	// C, address characteristic, variable address, and CA precede HCS.
	saLen := int(frame[4]&0x0f) + 1
	hcsIndex := 4 + 1 + saLen + 1
	if hcsIndex+2 > len(frame)-3 {
		return errors.New("truncated DL/T 698 address/header")
	}
	if got, want := binaryLittleEndian(frame[hcsIndex:hcsIndex+2]), crc16(frame[3:hcsIndex]); got != want {
		return fmt.Errorf("HCS mismatch: got %04x, want %04x", got, want)
	}
	fcsIndex := len(frame) - 3
	if got, want := binaryLittleEndian(frame[fcsIndex:fcsIndex+2]), crc16(frame[3:fcsIndex]); got != want {
		return fmt.Errorf("FCS mismatch: got %04x, want %04x", got, want)
	}
	return nil
}

func parseResponse(frame []byte, expectedOAD [4]byte, expectedPIID byte, expectedAddress [6]byte) (any, error) {
	if err := validateFrame(frame); err != nil {
		return nil, err
	}
	if frame[3]&0x80 == 0 {
		return nil, errors.New("DL/T 698 frame is not a server response")
	}
	saLen := int(frame[4]&0x0f) + 1
	if saLen != len(expectedAddress) || !equalBytes(frame[5:5+saLen], expectedAddress[:]) {
		return nil, errors.New("GET response server address does not match configuration")
	}
	apdu := 4 + 1 + saLen + 1 + 2
	end := len(frame) - 3
	if apdu+8 > end {
		return nil, errors.New("truncated GET-Response-Normal APDU")
	}
	if frame[apdu] != 0x85 || frame[apdu+1] != 0x01 {
		return nil, fmt.Errorf("expected GET-Response-Normal, got APDU %02x %02x", frame[apdu], frame[apdu+1])
	}
	if frame[apdu+2]&0x7f != expectedPIID&0x7f {
		return nil, errors.New("GET response PIID does not match request")
	}
	if !equalBytes(frame[apdu+3:apdu+7], expectedOAD[:]) {
		return nil, errors.New("GET response OAD does not match request")
	}
	i := apdu + 7
	if i >= end {
		return nil, errors.New("missing GET result")
	}
	choice := frame[i]
	i++
	if choice == 0 {
		if i >= end {
			return nil, errors.New("missing DAR")
		}
		return nil, fmt.Errorf("meter returned DAR %d", frame[i])
	}
	if choice != 1 {
		return nil, fmt.Errorf("unsupported GET result choice %d", choice)
	}
	v, next, err := decodeData(frame, i, end)
	if err != nil {
		return nil, err
	}
	if next >= end {
		return nil, errors.New("missing follow-report flag")
	}
	if frame[next] != 0 {
		return nil, errors.New("follow-report data is present and unsupported")
	}
	return v, nil
}

func decodeData(b []byte, i, end int) (any, int, error) {
	if i >= end {
		return nil, i, io.ErrUnexpectedEOF
	}
	tag := b[i]
	i++
	need := func(n int) ([]byte, int, error) {
		if n < 0 || i+n > end {
			return nil, i, io.ErrUnexpectedEOF
		}
		out := b[i : i+n]
		return out, i + n, nil
	}
	width := map[byte]int{0x03: 1, 0x05: 4, 0x06: 4, 0x0f: 1, 0x10: 2, 0x11: 1, 0x12: 2, 0x14: 8, 0x15: 8, 0x16: 1}[tag]
	if width != 0 {
		x, next, err := need(width)
		if err != nil {
			return nil, i, fmt.Errorf("A-XDR type %02x: %w", tag, err)
		}
		switch tag {
		case 0x03:
			return x[0] != 0, next, nil
		case 0x05:
			return int32(binaryBigEndian(x)), next, nil
		case 0x06:
			return uint64(binaryBigEndian(x)), next, nil
		case 0x0f:
			return int8(x[0]), next, nil
		case 0x10:
			return int16(binaryBigEndian(x)), next, nil
		case 0x11:
			return uint64(x[0]), next, nil
		case 0x12:
			return uint64(binaryBigEndian(x)), next, nil
		case 0x14:
			return int64(binaryBigEndian(x)), next, nil
		case 0x15:
			return binaryBigEndian(x), next, nil
		case 0x16:
			return uint64(x[0]), next, nil
		}
	}
	if tag == 0x09 {
		n, next, err := axdrLength(b, i, end)
		if err != nil {
			return nil, i, err
		}
		i = next
		x, next, err := need(n)
		if err != nil {
			return nil, i, err
		}
		return hex.EncodeToString(x), next, nil
	}
	if tag == 0x00 {
		return nil, i, nil
	}
	return nil, i, fmt.Errorf("unsupported A-XDR data type 0x%02x", tag)
}

func axdrLength(b []byte, i, end int) (int, int, error) {
	if i >= end {
		return 0, i, io.ErrUnexpectedEOF
	}
	x := b[i]
	i++
	if x&0x80 == 0 {
		return int(x), i, nil
	}
	n := int(x & 0x7f)
	if n < 1 || n > 4 || i+n > end {
		return 0, i, errors.New("invalid A-XDR length")
	}
	v := 0
	for _, c := range b[i : i+n] {
		v = v<<8 | int(c)
	}
	return v, i + n, nil
}

func crc16(data []byte) uint16 { // DL/T 698 CRC-16/X25, transmitted least-significant octet first
	crc := uint16(0xffff)
	for _, c := range data {
		crc ^= uint16(c)
		for i := 0; i < 8; i++ {
			if crc&1 != 0 {
				crc = crc>>1 ^ 0x8408
			} else {
				crc >>= 1
			}
		}
	}
	return ^crc
}
func binaryLittleEndian(b []byte) uint16 { return uint16(b[0]) | uint16(b[1])<<8 }
func binaryBigEndian(b []byte) uint64 {
	var n uint64
	for _, c := range b {
		n = n<<8 | uint64(c)
	}
	return n
}
func equalBytes(a, b []byte) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
func numeric(v any) float64 {
	switch n := v.(type) {
	case int8:
		return float64(n)
	case int16:
		return float64(n)
	case int32:
		return float64(n)
	case int64:
		return float64(n)
	case uint64:
		return float64(n)
	default:
		return math.NaN()
	}
}
func str(v any) string { s, _ := v.(string); return strings.TrimSpace(s) }
func intValue(v any, fallback int) int {
	switch n := v.(type) {
	case int:
		return n
	case int32:
		return int(n)
	case int64:
		return int(n)
	case float64:
		return int(n)
	}
	return fallback
}
func floatValue(v any, fallback float64) float64 {
	switch n := v.(type) {
	case float64:
		return n
	case float32:
		return float64(n)
	case int:
		return float64(n)
	case int64:
		return float64(n)
	default:
		return fallback
	}
}
