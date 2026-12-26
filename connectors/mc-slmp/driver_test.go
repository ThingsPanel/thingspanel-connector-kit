package main

import (
	"context"
	"encoding/binary"
	"io"
	"net"
	"reflect"
	"testing"
)

func TestDiscoverAndCollectOverReal3EBinaryFrames(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	gotFrames := make(chan [][]byte, 1)
	go func() {
		conn, e := listener.Accept()
		if e != nil {
			return
		}
		defer conn.Close()
		frames := [][]byte{}
		for i := 0; i < 2; i++ {
			h := make([]byte, 9)
			if _, e = io.ReadFull(conn, h); e != nil {
				return
			}
			length := int(binary.LittleEndian.Uint16(h[7:9]))
			body := make([]byte, length)
			if _, e = io.ReadFull(conn, body); e != nil {
				return
			}
			frames = append(frames, append(h, body...))
			var data []byte
			if i == 0 {
				data = []byte{0x34, 0x12, 0xCD, 0xAB}
			} else {
				data = []byte{0x01, 0x10}
			} // M4=ON,M5=OFF,M6=OFF
			resp := make([]byte, 11+len(data))
			resp[0], resp[1] = 0xD0, 0x00
			binary.LittleEndian.PutUint16(resp[7:9], uint16(2+len(data)))
			copy(resp[11:], data)
			if _, e = conn.Write(resp); e != nil {
				return
			}
		}
		gotFrames <- frames
	}()
	cfg := map[string]any{"host": "127.0.0.1", "port": listener.Addr().(*net.TCPAddr).Port, "groups": []any{
		map[string]any{"name": "status", "device": "D", "address": 10, "count": 2},
		map[string]any{"name": "flags", "device": "M", "address": 4, "count": 3},
	}}
	devices, err := Discover(context.Background(), cfg)
	if err != nil || len(devices) != 2 {
		t.Fatalf("Discover = %v, %v", devices, err)
	}
	if devices[0].ID != "d_status_10_2" || devices[1].ID != "m_flags_4_3" {
		t.Fatalf("unstable IDs: %#v", devices)
	}
	got, err := Collect(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]map[string]any{
		"d_status_10_2": {"D10": uint16(0x1234), "D11": uint16(0xABCD)},
		"m_flags_4_3":   {"M4": true, "M5": false, "M6": false},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Collect = %#v, want %#v", got, want)
	}
	frames := <-gotFrames
	if len(frames) != 2 || frames[0][0] != 0x50 || frames[0][9] != 0x10 || binary.LittleEndian.Uint16(frames[0][11:13]) != 0x0401 || frames[0][18] != 0xA8 || binary.LittleEndian.Uint16(frames[0][19:21]) != 2 || frames[0][5] != 0x03 || frames[0][6] != 0 {
		t.Fatalf("bad D batch read frame: % X", frames[0])
	}
	if binary.LittleEndian.Uint16(frames[1][13:15]) != 1 || frames[1][18] != 0x90 || binary.LittleEndian.Uint16(frames[1][19:21]) != 3 {
		t.Fatalf("bad M bit read frame: % X", frames[1])
	}
}

func TestRejectsInvalidReadPlansAndPLCError(t *testing.T) {
	for _, cfg := range []map[string]any{
		{"host": "localhost", "groups": []any{}},
		{"host": "localhost", "groups": []any{map[string]any{"name": "x", "device": "X", "address": 0, "count": 1}}},
		{"host": "localhost", "groups": []any{map[string]any{"name": "x", "device": "D", "address": 16777215, "count": 2}}},
	} {
		if _, err := Discover(context.Background(), cfg); err == nil {
			t.Fatalf("accepted invalid config %#v", cfg)
		}
	}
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
		h := make([]byte, 9)
		if _, e = io.ReadFull(c, h); e != nil {
			return
		}
		b := make([]byte, binary.LittleEndian.Uint16(h[7:9]))
		if _, e = io.ReadFull(c, b); e != nil {
			return
		}
		resp := make([]byte, 11)
		resp[0], resp[1] = 0xD0, 0
		binary.LittleEndian.PutUint16(resp[7:9], 2)
		binary.LittleEndian.PutUint16(resp[9:11], 0xC051)
		_, _ = c.Write(resp)
	}()
	cfg := map[string]any{"host": "127.0.0.1", "port": listener.Addr().(*net.TCPAddr).Port, "groups": []any{map[string]any{"name": "bad", "device": "D", "address": 0, "count": 1}}}
	if _, err := Collect(context.Background(), cfg); err == nil {
		t.Fatal("expected PLC end-code error")
	}
}
