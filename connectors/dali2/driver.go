package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"
)

// This connector speaks the documented four-byte TCP protocol of onitake/daliserver.
// The server itself drives a Tridonic DALI USB adapter. DALI short addresses are
// encoded in the address byte as (shortAddress << 1) | 1 for gear commands.
const (
	daliServerProtocol = 2
	daliQueryStatus    = 0x90
	daliQueryActual    = 0xA0
	maxShortAddress    = 63
)

type bridgeConfig struct {
	host       string
	port       int
	timeout    time.Duration
	maxAddress int
}

func Schema() map[string]any {
	return map[string]any{
		"type": "object", "title": "DALI-2 接入点",
		"required": []string{"bridge_host", "source_id"},
		"properties": map[string]any{
			"bridge_host":       map[string]any{"type": "string", "title": "daliserver 地址", "description": "运行 daliserver 的主机名或 IP"},
			"bridge_port":       map[string]any{"type": "integer", "title": "daliserver TCP 端口", "default": 55825, "minimum": 1, "maximum": 65535},
			"source_id":         map[string]any{"type": "string", "title": "接入点唯一编号", "description": "同一 DALI 总线保持固定，不同总线使用不同值"},
			"timeout_ms":        map[string]any{"type": "integer", "title": "单次查询超时（毫秒）", "default": 1200, "minimum": 100, "maximum": 10000},
			"max_short_address": map[string]any{"type": "integer", "title": "扫描到的最大短地址", "default": 63, "minimum": 0, "maximum": 63},
		},
	}
}

func parseBridgeConfig(cfg map[string]any) (bridgeConfig, error) {
	host := strings.TrimSpace(value(cfg, "bridge_host"))
	if host == "" {
		return bridgeConfig{}, errors.New("bridge_host is required")
	}
	port, err := intConfig(cfg, "bridge_port", 55825)
	if err != nil || port < 1 || port > 65535 {
		return bridgeConfig{}, errors.New("bridge_port must be an integer from 1 to 65535")
	}
	timeoutMS, err := intConfig(cfg, "timeout_ms", 1200)
	if err != nil || timeoutMS < 100 || timeoutMS > 10000 {
		return bridgeConfig{}, errors.New("timeout_ms must be an integer from 100 to 10000")
	}
	maxAddress, err := intConfig(cfg, "max_short_address", maxShortAddress)
	if err != nil || maxAddress < 0 || maxAddress > maxShortAddress {
		return bridgeConfig{}, errors.New("max_short_address must be an integer from 0 to 63")
	}
	return bridgeConfig{host: host, port: port, timeout: time.Duration(timeoutMS) * time.Millisecond, maxAddress: maxAddress}, nil
}

func intConfig(cfg map[string]any, key string, fallback int) (int, error) {
	v, ok := cfg[key]
	if !ok {
		return fallback, nil
	}
	switch n := v.(type) {
	case int:
		return n, nil
	case int64:
		return int(n), nil
	case float64:
		if n != float64(int(n)) {
			return 0, fmt.Errorf("%s must be an integer", key)
		}
		return int(n), nil
	case json.Number:
		return strconv.Atoi(n.String())
	default:
		return 0, fmt.Errorf("%s must be an integer", key)
	}
}

// daliCommand issues one documented daliserver v2 request. Status 0 means the
// transfer completed without a backward response, status 1 carries the response,
// and status 255 indicates a transfer error.
func daliCommand(ctx context.Context, cfg bridgeConfig, shortAddress byte, command byte) (byte, bool, error) {
	address := (shortAddress << 1) | 1
	dialer := net.Dialer{Timeout: cfg.timeout}
	conn, err := dialer.DialContext(ctx, "tcp", net.JoinHostPort(cfg.host, strconv.Itoa(cfg.port)))
	if err != nil {
		return 0, false, fmt.Errorf("connect daliserver %s:%d: %w", cfg.host, cfg.port, err)
	}
	defer conn.Close()
	deadline := time.Now().Add(cfg.timeout)
	if d, ok := ctx.Deadline(); ok && d.Before(deadline) {
		deadline = d
	}
	if err := conn.SetDeadline(deadline); err != nil {
		return 0, false, err
	}
	if _, err := conn.Write([]byte{daliServerProtocol, 0, address, command}); err != nil {
		return 0, false, fmt.Errorf("write daliserver request: %w", err)
	}
	var response [4]byte
	if _, err := readFull(conn, response[:]); err != nil {
		return 0, false, fmt.Errorf("read daliserver response: %w", err)
	}
	if response[0] != daliServerProtocol || response[3] != 0 {
		return 0, false, fmt.Errorf("invalid daliserver response header version=%d padding=%d", response[0], response[3])
	}
	switch response[1] {
	case 0:
		return 0, false, nil
	case 1:
		return response[2], true, nil
	case 255:
		return 0, false, fmt.Errorf("daliserver reports DALI transfer error at short address %d", shortAddress)
	default:
		return 0, false, fmt.Errorf("unexpected daliserver status %d", response[1])
	}
}

func readFull(conn net.Conn, p []byte) (int, error) {
	n := 0
	for n < len(p) {
		k, err := conn.Read(p[n:])
		n += k
		if err != nil {
			return n, err
		}
		if k == 0 {
			return n, errors.New("connection closed before full response")
		}
	}
	return n, nil
}

func Discover(ctx context.Context, cfg map[string]any) ([]Device, error) {
	bridge, err := parseBridgeConfig(cfg)
	if err != nil {
		return nil, err
	}
	devices := make([]Device, 0)
	for address := 0; address <= bridge.maxAddress; address++ {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		_, present, err := daliCommand(ctx, bridge, byte(address), daliQueryStatus)
		if err != nil {
			return nil, fmt.Errorf("discover short address %d: %w", address, err)
		}
		if present {
			id := fmt.Sprintf("short-%02d", address)
			devices = append(devices, Device{ID: id, Name: fmt.Sprintf("DALI gear %d", address), Description: fmt.Sprintf("DALI control gear short address %d", address)})
		}
	}
	return devices, nil
}

func Collect(ctx context.Context, cfg map[string]any) (map[string]map[string]any, error) {
	bridge, err := parseBridgeConfig(cfg)
	if err != nil {
		return nil, err
	}
	out := make(map[string]map[string]any)
	for address := 0; address <= bridge.maxAddress; address++ {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		status, present, err := daliCommand(ctx, bridge, byte(address), daliQueryStatus)
		if err != nil {
			return nil, fmt.Errorf("query status at short address %d: %w", address, err)
		}
		if !present {
			continue
		}
		level, hasLevel, err := daliCommand(ctx, bridge, byte(address), daliQueryActual)
		if err != nil {
			return nil, fmt.Errorf("query actual level at short address %d: %w", address, err)
		}
		id := fmt.Sprintf("short-%02d", address)
		metrics := map[string]any{
			"short_address":         address,
			"gear_failure":          status&0x80 != 0,
			"lamp_failure":          status&0x40 != 0,
			"lamp_on":               status&0x20 != 0,
			"limit_error":           status&0x10 != 0,
			"fade_running":          status&0x08 != 0,
			"reset_state":           status&0x04 != 0,
			"missing_short_address": status&0x02 != 0,
			"power_failure":         status&0x01 != 0,
		}
		if hasLevel {
			metrics["actual_level_raw"] = int(level)
			metrics["actual_level_percent"] = float64(level) * 100 / 254
		}
		out[id] = metrics
	}
	return out, nil
}
