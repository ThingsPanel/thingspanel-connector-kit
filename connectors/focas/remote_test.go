package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	sdk "github.com/thingspanel/device-connector-sdk-go"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func startPythonGateway(t *testing.T, script string, args ...string) string {
	t.Helper()
	python, err := exec.LookPath("python3")
	if err != nil {
		t.Fatal("python3 required for independent gateway tests")
	}
	cmd := exec.Command(python, append([]string{"-B", script}, args...)...)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })
	ready := make(chan string, 1)
	go func() {
		s := bufio.NewScanner(stdout)
		if s.Scan() {
			ready <- s.Text()
		} else {
			ready <- ""
		}
	}()
	select {
	case line := <-ready:
		var v struct {
			Port int `json:"port"`
		}
		if json.Unmarshal([]byte(line), &v) != nil || v.Port == 0 {
			t.Fatal("gateway startup failed")
		}
		return fmt.Sprintf("http://127.0.0.1:%d", v.Port)
	case <-time.After(4 * time.Second):
		t.Fatal("gateway startup timeout")
	}
	return ""
}
func caseRemote(t *testing.T) map[string]any {
	t.Helper()
	var c struct {
		Config map[string]any `json:"config"`
	}
	if err := json.Unmarshal([]byte(fileText(t, "live/case.json")), &c); err != nil {
		t.Fatal(err)
	}
	return c.Config
}
func assertRemoteRounds(t *testing.T, cfg map[string]any) {
	t.Helper()
	for i := 0; i < 4; i++ {
		ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
		devices, err := Discover(ctx, cfg)
		cancel()
		if err != nil || len(devices) != 1 || devices[0].ID != "focas-628555aadbd4b388a949eb6542775f36" {
			t.Fatalf("discover %v %v", devices, err)
		}
		rows, err := Collect(context.Background(), cfg)
		if err != nil {
			t.Fatal(err)
		}
		row := rows[devices[0].ID]
		if row["spindle_speed_raw"] != int64(2500) || row["feedrate_raw"] != int64(1250) || row["run_code"] != 3 {
			t.Fatal(row)
		}
		h := newHandler(sdk.ConnectorInfo{})
		listed, err := h.ListDevices(context.Background(), sdk.DeviceListRequest{Voucher: marshal(cfg), Page: 1, PageSize: 10})
		if err != nil || len(listed.List) != 1 || listed.List[0].DeviceNumber != "tp-8ae1f684eaa9abaa96c77bdf6337" {
			t.Fatalf("binding %v %v", listed, err)
		}
	}
}
func TestIndependentRemoteSimulator(t *testing.T) {
	cfg := caseRemote(t)
	t.Setenv("FOCAS_BRIDGE_PATH", "/absent/no-local-fallback")
	cfg["bridge_url"] = startPythonGateway(t, "live/sim.py", "--port", "0")
	assertRemoteRounds(t, cfg)
}
func TestRealGatewayUsesNativeDriver(t *testing.T) {
	t.Setenv("FOCAS_BRIDGE_PATH", nativeBridge(t))
	t.Setenv("FOCAS_GATEWAY_TOKEN", "test-only-runtime-token")
	t.Setenv("FOCAS_CNC_HOST", "cnc.example")
	cfg := caseRemote(t)
	cfg["bridge_url"] = startPythonGateway(t, "bridge/server.py", "--port", "0")
	cfg["bridge_token"] = "test-only-runtime-token"
	assertRemoteRounds(t, cfg)
	cfg["bridge_token"] = "wrong"
	if _, err := Collect(context.Background(), cfg); err == nil || !strings.Contains(err.Error(), "401") {
		t.Fatal(err)
	}
	cfg["bridge_token"] = "test-only-runtime-token"
	cfg["path"] = 2
	if _, err := Discover(context.Background(), cfg); err == nil || !strings.Contains(err.Error(), "400") {
		t.Fatal(err)
	}
}
func TestRemoteGuards(t *testing.T) {
	for _, endpoint := range []string{"http://example.com", "file:///tmp/snapshot", "https://user:pass@example.com", "https://example.com?token=secret"} {
		cfg := accessConfig()
		cfg["bridge_url"] = endpoint
		if _, err := parseFOCASConfig(cfg); err == nil {
			t.Fatal("accepted", endpoint)
		}
	}
	for _, kind := range []string{"malformed", "oversize", "redirect", "wrongpath", "missing", "unauthorized", "timeout"} {
		t.Run(kind, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/v1/read" || r.Method != "POST" {
					t.Error("unexpected request")
				}
				switch kind {
				case "malformed":
					fmt.Fprint(w, "{")
				case "oversize":
					fmt.Fprint(w, strings.Repeat("x", 65537))
				case "redirect":
					http.Redirect(w, r, "/other", 302)
				case "wrongpath":
					fmt.Fprint(w, strings.Replace(fileText(t, "testdata/collect.json"), `"path":1`, `"path":2`, 1))
				case "missing":
					fmt.Fprint(w, `{"protocol":"focas-read/1","path":1}`)
				case "unauthorized":
					w.WriteHeader(401)
				case "timeout":
					select {
					case <-r.Context().Done():
					case <-time.After(time.Second):
					}
				}
			}))
			defer srv.Close()
			cfg := accessConfig()
			cfg["bridge_url"] = srv.URL
			cfg["bridge_allow_http"] = true
			ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
			defer cancel()
			if rows, err := Collect(ctx, cfg); err == nil || rows != nil {
				t.Fatalf("accepted %s %v", kind, rows)
			}
		})
	}
}
