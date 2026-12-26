package main

import (
	"bytes"
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/bluenviron/gomavlib/v3/pkg/dialect"
	"github.com/bluenviron/gomavlib/v3/pkg/dialects/common"
	"github.com/bluenviron/gomavlib/v3/pkg/frame"
	"github.com/bluenviron/gomavlib/v3/pkg/message"
	sdk "github.com/thingspanel/device-connector-sdk-go"
)

func fixtures(t *testing.T) [][]byte {
	t.Helper()
	data, err := os.ReadFile("testdata/telemetry.hex")
	if err != nil {
		t.Fatal(err)
	}
	var frames [][]byte
	for _, line := range strings.Fields(string(data)) {
		b, err := hex.DecodeString(line)
		if err != nil {
			t.Fatal(err)
		}
		frames = append(frames, b)
	}
	return frames
}

func encode(t *testing.T, sys, comp byte, version frame.WriterOutVersion, msgs ...message.Message) []byte {
	t.Helper()
	rw := &dialect.ReadWriter{Dialect: common.Dialect}
	if err := rw.Initialize(); err != nil {
		t.Fatal(err)
	}
	var b bytes.Buffer
	w := &frame.Writer{ByteWriter: &b, DialectRW: rw, OutVersion: version, OutSystemID: sys, OutComponentID: comp}
	if err := w.Initialize(); err != nil {
		t.Fatal(err)
	}
	for _, m := range msgs {
		if err := w.WriteMessage(m); err != nil {
			t.Fatal(err)
		}
	}
	return b.Bytes()
}
func heartbeat() *common.MessageHeartbeat {
	return &common.MessageHeartbeat{Type: common.MAV_TYPE_QUADROTOR, Autopilot: common.MAV_AUTOPILOT_ARDUPILOTMEGA, MavlinkVersion: 3}
}

