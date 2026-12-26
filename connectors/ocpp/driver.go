package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"
)

// Schema describes one bridge, never a particular charge point.
func Schema() map[string]any {
	return map[string]any{"type": "object", "required": []string{"bridge_url", "api_token"}, "properties": map[string]any{
		"bridge_url": map[string]any{"type": "string", "title": "OCPP 桥接服务 URL", "default": "http://127.0.0.1:9220"},
		"api_token":  map[string]any{"type": "string", "title": "桥接服务只读令牌", "format": "password"},
	}}
}

func Discover(ctx context.Context, cfg map[string]any) ([]Device, error) {
	s, err := readSnapshot(ctx, cfg)
	if err != nil {
		return nil, err
	}
	out := make([]Device, 0, len(s.Stations))
	for _, st := range s.Stations {
		name := strings.TrimSpace(st.Vendor + " " + st.Model)
		if name == "" {
			name = st.ID
		}
		out = append(out, Device{ID: st.ID, Name: name + " (" + st.ID + ")", Description: "OCPP " + st.Protocol + "; WebSocket identity=" + st.ID})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

func Collect(ctx context.Context, cfg map[string]any) (map[string]map[string]any, error) {
	s, err := readSnapshot(ctx, cfg)
	if err != nil {
		return nil, err
	}
	out := make(map[string]map[string]any, len(s.Stations))
	for _, st := range s.Stations {
		data := clone(st.Telemetry)
		data["ocpp_version"] = st.Protocol
		data["connected"] = st.Connected
		data["last_seen"] = st.LastSeen.UTC().Format(time.RFC3339Nano)
		data["age_seconds"] = max(0, time.Since(st.LastSeen).Seconds())
		out[st.ID] = data
	}
	return out, nil
}

func readSnapshot(ctx context.Context, cfg map[string]any) (snapshot, error) {
	var out snapshot
	u, err := url.Parse(value(cfg, "bridge_url"))
	if err != nil || u == nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Path != "" && u.Path != "/") {
		return out, fmt.Errorf("bridge_url must be an http(s) origin without credentials, path or query")
	}
	token := value(cfg, "api_token")
	if token == "" {
		return out, fmt.Errorf("api_token is required")
	}
	u.Path = snapshotPath
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return out, fmt.Errorf("invalid snapshot request")
	}
	req.Header.Set("Authorization", "Bearer "+token)
	client := &http.Client{Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		return out, fmt.Errorf("OCPP bridge request failed (check address, TLS, or timeout)")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return out, fmt.Errorf("OCPP bridge returned HTTP %d", resp.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, 8*1024*1024+1))
	if err != nil || len(b) > 8*1024*1024 {
		return out, fmt.Errorf("OCPP snapshot unreadable or exceeds 8 MiB")
	}
	if err = json.Unmarshal(b, &out); err != nil {
		return out, fmt.Errorf("invalid OCPP snapshot JSON")
	}
	if out.Version != 1 || out.GeneratedAt.IsZero() || len(out.Stations) > 1024 {
		return out, fmt.Errorf("unsupported OCPP snapshot envelope")
	}
	if age := time.Since(out.GeneratedAt); age > 30*time.Second || age < -30*time.Second {
		return out, fmt.Errorf("OCPP bridge snapshot clock is stale; synchronize clocks")
	}
	seen := map[string]bool{}
	for _, st := range out.Stations {
		if !stationIDPattern.MatchString(st.ID) || seen[st.ID] || versionDirectory(st.Protocol) == "" || st.LastSeen.IsZero() || st.Telemetry == nil {
			return out, fmt.Errorf("invalid or duplicate station in OCPP snapshot")
		}
		seen[st.ID] = true
	}
	return out, nil
}

// Implement Schema, Discover, Collect. See tools/fleet/base/driver.go.
