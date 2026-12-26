package main

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"net"
	"sort"
	"strconv"
	"strings"
	"time"
)

// The connector speaks the wired M-Bus link layer over a transparent TCP bridge.
// It sends REQ_UD2 and decodes one RSP_UD variable-data long frame per address.
func Schema() map[string]any {
	return map[string]any{
		"type": "object", "title": "有线 M-Bus TCP 透传",
		"required": []any{"host", "port", "addresses"},
		"properties": map[string]any{
			"host":       map[string]any{"type": "string", "title": "TCP 透传主机"},
			"port":       map[string]any{"type": "integer", "title": "TCP 透传端口", "minimum": 1, "maximum": 65535},
			"addresses":  map[string]any{"type": "array", "title": "M-Bus 主站地址", "description": "逐个轮询的主地址，范围 0–250", "items": map[string]any{"type": "integer", "minimum": 0, "maximum": 250}},
			"timeout_ms": map[string]any{"type": "integer", "title": "单地址超时（毫秒）", "default": 3000, "minimum": 100, "maximum": 30000},
		},
	}
}

func Discover(ctx context.Context, cfg map[string]any) ([]Device, error) {
	endpoint, addresses, timeout, err := settings(cfg)
	if err != nil {
		return nil, err
	}
	out := make([]Device, 0, len(addresses))
	for _, address := range addresses {
		frame, err := query(ctx, endpoint, address, timeout)
		if err != nil {
			return nil, fmt.Errorf("M-Bus address %d: %w", address, err)
		}
		parsed, err := parseRSP(frame, address)
		if err != nil {
			return nil, fmt.Errorf("M-Bus address %d: %w", address, err)
		}
		out = append(out, Device{ID: parsed.ID, Name: parsed.Name, Description: parsed.Description})
	}
	return out, nil
}

func Collect(ctx context.Context, cfg map[string]any) (map[string]map[string]any, error) {
	endpoint, addresses, timeout, err := settings(cfg)
	if err != nil {
		return nil, err
	}
	out := make(map[string]map[string]any, len(addresses))
	for _, address := range addresses {
		frame, err := query(ctx, endpoint, address, timeout)
		if err != nil {
			return nil, fmt.Errorf("M-Bus address %d: %w", address, err)
		}
		parsed, err := parseRSP(frame, address)
		if err != nil {
			return nil, fmt.Errorf("M-Bus address %d: %w", address, err)
		}
		out[parsed.ID] = parsed.Readings
	}
	return out, nil
}

func settings(cfg map[string]any) (string, []int, time.Duration, error) {
	host, _ := cfg["host"].(string)
	host = strings.TrimSpace(host)
	port, ok := intValue(cfg["port"])
	if host == "" || !ok || port < 1 || port > 65535 {
		return "", nil, 0, errors.New("host and TCP port (1–65535) are required")
	}
	endpoint := net.JoinHostPort(host, strconv.Itoa(port))
	var addresses []int
	switch values := cfg["addresses"].(type) {
	case []any:
		for _, v := range values {
			n, ok := intValue(v)
			if !ok {
				return "", nil, 0, errors.New("addresses must contain integers")
			}
			addresses = append(addresses, n)
		}
	case []int:
		addresses = append(addresses, values...)
	default:
		return "", nil, 0, errors.New("addresses must be an array of primary addresses")
	}
	if len(addresses) == 0 {
		return "", nil, 0, errors.New("at least one primary address is required")
	}
	seen := map[int]bool{}
	for _, a := range addresses {
		if a < 0 || a > 250 {
			return "", nil, 0, fmt.Errorf("primary address %d is outside 0–250", a)
		}
		if seen[a] {
			return "", nil, 0, fmt.Errorf("duplicate primary address %d", a)
		}
		seen[a] = true
	}
	sort.Ints(addresses)
	ms, ok := intValue(cfg["timeout_ms"])
	if !ok || ms == 0 {
		ms = 3000
	}
	if ms < 100 || ms > 30000 {
		return "", nil, 0, errors.New("timeout_ms must be between 100 and 30000")
	}
	return endpoint, addresses, time.Duration(ms) * time.Millisecond, nil
}
func intValue(v any) (int, bool) {
	switch n := v.(type) {
	case int:
		return n, true
	case int32:
		return int(n), true
	case int64:
		return int(n), true
	case float64:
		if n == math.Trunc(n) {
			return int(n), true
		}
	}
	return 0, false
}

