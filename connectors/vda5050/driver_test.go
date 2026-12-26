package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	mqtt "github.com/eclipse/paho.mqtt.golang"
)

func fixture(t *testing.T, version string, stamp time.Time) map[string]any {
	t.Helper()
	b, err := os.ReadFile("testdata/state-" + version + ".json")
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err = json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	m["timestamp"] = stamp.UTC().Format(time.RFC3339Nano)
	return m
}
func encoded(t *testing.T, m map[string]any) []byte {
	t.Helper()
	b, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	return b
}
func stateTopic(m map[string]any) string {
	return "vda5050/v" + rawString(m, "version")[:1] + "/" + rawString(m, "manufacturer") + "/" + rawString(m, "serialNumber") + "/state"
}
func testConfig() upstreamConfig {
	c, _ := parseUpstream(map[string]any{"broker": "tcp://localhost:1883"})
	return c
}

func TestOfficialVersionsAndNormalization(t *testing.T) {
	now := time.Now()
	for _, v := range []string{"2.0.0", "2.1.0", "3.0.0"} {
		t.Run(v, func(t *testing.T) {
			m := fixture(t, v, now)
			r, err := decodeState(testConfig(), stateTopic(m), encoded(t, m), now)
			if err != nil {
				t.Fatal(err)
			}
			if r.Telemetry["battery_charge"] != 72.5 || r.Telemetry["position_x"] != 1.25 || r.Telemetry["position_localized"] != true || r.Telemetry["safety_estop"] != "NONE" || r.Telemetry["battery_voltage"] != 48.2 {
				t.Fatalf("bad normalized state: %#v", r.Telemetry)
			}
			if v == "3.0.0" && (r.Telemetry["error_level"] != "CRITICAL" || r.Telemetry["battery_current"] != -3.5 || r.Telemetry["error_count"] != 2) {
				t.Fatal(r.Telemetry)
			}
			if v == "2.1.0" && r.Telemetry["battery_range"] != 120.25 {
				t.Fatal("2.1 fractional range lost")
			}
			if !strings.Contains(r.Telemetry["errors_json"].(string), "batteryLow") {
				t.Fatal("error details lost")
			}
		})
	}
	old := fixture(t, "2.1.0", now)
	newer := fixture(t, "3.0.0", now)
	newer["serialNumber"] = old["serialNumber"]
	a, _ := decodeState(testConfig(), stateTopic(old), encoded(t, old), now)
	b, _ := decodeState(testConfig(), stateTopic(newer), encoded(t, newer), now)
	if a.ID == "" || a.ID != b.ID {
		t.Fatal("upgrade changes remote ID")
	}
}

