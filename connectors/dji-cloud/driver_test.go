package main

import (
	"context"
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	mqtt "github.com/eclipse/paho.mqtt.golang"
	broker "github.com/mochi-mqtt/server/v2"
	"github.com/mochi-mqtt/server/v2/listeners"
	"github.com/mochi-mqtt/server/v2/packets"
)

func TestParseOSD(t *testing.T) {
	sample, err := os.ReadFile(filepath.Join("testdata", "osd-dock.json"))
	if err != nil {
		t.Fatal(err)
	}
	data, err := parseOSD("thing/product/DOCK-001/osd", sample, "DOCK-001")
	if err != nil || data["mode_code"] != float64(3) || data["latitude"] != 39.9 {
		t.Fatalf("valid DJI OSD rejected or parsed incorrectly: data=%v err=%v", data, err)
	}
	for _, tc := range []struct{ topic, payload string }{
		{"thing/product/OTHER/osd", `{"data":{"x":1}}`},
		{"thing/product/DOCK-001/osd", `{bad`},
		{"thing/product/DOCK-001/osd", `{"data":null}`},
	} {
		if _, err := parseOSD(tc.topic, []byte(tc.payload), "DOCK-001"); err == nil {
			t.Errorf("expected rejection for topic=%q payload=%q", tc.topic, tc.payload)
		}
	}
}

func TestDiscoverAndCollectFromMQTT(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	_ = ln.Close()
	s := broker.New(nil)
	if err := s.AddHook(new(allowTestClients), nil); err != nil {
		t.Fatal(err)
	}
	if err := s.AddListener(listeners.NewTCP(listeners.Config{ID: "test", Address: addr})); err != nil {
		t.Fatal(err)
	}
	go func() { _ = s.Serve() }()
	t.Cleanup(func() { _ = s.Close() })
	brokerURL := "tcp://" + addr
	deadline := time.Now().Add(3 * time.Second)
	for {
		conn, e := net.DialTimeout("tcp", addr, 100*time.Millisecond)
		if e == nil {
			_ = conn.Close()
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("test broker did not start: %v", e)
		}
		time.Sleep(20 * time.Millisecond)
	}
	cfg := map[string]any{"broker_url": brokerURL, "gateway_sn": "DOCK-001", "username": "fixture", "password": "fixture", "listen_timeout_seconds": 1}
	publisher := mqtt.NewClient(mqtt.NewClientOptions().AddBroker(brokerURL).SetClientID("dji-fixture-publisher"))
	ct := publisher.Connect()
	if !ct.WaitTimeout(2*time.Second) || ct.Error() != nil {
		t.Fatalf("fixture publisher connect: %v", ct.Error())
	}
	t.Cleanup(func() { publisher.Disconnect(50) })
	post := func() {
		t.Helper()
		payload, _ := json.Marshal(map[string]any{"tid": "offline-fixture", "timestamp": 1700000000000, "data": map[string]any{"latitude": 39.9, "longitude": 116.4, "mode_code": 3}})
		p := publisher.Publish("thing/product/DOCK-001/osd", 0, false, payload)
		if !p.WaitTimeout(time.Second) || p.Error() != nil {
			t.Fatalf("publish fixture OSD: %v", p.Error())
		}
	}
	go func() { time.Sleep(100 * time.Millisecond); post() }()
	devices, err := Discover(context.Background(), cfg)
	if err != nil || len(devices) != 1 || devices[0].ID != "DOCK-001" {
		t.Fatalf("Discover result=%+v err=%v", devices, err)
	}
	go func() { time.Sleep(100 * time.Millisecond); post() }()
	readings, err := Collect(context.Background(), cfg)
	if err != nil || readings["DOCK-001"]["mode_code"] != float64(3) {
		t.Fatalf("Collect result=%v err=%v", readings, err)
	}
}

type allowTestClients struct{ broker.HookBase }

func (h *allowTestClients) ID() string { return "allow-test-clients" }
func (h *allowTestClients) Provides(b byte) bool {
	return b == broker.OnConnectAuthenticate || b == broker.OnACLCheck
}
func (h *allowTestClients) OnConnectAuthenticate(_ *broker.Client, _ packets.Packet) bool {
	return true
}
func (h *allowTestClients) OnACLCheck(_ *broker.Client, _ string, _ bool) bool { return true }

func TestParseConfigRejectsIncompleteOrUnsafeSN(t *testing.T) {
	base := map[string]any{"broker_url": "ssl://broker.example.com:8883", "gateway_sn": "DOCK-001", "username": "u", "password": "p"}
	if _, err := parseConfig(base); err != nil {
		t.Fatal(err)
	}
	for _, sn := range []string{"", "DOCK/+/x", "DOCK 001"} {
		cfg := clone(base)
		cfg["gateway_sn"] = sn
		if _, err := parseConfig(cfg); err == nil {
			t.Errorf("accepted invalid gateway SN %q", sn)
		}
	}
	cfg := clone(base)
	cfg["broker_url"] = "http://broker.example.com"
	if _, err := parseConfig(cfg); err == nil {
		t.Error("accepted non-MQTT URL")
	}
}

// TestExternalLabSimulator is an opt-in check for the runnable cmd/labsim
// process. Start it separately, then set DJI_LABSIM_URL to its MQTT address.
func TestExternalLabSimulator(t *testing.T) {
	endpoint := strings.TrimSpace(os.Getenv("DJI_LABSIM_URL"))
	if endpoint == "" {
		t.Skip("set DJI_LABSIM_URL to test the running lab simulator")
	}
	cfg := map[string]any{"broker_url": endpoint, "gateway_sn": "LAB-DJI-DOCK-001", "username": "lab", "password": "lab", "listen_timeout_seconds": 1}
	devices, err := Discover(context.Background(), cfg)
	if err != nil || len(devices) != 1 || devices[0].ID != "LAB-DJI-DOCK-001" {
		t.Fatalf("simulator Discover=%+v err=%v", devices, err)
	}
	readings, err := Collect(context.Background(), cfg)
	if err != nil || readings["LAB-DJI-DOCK-001"]["height"] != float64(34.17) || readings["LAB-DJI-DOCK-001"]["mode_code"] != float64(3) {
		t.Fatalf("simulator Collect=%v err=%v", readings, err)
	}
}
