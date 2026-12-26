package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"sync/atomic"
	"time"
)

const (
	maxZenohResponse = 4 << 20
	maxZenohLine     = 1 << 20
	maxZenohSamples  = 10000
)

// Schema describes one REST access point. The runtime supplies source_id.
func Schema() map[string]any {
	return map[string]any{
		"type": "object", "title": "Zenoh REST 接入点",
		"required": []string{"rest_url", "key_expr"},
		"properties": map[string]any{
			"rest_url":     map[string]any{"type": "string", "title": "官方 REST 地址（仅协议、主机、端口）", "examples": []string{"http://127.0.0.1:8000"}},
			"key_expr":     map[string]any{"type": "string", "title": "资源表达式（无前导斜杠）", "examples": []string{"thingspanel/demo/**"}},
			"mode":         map[string]any{"type": "string", "title": "读取方式", "enum": []string{"query", "subscribe"}, "default": "query"},
			"timeout_ms":   map[string]any{"type": "integer", "title": "单次请求总超时（毫秒）", "minimum": 100, "maximum": 12000, "default": 12000},
			"window_ms":    map[string]any{"type": "integer", "title": "SSE 监听窗口（毫秒，仅 subscribe）", "minimum": 100, "maximum": 10000, "default": 2000},
			"bearer_token": map[string]any{"type": "string", "title": "反向代理 Bearer 凭证（可选）", "writeOnly": true, "format": "password"},
		},
	}
}

type zenohConfig struct {
	endpoint string
	mode     string
	token    string
	timeout  time.Duration
	window   time.Duration
}

type zenohSample struct {
	Key       string          `json:"key"`
	Value     json.RawMessage `json:"value"`
	Encoding  string          `json:"encoding"`
	Timestamp *string         `json:"timestamp"`
	deleted   bool
}

func Discover(ctx context.Context, cfg map[string]any) ([]Device, error) {
	samples, err := readZenoh(ctx, cfg)
	if err != nil {
		return nil, err
	}
	devices := make([]Device, 0, len(samples))
	for _, sample := range samples {
		if !sample.deleted {
			devices = append(devices, Device{ID: sample.Key, Name: sample.Key, Description: "Zenoh resource (" + sample.Encoding + ")"})
		}
	}
	sort.Slice(devices, func(i, j int) bool { return devices[i].ID < devices[j].ID })
	return devices, nil
}

func Collect(ctx context.Context, cfg map[string]any) (map[string]map[string]any, error) {
	samples, err := readZenoh(ctx, cfg)
	if err != nil {
		return nil, err
	}
	out := make(map[string]map[string]any, len(samples))
	for _, sample := range samples {
		data := map[string]any{}
		if !sample.deleted {
			decoder := json.NewDecoder(bytes.NewReader(sample.Value))
			decoder.UseNumber() // Keep large integer payloads exact when the runtime marshals them.
			var payload any
			if err := decoder.Decode(&payload); err != nil {
				return nil, fmt.Errorf("zenoh: invalid sample payload: %w", err)
			}
			if object, ok := payload.(map[string]any); ok {
				if _, collision := object["_zenoh"]; collision {
					return nil, errors.New("zenoh: JSON payload uses reserved telemetry field _zenoh")
				}
				data = object
			} else {
				data["value"] = payload
			}
		}
		metadata := map[string]any{"key": sample.Key, "encoding": sample.Encoding, "deleted": sample.deleted}
		if sample.Timestamp != nil {
			metadata["timestamp"] = *sample.Timestamp
		}
		data["_zenoh"] = metadata
		out[sample.Key] = data
	}
	return out, nil
}

