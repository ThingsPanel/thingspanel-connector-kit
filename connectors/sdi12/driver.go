package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"
)

const defaultSDI12Addresses = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz"

// Schema describes one serial-to-TCP SDI-12 access point. The bridge endpoint
// must transparently carry SDI-12 commands and responses, including wake-up
// timing and electrical conversion on the sensor side.
func Schema() map[string]any {
	return map[string]any{
		"type":     "object",
		"required": []any{"bridge_host", "bridge_port"},
		"properties": map[string]any{
			"bridge_host":         map[string]any{"type": "string", "title": "SDI-12 串口桥主机"},
			"bridge_port":         map[string]any{"type": "integer", "title": "串口桥 TCP 端口", "minimum": 1, "maximum": 65535},
			"addresses":           map[string]any{"type": "string", "title": "扫描地址（留空扫描全部合法地址）", "default": defaultSDI12Addresses},
			"response_timeout_ms": map[string]any{"type": "integer", "title": "单条命令响应超时（毫秒）", "default": 250, "minimum": 20, "maximum": 10000},
		},
		"additionalProperties": false,
	}
}

// Discover probes each configured SDI-12 address with the standard acknowledge
// active command. The address is the stable remote ID used for later collection.
func Discover(ctx context.Context, cfg map[string]any) ([]Device, error) {
	c, err := newSDI12Client(ctx, cfg)
	if err != nil {
		return nil, err
	}
	defer c.close()
	var devices []Device
	for _, address := range c.addresses {
		response, err := c.command(ctx, string(address)+"!")
		if err != nil {
			if isTimeout(err) {
				continue
			}
			return nil, err
		}
		if response != string(address) {
			continue
		}
		name := "SDI-12 sensor " + string(address)
		if identification, idErr := c.command(ctx, string(address)+"I!"); idErr == nil {
			if parsed := identificationName(string(address), identification); parsed != "" {
				name = parsed
			}
		}
		devices = append(devices, Device{ID: string(address), Name: name, Description: "SDI-12 地址 " + string(address)})
	}
	return devices, nil
}

// Collect runs the standard M/D measurement sequence for each discovered
// sensor and emits stable value_1..value_n telemetry fields.
func Collect(ctx context.Context, cfg map[string]any) (map[string]map[string]any, error) {
	c, err := newSDI12Client(ctx, cfg)
	if err != nil {
		return nil, err
	}
	defer c.close()
	readings := make(map[string]map[string]any)
	for _, address := range c.addresses {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if _, err := c.command(ctx, string(address)+"!"); err != nil {
			if isTimeout(err) {
				continue
			}
			return nil, err
		}
		response, err := c.command(ctx, string(address)+"M!")
		if err != nil {
			if isTimeout(err) {
				continue
			}
			return nil, err
		}
		wait, count, err := parseMeasurementResponse(string(address), response)
		if err != nil {
			return nil, fmt.Errorf("SDI-12 address %q measurement response: %w", address, err)
		}
		if count == 0 {
			readings[string(address)] = map[string]any{}
			continue
		}
		if err := waitContext(ctx, wait); err != nil {
			return nil, err
		}
		values := make([]float64, 0, count)
		for d := 0; len(values) < count && d <= 9; d++ {
			data, err := c.command(ctx, fmt.Sprintf("%sD%d!", string(address), d))
			if err != nil {
				return nil, fmt.Errorf("SDI-12 address %q D%d response: %w", address, d, err)
			}
			parsed, err := parseDataResponse(string(address), data)
			if err != nil {
				return nil, fmt.Errorf("SDI-12 address %q D%d response: %w", address, d, err)
			}
			values = append(values, parsed...)
		}
		if len(values) != count {
			return nil, fmt.Errorf("SDI-12 address %q announced %d values but returned %d", address, count, len(values))
		}
		data := make(map[string]any, len(values))
		for i, value := range values {
			data[fmt.Sprintf("value_%d", i+1)] = value
		}
		readings[string(address)] = data
	}
	return readings, nil
}

type sdi12Client struct {
	conn      net.Conn
	reader    *bufio.Reader
	timeout   time.Duration
	addresses []rune
}

