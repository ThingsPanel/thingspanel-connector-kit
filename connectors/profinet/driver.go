package main

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math"
	"net"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/robinson/gos7"
)

// This driver reads the process image of an existing Siemens PROFINET IO
// controller through S7 ISO-on-TCP. It is not a PROFINET controller stack.
type ioConfig struct {
	Host           string     `json:"host"`
	Port           int        `json:"port"`
	Rack           int        `json:"rack"`
	Slot           int        `json:"slot"`
	ConnectionType int        `json:"connection_type"`
	TimeoutMS      int        `json:"timeout_ms"`
	Devices        []ioDevice `json:"devices"`
}

type ioDevice struct {
	ID     string    `json:"id"`
	Name   string    `json:"name"`
	Points []ioPoint `json:"points"`
}

type ioPoint struct {
	Key        string   `json:"key"`
	Area       string   `json:"area"`
	DB         int      `json:"db"`
	Byte       *int     `json:"byte"`
	Type       string   `json:"type"`
	Bit        *int     `json:"bit"`
	Multiplier *float64 `json:"multiplier"`
	Addend     *float64 `json:"addend"`
}

var stableID = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.:-]{0,63}$`)
var pointKey = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_]{0,63}$`)

func Schema() map[string]any {
	integer := func(title string, min, max int) map[string]any {
		return map[string]any{"type": "integer", "title": title, "minimum": min, "maximum": max}
	}
	return map[string]any{
		"type": "object", "title": "PROFINET IO：读取 Siemens S7 主站映射",
		"required": []string{"host", "devices"},
		"properties": map[string]any{
			"host":            map[string]any{"type": "string", "title": "S7 主站地址（不含端口）"},
			"port":            integer("S7 TCP 端口（默认 102）", 1, 65535),
			"rack":            integer("Rack（默认 0）", 0, 7),
			"slot":            integer("Slot（默认 1）", 0, 31),
			"connection_type": map[string]any{"type": "integer", "title": "连接类型 1=PG 2=OP 3=Basic（默认 2）", "enum": []int{1, 2, 3}},
			"timeout_ms":      integer("单次请求超时毫秒（默认 1000）", 50, 5000),
			"devices": map[string]any{"type": "array", "title": "已组态的 IO 设备（非总线扫描）", "minItems": 1, "maxItems": 64,
				"items": map[string]any{"type": "object", "required": []string{"id", "points"}, "properties": map[string]any{
					"id":   map[string]any{"type": "string", "title": "固定设备编号，绑定后保持不变", "pattern": stableID.String()},
					"name": map[string]any{"type": "string", "title": "设备名称"},
					"points": map[string]any{"type": "array", "minItems": 1, "maxItems": 64, "items": map[string]any{
						"type": "object", "required": []string{"key", "area", "byte", "type"}, "properties": map[string]any{
							"key":        map[string]any{"type": "string", "title": "遥测字段", "pattern": pointKey.String()},
							"area":       map[string]any{"type": "string", "enum": []string{"I", "Q", "M", "DB"}},
							"db":         integer("DB 号（仅 DB 区必填）", 1, 65535),
							"byte":       integer("字节偏移", 0, 2097151),
							"type":       map[string]any{"type": "string", "enum": []string{"bool", "uint8", "int8", "uint16", "int16", "uint32", "int32", "float32"}},
							"bit":        integer("位编号（bool 必填）", 0, 7),
							"multiplier": map[string]any{"type": "number", "title": "数值乘数（默认 1）"},
							"addend":     map[string]any{"type": "number", "title": "数值加数（默认 0）"},
						},
					}},
				}},
			},
		},
	}
}

