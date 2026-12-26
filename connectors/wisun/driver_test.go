package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/godbus/dbus/v5"
	sdk "github.com/thingspanel/device-connector-sdk-go"
)

// This server speaks SASL EXTERNAL and actual D-Bus binary messages on a Unix
// socket. No dbus-daemon or physical network is needed; production code connects
// normally, so tests cover authentication, method names, variants and decoding.
type wireBus struct {
	props      map[string]dbus.Variant
	errors     map[string]string
	delay      string
	stallAuth  bool
	noOwner    bool
	rejectAuth bool
	mu         sync.Mutex
	requested  []string
}

func sampleBus(t *testing.T) *wireBus {
	t.Helper()
	type field struct {
		Signature string `json:"signature"`
		Value     any    `json:"value"`
	}
	var fixture struct {
		Properties map[string]field `json:"properties"`
		Nodes      []struct {
			EUI64      string           `json:"eui64"`
			Properties map[string]field `json:"properties"`
		} `json:"nodes"`
	}
	b, err := os.ReadFile("testdata/wsbrd-v2.11.json")
	if err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal(b, &fixture); err != nil {
		t.Fatal(err)
	}
	convert := func(f field) dbus.Variant {
		var v any
		switch f.Signature {
		case "s", "b":
			v = f.Value
		case "y":
			v = byte(f.Value.(float64))
		case "q":
			v = uint16(f.Value.(float64))
		case "u":
			v = uint32(f.Value.(float64))
		case "i":
			v = int32(f.Value.(float64))
		case "ay":
			v, err = hex.DecodeString(f.Value.(string))
			if err != nil {
				t.Fatal(err)
			}
		default:
			t.Fatalf("unsupported fixture signature %s", f.Signature)
		}
		return dbus.MakeVariant(v)
	}
	s := &wireBus{props: map[string]dbus.Variant{}, errors: map[string]string{}}
	for k, v := range fixture.Properties {
		s.props[k] = convert(v)
	}
	nodes := []wsbrNode{}
	for _, n := range fixture.Nodes {
		mac, err := hex.DecodeString(n.EUI64)
		if err != nil {
			t.Fatal(err)
		}
		p := map[string]dbus.Variant{}
		for k, v := range n.Properties {
			p[k] = convert(v)
		}
		nodes = append(nodes, wsbrNode{mac, p})
	}
	s.props["Nodes"] = dbus.MakeVariant(nodes)
	return s
}

func (s *wireBus) start(t *testing.T) map[string]any {
	t.Helper()
	// Keep the path short enough for Darwin's sockaddr_un limit, inside this plugin.
	dir, err := os.MkdirTemp(".", ".bus-")
	if err != nil {
		t.Fatal(err)
	}
	abs, err := filepath.Abs(filepath.Join(dir, "b"))
	if err != nil {
		t.Fatal(err)
	}
	l, err := net.Listen("unix", abs)
	if err != nil {
		os.RemoveAll(dir)
		t.Fatal(err)
	}
	var workers sync.WaitGroup
	stop := make(chan struct{})
	workers.Add(1)
	go func() {
		defer workers.Done()
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			workers.Add(1)
			go func() {
				defer workers.Done()
				defer c.Close()
				s.serve(t, c, stop)
			}()
		}
	}()
	t.Cleanup(func() {
		close(stop)
		l.Close()
		workers.Wait()
		os.RemoveAll(dir)
	})
	return map[string]any{"bus_socket": abs, "timeout_seconds": 2, "source_id": "test-source"}
}

