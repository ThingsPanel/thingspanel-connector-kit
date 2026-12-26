package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	sdk "github.com/thingspanel/device-connector-sdk-go"
)

func pythonForTests(t *testing.T) string {
	t.Helper()
	python := os.Getenv("DLMS_TEST_PYTHON")
	if python == "" {
		python, _ = filepath.Abs(".venv/bin/python")
		if _, err := os.Stat(python); err != nil {
			python = "python3"
		}
	}
	// A missing optional runtime is a failure, not a skipped protocol test.
	cmd := exec.Command(python, "-B", "bridge/gurux_bridge.py", "--self-check")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("install bridge/requirements.txt first (DLMS_TEST_PYTHON selects venv): %v %s", err, out)
	}
	t.Setenv("DLMS_PYTHON", python)
	return python
}

type testMeter struct {
	t         *testing.T
	listener  net.Listener
	fixture   map[string]string
	mode      string
	mu        sync.Mutex
	requests  [][]byte
	conns     map[net.Conn]bool
	wg        sync.WaitGroup
	lowSecret []byte
}

func startMeter(t *testing.T, mode string) *testMeter {
	t.Helper()
	b, err := os.ReadFile("testdata/obis_session.json")
	if err != nil {
		t.Fatal(err)
	}
	var raw map[string]json.RawMessage
	if err = json.Unmarshal(b, &raw); err != nil {
		t.Fatal(err)
	}
	fixtures := map[string]string{}
	for key, val := range raw {
		var s string
		if json.Unmarshal(val, &s) == nil {
			fixtures[key] = s
		}
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	m := &testMeter{t: t, listener: ln, fixture: fixtures, mode: mode, conns: map[net.Conn]bool{}, lowSecret: []byte("owner-issued-unit-test-secret")}
	m.wg.Add(1)
	go func() {
		defer m.wg.Done()
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			m.mu.Lock()
			m.conns[conn] = true
			m.mu.Unlock()
			m.wg.Add(1)
			go func() {
				defer m.wg.Done()
				defer conn.Close()
				m.serve(conn)
			}()
		}
	}()
	t.Cleanup(func() {
		ln.Close()
		m.mu.Lock()
		for conn := range m.conns {
			conn.Close()
		}
		m.mu.Unlock()
		m.wg.Wait()
	})
	return m
}

func (m *testMeter) cfg() map[string]any {
	addr := m.listener.Addr().(*net.TCPAddr)
	return map[string]any{
		"host": "127.0.0.1", "port": addr.Port, "source_id": "meter-room-A",
		"points": []any{map[string]any{"key": "import_energy_wh", "obis": "1.0.1.8.0.255", "class_id": 3}},
	}
}

func (m *testMeter) hex(name string) []byte {
	b, err := hex.DecodeString(m.fixture[name])
	if err != nil {
		m.t.Errorf("bad fixture %s: %v", name, err)
	}
	return b
}

