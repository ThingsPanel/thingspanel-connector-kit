// Package gb2016 implements the unencrypted GB/T 32960.3-2016 wire format.
// It deliberately rejects the 2025 edition and encrypted payloads.
package gb2016

import (
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"io"
	"strings"
	"time"
)

const MaxFrame = 65531 + 25

var zone = time.FixedZone("GMT+8", 8*3600)

type Frame struct {
	Command, Response byte
	VIN               string
	Data, Raw         []byte
}

func ValidVIN(v string) bool {
	if len(v) != 17 {
		return false
	}
	for _, c := range v {
		if !strings.ContainsRune("0123456789ABCDEFGHJKLMNPRSTUVWXYZ", c) {
			return false
		}
	}
	return true
}
func bcc(b []byte) byte {
	var n byte
	for _, v := range b {
		n ^= v
	}
	return n
}
func Parse(raw []byte) (Frame, error) {
	var f Frame
	if len(raw) < 25 || len(raw) > MaxFrame {
		return f, fmt.Errorf("invalid frame size")
	}
	if raw[0] != 0x23 || raw[1] != 0x23 {
		return f, fmt.Errorf("only GB/T 32960.3-2016 ## is supported; 2025 $$ is not")
	}
	if int(binary.BigEndian.Uint16(raw[22:24]))+25 != len(raw) {
		return f, fmt.Errorf("data length mismatch")
	}
	if bcc(raw[2:len(raw)-1]) != raw[len(raw)-1] {
		return f, fmt.Errorf("BCC mismatch")
	}
	if raw[21] != 1 {
		return f, fmt.Errorf("encrypted/invalid payload unsupported")
	}
	vin := string(raw[4:21])
	if !ValidVIN(vin) {
		return f, fmt.Errorf("invalid VIN")
	}
	if raw[3] != 0xfe {
		return f, fmt.Errorf("expected upstream command response flag FE")
	}
	return Frame{Command: raw[2], Response: raw[3], VIN: vin, Data: raw[24 : len(raw)-1], Raw: raw}, nil
}

// Read handles TCP fragmentation and concatenation with a bounded allocation.
func Read(r io.Reader) (Frame, error) {
	h := make([]byte, 24)
	if _, e := io.ReadFull(r, h); e != nil {
		return Frame{}, e
	}
	if h[0] != 0x23 || h[1] != 0x23 {
		return Frame{}, fmt.Errorf("unsupported frame marker")
	}
	n := int(binary.BigEndian.Uint16(h[22:24]))
	if n > 65531 {
		return Frame{}, fmt.Errorf("oversized data")
	}
	raw := append(h, make([]byte, n+1)...)
	if _, e := io.ReadFull(r, raw[24:]); e != nil {
		return Frame{}, e
	}
	return Parse(raw)
}
func Encode(cmd, resp byte, vin string, data []byte) ([]byte, error) {
	if !ValidVIN(vin) || len(data) > 65531 {
		return nil, fmt.Errorf("invalid VIN or payload size")
	}
	b := []byte{0x23, 0x23, cmd, resp}
	b = append(b, vin...)
	b = append(b, 1, byte(len(data)>>8), byte(len(data)))
	b = append(b, data...)
	return append(b, bcc(b[2:])), nil
}
func TimeBytes(t time.Time) []byte {
	t = t.In(zone)
	return []byte{byte(t.Year() - 2000), byte(t.Month()), byte(t.Day()), byte(t.Hour()), byte(t.Minute()), byte(t.Second())}
}
func ParseTime(b []byte) (time.Time, error) {
	if len(b) < 6 || b[0] > 99 || b[1] < 1 || b[1] > 12 || b[2] < 1 || b[2] > 31 || b[3] > 23 || b[4] > 59 || b[5] > 59 {
		return time.Time{}, fmt.Errorf("invalid binary calendar time")
	}
	t := time.Date(2000+int(b[0]), time.Month(b[1]), int(b[2]), int(b[3]), int(b[4]), int(b[5]), 0, zone)
	if t.Day() != int(b[2]) {
		return time.Time{}, fmt.Errorf("invalid calendar date")
	}
	return t, nil
}

// Ack mirrors the payload, replacing its timestamp with server time.
func (f Frame) Ack(now time.Time) ([]byte, error) {
	data := append([]byte(nil), f.Data...)
	if len(data) < 6 {
		data = TimeBytes(now)
	} else {
		copy(data, TimeBytes(now))
	}
	return Encode(f.Command, 1, f.VIN, data)
}
func (f Frame) ValidateLogin() error {
	if f.Command != 1 || len(f.Data) < 30 {
		return fmt.Errorf("invalid vehicle login")
	}
	if _, e := ParseTime(f.Data); e != nil {
		return e
	}
	seq := binary.BigEndian.Uint16(f.Data[6:8])
	n, m := int(f.Data[28]), int(f.Data[29])
	if seq < 1 || seq > 65531 || n > 250 || m > 50 || len(f.Data) != 30+n*m {
		return fmt.Errorf("invalid login count/sequence/length")
	}
	for _, c := range f.Data[8:28] {
		if c < '0' || c > '9' {
			return fmt.Errorf("ICCID must be 20 decimal characters")
		}
	}
	return nil
}

type cursor struct {
	b   []byte
	err error
}

func (c *cursor) take(n int) []byte {
	if c.err != nil {
		return make([]byte, n)
	}
	if n > len(c.b) {
		c.err = io.ErrUnexpectedEOF
		return make([]byte, n)
	}
	b := c.b[:n]
	c.b = c.b[n:]
	return b
}
func (c *cursor) u8() int { return int(c.take(1)[0]) }
func u16(b []byte) int    { return int(binary.BigEndian.Uint16(b)) }
func quantity(m map[string]any, k string, n, max int, scale, offset float64) {
	if n > max {
		m[k+"_quality"] = "invalid_or_exception"
		return
	}
	m[k] = float64(n)*scale + offset
}
func status(m map[string]any, k string, n byte) {
	if n >= 0xfe {
		m[k+"_quality"] = "invalid_or_exception"
		return
	}
	m[k] = int(n)
}

