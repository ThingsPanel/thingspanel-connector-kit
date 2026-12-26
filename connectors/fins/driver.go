package main

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"time"
)

// FINS/TCP encapsulates the same 10-byte FINS header used by FINS/UDP.
// This implementation deliberately supports read-only word access to DM and CIO.
type point struct {
	ID, Name, Area string
	Address, Words int
}

func Schema() map[string]any {
	return map[string]any{"type": "object", "title": "欧姆龙 FINS 接入点", "required": []string{"host", "source_id", "points"}, "properties": map[string]any{
		"source_id":   map[string]any{"type": "string", "title": "接入点唯一编号"},
		"host":        map[string]any{"type": "string", "title": "PLC 地址"},
		"protocol":    map[string]any{"type": "string", "title": "传输协议", "enum": []string{"udp", "tcp"}, "default": "udp"},
		"port":        map[string]any{"type": "integer", "title": "端口", "default": 9600},
		"local_node":  map[string]any{"type": "integer", "title": "本机 FINS 节点号", "default": 0},
		"remote_node": map[string]any{"type": "integer", "title": "PLC FINS 节点号", "default": 0},
		"network":     map[string]any{"type": "integer", "title": "目标网络号", "default": 0},
		"unit":        map[string]any{"type": "integer", "title": "目标单元号", "default": 0},
		"timeout_ms":  map[string]any{"type": "integer", "title": "超时毫秒", "default": 2000},
		"points": map[string]any{"type": "array", "title": "读取点", "minItems": 1, "items": map[string]any{"type": "object", "required": []string{"area", "address"}, "properties": map[string]any{
			"name": map[string]any{"type": "string", "title": "点名称"}, "area": map[string]any{"type": "string", "enum": []string{"DM", "CIO"}},
			"address": map[string]any{"type": "integer", "minimum": 0, "maximum": 65535}, "words": map[string]any{"type": "integer", "minimum": 1, "maximum": 128, "default": 1},
		}}},
	}}
}

func parsePoints(cfg map[string]any) ([]point, error) {
	raw, ok := cfg["points"].([]any)
	if !ok || len(raw) == 0 {
		return nil, errors.New("points must be a non-empty array")
	}
	points := make([]point, 0, len(raw))
	seen := map[string]bool{}
	for i, item := range raw {
		m, ok := item.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("points[%d] must be an object", i)
		}
		area := strings.ToUpper(strings.TrimSpace(strValue(m["area"])))
		if area != "DM" && area != "CIO" {
			return nil, fmt.Errorf("points[%d].area must be DM or CIO", i)
		}
		addr, err := intValue(m["address"], -1)
		if err != nil || addr < 0 || addr > 65535 {
			return nil, fmt.Errorf("points[%d].address must be 0..65535", i)
		}
		words, err := intValue(m["words"], 1)
		if err != nil || words < 1 || words > 128 || addr+words > 65536 {
			return nil, fmt.Errorf("points[%d].words must fit 1..128 words", i)
		}
		id := strings.ToLower(area) + "-" + strconv.Itoa(addr)
		if seen[id] {
			return nil, fmt.Errorf("duplicate point address %s", id)
		}
		seen[id] = true
		name := strings.TrimSpace(strValue(m["name"]))
		if name == "" {
			name = area + strconv.Itoa(addr)
		}
		points = append(points, point{ID: id, Name: name, Area: area, Address: addr, Words: words})
	}
	return points, nil
}

func Discover(ctx context.Context, cfg map[string]any) ([]Device, error) {
	points, err := parsePoints(cfg)
	if err != nil {
		return nil, err
	}
	client, err := newFINSClient(ctx, cfg)
	if err != nil {
		return nil, err
	}
	defer client.Close()
	devices := make([]Device, 0, len(points))
	for _, p := range points {
		if _, err := client.readWords(ctx, p.Area, p.Address, p.Words); err != nil {
			return nil, fmt.Errorf("probe %s: %w", p.ID, err)
		}
		devices = append(devices, Device{ID: p.ID, Name: p.Name, Description: fmt.Sprintf("Omron FINS %s word %d (%d word)", p.Area, p.Address, p.Words)})
	}
	return devices, nil
}

