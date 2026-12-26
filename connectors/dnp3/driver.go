package main

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net"
	"strconv"
	"strings"
	"time"

	"github.com/otfabric/go-dnp3/app"
	"github.com/otfabric/go-dnp3/client"
	"github.com/otfabric/go-dnp3/link"
)

// Schema describes one TCP outstation. The runtime adds source_id.
func Schema() map[string]any {
	return map[string]any{
		"type": "object", "title": "DNP3 TCP 主站（只读静态输入）",
		"required": []string{"endpoint"},
		"properties": map[string]any{
			"endpoint":           map[string]any{"type": "string", "title": "从站地址 host:port，例如 127.0.0.1:20000"},
			"master_address":     map[string]any{"type": "integer", "title": "主站链路地址", "default": 1, "minimum": 0, "maximum": 65519},
			"outstation_address": map[string]any{"type": "integer", "title": "从站链路地址", "default": 10, "minimum": 0, "maximum": 65519},
			"timeout_ms":         map[string]any{"type": "integer", "title": "单次连接及采集总超时（毫秒）", "default": 5000, "minimum": 100, "maximum": 12000},
		},
	}
}

type accessConfig struct {
	endpoint           string
	master, outstation link.Address
	timeout            time.Duration
}

func integerOption(cfg map[string]any, key string, fallback, low, high int) (int, error) {
	v, exists := cfg[key]
	if !exists {
		return fallback, nil
	}
	var n float64
	switch v := v.(type) {
	case int:
		n = float64(v)
	case int64:
		n = float64(v)
	case float64:
		n = v
	case json.Number:
		var err error
		n, err = v.Float64()
		if err != nil {
			return 0, fmt.Errorf("%s must be an integer", key)
		}
	default:
		return 0, fmt.Errorf("%s must be an integer", key)
	}
	if math.IsNaN(n) || math.IsInf(n, 0) || n != math.Trunc(n) || n < float64(low) || n > float64(high) {
		return 0, fmt.Errorf("%s must be an integer in %d..%d", key, low, high)
	}
	return int(n), nil
}

func parseAccess(cfg map[string]any) (accessConfig, error) {
	endpoint, _ := cfg["endpoint"].(string)
	endpoint = strings.TrimSpace(endpoint)
	host, port, err := net.SplitHostPort(endpoint)
	if err != nil || strings.TrimSpace(host) == "" {
		return accessConfig{}, fmt.Errorf("endpoint must be host:port (IPv6: [address]:port)")
	}
	p, err := strconv.Atoi(port)
	if err != nil || p < 1 || p > 65535 {
		return accessConfig{}, fmt.Errorf("endpoint port must be 1..65535")
	}
	master, err := integerOption(cfg, "master_address", 1, 0, 65519)
	if err != nil {
		return accessConfig{}, err
	}
	outstation, err := integerOption(cfg, "outstation_address", 10, 0, 65519)
	if err != nil {
		return accessConfig{}, err
	}
	if master == outstation {
		return accessConfig{}, fmt.Errorf("master_address and outstation_address must differ")
	}
	timeout, err := integerOption(cfg, "timeout_ms", 5000, 100, 12000)
	if err != nil {
		return accessConfig{}, err
	}
	return accessConfig{endpoint, link.Address(master), link.Address(outstation), time.Duration(timeout) * time.Millisecond}, nil
}

func (c accessConfig) id() string { return fmt.Sprintf("outstation:%d", c.outstation) }

// Discover verifies a real class-0 response before returning the physical
// outstation. Point indexes are telemetry keys, not separate platform devices.
func Discover(ctx context.Context, cfg map[string]any) ([]Device, error) {
	c, data, err := readInputs(ctx, cfg)
	if err != nil {
		return nil, err
	}
	return []Device{{ID: c.id(), Name: fmt.Sprintf("DNP3 从站 %d", c.outstation), Description: fmt.Sprintf("DNP3 TCP %s；静态模拟量及二进制输入；%d 个输入点", c.endpoint, len(data)/4)}}, nil
}

func Collect(ctx context.Context, cfg map[string]any) (map[string]map[string]any, error) {
	c, data, err := readInputs(ctx, cfg)
	if err != nil {
		return nil, err
	}
	return map[string]map[string]any{c.id(): data}, nil
}

func readInputs(ctx context.Context, cfg map[string]any) (accessConfig, map[string]any, error) {
	cfgParsed, err := parseAccess(cfg)
	if err != nil {
		return accessConfig{}, nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, cfgParsed.timeout)
	defer cancel()
	c, err := client.Dial(ctx, cfgParsed.endpoint,
		client.WithAddresses(cfgParsed.master, cfgParsed.outstation),
		client.WithResponseTimeout(cfgParsed.timeout),
		// Keep this connector read-only: no restart-clear WRITE, startup
		// unsolicited changes, time sync or automatic event/integrity polls.
		client.WithAutoClearRestart(false), client.WithAutoIntegrity(false),
	)
	if err != nil {
		return cfgParsed, nil, fmt.Errorf("DNP3 connect: %w", err)
	}
	defer c.Close()
	res, err := c.Read(ctx, app.ClassHeaders(0)...)
	if err != nil {
		return cfgParsed, nil, fmt.Errorf("DNP3 class-0 read: %w", err)
	}
	data, err := inputTelemetry(res.Measurements())
	return cfgParsed, data, err
}

func inputTelemetry(ms []client.Measurement) (map[string]any, error) {
	data := map[string]any{}
	for _, m := range ms {
		if m.Event {
			continue
		}
		var key string
		var val any
		var flags app.Flags
		var flagsPresent bool
		switch v := m.Value.(type) {
		case app.Analog:
			if m.GV.Group() != 30 {
				continue
			}
			if math.IsNaN(v.Value) || math.IsInf(v.Value, 0) {
				return nil, fmt.Errorf("DNP3 analog input %d is not finite", m.Index)
			}
			key, val, flags = fmt.Sprintf("analog_input_%d", m.Index), v.Value, v.Flags
			flagsPresent = m.GV.Variation() != 3 && m.GV.Variation() != 4
		case app.Binary:
			if m.GV.Group() != 1 {
				continue
			}
			key, val, flags = fmt.Sprintf("binary_input_%d", m.Index), v.Value, v.Flags
			flagsPresent = m.GV.Variation() != 1
		default:
			continue
		}
		if _, exists := data[key]; exists {
			return nil, fmt.Errorf("DNP3 duplicate static input %s", key)
		}
		if len(data)/4 >= 4096 {
			return nil, fmt.Errorf("DNP3 input count exceeds 4096")
		}
		data[key] = val
		data[key+"_flags"] = uint8(flags)
		data[key+"_flags_present"] = flagsPresent
		data[key+"_variation"] = m.GV.Variation()
	}
	if len(data) == 0 {
		return nil, fmt.Errorf("DNP3 class-0 response contains no supported static inputs (groups 1/30)")
	}
	return data, nil
}