func TestInvalidProtocolMessages(t *testing.T) {
	now := time.Now()
	cases := []struct {
		name, version string
		modify        func(map[string]any)
		topic         string
	}{
		{"missing-battery", "2.1.0", func(m map[string]any) { delete(m, "batteryState") }, ""},
		{"missing-header", "2.1.0", func(m map[string]any) { delete(m, "headerId") }, ""},
		{"battery-string", "2.1.0", func(m map[string]any) { object(m, "batteryState")["batteryCharge"] = "72" }, ""},
		{"negative-charge", "2.1.0", func(m map[string]any) { object(m, "batteryState")["batteryCharge"] = -1 }, ""},
		{"fractional-2.0-health", "2.0.0", func(m map[string]any) { object(m, "batteryState")["batteryHealth"] = 95.5 }, ""},
		{"null-errors", "2.1.0", func(m map[string]any) { m["errors"] = nil }, ""},
		{"wrong-error-level-2.x", "2.1.0", func(m map[string]any) {
			m["errors"] = []any{map[string]any{"errorType": "blocked", "errorLevel": "URGENT"}}
		}, ""},
		{"wrong-position-3.0", "3.0.0", func(m map[string]any) {
			p := object(m, "mobileRobotPosition")
			delete(p, "localized")
			p["positionInitialized"] = true
		}, ""},
		{"old-charge-name-3.0", "3.0.0", func(m map[string]any) {
			p := object(m, "powerSupply")
			delete(p, "stateOfCharge")
			p["batteryCharge"] = 50
		}, ""},
		{"old-estop-name-3.0", "3.0.0", func(m map[string]any) {
			p := object(m, "safetyState")
			delete(p, "activeEmergencyStop")
			p["eStop"] = "NONE"
		}, ""},
		{"future-version", "2.1.0", func(m map[string]any) { m["version"] = "2.2.0" }, ""},
		{"v1", "2.1.0", func(m map[string]any) { m["version"] = "1.1.0" }, ""},
		{"bad-timestamp", "2.1.0", func(m map[string]any) { m["timestamp"] = "yesterday" }, ""},
		{"stale", "2.1.0", func(m map[string]any) { m["timestamp"] = now.Add(-91 * time.Second).Format(time.RFC3339Nano) }, ""},
		{"future-clock", "2.1.0", func(m map[string]any) { m["timestamp"] = now.Add(time.Minute).Format(time.RFC3339Nano) }, ""},
		{"identity-mismatch", "2.1.0", nil, "vda5050/v2/Other/R21/state"},
		{"major-mismatch", "2.1.0", nil, "vda5050/v3/FleetBot/R21/state"},
		{"non-state-topic", "2.1.0", nil, "vda5050/v2/FleetBot/R21/connection"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := fixture(t, tc.version, now)
			if tc.modify != nil {
				tc.modify(m)
			}
			topic := tc.topic
			if topic == "" {
				topic = stateTopic(m)
			}
			if _, err := decodeState(testConfig(), topic, encoded(t, m), now); err == nil {
				t.Fatal("accepted invalid state")
			}
		})
	}
	for _, b := range [][]byte{[]byte(`{`), []byte(`null`), []byte(`[]`), make([]byte, 1024*1024+1)} {
		if _, err := decodeState(testConfig(), "vda5050/v2/FleetBot/R21/state", b, now); err == nil {
			t.Fatal("accepted invalid payload")
		}
	}
}

func TestOptionalPositionAndErrorRecovery(t *testing.T) {
	now := time.Now()
	m := fixture(t, "3.0.0", now)
	delete(m, "mobileRobotPosition")
	m["errors"] = []any{}
	r, err := decodeState(testConfig(), stateTopic(m), encoded(t, m), now)
	if err != nil {
		t.Fatal(err)
	}
	if r.Telemetry["position_available"] != false || r.Telemetry["position_x"] != nil || r.Telemetry["error_level"] != "NONE" || r.Telemetry["errors_json"] != "[]" {
		t.Fatal(r.Telemetry)
	}
}

func TestConfigValidation(t *testing.T) {
	if _, ok := Schema()["properties"].(map[string]any); !ok {
		t.Fatal("properties type")
	}
	for _, cfg := range []map[string]any{
		{}, {"broker": 42}, {"broker": "http://localhost:1883"}, {"broker": "tcp://user:secret@localhost:1883"},
		{"broker": "tcp://localhost:1883", "interface_name": "bad/+"}, {"broker": "tcp://localhost:1883", "manufacturer": "#"},
		{"broker": "tcp://localhost:1883", "sample_window_ms": 1.5}, {"broker": "tcp://localhost:1883", "max_age_seconds": 0},
		{"broker": "tcp://localhost:1883", "tls_ca_file": "ca.pem"}, {"broker": "ssl://localhost:8883", "tls_cert_file": "cert.pem"},
		{"broker": "tcp://localhost:1883", "major_version": "v1"},
	} {
		if _, err := parseUpstream(cfg); err == nil {
			t.Fatalf("accepted invalid config: %#v", cfg)
		}
	}
	c, err := parseUpstream(map[string]any{"broker": "wss://localhost/mqtt", "manufacturer": "FleetBot", "serial_number": "R21", "major_version": "v2"})
	if err != nil {
		t.Fatal(err)
	}
	if qos, ok := c.filters()["vda5050/v2/FleetBot/R21/state"]; !ok || qos != 0 || len(c.filters()) != 1 {
		t.Fatal(c.filters())
	}
}

func TestReceiveOrdering(t *testing.T) {
	now := time.Now()
	s := &upstreamSession{cfg: testConfig(), states: map[string]stateRecord{}}
	m := fixture(t, "2.1.0", now)
	s.receive(stateTopic(m), encoded(t, m))
	m["timestamp"] = now.Add(-time.Second).Format(time.RFC3339Nano)
	object(m, "batteryState")["batteryCharge"] = 1
	s.receive(stateTopic(m), encoded(t, m))
	for _, r := range s.states {
		if r.Telemetry["battery_charge"] != 72.5 {
			t.Fatal("older message replaced new state")
		}
	}
	if len(s.states) != 1 {
		t.Fatal(s.states)
	}
}