func Collect(ctx context.Context, cfg map[string]any) (map[string]map[string]any, error) {
	points, err := parsePoints(cfg)
	if err != nil {
		return nil, err
	}
	client, err := newFINSClient(ctx, cfg)
	if err != nil {
		return nil, err
	}
	defer client.Close()
	out := make(map[string]map[string]any, len(points))
	for _, p := range points {
		words, err := client.readWords(ctx, p.Area, p.Address, p.Words)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", p.ID, err)
		}
		vals := make([]uint16, len(words)/2)
		for i := range vals {
			vals[i] = binary.BigEndian.Uint16(words[i*2 : i*2+2])
		}
		data := map[string]any{"area": p.Area, "address": p.Address, "words": vals}
		if len(vals) == 1 {
			data["value"] = vals[0]
		}
		out[p.ID] = data
	}
	return out, nil
}

type finsClient struct {
	conn                              net.Conn
	tcp                               bool
	local, remote, network, unit, sid byte
	timeout                           time.Duration
}

func newFINSClient(ctx context.Context, cfg map[string]any) (*finsClient, error) {
	host := strings.TrimSpace(strValue(cfg["host"]))
	if host == "" {
		return nil, errors.New("host is required")
	}
	proto := strings.ToLower(strings.TrimSpace(strValue(cfg["protocol"])))
	if proto == "" {
		proto = "udp"
	}
	if proto != "udp" && proto != "tcp" {
		return nil, errors.New("protocol must be udp or tcp")
	}
	port, err := intValue(cfg["port"], 9600)
	if err != nil || port < 1 || port > 65535 {
		return nil, errors.New("port must be 1..65535")
	}
	local, err := byteValue(cfg["local_node"], 0)
	if err != nil {
		return nil, fmt.Errorf("local_node: %w", err)
	}
	remote, err := byteValue(cfg["remote_node"], 0)
	if err != nil {
		return nil, fmt.Errorf("remote_node: %w", err)
	}
	network, err := byteValue(cfg["network"], 0)
	if err != nil {
		return nil, fmt.Errorf("network: %w", err)
	}
	unit, err := byteValue(cfg["unit"], 0)
	if err != nil {
		return nil, fmt.Errorf("unit: %w", err)
	}
	ms, err := intValue(cfg["timeout_ms"], 2000)
	if err != nil || ms < 50 || ms > 60000 {
		return nil, errors.New("timeout_ms must be 50..60000")
	}
	address := net.JoinHostPort(host, strconv.Itoa(port))
	dialer := net.Dialer{Timeout: time.Duration(ms) * time.Millisecond}
	conn, err := dialer.DialContext(ctx, proto, address)
	if err != nil {
		return nil, fmt.Errorf("connect FINS %s: %w", address, err)
	}
	c := &finsClient{conn: conn, tcp: proto == "tcp", local: local, remote: remote, network: network, unit: unit, timeout: time.Duration(ms) * time.Millisecond, sid: 1}
	if c.tcp {
		if err := c.handshake(); err != nil {
			conn.Close()
			return nil, err
		}
	}
	return c, nil
}