func parseZenohConfig(cfg map[string]any) (zenohConfig, error) {
	var c zenohConfig
	readString := func(key, fallback string) (string, error) {
		v, exists := cfg[key]
		if !exists {
			return fallback, nil
		}
		s, ok := v.(string)
		if !ok {
			return "", fmt.Errorf("zenoh: %s must be a string", key)
		}
		return s, nil
	}
	raw, err := readString("rest_url", "")
	if err != nil {
		return c, err
	}
	u, err := url.Parse(raw)
	if err != nil || u == nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || u.RawFragment != "" || (u.Path != "" && u.Path != "/") || u.Opaque != "" {
		return c, errors.New("zenoh: rest_url must be an http(s) origin without credentials, path, query or fragment")
	}
	key, err := readString("key_expr", "")
	if err != nil {
		return c, err
	}
	// v1.7.2 uses URL.path() directly, without percent-decoding it. Restrict
	// selectors to URL-safe ASCII rather than silently query a different key.
	if key == "" || len(key) > 4096 || strings.HasPrefix(key, "/") || strings.HasSuffix(key, "/") || strings.Contains(key, "//") {
		return c, errors.New("zenoh: key_expr must be a nonempty expression without leading, trailing or repeated slashes")
	}
	for _, char := range key {
		if !strings.ContainsRune("abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789_@./*:$-", char) {
			return c, errors.New("zenoh: key_expr supports URL-safe ASCII letters, digits and _@./*:$- only")
		}
	}
	for _, part := range strings.Split(key, "/") {
		if part == "." || part == ".." {
			return c, errors.New("zenoh: dot path segments are unsupported")
		}
	}
	u.Path = "/" + key
	// Go otherwise escapes wildcard stars as %2A; the REST plugin does not
	// unescape its path before parsing the Zenoh expression.
	u.RawPath = u.Path
	c.endpoint = u.String()
	if c.mode, err = readString("mode", "query"); err != nil {
		return c, err
	}
	if c.mode != "query" && c.mode != "subscribe" {
		return c, errors.New("zenoh: mode must be query or subscribe")
	}
	if c.token, err = readString("bearer_token", ""); err != nil {
		return c, err
	}
	if strings.ContainsAny(c.token, "\r\n") {
		return c, errors.New("zenoh: bearer_token contains a line break")
	}
	ms, err := zenohMilliseconds(cfg, "timeout_ms", 12000, 12000)
	if err != nil {
		return c, err
	}
	c.timeout = time.Duration(ms) * time.Millisecond
	ms, err = zenohMilliseconds(cfg, "window_ms", 2000, 10000)
	if err != nil {
		return c, err
	}
	c.window = time.Duration(ms) * time.Millisecond
	if c.mode == "subscribe" && c.window >= c.timeout {
		return c, errors.New("zenoh: window_ms must be smaller than timeout_ms")
	}
	return c, nil
}

func zenohMilliseconds(cfg map[string]any, name string, fallback, maximum int) (int, error) {
	v, exists := cfg[name]
	if !exists {
		return fallback, nil
	}
	var n int
	switch x := v.(type) {
	case int:
		n = x
	case float64:
		if x < 100 || x > float64(maximum) || x != float64(int(x)) {
			return 0, fmt.Errorf("zenoh: %s must be an integer between 100 and %d", name, maximum)
		}
		n = int(x)
	case json.Number:
		i, err := x.Int64()
		if err != nil || i < 100 || i > int64(maximum) {
			return 0, fmt.Errorf("zenoh: %s must be an integer between 100 and %d", name, maximum)
		}
		n = int(i)
	default:
		return 0, fmt.Errorf("zenoh: %s must be an integer", name)
	}
	if n < 100 || n > maximum {
		return 0, fmt.Errorf("zenoh: %s must be between 100 and %d", name, maximum)
	}
	return n, nil
}

func readZenoh(ctx context.Context, cfg map[string]any) (map[string]zenohSample, error) {
	c, err := parseZenohConfig(cfg)
	if err != nil {
		return nil, err
	}
	callCtx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(callCtx, http.MethodGet, c.endpoint, nil)
	if err != nil {
		return nil, fmt.Errorf("zenoh: create request: %w", err)
	}
	accept := "application/json"
	if c.mode == "subscribe" {
		accept = "text/event-stream"
	}
	req.Header.Set("Accept", accept)
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	// Do not follow redirects to a different resource, HTML login or host.
	client := &http.Client{CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse }}
	response, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("zenoh: REST request failed: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("zenoh: REST returned HTTP %d", response.StatusCode)
	}
	mediaType, _, err := mime.ParseMediaType(response.Header.Get("Content-Type"))
	if err != nil || mediaType != accept {
		return nil, fmt.Errorf("zenoh: expected Content-Type %s", accept)
	}
	if c.mode == "query" {
		return readZenohQuery(response.Body)
	}
	var expired atomic.Bool
	window := time.AfterFunc(c.window, func() { expired.Store(true); cancel() })
	defer window.Stop()
	samples, err := readZenohSSE(response.Body)
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if expired.Load() && (err == nil || errors.Is(err, context.Canceled)) {
		return samples, nil
	}
	if err != nil {
		return nil, err
	}
	return nil, errors.New("zenoh: SSE disconnected before the observation window ended")
}