func (m *testMeter) serve(c net.Conn) {
	c.SetDeadline(time.Now().Add(10 * time.Second))
	for {
		header := make([]byte, 8)
		if _, err := io.ReadFull(c, header); err != nil {
			return
		}
		if binary.BigEndian.Uint16(header) != 1 {
			m.t.Error("expected WRAPPER version 1")
			return
		}
		pdu := make([]byte, binary.BigEndian.Uint16(header[6:8]))
		if _, err := io.ReadFull(c, pdu); err != nil || len(pdu) == 0 {
			return
		}
		m.mu.Lock()
		m.requests = append(m.requests, bytes.Clone(pdu))
		m.mu.Unlock()
		var response []byte
		switch pdu[0] {
		case 0x60: // AARQ
			if m.mode == "timeout" {
				// The client must kill its subprocess and close this connection.
				io.Copy(io.Discard, c)
				return
			}
			if m.mode == "low" {
				if !bytes.Contains(pdu, m.lowSecret) || !bytes.Contains(pdu, []byte{0x8b, 0x07, 0x60, 0x85, 0x74, 0x05, 0x08, 0x02, 0x01}) {
					m.t.Error("Low AARQ lacks authentication mechanism or supplied password")
					return
				}
			} else if !bytes.Equal(pdu, m.hex("aarq_none")) {
				m.t.Errorf("unexpected AARQ: %x", pdu)
				return
			}
			if m.mode == "rejected" {
				response = m.hex("aare_rejected")
			} else {
				response = m.hex("aare_accepted")
			}
		case 0xc0: // GET; no SET/ACTION or opaque JSON is accepted by this peer.
			if m.mode == "block" && bytes.Equal(pdu, m.hex("get_next_block")) {
				response = m.hex("energy_block_2")
				break
			}
			if len(pdu) != 13 || pdu[1] != 1 || pdu[12] != 0 {
				m.t.Errorf("unexpected GET structure: %x", pdu)
				return
			}
			selector := pdu[3:]
			switch {
			case bytes.Equal(selector, m.hex("get_serial")[3:]):
				response = m.hex("serial_response")
				if m.mode == "empty_serial" {
					response = []byte{0xc4, 1, pdu[2], 0, 9, 0}
				}
				if m.mode == "numeric_serial" {
					response = m.hex("energy_response")
				}
			case bytes.Equal(selector, m.hex("get_scaler")[3:]):
				response = m.hex("scaler_response")
				if m.mode == "scaler_denied" {
					response = m.hex("access_denied")
				}
				if m.mode == "scaler_zero" {
					response = []byte{0xc4, 1, pdu[2], 0, 2, 2, 15, 0, 22, 30}
				}
			case bytes.Equal(selector, m.hex("get_data")[3:]):
				response = m.hex(m.mode + "_response")
			case bytes.Equal(selector, m.hex("get_energy")[3:]):
				response = m.hex("energy_response")
				switch m.mode {
				case "block":
					response = m.hex("energy_block_1")
				case "denied":
					response = m.hex("access_denied")
				case "structure":
					response = []byte{0xc4, 1, pdu[2], 0, 2, 1, 17, 7}
				}
			default:
				m.t.Errorf("unconfigured COSEM selector: %x", selector)
				return
			}
			response[2] = pdu[2]
		case 0x62: // RLRQ
			if !bytes.Equal(pdu, m.hex("release_request")) {
				m.t.Error("unexpected release request")
				return
			}
			response = m.hex("release_response")
		default:
			m.t.Errorf("driver sent unsupported/mutating command: %x", pdu[0])
			return
		}
		out := make([]byte, 8+len(response))
		binary.BigEndian.PutUint16(out[0:2], 1)
		copy(out[2:4], header[4:6])
		copy(out[4:6], header[2:4])
		binary.BigEndian.PutUint16(out[6:8], uint16(len(response)))
		copy(out[8:], response)
		if m.mode == "wrong_address" {
			out[3] ^= 1
		}
		if m.mode == "truncated" {
			c.Write(out[:len(out)-2])
			return
		}
		// Deliberately separate the header and payload into short writes.
		for _, part := range [][]byte{out[:3], out[3:8], out[8:]} {
			if _, err := c.Write(part); err != nil {
				return
			}
		}
		if pdu[0] == 0x62 {
			return
		}
	}
}

