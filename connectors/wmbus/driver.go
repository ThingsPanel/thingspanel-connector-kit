package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strings"
	"time"
)

// Schema describes the local JSONL handoff written by wmbusmeters' shell hook.
func Schema() map[string]any {
	return map[string]any{
		"type":     "object",
		"required": []string{"source_id"},
		"properties": map[string]any{
			"source_id":     map[string]any{"type": "string", "minLength": 1, "title": "接入点唯一编号", "description": "同一接收器保持不变，不同接收器使用不同值"},
			"readings_file": map[string]any{"type": "string", "minLength": 1, "title": "wmbusmeters JSONL 文件", "description": "wmbusmeters shell hook 持续追加 --format=json 输出的路径，连接器容器内必须可读"},
			"endpoint":      map[string]any{"type": "string", "title": "wmbusmeters JSONL 流地址", "description": "可选 HTTP(S) 地址，返回 wmbusmeters --format=json 的 JSON Lines 输出"},
		},
	}
}

// Discover returns meters represented in the latest valid wmbusmeters JSONL rows.
func Discover(ctx context.Context, cfg map[string]any) ([]Device, error) {
	rows, err := readMeters(ctx, cfg)
	if err != nil {
		return nil, err
	}
	out := make([]Device, 0, len(rows))
	for id, row := range rows {
		name := firstString(row, "name", "meter", "media")
		if name == "" {
			name = "Wireless M-Bus " + id
		}
		description := "Wireless M-Bus meter"
		if v := firstString(row, "meter", "media"); v != "" && v != name {
			description += "; " + v
		}
		if v := firstString(row, "device"); v != "" {
			description += "; receiver " + v
		}
		out = append(out, Device{ID: id, Name: name, Description: description})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

// Collect returns the latest decoded telemetry row for every stable meter ID.
func Collect(ctx context.Context, cfg map[string]any) (map[string]map[string]any, error) {
	return readMeters(ctx, cfg)
}

func readMeters(ctx context.Context, cfg map[string]any) (map[string]map[string]any, error) {
	path := strings.TrimSpace(stringValue(cfg, "readings_file"))
	endpoint := strings.TrimSpace(stringValue(cfg, "endpoint"))
	if strings.TrimSpace(stringValue(cfg, "source_id")) == "" {
		return nil, fmt.Errorf("source_id is required")
	}
	if path == "" && endpoint == "" {
		return nil, fmt.Errorf("readings_file or endpoint is required")
	}
	var input io.ReadCloser
	if endpoint != "" {
		u, err := url.Parse(endpoint)
		if err != nil || u.Hostname() == "" || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
			return nil, fmt.Errorf("endpoint must be an http(s) URL without credentials, query, or fragment")
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
		if err != nil {
			return nil, fmt.Errorf("build readings request: %w", err)
		}
		resp, err := (&http.Client{Timeout: 3 * time.Second}).Do(req)
		if err != nil {
			return nil, fmt.Errorf("fetch wmbusmeters JSONL: %w", err)
		}
		if resp.StatusCode != http.StatusOK {
			resp.Body.Close()
			return nil, fmt.Errorf("fetch wmbusmeters JSONL: HTTP %d", resp.StatusCode)
		}
		input = resp.Body
	} else {
		f, err := os.Open(path)
		if err != nil {
			return nil, fmt.Errorf("open wmbusmeters JSONL file: %w", err)
		}
		input = f
	}
	defer input.Close()
	rows := map[string]map[string]any{}
	scanner := bufio.NewScanner(input)
	scanner.Buffer(make([]byte, 64*1024), 4*1024*1024)
	for scanner.Scan() {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var row map[string]any
		decoder := json.NewDecoder(strings.NewReader(line))
		decoder.UseNumber()
		if err := decoder.Decode(&row); err != nil {
			continue // wmbusmeters logs may share a file if stdout/stderr were combined.
		}
		id := stableMeterID(row["id"])
		if id == "" {
			continue
		}
		rows[id] = row
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("read wmbusmeters JSONL file: %w", err)
	}
	return rows, nil
}

func stableMeterID(v any) string {
	switch x := v.(type) {
	case string:
		return strings.TrimSpace(x)
	case json.Number:
		return x.String()
	default:
		return ""
	}
}

func firstString(row map[string]any, keys ...string) string {
	for _, key := range keys {
		if s, ok := row[key].(string); ok && strings.TrimSpace(s) != "" {
			return strings.TrimSpace(s)
		}
	}
	return ""
}

func stringValue(m map[string]any, key string) string {
	s, _ := m[key].(string)
	return s
}
