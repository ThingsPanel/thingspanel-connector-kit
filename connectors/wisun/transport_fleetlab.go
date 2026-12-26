//go:build fleetlab

package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"io"
	"net"
	"strings"
	"time"

	"github.com/godbus/dbus/v5"
)

// This special path is available only in the fleetlab build. Other socket
// configurations still use real Unix D-Bus, including the existing wire tests.
const fleetlabSocket = "/fleetlab/wisun/dbus.sock"

func dialWSBRTransport(ctx context.Context, socket string) (net.Conn, error) {
	if socket != fleetlabSocket {
		return (&net.Dialer{}).DialContext(ctx, "unix", socket)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	client, server := net.Pipe()
	go serveFleetlabDBus(server)
	return client, nil
}

// Simulate the physical bus at the byte-stream layer. These are upstream D-Bus
// properties, not ThingsPanel telemetry; the real driver decodes and converts
// every reply and the unchanged runtime owns binding and MQTT publication.
func fleetlabDBusProperties() map[string]dbus.Variant {
	br := []byte{0, 0x11, 0x22, 0x33, 0x44, 0x55, 0x66, 0}
	node := []byte{0, 0x11, 0x22, 0x33, 0x44, 0x55, 0x66, 1}
	return map[string]dbus.Variant{
		"HwAddress":        dbus.MakeVariant(br),
		"WisunNetworkName": dbus.MakeVariant("ThingsPanel Wi-SUN Lab"),
		"WisunPanId":       dbus.MakeVariant(uint16(4660)),
		"WisunSize":        dbus.MakeVariant("small"),
		"WisunDomain":      dbus.MakeVariant("JP"),
		"WisunMode":        dbus.MakeVariant(uint32(0)),
		"WisunClass":       dbus.MakeVariant(uint32(0)),
		"WisunPhyModeId":   dbus.MakeVariant(uint32(84)),
		"WisunChanPlanId":  dbus.MakeVariant(uint32(21)),
		"WisunFanVersion":  dbus.MakeVariant(byte(2)),
		"Nodes": dbus.MakeVariant([]wsbrNode{
			{EUI64: br, Props: map[string]dbus.Variant{"node_role": dbus.MakeVariant(byte(0))}},
			{EUI64: node, Props: map[string]dbus.Variant{
				"node_role":        dbus.MakeVariant(byte(1)),
				"is_authenticated": dbus.MakeVariant(true),
				"is_neighbor":      dbus.MakeVariant(true),
				"rssi":             dbus.MakeVariant(byte(128)),
				"rsl":              dbus.MakeVariant(int32(-41)),
				"rsl_adv":          dbus.MakeVariant(int32(-37)),
				"lqi":              dbus.MakeVariant(byte(210)),
				"pom":              dbus.MakeVariant([]byte{84, 85}),
			}},
		}),
	}
}

func serveFleetlabDBus(c net.Conn) {
	defer c.Close()
	// Each real Collect opens a fresh bus connection. Bound idle time as well.
	_ = c.SetDeadline(time.Now().Add(60 * time.Second))
	r := bufio.NewReader(c)
	exchange := func(want, reply string) bool {
		line, err := r.ReadString('\n')
		if err != nil || line != want {
			return false
		}
		_, err = io.WriteString(c, reply)
		return err == nil
	}
	if !exchange("\x00AUTH\r\n", "REJECTED EXTERNAL\r\n") ||
		!exchange("AUTH EXTERNAL\r\n", "DATA\r\n") {
		return
	}
	line, err := r.ReadString('\n')
	if err != nil || !(line == "DATA\r\n" || strings.HasPrefix(line, "DATA ")) {
		return
	}
	if _, err = io.WriteString(c, "OK 0123456789abcdef0123456789abcdef\r\n"); err != nil {
		return
	}
	line, err = r.ReadString('\n')
	if err != nil || line != "BEGIN\r\n" {
		return
	}
	props := fleetlabDBusProperties()
	var serial uint32
	for {
		request, err := dbus.DecodeMessage(r)
		if err != nil {
			return
		}
		reply := &dbus.Message{Type: dbus.TypeMethodReply, Headers: map[dbus.HeaderField]dbus.Variant{
			dbus.FieldReplySerial: dbus.MakeVariant(request.Serial()),
			dbus.FieldSender:      dbus.MakeVariant(":1.42"),
		}}
		fail := func(name string) {
			reply.Type = dbus.TypeError
			reply.Headers[dbus.FieldErrorName] = dbus.MakeVariant(name)
			reply.Body = []any{"Wi-SUN fleetlab D-Bus request rejected"}
		}
		switch request.Headers[dbus.FieldMember].Value() {
		case "Hello":
			reply.Body = []any{":1.100"}
		case "GetNameOwner":
			if len(request.Body) != 1 || request.Body[0] != wsbrService {
				fail("org.freedesktop.DBus.Error.NameHasNoOwner")
			} else {
				reply.Body = []any{":1.42"}
			}
		case "Get":
			if request.Headers[dbus.FieldPath].Value() != wsbrPath ||
				request.Headers[dbus.FieldInterface].Value() != "org.freedesktop.DBus.Properties" ||
				request.Headers[dbus.FieldDestination].Value() != ":1.42" ||
				len(request.Body) != 2 || request.Body[0] != wsbrService {
				fail("org.freedesktop.DBus.Error.InvalidArgs")
			} else if name, ok := request.Body[1].(string); ok {
				if v, exists := props[name]; exists {
					reply.Body = []any{v}
				} else {
					fail("org.freedesktop.DBus.Error.UnknownProperty")
				}
			} else {
				fail("org.freedesktop.DBus.Error.InvalidArgs")
			}
		default:
			fail("org.freedesktop.DBus.Error.UnknownMethod")
		}
		reply.Headers[dbus.FieldSignature] = dbus.MakeVariant(dbus.SignatureOf(reply.Body...))
		var out bytes.Buffer
		if err = reply.EncodeTo(&out, binary.LittleEndian); err != nil {
			return
		}
		serial++
		// godbus exposes no serial setter; fill the standard wire-header field.
		binary.LittleEndian.PutUint32(out.Bytes()[8:12], serial)
		if _, err = c.Write(out.Bytes()); err != nil {
			return
		}
	}
}
