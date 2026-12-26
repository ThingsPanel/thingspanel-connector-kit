package main

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	sdk "github.com/thingspanel/device-connector-sdk-go"
)

func TestDiscoverAndCollectUseStableOTBRNodeIDs(t *testing.T) {
	body, err := os.ReadFile(filepath.Join("testdata", "otbr-devices.json"))
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.Header.Get("Accept") == "" {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
		switch r.URL.Path {
		case "/api/devices":
			w.Header().Set("Content-Type", "application/vnd.api+json")
			_, _ = w.Write(body)
		case "/api/node":
			t.Errorf("fallback should not be requested when the device collection is populated")
			http.NotFound(w, r)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	cfg := map[string]any{"endpoint": srv.URL}

	devices, err := Discover(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	if len(devices) != 2 || devices[0].ID != "96518e5497d5b9f3" || devices[1].ID != "aabbccddeeff0011" {
		t.Fatalf("unexpected stable device IDs: %#v", devices)
	}
	readings, err := Collect(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	if len(readings) != 2 || readings[devices[0].ID]["thread_state"] != "leader" || readings[devices[1].ID]["thread_rloc16"] != "0x2401" {
		t.Fatalf("unexpected node-status readings: %#v", readings)
	}
	for _, reading := range readings {
		for key := range reading {
			if strings.Contains(strings.ToLower(key), "matter") || strings.Contains(strings.ToLower(key), "temperature") {
				t.Fatalf("driver exposed out-of-scope telemetry field %q", key)
			}
		}
	}
}

func TestSDKDevicePickerFlowUsesOTBRDiscoverResults(t *testing.T) {
	body, err := os.ReadFile(filepath.Join("testdata", "otbr-devices.json"))
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/devices" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write(body)
	}))
	defer srv.Close()
	h := newHandler(sdk.ConnectorInfo{})
	resp, err := h.ListDevices(context.Background(), sdk.DeviceListRequest{Voucher: `{"endpoint":"` + srv.URL + `","source_id":"lab"}`, Page: 1, PageSize: 10})
	if err != nil || resp.Total != 2 || len(resp.List) != 2 {
		t.Fatalf("device picker response = %#v, error = %v", resp, err)
	}
	var remote map[string]any
	if err := json.Unmarshal([]byte(resp.List[0].ProtocolConfig), &remote); err != nil {
		t.Fatal(err)
	}
	remoteID, _ := remote["remote_id"].(string)
	readings, err := Collect(context.Background(), map[string]any{"endpoint": srv.URL})
	if err != nil || len(readings[remoteID]) == 0 {
		t.Fatalf("picker ID %q did not resolve to collected status, error = %v", remoteID, err)
	}
}

func TestDiscoverFallsBackToReadOnlyNodeEndpoint(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/devices" {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		if r.URL.Path != "/api/node" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(`{"data":{"id":"item-id","type":"threadBorderRouter","attributes":{"extAddress":"0011223344556677","state":"child"}}}`))
	}))
	defer srv.Close()
	got, err := Discover(context.Background(), map[string]any{"endpoint": srv.URL})
	if err != nil || len(got) != 1 || got[0].ID != "0011223344556677" {
		t.Fatalf("fallback result = %#v, error = %v", got, err)
	}
}

func TestDriverRejectsInvalidEndpointAndHTTPFailure(t *testing.T) {
	if _, err := Discover(context.Background(), map[string]any{}); err == nil {
		t.Fatal("expected missing endpoint error")
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "denied", http.StatusUnauthorized)
	}))
	defer srv.Close()
	if _, err := Collect(context.Background(), map[string]any{"endpoint": srv.URL}); err == nil || !strings.Contains(err.Error(), "HTTP 401") {
		t.Fatalf("expected clear HTTP failure, got %v", err)
	}
}

func TestFleetlabOTBRSimulatorAgainstCase(t *testing.T) {
	python, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("python3 is required for the live simulator integration test")
	}
	caseBytes, err := os.ReadFile(filepath.Join("live", "case.json"))
	if err != nil {
		t.Fatal(err)
	}
	var testCase struct {
		Config   map[string]any `json:"config"`
		RemoteID string         `json:"remote_id"`
		Expected map[string]any `json:"expected"`
	}
	if err := json.Unmarshal(caseBytes, &testCase); err != nil {
		t.Fatal(err)
	}
	// Bind the standalone process to an available local port and use a URL
	// override so this test never depends on a Docker network alias.
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	_ = listener.Close()
	// The committed simulator uses 8081 for the container alias. For local
	// integration testing, rewrite only a temporary copy to the chosen port.
	source, err := os.ReadFile(filepath.Join("live", "sim.py"))
	if err != nil {
		t.Fatal(err)
	}
	tmp := filepath.Join(t.TempDir(), "sim.py")
	simSource := strings.Replace(string(source), "8081", strconv.Itoa(port), 1)
	if err := os.WriteFile(tmp, []byte(simSource), 0600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(python, tmp)
	cmd.Env = append(os.Environ(), "PYTHONUNBUFFERED=1")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_, _ = cmd.Process.Wait()
	})
	localCfg := clone(testCase.Config)
	localCfg["endpoint"] = "http://127.0.0.1:" + strconv.Itoa(port)
	deadline := time.Now().Add(4 * time.Second)
	var devices []Device
	for time.Now().Before(deadline) {
		devices, err = Discover(context.Background(), localCfg)
		if err == nil {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	if err != nil {
		t.Fatalf("simulator Discover failed within 4 seconds: %v", err)
	}
	found := false
	for _, device := range devices {
		if device.ID == testCase.RemoteID {
			found = true
		}
	}
	if !found {
		t.Fatalf("case remote_id %q absent from Discover results %#v", testCase.RemoteID, devices)
	}
	for poll := 0; poll < 3; poll++ {
		readings, collectErr := Collect(context.Background(), localCfg)
		if collectErr != nil {
			t.Fatal(collectErr)
		}
		for key, want := range testCase.Expected {
			if got := readings[testCase.RemoteID][key]; got != want {
				t.Fatalf("poll %d field %s = %#v, want %#v", poll+1, key, got, want)
			}
		}
	}
}
