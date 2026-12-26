package main

import (
	"context"
	"fmt"
	"io"
	"net"
	"sync"
	"time"

	"go.bug.st/serial"
)

// onceLink permits the timeout callback and the caller to close the same handle.
type onceLink struct {
	io.ReadWriteCloser
	once   sync.Once
	serial serial.Port
	rts    string
}

func (l *onceLink) Close() error {
	var err error
	l.once.Do(func() { err = l.ReadWriteCloser.Close() })
	return err
}
func (l *onceLink) send(ctx context.Context, b []byte) (err error) {
	if err := ctx.Err(); err != nil {
		return err
	}
	manual := l.serial != nil && l.rts != "auto"
	if manual {
		if err := l.serial.SetRTS(l.rts == "high_tx"); err != nil {
			return fmt.Errorf("RTS transmit: %w", err)
		}
		defer func() {
			if receiveErr := l.serial.SetRTS(l.rts != "high_tx"); receiveErr != nil && err == nil {
				err = fmt.Errorf("RTS receive: %w", receiveErr)
			}
		}()
	}
	for len(b) > 0 {
		n, err := l.Write(b)
		if err != nil {
			return err
		}
		if n == 0 {
			return io.ErrShortWrite
		}
		b = b[n:]
	}
	if manual {
		if err := l.serial.Drain(); err != nil {
			return fmt.Errorf("serial drain: %w", err)
		}
	}
	return nil
}
func openLink(ctx context.Context, c hartConfig) (hartLink, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if c.transport == "tcp" {
		conn, err := (&net.Dialer{Timeout: c.timeout}).DialContext(ctx, "tcp", c.endpoint)
		if err != nil {
			return nil, fmt.Errorf("open raw TCP HART: %w", err)
		}
		return &onceLink{ReadWriteCloser: conn}, nil
	}
	// No hardware flow control. For manual-direction modems RTS is set to receive
	// initially and switched around the full UART transmission in send.
	bits := &serial.ModemOutputBits{DTR: c.dtr, RTS: c.rts == "low_tx"}
	p, err := serial.Open(c.endpoint, &serial.Mode{BaudRate: 1200, DataBits: 8, Parity: serial.OddParity, StopBits: serial.OneStopBit, InitialStatusBits: bits})
	if err != nil {
		return nil, fmt.Errorf("open HART modem serial: %w", err)
	}
	if err = p.SetReadTimeout(50 * time.Millisecond); err != nil {
		_ = p.Close()
		return nil, fmt.Errorf("serial timeout: %w", err)
	}
	if err = p.ResetInputBuffer(); err != nil {
		_ = p.Close()
		return nil, fmt.Errorf("serial reset input: %w", err)
	}
	return &onceLink{ReadWriteCloser: p, serial: p, rts: c.rts}, nil
}
