package main

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"time"

	"github.com/goburrow/modbus"
)

// Schema describes the access point; runtime adds source_id and owns bindings.
func Schema() map[string]any {
	integer := func(title string, def, lo, hi int) map[string]any {
		return map[string]any{"type": "integer", "title": title, "default": def, "minimum": lo, "maximum": hi}
	}
	return map[string]any{"type": "object", "required": []string{"host"}, "properties": map[string]any{
		"host": map[string]any{"type": "string", "title": "Modbus TCP 主机（不含端口）", "minLength": 1},
		"port": integer("TCP 端口", 502, 1, 65535), "unit_id": integer("Modbus Unit ID", 1, 1, 255),
		"base_address":  integer("SunS 起始地址（协议零基地址；-1 自动探测）", -1, -1, 65532),
		"timeout_ms":    integer("单次网络操作超时（毫秒）", 3000, 100, 30000),
		"max_registers": integer("单次最多读取寄存器", 125, 1, 125),
	}}
}

type accessConfig struct {
	address       string
	unit          byte
	base, maxRead int
	timeout       time.Duration
}

func configInt(cfg map[string]any, key string, def, lo, hi int) (int, error) {
	v, ok := cfg[key]
	if !ok {
		return def, nil
	}
	var n int64
	switch x := v.(type) {
	case int:
		n = int64(x)
	case int64:
		n = x
	case float64:
		if x < float64(lo) || x > float64(hi) || x != float64(int64(x)) {
			return 0, fmt.Errorf("%s must be an integer in [%d,%d]", key, lo, hi)
		}
		n = int64(x)
	case json.Number:
		var err error
		n, err = x.Int64()
		if err != nil {
			return 0, fmt.Errorf("%s must be an integer", key)
		}
	default:
		return 0, fmt.Errorf("%s must be an integer", key)
	}
	if n < int64(lo) || n > int64(hi) {
		return 0, fmt.Errorf("%s must be in [%d,%d]", key, lo, hi)
	}
	return int(n), nil
}
func parseAccess(cfg map[string]any) (accessConfig, error) {
	var c accessConfig
	host, ok := cfg["host"].(string)
	host = strings.TrimSpace(host)
	if !ok || host == "" || strings.ContainsAny(host, "/\x00\r\n\t ") {
		return c, errors.New("host must be a non-empty hostname or IP without scheme or port")
	}
	if strings.Contains(host, ":") && net.ParseIP(host) == nil {
		return c, errors.New("host must not contain a port; use the port field")
	}
	port, err := configInt(cfg, "port", 502, 1, 65535)
	if err != nil {
		return c, err
	}
	unit, err := configInt(cfg, "unit_id", 1, 1, 255)
	if err != nil {
		return c, err
	}
	c.base, err = configInt(cfg, "base_address", -1, -1, 65532)
	if err != nil {
		return c, err
	}
	c.maxRead, err = configInt(cfg, "max_registers", 125, 1, 125)
	if err != nil {
		return c, err
	}
	ms, err := configInt(cfg, "timeout_ms", 3000, 100, 30000)
	if err != nil {
		return c, err
	}
	c.address = net.JoinHostPort(host, strconv.Itoa(port))
	c.unit = byte(unit)
	c.timeout = time.Duration(ms) * time.Millisecond
	return c, nil
}

// contextTransport uses the upstream Modbus packager/client with bounded TCP I/O.
// A fresh connection belongs to each Discover/Collect and is closed on cancellation.
type contextTransport struct {
	conn    net.Conn
	ctx     context.Context
	timeout time.Duration
}

func (t *contextTransport) Send(req []byte) ([]byte, error) {
	if err := t.ctx.Err(); err != nil {
		return nil, err
	}
	deadline := time.Now().Add(t.timeout)
	if d, ok := t.ctx.Deadline(); ok && d.Before(deadline) {
		deadline = d
	}
	if err := t.conn.SetDeadline(deadline); err != nil {
		return nil, err
	}
	for len(req) > 0 {
		n, err := t.conn.Write(req)
		if err != nil {
			return nil, err
		}
		if n == 0 {
			return nil, io.ErrShortWrite
		}
		req = req[n:]
	}
	header := make([]byte, 7)
	if _, err := io.ReadFull(t.conn, header); err != nil {
		return nil, err
	}
	length := int(binary.BigEndian.Uint16(header[4:6]))
	if length < 3 || length > 254 {
		return nil, fmt.Errorf("invalid Modbus MBAP length %d", length)
	}
	result := make([]byte, 6+length)
	copy(result, header)
	if _, err := io.ReadFull(t.conn, result[7:]); err != nil {
		return nil, err
	}
	if result[7] != 3 && result[7] != 0x83 {
		return nil, fmt.Errorf("unexpected Modbus response function 0x%02x", result[7])
	}
	if result[7] == 0x83 && len(result) != 9 {
		return nil, errors.New("invalid Modbus exception response length")
	}
	return result, nil
}

type registerReader struct {
	client  modbus.Client
	maxRead int
}

func (r registerReader) read(address, count int) ([]uint16, error) {
	if address < 0 || count < 1 || address+count > 65536 {
		return nil, errors.New("register range exceeds 16-bit Modbus address space")
	}
	regs := make([]uint16, 0, count)
	for count > 0 {
		n := min(count, r.maxRead)
		data, err := r.client.ReadHoldingRegisters(uint16(address), uint16(n))
		if err != nil {
			return nil, fmt.Errorf("FC03 address %d count %d: %w", address, n, err)
		}
		if len(data) != n*2 {
			return nil, fmt.Errorf("FC03 address %d: expected %d bytes, got %d", address, n*2, len(data))
		}
		for i := 0; i < len(data); i += 2 {
			regs = append(regs, binary.BigEndian.Uint16(data[i:i+2]))
		}
		address += n
		count -= n
	}
	return regs, nil
}

