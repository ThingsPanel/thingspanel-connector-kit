package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	sdk "github.com/thingspanel/device-connector-sdk-go"
)

const sampleGGA = "$GPGGA,123519,4807.038,N,01131.000,E,1,08,0.9,545.4,M,46.9,M,,*47"
const sampleRMC = "$GPRMC,123519,A,4807.038,N,01131.000,E,022.4,084.4,230394,003.1,W*6A"

func TestParseSentenceAcceptsRealGGAAndRMC(t *testing.T) {
	for _, sentence := range []string{sampleGGA, sampleRMC} {
		fields, err := parseSentence(sentence + "\r\n")
		if err != nil {
			t.Fatalf("parse %s: %v", sentence, err)
		}
		if len(fields[0]) != 5 {
			t.Fatalf("unexpected formatter %q", fields[0])
		}
	}
}

func TestParseSentenceRejectsBadOrUnsupported(t *testing.T) {
	for _, sentence := range []string{
		"GPGGA,1*00", strings.Replace(sampleGGA, "*47", "*00", 1),
		"$GPGLL,4916.45,N,12311.12,W,225444,A*1D", "$GPGGA,1*GG",
		checkedSentence("GPGGA,123519"),
	} {
		if _, err := parseSentence(sentence); err == nil {
			t.Errorf("accepted invalid sentence %q", sentence)
		}
	}
}

func checkedSentence(payload string) string {
	var checksum byte
	for i := 0; i < len(payload); i++ {
		checksum ^= payload[i]
	}
	return fmt.Sprintf("$%s*%02X", payload, checksum)
}

func TestDecodeCoordinatesAndTelemetry(t *testing.T) {
	gga, err := parseSentence(sampleGGA)
	if err != nil {
		t.Fatal(err)
	}
	data := map[string]any{}
	applyGGA(data, gga)
	if got := data["latitude"].(float64); got < 48.11729 || got > 48.11731 {
		t.Fatalf("latitude = %v", got)
	}
	if got := data["longitude"]; got != 11.516666666666667 {
		t.Fatalf("longitude = %v", got)
	}
	if data["fix_quality"] != 1 || data["fix_valid"] != true || data["altitude_m"] != 545.4 {
		t.Fatalf("unexpected GGA data: %#v", data)
	}
	rmc, err := parseSentence(sampleRMC)
	if err != nil {
		t.Fatal(err)
	}
	applyRMC(data, rmc)
	if data["speed_knots"] != 22.4 || data["course_deg"] != 84.4 || data["utc_date"] != "230394" {
		t.Fatalf("unexpected RMC data: %#v", data)
	}
}