func TestGuruxDiscoverCollectOverRealDLMS(t *testing.T) {
	pythonForTests(t)
	m := startMeter(t, "normal")
	cfg := m.cfg()
	before := marshal(cfg)
	devices, err := Discover(context.Background(), cfg)
	if err != nil || len(devices) != 1 {
		t.Fatalf("Discover: %v %+v", err, devices)
	}
	c, _ := parseDLMSConfig(cfg)
	expectedID, expectedName, _ := meterIdentity(c, m.fixture["serial_hex"])
	if devices[0].ID != expectedID || devices[0].Name != expectedName {
		t.Fatalf("unexpected meter identity: %+v", devices[0])
	}
	readings, err := Collect(context.Background(), cfg)
	if err != nil || len(readings) != 1 || len(readings[expectedID]) != 1 {
		t.Fatalf("Collect: %v %+v", err, readings)
	}
	if got := readings[expectedID]["import_energy_wh"]; got != json.Number("1234.5") {
		t.Fatalf("Register scaler -1 not applied: %v", got)
	}
	if marshal(cfg) != before {
		t.Fatal("input access-point configuration mutated")
	}
	// source_id is owned by the runtime, not part of a meter's remote identity.
	cfg["source_id"] = "another-source"
	d2, err := Discover(context.Background(), cfg)
	if err != nil || d2[0].ID != expectedID {
		t.Fatalf("unstable ID: %v %+v", err, d2)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	var countGet, countRelease int
	for _, pdu := range m.requests {
		if pdu[0] == 0xc0 {
			countGet++
		}
		if pdu[0] == 0x62 {
			countRelease++
		}
	}
	if countGet != 5 || countRelease != 3 {
		t.Fatalf("wrong actual DLMS traffic: GET=%d release=%d", countGet, countRelease)
	}
}

func TestGuruxLowAuthentication(t *testing.T) {
	pythonForTests(t)
	m := startMeter(t, "low")
	cfg := m.cfg()
	cfg["authentication"], cfg["password_env"] = "low", "DLMS_TEST_METER_PASSWORD"
	t.Setenv("DLMS_TEST_METER_PASSWORD", string(m.lowSecret))
	if _, err := Collect(context.Background(), cfg); err != nil {
		t.Fatal(err)
	}
}

func TestGuruxGETBlockTransfer(t *testing.T) {
	pythonForTests(t)
	m := startMeter(t, "block")
	readings, err := Collect(context.Background(), m.cfg())
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range readings {
		if v["import_energy_wh"] != json.Number("1234.5") {
			t.Fatalf("block data lost or scaled incorrectly: %v", v)
		}
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	found := false
	for _, pdu := range m.requests {
		if bytes.Equal(pdu, m.hex("get_next_block")) {
			found = true
		}
	}
	if !found {
		t.Fatal("bridge did not request the next DLMS block")
	}
}

func TestGuruxDataObject(t *testing.T) {
	pythonForTests(t)
	m := startMeter(t, "normal")
	cfg := m.cfg()
	cfg["points"] = []any{map[string]any{"key": "serial_octets", "obis": "0.0.96.1.0.255", "class_id": 1}}
	readings, err := Collect(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	for _, values := range readings {
		if values["serial_octets"] != "hex:"+m.fixture["serial_hex"] {
			t.Fatalf("Data object value not preserved: %v", values)
		}
	}
}

func TestGuruxTypedScalarData(t *testing.T) {
	pythonForTests(t)
	for _, tc := range []struct {
		mode string
		want any
	}{
		{"uint64", json.Number("18446744073709551615")},
		{"boolean", true}, {"string", "ok"}, {"float", json.Number("230.25")},
	} {
		t.Run(tc.mode, func(t *testing.T) {
			m := startMeter(t, tc.mode)
			cfg := m.cfg()
			cfg["points"] = []any{map[string]any{"key": "data", "obis": "1.0.1.8.0.255", "class_id": 1}}
			got, err := Collect(context.Background(), cfg)
			if err != nil || len(got) != 1 {
				t.Fatalf("Data scalar: %v %v", got, err)
			}
			for _, values := range got {
				if values["data"] != tc.want {
					t.Fatalf("typed scalar lost: got %v want %v", values, tc.want)
				}
			}
		})
	}
	// The library uses int/float subclasses even for scaler 0 and numeric IDs.
	for _, mode := range []string{"scaler_zero", "numeric_serial"} {
		t.Run(mode, func(t *testing.T) {
			m := startMeter(t, mode)
			devices, err := Discover(context.Background(), m.cfg())
			if err != nil || len(devices) != 1 {
				t.Fatalf("numeric serial Discover: %v %v", devices, err)
			}
			values, err := Collect(context.Background(), m.cfg())
			if err != nil || len(values[devices[0].ID]) != 1 {
				t.Fatalf("integer subclass collection: %v %v", values, err)
			}
			if mode == "scaler_zero" && values[devices[0].ID]["import_energy_wh"] != json.Number("12345") {
				t.Fatalf("scaler zero value: %v", values)
			}
		})
	}
	bad := startMeter(t, "nan")
	cfg := bad.cfg()
	cfg["points"] = []any{map[string]any{"key": "data", "obis": "1.0.1.8.0.255", "class_id": 1}}
	if values, err := Collect(context.Background(), cfg); err == nil || values != nil {
		t.Fatalf("NaN was accepted: %v %v", values, err)
	}
}

func TestGuruxWireFailuresReturnNoTelemetry(t *testing.T) {
	pythonForTests(t)
	for _, tc := range []struct{ mode, message string }{
		{"rejected", "association or OBIS read failed"},
		{"denied", "association or OBIS read failed"},
		{"scaler_denied", "association or OBIS read failed"},
		{"wrong_address", "transport or WRAPPER"},
		{"truncated", "transport or WRAPPER"},
		{"empty_serial", "value is empty"},
		{"structure", "value is empty"},
	} {
		t.Run(tc.mode, func(t *testing.T) {
			m := startMeter(t, tc.mode)
			readings, err := Collect(context.Background(), m.cfg())
			if err == nil || readings != nil || !strings.Contains(err.Error(), tc.message) {
				t.Fatalf("unexpected result: %v %v", readings, err)
			}
		})
	}
}

func TestGuruxDeadlineAndCancellation(t *testing.T) {
	pythonForTests(t)
	m := startMeter(t, "timeout")
	cfg := m.cfg()
	cfg["timeout_ms"] = 700
	start := time.Now()
	got, err := Collect(context.Background(), cfg)
	if got != nil || !errors.Is(err, context.DeadlineExceeded) || time.Since(start) > 3*time.Second {
		t.Fatalf("timeout not enforced: %v %v", got, err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err = Discover(ctx, cfg); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancellation not propagated: %v", err)
	}
}

func TestConfigValidationBeforeNetwork(t *testing.T) {
	base := map[string]any{"host": "127.0.0.1", "points": []any{map[string]any{"key": "watts", "obis": "1.0.1.7.0.255", "class_id": 3}}}
	for _, tc := range []struct {
		field string
		value any
	}{
		{"host", ""}, {"port", 0}, {"port", 65536}, {"port", 3.5},
		{"client_address", 0}, {"server_address", 65536}, {"timeout_ms", 1},
		{"authentication", "high_gmac"}, {"password_env", "SECRET"},
		{"serial_obis", "1.0.1.8.256.255"}, {"serial_obis", "1.0.1.8.00.255"},
		{"points", []any{}}, {"points", []any{map[string]any{"key": "x", "obis": "1.0.1.8.0.255", "class_id": 7}}},
		{"points", []any{map[string]any{"key": "x", "obis": "1.0.1.8.0.255", "class_id": 1}, map[string]any{"key": "x", "obis": "1.0.1.8.0.255", "class_id": 3}}},
	} {
		t.Run(fmt.Sprintf("%s=%v", tc.field, tc.value), func(t *testing.T) {
			cfg := clone(base)
			cfg[tc.field] = tc.value
			if _, err := Discover(context.Background(), cfg); err == nil {
				t.Fatal("invalid config accepted")
			}
		})
	}
	cfg := clone(base)
	cfg["authentication"], cfg["password_env"] = "low", "TP_PLUGIN_RUNTIME_TOKEN"
	if _, err := Discover(context.Background(), cfg); err == nil {
		t.Fatal("platform runtime token must not be selectable as a meter password")
	}
	cfg["authentication"], cfg["password_env"] = "low", "DLMS_MISSING_PASSWORD"
	t.Setenv("DLMS_MISSING_PASSWORD", "")
	if _, err := Collect(context.Background(), cfg); err == nil || !strings.Contains(err.Error(), "environment variable") {
		t.Fatalf("missing owner password accepted: %v", err)
	}
}

func TestIdentityAndRuntimeSchema(t *testing.T) {
	c := dlmsConfig{ServerAddress: 1}
	a, _, _ := meterIdentity(c, "313233")
	b, _, _ := meterIdentity(c, "313234")
	c.ServerAddress = 2
	d, _, _ := meterIdentity(c, "313233")
	if a == b || a == d {
		t.Fatal("meter/server identity collision")
	}
	if _, _, err := meterIdentity(c, ""); err == nil {
		t.Fatal("empty identity accepted")
	}
	if _, ok := Schema()["properties"].(map[string]any)["source_id"]; ok {
		t.Fatal("driver must leave source_id to runtime")
	}
	h := newHandler(sdk.ConnectorInfo{})
	form, err := h.FormConfig(context.Background())
	if err != nil || form.Schema["properties"].(map[string]any)["source_id"] == nil {
		t.Fatalf("runtime schema extension failed: %v", err)
	}
	// FormConfig must not mutate future Schema() results.
	if reflect.DeepEqual(form.Schema, Schema()) {
		t.Fatal("schema state unexpectedly shared")
	}
}

func TestBridgeOutputBoundAndIntegerPreservation(t *testing.T) {
	b := &cappedBuffer{limit: 4}
	_, err := io.Copy(b, io.LimitReader(strings.NewReader("too-large"), 9))
	if err == nil || b.buffer.Len() > 4 {
		t.Fatal("child output bypassed the size bound")
	}
	if !validScalar(json.Number("18446744073709551615")) || validScalar(nil) || validScalar([]any{1}) {
		t.Fatal("invalid scalar handling")
	}
	var encoded bytes.Buffer
	if err := json.NewEncoder(&encoded).Encode(map[string]any{"counter": json.Number("18446744073709551615")}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(encoded.String(), "18446744073709551615") {
		t.Fatal("uint64 precision lost")
	}
}

func TestListDevicesUsesSameRealMeterID(t *testing.T) {
	pythonForTests(t)
	m := startMeter(t, "normal")
	h := newHandler(sdk.ConnectorInfo{})
	cfg := m.cfg()
	devices, err := h.ListDevices(context.Background(), sdk.DeviceListRequest{Voucher: marshal(cfg), Page: 1, PageSize: 10})
	if err != nil || devices.Total != 1 || len(devices.List) != 1 {
		t.Fatalf("SDK discovery: %v %+v", err, devices)
	}
	remote := value(parseMap(devices.List[0].ProtocolConfig), "remote_id")
	readings, err := Collect(context.Background(), cfg)
	if err != nil || len(readings[remote]) != 1 {
		t.Fatalf("runtime remote_id disagrees with collection: %s %v", remote, err)
	}
	if devices.List[0].DeviceNumber != deviceNumber("meter-room-A", remote) {
		t.Fatal("runtime device number changed")
	}
}