func closeTestSessions() {
	sessionPool.Lock()
	all := sessionPool.sessions
	sessionPool.sessions = map[upstreamConfig]*upstreamSession{}
	for _, s := range all {
		if s.idle != nil {
			s.idle.Stop()
		}
	}
	sessionPool.Unlock()
	for _, s := range all {
		s.connectMu.Lock()
		if s.client != nil {
			s.client.Disconnect(0)
		}
		s.connectMu.Unlock()
	}
}

// Uses a real, isolated loopback Mosquitto process; never contacts external robots/brokers.
func localBroker(t *testing.T, extra string) string {
	t.Helper()
	bin, err := exec.LookPath("mosquitto")
	if err != nil {
		if _, e := os.Stat("/opt/homebrew/sbin/mosquitto"); e == nil {
			bin = "/opt/homebrew/sbin/mosquitto"
		} else if os.Getenv("VDA5050_REQUIRE_MQTT_TESTS") == "1" {
			t.Fatal("install mosquitto to run MQTT integration tests")
		} else {
			t.Skip("mosquitto unavailable; set VDA5050_REQUIRE_MQTT_TESTS=1 to require integration")
		}
	}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := l.Addr().(*net.TCPAddr).Port
	l.Close()
	dir := t.TempDir()
	path := filepath.Join(dir, "mosquitto.conf")
	if extra == "" {
		extra = "allow_anonymous true\n"
	}
	if err := os.WriteFile(path, []byte(fmt.Sprintf("listener %d 127.0.0.1\npersistence false\n%s", port, extra)), 0600); err != nil {
		t.Fatal(err)
	}
	logPath := filepath.Join(dir, "broker.log")
	log, err := os.Create(logPath)
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(bin, "-c", path)
	cmd.Stdout = log
	cmd.Stderr = log
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { closeTestSessions(); _ = cmd.Process.Kill(); _ = cmd.Wait(); _ = log.Close() })
	addr := fmt.Sprintf("127.0.0.1:%d", port)
	deadline := time.Now().Add(3 * time.Second)
	for {
		c, e := net.DialTimeout("tcp", addr, 50*time.Millisecond)
		if e == nil {
			c.Close()
			break
		}
		if time.Now().After(deadline) {
			b, _ := os.ReadFile(logPath)
			t.Fatalf("broker failed: %s", b)
		}
		time.Sleep(10 * time.Millisecond)
	}
	return "tcp://" + addr
}

func publisher(t *testing.T, broker string) mqtt.Client {
	t.Helper()
	c := mqtt.NewClient(mqtt.NewClientOptions().AddBroker(broker).SetClientID(fmt.Sprintf("fixture-%d", time.Now().UnixNano())).SetAutoReconnect(false))
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := waitMQTT(ctx, c.Connect()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Disconnect(0) })
	return c
}
func publishState(t *testing.T, c mqtt.Client, m map[string]any, retained bool) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := waitMQTT(ctx, c.Publish(stateTopic(m), 1, retained, encoded(t, m))); err != nil {
		t.Fatal(err)
	}
}