func TestDiscoverCollectAndRuntimeListDevices(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	go func() {
		for i := 0; i < 3; i++ {
			conn, acceptErr := listener.Accept()
			if acceptErr != nil {
				return
			}
			fmt.Fprintln(conn, sampleGGA)
			fmt.Fprintln(conn, sampleRMC)
			conn.Close()
		}
	}()
	host, portText, err := net.SplitHostPort(listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	var port int
	if _, err := fmt.Sscanf(portText, "%d", &port); err != nil {
		t.Fatal(err)
	}
	cfg := map[string]any{"host": host, "port": port, "read_timeout_ms": 1000}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	devices, err := Discover(ctx, cfg)
	if err != nil || len(devices) != 1 {
		t.Fatalf("Discover = %#v, %v", devices, err)
	}
	wantID := "tcp://" + net.JoinHostPort(host, portText)
	if devices[0].ID != wantID {
		t.Fatalf("ID = %q, want %q", devices[0].ID, wantID)
	}
	readings, err := Collect(ctx, cfg)
	if err != nil || readings[wantID]["speed_knots"] != 22.4 {
		t.Fatalf("Collect = %#v, %v", readings, err)
	}
	h := newHandler(sdk.ConnectorInfo{})
	request := sdk.DeviceListRequest{Voucher: fmt.Sprintf(`{"host":%q,"port":%d,"read_timeout_ms":1000,"source_id":"boat-a"}`, host, port), Page: 1, PageSize: 10}
	response, err := h.ListDevices(ctx, request)
	if err != nil || response.Total != 1 || len(response.List) != 1 {
		t.Fatalf("ListDevices = %#v, %v", response, err)
	}
	if response.List[0].ProtocolConfig != `{"remote_id":"`+wantID+`"}` {
		t.Fatalf("protocol config = %q", response.List[0].ProtocolConfig)
	}
}

func TestDiscoverRejectsBadChecksum(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	go func() {
		conn, acceptErr := listener.Accept()
		if acceptErr == nil {
			fmt.Fprintln(conn, strings.Replace(sampleGGA, "*47", "*00", 1))
			conn.Close()
		}
	}()
	host, portText, _ := net.SplitHostPort(listener.Addr().String())
	var port int
	fmt.Sscanf(portText, "%d", &port)
	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer cancel()
	if _, err := Discover(ctx, map[string]any{"host": host, "port": port, "read_timeout_ms": 100}); err == nil {
		t.Fatal("Discover accepted a bad checksum")
	}
}

func TestLiveSimulatorCaseRepeatableDiscoverAndCollect(t *testing.T) {
	caseBytes, err := os.ReadFile(filepath.Join("live", "case.json"))
	if err != nil {
		t.Fatal(err)
	}
	var liveCase struct {
		Config   map[string]any `json:"config"`
		RemoteID string         `json:"remote_id"`
		Expected map[string]any `json:"expected"`
	}
	if err := json.Unmarshal(caseBytes, &liveCase); err != nil {
		t.Fatal(err)
	}
	reserve, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	_, portText, _ := net.SplitHostPort(reserve.Addr().String())
	reserve.Close()
	listen := "127.0.0.1:" + portText
	cmd := exec.Command("python3", filepath.Join("live", "sim.py"), "--listen", listen)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		t.Fatalf("start Python NMEA simulator: %v", err)
	}
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	})

	host, port, err := net.SplitHostPort(listen)
	if err != nil {
		t.Fatal(err)
	}
	var portNumber int
	if _, err := fmt.Sscanf(port, "%d", &portNumber); err != nil {
		t.Fatal(err)
	}
	liveCase.Config["host"] = host
	liveCase.Config["port"] = portNumber
	localID := "tcp://" + listen
	readyBy := time.Now().Add(2 * time.Second)
	for {
		probe, probeErr := net.DialTimeout("tcp", listen, 100*time.Millisecond)
		if probeErr == nil {
			probe.Close()
			break
		}
		if time.Now().After(readyBy) {
			t.Fatalf("Python NMEA simulator did not become ready: %v", probeErr)
		}
		time.Sleep(10 * time.Millisecond)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	for i := 0; i < 2; i++ {
		devices, err := Discover(ctx, liveCase.Config)
		if err != nil || len(devices) != 1 || devices[0].ID != localID {
			t.Fatalf("Discover iteration %d = %#v, %v", i, devices, err)
		}
		readings, err := Collect(ctx, liveCase.Config)
		if err != nil {
			t.Fatalf("Collect iteration %d: %v", i, err)
		}
		for key, want := range liveCase.Expected {
			if got := readings[localID][key]; !sameScalar(got, want) {
				t.Fatalf("Collect iteration %d field %s = %#v, want %#v", i, key, got, want)
			}
		}
	}
}

func sameScalar(a, b any) bool {
	toNumber := func(value any) (float64, bool) {
		switch n := value.(type) {
		case int:
			return float64(n), true
		case float64:
			return n, true
		default:
			return 0, false
		}
	}
	x, okX := toNumber(a)
	y, okY := toNumber(b)
	if okX || okY {
		return okX && okY && x == y
	}
	return a == b
}