func (s *wireBus) serve(t *testing.T, c net.Conn, stop <-chan struct{}) {
	t.Helper()
	_ = c.SetDeadline(time.Now().Add(5 * time.Second))
	if s.stallAuth {
		<-stop
		return
	}
	r := bufio.NewReader(c)
	line, err := r.ReadString('\n')
	if err != nil {
		return
	}
	if line != "\x00AUTH\r\n" {
		t.Errorf("unexpected mechanism query %q", line)
		return
	}
	if _, err = io.WriteString(c, "REJECTED EXTERNAL\r\n"); err != nil {
		return
	}
	line, err = r.ReadString('\n')
	if err != nil {
		return
	}
	if line != "AUTH EXTERNAL\r\n" {
		t.Errorf("unexpected authentication %q", line)
		return
	}
	if _, err = io.WriteString(c, "DATA\r\n"); err != nil {
		return
	}
	line, err = r.ReadString('\n')
	if err != nil || !(line == "DATA\r\n" || strings.HasPrefix(line, "DATA ")) {
		t.Errorf("unexpected authentication data %q (%v)", line, err)
		return
	}
	if s.rejectAuth {
		_, _ = io.WriteString(c, "REJECTED\r\n")
		return
	}
	if _, err = io.WriteString(c, "OK 0123456789abcdef0123456789abcdef\r\n"); err != nil {
		return
	}
	line, err = r.ReadString('\n')
	if err != nil || line != "BEGIN\r\n" {
		t.Errorf("unexpected SASL BEGIN %q (%v)", line, err)
		return
	}
	var serial uint32
	for {
		msg, err := dbus.DecodeMessage(r)
		if err != nil {
			return
		}
		member, _ := msg.Headers[dbus.FieldMember].Value().(string)
		reply := &dbus.Message{Type: dbus.TypeMethodReply, Headers: map[dbus.HeaderField]dbus.Variant{
			dbus.FieldReplySerial: dbus.MakeVariant(msg.Serial()),
			dbus.FieldSender:      dbus.MakeVariant(":1.42"),
		}}
		errorName := ""
		switch member {
		case "Hello":
			reply.Body = []any{":1.100"}
		case "GetNameOwner":
			if !reflect.DeepEqual(msg.Body, []any{wsbrService}) {
				t.Errorf("bad owner query: %v", msg.Body)
			}
			reply.Body = []any{":1.42"}
			if s.noOwner {
				errorName = "org.freedesktop.DBus.Error.NameHasNoOwner"
			}
		case "Get":
			if msg.Headers[dbus.FieldPath].Value() != wsbrPath || msg.Headers[dbus.FieldInterface].Value() != "org.freedesktop.DBus.Properties" || msg.Headers[dbus.FieldDestination].Value() != ":1.42" || len(msg.Body) != 2 || msg.Body[0] != wsbrService {
				t.Errorf("invalid property request: %v", msg)
				return
			}
			name, _ := msg.Body[1].(string)
			s.mu.Lock()
			s.requested = append(s.requested, name)
			s.mu.Unlock()
			if s.delay == name {
				<-stop
				return
			}
			if e := s.errors[name]; e != "" {
				errorName = e
			} else if v, ok := s.props[name]; ok {
				reply.Body = []any{v}
			} else {
				errorName = "org.freedesktop.DBus.Error.UnknownProperty"
			}
		default:
			t.Errorf("unexpected D-Bus method %s", member)
			return
		}
		if errorName != "" {
			reply.Type = dbus.TypeError
			reply.Headers[dbus.FieldErrorName] = dbus.MakeVariant(errorName)
			reply.Body = []any{"fixture error"}
		}
		reply.Headers[dbus.FieldSignature] = dbus.MakeVariant(dbus.SignatureOf(reply.Body...))
		var out bytes.Buffer
		if err = reply.EncodeTo(&out, binary.LittleEndian); err != nil {
			t.Errorf("encode reply: %v", err)
			return
		}
		serial++
		// Message serial has no public setter; set the standard wire header.
		binary.LittleEndian.PutUint32(out.Bytes()[8:12], serial)
		if _, err = c.Write(out.Bytes()); err != nil {
			return
		}
	}
}