func query(ctx context.Context, endpoint string, address int, timeout time.Duration) ([]byte, error) {
	d := net.Dialer{Timeout: timeout}
	conn, err := d.DialContext(ctx, "tcp", endpoint)
	if err != nil {
		return nil, fmt.Errorf("TCP connect: %w", err)
	}
	defer conn.Close()
	deadline := time.Now().Add(timeout)
	if d, ok := ctx.Deadline(); ok && d.Before(deadline) {
		deadline = d
	}
	_ = conn.SetDeadline(deadline)
	// REQ_UD2, class 2 data, with FCV cleared so each poll is stateless. Each request uses a fresh TCP connection.
	req := []byte{0x10, 0x4b, byte(address), 0, 0x16}
	req[3] = req[1] + req[2]
	if _, err = conn.Write(req); err != nil {
		return nil, fmt.Errorf("write REQ_UD2: %w", err)
	}
	return readLongFrame(conn)
}
func readLongFrame(conn net.Conn) ([]byte, error) {
	var b [1]byte
	for {
		if _, err := conn.Read(b[:]); err != nil {
			return nil, fmt.Errorf("read response start: %w", err)
		}
		if b[0] != 0x68 {
			continue
		}
		var hdr [3]byte
		if _, err := readFull(conn, hdr[:]); err != nil {
			return nil, fmt.Errorf("read long-frame header: %w", err)
		}
		if hdr[0] != hdr[1] || hdr[2] != 0x68 {
			return nil, errors.New("invalid long-frame length repetition or start byte")
		}
		if hdr[0] < 3 {
			return nil, errors.New("long frame is shorter than C/A/CI fields")
		}
		body := make([]byte, int(hdr[0])+2)
		if _, err := readFull(conn, body); err != nil {
			return nil, fmt.Errorf("read long-frame body: %w", err)
		}
		frame := append([]byte{0x68, hdr[0], hdr[1], hdr[2]}, body...)
		if body[len(body)-1] != 0x16 {
			return nil, errors.New("invalid long-frame stop byte")
		}
		var sum byte
		for _, v := range body[:len(body)-2] {
			sum += v
		}
		if sum != body[len(body)-2] {
			return nil, errors.New("invalid long-frame checksum")
		}
		return frame, nil
	}
}
func readFull(r net.Conn, b []byte) (int, error) {
	n := 0
	for n < len(b) {
		k, e := r.Read(b[n:])
		n += k
		if e != nil {
			return n, e
		}
		if k == 0 {
			return n, errors.New("zero-byte read")
		}
	}
	return n, nil
}

type parsedMeter struct {
	ID, Name, Description string
	Readings              map[string]any
}

