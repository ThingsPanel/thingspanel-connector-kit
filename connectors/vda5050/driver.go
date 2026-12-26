package main

import (
	"context"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"net/url"
	"os"
	"sort"
	"strings"
	"sync"
	"time"

	mqtt "github.com/eclipse/paho.mqtt.golang"
)

// Schema describes the upstream robot broker, independently of ThingsPanel MQTT.
func Schema() map[string]any {
	return map[string]any{"type": "object", "title": "VDA 5050 MQTT 接入点", "required": []string{"broker"}, "properties": map[string]any{
		"broker":           map[string]any{"type": "string", "title": "机器人 MQTT Broker", "default": "tcp://127.0.0.1:1883"},
		"interface_name":   map[string]any{"type": "string", "title": "MQTT 接口前缀", "default": "vda5050"},
		"major_version":    map[string]any{"type": "string", "title": "订阅版本", "enum": []string{"both", "v2", "v3"}, "default": "both"},
		"manufacturer":     map[string]any{"type": "string", "title": "制造商（空为全部）"},
		"serial_number":    map[string]any{"type": "string", "title": "序列号（空为全部）"},
		"username":         map[string]any{"type": "string", "title": "MQTT 用户名"},
		"password":         map[string]any{"type": "string", "format": "password", "title": "MQTT 密码"},
		"tls_ca_file":      map[string]any{"type": "string", "title": "CA PEM 路径（容器内）"},
		"tls_cert_file":    map[string]any{"type": "string", "title": "客户端证书 PEM 路径"},
		"tls_key_file":     map[string]any{"type": "string", "title": "客户端私钥 PEM 路径"},
		"sample_window_ms": map[string]any{"type": "integer", "title": "每次观察时间（毫秒）", "minimum": 10, "maximum": 10000, "default": 1000},
		"max_age_seconds":  map[string]any{"type": "integer", "title": "状态过期时间（秒）", "minimum": 1, "maximum": 86400, "default": 90},
	}}
}

type upstreamConfig struct {
	Broker, Interface, Major, Manufacturer, Serial string
	Username, Password, CA, Cert, Key              string
	Window, MaxAge                                 time.Duration
}

func configString(cfg map[string]any, name, fallback string) (string, error) {
	v, ok := cfg[name]
	if !ok {
		return fallback, nil
	}
	s, ok := v.(string)
	if !ok {
		return "", fmt.Errorf("%s must be a string", name)
	}
	return s, nil
}

func configInt(cfg map[string]any, name string, fallback, low, high int) (int, error) {
	v, ok := cfg[name]
	if !ok {
		return fallback, nil
	}
	var f float64
	switch x := v.(type) {
	case int:
		f = float64(x)
	case int64:
		f = float64(x)
	case float64:
		f = x
	case json.Number:
		var err error
		f, err = x.Float64()
		if err != nil {
			return 0, fmt.Errorf("invalid %s", name)
		}
	default:
		return 0, fmt.Errorf("%s must be an integer", name)
	}
	if math.IsNaN(f) || math.IsInf(f, 0) || f != math.Trunc(f) || f < float64(low) || f > float64(high) {
		return 0, fmt.Errorf("%s must be an integer in [%d,%d]", name, low, high)
	}
	return int(f), nil
}

func parseUpstream(cfg map[string]any) (upstreamConfig, error) {
	c := upstreamConfig{}
	fields := []struct {
		name, fallback string
		dest           *string
	}{
		{"broker", "", &c.Broker}, {"interface_name", "vda5050", &c.Interface}, {"major_version", "both", &c.Major},
		{"manufacturer", "", &c.Manufacturer}, {"serial_number", "", &c.Serial}, {"username", "", &c.Username}, {"password", "", &c.Password},
		{"tls_ca_file", "", &c.CA}, {"tls_cert_file", "", &c.Cert}, {"tls_key_file", "", &c.Key},
	}
	for _, f := range fields {
		v, err := configString(cfg, f.name, f.fallback)
		if err != nil {
			return c, err
		}
		*f.dest = v
	}
	u, err := url.Parse(c.Broker)
	if err != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return c, fmt.Errorf("broker requires a URL without embedded credentials or query")
	}
	switch u.Scheme {
	case "tcp", "ssl", "tls", "ws", "wss":
	default:
		return c, fmt.Errorf("unsupported broker transport")
	}
	if (u.Scheme != "ws" && u.Scheme != "wss") && u.Path != "" && u.Path != "/" {
		return c, fmt.Errorf("TCP broker URL must not include a path")
	}
	for _, f := range []struct {
		name, val string
		required  bool
	}{{"interface_name", c.Interface, true}, {"manufacturer", c.Manufacturer, false}, {"serial_number", c.Serial, false}} {
		if (f.required && f.val == "") || strings.ContainsAny(f.val, "/+#\x00") {
			return c, fmt.Errorf("%s must be a single MQTT topic level without wildcards", f.name)
		}
	}
	if c.Major != "both" && c.Major != "v2" && c.Major != "v3" {
		return c, fmt.Errorf("major_version must be both, v2 or v3")
	}
	if (c.Cert == "") != (c.Key == "") {
		return c, fmt.Errorf("tls_cert_file and tls_key_file are required together")
	}
	if (c.CA != "" || c.Cert != "") && u.Scheme != "ssl" && u.Scheme != "tls" && u.Scheme != "wss" {
		return c, fmt.Errorf("TLS files require a TLS broker URL")
	}
	w, err := configInt(cfg, "sample_window_ms", 1000, 10, 10000)
	if err != nil {
		return c, err
	}
	a, err := configInt(cfg, "max_age_seconds", 90, 1, 86400)
	if err != nil {
		return c, err
	}
	c.Window, c.MaxAge = time.Duration(w)*time.Millisecond, time.Duration(a)*time.Second
	return c, nil
}

