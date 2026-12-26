package main

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net"
	"sort"
	"sync"
	"time"
)

// Schema describes one physical HART loop. The runtime adds source_id.
func Schema() map[string]any {
	return map[string]any{"type": "object", "title": "HART 原始串口接入", "properties": map[string]any{
		"transport":      map[string]any{"type": "string", "enum": []string{"serial", "tcp"}, "default": "serial", "title": "传输方式"},
		"serial_port":    map[string]any{"type": "string", "title": "HART modem 串口，例如 /dev/ttyUSB0"},
		"tcp_address":    map[string]any{"type": "string", "title": "原始 TCP 串口透传 host:port（非 HART-IP）"},
		"poll_addresses": map[string]any{"type": "array", "items": map[string]any{"type": "integer", "minimum": 0, "maximum": 15}, "minItems": 1, "maxItems": 16, "uniqueItems": true, "default": []int{0}, "title": "轮询地址（当前范围 0–15）"},
		"timeout_ms":     map[string]any{"type": "integer", "minimum": 100, "maximum": 10000, "default": 1500, "title": "每条命令超时（毫秒）"},
		"preambles":      map[string]any{"type": "integer", "minimum": 5, "maximum": 20, "default": 20, "title": "请求前导字节数"},
		"rts_mode":       map[string]any{"type": "string", "enum": []string{"auto", "high_tx", "low_tx"}, "default": "auto", "title": "串口 modem 方向控制（按硬件手册选择）"},
		"dtr":            map[string]any{"type": "boolean", "default": false, "title": "串口 DTR 电平"},
	}}
}

type hartConfig struct {
	transport, endpoint, rts string
	polls                    []byte
	timeout                  time.Duration
	preambles                int
	dtr                      bool
}

func configFor(raw map[string]any) (hartConfig, error) {
	c := hartConfig{transport: "serial", rts: "auto", polls: []byte{0}, timeout: 1500 * time.Millisecond, preambles: 20}
	str := func(k string, dst *string) error {
		if x, ok := raw[k]; ok {
			s, ok := x.(string)
			if !ok || s == "" {
				return fmt.Errorf("%s must be a non-empty string", k)
			}
			*dst = s
		}
		return nil
	}
	if err := str("transport", &c.transport); err != nil {
		return c, err
	}
	if err := str("rts_mode", &c.rts); err != nil {
		return c, err
	}
	if c.rts != "auto" && c.rts != "high_tx" && c.rts != "low_tx" {
		return c, errors.New("invalid rts_mode")
	}
	switch c.transport {
	case "serial":
		if err := str("serial_port", &c.endpoint); err != nil {
			return c, err
		}
		if c.endpoint == "" {
			return c, errors.New("serial_port is required")
		}
	case "tcp":
		if err := str("tcp_address", &c.endpoint); err != nil {
			return c, err
		}
		_, port, err := net.SplitHostPort(c.endpoint)
		if err != nil || port == "" {
			return c, errors.New("tcp_address must be host:port")
		}
		if c.rts != "auto" {
			return c, errors.New("TCP requires auto RTS control at the gateway")
		}
	default:
		return c, errors.New("transport must be serial or tcp")
	}
	if x, ok := raw["dtr"]; ok {
		b, ok := x.(bool)
		if !ok {
			return c, errors.New("dtr must be boolean")
		}
		c.dtr = b
	}
	for _, p := range []struct {
		k        string
		min, max int
		dst      *int
	}{{"preambles", 5, 20, &c.preambles}} {
		if x, ok := raw[p.k]; ok {
			n, err := wholeNumber(x)
			if err != nil || n < p.min || n > p.max {
				return c, fmt.Errorf("%s must be %d..%d", p.k, p.min, p.max)
			}
			*p.dst = n
		}
	}
	if x, ok := raw["timeout_ms"]; ok {
		n, err := wholeNumber(x)
		if err != nil || n < 100 || n > 10000 {
			return c, errors.New("timeout_ms must be 100..10000")
		}
		c.timeout = time.Duration(n) * time.Millisecond
	}
	if x, ok := raw["poll_addresses"]; ok {
		b, err := json.Marshal(x)
		if err != nil {
			return c, errors.New("invalid poll_addresses")
		}
		var a []any
		if err = json.Unmarshal(b, &a); err != nil || len(a) < 1 || len(a) > 16 {
			return c, errors.New("poll_addresses must contain 1..16 integers")
		}
		c.polls = nil
		seen := map[int]bool{}
		for _, v := range a {
			n, e := wholeNumber(v)
			if e != nil || n < 0 || n > 15 || seen[n] {
				return c, errors.New("poll_addresses must be unique integers 0..15")
			}
			seen[n] = true
			c.polls = append(c.polls, byte(n))
		}
		sort.Slice(c.polls, func(i, j int) bool { return c.polls[i] < c.polls[j] })
	}
	return c, nil
}
func wholeNumber(x any) (int, error) {
	switch n := x.(type) {
	case int:
		return n, nil
	case float64:
		if !math.IsNaN(n) && !math.IsInf(n, 0) && n >= 0 && n <= 100000 && math.Trunc(n) == n {
			return int(n), nil
		}
	case json.Number:
		i, e := n.Int64()
		if e == nil && i >= 0 && i <= 100000 {
			return int(i), nil
		}
	}
	return 0, errors.New("expected integer")
}