func parseIOConfig(cfg map[string]any) (ioConfig, error) {
	c := ioConfig{Port: 102, Slot: 1, ConnectionType: 2, TimeoutMS: 1000}
	b, err := json.Marshal(cfg)
	if err != nil {
		return c, fmt.Errorf("encode access-point config: %w", err)
	}
	if err := json.Unmarshal(b, &c); err != nil {
		return c, fmt.Errorf("invalid S7 access-point config: %w", err)
	}
	if c.Host == "" || c.Host != strings.TrimSpace(c.Host) || strings.ContainsAny(c.Host, "/ \t\r\n[]") || (strings.Contains(c.Host, ":") && net.ParseIP(c.Host) == nil) {
		return c, fmt.Errorf("host must be a plain hostname or IP address without port")
	}
	if c.Port < 1 || c.Port > 65535 || c.Rack < 0 || c.Rack > 7 || c.Slot < 0 || c.Slot > 31 || c.ConnectionType < 1 || c.ConnectionType > 3 || c.TimeoutMS < 50 || c.TimeoutMS > 5000 {
		return c, fmt.Errorf("port/rack/slot/connection_type/timeout_ms out of range")
	}
	if len(c.Devices) < 1 || len(c.Devices) > 64 {
		return c, fmt.Errorf("devices must contain 1..64 mapped IO devices")
	}
	seen, count := map[string]bool{}, 0
	for i := range c.Devices {
		d := &c.Devices[i]
		if !stableID.MatchString(d.ID) || seen[d.ID] {
			return c, fmt.Errorf("device id must be unique and match %s", stableID)
		}
		seen[d.ID] = true
		if d.Name == "" {
			d.Name = d.ID
		}
		if len(d.Name) > 256 || len(d.Points) < 1 || len(d.Points) > 64 {
			return c, fmt.Errorf("device %s: name exceeds 256 bytes or points outside 1..64", d.ID)
		}
		keys := map[string]bool{}
		for _, p := range d.Points {
			count++
			if !pointKey.MatchString(p.Key) || keys[p.Key] {
				return c, fmt.Errorf("device %s: invalid or duplicate point key %q", d.ID, p.Key)
			}
			keys[p.Key] = true
			if err := p.validate(); err != nil {
				return c, fmt.Errorf("device %s point %s: %w", d.ID, p.Key, err)
			}
		}
	}
	if count > 256 {
		return c, fmt.Errorf("access point exceeds 256 points")
	}
	return c, nil
}

func (p ioPoint) size() int {
	switch p.Type {
	case "bool", "uint8", "int8":
		return 1
	case "uint16", "int16":
		return 2
	case "uint32", "int32", "float32":
		return 4
	}
	return 0
}

func (p ioPoint) validate() error {
	if p.size() == 0 || p.Byte == nil || *p.Byte < 0 || *p.Byte > 2097152-p.size() {
		return fmt.Errorf("invalid type or byte offset (24-bit S7 bit address)")
	}
	switch p.Area {
	case "I", "Q", "M":
		if p.DB != 0 {
			return fmt.Errorf("db only applies to DB area")
		}
	case "DB":
		if p.DB < 1 || p.DB > 65535 {
			return fmt.Errorf("DB area requires db in 1..65535")
		}
	default:
		return fmt.Errorf("area must be I, Q, M or DB")
	}
	if p.Type == "bool" {
		if p.Bit == nil || *p.Bit < 0 || *p.Bit > 7 || p.Multiplier != nil || p.Addend != nil {
			return fmt.Errorf("bool requires bit 0..7 and no scaling")
		}
	} else if p.Bit != nil {
		return fmt.Errorf("bit only applies to bool")
	}
	for _, v := range []*float64{p.Multiplier, p.Addend} {
		if v != nil && (math.IsNaN(*v) || math.IsInf(*v, 0)) {
			return fmt.Errorf("scaling must be finite")
		}
	}
	return nil
}

// Discover verifies every configured mapping by reading it from the controller.
// IDs identify configured projections, not auto-discovered physical stations.
func Discover(ctx context.Context, cfg map[string]any) ([]Device, error) {
	c, err := parseIOConfig(cfg)
	if err != nil {
		return nil, err
	}
	if _, err := readIO(ctx, c); err != nil {
		return nil, err
	}
	devices := make([]Device, 0, len(c.Devices))
	for _, d := range c.Devices {
		devices = append(devices, Device{ID: d.ID, Name: d.Name, Description: "S7 主站中的 PROFINET IO 映射；读成功不代表下游站在线"})
	}
	sort.Slice(devices, func(i, j int) bool { return devices[i].ID < devices[j].ID })
	return devices, nil
}

func Collect(ctx context.Context, cfg map[string]any) (map[string]map[string]any, error) {
	c, err := parseIOConfig(cfg)
	if err != nil {
		return nil, err
	}
	return readIO(ctx, c)
}