func (c upstreamConfig) filters() map[string]byte {
	versions := []string{c.Major}
	if c.Major == "both" {
		versions = []string{"v2", "v3"}
	}
	m, s := c.Manufacturer, c.Serial
	if m == "" {
		m = "+"
	}
	if s == "" {
		s = "+"
	}
	out := map[string]byte{}
	for _, v := range versions {
		out[strings.Join([]string{c.Interface, v, m, s, "state"}, "/")] = 0
	}
	return out
}

type stateRecord struct {
	ID, Name, Version string
	Timestamp         time.Time
	Telemetry         map[string]any
}
type upstreamSession struct {
	cfg        upstreamConfig
	connectMu  sync.Mutex
	client     mqtt.Client
	mu         sync.Mutex
	states     map[string]stateRecord
	rejected   uint64
	subscribed bool
	idle       *time.Timer
}

var sessionPool = struct {
	sync.Mutex
	sessions map[upstreamConfig]*upstreamSession
}{sessions: map[upstreamConfig]*upstreamSession{}}

// Bound the number and lifetime of broker subscriptions in the process.
func acquireSession(c upstreamConfig) (*upstreamSession, error) {
	sessionPool.Lock()
	defer sessionPool.Unlock()
	s := sessionPool.sessions[c]
	if s == nil {
		if len(sessionPool.sessions) >= 32 {
			return nil, fmt.Errorf("upstream session limit (32) reached; unused sessions expire after 5 minutes")
		}
		s = &upstreamSession{cfg: c, states: map[string]stateRecord{}}
		sessionPool.sessions[c] = s
	}
	if s.idle != nil {
		s.idle.Stop()
	}
	var timer *time.Timer
	timer = time.AfterFunc(5*time.Minute, func() {
		sessionPool.Lock()
		if sessionPool.sessions[c] != s || s.idle != timer {
			sessionPool.Unlock()
			return
		}
		delete(sessionPool.sessions, c)
		sessionPool.Unlock()
		s.connectMu.Lock()
		defer s.connectMu.Unlock()
		if s.client != nil {
			s.client.Disconnect(0)
		}
	})
	s.idle = timer
	return s, nil
}

func waitMQTT(ctx context.Context, token mqtt.Token) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-token.Done():
		return token.Error()
	}
}

