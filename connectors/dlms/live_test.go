package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"

	sdk "github.com/thingspanel/device-connector-sdk-go"
)

type liveCase struct {
	Config   map[string]any `json:"config"`
	RemoteID string         `json:"remote_id"`
	Expected map[string]any `json:"expected"`
	Boundary string         `json:"boundary"`
}

func startLiveMeter(t *testing.T) liveCase {
	t.Helper()
	python := pythonForTests(t)
	var c liveCase
	b, err := os.ReadFile("live/case.json")
	if err != nil {
		t.Fatal(err)
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	if err = dec.Decode(&c); err != nil {
		t.Fatal(err)
	}
	if c.Config["source_id"] != "lab-dlms" || c.Config["host"] != "sim-dlms" || c.RemoteID == "" || len(c.Expected) < 1 {
		t.Fatal("invalid queue case")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	cmd := exec.CommandContext(ctx, python, "-B", "live/sim.py", "--host", "127.0.0.1", "--port", "0")
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		cancel()
		t.Fatal(err)
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err = cmd.Start(); err != nil {
		cancel()
		t.Fatal(err)
	}
	t.Cleanup(func() { cancel(); _ = cmd.Wait() })
	line, err := bufio.NewReader(stdout).ReadString('\n')
	if err != nil {
		t.Fatalf("simulator startup failed: %v %s", err, stderr.String())
	}
	port, err := strconv.Atoi(strings.TrimSpace(line[strings.LastIndex(line, ":")+1:]))
	if err != nil || port < 1 {
		t.Fatalf("invalid simulator startup line: %q", line)
	}
	// The checked-in voucher retains the Docker-network alias. Only this local
	// process test substitutes its ephemeral loopback endpoint.
	c.Config["host"], c.Config["port"] = "127.0.0.1", port
	return c
}

func TestLiveCaseRealSimulatorDiscoverCollectReconnect(t *testing.T) {
	c := startLiveMeter(t)
	h := newHandler(sdk.ConnectorInfo{})
	for poll := 0; poll < 5; poll++ {
		start := time.Now()
		devices, err := Discover(context.Background(), c.Config)
		elapsed := time.Since(start)
		if err != nil || len(devices) != 1 || devices[0].ID != c.RemoteID {
			t.Fatalf("poll %d discover: %v %+v", poll, err, devices)
		}
		if poll == 0 && elapsed >= 4*time.Second {
			t.Fatalf("first discovery exceeded 4 seconds: %s", elapsed)
		}
		if poll == 0 {
			t.Logf("first discovery: %s; remote_id=%s", elapsed, c.RemoteID)
		}
		readings, err := Collect(context.Background(), c.Config)
		if err != nil || len(readings) != 1 {
			t.Fatalf("poll %d collect: %v %+v", poll, err, readings)
		}
		for key, expected := range c.Expected {
			if readings[c.RemoteID][key] != expected {
				t.Fatalf("poll %d %s: got %v want %v", poll, key, readings[c.RemoteID][key], expected)
			}
		}
	}
	list, err := h.ListDevices(context.Background(), sdk.DeviceListRequest{Voucher: marshal(c.Config), Page: 1, PageSize: 10})
	if err != nil || list.Total != 1 || len(list.List) != 1 {
		t.Fatalf("SDK ListDevices: %v %+v", err, list)
	}
	if remote := value(parseMap(list.List[0].ProtocolConfig), "remote_id"); remote != c.RemoteID {
		t.Fatalf("SDK selected a different device: %q", remote)
	}
	bad := clone(c.Config)
	bad["points"] = []any{map[string]any{"key": "not_supported", "class_id": 3, "obis": "1.0.99.7.0.255"}}
	if data, err := Collect(context.Background(), bad); err == nil || data != nil {
		t.Fatalf("simulated access denial did not propagate: %v %v", data, err)
	}
}

func TestLiveMeterRequiresAssociation(t *testing.T) {
	c := startLiveMeter(t)
	conn, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", c.Config["port"]), time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(time.Second))
	// Complete real WRAPPER GET frame, deliberately before AARQ.
	request := []byte{0, 1, 0, 16, 0, 1, 0, 13, 0xc0, 1, 0xc1, 0, 1, 0, 0, 96, 1, 0, 255, 2, 0}
	if _, err = conn.Write(request); err != nil {
		t.Fatal(err)
	}
	var one [1]byte
	if n, err := conn.Read(one[:]); err == nil || n != 0 {
		t.Fatal("meter answered an unassociated read")
	}
}
