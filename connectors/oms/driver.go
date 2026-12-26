package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"os/exec"
	"sort"
	"strings"
	"time"
)

// This connector delegates radio, link-layer, OMS security and meter-specific
// application decoding to the upstream wmbusmeters program. The Go code owns
// configuration validation, stable identity and result collection only.
type meterConfig struct {
	name, driver, id, key string
}
type omsConfig struct {
	device, decoder string
	window          time.Duration
	meters          []meterConfig
}

// Schema is the service-access form. A device is one wmbusmeters receiver
// expression, for example /dev/ttyUSB0:im871a:c1,t1 or rtlwmbus[c]:868.95M:c1.
func Schema() map[string]any {
	return map[string]any{"type": "object", "required": []string{"source_id", "device", "meters"}, "properties": map[string]any{
		"source_id": map[string]any{"type": "string", "title": "接入点唯一编号", "description": "绑定后保持固定"},
		"device":    map[string]any{"type": "string", "title": "wM-Bus 接收器", "description": "wmbusmeters 设备表达式，例如 /dev/ttyUSB0:im871a:c1,t1 或 rtlwmbus:868.95M:c1；tcp://host:port 用于提供真实十六进制报文的网络桥"},

		"listen_seconds": map[string]any{"type": "integer", "title": "每次监听秒数", "default": 20, "minimum": 2, "maximum": 3600},
		"meters": map[string]any{"type": "array", "title": "表计列表", "items": map[string]any{"type": "object", "required": []string{"id", "driver"}, "properties": map[string]any{
			"id":     map[string]any{"type": "string", "title": "表计 ID", "description": "wM-Bus 表计标识，常见为十进制数字"},
			"name":   map[string]any{"type": "string", "title": "显示名称"},
			"driver": map[string]any{"type": "string", "title": "wmbusmeters 表计驱动", "description": "生产环境填写已确认的精确驱动名，例如 multical21:c1"},
			"key":    map[string]any{"type": "string", "title": "AES 密钥", "description": "16 字节十六进制密钥；未加密表计填写 NOKEY"},
		}}},
	}}
}

