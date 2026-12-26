package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"
)

// This driver reads the OpenThread Border Router (OTBR) REST API. It reports
// Thread network membership and router state only. It does not read Matter
// clusters or application-level sensor/actuator telemetry.
func Schema() map[string]any {
	return map[string]any{
		"type":     "object",
		"title":    "OpenThread 边界路由器接入点",
		"required": []string{"endpoint"},
		"properties": map[string]any{
			"endpoint":        map[string]any{"type": "string", "title": "OTBR REST API 地址", "description": "例如 http://otbr-host:8081"},
			"timeout_seconds": map[string]any{"type": "integer", "title": "请求超时（秒）", "default": 8, "minimum": 1, "maximum": 60},
		},
	}
}

func Discover(ctx context.Context, cfg map[string]any) ([]Device, error) {
	items, err := readNodes(ctx, cfg)
	if err != nil {
		return nil, err
	}
	out := make([]Device, 0, len(items))
	for _, item := range items {
		id := stableNodeID(item)
		if id == "" {
			continue
		}
		attrs := item.Attributes
		name := stringValue(attrs["networkName"])
		if name == "" {
			name = stringValue(attrs["name"])
		}
		if name == "" {
			if item.Type == "threadBorderRouter" {
				name = "Thread 边界路由器 " + id
			} else {
				name = "Thread 节点 " + id
			}
		}
		desc := "OpenThread 网络节点状态（不含 Matter 设备遥测）"
		out = append(out, Device{ID: id, Name: name, Description: desc})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

func Collect(ctx context.Context, cfg map[string]any) (map[string]map[string]any, error) {
	items, err := readNodes(ctx, cfg)
	if err != nil {
		return nil, err
	}
	out := make(map[string]map[string]any, len(items))
	for _, item := range items {
		id := stableNodeID(item)
		if id == "" {
			continue
		}
		reading := map[string]any{
			"thread_node_type":          item.Type,
			"thread_status_observed_at": time.Now().UTC().Format(time.RFC3339Nano),
		}
		attrs := item.Attributes
		// Keep only protocol-defined network and node status attributes. This
		// avoids presenting arbitrary OTBR metadata as device telemetry.
		for _, key := range []string{"state", "rloc16", "extAddress", "mlEidIid", "networkName", "extPanId", "routerId", "routerCount", "leaderData", "rlocAddress", "baId", "mode", "version", "ipv6Addresses", "linkLocalAddress", "meshLocalAddress", "partitionId", "channel", "panId"} {
			if v, ok := attrs[key]; ok && v != nil {
				reading["thread_"+lowerCamelToSnake(key)] = v
			}
		}
		out[id] = reading
	}
	return out, nil
}

type otbrDocument struct {
	Data json.RawMessage `json:"data"`
}

type otbrItem struct {
	ID         string         `json:"id"`
	Type       string         `json:"type"`
	Attributes map[string]any `json:"attributes"`
}

func readNodes(ctx context.Context, cfg map[string]any) ([]otbrItem, error) {
	base, err := endpoint(cfg)
	if err != nil {
		return nil, err
	}
	client := &http.Client{Timeout: requestTimeout(cfg)}
	items, devicesErr := getItems(ctx, client, base, "/api/devices")
	if devicesErr == nil && len(items) > 0 {
		return items, nil
	}
	// /api/node is a documented read-only shortcut for the TBR's own device
	// item. Use it when the collection is empty or unavailable.
	nodeItems, nodeErr := getItems(ctx, client, base, "/api/node")
	if nodeErr == nil && len(nodeItems) > 0 {
		return nodeItems, nil
	}
	if devicesErr != nil && nodeErr != nil {
		return nil, fmt.Errorf("OTBR read failed (/api/devices: %v; /api/node: %w)", devicesErr, nodeErr)
	}
	if devicesErr != nil {
		return nil, fmt.Errorf("OTBR device collection unavailable and node fallback empty: %w", devicesErr)
	}
	if nodeErr != nil {
		return nil, fmt.Errorf("OTBR device collection empty and node fallback failed: %w", nodeErr)
	}
	return []otbrItem{}, nil
}

func getItems(ctx context.Context, client *http.Client, base *url.URL, path string) ([]otbrItem, error) {
	u := *base
	u.Path = strings.TrimRight(u.Path, "/") + path
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.api+json, application/json")
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("GET %s: %w", path, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		return nil, fmt.Errorf("GET %s returned HTTP %d", path, resp.StatusCode)
	}
	var doc otbrDocument
	dec := json.NewDecoder(io.LimitReader(resp.Body, 2<<20))
	if err := dec.Decode(&doc); err != nil {
		return nil, fmt.Errorf("decode %s: %w", path, err)
	}
	if len(doc.Data) == 0 || string(doc.Data) == "null" {
		return nil, errors.New("missing JSON:API data")
	}
	var many []otbrItem
	if err := json.Unmarshal(doc.Data, &many); err == nil {
		return filterNodeItems(many), nil
	}
	var one otbrItem
	if err := json.Unmarshal(doc.Data, &one); err != nil {
		return nil, fmt.Errorf("decode %s data as item or item array: %w", path, err)
	}
	return filterNodeItems([]otbrItem{one}), nil
}

func filterNodeItems(items []otbrItem) []otbrItem {
	out := make([]otbrItem, 0, len(items))
	for _, item := range items {
		if item.Type == "threadDevice" || item.Type == "threadBorderRouter" {
			out = append(out, item)
		}
	}
	return out
}

func stableNodeID(item otbrItem) string {
	if v := stringValue(item.Attributes["extAddress"]); v != "" {
		return strings.ToLower(strings.TrimPrefix(v, "0x"))
	}
	return strings.ToLower(strings.TrimSpace(item.ID))
}

func endpoint(cfg map[string]any) (*url.URL, error) {
	raw := strings.TrimSpace(value(cfg, "endpoint"))
	if raw == "" {
		return nil, errors.New("endpoint is required (OTBR REST API base URL)")
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return nil, errors.New("endpoint must be an http(s) OTBR REST API base URL without credentials, query, or fragment")
	}
	return u, nil
}

func requestTimeout(cfg map[string]any) time.Duration {
	seconds := 8
	switch n := cfg["timeout_seconds"].(type) {
	case int:
		seconds = n
	case int64:
		seconds = int(n)
	case float64:
		seconds = int(n)
	}
	if seconds < 1 || seconds > 60 {
		seconds = 8
	}
	return time.Duration(seconds) * time.Second
}

func stringValue(v any) string {
	s, _ := v.(string)
	return strings.TrimSpace(s)
}

func lowerCamelToSnake(s string) string {
	var b strings.Builder
	for i, r := range s {
		if r >= 'A' && r <= 'Z' {
			if i > 0 {
				b.WriteByte('_')
			}
			b.WriteRune(r + ('a' - 'A'))
		} else {
			b.WriteRune(r)
		}
	}
	return b.String()
}