func readZenohQuery(body io.Reader) (map[string]zenohSample, error) {
	raw, err := io.ReadAll(io.LimitReader(body, maxZenohResponse+1))
	if err != nil {
		return nil, fmt.Errorf("zenoh: read query: %w", err)
	}
	if len(raw) > maxZenohResponse {
		return nil, errors.New("zenoh: query exceeds 4 MiB response limit")
	}
	var entries []json.RawMessage
	if err := json.Unmarshal(raw, &entries); err != nil || entries == nil {
		return nil, errors.New("zenoh: query response must be a JSON sample array")
	}
	if len(entries) > maxZenohSamples {
		return nil, errors.New("zenoh: query exceeds 10000 samples")
	}
	samples := make(map[string]zenohSample, len(entries))
	for _, entry := range entries {
		sample, err := decodeZenohSample(entry)
		if err != nil {
			return nil, err
		}
		if _, exists := samples[sample.Key]; exists {
			return nil, errors.New("zenoh: duplicate key in query response; narrow the key expression or resolve competing queryables")
		}
		samples[sample.Key] = sample
	}
	return samples, nil
}

func decodeZenohSample(raw []byte) (zenohSample, error) {
	var sample zenohSample
	if err := json.Unmarshal(raw, &sample); err != nil {
		return sample, errors.New("zenoh: malformed REST sample")
	}
	if sample.Key == "ERROR" {
		return sample, errors.New("zenoh: upstream queryable returned an ERROR sample")
	}
	if sample.Key == "" || strings.HasPrefix(sample.Key, "/") || strings.HasSuffix(sample.Key, "/") || strings.Contains(sample.Key, "//") || strings.ContainsAny(sample.Key, "*$?#\r\n\x00") {
		return sample, errors.New("zenoh: sample key must be a concrete resource key")
	}
	if sample.Encoding == "" || len(sample.Value) == 0 {
		return sample, errors.New("zenoh: sample requires encoding and value fields")
	}
	return sample, nil
}

// readZenohSSE handles the official REST plugin's PUT/DELETE event names,
// multiline data, comments and CRLF. The caller's window closes the HTTP body.
func readZenohSSE(body io.Reader) (map[string]zenohSample, error) {
	limited := &io.LimitedReader{R: body, N: maxZenohResponse + 1}
	scanner := bufio.NewScanner(limited)
	scanner.Buffer(make([]byte, 4096), maxZenohLine)
	samples := map[string]zenohSample{}
	event := ""
	var data strings.Builder
	count, frameBytes := 0, 0
	firstLine := true
	for scanner.Scan() {
		line := scanner.Text()
		if firstLine {
			line = strings.TrimPrefix(line, "\ufeff")
			firstLine = false
		}
		if line == "" {
			if data.Len() != 0 {
				if event != "PUT" && event != "DELETE" {
					return nil, errors.New("zenoh: unsupported SSE event; expected PUT or DELETE")
				}
				sample, err := decodeZenohSample([]byte(strings.TrimSuffix(data.String(), "\n")))
				if err != nil {
					return nil, err
				}
				sample.deleted = event == "DELETE"
				samples[sample.Key] = sample
				count++
				if count > maxZenohSamples {
					return nil, errors.New("zenoh: SSE window exceeds 10000 events")
				}
			}
			event, frameBytes = "", 0
			data.Reset()
			continue
		}
		if strings.HasPrefix(line, ":") {
			continue
		}
		field, val, _ := strings.Cut(line, ":")
		val = strings.TrimPrefix(val, " ")
		switch field {
		case "event":
			event = val
		case "data":
			frameBytes += len(val) + 1
			if frameBytes > maxZenohLine {
				return nil, errors.New("zenoh: SSE event exceeds 1 MiB")
			}
			data.WriteString(val)
			data.WriteByte('\n')
		}
	}
	if limited.N <= 0 {
		return nil, errors.New("zenoh: SSE window exceeds 4 MiB response limit")
	}
	if err := scanner.Err(); err != nil {
		return samples, fmt.Errorf("zenoh: read SSE: %w", err)
	}
	return samples, nil
}