func TestMQTTDiscoverCollectLiveAndIsolation(t *testing.T) {
	broker := localBroker(t, "")
	p := publisher(t, broker)
	now := time.Now()
	for _, v := range []string{"2.0.0", "2.1.0", "3.0.0"} {
		publishState(t, p, fixture(t, v, now), true)
	}
	cfg := map[string]any{"broker": broker, "sample_window_ms": 100}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	devices, err := Discover(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if len(devices) != 3 {
		t.Fatal(devices)
	}
	readings, err := Collect(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range devices {
		if readings[d.ID]["battery_charge"] != 72.5 {
			t.Fatal("Discover/Collect IDs differ", d, readings)
		}
	}
	// Non-retained state published between calls must be received by the live subscription.
	m := fixture(t, "2.1.0", now.Add(time.Millisecond))
	object(m, "batteryState")["batteryCharge"] = 61.25
	publishState(t, p, m, false)
	readings, err = Collect(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if readings["vda5050:vda5050/FleetBot/R21"]["battery_charge"] != 61.25 {
		t.Fatal("missed live non-retained state", readings)
	}
	// Same physical robot changes topic major; its binding remains stable.
	upgrade := fixture(t, "3.0.0", now.Add(2*time.Millisecond))
	upgrade["serialNumber"] = "R21"
	publishState(t, p, upgrade, false)
	readings, err = Collect(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if len(readings) != 3 || readings["vda5050:vda5050/FleetBot/R21"]["protocol_version"] != "3.0.0" {
		t.Fatal("upgrade broke ID", readings)
	}
	// Access-point filtering is enforced in subscriptions and message validation.
	filtered := clone(cfg)
	filtered["serial_number"] = "R20"
	filtered["major_version"] = "v2"
	items, err := Discover(ctx, filtered)
	if err != nil || len(items) != 1 || !strings.HasSuffix(items[0].ID, "/R20") {
		t.Fatal(items, err)
	}
	other := clone(cfg)
	other["interface_name"] = "another-interface"
	if data, err := Collect(ctx, other); err == nil || len(data) != 0 {
		t.Fatal("cross-interface leakage", data, err)
	}
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if data, e := Collect(ctx, cfg); e != nil || len(data) != 3 {
				t.Errorf("concurrent collection: %v, %v", data, e)
			}
		}()
	}
	wg.Wait()
}

func TestMQTTRejectsInvalidAndStaleStates(t *testing.T) {
	broker := localBroker(t, "")
	p := publisher(t, broker)
	m := fixture(t, "3.0.0", time.Now())
	object(m, "powerSupply")["stateOfCharge"] = 101
	publishState(t, p, m, true)
	m = fixture(t, "2.1.0", time.Now().Add(-2*time.Minute))
	publishState(t, p, m, true)
	cfg := map[string]any{"broker": broker, "sample_window_ms": 100}
	if data, err := Discover(context.Background(), cfg); err == nil || len(data) != 0 || !strings.Contains(err.Error(), "rejected messages: 2") {
		t.Fatal(data, err)
	}
	if data, err := Collect(context.Background(), cfg); err == nil || len(data) != 0 {
		t.Fatal(data, err)
	}
}

func TestMQTTCachedStateExpires(t *testing.T) {
	broker := localBroker(t, "")
	p := publisher(t, broker)
	m := fixture(t, "2.1.0", time.Now().Add(-800*time.Millisecond))
	publishState(t, p, m, true)
	cfg := map[string]any{"broker": broker, "sample_window_ms": 20, "max_age_seconds": 1}
	if _, err := Discover(context.Background(), cfg); err != nil {
		t.Fatal(err)
	}
	time.Sleep(250 * time.Millisecond)
	if data, err := Collect(context.Background(), cfg); err == nil || len(data) != 0 {
		t.Fatal("published expired state", data, err)
	}
}

func TestMQTTFixtureReplayScript(t *testing.T) {
	python, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("optional replay script requires python3")
	}
	if _, err := exec.LookPath("mosquitto_pub"); err != nil {
		t.Skip("optional replay script requires mosquitto_pub")
	}
	broker := localBroker(t, "")
	_, port, err := net.SplitHostPort(strings.TrimPrefix(broker, "tcp://"))
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(python, "scripts/replay.py", "--port", port, "--count", "1", "--retain")
	if b, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("replay failed: %v: %s", err, b)
	}
	items, err := Discover(context.Background(), map[string]any{"broker": broker, "sample_window_ms": 100})
	if err != nil || len(items) != 3 {
		t.Fatal(items, err)
	}
}

func TestMQTTDeniedAndContextCancellation(t *testing.T) {
	broker := localBroker(t, "allow_anonymous false\n")
	if _, err := Discover(context.Background(), map[string]any{"broker": broker, "sample_window_ms": 10}); err == nil {
		t.Fatal("accepted unauthorized client")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Collect(ctx, map[string]any{}); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	goodBroker := localBroker(t, "")
	ctx, cancel = context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	if _, err := Discover(ctx, map[string]any{"broker": goodBroker, "sample_window_ms": 1000}); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal(err)
	}
}
