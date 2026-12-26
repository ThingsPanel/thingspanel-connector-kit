package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

type rosFixture struct {
	Response     map[string]any   `json:"topics_response"`
	Publications []map[string]any `json:"publications"`
}

func fixture(t *testing.T) rosFixture {
	t.Helper()
	f, err := os.Open("testdata/rosbridge.json")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var v rosFixture
	d := json.NewDecoder(f)
	d.UseNumber()
	if err = d.Decode(&v); err != nil {
		t.Fatal(err)
	}
	return v
}
func upstream(t *testing.T, fn func(*websocket.Conn)) map[string]any {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer local-token" {
			http.Error(w, "unauthorized", 401)
			return
		}
		c, err := (&websocket.Upgrader{}).Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer c.Close()
		fn(c)
	}))
	t.Cleanup(srv.Close)
	return map[string]any{"url": "ws" + strings.TrimPrefix(srv.URL, "http"), "bearer_token": "local-token", "sample_ms": 60, "timeout_ms": 1000}
}
func readRequest(t *testing.T, c *websocket.Conn, op string) map[string]any {
	t.Helper()
	c.SetReadDeadline(time.Now().Add(2 * time.Second))
	var m map[string]any
	if err := c.ReadJSON(&m); err != nil {
		t.Errorf("read %s: %v", op, err)
		return nil
	}
	if m["op"] != op {
		t.Errorf("wanted %s, got %v", op, m)
	}
	return m
}
func serveTopics(t *testing.T, c *websocket.Conn, response map[string]any) bool {
	t.Helper()
	m := readRequest(t, c, "call_service")
	if m == nil {
		return false
	}
	if m["id"] != "tp-topics" || m["service"] != "/rosapi/topics" {
		t.Errorf("bad rosapi request %v", m)
	}
	return c.WriteJSON(response) == nil
}
func hold(c *websocket.Conn) {
	for {
		if _, _, err := c.ReadMessage(); err != nil {
			return
		}
	}
}

