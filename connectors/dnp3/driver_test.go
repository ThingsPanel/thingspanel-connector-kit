package main

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/ThingsPanel/thingspanel-connector-kit/connectors/dnp3/internal/sample"
	"github.com/otfabric/go-dnp3/app"
	"github.com/otfabric/go-dnp3/client"
	"github.com/otfabric/go-dnp3/link"
	"github.com/otfabric/go-dnp3/server"
)

func serveStation(t *testing.T, s *server.Server) map[string]any {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() { defer close(done); _ = s.Serve(l) }()
	t.Cleanup(func() { s.Close(); l.Close(); <-done })
	return map[string]any{"endpoint": l.Addr().String(), "timeout_ms": 1000}
}
func TestDiscoverCollectRealTCP(t *testing.T) {
	s, err := sample.New()
	if err != nil {
		t.Fatal(err)
	}
	cfg := serveStation(t, s)
	ctx := context.Background()
	devices, err := Discover(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if len(devices) != 1 || devices[0].ID != "outstation:10" {
		t.Fatalf("discovery=%+v", devices)
	}
	got, err := Collect(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile("testdata/expected.json")
	if err != nil {
		t.Fatal(err)
	}
	var expected, actual any
	if err = json.Unmarshal(b, &expected); err != nil {
		t.Fatal(err)
	}
	b, err = json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal(b, &actual); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(actual, expected) {
		t.Fatalf("got %s", b)
	}
	// Subsequent reads use the same access-point configuration and stable ID,
	// read fresh data, and preserve offline quality rather than inventing values.
	if err = s.Database().UpdateAnalogInput(0, app.Analog{Value: 241.75, Flags: app.FlagCommLost}); err != nil {
		t.Fatal(err)
	}
	got, err = Collect(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if got[devices[0].ID]["analog_input_0"] != 241.75 || got[devices[0].ID]["analog_input_0_flags"] != uint8(4) {
		t.Fatalf("stale reading: %+v", got)
	}
	again, err := Discover(ctx, cfg)
	if err != nil || again[0].ID != devices[0].ID {
		t.Fatalf("unstable discovery: %+v %v", again, err)
	}
}

func TestInputVariationsAndMultiFragment(t *testing.T) {
	s, err := server.New(server.WithMaxFragment(256, 2048))
	if err != nil {
		t.Fatal(err)
	}
	for v := uint8(1); v <= 6; v++ {
		if err = s.Database().AddAnalogInput(uint32(v), server.PointConfig{StaticVariation: v}, app.Analog{Value: -12, Flags: app.FlagOnline}); err != nil {
			t.Fatal(err)
		}
	}
	for i := uint32(100); i < 220; i++ {
		if err = s.Database().AddBinaryInput(i, server.PointConfig{}, app.Binary{Value: i%2 == 0, Flags: app.FlagOnline}); err != nil {
			t.Fatal(err)
		}
	}
	cfg := serveStation(t, s)
	got, err := Collect(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	data := got["outstation:10"]
	if len(data) != 126*4 {
		t.Fatalf("truncated fragments: %d", len(data))
	}
	for _, key := range []string{"analog_input_3_flags_present", "analog_input_4_flags_present"} {
		if data[key] != false {
			t.Fatalf("missing quality incorrectly present: %s", key)
		}
	}
}

func TestInvalidConfiguration(t *testing.T) {
	cases := []map[string]any{
		nil, {"endpoint": "localhost"}, {"endpoint": ":20000"}, {"endpoint": "localhost:0"}, {"endpoint": "localhost:65536"},
		{"endpoint": "localhost:20000", "master_address": 1.5},
		{"endpoint": "localhost:20000", "master_address": "1"},
		{"endpoint": "localhost:20000", "master_address": 10},
		{"endpoint": "localhost:20000", "outstation_address": 65520},
		{"endpoint": "localhost:20000", "timeout_ms": 0},
	}
	for _, cfg := range cases {
		if d, err := Discover(context.Background(), cfg); err == nil || d != nil {
			t.Fatalf("accepted invalid cfg %+v", cfg)
		}
		if d, err := Collect(context.Background(), cfg); err == nil || d != nil {
			t.Fatalf("accepted invalid cfg %+v", cfg)
		}
	}
	props, ok := Schema()["properties"].(map[string]any)
	if !ok || props["source_id"] != nil {
		t.Fatal("runtime schema contract")
	}
	cfg, err := parseAccess(map[string]any{"endpoint": "[::1]:20000", "master_address": json.Number("1")})
	if err != nil || cfg.id() != "outstation:10" {
		t.Fatalf("IPv6/number: %+v %v", cfg, err)
	}
}

func TestEmptyAndUnsupportedInputsFail(t *testing.T) {
	s, err := server.New()
	if err != nil {
		t.Fatal(err)
	}
	if err = s.Database().AddCounter(0, server.PointConfig{}, app.Counter{Value: 12, Flags: app.FlagOnline}); err != nil {
		t.Fatal(err)
	}
	cfg := serveStation(t, s)
	if d, err := Discover(context.Background(), cfg); err == nil || d != nil {
		t.Fatal("counter-only station advertised as supported")
	}
	if d, err := Collect(context.Background(), cfg); err == nil || d != nil {
		t.Fatal("counter-only station collected")
	}
}

func TestWrongAddressAndCancellation(t *testing.T) {
	s, err := sample.New()
	if err != nil {
		t.Fatal(err)
	}
	cfg := serveStation(t, s)
	cfg["outstation_address"] = 11
	cfg["timeout_ms"] = 100
	start := time.Now()
	if d, err := Collect(context.Background(), cfg); err == nil || d != nil {
		t.Fatal("wrong outstation address succeeded")
	}
	if time.Since(start) > 2*time.Second {
		t.Fatal("timeout not bounded")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if d, err := Collect(ctx, cfg); err == nil || d != nil {
		t.Fatal("cancel ignored")
	}
}

func TestRefusedAndSilentTCP(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	endpoint := l.Addr().String()
	l.Close()
	if d, err := Collect(context.Background(), map[string]any{"endpoint": endpoint, "timeout_ms": 100}); err == nil || d != nil {
		t.Fatal("refused connection succeeded")
	}
	l, err = net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	done := make(chan struct{})
	go func() {
		defer close(done)
		conn, err := l.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		var b [1024]byte
		for {
			if _, err = conn.Read(b[:]); err != nil {
				return
			}
		}
	}()
	if d, err := Collect(context.Background(), map[string]any{"endpoint": l.Addr().String(), "timeout_ms": 100}); err == nil || d != nil {
		t.Fatal("silent TCP mistaken for protocol success")
	}
	<-done
}

func TestTelemetryRejectsInvalidAndDuplicates(t *testing.T) {
	m := client.Measurement{GV: app.G30V5, Index: 4, Value: app.Analog{Value: math.NaN()}}
	if _, err := inputTelemetry([]client.Measurement{m}); err == nil {
		t.Fatal("NaN accepted")
	}
	m.Value = app.Analog{Value: 1}
	if _, err := inputTelemetry([]client.Measurement{m, m}); err == nil || !strings.Contains(err.Error(), "duplicate") {
		t.Fatal("duplicate point accepted")
	}
	m.Event = true
	if _, err := inputTelemetry([]client.Measurement{m}); err == nil {
		t.Fatal("event accepted as static")
	}
}

// Fixed wire fixtures exercise the driver without running the upstream server.
// The peer rejects any non-READ request and serves raw DNP3 bytes, split across
// TCP writes to verify stream framing. It never exposes a JSON transport.
func TestFixedWireResponses(t *testing.T) {
	for _, mode := range []string{"ok", "iin", "crc", "sequence"} {
		t.Run(mode, func(t *testing.T) {
			path := "testdata/class0-response.hex"
			if mode == "iin" {
				path = "testdata/iin-object-unknown.hex"
			}
			b, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			response, err := hex.DecodeString(strings.TrimSpace(string(b)))
			if err != nil {
				t.Fatal(err)
			}
			if mode == "crc" {
				response[len(response)-1] ^= 1
			}
			if mode == "sequence" {
				frame, _, err := link.Decode(response)
				if err != nil {
					t.Fatal(err)
				}
				frame.Data[1] = (frame.Data[1] & 0xf0) | 7
				response, err = frame.Encode()
				if err != nil {
					t.Fatal(err)
				}
			}
			l, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			defer l.Close()
			done := make(chan error, 1)
			go func() {
				conn, err := l.Accept()
				if err != nil {
					done <- err
					return
				}
				defer conn.Close()
				_ = conn.SetDeadline(time.Now().Add(2 * time.Second))
				frame, err := link.NewReader(conn).ReadFrame()
				if err != nil {
					done <- err
					return
				}
				if frame.Src != 1 || frame.Dest != 10 || !frame.Dir || len(frame.Data) < 2 {
					done <- fmt.Errorf("bad link request: %+v", frame)
					return
				}
				request, err := app.Decode(frame.Data[1:])
				if err != nil {
					done <- err
					return
				}
				if request.Function != app.FuncRead || len(request.Headers) != 1 || request.Headers[0].GV != app.G60V1 || request.Headers[0].Qualifier != app.QualAll {
					done <- fmt.Errorf("expected only class-0 READ: %s", request)
					return
				}
				for start := 0; start < len(response); start += 3 {
					if _, err = conn.Write(response[start:min(start+3, len(response))]); err != nil {
						done <- err
						return
					}
				}
				// No hidden startup/clear-restart WRITE or other requests are allowed.
				var extra [64]byte
				n, err := conn.Read(extra[:])
				if n != 0 {
					done <- fmt.Errorf("unexpected extra request: %x", extra[:n])
					return
				}
				if err != io.EOF {
					done <- fmt.Errorf("expected client close: %v", err)
					return
				}
				done <- nil
			}()
			got, err := Collect(context.Background(), map[string]any{"endpoint": l.Addr().String(), "timeout_ms": 150})
			if mode == "ok" {
				if err != nil {
					t.Fatal(err)
				}
				if got["outstation:10"]["analog_input_0"] != 230.5 || got["outstation:10"]["binary_input_9"] != true {
					t.Fatalf("wire values: %+v", got)
				}
			} else if err == nil || got != nil {
				t.Fatalf("bad response accepted: %+v", got)
			}
			if peerErr := <-done; peerErr != nil {
				t.Fatal(peerErr)
			}
		})
	}
}
