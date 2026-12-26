package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"sort"
	"strings"
	"time"
)

const defaultSignalKTimeout = 8 * time.Second

// Schema describes a Signal K server access point. The server is expected to
// expose the standard read-only full-model REST endpoint.
func Schema() map[string]any {
	return map[string]any{
		"type":     "object",
		"title":    "Signal K 接入点",
		"required": []string{"signal_k_url"},
		"properties": map[string]any{
			"signal_k_url": map[string]any{
				"type": "string", "title": "Signal K 服务地址",
				"description": "例如 http://192.168.1.10:3000。需可访问 /signalk/v1/api/vessels。",
			},
			"bearer_token": map[string]any{
				"type": "string", "title": "访问令牌", "format": "password",
				"description": "Signal K 服务启用认证时填写。",
			},
			"timeout_seconds": map[string]any{
				"type": "integer", "title": "请求超时（秒）", "minimum": 1, "maximum": 60,
				"default": 8,
			},
		},
	}
}

// Discover returns Signal K vessel identifiers unchanged so the runtime can
// persist them as remote_id and use the same identifier for later collection.
func Discover(ctx context.Context, cfg map[string]any) ([]Device, error) {
	vessels, err := fetchVessels(ctx, cfg)
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(vessels))
	for id := range vessels {
		if strings.TrimSpace(id) == "" {
			return nil, errors.New("Signal K returned a vessel with an empty identifier")
		}
		ids = append(ids, id)
	}
	// Deterministic order makes discovery reproducible for the same server state.
	sort.Strings(ids)
	devices := make([]Device, 0, len(ids))
	for _, id := range ids {
		vessel, ok := vessels[id].(map[string]any)
		if !ok {
			return nil, fmt.Errorf("Signal K vessel %q is not an object", id)
		}
		name, _ := vessel["name"].(string)
		name = strings.TrimSpace(name)
		if name == "" {
			name = id
		}
		devices = append(devices, Device{ID: id, Name: name, Description: "Signal K 船舶 " + id})
	}
	return devices, nil
}

// Collect reads the current full Signal K vessel tree and returns selected
// navigation values keyed by the exact stable vessel IDs returned by Discover.
func Collect(ctx context.Context, cfg map[string]any) (map[string]map[string]any, error) {
	vessels, err := fetchVessels(ctx, cfg)
	if err != nil {
		return nil, err
	}
	out := make(map[string]map[string]any, len(vessels))
	for id, raw := range vessels {
		vessel, ok := raw.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("Signal K vessel %q is not an object", id)
		}
		data := navigationTelemetry(vessel)
		if len(data) > 0 {
			out[id] = data
		}
	}
	return out, nil
}

func fetchVessels(ctx context.Context, cfg map[string]any) (map[string]any, error) {
	base := strings.TrimSpace(value(cfg, "signal_k_url"))
	u, err := url.Parse(base)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, errors.New("signal_k_url must be an absolute http or https URL")
	}
	if u.RawQuery != "" || u.Fragment != "" {
		return nil, errors.New("signal_k_url must not include a query or fragment")
	}
	u.Path = path.Join("/", u.Path, "signalk/v1/api/vessels")
	if strings.HasSuffix(base, "/") && !strings.HasSuffix(u.Path, "/") {
		u.Path += "/"
	}

	client := &http.Client{Timeout: configuredTimeout(cfg)}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, fmt.Errorf("build Signal K request: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	if token := value(cfg, "bearer_token"); token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("request Signal K vessels: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		return nil, fmt.Errorf("Signal K vessels endpoint returned HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20+1))
	if err != nil {
		return nil, fmt.Errorf("read Signal K response: %w", err)
	}
	if len(body) > 8<<20 {
		return nil, errors.New("Signal K response exceeds 8 MiB limit")
	}
	var vessels map[string]any
	if err := json.Unmarshal(body, &vessels); err != nil {
		return nil, fmt.Errorf("decode Signal K vessels response: %w", err)
	}
	if vessels == nil {
		return nil, errors.New("Signal K vessels response must be a JSON object")
	}
	return vessels, nil
}

func configuredTimeout(cfg map[string]any) time.Duration {
	seconds := 8
	switch v := cfg["timeout_seconds"].(type) {
	case float64:
		seconds = int(v)
	case int:
		seconds = v
	case int64:
		seconds = int(v)
	}
	if seconds < 1 {
		seconds = 1
	}
	if seconds > 60 {
		seconds = 60
	}
	return time.Duration(seconds) * time.Second
}

// Signal K full-model leafs wrap payloads as {"value": ...}; accept raw
// values too because gateway/server implementations commonly expose both.
func leafValue(v any) any {
	if object, ok := v.(map[string]any); ok {
		if value, exists := object["value"]; exists {
			return value
		}
	}
	return v
}

func navigationTelemetry(vessel map[string]any) map[string]any {
	navigation, _ := vessel["navigation"].(map[string]any)
	if navigation == nil {
		return nil
	}
	data := map[string]any{}
	if position, ok := leafValue(navigation["position"]).(map[string]any); ok {
		for source, target := range map[string]string{"latitude": "latitude", "longitude": "longitude", "altitude": "altitude_m"} {
			if n, ok := number(position[source]); ok {
				data[target] = n
			}
		}
	}
	for source, target := range map[string]string{
		"speedOverGround":          "speed_over_ground_mps",
		"speedThroughWater":        "speed_through_water_mps",
		"courseOverGroundTrue":     "course_over_ground_true_rad",
		"courseOverGroundMagnetic": "course_over_ground_magnetic_rad",
		"headingTrue":              "heading_true_rad",
		"headingMagnetic":          "heading_magnetic_rad",
		"rateOfTurn":               "rate_of_turn_rad_s",
		"depth":                    "depth_m",
	} {
		if n, ok := number(leafValue(navigation[source])); ok {
			data[target] = n
		}
	}
	return data
}

func number(v any) (float64, bool) {
	switch n := v.(type) {
	case float64:
		return n, true
	case float32:
		return float64(n), true
	case int:
		return float64(n), true
	case int64:
		return float64(n), true
	default:
		return 0, false
	}
}
