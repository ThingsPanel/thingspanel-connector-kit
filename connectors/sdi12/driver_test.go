package main

import (
	"bufio"
	"context"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	sdk "github.com/thingspanel/device-connector-sdk-go"
)

func offlineBridge(t *testing.T, respond func(string) (string, bool)) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go func(conn net.Conn) {
				defer conn.Close()
				scanner := bufio.NewScanner(conn)
				for scanner.Scan() {
					response, ok := respond(scanner.Text())
					if ok {
						_, _ = fmt.Fprintf(conn, "%s\r\n", response)
					}
				}
			}(conn)
		}
	}()
	return listener.Addr().(*net.TCPAddr).String()
}

func bridgeConfig(endpoint, addresses string) map[string]any {
	host, portString, _ := strings.Cut(endpoint, ":")
	var port int
	_, _ = fmt.Sscanf(portString, "%d", &port)
	return map[string]any{"bridge_host": host, "bridge_port": port, "addresses": addresses, "response_timeout_ms": 60}
}

func TestDiscoverAndCollectOfflineSample(t *testing.T) {
	transcript := map[string]string{
		"0!":   "0",
		"0I!":  "01ACME    WX100 010SN42",
		"0M!":  "00004",
		"0D0!": "0+12.5-0.25",
		"0D1!": "0+100-3.75",
	}
	endpoint := offlineBridge(t, func(command string) (string, bool) { response, ok := transcript[command]; return response, ok })
	cfg := bridgeConfig(endpoint, "0")
	devices, err := Discover(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	if len(devices) != 1 || devices[0].ID != "0" || !strings.Contains(devices[0].Name, "ACME WX100 SN42") {
		t.Fatalf("unexpected discovered devices: %#v", devices)
	}
	readings, err := Collect(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]any{"value_1": 12.5, "value_2": -0.25, "value_3": 100.0, "value_4": -3.75}
	if fmt.Sprint(readings["0"]) != fmt.Sprint(want) {
		t.Fatalf("got readings %#v, want %#v", readings["0"], want)
	}
}

func TestDiscoverNoResponseAndMalformedMeasurement(t *testing.T) {
	empty := offlineBridge(t, func(string) (string, bool) { return "", false })
	devices, err := Discover(context.Background(), bridgeConfig(empty, "0"))
	if err != nil || len(devices) != 0 {
		t.Fatalf("no-response probe should discover nothing, got %#v, %v", devices, err)
	}

	bad := offlineBridge(t, func(command string) (string, bool) {
		switch command {
		case "0!":
			return "0", true
		case "0M!":
			return "0xx2", true
		default:
			return "", false
		}
	})
	if _, err := Collect(context.Background(), bridgeConfig(bad, "0")); err == nil {
		t.Fatal("malformed measurement response was accepted")
	}
}

func TestDeviceListRunsDiscoverAndReturnsStableAddress(t *testing.T) {
	endpoint := offlineBridge(t, func(command string) (string, bool) {
		switch command {
		case "0!":
			return "0", true
		case "0I!":
			return "01ACME    WX100 010SN42", true
		default:
			return "", false
		}
	})
	host, portString, _ := strings.Cut(endpoint, ":")
	var port int
	_, _ = fmt.Sscanf(portString, "%d", &port)
	voucher := marshal(map[string]any{"source_id": "site-a", "bridge_host": host, "bridge_port": port, "addresses": "0", "response_timeout_ms": 60})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = fmt.Fprint(w, `{}`) }))
	defer srv.Close()
	info := sdk.ConnectorInfo{ServiceIdentifier: "sdi12", RuntimeToken: "local", BackendURL: srv.URL}
	h := newHandler(info)
	result, err := h.ListDevices(context.Background(), sdk.DeviceListRequest{Voucher: voucher, Page: 1, PageSize: 10})
	if err != nil {
		t.Fatal(err)
	}
	if result.Total != 1 || len(result.List) != 1 || result.List[0].DeviceNumber != deviceNumber("site-a", "0") || result.List[0].ProtocolConfig != `{"remote_id":"0"}` {
		t.Fatalf("unexpected platform discovery result: %#v", result)
	}
}

func TestWaitContextHonorsCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := waitContext(ctx, time.Second); err == nil {
		t.Fatal("expected cancelled context")
	}
}