// Upstream emulation sends actual protocol bytes over loopback, not a driver stub.
func upstream(t *testing.T, transport string, frames [][]byte, fragmented bool) map[string]any {
	t.Helper()
	if transport == "udp" {
		reserve, err := net.ListenPacket("udp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		addr := reserve.LocalAddr().String()
		reserve.Close()
		sender, err := net.ListenPacket("udp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		target, err := net.ResolveUDPAddr("udp", addr)
		if err != nil {
			t.Fatal(err)
		}
		done := make(chan struct{})
		exited := make(chan struct{})
		go func() {
			defer close(exited)
			tick := time.NewTicker(10 * time.Millisecond)
			defer tick.Stop()
			for {
				select {
				case <-done:
					return
				case <-tick.C:
					for _, f := range frames {
						_, _ = sender.WriteTo(f, target)
					}
				}
			}
		}()
		t.Cleanup(func() { close(done); sender.Close(); <-exited })
		return map[string]any{"transport": transport, "address": addr, "sample_ms": 180}
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	exited := make(chan struct{})
	go func() {
		defer close(exited)
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			func() {
				defer conn.Close()
				for _, f := range frames {
					if fragmented {
						for _, b := range f {
							if _, err := conn.Write([]byte{b}); err != nil {
								return
							}
						}
					} else {
						if _, err := conn.Write(f); err != nil {
							return
						}
					}
				}
			}()
		}
	}()
	t.Cleanup(func() { listener.Close(); <-exited })
	return map[string]any{"transport": transport, "address": listener.Addr().String(), "sample_ms": 180}
}

func TestDiscoverCollectRealWire(t *testing.T) {
	for _, transport := range []string{"udp", "tcp"} {
		t.Run(transport, func(t *testing.T) {
			cfg := upstream(t, transport, fixtures(t), transport == "tcp")
			devices, err := Discover(context.Background(), cfg)
			if err != nil {
				t.Fatal(err)
			}
			if len(devices) != 2 || devices[0].ID != "mavlink-system-42" || devices[1].ID != "mavlink-system-43" {
				t.Fatalf("devices: %+v", devices)
			}
			data, err := Collect(context.Background(), cfg)
			if err != nil {
				t.Fatal(err)
			}
			for _, d := range devices {
				got := data[d.ID]
				want := map[string]any{"armed": true, "custom_mode": uint32(7), "system_battery_voltage_v": 12.0, "system_battery_current_a": 3.5, "system_battery_remaining_pct": 75, "battery_c1_0_voltage_v": 12.0, "battery_c1_0_current_a": 3.5, "battery_c1_0_temperature_c": 25.34, "battery_c1_0_consumed_wh": 100.0, "gps_latitude_deg": 39.9, "gps_longitude_deg": 116.4, "gps_altitude_msl_m": 123.45, "gps_speed_mps": 2.5, "gps_course_deg": 90.0, "gps_hdop": 0.8, "gps_satellites": 14, "position_relative_altitude_m": 12.34, "velocity_east_mps": -2.5, "heading_deg": 90.0}
				for k, v := range want {
					if got[k] != v {
						t.Errorf("%s %s got %v (%T), want %v", d.ID, k, got[k], got[k], v)
					}
				}
			}
		})
	}
}

func TestRuntimeDiscoveryUsesStableIDsAndSource(t *testing.T) {
	cfg := upstream(t, "tcp", fixtures(t), false)
	cfg["source_id"] = "hangar-a"
	h := newHandler(sdk.ConnectorInfo{})
	form, err := h.FormConfig(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if form.Schema["properties"].(map[string]any)["source_id"] == nil {
		t.Fatal("missing runtime source_id")
	}
	res, err := h.ListDevices(context.Background(), sdk.DeviceListRequest{Voucher: marshal(cfg), Page: 1, PageSize: 10})
	if err != nil {
		t.Fatal(err)
	}
	if res.Total != 2 {
		t.Fatal(res)
	}
	for _, d := range res.List {
		if !strings.Contains(d.ProtocolConfig, "mavlink-system-") || !strings.HasPrefix(d.DeviceNumber, "tp-") {
			t.Fatal(d)
		}
	}
}

func TestRejectInvalidProtocol(t *testing.T) {
	good := fixtures(t)[0]
	corrupt := append([]byte(nil), good...)
	corrupt[len(corrupt)-1] ^= 0xff
	signed := append([]byte(nil), fixtures(t)[5]...)
	signed[2] = 1
	signed = append(signed, make([]byte, 13)...)
	// Signed frame must have a correct CRC before signature rejection can be exercised.
	signedCRC := checksum(append(append([]byte(nil), signed[1:len(signed)-15]...), 50))
	signed[len(signed)-15], signed[len(signed)-14] = byte(signedCRC), byte(signedCRC>>8)
	rw := &dialect.ReadWriter{Dialect: common.Dialect}
	if err := rw.Initialize(); err != nil {
		t.Fatal(err)
	}
	reader := &frame.Reader{ByteReader: bytes.NewReader(signed), DialectRW: rw}
	if err := reader.Initialize(); err != nil {
		t.Fatal(err)
	}
	parsed, err := reader.Read()
	if err != nil {
		t.Fatalf("signed fixture must pass framing and CRC before driver rejection: %v", err)
	}
	if parsed.(*frame.V2Frame).Signature == nil {
		t.Fatal("signed fixture has no signature")
	}
	gcs := heartbeat()
	gcs.Type = common.MAV_TYPE_GCS
	invalidAutopilot := heartbeat()
	invalidAutopilot.Autopilot = common.MAV_AUTOPILOT_INVALID
	cases := map[string][][]byte{
		"crc": {corrupt}, "truncated": {good[:5]}, "json": {[]byte(`{"heartbeat":true}`)}, "signed": {signed},
		"gcs": {encode(t, 1, 1, frame.V2, gcs)}, "invalid-autopilot": {encode(t, 1, 1, frame.V2, invalidAutopilot)},
		"system-zero": {encode(t, 0, 1, frame.V2, heartbeat())}, "other-component": {encode(t, 1, 2, frame.V2, heartbeat())},
		"no-heartbeat": fixtures(t)[1:5],
	}
	for name, frames := range cases {
		t.Run(name, func(t *testing.T) {
			cfg := upstream(t, "udp", frames, false)
			if data, err := Collect(context.Background(), cfg); err == nil || data != nil {
				t.Fatalf("invalid input accepted: %v %v", data, err)
			}
		})
	}
}

func checksum(b []byte) uint16 {
	crc := uint16(65535)
	for _, v := range b {
		tmp := uint16(v) ^ (crc & 255)
		tmp ^= (tmp << 4) & 255
		crc = (crc >> 8) ^ (tmp << 8) ^ (tmp << 3) ^ (tmp >> 4)
	}
	return crc
}

func TestRecoveryAndMultiFrameUDP(t *testing.T) {
	f := fixtures(t)
	corrupt := append([]byte(nil), f[0]...)
	corrupt[len(corrupt)-1] ^= 1
	wire := append([]byte{0xff, 0x00}, corrupt...)
	for _, p := range f {
		wire = append(wire, p...)
	}
	cfg := upstream(t, "udp", [][]byte{wire}, false)
	got, err := Collect(context.Background(), cfg)
	if err != nil || len(got) != 2 {
		t.Fatalf("%v %v", got, err)
	}
}

func TestUnknownReadingsClearEarlierValues(t *testing.T) {
	unknownBattery := &common.MessageBatteryStatus{Temperature: 32767, CurrentBattery: -1, CurrentConsumed: -1, EnergyConsumed: -1, BatteryRemaining: -1}
	for i := range unknownBattery.Voltages {
		unknownBattery.Voltages[i] = 65535
	}
	unknownGPS := &common.MessageGpsRawInt{FixType: 1, Eph: 65535, Epv: 65535, Vel: 65535, Cog: 65535, SatellitesVisible: 255}
	unknownSys := &common.MessageSysStatus{VoltageBattery: 65535, CurrentBattery: -1, BatteryRemaining: -1}
	frames := fixtures(t)[:5]
	frames = append(frames, encode(t, 42, 1, frame.V2, unknownBattery, unknownGPS, unknownSys))
	cfg := upstream(t, "tcp", frames, false)
	got, err := Collect(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{"battery_c1_0_voltage_v", "battery_c1_0_temperature_c", "system_battery_voltage_v", "gps_latitude_deg", "gps_altitude_msl_m", "gps_hdop", "gps_speed_mps", "gps_satellites"} {
		if _, ok := got["mavlink-system-42"][k]; ok {
			t.Errorf("stale %s", k)
		}
	}
}

func TestBatteryComponentNamespaceAndExtension(t *testing.T) {
	b := &common.MessageBatteryStatus{Id: 2, VoltagesExt: [4]uint16{4000}, CurrentBattery: -200, EnergyConsumed: -1, CurrentConsumed: -1, BatteryRemaining: 0, Temperature: 0}
	for i := range b.Voltages {
		b.Voltages[i] = 4000
	}
	frames := [][]byte{encode(t, 42, 1, frame.V2, heartbeat()), encode(t, 42, 180, frame.V2, b)}
	cfg := upstream(t, "tcp", frames, false)
	got, err := Collect(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	d := got["mavlink-system-42"]
	if d["battery_c180_2_voltage_v"] != 44.0 || d["battery_c180_2_current_a"] != -2.0 || d["battery_c180_2_remaining_pct"] != 0 {
		t.Fatal(d)
	}
}

func TestConfigurationAndCancellation(t *testing.T) {
	for _, cfg := range []map[string]any{
		{}, {"transport": "serial", "address": "127.0.0.1:14550"}, {"transport": "udp", "address": "bad"}, {"transport": "tcp", "address": ":1234"},
		{"transport": "udp", "address": "127.0.0.1:0"}, {"transport": "udp", "address": "127.0.0.1:14550", "sample_ms": 1},
		{"transport": "udp", "address": "127.0.0.1:14550", "sample_ms": 100.5}, {"transport": "udp", "address": "127.0.0.1:14550", "sample_ms": "3000"},
	} {
		if _, err := Discover(context.Background(), cfg); err == nil {
			t.Errorf("accepted: %v", cfg)
		}
	}
	cfg := upstream(t, "udp", nil, false)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Discover(ctx, cfg); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	ctx, cancel = context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()
	if _, err := Collect(ctx, cfg); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal(err)
	}
	if _, err := Collect(context.Background(), cfg); err == nil {
		t.Fatal("silence accepted")
	}
}

func TestNetworkErrors(t *testing.T) {
	conn, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	cfg := map[string]any{"transport": "udp", "address": conn.LocalAddr().String(), "sample_ms": 100}
	if _, err := Collect(context.Background(), cfg); err == nil {
		t.Fatal("occupied UDP port accepted")
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := listener.Addr().String()
	listener.Close()
	cfg["transport"], cfg["address"] = "tcp", addr
	if _, err := Collect(context.Background(), cfg); err == nil {
		t.Fatal("closed TCP endpoint accepted")
	}
}

func TestDuplicateSystemIDs(t *testing.T) {
	cfg := upstream(t, "udp", [][]byte{fixtures(t)[0]}, false)
	target, _ := net.ResolveUDPAddr("udp", fmt.Sprint(cfg["address"]))
	conn, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	done := make(chan struct{})
	exited := make(chan struct{})
	packet := fixtures(t)[0]
	go func() {
		defer close(exited)
		tick := time.NewTicker(12 * time.Millisecond)
		defer tick.Stop()
		for {
			select {
			case <-done:
				return
			case <-tick.C:
				_, _ = conn.WriteTo(packet, target)
			}
		}
	}()
	defer func() { close(done); <-exited }()
	_, err = Collect(context.Background(), cfg)
	if err == nil || !strings.Contains(err.Error(), "duplicate") {
		t.Fatal(err)
	}
}