func (s *upstreamSession) ensureConnected(ctx context.Context) error {
	s.connectMu.Lock()
	defer s.connectMu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	if s.client != nil && s.client.IsConnectionOpen() {
		s.mu.Lock()
		ready := s.subscribed
		s.mu.Unlock()
		if ready {
			return nil
		}
	}
	if s.client != nil {
		s.client.Disconnect(0)
		s.client = nil
	}
	random := make([]byte, 10)
	if _, err := rand.Read(random); err != nil {
		return err
	}
	opts := mqtt.NewClientOptions().AddBroker(s.cfg.Broker).SetClientID("tp-vda-" + hex.EncodeToString(random)).
		SetUsername(s.cfg.Username).SetPassword(s.cfg.Password).SetProtocolVersion(4).
		SetCleanSession(true).SetAutoReconnect(true).SetConnectTimeout(4 * time.Second).
		SetWriteTimeout(4 * time.Second).SetKeepAlive(30 * time.Second).SetPingTimeout(5 * time.Second)
	tc := &tls.Config{MinVersion: tls.VersionTLS12}
	if s.cfg.CA != "" {
		pem, err := os.ReadFile(s.cfg.CA)
		if err != nil {
			return fmt.Errorf("read TLS CA: %w", err)
		}
		pool, err := x509.SystemCertPool()
		if err != nil {
			pool = x509.NewCertPool()
		}
		if !pool.AppendCertsFromPEM(pem) {
			return fmt.Errorf("TLS CA file contains no certificates")
		}
		tc.RootCAs = pool
	}
	if s.cfg.Cert != "" {
		cert, err := tls.LoadX509KeyPair(s.cfg.Cert, s.cfg.Key)
		if err != nil {
			return fmt.Errorf("load TLS client certificate: %w", err)
		}
		tc.Certificates = []tls.Certificate{cert}
	}
	opts.SetTLSConfig(tc)
	ready := make(chan error, 1)
	opts.SetConnectionLostHandler(func(_ mqtt.Client, _ error) { s.mu.Lock(); s.subscribed = false; s.mu.Unlock() })
	opts.SetOnConnectHandler(func(client mqtt.Client) {
		t := client.SubscribeMultiple(s.cfg.filters(), func(_ mqtt.Client, m mqtt.Message) { s.receive(m.Topic(), m.Payload()) })
		if !t.WaitTimeout(4 * time.Second) {
			select {
			case ready <- fmt.Errorf("MQTT subscription timed out"):
			default:
			}
			return
		}
		err := t.Error()
		if err == nil {
			for _, code := range t.(*mqtt.SubscribeToken).Result() {
				if code == 0x80 {
					err = fmt.Errorf("MQTT subscription refused")
				}
			}
		}
		s.mu.Lock()
		s.subscribed = err == nil
		s.mu.Unlock()
		select {
		case ready <- err:
		default:
		}
	})
	s.client = mqtt.NewClient(opts)
	call, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := waitMQTT(call, s.client.Connect()); err != nil {
		s.client.Disconnect(0)
		s.client = nil
		return fmt.Errorf("MQTT connection failed: %w", err)
	}
	select {
	case err := <-ready:
		if err != nil {
			s.client.Disconnect(0)
			s.client = nil
		}
		return err
	case <-call.Done():
		s.client.Disconnect(0)
		s.client = nil
		return call.Err()
	}
}

func (s *upstreamSession) receive(topic string, payload []byte) {
	r, err := decodeState(s.cfg, topic, payload, time.Now())
	s.mu.Lock()
	defer s.mu.Unlock()
	if err != nil {
		s.rejected++
		return
	}
	if old, ok := s.states[r.ID]; ok && !r.Timestamp.After(old.Timestamp) {
		return
	}
	if len(s.states) >= 1024 {
		for id, old := range s.states {
			if time.Since(old.Timestamp) > s.cfg.MaxAge {
				delete(s.states, id)
			}
		}
		if _, exists := s.states[r.ID]; !exists && len(s.states) >= 1024 {
			s.rejected++
			return
		}
	}
	s.states[r.ID] = r
}

func readStates(ctx context.Context, cfg map[string]any) ([]stateRecord, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	c, err := parseUpstream(cfg)
	if err != nil {
		return nil, err
	}
	s, err := acquireSession(c)
	if err != nil {
		return nil, err
	}
	if err = s.ensureConnected(ctx); err != nil {
		return nil, err
	}
	t := time.NewTimer(c.Window)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-t.C:
	}
	s.connectMu.Lock()
	defer s.connectMu.Unlock()
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.client == nil || !s.subscribed || !s.client.IsConnectionOpen() {
		return nil, fmt.Errorf("upstream MQTT disconnected or unsubscribed")
	}
	now := time.Now()
	out := make([]stateRecord, 0, len(s.states))
	for id, r := range s.states {
		if now.Sub(r.Timestamp) > c.MaxAge {
			delete(s.states, id)
			continue
		}
		out = append(out, r)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no fresh valid VDA 5050 state; waiting for robot publication (rejected messages: %d)", s.rejected)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

func Discover(ctx context.Context, cfg map[string]any) ([]Device, error) {
	states, err := readStates(ctx, cfg)
	if err != nil {
		return nil, err
	}
	out := make([]Device, 0, len(states))
	for _, r := range states {
		out = append(out, Device{ID: r.ID, Name: r.Name, Description: "VDA 5050 " + r.Version + " MQTT state"})
	}
	return out, nil
}

func Collect(ctx context.Context, cfg map[string]any) (map[string]map[string]any, error) {
	states, err := readStates(ctx, cfg)
	if err != nil {
		return nil, err
	}
	out := make(map[string]map[string]any, len(states))
	for _, r := range states {
		copy := clone(r.Telemetry)
		copy["state_age_seconds"] = max(0, time.Since(r.Timestamp).Seconds())
		out[r.ID] = copy
	}
	return out, nil
}
