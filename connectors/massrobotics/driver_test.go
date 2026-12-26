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

const sampleUUID = "4f5c9b2a-6d17-4e8c-9b31-0a2d7f6c8e45"

func sampleReports(t *testing.T) (string, string) {
	t.Helper()
	identity, err := os.ReadFile("testdata/identity.json")
	if err != nil {
		t.Fatal(err)
	}
	status, err := os.ReadFile("testdata/status.json")
	if err != nil {
		t.Fatal(err)
	}
	return string(identity), string(status)
}

func resetReportCache() {
	reportCache.Lock()
	reportCache.items = map[string]*observedReport{}
	reportCache.Unlock()
}

func websocketReceiver(t *testing.T) *httptest.Server {
	t.Helper()
	upgrader := websocket.Upgrader{CheckOrigin: func(*http.Request) bool { return true }}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		receiveReports(context.Background(), conn)
	}))
	t.Cleanup(server.Close)
	return server
}

func sendReports(t *testing.T, server *httptest.Server, frames ...string) {
	t.Helper()
	url := "ws" + strings.TrimPrefix(server.URL, "http")
	conn, _, err := websocket.DefaultDialer.Dial(url, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, frame := range frames {
		if err := conn.WriteMessage(websocket.TextMessage, []byte(frame)); err != nil {
			t.Fatal(err)
		}
	}
	_ = conn.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.CloseNormalClosure, "done"), time.Now().Add(time.Second))
	_ = conn.Close()
}

func TestMassRoboticsDiscoverAndCollect(t *testing.T) {
	resetReportCache()
	identity, status := sampleReports(t)
	server := websocketReceiver(t)
	sendReports(t, server, identity, status)
	deadline := time.Now().Add(time.Second)
	for {
		reportCache.RLock()
		ready := reportCache.items[sampleUUID] != nil && reportCache.items[sampleUUID].status != nil
		reportCache.RUnlock()
		if ready || time.Now().After(deadline) {
			break
		}
		time.Sleep(time.Millisecond)
	}

	devices, err := Discover(context.Background(), map[string]any{"source_id": "test-cell"})
	if err != nil {
		t.Fatal(err)
	}
	if len(devices) != 1 || devices[0].ID != sampleUUID || devices[0].Name != "MR1-0007" {
		t.Fatalf("unexpected discovered devices: %#v", devices)
	}
	readings, err := Collect(context.Background(), map[string]any{"source_id": "test-cell"})
	if err != nil {
		t.Fatal(err)
	}
	got := readings[sampleUUID]
	if got == nil || got["operationalState"] != "navigating" || got["batteryPercentage"] != float64(82.5) {
		t.Fatalf("unexpected status report: %#v", got)
	}
	location, ok := got["location"].(map[string]any)
	if !ok || location["x"] != float64(12.5) {
		t.Fatalf("location was not preserved: %#v", got["location"])
	}
}

func TestMassRoboticsRejectsInvalidAndWrongReports(t *testing.T) {
	resetReportCache()
	identity, status := sampleReports(t)
	var id map[string]any
	if err := json.Unmarshal([]byte(identity), &id); err != nil {
		t.Fatal(err)
	}
	id["uuid"] = "not-a-uuid"
	badUUID, _ := json.Marshal(id)
	var state map[string]any
	if err := json.Unmarshal([]byte(status), &state); err != nil {
		t.Fatal(err)
	}
	state["operationalState"] = "invented-state"
	wrongState, _ := json.Marshal(state)
	var combined map[string]any
	if err := json.Unmarshal([]byte(identity), &combined); err != nil {
		t.Fatal(err)
	}
	for k, v := range state {
		combined[k] = v
	}
	combined["operationalState"] = "idle"
	bothReports, _ := json.Marshal(combined)
	server := websocketReceiver(t)
	sendReports(t, server, "not-json", string(badUUID), string(wrongState), string(bothReports))
	devices, err := Discover(context.Background(), nil)
	if err != nil || len(devices) != 0 {
		t.Fatalf("invalid reports should not discover devices, got %#v, err %v", devices, err)
	}
	readings, err := Collect(context.Background(), nil)
	if err != nil || len(readings) != 0 {
		t.Fatalf("invalid reports should not collect telemetry, got %#v, err %v", readings, err)
	}
}

func TestMassRoboticsRejectsCanceledCalls(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Discover(ctx, nil); err == nil {
		t.Fatal("Discover should return canceled context")
	}
	if _, err := Collect(ctx, nil); err == nil {
		t.Fatal("Collect should return canceled context")
	}
}
