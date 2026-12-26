package main

import (
	"context"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"sort"
	"strings"
	"sync"
	"time"

	mqtt "github.com/eclipse/paho.mqtt.golang"
)

// Schema describes one upstream MQTT access point, shared by Discover and Collect.
func Schema() map[string]any {
	return map[string]any{"type": "object", "required": []string{"broker"}, "properties": map[string]any{
		"broker":            map[string]any{"type": "string", "title": "上游 MQTT 地址", "description": "tcp://host:1883、ssl://host:8883、ws://host:port/path 或 wss://host:port/path"},
		"group_id":          map[string]any{"type": "string", "title": "Sparkplug Group ID（留空订阅所有组）"},
		"username":          map[string]any{"type": "string", "title": "上游用户名"},
		"password":          map[string]any{"type": "string", "title": "上游密码", "format": "password"},
		"ca_file":           map[string]any{"type": "string", "title": "CA PEM 文件路径（可选）"},
		"cert_file":         map[string]any{"type": "string", "title": "客户端证书 PEM 路径（可选）"},
		"key_file":          map[string]any{"type": "string", "title": "客户端私钥 PEM 路径（可选）"},
		"discovery_wait_ms": map[string]any{"type": "integer", "minimum": 0, "maximum": 10000, "default": 2000, "title": "每次发现的消息收集时间（毫秒）"},
	}}
}

type upstreamConfig struct {
	Broker, Group, Username, Password, CA, Cert, Key string
}

func parseUpstream(cfg map[string]any) (upstreamConfig, time.Duration, error) {
	c := upstreamConfig{Broker: value(cfg, "broker"), Group: value(cfg, "group_id"), Username: value(cfg, "username"), CA: value(cfg, "ca_file"), Cert: value(cfg, "cert_file"), Key: value(cfg, "key_file")}
	// Passwords may contain significant leading/trailing whitespace.
	c.Password, _ = cfg["password"].(string)
	for _, k := range []string{"broker", "group_id", "username", "password", "ca_file", "cert_file", "key_file"} {
		if v, ok := cfg[k]; ok {
			if _, ok := v.(string); !ok {
				return c, 0, fmt.Errorf("%s must be a string", k)
			}
		}
	}
	u, err := url.Parse(c.Broker)
	if err != nil || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return c, 0, fmt.Errorf("broker must be a MQTT URL without embedded credentials/query/fragment")
	}
	switch u.Scheme {
	case "tcp", "ssl", "tls", "ws", "wss":
	default:
		return c, 0, fmt.Errorf("unsupported MQTT URL scheme")
	}
	if strings.ContainsAny(c.Group, "/+#\x00") {
		return c, 0, fmt.Errorf("group_id must be one literal MQTT topic level")
	}
	if (c.Cert == "") != (c.Key == "") {
		return c, 0, fmt.Errorf("cert_file and key_file must be supplied together")
	}
	if (c.CA != "" || c.Cert != "") && u.Scheme != "ssl" && u.Scheme != "tls" && u.Scheme != "wss" {
		return c, 0, fmt.Errorf("TLS files require ssl/tls/wss broker")
	}
	wait := 2000.0
	if x, ok := cfg["discovery_wait_ms"]; ok {
		switch v := x.(type) {
		case float64:
			wait = v
		case int:
			wait = float64(v)
		case json.Number:
			wait, err = v.Float64()
		default:
			err = fmt.Errorf("invalid wait")
		}
		if err != nil || wait < 0 || wait > 10000 || wait != float64(int(wait)) {
			return c, 0, fmt.Errorf("discovery_wait_ms must be an integer from 0 to 10000")
		}
	}
	return c, time.Duration(wait) * time.Millisecond, nil
}

type upstreamSession struct {
	mu            sync.RWMutex
	client        mqtt.Client
	state         *sparkState
	ready         chan struct{}
	once          sync.Once
	err           error
	initialFailed bool
	connected     bool
	idle          *time.Timer
}

var upstreams = struct {
	sync.Mutex
	sessions map[string]*upstreamSession
}{sessions: map[string]*upstreamSession{}}

func waitMQTT(ctx context.Context, token mqtt.Token) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-token.Done():
		return token.Error()
	}
}

func sessionFor(ctx context.Context, cfg map[string]any) (*upstreamSession, time.Duration, error) {
	if err := ctx.Err(); err != nil {
		return nil, 0, err
	}
	c, wait, err := parseUpstream(cfg)
	if err != nil {
		return nil, 0, err
	}
	key := marshal(c)
	upstreams.Lock()
	s := upstreams.sessions[key]
	if s != nil {
		s.mu.RLock()
		failed := s.initialFailed
		s.mu.RUnlock()
		if failed {
			delete(upstreams.sessions, key)
			s.idle.Stop()
			s = nil
		}
	}
	if s == nil {
		if len(upstreams.sessions) >= 16 {
			upstreams.Unlock()
			return nil, 0, fmt.Errorf("upstream session limit (16) reached; unused sessions expire after 15 minutes")
		}
		s, err = newUpstream(c)
		if err != nil {
			upstreams.Unlock()
			return nil, 0, err
		}
		upstreams.sessions[key] = s
		go s.connect()
	}
	if s.idle != nil {
		s.idle.Stop()
	}
	current := s
	s.idle = time.AfterFunc(15*time.Minute, func() {
		upstreams.Lock()
		if upstreams.sessions[key] != current {
			upstreams.Unlock()
			return
		}
		// A replaced timer can already be running; only the latest timer may expire.
		current.mu.RLock()
		last := current.state.lastAccess
		current.mu.RUnlock()
		if time.Since(last) < 15*time.Minute {
			upstreams.Unlock()
			return
		}
		delete(upstreams.sessions, key)
		upstreams.Unlock()
		current.client.Disconnect(0)
	})
	s.mu.Lock()
	s.state.lastAccess = time.Now()
	s.mu.Unlock()
	upstreams.Unlock()
	select {
	case <-ctx.Done():
		return nil, 0, ctx.Err()
	case <-s.ready:
	}
	s.mu.RLock()
	err = s.err
	s.mu.RUnlock()
	if err != nil {
		return nil, 0, err
	}
	return s, wait, nil
}