func TestROSDiscoveryAndCollection(t *testing.T) {
	f := fixture(t)
	cfg := upstream(t, func(c *websocket.Conn) {
		// An unrelated service response must not be mistaken for discovery.
		c.WriteJSON(map[string]any{"op": "service_response", "id": "other", "service": "/rosapi/topics", "result": false})
		if !serveTopics(t, c, f.Response) {
			return
		}
		subs := map[string]bool{}
		for len(subs) < 2 {
			m := readRequest(t, c, "subscribe")
			if m == nil {
				return
			}
			name, _ := m["topic"].(string)
			expected := map[string]string{"/battery": "sensor_msgs/msg/BatteryState", "/odom": "nav_msgs/msg/Odometry"}
			if m["type"] != expected[name] || m["id"] != "tp-sub:"+name || m["compression"] != "none" {
				t.Errorf("invalid subscribe: %v", m)
			}
			subs[name] = true
		}
		c.WriteJSON(map[string]any{"op": "publish", "topic": "/unsubscribed", "msg": map[string]any{"data": 99}})
		for _, m := range f.Publications {
			if c.WriteJSON(m) != nil {
				return
			}
		}
		c.WriteJSON(map[string]any{"op": "publish", "topic": "/battery", "msg": map[string]any{"voltage": 25.0, "present": false, "cell_voltage": []float64{4.2, 4.3}, "header": map[string]any{"frame_id": "base_link"}}})
		hold(c)
	})
	// Discovery connections don't subscribe; use a separate discovery peer.
	discoverCfg := upstream(t, func(c *websocket.Conn) { serveTopics(t, c, f.Response); hold(c) })
	ds, err := Discover(context.Background(), discoverCfg)
	if err != nil {
		t.Fatal(err)
	}
	ds2, err := Discover(context.Background(), discoverCfg)
	if err != nil {
		t.Fatal(err)
	}
	if len(ds) != 2 || ds[0].ID != "/battery" || ds[1].ID != "/odom" || ds[0] != ds2[0] {
		t.Fatalf("unstable IDs %v %v", ds, ds2)
	}
	got, err := Collect(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[ds[0].ID]["msg.voltage"] != json.Number("25") || got["/battery"]["msg.present"] != false || got["/battery"]["msg.cell_voltage"] != "[4.2,4.3]" || got["/odom"]["msg.sequence"] != json.Number("9007199254740993") || got["/odom"]["msg.pose.pose.position.x"] != json.Number("1.25") {
		t.Fatalf("bad telemetry %#v", got)
	}
	if got["/battery"]["ros_type"] != "sensor_msgs/msg/BatteryState" || got["/battery"]["received_at"] == nil {
		t.Fatal(got)
	}
}

func TestROSTopicFilterPartialAndEmpty(t *testing.T) {
	f := fixture(t)
	cfg := upstream(t, func(c *websocket.Conn) {
		if !serveTopics(t, c, f.Response) {
			return
		}
		m := readRequest(t, c, "subscribe")
		if m == nil {
			return
		}
		if m["topic"] != "/battery" {
			t.Error(m)
		}
		c.WriteJSON(f.Publications[0])
		hold(c)
	})
	cfg["topics"] = []string{"/battery"}
	got, err := Collect(context.Background(), cfg)
	if err != nil || len(got) != 1 || got["/battery"]["msg.header.stamp.sec"] != json.Number("123") {
		t.Fatalf("%v %v", got, err)
	}
	cfg2 := upstream(t, func(c *websocket.Conn) {
		if !serveTopics(t, c, f.Response) {
			return
		}
		readRequest(t, c, "subscribe")
		readRequest(t, c, "subscribe")
		c.WriteJSON(f.Publications[0])
		hold(c)
	})
	got, err = Collect(context.Background(), cfg2)
	if err != nil || len(got) != 1 {
		t.Fatalf("partial %v %v", got, err)
	}
	empty := map[string]any{"op": "service_response", "id": "tp-topics", "service": "/rosapi/topics", "result": true, "values": map[string]any{"topics": []string{}, "types": []string{}}}
	cfg3 := upstream(t, func(c *websocket.Conn) { serveTopics(t, c, empty); hold(c) })
	got, err = Collect(context.Background(), cfg3)
	if err != nil || len(got) != 0 {
		t.Fatalf("empty %v %v", got, err)
	}
}

func TestROSDiscoveryFailures(t *testing.T) {
	for _, tc := range []struct {
		name   string
		mutate func(map[string]any)
		want   string
	}{
		{"service failure", func(m map[string]any) { m["result"] = false }, "service failed"},
		{"mismatched arrays", func(m map[string]any) { m["values"].(map[string]any)["types"] = []string{} }, "equal lengths"},
		{"duplicate", func(m map[string]any) { m["values"].(map[string]any)["topics"] = []string{"/odom", "/odom"} }, "duplicate"},
		{"bad topic", func(m map[string]any) { m["values"].(map[string]any)["topics"] = []string{"relative", "/odom"} }, "invalid"},
		{"bad values", func(m map[string]any) { m["values"] = nil }, "object"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := fixture(t)
			tc.mutate(f.Response)
			cfg := upstream(t, func(c *websocket.Conn) { serveTopics(t, c, f.Response); hold(c) })
			_, err := Discover(context.Background(), cfg)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("%v", err)
			}
		})
	}
	for _, tc := range []struct {
		name string
		cfg  map[string]any
		want string
	}{
		{"missing configured topic", map[string]any{"topics": []string{"/missing"}}, "not found"},
		{"topic cap", map[string]any{"max_topics": 1}, "exceeds"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := fixture(t)
			cfg := upstream(t, func(c *websocket.Conn) { serveTopics(t, c, f.Response); hold(c) })
			for k, v := range tc.cfg {
				cfg[k] = v
			}
			_, err := Discover(context.Background(), cfg)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatal(err)
			}
		})
	}
}

