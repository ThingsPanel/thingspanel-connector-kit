package main

import (
	"context"
	"net"
	"testing"
	"time"

	"github.com/gopcua/opcua/id"
	"github.com/gopcua/opcua/server"
	"github.com/gopcua/opcua/ua"
)

// This local OPC UA server exercises the same exported Discover and Collect
// functions the SDK runtime calls. It uses a namespace and variable hierarchy
// with the same browse/read services as a robot controller.
func TestDiscoverCollectAgainstLocalOPCUAServer(t *testing.T) {
	probe, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := probe.Addr().(*net.TCPAddr).Port
	_ = probe.Close()
	srv := server.New(server.EndPoint("127.0.0.1", port), server.EnableSecurity("None", ua.MessageSecurityModeNone))
	ns := server.NewNodeNameSpace(srv, "urn:fixture:robotics")
	srv.AddNamespace(ns)
	objects, _ := srv.Namespace(0)
	objects.Objects().AddRef(ns.Objects(), id.Organizes, true)
	arm := ns.AddNewVariableNode("ActualPosition", 12.5)
	ns.Objects().AddRef(arm, id.HasComponent, true)
	if err := srv.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	defer srv.Close()
	urls := srv.URLs()
	if len(urls) == 0 {
		t.Fatal("test server has no endpoint URL")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cfg := map[string]any{"endpoint": urls[0], "namespace_uri": "urn:fixture:robotics", "browse_depth": 8}
	started := time.Now()
	devices, err := Discover(ctx, cfg)
	discoverElapsed := time.Since(started)
	if err != nil {
		t.Fatalf("Discover: %v", err)
	}
	if discoverElapsed >= 4*time.Second {
		t.Fatalf("first Discover took %s, must complete in under 4s", discoverElapsed)
	}
	if len(devices) != 1 || devices[0].Name != "ActualPosition" || devices[0].ID != "ns=1;i=101" {
		t.Fatalf("unexpected discovery: %#v", devices)
	}
	firstID := devices[0].ID
	again, err := Discover(ctx, cfg)
	if err != nil || len(again) != 1 || again[0].ID != firstID {
		t.Fatalf("unstable discovery id: %#v, %v", again, err)
	}
	readings, err := Collect(ctx, cfg)
	if err != nil {
		t.Fatalf("Collect: %v", err)
	}
	if got := readings[firstID]["value"]; got != float64(12.5) {
		t.Fatalf("value = %#v, want 12.5", got)
	}
	againReadings, err := Collect(ctx, cfg)
	if err != nil || againReadings[firstID]["value"] != float64(12.5) {
		t.Fatalf("repeated Collect did not return expected value: %#v, %v", againReadings, err)
	}
}

func TestDriverRejectsInvalidEndpoint(t *testing.T) {
	if _, err := Discover(context.Background(), map[string]any{"endpoint": "http://example.invalid"}); err == nil {
		t.Fatal("expected endpoint validation error")
	}
	if _, err := Collect(context.Background(), map[string]any{"endpoint": "opc.tcp://127.0.0.1:1"}); err == nil {
		t.Fatal("expected connection error")
	}
}