func Discover(ctx context.Context, cfg map[string]any) ([]Device, error) {
	c, err := parseOMSConfig(cfg)
	if err != nil {
		return nil, err
	}
	rows, err := runDecoder(ctx, c)
	if err != nil {
		return nil, err
	}
	out := make([]Device, 0, len(rows))
	for _, m := range c.meters {
		if _, ok := rows[m.id]; !ok {
			continue
		}
		name := m.name
		if name == "" {
			name = m.id
		}
		out = append(out, Device{ID: m.id, Name: name, Description: "OMS / Wireless M-Bus，驱动 " + m.driver})
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("listen window returned no configured OMS meter readings")
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

func Collect(ctx context.Context, cfg map[string]any) (map[string]map[string]any, error) {
	c, err := parseOMSConfig(cfg)
	if err != nil {
		return nil, err
	}
	rows, err := runDecoder(ctx, c)
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, fmt.Errorf("listen window returned no configured OMS meter readings")
	}
	return rows, nil
}

func parseOMSConfig(cfg map[string]any) (omsConfig, error) {
	c := omsConfig{device: stringValue(cfg["device"]), decoder: getenv("TP_OMS_DECODER"), window: 20 * time.Second}
	if c.decoder == "" {
		c.decoder = "/usr/bin/wmbusmeters"
	}
	if strings.HasPrefix(strings.TrimSpace(c.device), "-") {
		return c, fmt.Errorf("expected receiver, not an option")
	}
	if strings.TrimSpace(c.device) == "" {
		return c, fmt.Errorf("device is required")
	}
	if n, ok := integer(cfg["listen_seconds"]); ok {
		if n < 2 || n > 3600 {
			return c, fmt.Errorf("listen_seconds must be between 2 and 3600")
		}
		c.window = time.Duration(n) * time.Second
	}
	raw, ok := cfg["meters"].([]any)
	if !ok || len(raw) == 0 {
		return c, fmt.Errorf("meters must be a non-empty array")
	}
	seen := map[string]bool{}
	for i, item := range raw {
		m, ok := item.(map[string]any)
		if !ok {
			return c, fmt.Errorf("meters[%d] must be an object", i)
		}
		id, driver := strings.TrimSpace(stringValue(m["id"])), strings.TrimSpace(stringValue(m["driver"]))
		for _, arg := range []string{id, driver, strings.TrimSpace(stringValue(m["name"]))} {
			if strings.HasPrefix(arg, "-") {
				return c, fmt.Errorf("meter options not allowed")
			}
		}
		if id == "" || driver == "" {
			return c, fmt.Errorf("meters[%d] requires id and driver", i)
		}
		if strings.ContainsAny(id+driver, " \t\r\n") {
			return c, fmt.Errorf("meters[%d] id and driver cannot contain whitespace", i)
		}
		if seen[id] {
			return c, fmt.Errorf("duplicate meter id %q", id)
		}
		seen[id] = true
		key := strings.TrimSpace(stringValue(m["key"]))
		if key == "" {
			key = "NOKEY"
		}
		if key != "NOKEY" && (len(key) != 32 || !isHex(key)) {
			return c, fmt.Errorf("meters[%d].key must be NOKEY or 32 hexadecimal characters", i)
		}
		c.meters = append(c.meters, meterConfig{name: strings.TrimSpace(stringValue(m["name"])), driver: driver, id: id, key: key})
	}
	return c, nil
}

// runDecoder invokes wmbusmeters using its documented positional meter syntax
// and consumes its JSON-lines readings. It stops after the configured window.
func runDecoder(ctx context.Context, c omsConfig) (map[string]map[string]any, error) {
	device := c.device
	var telegram []byte
	if strings.HasPrefix(device, "tcp://") {
		address := strings.TrimPrefix(device, "tcp://")
		conn, err := (&net.Dialer{Timeout: c.window}).DialContext(ctx, "tcp", address)
		if err != nil {
			return nil, fmt.Errorf("connect wM-Bus network bridge: %w", err)
		}
		defer conn.Close()
		_ = conn.SetReadDeadline(time.Now().Add(c.window))
		line, err := bufio.NewReader(conn).ReadBytes('\n')
		if err != nil {
			return nil, fmt.Errorf("read wM-Bus telegram: %w", err)
		}
		telegram = []byte(strings.TrimSpace(string(line)) + "\n")
		device = "stdin:hex"
	}
	args := []string{"--format=json", fmt.Sprintf("--exitafter=%s", c.window), device}
	for _, m := range c.meters {
		name := m.name
		if name == "" {
			name = m.id
		}
		args = append(args, name, m.driver, m.id, m.key)
	}
	cmd := exec.CommandContext(ctx, c.decoder, args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	var stdin io.WriteCloser
	if len(telegram) > 0 {
		stdin, err = cmd.StdinPipe()
		if err != nil {
			return nil, err
		}
	}
	if err = cmd.Start(); err != nil {
		return nil, fmt.Errorf("start wmbusmeters %q: %w", c.decoder, err)
	}
	if stdin != nil {
		_, writeErr := stdin.Write(telegram)
		closeErr := stdin.Close()
		if writeErr != nil {
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
			return nil, fmt.Errorf("feed wM-Bus telegram: %w", writeErr)
		}
		if closeErr != nil {
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
			return nil, fmt.Errorf("close wmbusmeters input: %w", closeErr)
		}
	}
	rows := map[string]map[string]any{}
	s := bufio.NewScanner(stdout)
	s.Buffer(make([]byte, 4096), 1024*1024)
	for s.Scan() {
		line := bytes.TrimSpace(s.Bytes())
		if len(line) == 0 {
			continue
		}
		var row map[string]any
		if e := json.Unmarshal(line, &row); e != nil {
			continue
		} // informational stdout from older builds is ignored
		id := stringValue(row["id"])
		if id == "" {
			continue
		}
		for _, m := range c.meters {
			if m.id == id {
				delete(row, "id")
				rows[id] = row
				break
			}
		}
	}
	scanErr := s.Err()
	waitErr := cmd.Wait()
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if scanErr != nil {
		return nil, fmt.Errorf("read wmbusmeters output: %w", scanErr)
	}
	if waitErr != nil && len(rows) == 0 {
		detail := strings.TrimSpace(stderr.String())
		if detail != "" {
			return nil, fmt.Errorf("wmbusmeters failed: %s: %w", detail, waitErr)
		}
		return nil, fmt.Errorf("wmbusmeters failed: %w", waitErr)
	}
	return rows, nil
}

func stringValue(v any) string { s, _ := v.(string); return s }
func integer(v any) (int, bool) {
	switch n := v.(type) {
	case int:
		return n, true
	case int64:
		return int(n), true
	case float64:
		if n == float64(int(n)) {
			return int(n), true
		}
	}
	return 0, false
}
func isHex(s string) bool {
	for _, r := range s {
		if !(r >= '0' && r <= '9' || r >= 'a' && r <= 'f' || r >= 'A' && r <= 'F') {
			return false
		}
	}
	return true
}