func newSDI12Client(ctx context.Context, cfg map[string]any) (*sdi12Client, error) {
	host := value(cfg, "bridge_host")
	port := configInt(cfg, "bridge_port", 0)
	if host == "" || port < 1 || port > 65535 {
		return nil, fmt.Errorf("bridge_host and bridge_port (1..65535) are required")
	}
	addressesRaw := value(cfg, "addresses")
	if addressesRaw == "" {
		addressesRaw = defaultSDI12Addresses
	}
	seen := map[rune]bool{}
	addresses := make([]rune, 0, len(addressesRaw))
	for _, r := range addressesRaw {
		if !strings.ContainsRune(defaultSDI12Addresses, r) {
			return nil, fmt.Errorf("invalid SDI-12 address %q", r)
		}
		if !seen[r] {
			seen[r] = true
			addresses = append(addresses, r)
		}
	}
	if len(addresses) == 0 {
		return nil, fmt.Errorf("addresses must contain at least one SDI-12 address")
	}
	timeout := time.Duration(configInt(cfg, "response_timeout_ms", 250)) * time.Millisecond
	if timeout < 20*time.Millisecond || timeout > 10*time.Second {
		return nil, fmt.Errorf("response_timeout_ms must be between 20 and 10000")
	}
	conn, err := (&net.Dialer{Timeout: timeout}).DialContext(ctx, "tcp", net.JoinHostPort(host, strconv.Itoa(port)))
	if err != nil {
		return nil, fmt.Errorf("connect SDI-12 serial bridge: %w", err)
	}
	return &sdi12Client{conn: conn, reader: bufio.NewReader(conn), timeout: timeout, addresses: addresses}, nil
}

func (c *sdi12Client) close() { _ = c.conn.Close() }

func (c *sdi12Client) command(ctx context.Context, command string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	deadline := time.Now().Add(c.timeout)
	if d, ok := ctx.Deadline(); ok && d.Before(deadline) {
		deadline = d
	}
	if err := c.conn.SetDeadline(deadline); err != nil {
		return "", err
	}
	if _, err := c.conn.Write([]byte(command + "\r\n")); err != nil {
		return "", fmt.Errorf("write %q: %w", command, err)
	}
	line, err := c.reader.ReadString('\n')
	if err != nil {
		return "", fmt.Errorf("read response to %q: %w", command, err)
	}
	line = strings.TrimSuffix(strings.TrimSuffix(line, "\n"), "\r")
	if line == "" {
		return "", fmt.Errorf("empty response to %q", command)
	}
	return line, nil
}

func parseMeasurementResponse(address, response string) (time.Duration, int, error) {
	if !strings.HasPrefix(response, address) || len(response) != 5 {
		return 0, 0, fmt.Errorf("expected %q followed by three time digits and a value count, got %q", address, response)
	}
	seconds, err1 := strconv.Atoi(response[1:4])
	count, err2 := strconv.Atoi(response[4:5])
	if err1 != nil || err2 != nil || count < 0 || count > 9 {
		return 0, 0, fmt.Errorf("invalid measurement time or value count in %q", response)
	}
	return time.Duration(seconds) * time.Second, count, nil
}

func parseDataResponse(address, response string) ([]float64, error) {
	if !strings.HasPrefix(response, address) {
		return nil, fmt.Errorf("expected address %q, got %q", address, response)
	}
	payload := response[len(address):]
	if payload == "" {
		return nil, nil
	}
	values := make([]float64, 0, 4)
	for len(payload) > 0 {
		if payload[0] != '+' && payload[0] != '-' {
			return nil, fmt.Errorf("expected signed SDI-12 numeric value in %q", payload)
		}
		end := 1
		for end < len(payload) && payload[end] != '+' && payload[end] != '-' {
			end++
		}
		value, err := strconv.ParseFloat(payload[:end], 64)
		if err != nil {
			return nil, fmt.Errorf("invalid numeric value %q: %w", payload[:end], err)
		}
		values = append(values, value)
		payload = payload[end:]
	}
	return values, nil
}

func identificationName(address, response string) string {
	if !strings.HasPrefix(response, address) || len(response) < 12 {
		return ""
	}
	// SDI-12 identification is address, compatibility, vendor, model, version,
	// serial and optional extra text, in fixed-width fields.
	vendor := strings.TrimSpace(response[2:10])
	model := strings.TrimSpace(response[10:16])
	serial := ""
	if len(response) > 19 {
		serial = strings.TrimSpace(response[19:])
	}
	parts := []string{}
	for _, part := range []string{vendor, model, serial} {
		if part != "" {
			parts = append(parts, part)
		}
	}
	if len(parts) == 0 {
		return ""
	}
	return "SDI-12 " + strings.Join(parts, " ") + " (" + address + ")"
}

func configInt(cfg map[string]any, key string, fallback int) int {
	switch n := cfg[key].(type) {
	case int:
		return n
	case int32:
		return int(n)
	case int64:
		return int(n)
	case float64:
		return int(n)
	case json.Number:
		v, err := strconv.Atoi(string(n))
		if err == nil {
			return v
		}
	}
	return fallback
}

func isTimeout(err error) bool {
	var netErr net.Error
	return errors.As(err, &netErr) && netErr.Timeout()
}

func waitContext(ctx context.Context, wait time.Duration) error {
	if wait <= 0 {
		return ctx.Err()
	}
	timer := time.NewTimer(wait)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
