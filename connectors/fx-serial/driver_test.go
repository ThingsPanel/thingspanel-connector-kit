package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestLiveCaseAgainstProtocolSimulator(t *testing.T) {
	if testing.Short() {
		t.Skip("live simulator integration")
	}
	casePath := filepath.Join("live", "case.json")
	caseBytes, err := os.ReadFile(casePath)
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
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	_ = listener.Close()
	cmd := exec.Command("python3", filepath.Join("live", "sim.py"))
	cmd.Env = append(os.Environ(), "FX_SIM_PORT="+strconv.Itoa(port))
	if err := cmd.Start(); err != nil {
		t.Fatalf("start simulator: %v", err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill(); _, _ = cmd.Process.Wait() })
	localCfg := clone(testCase.Config)
	localCfg["host"] = "127.0.0.1"
	localCfg["port"] = port
	deadline := time.Now().Add(4 * time.Second)
	var devices []Device
	for {
		started := time.Now()
		devices, err = Discover(context.Background(), localCfg)
		if err == nil {
			if elapsed := time.Since(started); elapsed >= 4*time.Second {
				t.Fatalf("first discovery took %s", elapsed)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("simulator discovery failed: %v", err)
		}
		time.Sleep(20 * time.Millisecond)
	}
	if len(devices) != 1 || devices[0].ID != testCase.RemoteID {
		t.Fatalf("discover got %#v, want %q", devices, testCase.RemoteID)
	}
	for i := 0; i < 3; i++ {
		got, err := Collect(context.Background(), localCfg)
		if err != nil {
			t.Fatalf("collect pass %d: %v", i+1, err)
		}
		for key, want := range testCase.Expected {
			actual := got[testCase.RemoteID][key]
			matches := actual == want
			if expectedNumber, ok := want.(float64); ok {
				switch n := actual.(type) {
				case uint16:
					matches = int(n) == int(expectedNumber)
				case int:
					matches = n == int(expectedNumber)
				}
			}
			if !matches {
				t.Fatalf("pass %d field %s = %#v, want %#v", i+1, key, actual, want)
			}
		}
	}
}

func cfgForTest(addr string) map[string]any {
	host, portText, _ := net.SplitHostPort(addr)
	var port int
	fmt.Sscan(portText, &port)
	return map[string]any{"host": host, "port": port, "station": 5, "source_id": "test-line", "checksum": true,
		"registers": []any{map[string]any{"name": "temperature_raw", "address": 100, "count": 2}}}
}

func fakePLC(t *testing.T, reply func(net.Conn, []byte)) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	go func() {
		c, err := l.Accept()
		if err != nil {
			return
		}
		defer c.Close()
		// WR read frame has a fixed 17-byte length for this two-word fixture.
		request := make([]byte, 17)
		if _, err := io.ReadFull(c, request); err != nil {
			return
		}
		reply(c, request)
	}()
	return l.Addr().String()
}

func TestDiscoverAndCollectReadWRRegisters(t *testing.T) {
	addr := fakePLC(t, func(c net.Conn, req []byte) {
		want := buildWRRequest(5, 0, 100, 2, true)
		if string(req) != string(want) {
			t.Errorf("request = %q, want %q", req, want)
		}
		_, _ = c.Write([]byte{0x06, '0', '5', 'F', 'F'})
		frame := []byte{0x02, '0', '5', 'F', 'F'}
		frame = append(frame, []byte("1234ABCD")...)
		frame = append(frame, 0x03)
		_, _ = c.Write(append(frame, checksumCode(frame[1:])...))
	})
	cfg := cfgForTest(addr)
	devices, err := Discover(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	if len(devices) != 1 || devices[0].ID != "fx-test-line-05" {
		t.Fatalf("unexpected devices: %#v", devices)
	}
	// The driver performs a new live read for collection, so serve the second call too.
	addr = fakePLC(t, func(c net.Conn, _ []byte) {
		_, _ = c.Write([]byte{0x06, '0', '5', 'F', 'F'})
		frame := append([]byte{0x02, '0', '5', 'F', 'F'}, []byte("1234ABCD")...)
		frame = append(frame, 0x03)
		_, _ = c.Write(append(frame, checksumCode(frame[1:])...))
	})
	cfg = cfgForTest(addr)
	readings, err := Collect(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	got := readings[devices[0].ID]["temperature_raw"].([]uint16)
	if len(got) != 2 || got[0] != 0x1234 || got[1] != 0xABCD {
		t.Fatalf("unexpected words: %#v", got)
	}
}

func TestCollectRejectsBadResponseAndConfig(t *testing.T) {
	addr := fakePLC(t, func(c net.Conn, _ []byte) {
		_, _ = c.Write([]byte{0x15, '0', '5', 'F', 'F', '0', '2'})
	})
	if _, err := Collect(context.Background(), cfgForTest(addr)); err == nil || !strings.Contains(err.Error(), "NAK") {
		t.Fatalf("expected PLC NAK error, got %v", err)
	}
	cfg := cfgForTest(addr)
	cfg["station"] = 16
	if _, err := Collect(context.Background(), cfg); err == nil {
		t.Fatal("expected station range validation error")
	}
	cfg = cfgForTest(addr)
	cfg["registers"] = []any{map[string]any{"name": "bad", "address": 7999, "count": 2}}
	if _, err := Collect(context.Background(), cfg); err == nil {
		t.Fatal("expected D register range validation error")
	}
}

func TestWRFrameChecksumAndFormat(t *testing.T) {
	got := buildWRRequest(5, 0, 123, 2, true)
	wantPrefix := string([]byte{0x05}) + "05FFWR0D012302"
	if !strings.HasPrefix(string(got), wantPrefix) {
		t.Fatalf("request prefix = %q", got)
	}
	if !validChecksum(got[1:len(got)-2], got[len(got)-2:]) {
		t.Fatalf("bad request checksum %q", got)
	}
}
