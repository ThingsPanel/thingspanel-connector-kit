package main

import (
	"context"
	"encoding/binary"
	"fmt"
	"net"
	"testing"
	"time"
)

func servePLC(c net.Conn) error {
	defer c.Close()
	c.SetDeadline(time.Now().Add(4 * time.Second))
	req, err := readFINSFrame(c)
	if err != nil {
		return err
	}
	if len(req) != 20 || binary.BigEndian.Uint32(req[16:20]) != 1 {
		return fmt.Errorf("expected 32-bit node 1, got %x", req)
	}
	if _, err = c.Write([]byte{'F', 'I', 'N', 'S', 0, 0, 0, 16, 0, 0, 0, 1, 0, 0, 0, 0, 0, 0, 0, 1, 0, 0, 0, 2}); err != nil {
		return err
	}
	for _, words := range []int{2, 1} {
		req, err = readFINSFrame(c)
		if err != nil {
			return err
		}
		if len(req) != 34 || int(binary.BigEndian.Uint16(req[32:])) != words {
			return fmt.Errorf("unexpected read: %x", req)
		}
		resp := append([]byte{'F', 'I', 'N', 'S', 0, 0, 0, byte(22 + words*2), 0, 0, 0, 2, 0, 0, 0, 0}, 0xc0, 0, 2, 0, 1, 0, 0, 2, 0, req[25], 1, 1, 0, 0)
		for i := 0; i < words; i++ {
			resp = append(resp, 0, byte(42+i))
		}
		if _, err = c.Write(resp); err != nil {
			return err
		}
	}
	return nil
}
func TestIndependentTCPSessions(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	results := make(chan error, 2)
	go func() {
		for i := 0; i < 2; i++ {
			conn, e := l.Accept()
			if e != nil {
				results <- e
				return
			}
			results <- servePLC(conn)
		}
	}()
	cfg := configFor("127.0.0.1", "tcp")
	cfg["port"] = l.Addr().(*net.TCPAddr).Port
	cfg["timeout_ms"] = 3000
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	devices, err := Discover(ctx, cfg)
	if err != nil || len(devices) != 2 {
		t.Fatal(devices, err)
	}
	rows, err := Collect(ctx, cfg)
	if err != nil || rows["dm-100"]["words"].([]uint16)[1] != 43 {
		t.Fatal(rows, err)
	}
	for i := 0; i < 2; i++ {
		if err := <-results; err != nil {
			t.Fatal(err)
		}
	}
}
