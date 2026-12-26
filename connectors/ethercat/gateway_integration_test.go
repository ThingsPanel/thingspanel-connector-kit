//go:build !fleetlab

package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func startPython(t *testing.T, script string, extra []string, env []string) string {
	t.Helper()
	python, err := exec.LookPath("python3")
	if err != nil {
		t.Fatal("python3 is required for bridge integration tests")
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	listener.Close()
	args := []string{script}
	args = append(args, extra...)
	if script == "live/sim.py" {
		env = append(env, fmt.Sprintf("PORT=%d", port))
	} else {
		args = append(args, "--host", "127.0.0.1", "--port", fmt.Sprint(port))
	}
	cmd := exec.Command(python, args...)
	cmd.Env = append(os.Environ(), env...)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })
	addr := fmt.Sprintf("127.0.0.1:%d", port)
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		c, e := net.DialTimeout("tcp", addr, 50*time.Millisecond)
		if e == nil {
			c.Close()
			return "http://" + addr
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("python server did not start within 3 seconds")
	return ""
}

func TestDefaultBuildExternalSimulator(t *testing.T) {
	endpoint := startPython(t, "live/sim.py", nil, nil)
	b, err := os.ReadFile("live/case.json")
	if err != nil {
		t.Fatal(err)
	}
	var c struct {
		Config   map[string]any `json:"config"`
		RemoteID string         `json:"remote_id"`
		Expected map[string]any `json:"expected"`
	}
	if err = json.Unmarshal(b, &c); err != nil {
		t.Fatal(err)
	}
	c.Config["gateway_url"] = endpoint
	for i := 0; i < 4; i++ {
		start := time.Now()
		devices, e := Discover(context.Background(), c.Config)
		if e != nil {
			t.Fatal(e)
		}
		if time.Since(start) > 4*time.Second || len(devices) != 1 || devices[0].ID != c.RemoteID {
			t.Fatalf("discovery mismatch: %#v", devices)
		}
		data, e := Collect(context.Background(), c.Config)
		if e != nil {
			t.Fatal(e)
		}
		for k, v := range c.Expected {
			if data[c.RemoteID][k] != v {
				t.Fatalf("%s = %v, want %v", k, data[c.RemoteID][k], v)
			}
		}
	}
	c.Config["gateway_token"] = "wrong"
	if _, err := Discover(context.Background(), c.Config); err == nil {
		t.Fatal("bad authentication accepted")
	}
	c.Config["gateway_url"] = endpoint + "?token=invalid"
	if _, err := Discover(context.Background(), c.Config); err == nil {
		t.Fatal("query URL accepted")
	}
}

func TestRealBridgeCLIAndValidation(t *testing.T) {
	// This temporary CLI fixture records the exact argv received by the real
	// bridge. It does not replace the production bridge implementation.
	dir := t.TempDir()
	binary := filepath.Join(dir, "ethercat")
	argv := filepath.Join(dir, "argv")
	script := "#!/bin/sh\nprintf '%s\\n' \"$@\" > \"$ARGV_FILE\"\nif [ \"$3\" = upload ]; then printf '125\\n'; else printf '1  5555:0  OP  +  CLI fixture\\n'; fi\n"
	if err := os.WriteFile(binary, []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	endpoint := startPython(t, "bridge/igh_gateway.py", []string{"--ethercat-bin", binary}, []string{"ETHERCAT_GATEWAY_TOKEN=integration-only", "ARGV_FILE=" + argv})
	cfg := map[string]any{"gateway_url": endpoint, "gateway_token": "integration-only"}
	devices, err := Discover(context.Background(), cfg)
	if err != nil || len(devices) != 1 {
		t.Fatalf("%v %v", devices, err)
	}
	b, err := os.ReadFile(argv)
	if err != nil || string(b) != "-m\n0\nslaves\n" {
		t.Fatalf("argv=%q error=%v", b, err)
	}
	cfg["objects"] = []any{map[string]any{"name": "measured_value", "index": "0x2000", "subindex": "1", "type": "uint16", "scale": 0.1}}
	readings, err := Collect(context.Background(), cfg)
	if err != nil || readings["position-1"]["measured_value"] != 12.5 {
		t.Fatalf("bridge upload: %#v %v", readings, err)
	}
	b, err = os.ReadFile(argv)
	if err != nil || string(b) != "-m\n0\nupload\n--position\n1\n--type\nuint16\n0x2000\n0x1\n" {
		t.Fatalf("upload argv=%q error=%v", b, err)
	}
	for _, body := range []string{`{"command":"download","master":0}`, `{"command":"upload","master":0,"position":1,"type":"uint16","index":"-1","subindex":"0"}`, `{"command":"slaves","master":0,"shell":"id"}`} {
		req, _ := http.NewRequest(http.MethodPost, endpoint+"/v1/ethercat/read", strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer integration-only")
		resp, e := http.DefaultClient.Do(req)
		if e != nil {
			t.Fatal(e)
		}
		resp.Body.Close()
		if resp.StatusCode != 400 {
			t.Fatalf("status=%d", resp.StatusCode)
		}
	}
}
