// Package s7fixture implements a deliberately limited, read-only S7 test peer.
// It is for offline reproducibility only, not a PLC or PROFINET controller.
package s7fixture

import (
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
)

type Segment struct {
	Area string `json:"area"`
	DB   int    `json:"db"`
	Byte int    `json:"byte"`
	Hex  string `json:"hex"`
}

type Sample struct {
	Segments []Segment `json:"segments"`
}

func Load(r io.Reader) (Sample, error) {
	var s Sample
	if err := json.NewDecoder(r).Decode(&s); err != nil {
		return s, err
	}
	if len(s.Segments) == 0 {
		return s, fmt.Errorf("sample has no segments")
	}
	for _, seg := range s.Segments {
		data, err := hex.DecodeString(seg.Hex)
		if err != nil || len(data) == 0 || areaCode(seg.Area) == 0 || seg.Byte < 0 || seg.DB < 0 || seg.DB > 65535 {
			return s, fmt.Errorf("invalid segment %+v", seg)
		}
	}
	return s, nil
}

type Options struct {
	// Transform lets protocol tests inject bad replies, not application values.
	Transform func(stage string, request, response []byte) []byte
	Observe   func([]byte)
	Fragment  bool
}

func areaCode(area string) byte {
	switch area {
	case "I":
		return 0x81
	case "Q":
		return 0x82
	case "M":
		return 0x83
	case "DB":
		return 0x84
	}
	return 0
}

func ReadTPKT(r io.Reader) ([]byte, error) {
	header := make([]byte, 4)
	if _, err := io.ReadFull(r, header); err != nil {
		return nil, err
	}
	n := int(binary.BigEndian.Uint16(header[2:]))
	if header[0] != 3 || header[1] != 0 || n < 7 || n > 487 {
		return nil, fmt.Errorf("invalid TPKT header %x", header)
	}
	packet := make([]byte, n)
	copy(packet, header)
	_, err := io.ReadFull(r, packet[4:])
	return packet, err
}

func packet(b []byte) []byte {
	binary.BigEndian.PutUint16(b[2:4], uint16(len(b)))
	return b
}

func ack(req []byte, parameter, data []byte) []byte {
	b := []byte{3, 0, 0, 0, 2, 0xf0, 0x80, 0x32, 3, 0, 0, req[11], req[12], 0, 0, 0, 0, 0, 0}
	binary.BigEndian.PutUint16(b[13:15], uint16(len(parameter)))
	binary.BigEndian.PutUint16(b[15:17], uint16(len(data)))
	return packet(append(append(b, parameter...), data...))
}

func (s Sample) read(req []byte) []byte {
	size := int(binary.BigEndian.Uint16(req[23:25]))
	db := int(binary.BigEndian.Uint16(req[25:27]))
	bitAddress := int(req[28])<<16 | int(req[29])<<8 | int(req[30])
	if bitAddress%8 != 0 || size < 1 || size > 462 {
		return ack(req, []byte{4, 1}, []byte{5, 0, 0, 0})
	}
	start := bitAddress / 8
	for _, seg := range s.Segments {
		data, _ := hex.DecodeString(seg.Hex)
		if areaCode(seg.Area) != req[27] || seg.DB != db || start < seg.Byte || start+size > seg.Byte+len(data) {
			continue
		}
		item := []byte{0xff, 4, byte(size * 8 >> 8), byte(size * 8)}
		item = append(item, data[start-seg.Byte:start-seg.Byte+size]...)
		return ack(req, []byte{4, 1}, item)
	}
	return ack(req, []byte{4, 1}, []byte{5, 0, 0, 0}) // address out of range
}

// Serve requires COTP CR, S7 Setup Communication, then only byte Read Var jobs.
// Any attempt to issue a write/control request is rejected and closes the peer.
func Serve(conn net.Conn, sample Sample, opts Options) error {
	defer conn.Close()
	stage := "cotp"
	for {
		req, err := ReadTPKT(conn)
		if err != nil {
			return err
		}
		if opts.Observe != nil {
			opts.Observe(append([]byte(nil), req...))
		}
		var response []byte
		switch stage {
		case "cotp":
			if len(req) != 22 || req[5] != 0xe0 {
				return fmt.Errorf("expected COTP CR")
			}
			response = append([]byte(nil), req...)
			response[5] = 0xd0
			copy(response[6:8], req[8:10])
			response[8], response[9] = 0, 1
		case "setup":
			if len(req) != 25 || req[7] != 0x32 || req[8] != 1 || req[17] != 0xf0 {
				return fmt.Errorf("expected S7 Setup Communication")
			}
			response = ack(req, []byte{0xf0, 0, 0, 1, 0, 1, 1, 0xe0}, nil)
		case "read":
			if len(req) != 31 || req[7] != 0x32 || req[8] != 1 || req[17] != 4 || req[18] != 1 || req[19] != 0x12 || req[20] != 0x0a || req[21] != 0x10 || req[22] != 2 {
				return fmt.Errorf("only single-item byte Read Var is permitted: %x", req)
			}
			response = sample.read(req)
		}
		if opts.Transform != nil {
			response = opts.Transform(stage, req, response)
		}
		if len(response) > 0 {
			if opts.Fragment && len(response) > 8 {
				for _, part := range [][]byte{response[:3], response[3:8], response[8:]} {
					if _, err := conn.Write(part); err != nil {
						return err
					}
				}
			} else if _, err := conn.Write(response); err != nil {
				return err
			}
		}
		if stage == "cotp" {
			stage = "setup"
		} else {
			stage = "read"
		}
	}
}
