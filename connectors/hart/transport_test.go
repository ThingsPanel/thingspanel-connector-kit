package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"

	"go.bug.st/serial"
)

// Embedding the unused interface methods keeps this test on the actual
// production send path without opening an external modem or changing globals.
type fakeModem struct {
	serial.Port
	bytes.Buffer
	events []string
	fail   string
	closes int
}

func (p *fakeModem) Read(b []byte) (int, error) { return p.Buffer.Read(b) }
func (p *fakeModem) Write(b []byte) (int, error) {
	p.events = append(p.events, "write")
	if p.fail == "write" {
		return 0, io.ErrClosedPipe
	}
	return p.Buffer.Write(b)
}
func (p *fakeModem) SetRTS(b bool) error {
	event := fmt.Sprintf("rts:%t", b)
	p.events = append(p.events, event)
	if p.fail == event {
		return errors.New("control line failed")
	}
	return nil
}
func (p *fakeModem) Drain() error {
	p.events = append(p.events, "drain")
	if p.fail == "drain" {
		return errors.New("drain failed")
	}
	return nil
}
func (p *fakeModem) Close() error { p.closes++; return nil }
func TestManualModemDirectionAndFailures(t *testing.T) {
	for _, mode := range []string{"high_tx", "low_tx"} {
		p := &fakeModem{}
		l := &onceLink{ReadWriteCloser: p, serial: p, rts: mode}
		if e := l.send(context.Background(), []byte{1, 2}); e != nil {
			t.Fatal(e)
		}
		want := "rts:true,write,drain,rts:false"
		if mode == "low_tx" {
			want = "rts:false,write,drain,rts:true"
		}
		if strings.Join(p.events, ",") != want {
			t.Fatalf("%v", p.events)
		}
		if !bytes.Equal(p.Buffer.Bytes(), []byte{1, 2}) {
			t.Fatal("lost bytes")
		}
		_ = l.Close()
		_ = l.Close()
		if p.closes != 1 {
			t.Fatal("double-close")
		}
	}
	for _, failure := range []string{"write", "drain", "rts:true", "rts:false"} {
		p := &fakeModem{fail: failure}
		l := &onceLink{ReadWriteCloser: p, serial: p, rts: "high_tx"}
		if e := l.send(context.Background(), []byte{1}); e == nil {
			t.Fatalf("ignored %s failure", failure)
		}
	}
	p := &fakeModem{}
	l := &onceLink{ReadWriteCloser: p, serial: p, rts: "auto"}
	if e := l.send(context.Background(), []byte{1}); e != nil || strings.Join(p.events, ",") != "write" {
		t.Fatalf("auto modem: %v %v", p.events, e)
	}
}