func TestDiscoverCollectDBusWire(t *testing.T) {
	s := sampleBus(t)
	cfg := s.start(t)
	ctx := context.Background()
	devices, err := Discover(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	readings, err := Collect(ctx, cfg) // same access-point config, no remote_id
	if err != nil {
		t.Fatal(err)
	}
	if len(devices) != 3 || len(readings) != 3 {
		t.Fatalf("unexpected discovery/telemetry counts: %d/%d", len(devices), len(readings))
	}
	for _, d := range devices {
		if readings[d.ID] == nil {
			t.Fatalf("missing telemetry for %s", d.ID)
		}
	}
	router := readings["eui64:0011223344556600"]
	if router["network_name"] != "ThingsPanel Lab" || router["pan_id"] != uint16(4660) || router["node_count"] != 2 || router["neighbor_count"] != 1 {
		t.Fatalf("unexpected router telemetry: %v", router)
	}
	node := readings["eui64:0011223344556601"]
	if node["rssi_dbm"] != -46 || node["rssi_raw"] != byte(128) || node["rsl"] != int32(-41) || !reflect.DeepEqual(node["phy_modes"], []int{84, 85}) {
		t.Fatalf("bad radio telemetry: %v", node)
	}
	if _, ok := node["vendor_private"]; ok {
		t.Fatal("unknown node properties leaked")
	}
	lfn := readings["eui64:0011223344556602"]
	if _, ok := lfn["rssi_dbm"]; ok {
		t.Fatal("missing radio metric was fabricated")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, name := range s.requested {
		if name == "Gtks" || name == "Gaks" {
			t.Fatal("key material queried")
		}
	}
	if _, err = json.Marshal(readings); err != nil {
		t.Fatal(err)
	}
}

func TestStableIDsAndSDKDeviceList(t *testing.T) {
	s := sampleBus(t)
	cfg := s.start(t)
	h := newHandler(sdk.ConnectorInfo{})
	resp, err := h.ListDevices(context.Background(), sdk.DeviceListRequest{Voucher: marshal(cfg), Page: 1, PageSize: 10})
	if err != nil || resp.Total != 3 {
		t.Fatalf("SDK listing: %+v, %v", resp, err)
	}
	for _, d := range resp.List {
		remote := value(parseMap(d.ProtocolConfig), "remote_id")
		if d.DeviceNumber != deviceNumber("test-source", remote) {
			t.Fatal("incorrect SDK source scoping")
		}
	}
	first, err := Discover(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	// Close all earlier connections before mutating server fixtures.
	s.props["WisunNetworkName"] = dbus.MakeVariant("Renamed network")
	nodes := s.props["Nodes"].Value().([]wsbrNode)
	nodes[0], nodes[2] = nodes[2], nodes[0]
	s.props["Nodes"] = dbus.MakeVariant(nodes)
	second, err := Discover(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	for i := range first {
		if first[i].ID != second[i].ID {
			t.Fatal("ID changed with network name/order")
		}
	}
}

func TestLegacyOptionalFieldsAndEmptyNetwork(t *testing.T) {
	s := sampleBus(t)
	nodes := s.props["Nodes"].Value().([]wsbrNode)
	nodes[1].Props["rssi"] = dbus.MakeVariant(int32(-46))
	nodes[1].Props["parent"] = dbus.MakeVariant(nodes[0].EUI64)
	nodes[1].Props["ipv6"] = dbus.MakeVariant([][]byte{net.ParseIP("fd00::1234").To16()})
	s.props["Nodes"] = dbus.MakeVariant(nodes)
	delete(s.props, "WisunFanVersion")
	delete(s.props, "WisunPhyModeId")
	cfg := s.start(t)
	data, err := Collect(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	n := data["eui64:0011223344556601"]
	if n["rssi_dbm"] != int32(-46) || n["parent_eui64"] != "0011223344556600" || !reflect.DeepEqual(n["ipv6"], []string{"fd00::1234"}) {
		t.Fatalf("legacy data: %v", n)
	}
	if _, ok := data["eui64:0011223344556600"]["fan_version"]; ok {
		t.Fatal("missing optional property fabricated")
	}
	s.props["Nodes"] = dbus.MakeVariant([]wsbrNode{})
	data, err = Collect(context.Background(), cfg)
	if err != nil || len(data) != 1 || data["eui64:0011223344556600"]["node_count"] != 0 {
		t.Fatalf("empty network: %v, %v", data, err)
	}
	devices, err := Discover(context.Background(), cfg)
	if err != nil || len(devices) != 1 || devices[0].ID != "eui64:0011223344556600" {
		t.Fatalf("disappeared nodes remained in discovery: %v, %v", devices, err)
	}
}

func TestUpstreamFailures(t *testing.T) {
	cases := []struct {
		name string
		edit func(*wireBus)
		want string
	}{
		{"service-unavailable", func(s *wireBus) { s.noOwner = true }, "service owner"},
		{"authentication-rejected", func(s *wireBus) { s.rejectAuth = true }, "authentication"},
		{"missing-mandatory", func(s *wireBus) { delete(s.props, "WisunNetworkName") }, "WisunNetworkName"},
		{"permission-denied-optional", func(s *wireBus) { s.errors["WisunPhyModeId"] = "org.freedesktop.DBus.Error.AccessDenied" }, "WisunPhyModeId"},
		{"wrong-nodes-type", func(s *wireBus) { s.props["Nodes"] = dbus.MakeVariant("not nodes") }, "a(aya{sv})"},
		{"bad-hardware", func(s *wireBus) { s.props["HwAddress"] = dbus.MakeVariant([]byte{1}) }, "8-byte"},
		{"bad-pan-type", func(s *wireBus) { s.props["WisunPanId"] = dbus.MakeVariant("1234") }, "signature q"},
		{"duplicate-node", func(s *wireBus) {
			n := s.props["Nodes"].Value().([]wsbrNode)
			s.props["Nodes"] = dbus.MakeVariant(append(n, n[1]))
		}, "duplicate"},
		{"short-node-id", func(s *wireBus) {
			n := s.props["Nodes"].Value().([]wsbrNode)
			n[1].EUI64 = []byte{1}
			s.props["Nodes"] = dbus.MakeVariant(n)
		}, "length 1"},
		{"bad-radio-type", func(s *wireBus) {
			n := s.props["Nodes"].Value().([]wsbrNode)
			n[1].Props["rsl"] = dbus.MakeVariant("-42")
			s.props["Nodes"] = dbus.MakeVariant(n)
		}, "rsl"},
		{"short-ipv6", func(s *wireBus) {
			n := s.props["Nodes"].Value().([]wsbrNode)
			n[1].Props["ipv6"] = dbus.MakeVariant([][]byte{{1, 2}})
			s.props["Nodes"] = dbus.MakeVariant(n)
		}, "ipv6"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := sampleBus(t)
			tc.edit(s)
			cfg := s.start(t)
			if got, err := Collect(context.Background(), cfg); err == nil || !strings.Contains(err.Error(), tc.want) || got != nil {
				t.Fatalf("Collect wanted %q with no partial data, got %v / %v", tc.want, got, err)
			}
			if got, err := Discover(context.Background(), cfg); err == nil || len(got) != 0 {
				t.Fatalf("Discover accepted bad upstream: %v / %v", got, err)
			}
		})
	}
}

func TestTimeoutAndCancellation(t *testing.T) {
	for _, auth := range []bool{false, true} {
		t.Run(fmt.Sprintf("stall-auth-%v", auth), func(t *testing.T) {
			s := sampleBus(t)
			s.stallAuth = auth
			if !auth {
				s.delay = "Nodes"
			}
			cfg := s.start(t)
			ctx, cancel := context.WithTimeout(context.Background(), 60*time.Millisecond)
			defer cancel()
			start := time.Now()
			if _, err := Collect(ctx, cfg); err == nil {
				t.Fatal("stall did not fail")
			}
			if time.Since(start) > time.Second {
				t.Fatal("context did not bound authentication/read")
			}
		})
	}
	s := sampleBus(t)
	cfg := s.start(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Discover(ctx, cfg); err == nil {
		t.Fatal("cancelled discovery succeeded")
	}
}

func TestConfigAndSchema(t *testing.T) {
	if _, err := parseWSBRConfig(nil); err != nil {
		t.Fatal(err)
	}
	for _, cfg := range []map[string]any{
		{"bus_socket": "tcp:host=localhost"}, {"bus_socket": "relative"}, {"bus_socket": 5},
		{"timeout_seconds": -1}, {"timeout_seconds": 61}, {"timeout_seconds": 1.5}, {"timeout_seconds": "10"},
	} {
		if _, err := Collect(context.Background(), cfg); err == nil {
			t.Fatalf("bad config accepted: %v", cfg)
		}
	}
	if _, err := Collect(context.Background(), map[string]any{"bus_socket": "/no-such-wisun-socket"}); err == nil {
		t.Fatal("unreachable bus accepted")
	}
	props := Schema()["properties"].(map[string]any)
	if props["source_id"] != nil || props["remote_id"] != nil {
		t.Fatal("driver schema owns runtime IDs")
	}
	form, err := newHandler(sdk.ConnectorInfo{}).FormConfig(context.Background())
	if err != nil || form.Schema["properties"].(map[string]any)["source_id"] == nil {
		t.Fatal("runtime cannot augment schema")
	}
}