func TestROSCollectionFailures(t *testing.T) {
	for _, tc := range []struct {
		name  string
		frame any
		raw   []byte
		close bool
		want  string
	}{
		{name: "silent", want: "no ROS topic messages"},
		{name: "status error", frame: map[string]any{"op": "status", "level": "error", "msg": "type unavailable"}, want: "type unavailable"},
		{name: "fragment", frame: map[string]any{"op": "fragment"}, want: "unsupported"},
		{name: "bad message", frame: map[string]any{"op": "publish", "topic": "/battery", "msg": 42}, want: "ROS message object"},
		{name: "bad JSON", raw: []byte(`{"op":`), want: "invalid rosbridge JSON"},
		{name: "disconnect", close: true, want: "subscription"},
		{name: "oversized", frame: map[string]any{"op": "publish", "topic": "/battery", "msg": map[string]any{"data": strings.Repeat("x", 2048)}}, want: "read limit"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := fixture(t)
			cfg := upstream(t, func(c *websocket.Conn) {
				if !serveTopics(t, c, f.Response) {
					return
				}
				if readRequest(t, c, "subscribe") == nil {
					return
				}
				if readRequest(t, c, "subscribe") == nil {
					return
				}
				if tc.close {
					return
				}
				if tc.frame != nil {
					c.WriteJSON(tc.frame)
				}
				if tc.raw != nil {
					c.WriteMessage(websocket.TextMessage, tc.raw)
				}
				hold(c)
			})
			cfg["max_message_bytes"] = 1024
			got, err := Collect(context.Background(), cfg)
			if err == nil || !strings.Contains(err.Error(), tc.want) || got != nil {
				t.Fatalf("%v %v", got, err)
			}
		})
	}
}

func TestROSValidationAndCancellation(t *testing.T) {
	for _, bad := range []map[string]any{
		{"url": "http://localhost:9090"}, {"url": "ws:///missing"}, {"url": "ws://user:pass@localhost"},
		{"topics": []string{"relative"}}, {"topics": "/odom"}, {"topics": nil}, {"topics_service": "bad"},
		{"timeout_ms": 1}, {"sample_ms": 1.5}, {"max_topics": 0}, {"max_message_bytes": 999}, {"bearer_token": "a\nb"},
	} {
		cfg := map[string]any{"url": "ws://127.0.0.1:9090"}
		for k, v := range bad {
			cfg[k] = v
		}
		if _, err := Discover(context.Background(), cfg); err == nil {
			t.Fatalf("accepted %v", cfg)
		}
	}
	cfg := upstream(t, func(c *websocket.Conn) { hold(c) })
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(20*time.Millisecond, cancel)
	started := time.Now()
	_, err := Discover(ctx, cfg)
	if err == nil || time.Since(started) > time.Second {
		t.Fatalf("cancel %v", err)
	}
	cfg["timeout_ms"] = 100
	_, err = Discover(context.Background(), cfg)
	if err == nil {
		t.Fatal("silent rosapi should time out")
	}
	cfg["bearer_token"] = "wrong"
	_, err = Discover(context.Background(), cfg)
	if err == nil {
		t.Fatal("bad handshake auth should fail")
	}
	s := Schema()
	s["properties"].(map[string]any)["source_id"] = true
	if Schema()["properties"].(map[string]any)["source_id"] != nil {
		t.Fatal("schema shared state")
	}
}

func TestROSCollectionTotalDeadlineAndCancel(t *testing.T) {
	f := fixture(t)
	cfg := upstream(t, func(c *websocket.Conn) {
		if !serveTopics(t, c, f.Response) {
			return
		}
		if readRequest(t, c, "subscribe") == nil {
			return
		}
		if readRequest(t, c, "subscribe") == nil {
			return
		}
		c.WriteJSON(f.Publications[0])
		hold(c)
	})
	cfg["timeout_ms"] = 100
	cfg["sample_ms"] = 500
	got, err := Collect(context.Background(), cfg)
	if err == nil || got != nil {
		t.Fatalf("total deadline must fail, even with partial data: %v %v", got, err)
	}
	cfg["timeout_ms"] = 1000
	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(20*time.Millisecond, cancel)
	got, err = Collect(ctx, cfg)
	if err == nil || got != nil {
		t.Fatalf("cancel must fail: %v %v", got, err)
	}
}
