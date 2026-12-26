package main

import (
	"context"
	"encoding/hex"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func testConfig(addr string) map[string]any {
	return map[string]any{"host": "127.0.0.1", "port": 1, "server_address": "000000000001", "timeout_ms": 1000,
		"points": []any{map[string]any{"name": "active_power", "oad": "00100200", "scale": 0.1}}}
}

func testResponse(oad [4]byte, value uint32) []byte {
	body := []byte{0xc3, 0x05, 0, 0, 0, 0, 0, 0, 0}
	body[7] = 1 // last octet of the six-byte configured server address
	hcs := crc16(body)
	body = append(body, byte(hcs), byte(hcs>>8))
	body = append(body, 0x85, 0x01, 0x01)
	body = append(body, oad[:]...)
	body = append(body, 0x01, 0x06, byte(value>>24), byte(value>>16), byte(value>>8), byte(value), 0x00)
	fcs := crc16(body)
	body = append(body, byte(fcs), byte(fcs>>8))
	out := []byte{0x68, byte(len(body)), byte(len(body) >> 8)}
	out = append(out, body...)
	return append(out, 0x16)
}

func TestDiscoverCollectThroughOfflineTCP(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	cfg := testConfig("")
	cfg["port"] = listener.Addr().(*net.TCPAddr).Port
	go func() {
		for i := 0; i < 2; i++ {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			frame, err := readFrame(conn)
			if err == nil {
				_, oad, piid, parseErr := requestFields(frame)
				if parseErr == nil && piid == 1 {
					_, _ = conn.Write(testResponse(oad, 1234))
				}
			}
			_ = conn.Close()
		}
	}()
	devices, err := Discover(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	if len(devices) != 1 || devices[0].ID != "dlt698-000000000001" {
		t.Fatalf("unexpected discovery result: %#v", devices)
	}
	values, err := Collect(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	if got := values[devices[0].ID]["active_power"]; got != float64(123.4) {
		t.Fatalf("scaled reading = %#v, want 123.4", got)
	}
}

func TestParseResponseRejectsBadChecksumAndDAR(t *testing.T) {
	var oad = [4]byte{0, 0x10, 2, 0}
	frame := testResponse(oad, 42)
	var address = [6]byte{0, 0, 0, 0, 0, 1}
	if v, err := parseResponse(frame, oad, 1, address); err != nil || v != uint64(42) {
		t.Fatalf("valid response = %#v, %v", v, err)
	}
	bad := append([]byte(nil), frame...)
	bad[len(bad)-4] ^= 0x80
	if _, err := parseResponse(bad, oad, 1, address); err == nil || !strings.Contains(err.Error(), "FCS mismatch") {
		t.Fatalf("bad checksum accepted or unclear: %v", err)
	}
	dar := testResponseDAR(oad, 4)
	if _, err := parseResponse(dar, oad, 1, address); err == nil || !strings.Contains(err.Error(), "DAR 4") {
		t.Fatalf("DAR response accepted or unclear: %v", err)
	}
}

func TestSchemaAndInvalidConfig(t *testing.T) {
	if _, ok := Schema()["properties"].(map[string]any); !ok {
		t.Fatal("schema properties must be map[string]any")
	}
	if _, err := parseSettings(map[string]any{"host": "localhost", "port": 4059, "server_address": "not-hex-value", "points": []any{map[string]any{"name": "x", "oad": "00000000"}}}); err == nil {
		t.Fatal("invalid address accepted")
	}
}

func TestCRC16PPPVector(t *testing.T) {
	if got := crc16([]byte("123456789")); got != 0x906e {
		t.Fatalf("PPP CRC-16 vector = %04x, want 906e", got)
	}
}

func TestOfflineSampleFixture(t *testing.T) {
	path := filepath.Join("testdata", "get_response_normal.hex")
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	frame, err := hex.DecodeString(strings.Join(strings.Fields(string(b)), ""))
	if err != nil {
		t.Fatal(err)
	}
	var oad = [4]byte{0, 0x10, 2, 0}
	var address = [6]byte{0, 0, 0, 0, 0, 1}
	if value, err := parseResponse(frame, oad, 1, address); err != nil || value != uint64(800) {
		t.Fatalf("fixture parse = %#v, %v", value, err)
	}
}

func testResponseDAR(oad [4]byte, dar byte) []byte {
	body := []byte{0xc3, 0x05, 0, 0, 0, 0, 0, 0, 0}
	body[7] = 1
	hcs := crc16(body)
	body = append(body, byte(hcs), byte(hcs>>8))
	body = append(body, 0x85, 0x01, 0x01)
	body = append(body, oad[:]...)
	body = append(body, 0, dar)
	fcs := crc16(body)
	body = append(body, byte(fcs), byte(fcs>>8))
	out := []byte{0x68, byte(len(body)), byte(len(body) >> 8)}
	out = append(out, body...)
	return append(out, 0x16)
}

func requestFields(frame []byte) (byte, [4]byte, byte, error) {
	var oad [4]byte
	if err := validateFrame(frame); err != nil {
		return 0, oad, 0, err
	}
	start := 4 + 1 + int(frame[4]&0x0f) + 1 + 1 + 2
	if start+8 > len(frame)-3 || frame[start] != 0x05 || frame[start+1] != 0x01 {
		return 0, oad, 0, fmt.Errorf("unexpected GET request APDU")
	}
	copy(oad[:], frame[start+3:start+7])
	return frame[4], oad, frame[start+2], nil
}