func (c *finsClient) Close() { _ = c.conn.Close() }
func (c *finsClient) deadline(ctx context.Context) error {
	d := time.Now().Add(c.timeout)
	if x, ok := ctx.Deadline(); ok && x.Before(d) {
		d = x
	}
	return c.conn.SetDeadline(d)
}
func (c *finsClient) handshake() error {
	request := make([]byte, 20)
	copy(request, "FINS")
	binary.BigEndian.PutUint32(request[4:8], 12)
	binary.BigEndian.PutUint32(request[8:12], 0)
	binary.BigEndian.PutUint32(request[16:20], uint32(c.local))
	if err := c.conn.SetDeadline(time.Now().Add(c.timeout)); err != nil {
		return err
	}
	if _, err := c.conn.Write(request); err != nil {
		return fmt.Errorf("FINS/TCP node handshake: %w", err)
	}
	resp, err := readFINSFrame(c.conn)
	if err != nil {
		return fmt.Errorf("FINS/TCP node handshake: %w", err)
	}
	if len(resp) < 24 || string(resp[:4]) != "FINS" || binary.BigEndian.Uint32(resp[8:12]) != 1 {
		return errors.New("invalid FINS/TCP node handshake response")
	}
	if code := binary.BigEndian.Uint32(resp[12:16]); code != 0 {
		return fmt.Errorf("FINS/TCP PLC rejected node handshake: 0x%08x", code)
	}
	c.local = byte(binary.BigEndian.Uint32(resp[16:20]))
	c.remote = byte(binary.BigEndian.Uint32(resp[20:24]))
	if c.local == 0 || c.remote == 0 {
		return errors.New("FINS/TCP returned an invalid client or server node")
	}
	return nil
}
func readFINSFrame(r io.Reader) ([]byte, error) {
	head := make([]byte, 8)
	if _, err := io.ReadFull(r, head); err != nil {
		return nil, err
	}
	if string(head[:4]) != "FINS" {
		return nil, errors.New("invalid FINS/TCP signature")
	}
	n := binary.BigEndian.Uint32(head[4:8])
	if n < 8 || n > 65536 {
		return nil, fmt.Errorf("invalid FINS/TCP payload length %d", n)
	}
	body := make([]byte, n)
	if _, err := io.ReadFull(r, body); err != nil {
		return nil, err
	}
	return append(head, body...), nil
}
func (c *finsClient) readWords(ctx context.Context, area string, address, count int) ([]byte, error) {
	if err := c.deadline(ctx); err != nil {
		return nil, err
	}
	c.sid++
	code := byte(0x82)
	if area == "CIO" {
		code = 0x80
	}
	frame := []byte{0x80, 0, 2, c.network, c.remote, c.unit, 0, c.local, 0, c.sid, 0x01, 0x01, code, byte(address >> 8), byte(address), 0, byte(count >> 8), byte(count)}
	var response []byte
	var err error
	if c.tcp {
		packet := append([]byte("FINS"), make([]byte, 4)...)
		binary.BigEndian.PutUint32(packet[4:8], uint32(8+len(frame)))
		packet = append(packet, 0, 0, 0, 2, 0, 0, 0, 0)
		packet = append(packet, frame...)
		if _, err = c.conn.Write(packet); err == nil {
			response, err = readFINSFrame(c.conn)
			if err == nil {
				if len(response) < 16 || binary.BigEndian.Uint32(response[8:12]) != 2 {
					err = errors.New("invalid FINS/TCP response")
				} else if binary.BigEndian.Uint32(response[12:16]) != 0 {
					err = fmt.Errorf("FINS/TCP error 0x%08x", binary.BigEndian.Uint32(response[12:16]))
				} else {
					response = response[16:]
				}
			}
		}
	} else {
		if _, err = c.conn.Write(frame); err == nil {
			response = make([]byte, 2048)
			var n int
			n, err = c.conn.Read(response)
			response = response[:n]
		}
	}
	if err != nil {
		return nil, fmt.Errorf("FINS read %s%d: %w", area, address, err)
	}
	if len(response) < 14 {
		return nil, fmt.Errorf("short FINS response (%d bytes)", len(response))
	}
	if response[0] != 0xc0 || response[9] != c.sid || response[10] != 0x01 || response[11] != 0x01 {
		return nil, fmt.Errorf("FINS response header or SID mismatch (ICF=%02x SID=%02x/%02x command=%02x%02x)", response[0], response[9], c.sid, response[10], response[11])
	}
	end := binary.BigEndian.Uint16(response[12:14])
	if end != 0 {
		return nil, fmt.Errorf("PLC FINS end code 0x%04x", end)
	}
	data := response[14:]
	if len(data) != count*2 {
		return nil, fmt.Errorf("FINS returned %d data bytes, expected %d", len(data), count*2)
	}
	return data, nil
}

func strValue(v any) string { s, _ := v.(string); return s }
func intValue(v any, fallback int) (int, error) {
	if v == nil {
		return fallback, nil
	}
	switch x := v.(type) {
	case int:
		return x, nil
	case int64:
		return int(x), nil
	case float64:
		if x != float64(int(x)) {
			return 0, errors.New("must be an integer")
		}
		return int(x), nil
	case json.Number:
		return strconv.Atoi(string(x))
	default:
		return 0, fmt.Errorf("must be an integer, got %T", v)
	}
}
func byteValue(v any, fallback int) (byte, error) {
	n, e := intValue(v, fallback)
	if e != nil || n < 0 || n > 255 {
		return 0, errors.New("must be 0..255")
	}
	return byte(n), nil
}