func parseRSP(frame []byte, expectedAddress int) (parsedMeter, error) {
	if len(frame) < 15 || frame[0] != 0x68 || int(frame[1])+6 != len(frame) || frame[3] != 0x68 || frame[len(frame)-1] != 0x16 {
		return parsedMeter{}, errors.New("malformed RSP_UD long frame")
	}
	var checksum byte
	for _, b := range frame[4 : len(frame)-2] {
		checksum += b
	}
	if checksum != frame[len(frame)-2] {
		return parsedMeter{}, errors.New("invalid RSP_UD checksum")
	}
	if frame[4] != 0x08 && frame[4] != 0x18 && frame[4] != 0x28 && frame[4] != 0x38 {
		return parsedMeter{}, fmt.Errorf("unsupported response control field 0x%02x", frame[4])
	}
	if int(frame[5]) != expectedAddress {
		return parsedMeter{}, fmt.Errorf("response address %d does not match request", frame[5])
	}
	if frame[6] != 0x72 {
		return parsedMeter{}, fmt.Errorf("unsupported CI field 0x%02x (expected variable-data RSP_UD)", frame[6])
	}
	data := frame[7 : len(frame)-2]
	if len(data) < 12 {
		return parsedMeter{}, errors.New("RSP_UD is missing the fixed data header")
	}
	serial := bcdLE(data[:4])
	manufacturer := fmt.Sprintf("%04x", binary.LittleEndian.Uint16(data[4:6]))
	version := data[6]
	medium := data[7]
	id := fmt.Sprintf("mbus-%03d-%s-%s", expectedAddress, serial, manufacturer)
	name := fmt.Sprintf("M-Bus %s (%s)", serial, mediumName(medium))
	desc := fmt.Sprintf("主地址 %d，厂商代码 %s，版本 %d，介质 %s", expectedAddress, manufacturer, version, mediumName(medium))
	readings, err := decodeRecords(data[12:])
	if err != nil {
		return parsedMeter{}, err
	}
	readings["meter_serial"] = serial
	readings["manufacturer"] = manufacturer
	readings["medium"] = mediumName(medium)
	readings["primary_address"] = expectedAddress
	return parsedMeter{id, name, desc, readings}, nil
}
func bcdLE(b []byte) string {
	var s strings.Builder
	for i := len(b) - 1; i >= 0; i-- {
		s.WriteByte('0' + (b[i] >> 4))
		s.WriteByte('0' + (b[i] & 15))
	}
	return s.String()
}
func mediumName(v byte) string {
	switch v {
	case 0x00:
		return "other"
	case 0x02:
		return "electricity"
	case 0x03:
		return "gas"
	case 0x04:
		return "heat"
	case 0x05:
		return "steam"
	case 0x06:
		return "hot-water"
	case 0x07:
		return "water"
	case 0x08:
		return "heat-cost-allocator"
	case 0x0b:
		return "reserved"
	default:
		return fmt.Sprintf("medium-0x%02x", v)
	}
}

