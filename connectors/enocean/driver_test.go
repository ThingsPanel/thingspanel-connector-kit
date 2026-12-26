package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"net"
	"os"
	"strings"
	"testing"
	"time"
)

func packet(pt byte, data, opt []byte) []byte {
	h := []byte{byte(len(data) >> 8), byte(len(data)), byte(len(opt)), pt}
	out := []byte{0x55}
	out = append(out, h...)
	out = append(out, crc8(h))
	out = append(out, data...)
	out = append(out, opt...)
	out = append(out, crc8(append(append([]byte{}, data...), opt...)))
	return out
}
func radio(id uint32, payload [4]byte) []byte {
	d := []byte{0xA5}
	d = append(d, payload[:]...)
	b := make([]byte, 4)
	binary.BigEndian.PutUint32(b, id)
	d = append(d, b...)
	d = append(d, 0x00)
	return packet(1, d, []byte{1, 0, 0, 0, 0, 60, 0})
}
func TestESP3ValidationAndERP1(t *testing.T) {
	raw := radio(0x01020304, [4]byte{0, 125, 125, 8})
	p, err := readESP3(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	r, ok := parseERP1(p.data)
	if !ok || r.sender != 0x01020304 || r.payload[0] != 0 {
		t.Fatalf("bad radio parse: %#v", r)
	}
	bad := append([]byte(nil), raw...)
	bad[5] ^= 1
	if _, err = readESP3(bytes.NewReader(bad)); err == nil {
		t.Fatal("expected CRC8H rejection")
	}
	bad = append([]byte(nil), raw...)
	bad[len(bad)-1] ^= 1
	if _, err = readESP3(bytes.NewReader(bad)); err == nil {
		t.Fatal("expected CRC8D rejection")
	}
}
func TestOfflineSample(t *testing.T) {
	raw, err := os.ReadFile("testdata/a5_04_01_radio_20c_50rh.hex")
	if err != nil {
		t.Fatal(err)
	}
	frame, err := hex.DecodeString(strings.ReplaceAll(string(bytes.TrimSpace(raw)), " ", ""))
	if err != nil {
		t.Fatal(err)
	}
	p, err := readESP3(bytes.NewReader(frame))
	if err != nil {
		t.Fatal(err)
	}
	r, ok := parseERP1(p.data)
	if !ok {
		t.Fatal("sample not ERP1")
	}
	v, ok := decodeEEP("A5-04-01", r.payload)
	if !ok || v["temperature_c"] != 20.0 || v["humidity_percent"] != 50.0 {
		t.Fatalf("sample decode %#v", v)
	}
}
func TestEEPDecode(t *testing.T) {
	v, ok := decodeEEP("A5-02-05", []byte{0, 0, 125, 8})
	if !ok || v["temperature_c"] != 20.0 {
		t.Fatalf("temperature decode %v %v", v, ok)
	}
	v, ok = decodeEEP("A5-04-01", []byte{0, 125, 125, 8})
	if !ok || v["humidity_percent"] != 50.0 || v["temperature_c"] != 20.0 {
		t.Fatalf("temp/humidity decode %v %v", v, ok)
	}
	if _, ok = decodeEEP("A5-02-05", []byte{0, 0, 255, 8}); ok {
		t.Fatal("invalid value accepted")
	}
}
func TestDiscoverCollectTCPFixture(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		for i := 0; i < 2; i++ {
			c, e := ln.Accept()
			if e != nil {
				return
			}
			_, _ = c.Write(radio(0xA1B2C3D4, [4]byte{0, 125, 125, 8}))
			time.Sleep(180 * time.Millisecond)
			_ = c.Close()
		}
	}()
	host, portRaw, _ := net.SplitHostPort(ln.Addr().String())
	var port int
	_, _ = fmt.Sscanf(portRaw, "%d", &port)
	cfg := map[string]any{"host": host, "port": port, "source_id": "fixture", "eep": "A5-04-01", "listen_timeout_ms": 120}
	ctx := context.Background()
	ds, e := Discover(ctx, cfg)
	if e != nil || len(ds) != 1 || ds[0].ID != "A1B2C3D4" {
		t.Fatalf("discover: %#v %v", ds, e)
	}
	got, e := Collect(ctx, cfg)
	if e != nil || got[ds[0].ID]["temperature_c"] != 20.0 {
		t.Fatalf("collect: %#v %v", got, e)
	}
}
func TestRejectUnknownEEPAndShortRadio(t *testing.T) {
	if _, ok := decodeEEP("A5-99-99", []byte{1, 2, 3, 4}); ok {
		t.Fatal("unknown EEP accepted")
	}
	if _, ok := parseERP1([]byte{0xA5, 1, 2}); ok {
		t.Fatal("short packet accepted")
	}
}

func TestLiveSimulatorDiscoverCollect(t *testing.T) {
	host := os.Getenv("LIVE_SIM_HOST")
	if host == "" {
		t.Skip("set LIVE_SIM_HOST to run the live simulator integration")
	}
	port := 4011
	if raw := os.Getenv("LIVE_SIM_PORT"); raw != "" {
		if _, err := fmt.Sscanf(raw, "%d", &port); err != nil {
			t.Fatal(err)
		}
	}
	cfg := map[string]any{"host": host, "port": port, "source_id": "lab-enocean", "eep": "A5-04-01", "listen_timeout_ms": 1200}
	ctx := context.Background()
	started := time.Now()
	devices, err := Discover(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if time.Since(started) > 4*time.Second || len(devices) != 1 || devices[0].ID != "A1B2C3D4" {
		t.Fatalf("unexpected discovery duration or devices: %v %#v", time.Since(started), devices)
	}
	readings, err := Collect(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	got := readings["A1B2C3D4"]
	if got["temperature_c"] != float64(20) || got["humidity_percent"] != float64(50) || got["rssi_dbm"] != -55 {
		t.Fatalf("simulator readings do not match live/case.json: %#v", got)
	}
}
