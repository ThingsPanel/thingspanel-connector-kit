package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/gorilla/websocket"
)

// The SDK owns binding and reporting. Each topic is a remote device; no remote_id
// is expected here. Every collection opens a fresh bounded subscription window.
func Schema() map[string]any {
	return map[string]any{"type": "object", "required": []string{"url"}, "properties": map[string]any{
		"url":               map[string]any{"type": "string", "title": "rosbridge WebSocket 地址", "default": "ws://127.0.0.1:9090"},
		"topics_service":    map[string]any{"type": "string", "title": "rosapi 主题查询服务", "default": "/rosapi/topics"},
		"topics":            map[string]any{"type": "array", "title": "主题白名单（空为全部）", "items": map[string]any{"type": "string"}},
		"timeout_ms":        map[string]any{"type": "integer", "title": "单次调用总超时（毫秒）", "default": 6000, "minimum": 100, "maximum": 60000},
		"sample_ms":         map[string]any{"type": "integer", "title": "订阅采样窗口（毫秒）", "default": 1500, "minimum": 10, "maximum": 10000},
		"max_topics":        map[string]any{"type": "integer", "title": "最大主题数（超过则报错）", "default": 64, "minimum": 1, "maximum": 256},
		"max_message_bytes": map[string]any{"type": "integer", "title": "单条 WebSocket 消息上限", "default": 4194304, "minimum": 1024, "maximum": 16777216},
		"bearer_token":      map[string]any{"type": "string", "title": "反向代理 Bearer Token（可选）", "format": "password"},
	}}
}

type rosConfig struct {
	url, service, token string
	topics              map[string]bool
	timeout, sample     time.Duration
	maxTopics, maxBytes int
}

var rosName = regexp.MustCompile(`^/[A-Za-z_][A-Za-z0-9_]*(/[A-Za-z_][A-Za-z0-9_]*)*$`)

func parseROSConfig(cfg map[string]any) (rosConfig, error) {
	c := rosConfig{url: value(cfg, "url"), service: "/rosapi/topics", token: value(cfg, "bearer_token"), topics: map[string]bool{}}
	u, err := url.Parse(c.url)
	if err != nil || u.Hostname() == "" || (u.Scheme != "ws" && u.Scheme != "wss") || u.User != nil || u.Fragment != "" {
		return c, errors.New("url must be ws:// or wss:// with host, without userinfo or fragment")
	}
	if v, ok := cfg["topics_service"]; ok {
		s, ok := v.(string)
		if !ok || !rosName.MatchString(s) {
			return c, errors.New("invalid topics_service")
		}
		c.service = s
	}
	if v, ok := cfg["bearer_token"]; ok {
		if _, ok := v.(string); !ok {
			return c, errors.New("bearer_token must be a string")
		}
	}
	if strings.ContainsAny(c.token, "\r\n") {
		return c, errors.New("invalid bearer_token")
	}
	n, err := rosInt(cfg, "timeout_ms", 6000, 100, 60000)
	if err != nil {
		return c, err
	}
	c.timeout = time.Duration(n) * time.Millisecond
	n, err = rosInt(cfg, "sample_ms", 1500, 10, 10000)
	if err != nil {
		return c, err
	}
	c.sample = time.Duration(n) * time.Millisecond
	c.maxTopics, err = rosInt(cfg, "max_topics", 64, 1, 256)
	if err != nil {
		return c, err
	}
	c.maxBytes, err = rosInt(cfg, "max_message_bytes", 4194304, 1024, 16777216)
	if err != nil {
		return c, err
	}
	if v, ok := cfg["topics"]; ok {
		b, e := json.Marshal(v)
		if e != nil {
			return c, errors.New("invalid topics")
		}
		var names []string
		if e = json.Unmarshal(b, &names); e != nil || string(b) == "null" {
			return c, errors.New("topics must be an array of absolute ROS topic names")
		}
		for _, name := range names {
			if !rosName.MatchString(name) {
				return c, fmt.Errorf("invalid topic %q", name)
			}
			c.topics[name] = true
		}
	}
	return c, nil
}
func rosInt(cfg map[string]any, k string, def, lo, hi int) (int, error) {
	v, ok := cfg[k]
	if !ok {
		return def, nil
	}
	b, err := json.Marshal(v)
	if err != nil {
		return 0, fmt.Errorf("invalid %s", k)
	}
	var n int
	if json.Unmarshal(b, &n) != nil || n < lo || n > hi {
		return 0, fmt.Errorf("%s must be an integer between %d and %d", k, lo, hi)
	}
	return n, nil
}