// Telemetry decodes vehicle, position, extreme and alarm blocks; other standard
// blocks are structurally checked and retained as hex, without invented values.
func (f Frame) Telemetry() (map[string]any, time.Time, error) {
	if f.Command != 2 && f.Command != 3 {
		return nil, time.Time{}, fmt.Errorf("not a report")
	}
	stamp, e := ParseTime(f.Data)
	if e != nil {
		return nil, time.Time{}, e
	}
	m := map[string]any{"vin": f.VIN, "protocol_version": "GB/T 32960.3-2016", "sample_time": stamp.Format(time.RFC3339), "reissued": f.Command == 3}
	c := cursor{b: f.Data[6:]}
	seen := map[int]bool{}
	for len(c.b) > 0 && c.err == nil {
		typ := c.u8()
		if seen[typ] {
			return nil, time.Time{}, fmt.Errorf("duplicate information type %02x", typ)
		}
		seen[typ] = true
		before := c.b
		switch typ {
		case 1:
			b := c.take(20)
			if c.err != nil {
				break
			}
			status(m, "vehicle_state", b[0])
			status(m, "charging_state", b[1])
			status(m, "operating_mode", b[2])
			quantity(m, "speed_kmh", u16(b[3:5]), 2200, .1, 0)
			quantity(m, "odometer_km", int(binary.BigEndian.Uint32(b[5:9])), 9999999, .1, 0)
			quantity(m, "voltage_v", u16(b[9:11]), 10000, .1, 0)
			quantity(m, "current_a", u16(b[11:13]), 20000, .1, -1000)
			quantity(m, "soc_pct", int(b[13]), 100, 1, 0)
			status(m, "dc_dc_state", b[14])
			status(m, "gear_bits", b[15])
			quantity(m, "insulation_kohm", u16(b[16:18]), 60000, 1, 0)
			quantity(m, "accelerator_pct", int(b[18]), 100, 1, 0)
			if b[19] == 101 {
				m["brake_active"] = true
			} else {
				quantity(m, "brake_pct", int(b[19]), 100, 1, 0)
				if b[19] <= 100 {
					m["brake_active"] = b[19] > 0
				}
			}
		case 2:
			c.take(c.u8() * 12)
		case 3:
			b := c.take(8)
			c.take(u16(b[6:8]))
			c.take(10)
		case 4:
			c.take(5)
		case 5:
			b := c.take(9)
			if c.err != nil {
				break
			}
			m["position_status"] = int(b[0])
			valid := b[0]&1 == 0
			m["position_valid"] = valid
			if valid {
				lon, lat := binary.BigEndian.Uint32(b[1:5]), binary.BigEndian.Uint32(b[5:9])
				if lon > 180000000 || lat > 90000000 {
					return nil, time.Time{}, fmt.Errorf("position out of range")
				}
				x, y := float64(lon)/1e6, float64(lat)/1e6
				if b[0]&2 != 0 {
					y = -y
				}
				if b[0]&4 != 0 {
					x = -x
				}
				m["longitude_deg"] = x
				m["latitude_deg"] = y
			}
		case 6:
			b := c.take(14)
			if c.err != nil {
				break
			}
			quantity(m, "cell_voltage_max_v", u16(b[2:4]), 15000, .001, 0)
			quantity(m, "cell_voltage_min_v", u16(b[6:8]), 15000, .001, 0)
			quantity(m, "battery_temp_max_c", int(b[10]), 250, 1, -40)
			quantity(m, "battery_temp_min_c", int(b[13]), 250, 1, -40)
		case 7:
			b := c.take(5)
			if c.err != nil {
				break
			}
			status(m, "alarm_level", b[0])
			m["alarm_flags"] = binary.BigEndian.Uint32(b[1:5])
			for _, key := range []string{"battery_fault_codes", "motor_fault_codes", "engine_fault_codes", "other_fault_codes"} {
				n := c.u8()
				if n > 252 {
					c.err = fmt.Errorf("invalid fault count")
					break
				}
				b := c.take(n * 4)
				a := make([]string, 0, n)
				if c.err == nil {
					for i := 0; i < n; i++ {
						a = append(a, hex.EncodeToString(b[i*4:i*4+4]))
					}
				}
				m[key] = a
			}
		case 8:
			n := c.u8()
			if n > 250 {
				c.err = fmt.Errorf("invalid subsystem count")
				break
			}
			for i := 0; i < n && c.err == nil; i++ {
				b := c.take(10)
				c.take(int(b[9]) * 2)
			}
		case 9:
			n := c.u8()
			if n > 250 {
				c.err = fmt.Errorf("invalid subsystem count")
				break
			}
			for i := 0; i < n && c.err == nil; i++ {
				b := c.take(3)
				c.take(u16(b[1:3]))
			}
		default:
			return nil, time.Time{}, fmt.Errorf("unsupported information type 0x%02x (no safe implicit length)", typ)
		}
		if c.err != nil {
			return nil, time.Time{}, fmt.Errorf("information type %02x: %w", typ, c.err)
		}
		if typ == 2 || typ == 3 || typ == 4 || typ == 8 || typ == 9 {
			m[fmt.Sprintf("block_%02x_raw_hex", typ)] = hex.EncodeToString(before[:len(before)-len(c.b)])
		}
	}
	if len(seen) == 0 {
		return nil, time.Time{}, fmt.Errorf("empty information report")
	}
	return m, stamp, nil
}
