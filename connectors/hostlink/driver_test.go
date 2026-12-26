package main

import (
	"context"
	"fmt"
	"net"
	"strings"
	"testing"
)

func testFrame(s string) string { return fmt.Sprintf("%s%02X*\r", s, fcs([]byte(s))) }

func TestDiscoverStableIDsAndCollectWords(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	go func() {
		c, e := listener.Accept()
		if e != nil {
			return
		}
		defer c.Close()
		buf := make([]byte, 128)
		for i, reply := range []string{"@00RD00BEEF0001", "@00RD00CAFE"} {
			n, e := c.Read(buf)
			if e != nil {
				return
			}
			requests := []string{testFrame("@00RD00120002"), testFrame("@00RD00990001")}
			if string(buf[:n]) != requests[i] {
				t.Errorf("unexpected request frame %q, want %q", buf[:n], requests[i])
				return
			}
			_, _ = c.Write([]byte(testFrame(reply)))
		}
	}()
	host, portText, _ := net.SplitHostPort(listener.Addr().String())
	var port int
	_, _ = fmt.Sscanf(portText, "%d", &port)
	cfg := map[string]any{"host": host, "port": port, "unit": 0, "timeout_ms": 1000, "points": []any{map[string]any{"id": "tank-level", "name": "液位", "address": 12, "words": 2}, map[string]any{"id": "status", "name": "状态", "address": 99}}}
	a, err := Discover(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := Discover(context.Background(), cfg)
	if len(a) != 2 || a[0].ID != "tank-level" || a[0].ID != b[0].ID {
		t.Fatalf("unstable or missing devices: %#v", a)
	}
	got, err := Collect(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	if got["tank-level"]["dm0012"] != uint16(0xBEEF) || got["tank-level"]["dm0013"] != uint16(1) || got["status"]["dm0099"] != uint16(0xCAFE) {
		t.Fatalf("unexpected readings: %#v", got)
	}
}

func TestParseResponseRejectsBadFCSCodeAndLength(t *testing.T) {
	good := testFrame("@00RD00CAFE")
	if _, err := parseDMResponse(strings.TrimSuffix(good, "\r"), 0, 1); err != nil {
		t.Fatal(err)
	}
	badFCS := strings.Replace(good, "CAFE", "BADA", 1)
	if _, err := parseDMResponse(strings.TrimSuffix(badFCS, "\r"), 0, 1); err == nil {
		t.Fatal("accepted bad FCS")
	}
	if _, err := parseDMResponse(strings.TrimSuffix(testFrame("@00RD05CAFE"), "\r"), 0, 1); err == nil {
		t.Fatal("accepted PLC error code")
	}
	if _, err := parseDMResponse(strings.TrimSuffix(testFrame("@00RD00CAFE0001"), "\r"), 0, 1); err == nil {
		t.Fatal("accepted wrong word count")
	}
}

func TestConfigRejectsInvalidAndDuplicatePoints(t *testing.T) {
	base := map[string]any{"host": "127.0.0.1", "port": 9600, "points": []any{map[string]any{"id": "x", "name": "x", "address": 9999, "words": 2}}}
	if _, err := Discover(context.Background(), base); err == nil {
		t.Fatal("accepted out-of-range DM block")
	}
	base["points"] = []any{map[string]any{"id": "x", "name": "x", "address": 1}, map[string]any{"id": "x", "name": "y", "address": 2}}
	if _, err := Discover(context.Background(), base); err == nil {
		t.Fatal("accepted duplicate point id")
	}
}

func TestSchemaUsesMapProperties(t *testing.T) {
	s := Schema()
	if _, ok := s["properties"].(map[string]any); !ok {
		t.Fatalf("schema properties type is %T", s["properties"])
	}
}
