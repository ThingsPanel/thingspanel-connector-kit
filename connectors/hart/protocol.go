package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"time"
)

var errNoResponse = errors.New("no response")

type frame struct {
	delimiter byte
	address   []byte
	command   byte
	code      byte
	status    byte
	data      []byte
}
type hartLink interface {
	io.ReadWriteCloser
	send(context.Context, []byte) error
}

func checksum(b []byte) byte {
	var x byte
	for _, v := range b {
		x ^= v
	}
	return x
}
func request(address []byte, cmd byte, preambles int) []byte {
	b := bytes.Repeat([]byte{255}, preambles)
	delim := byte(2)
	if len(address) == 5 {
		delim = 0x82
	}
	b = append(b, delim)
	b = append(b, address...)
	b = append(b, cmd, 0)
	return append(b, checksum(b[preambles:]))
}

// Decoder reads bounded HART FSK frames, including request echoes. It does not
// interpret burst frames, expansion bytes or other physical-layer encodings.
func readFrame(r io.Reader) (frame, error) {
	var one [1]byte
	preambles := 0
	for {
		if _, err := io.ReadFull(r, one[:]); err != nil {
			return frame{}, err
		}
		if one[0] == 255 {
			preambles++
			if preambles > 20 {
				return frame{}, errors.New("too many response preambles")
			}
			continue
		}
		if preambles >= 2 {
			break
		}
		preambles = 0
	}
	d := one[0]
	if d != 2 && d != 0x82 && d != 6 && d != 0x86 {
		return frame{}, fmt.Errorf("unsupported delimiter 0x%02x", d)
	}
	n := 1
	if d&0x80 != 0 {
		n = 5
	}
	header := make([]byte, n+2)
	if _, err := io.ReadFull(r, header); err != nil {
		return frame{}, err
	}
	count := int(header[n+1])
	payload := make([]byte, count+1)
	if _, err := io.ReadFull(r, payload); err != nil {
		return frame{}, err
	}
	body := append([]byte{d}, header...)
	body = append(body, payload...)
	if checksum(body) != 0 {
		return frame{}, errors.New("HART XOR checksum mismatch")
	}
	f := frame{delimiter: d, address: header[:n], command: header[n], data: payload[:count]}
	if d&7 == 6 {
		if count < 2 {
			return frame{}, errors.New("HART response missing status bytes")
		}
		f.code = payload[0]
		f.status = payload[1]
		f.data = payload[2:count]
	}
	return f, nil
}

type countedReader struct {
	r io.Reader
	n int
}

func (r *countedReader) Read(b []byte) (int, error) { n, e := r.r.Read(b); r.n += n; return n, e }

func exchange(parent context.Context, link hartLink, c hartConfig, address []byte, cmd byte) (frame, error) {
	// Single-primary-host mode. Quiet time is 33 character times at 1200/8O1.
	timer := time.NewTimer(310 * time.Millisecond)
	defer timer.Stop()
	select {
	case <-parent.Done():
		return frame{}, parent.Err()
	case <-timer.C:
	}
	ctx, cancel := context.WithTimeout(parent, c.timeout)
	defer cancel()
	stop := context.AfterFunc(ctx, func() { _ = link.Close() })
	defer stop()
	if err := link.send(ctx, request(address, cmd, c.preambles)); err != nil {
		if ctx.Err() != nil {
			return frame{}, ctx.Err()
		}
		return frame{}, fmt.Errorf("send command %d: %w", cmd, err)
	}
	reader := &countedReader{r: io.LimitReader(link, 4096)}
	completeEchoBytes := 0
	echoOnly := true
	for i := 0; i < 16; i++ {
		f, err := readFrame(reader)
		if err != nil {
			if parent.Err() != nil {
				return frame{}, parent.Err()
			}
			if ctx.Err() != nil {
				if reader.n == 0 || (echoOnly && reader.n == completeEchoBytes) {
					return frame{}, errNoResponse
				}
				return frame{}, fmt.Errorf("command %d: timed out after %d received bytes", cmd, reader.n)
			}
			return frame{}, fmt.Errorf("command %d: %w", cmd, err)
		}
		if f.delimiter&7 != 6 {
			if f.command == cmd && sameAddress(f.address, address) && len(f.data) == 0 {
				completeEchoBytes = reader.n
			} else {
				echoOnly = false
			}
			continue
		} // local request echo
		if f.command != cmd || !sameAddress(f.address, address) {
			echoOnly = false
			continue
		}
		// readFrame has validated checksum and status length; recover response code
		// separately from the device-status byte, without mixing it with PV data.
		if f.code != 0 {
			return frame{}, fmt.Errorf("command %d: response code 0x%02x", cmd, f.code)
		}
		return f, nil
	}
	return frame{}, errors.New("too many unrelated/echo frames")
}
func sameAddress(a, b []byte) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		mask := byte(255)
		if i == 0 {
			mask = 0xbf
		}
		if a[i]&mask != b[i]&mask {
			return false
		}
	}
	return true
}