// operationTimeout bounds blocking gos7 I/O. A started read is bounded by
// timeout_ms; connecting can perform two protocol handshakes after dialing.
func operationTimeout(ctx context.Context, configured time.Duration, stages int) (time.Duration, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	if deadline, ok := ctx.Deadline(); ok {
		remaining := time.Until(deadline) / time.Duration(stages)
		if remaining <= 0 {
			return 0, context.DeadlineExceeded
		}
		if remaining < configured {
			configured = remaining
		}
	}
	return configured, nil
}

func readIO(ctx context.Context, c ioConfig) (map[string]map[string]any, error) {
	timeout := time.Duration(c.TimeoutMS) * time.Millisecond
	h := gos7.NewTCPClientHandlerWithConnectType(net.JoinHostPort(c.Host, strconv.Itoa(c.Port)), c.Rack, c.Slot, c.ConnectionType)
	h.IdleTimeout = 0 // Short-lived session; no background timers.
	var err error
	// Connect has three stages: TCP dial, COTP, and S7 PDU negotiation.
	h.Timeout, err = operationTimeout(ctx, timeout, 3)
	if err != nil {
		return nil, err
	}
	defer h.Close()
	if err := h.ConnectContext(ctx); err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("S7 connect: %w", err)
	}
	if h.PDULength < 240 || h.PDULength > 480 {
		return nil, fmt.Errorf("S7 negotiated unsupported PDU length %d (expected 240..480)", h.PDULength)
	}
	client := gos7.NewClient(h)
	result := make(map[string]map[string]any, len(c.Devices))
	// Reuse identical byte reads within this poll, but never reuse stale samples.
	cache := map[string][]byte{}
	for _, d := range c.Devices {
		values := map[string]any{}
		for _, p := range d.Points {
			h.Timeout, err = operationTimeout(ctx, timeout, 1)
			if err != nil {
				return nil, err
			}
			key := fmt.Sprintf("%s/%d/%d/%d", p.Area, p.DB, *p.Byte, p.size())
			buf, ok := cache[key]
			if !ok {
				buf = make([]byte, p.size())
				switch p.Area {
				case "I":
					err = client.AGReadEB(*p.Byte, len(buf), buf)
				case "Q":
					err = client.AGReadAB(*p.Byte, len(buf), buf)
				case "M":
					err = client.AGReadMB(*p.Byte, len(buf), buf)
				case "DB":
					err = client.AGReadDB(p.DB, *p.Byte, len(buf), buf)
				}
				if err != nil {
					if ctx.Err() != nil {
						return nil, ctx.Err()
					}
					return nil, fmt.Errorf("S7 read device %s point %s (%s DB%d byte %d): %w", d.ID, p.Key, p.Area, p.DB, *p.Byte, err)
				}
				cache[key] = buf
			}
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			v, err := p.decode(buf)
			if err != nil {
				return nil, fmt.Errorf("device %s point %s: %w", d.ID, p.Key, err)
			}
			values[p.Key] = v
		}
		result[d.ID] = values
	}
	return result, nil
}

func (p ioPoint) decode(b []byte) (any, error) {
	if p.Type == "bool" {
		return b[0]&(1<<*p.Bit) != 0, nil
	}
	var raw any
	var number float64
	switch p.Type {
	case "uint8":
		raw, number = uint8(b[0]), float64(b[0])
	case "int8":
		raw, number = int8(b[0]), float64(int8(b[0]))
	case "uint16":
		v := binary.BigEndian.Uint16(b)
		raw, number = v, float64(v)
	case "int16":
		v := int16(binary.BigEndian.Uint16(b))
		raw, number = v, float64(v)
	case "uint32":
		v := binary.BigEndian.Uint32(b)
		raw, number = v, float64(v)
	case "int32":
		v := int32(binary.BigEndian.Uint32(b))
		raw, number = v, float64(v)
	case "float32":
		number = float64(math.Float32frombits(binary.BigEndian.Uint32(b)))
		raw = number
	}
	if p.Multiplier != nil {
		number *= *p.Multiplier
	}
	if p.Addend != nil {
		number += *p.Addend
	}
	if math.IsNaN(number) || math.IsInf(number, 0) {
		return nil, fmt.Errorf("non-finite numeric value")
	}
	if p.Multiplier != nil || p.Addend != nil {
		return number, nil
	}
	return raw, nil
}