func decodeRecords(data []byte) (map[string]any, error) {
	out := map[string]any{}
	i, record := 0, 0
	for i < len(data) {
		if data[i] == 0x0f || data[i] == 0x1f {
			return nil, errors.New("manufacturer-specific data is present and is not decoded")
		}
		dif := data[i]
		i++
		if dif == 0x2f {
			continue
		}
		baseDIF := dif
		difes := 0
		for dif&0x80 != 0 {
			if i >= len(data) || difes >= 10 {
				return nil, errors.New("invalid or excessive DIFE chain")
			}
			dif = data[i]
			i++
			difes++
		}
		if i >= len(data) {
			return nil, errors.New("missing VIF")
		}
		vif := data[i]
		i++
		for vif&0x80 != 0 {
			if i >= len(data) {
				return nil, errors.New("truncated VIFE chain")
			}
			ext := data[i]
			i++
			if ext&0x80 == 0 {
				break
			}
		}
		if vif == 0x7c || vif == 0xfc {
			return nil, errors.New("plain-text VIF is not supported")
		}
		kind := baseDIF & 0x0f
		size := 0
		switch kind {
		case 0:
			size = 0
		case 1:
			size = 1
		case 2:
			size = 2
		case 3:
			size = 3
		case 4:
			size = 4
		case 5:
			size = 4
		case 6:
			size = 6
		case 7:
			size = 8
		case 9:
			size = 1
		case 10:
			size = 2
		case 11:
			size = 3
		case 12:
			size = 4
		case 13:
			if i >= len(data) {
				return nil, errors.New("missing LVAR")
			}
			l := data[i]
			i++
			if l <= 0xbf {
				size = int(l)
			} else {
				return nil, fmt.Errorf("unsupported LVAR coding 0x%02x", l)
			}
		case 14:
			size = 6
		case 15:
			return nil, errors.New("special DIF functions are not supported")
		}
		if size > len(data)-i {
			return nil, errors.New("truncated M-Bus data record")
		}
		name, scale, unit := vifInfo(vif)
		key := name
		if _, exists := out[key]; exists {
			record++
			key = fmt.Sprintf("%s_%d", key, record)
		}
		if kind == 0 {
			out[key] = nil
		} else if kind == 5 {
			f := math.Float32frombits(binary.LittleEndian.Uint32(data[i : i+4]))
			out[key] = float64(f) * scale
		} else if kind >= 9 && kind <= 12 {
			n, e := decodeBCD(data[i : i+size])
			if e != nil {
				return nil, e
			}
			out[key] = float64(n) * scale
		} else if kind == 13 {
			out[key] = string(data[i : i+size])
		} else {
			var n int64
			for j := size - 1; j >= 0; j-- {
				n = (n << 8) | int64(data[i+j])
			}
			if size > 0 && size < 8 && data[i+size-1]&0x80 != 0 {
				n |= ^int64(0) << (uint(size) * 8)
			}
			out[key] = float64(n) * scale
		}
		if unit != "" {
			out[key+"_unit"] = unit
		}
		i += size
	}
	return out, nil
}
func decodeBCD(b []byte) (int64, error) {
	var value, mul int64 = 0, 1
	for _, v := range b {
		for _, digit := range []byte{v & 15, v >> 4} {
			if digit > 9 {
				return 0, errors.New("invalid BCD value")
			}
			value += int64(digit) * mul
			mul *= 10
		}
	}
	return value, nil
}
func vifInfo(v byte) (string, float64, string) {
	if v >= 0x00 && v <= 0x07 {
		return "energy_wh", math.Pow10(int(v&7) - 3), "Wh"
	}
	if v >= 0x08 && v <= 0x0f {
		return "energy_j", math.Pow10(int(v & 7)), "J"
	}
	if v >= 0x10 && v <= 0x17 {
		return "volume_m3", math.Pow10(int(v&7) - 6), "m3"
	}
	if v >= 0x18 && v <= 0x1f {
		return "mass_kg", math.Pow10(int(v&7) - 3), "kg"
	}
	if v >= 0x20 && v <= 0x23 {
		return "on_time", math.Pow10(int(v&7) - 0), "s"
	}
	if v >= 0x28 && v <= 0x2f {
		return "power_w", math.Pow10(int(v&7) - 3), "W"
	}
	if v >= 0x30 && v <= 0x37 {
		return "power_j_h", math.Pow10(int(v&7) - 6), "J/h"
	}
	if v >= 0x38 && v <= 0x3f {
		return "volume_flow_m3_h", math.Pow10(int(v&7) - 6), "m3/h"
	}
	if v >= 0x40 && v <= 0x47 {
		return "volume_flow_m3_min", math.Pow10(int(v&7) - 7), "m3/min"
	}
	if v >= 0x48 && v <= 0x4f {
		return "volume_flow_m3_s", math.Pow10(int(v&7) - 9), "m3/s"
	}
	if v >= 0x50 && v <= 0x57 {
		return "mass_flow_kg_h", math.Pow10(int(v&7) - 3), "kg/h"
	}
	if v >= 0x58 && v <= 0x5b {
		return "flow_temperature_c", math.Pow10(int(v&3) - 3), "C"
	}
	if v >= 0x5c && v <= 0x5f {
		return "return_temperature_c", math.Pow10(int(v&3) - 3), "C"
	}
	if v >= 0x60 && v <= 0x63 {
		return "temperature_difference_k", math.Pow10(int(v&3) - 3), "K"
	}
	if v >= 0x64 && v <= 0x67 {
		return "external_temperature_c", math.Pow10(int(v&3) - 3), "C"
	}
	if v == 0x6d {
		return "date", 1, ""
	}
	if v == 0x6e {
		return "datetime", 1, ""
	}
	return fmt.Sprintf("vif_%02x", v), 1, ""
}