// A loop must have only one caller at a time, including discovery vs collection.
var loopLocks sync.Map

func lockLoop(ctx context.Context, c hartConfig) (func(), error) {
	v, _ := loopLocks.LoadOrStore(c.transport+":"+c.endpoint, make(chan struct{}, 1))
	ch := v.(chan struct{})
	select {
	case ch <- struct{}{}:
		return func() { <-ch }, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

type identity struct {
	address   []byte
	id        string
	revision  byte
	preambles int
	poll      byte
}

func decodeIdentity(data []byte, poll byte) (identity, error) {
	if len(data) < 12 || data[0] != 254 {
		return identity{}, errors.New("command 0: expected at least 12 bytes and expansion marker 254")
	}
	if data[4] < 5 || data[4] > 7 {
		return identity{}, fmt.Errorf("unsupported HART revision %d (supported 5..7)", data[4])
	}
	if data[3] < 2 || data[3] > 20 {
		return identity{}, fmt.Errorf("unsupported required preambles %d", data[3])
	}
	addr := []byte{data[1] & 0x3f, data[2], data[9], data[10], data[11]}
	return identity{address: addr, id: fmt.Sprintf("hart-%x", addr), revision: data[4], preambles: int(data[3]), poll: poll}, nil
}

func Discover(ctx context.Context, cfg map[string]any) ([]Device, error) {
	ids, _, err := readLoop(ctx, cfg, false)
	if err != nil {
		return nil, err
	}
	out := make([]Device, 0, len(ids))
	for _, id := range ids {
		out = append(out, Device{ID: id.id, Name: id.id, Description: fmt.Sprintf("HART %d / polling address %d / command 0 identity", id.revision, id.poll)})
	}
	return out, nil
}
func Collect(ctx context.Context, cfg map[string]any) (map[string]map[string]any, error) {
	_, data, err := readLoop(ctx, cfg, true)
	return data, err
}

func readLoop(ctx context.Context, raw map[string]any, collect bool) ([]identity, map[string]map[string]any, error) {
	c, err := configFor(raw)
	if err != nil {
		return nil, nil, err
	}
	unlock, err := lockLoop(ctx, c)
	if err != nil {
		return nil, nil, err
	}
	defer unlock()
	ids := []identity{}
	out := map[string]map[string]any{}
	seen := map[string]bool{}
	for _, poll := range c.polls {
		if err = ctx.Err(); err != nil {
			return nil, nil, err
		}
		// Open per polling address so a timed-out serial operation can safely close
		// its handle without preventing the next address from being scanned.
		link, err := openLink(ctx, c)
		if err != nil {
			return nil, nil, err
		}
		id, values, err := readDevice(ctx, link, c, poll, collect)
		_ = link.Close()
		if errors.Is(err, errNoResponse) {
			continue
		}
		if err != nil {
			return nil, nil, fmt.Errorf("HART poll %d: %w", poll, err)
		}
		if seen[id.id] {
			return nil, nil, fmt.Errorf("duplicate HART identity %s at multiple polling addresses", id.id)
		}
		seen[id.id] = true
		ids = append(ids, id)
		if collect {
			out[id.id] = values
		}
	}
	if len(ids) == 0 {
		return nil, nil, errors.New("no HART devices replied at configured polling addresses")
	}
	return ids, out, nil
}
func readDevice(ctx context.Context, link hartLink, c hartConfig, poll byte, collect bool) (identity, map[string]any, error) {
	r, err := exchange(ctx, link, c, []byte{0x80 | poll}, 0)
	if err != nil {
		return identity{}, nil, err
	}
	id, err := decodeIdentity(r.data, poll)
	if err != nil {
		return id, nil, err
	}
	if !collect {
		return id, nil, nil
	}
	c.preambles = max(c.preambles, id.preambles)
	addr := append([]byte(nil), id.address...)
	addr[0] |= 0x80
	r, err = exchange(ctx, link, c, addr, 1)
	if errors.Is(err, errNoResponse) {
		return id, nil, errors.New("command 1: no response after successful identity")
	}
	if err != nil {
		return id, nil, err
	}
	if len(r.data) != 5 {
		return id, nil, fmt.Errorf("command 1: expected 5 bytes, got %d", len(r.data))
	}
	if r.status&0x80 != 0 {
		return id, nil, fmt.Errorf("command 1: device malfunction (status 0x%02x)", r.status)
	}
	pv := float64(math.Float32frombits(binary.BigEndian.Uint32(r.data[1:5])))
	if math.IsNaN(pv) || math.IsInf(pv, 0) {
		return id, nil, errors.New("command 1: non-finite primary variable")
	}
	return id, map[string]any{"primary_variable": pv, "unit_code": int(r.data[0]), "device_status": int(r.status), "hart_revision": int(id.revision), "poll_address": int(poll)}, nil
}
