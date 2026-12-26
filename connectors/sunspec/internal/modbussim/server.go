// Package modbussim serves offline register captures over actual Modbus TCP FC03.
// It is a test/example upstream, never used by the production driver.
package modbussim

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"sync"
	"time"
)

type Fixture struct {
	Base      int      `json:"base_address"`
	UnitID    byte     `json:"unit_id"`
	Registers []uint16 `json:"registers"`
}

func Load(r io.Reader) (Fixture, error) {
	var f Fixture
	err := json.NewDecoder(r).Decode(&f)
	if err != nil {
		return f, err
	}
	if f.Base < 0 || f.Base+len(f.Registers) > 65536 || f.UnitID == 0 || len(f.Registers) == 0 {
		return f, fmt.Errorf("invalid register fixture")
	}
	return f, nil
}
func Serve(ctx context.Context, ln net.Listener, f Fixture) error {
	stop := context.AfterFunc(ctx, func() { _ = ln.Close() })
	defer stop()
	var wg sync.WaitGroup
	defer wg.Wait()
	for {
		c, err := ln.Accept()
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return err
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer c.Close()
			closeOnCancel := context.AfterFunc(ctx, func() { _ = c.Close() })
			defer closeOnCancel()
			serveConn(c, f)
		}()
	}
}
func serveConn(c net.Conn, f Fixture) {
	for {
		_ = c.SetDeadline(time.Now().Add(30 * time.Second))
		var header [7]byte
		if _, err := io.ReadFull(c, header[:]); err != nil {
			return
		}
		size := int(binary.BigEndian.Uint16(header[4:6]))
		if size < 2 || size > 254 || binary.BigEndian.Uint16(header[2:4]) != 0 {
			return
		}
		pdu := make([]byte, size-1)
		if _, err := io.ReadFull(c, pdu); err != nil {
			return
		}
		response := []byte{pdu[0] | 0x80, 1}
		if pdu[0] == 3 {
			response = []byte{0x83, 3}
			if len(pdu) == 5 {
				addr, n := int(binary.BigEndian.Uint16(pdu[1:3])), int(binary.BigEndian.Uint16(pdu[3:5]))
				if n >= 1 && n <= 125 {
					response = []byte{0x83, 2}
					if header[6] == f.UnitID && addr >= f.Base && addr+n <= f.Base+len(f.Registers) {
						response = make([]byte, 2+n*2)
						response[0] = 3
						response[1] = byte(n * 2)
						for i, v := range f.Registers[addr-f.Base : addr-f.Base+n] {
							binary.BigEndian.PutUint16(response[2+2*i:], v)
						}
					}
				}
			}
		}
		binary.BigEndian.PutUint16(header[4:6], uint16(1+len(response)))
		if _, err := io.Copy(c, bytes.NewReader(append(header[:], response...))); err != nil {
			return
		}
	}
}