func newUpstream(c upstreamConfig) (*upstreamSession, error) {
	var suffix [12]byte
	if _, err := rand.Read(suffix[:]); err != nil {
		return nil, err
	}
	s := &upstreamSession{state: newSparkState(), ready: make(chan struct{})}
	group := c.Group
	if group == "" {
		group = "+"
	}
	opts := mqtt.NewClientOptions().AddBroker(c.Broker).SetClientID("tp-spb-" + hex.EncodeToString(suffix[:])).SetUsername(c.Username).SetPassword(c.Password).
		SetCleanSession(true).SetAutoReconnect(true).SetConnectRetry(false).SetConnectTimeout(5 * time.Second).SetKeepAlive(30 * time.Second).SetPingTimeout(5 * time.Second).SetOrderMatters(true)
	u, _ := url.Parse(c.Broker)
	if u.Scheme == "ssl" || u.Scheme == "tls" || u.Scheme == "wss" {
		t := &tls.Config{MinVersion: tls.VersionTLS12}
		if c.CA != "" {
			pem, err := os.ReadFile(c.CA)
			if err != nil {
				return nil, fmt.Errorf("read CA: %w", err)
			}
			pool, err := x509.SystemCertPool()
			if err != nil {
				pool = x509.NewCertPool()
			}
			if !pool.AppendCertsFromPEM(pem) {
				return nil, fmt.Errorf("CA file has no certificates")
			}
			t.RootCAs = pool
		}
		if c.Cert != "" {
			cert, err := tls.LoadX509KeyPair(c.Cert, c.Key)
			if err != nil {
				return nil, fmt.Errorf("load client certificate: %w", err)
			}
			t.Certificates = []tls.Certificate{cert}
		}
		opts.SetTLSConfig(t)
	}
	opts.SetConnectionLostHandler(func(_ mqtt.Client, _ error) {
		s.mu.Lock()
		s.connected = false
		s.state.invalidateAll("mqtt_disconnected")
		s.mu.Unlock()
	})
	opts.SetOnConnectHandler(func(client mqtt.Client) {
		s.mu.Lock()
		s.connected = false
		s.state.invalidateAll("awaiting_birth_after_connect")
		s.mu.Unlock()
		filters := map[string]byte{}
		for _, kind := range []string{"NBIRTH", "NDATA", "NDEATH"} {
			filters["spBv1.0/"+group+"/"+kind+"/+"] = 1
		}
		for _, kind := range []string{"DBIRTH", "DDATA", "DDEATH"} {
			filters["spBv1.0/"+group+"/"+kind+"/+/+"] = 1
		}
		token := client.SubscribeMultiple(filters, func(_ mqtt.Client, m mqtt.Message) {
			s.mu.Lock()
			defer s.mu.Unlock()
			if err := s.state.apply(m.Topic(), m.Payload(), m.Retained()); err != nil {
				s.state.lastError = err.Error()
				s.state.rejected++
			}
		})
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		err := waitMQTT(ctx, token)
		if err == nil {
			for _, qos := range token.(*mqtt.SubscribeToken).Result() {
				if qos == 0x80 {
					err = fmt.Errorf("upstream MQTT subscription denied")
					break
				}
			}
		}
		s.mu.Lock()
		s.err = err
		s.connected = err == nil
		s.initialFailed = err != nil
		s.mu.Unlock()
		s.once.Do(func() { close(s.ready) })
		if err != nil {
			go client.Disconnect(0)
		}
	})
	s.client = mqtt.NewClient(opts)
	return s, nil
}

func (s *upstreamSession) connect() {
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()
	if err := waitMQTT(ctx, s.client.Connect()); err != nil {
		s.mu.Lock()
		s.err = fmt.Errorf("upstream MQTT connect failed")
		s.initialFailed = true
		s.mu.Unlock()
		s.client.Disconnect(0)
		s.once.Do(func() { close(s.ready) })
	}
}

func Discover(ctx context.Context, cfg map[string]any) ([]Device, error) {
	s, window, err := sessionFor(ctx, cfg)
	if err != nil {
		return nil, err
	}
	timer := time.NewTimer(window)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-timer.C:
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	if !s.connected {
		return nil, fmt.Errorf("upstream MQTT disconnected")
	}
	devices := make([]Device, 0, len(s.state.entities))
	for id, e := range s.state.entities {
		devices = append(devices, Device{ID: id, Name: e.name, Description: "Sparkplug B " + e.path})
	}
	sort.Slice(devices, func(i, j int) bool { return devices[i].ID < devices[j].ID })
	return devices, nil
}

func Collect(ctx context.Context, cfg map[string]any) (map[string]map[string]any, error) {
	s, _, err := sessionFor(ctx, cfg)
	if err != nil {
		return nil, err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.state.snapshot(), nil
}