type modelBlock struct {
	ID     int
	Values map[string]any
}
type sunDevice struct {
	unit    byte
	models  []modelBlock
	unknown []int
	base    int
}

func (d sunDevice) id() string             { return fmt.Sprintf("unit-%d", d.unit) }
func (d sunDevice) common() map[string]any { return d.models[0].Values }
func (d sunDevice) device() Device {
	c := d.common()
	manufacturer, _ := c["Mn"].(string)
	model, _ := c["Md"].(string)
	name := strings.TrimSpace(manufacturer + " " + model)
	if name == "" {
		name = "SunSpec " + d.id()
	}
	ids := []int{}
	for _, m := range d.models {
		ids = append(ids, m.ID)
	}
	return Device{ID: d.id(), Name: name, Description: fmt.Sprintf("SunSpec Modbus TCP; unit=%d; base=%d; models=%v; skipped=%v; serial=%v", d.unit, d.base, ids, d.unknown, c["SN"])}
}
func readSunDevice(ctx context.Context, cfg map[string]any) (sunDevice, error) {
	var d sunDevice
	c, err := parseAccess(cfg)
	if err != nil {
		return d, err
	}
	if err = ctx.Err(); err != nil {
		return d, err
	}
	conn, err := (&net.Dialer{Timeout: c.timeout}).DialContext(ctx, "tcp", c.address)
	if err != nil {
		return d, fmt.Errorf("connect Modbus TCP: %w", err)
	}
	defer conn.Close()
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stop()
	packager := modbus.NewTCPClientHandler(c.address)
	packager.SlaveId = c.unit
	r := registerReader{modbus.NewClient2(packager, &contextTransport{conn, ctx, c.timeout}), c.maxRead}
	d, err = scanModels(r, c)
	if ctx.Err() != nil {
		return sunDevice{}, ctx.Err()
	}
	return d, err
}
func scanModels(r registerReader, c accessConfig) (sunDevice, error) {
	d := sunDevice{unit: c.unit}
	bases := []int{40000, 0, 50000}
	if c.base >= 0 {
		bases = []int{c.base}
	}
	found := false
	for _, base := range bases {
		sig, err := r.read(base, 2)
		if err != nil {
			var ex *modbus.ModbusError
			if errors.As(err, &ex) && (ex.ExceptionCode == 2 || ex.ExceptionCode == 3) {
				continue
			}
			return d, err
		}
		if sig[0] == 0x5375 && sig[1] == 0x6e53 {
			d.base = base
			found = true
			break
		}
	}
	if !found {
		return d, errors.New("SunS signature not found at configured/candidate zero-based addresses")
	}
	address := d.base + 2
	supported := 0
	for index := 0; index < 128; index++ {
		header, err := r.read(address, 2)
		if err != nil {
			return d, fmt.Errorf("model chain header: %w", err)
		}
		id, length := int(header[0]), int(header[1])
		if id == 65535 {
			if length != 0 || index == 0 {
				return d, errors.New("invalid SunSpec end marker")
			}
			if supported == 0 {
				return d, errors.New("no supported telemetry models (only common/unknown models)")
			}
			return d, nil
		}
		if length == 0 || address+2+length > 65534 {
			return d, errors.New("invalid SunSpec model length or missing room for end marker")
		}
		if index == 0 && id != 1 {
			return d, errors.New("SunSpec first model must be common model 1")
		}
		if index > 0 && id == 1 {
			return d, errors.New("duplicate common model in SunSpec chain")
		}
		def, known := definitions[id]
		if known {
			// Common DA and Pad may be absent on existing 65-register devices.
			minimum := def.length()
			if id == 1 {
				minimum = 65
			}
			if length < minimum {
				return d, fmt.Errorf("model %d length %d is shorter than required %d", id, length, minimum)
			}
			// Read only the defined area, but advance by the advertised model length.
			regs, err := r.read(address+2, min(length, def.length()))
			if err != nil {
				return d, fmt.Errorf("model %d: %w", id, err)
			}
			values, err := decodeModel(def, regs)
			if err != nil {
				return d, fmt.Errorf("model %d: %w", id, err)
			}
			d.models = append(d.models, modelBlock{id, values})
			if id != 1 {
				supported++
			}
		} else {
			d.unknown = append(d.unknown, id)
		}
		address += 2 + length
	}
	return d, errors.New("SunSpec chain exceeds 128 models or lacks end marker")
}

func Discover(ctx context.Context, cfg map[string]any) ([]Device, error) {
	d, err := readSunDevice(ctx, cfg)
	if err != nil {
		return nil, err
	}
	return []Device{d.device()}, nil
}
func Collect(ctx context.Context, cfg map[string]any) (map[string]map[string]any, error) {
	d, err := readSunDevice(ctx, cfg)
	if err != nil {
		return nil, err
	}
	data := map[string]any{}
	occurrences := map[int]int{}
	for _, m := range d.models {
		occurrences[m.ID]++
		prefix := fmt.Sprintf("m%d_%d_", m.ID, occurrences[m.ID])
		for name, v := range m.Values {
			data[prefix+name] = v
		}
	}
	return map[string]map[string]any{d.id(): data}, nil
}