type rosSession struct {
	conn *websocket.Conn
	stop func() bool
	ctx  context.Context
}

func openROS(ctx context.Context, c rosConfig) (*rosSession, error) {
	headers := http.Header{}
	if c.token != "" {
		headers.Set("Authorization", "Bearer "+c.token)
	}
	dialer := *websocket.DefaultDialer
	dialer.HandshakeTimeout = c.timeout
	conn, resp, err := dialer.DialContext(ctx, c.url, headers)
	if err != nil {
		if resp != nil && resp.Body != nil {
			resp.Body.Close()
		}
		return nil, fmt.Errorf("rosbridge connection failed: %w", err)
	}
	conn.SetReadLimit(int64(c.maxBytes))
	if deadline, ok := ctx.Deadline(); ok {
		conn.SetReadDeadline(deadline)
		conn.SetWriteDeadline(deadline)
	}
	return &rosSession{conn: conn, ctx: ctx, stop: context.AfterFunc(ctx, func() { conn.Close() })}, nil
}
func (s *rosSession) close() { s.stop(); s.conn.Close() }
func (s *rosSession) send(m map[string]any) error {
	if err := s.conn.WriteJSON(m); err != nil {
		return fmt.Errorf("rosbridge write: %w", err)
	}
	return nil
}
func (s *rosSession) read() (map[string]any, error) {
	if err := s.ctx.Err(); err != nil {
		return nil, err
	}
	kind, b, err := s.conn.ReadMessage()
	if err != nil {
		if s.ctx.Err() != nil {
			return nil, s.ctx.Err()
		}
		return nil, err
	}
	if kind != websocket.TextMessage {
		return nil, errors.New("rosbridge requires uncompressed JSON text messages")
	}
	var m map[string]any
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	if err := dec.Decode(&m); err != nil || m == nil || !json.Valid(b) {
		return nil, errors.New("invalid rosbridge JSON message")
	}
	op, _ := m["op"].(string)
	if op == "status" {
		level, _ := m["level"].(string)
		if level == "error" || level == "fatal" {
			return nil, fmt.Errorf("rosbridge status %s: %v", level, m["msg"])
		}
	}
	if op == "fragment" || op == "png" {
		return nil, fmt.Errorf("unsupported rosbridge encoding %q", op)
	}
	return m, nil
}

type rosTopic struct{ Name, Type string }

