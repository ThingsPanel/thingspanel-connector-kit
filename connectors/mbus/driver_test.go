package main

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"
)

// This offline fixture is a captured-shape RSP_UD frame built from EN 13757
// field definitions. It carries one 32-bit volume record (VIF 0x13, value 12.345 m3).
func sampleResponse(address byte) []byte {
	payload := []byte{0x08, address, 0x72, 0x78, 0x56, 0x34, 0x12, 0x2d, 0x01, 0x01, 0x07, 0, 0, 0, 0, 0x04, 0x13, 0x39, 0x30, 0, 0}
	frame := []byte{0x68, byte(len(payload)), byte(len(payload)), 0x68}
	frame = append(frame, payload...)
	var sum byte
	for _, b := range payload {
		sum += b
	}
	frame = append(frame, sum, 0x16)
	return frame
}
func TestDiscoverCollectThroughTCPBridge(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	go func() {
		for {
			c, e := listener.Accept()
			if e != nil {
				return
			}
			go func(conn net.Conn) {
				defer conn.Close()
				req := make([]byte, 5)
				if _, e := io.ReadFull(conn, req); e != nil {
					return
				}
				if req[0] != 0x10 || req[1] != 0x4b || req[3] != req[1]+req[2] || req[4] != 0x16 {
					return
				}
				_, _ = conn.Write(sampleResponse(req[2]))
			}(c)
		}
	}()
	host, portText, err := net.SplitHostPort(listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	var port int
	_, _ = fmtSscan(portText, &port)
	cfg := map[string]any{"host": host, "port": port, "addresses": []any{1.0}, "timeout_ms": 1000}
	devices, err := Discover(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	if len(devices) != 1 || devices[0].ID != "mbus-001-12345678-012d" {
		t.Fatalf("unexpected discovery: %#v", devices)
	}
	data, err := Collect(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	reading := data[devices[0].ID]
	if reading == nil {
		t.Fatalf("missing stable ID %q in %#v", devices[0].ID, data)
	}
	if reading["volume_m3"] != 12.345 || reading["volume_m3_unit"] != "m3" {
		t.Fatalf("unexpected volume decoding: %#v", reading)
	}
}
func fmtSscan(s string, v *int) (int, error) { return fmt.Sscan(s, v) }
func TestRejectInvalidConfiguration(t *testing.T) {
	cases := []map[string]any{{"host": "127.0.0.1", "port": 0, "addresses": []any{1.0}}, {"host": "127.0.0.1", "port": 1000, "addresses": []any{251.0}}, {"host": "127.0.0.1", "port": 1000, "addresses": []any{1.0, 1.0}}}
	for _, cfg := range cases {
		if _, _, _, err := settings(cfg); err == nil {
			t.Fatalf("accepted invalid config %#v", cfg)
		}
	}
}
func TestRejectChecksumAndAddressMismatch(t *testing.T) {
	frame := sampleResponse(1)
	bad := append([]byte(nil), frame...)
	bad[len(bad)-2]++
	if _, err := parseRSP(bad, 1); err == nil {
		t.Fatal("accepted bad checksum")
	}
	if _, err := parseRSP(frame, 2); err == nil {
		t.Fatal("accepted wrong response address")
	}
}
func TestDecodeRecordRejectsTruncatedPayload(t *testing.T) {
	if _, err := decodeRecords([]byte{0x04, 0x13, 0x01}); err == nil {
		t.Fatal("accepted truncated record")
	}
}
func TestSchemaAndJSONConfigNumbers(t *testing.T) {
	raw := `{"host":"127.0.0.1","port":1000,"addresses":[1],"timeout_ms":1000}`
	var cfg map[string]any
	if err := json.Unmarshal([]byte(raw), &cfg); err != nil {
		t.Fatal(err)
	}
	if _, _, d, err := settings(cfg); err != nil || d != time.Second {
		t.Fatalf("settings %v %v", d, err)
	}
	if _, ok := Schema()["properties"].(map[string]any)["addresses"]; !ok {
		t.Fatal("addresses missing from schema")
	}
}

func TestOfflineHexSample(t *testing.T) {
	raw, err := os.ReadFile("samples/rsp_ud_water.hex")
	if err != nil {
		t.Fatal(err)
	}
	frame, err := hex.DecodeString(strings.Join(strings.Fields(string(raw)), ""))
	if err != nil {
		t.Fatal(err)
	}
	meter, err := parseRSP(frame, 1)
	if err != nil {
		t.Fatal(err)
	}
	if meter.Readings["volume_m3"] != 12.345 {
		t.Fatalf("offline sample decoded as %#v", meter.Readings)
	}
}

func TestDiscoverCollectThroughPythonLabSimulator(t *testing.T) {
	portListener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := portListener.Addr().(*net.TCPAddr).Port
	_ = portListener.Close()
	cmd := exec.Command("python3", "live/sim.py", strconv.Itoa(port))
	cmd.Stdout = io.Discard
	cmd.Stderr = io.Discard
	if err := cmd.Start(); err != nil {
		t.Skipf("python3 lab simulator unavailable: %v", err)
	}
	defer func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	}()
	deadline := time.Now().Add(2 * time.Second)
	for {
		conn, e := net.DialTimeout("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)), 50*time.Millisecond)
		if e == nil {
			_ = conn.Close()
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("lab simulator did not listen: %v", e)
		}
		time.Sleep(10 * time.Millisecond)
	}
	caseBytes, err := os.ReadFile("live/case.json")
	if err != nil {
		t.Fatal(err)
	}
	var labCase struct {
		Config   map[string]any `json:"config"`
		RemoteID string         `json:"remote_id"`
		Expected map[string]any `json:"expected"`
	}
	if err := json.Unmarshal(caseBytes, &labCase); err != nil {
		t.Fatal(err)
	}
	cfg := labCase.Config
	cfg["host"], cfg["port"] = "127.0.0.1", port
	discoveryStart := time.Now()
	devices, err := Discover(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	if time.Since(discoveryStart) >= 4*time.Second {
		t.Fatalf("first discovery took %s", time.Since(discoveryStart))
	}
	if len(devices) != 1 || devices[0].ID != labCase.RemoteID {
		t.Fatalf("unexpected simulator discovery: %#v", devices)
	}
	readings, err := Collect(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	if readings[devices[0].ID]["volume_m3"] != labCase.Expected["volume_m3"] || readings[devices[0].ID]["primary_address"] != int(labCase.Expected["primary_address"].(float64)) {
		t.Fatalf("unexpected simulator readings: %#v", readings)
	}
}