func (s *rosSession) discover(c rosConfig) ([]rosTopic, error) {
	const id = "tp-topics"
	if err := s.send(map[string]any{"op": "call_service", "id": id, "service": c.service, "args": map[string]any{}}); err != nil {
		return nil, err
	}
	for {
		m, err := s.read()
		if err != nil {
			return nil, fmt.Errorf("rosapi topics: %w", err)
		}
		if m["op"] != "service_response" || m["id"] != id || m["service"] != c.service {
			continue
		}
		if m["result"] != true {
			return nil, errors.New("rosapi topics service failed (check rosapi and service permissions)")
		}
		values, ok := m["values"].(map[string]any)
		if !ok {
			return nil, errors.New("rosapi topics values must be an object")
		}
		names, nok := values["topics"].([]any)
		types, tok := values["types"].([]any)
		if !nok || !tok || len(names) != len(types) {
			return nil, errors.New("rosapi topics/types arrays must have equal lengths")
		}
		out := []rosTopic{}
		seen := map[string]bool{}
		for i, n := range names {
			name, ok := n.(string)
			typ, tok := types[i].(string)
			if !ok || !rosName.MatchString(name) || !tok || strings.TrimSpace(typ) == "" || seen[name] {
				return nil, errors.New("invalid or duplicate rosapi topic/type")
			}
			seen[name] = true
			if len(c.topics) == 0 || c.topics[name] {
				out = append(out, rosTopic{name, typ})
			}
		}
		for name := range c.topics {
			if !seen[name] {
				return nil, fmt.Errorf("configured topic %s not found in rosapi", name)
			}
		}
		if len(out) > c.maxTopics {
			return nil, fmt.Errorf("discovered %d topics exceeds max_topics %d; use topics allowlist", len(out), c.maxTopics)
		}
		sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
		return out, nil
	}
}
func Discover(ctx context.Context, cfg map[string]any) ([]Device, error) {
	c, err := parseROSConfig(cfg)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	s, err := openROS(ctx, c)
	if err != nil {
		return nil, err
	}
	defer s.close()
	topics, err := s.discover(c)
	if err != nil {
		return nil, err
	}
	out := make([]Device, 0, len(topics))
	for _, t := range topics {
		out = append(out, Device{ID: t.Name, Name: t.Name, Description: "ROS 2 topic: " + t.Type})
	}
	return out, nil
}
func Collect(ctx context.Context, cfg map[string]any) (map[string]map[string]any, error) {
	c, err := parseROSConfig(cfg)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	s, err := openROS(ctx, c)
	if err != nil {
		return nil, err
	}
	defer s.close()
	topics, err := s.discover(c)
	if err != nil {
		return nil, err
	}
	out := map[string]map[string]any{}
	if len(topics) == 0 {
		return out, nil
	}
	byName := map[string]string{}
	for _, t := range topics {
		byName[t.Name] = t.Type
		if err := s.send(map[string]any{"op": "subscribe", "id": "tp-sub:" + t.Name, "topic": t.Name, "type": t.Type, "compression": "none", "queue_length": 1, "throttle_rate": 0}); err != nil {
			return nil, err
		}
	}
	end := time.Now().Add(c.sample)
	deadline, _ := ctx.Deadline()
	fullWindow := end.Before(deadline)
	if fullWindow {
		s.conn.SetReadDeadline(end)
	}
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if fullWindow && !time.Now().Before(end) {
			if len(out) == 0 {
				return nil, errors.New("no ROS topic messages received in sample window (check publishers and QoS)")
			}
			return out, nil
		}
		m, err := s.read()
		if err != nil {
			var ne net.Error
			if fullWindow && ctx.Err() == nil && errors.As(err, &ne) && ne.Timeout() {
				if len(out) == 0 {
					return nil, errors.New("no ROS topic messages received in sample window (check publishers and QoS)")
				}
				return out, nil
			}
			return nil, fmt.Errorf("rosbridge subscription: %w", err)
		}
		if m["op"] != "publish" {
			continue
		}
		topic, _ := m["topic"].(string)
		typ, ok := byName[topic]
		if !ok {
			continue
		}
		msg, ok := m["msg"].(map[string]any)
		if !ok {
			return nil, fmt.Errorf("topic %s msg must be a ROS message object", topic)
		}
		data := map[string]any{"ros_topic": topic, "ros_type": typ, "received_at": time.Now().UTC().Format(time.RFC3339Nano)}
		flattenROS(data, "msg", msg)
		out[topic] = data
	}
}

// Objects become dotted fields; arrays remain lossless JSON strings. Prefixing
// message fields avoids collisions with connector metadata.
func flattenROS(out map[string]any, prefix string, v any) {
	switch x := v.(type) {
	case map[string]any:
		for k, v := range x {
			flattenROS(out, prefix+"."+k, v)
		}
	case []any:
		b, _ := json.Marshal(x)
		out[prefix] = string(b)
	case nil:
	default:
		out[prefix] = x
	}
}
