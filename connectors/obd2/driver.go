package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"
)

// OBD-II service 01 uses the standard SAE J1979 PID response format. The ELM327
// is treated as a byte-stream command interpreter and each command ends at '>'.
func Schema() map[string]any {
	return map[string]any{"type": "object", "required": []any{"host"}, "properties": map[string]any{
		"host":       map[string]any{"type": "string", "title": "ELM327 TCP 地址", "description": "Wi-Fi/TCP ELM327 的主机名或 IP，例如 192.168.0.10"},
		"port":       map[string]any{"type": "integer", "title": "TCP 端口", "default": 35000, "minimum": 1, "maximum": 65535},
		"timeout_ms": map[string]any{"type": "integer", "title": "命令超时毫秒", "default": 3000, "minimum": 100, "maximum": 30000},
		"source_id":  map[string]any{"type": "string", "title": "接入点唯一编号", "description": "不同车辆接入点填写不同值，绑定后保持固定"},
	}}
}

type pidInfo struct {
	pid        byte
	name, unit string
	bytes      int
}

var standardPIDs = []pidInfo{
	{0x01, "mil_status", "status", 4}, {0x04, "engine_load_pct", "%", 1}, {0x05, "coolant_temp_c", "degC", 1},
	{0x0C, "engine_rpm", "rpm", 2}, {0x0D, "vehicle_speed_kmh", "km/h", 1}, {0x0F, "intake_air_temp_c", "degC", 1},
	{0x10, "maf_g_s", "g/s", 2}, {0x11, "throttle_pct", "%", 1}, {0x1F, "engine_run_time_s", "s", 2},
	{0x2F, "fuel_level_pct", "%", 1}, {0x42, "control_module_voltage_v", "V", 2}, {0x46, "ambient_air_temp_c", "degC", 1}, {0x5C, "engine_oil_temp_c", "degC", 1},
}

func Discover(ctx context.Context, cfg map[string]any) ([]Device, error) {
	s, err := connectELM(ctx, cfg)
	if err != nil {
		return nil, err
	}
	defer s.close()
	if _, err = s.init(ctx); err != nil {
		return nil, err
	}
	if _, err = s.supportedPIDs(ctx); err != nil {
		return nil, fmt.Errorf("read supported PIDs: %w", err)
	}
	host := value(cfg, "host")
	if host == "" {
		return nil, errors.New("host is required")
	}
	id := fmt.Sprintf("elm327-tcp:%s:%d", host, configInt(cfg, "port", 35000))
	return []Device{{ID: id, Name: "OBD-II Vehicle", Description: "ELM327 TCP, SAE J1979 service 01 current powertrain data"}}, nil
}

func Collect(ctx context.Context, cfg map[string]any) (map[string]map[string]any, error) {
	s, err := connectELM(ctx, cfg)
	if err != nil {
		return nil, err
	}
	defer s.close()
	if _, err = s.init(ctx); err != nil {
		return nil, err
	}
	supported, err := s.supportedPIDs(ctx)
	if err != nil {
		return nil, fmt.Errorf("read supported PIDs: %w", err)
	}
	values := map[string]any{}
	for _, p := range standardPIDs {
		if !supported[p.pid] {
			continue
		}
		data, e := s.requestPID(ctx, p.pid)
		if e != nil { // A previously advertised PID may be temporarily unavailable. Skip it.
			continue
		}
		if len(data) < p.bytes {
			continue
		}
		v := decodePID(p.pid, data)
		if v != nil {
			values[p.name] = v
		}
	}
	if len(values) == 0 {
		return nil, errors.New("vehicle returned no supported standard telemetry PIDs")
	}
	host := value(cfg, "host")
	id := fmt.Sprintf("elm327-tcp:%s:%d", host, configInt(cfg, "port", 35000))
	return map[string]map[string]any{id: values}, nil
}

func decodePID(pid byte, b []byte) any {
	a := int(b[0])
	switch pid {
	case 0x01:
		return map[string]any{"mil_on": a&0x80 != 0, "dtc_count": a & 0x7f}
	case 0x04, 0x11, 0x2f:
		return float64(a) * 100.0 / 255.0
	case 0x05, 0x0f, 0x46, 0x5c:
		return a - 40
	case 0x0c:
		return float64(a*256+int(b[1])) / 4
	case 0x0d:
		return a
	case 0x10:
		return float64(a*256+int(b[1])) / 100
	case 0x1f:
		return a*256 + int(b[1])
	case 0x42:
		return float64(a*256+int(b[1])) / 1000
	default:
		return nil
	}
}

type elmSession struct {
	conn    net.Conn
	r       *bufio.Reader
	timeout time.Duration
}

func connectELM(ctx context.Context, cfg map[string]any) (*elmSession, error) {
	host := value(cfg, "host")
	if host == "" {
		return nil, errors.New("host is required")
	}
	port := configInt(cfg, "port", 35000)
	if port < 1 || port > 65535 {
		return nil, errors.New("port must be 1..65535")
	}
	timeout := time.Duration(configInt(cfg, "timeout_ms", 3000)) * time.Millisecond
	d := net.Dialer{Timeout: timeout}
	c, e := d.DialContext(ctx, "tcp", net.JoinHostPort(host, strconv.Itoa(port)))
	if e != nil {
		return nil, fmt.Errorf("connect ELM327 TCP %s:%d: %w", host, port, e)
	}
	return &elmSession{conn: c, r: bufio.NewReader(c), timeout: timeout}, nil
}
func (s *elmSession) close() { _ = s.conn.Close() }
func (s *elmSession) command(ctx context.Context, cmd string) (string, error) {
	deadline := time.Now().Add(s.timeout)
	if d, ok := ctx.Deadline(); ok && d.Before(deadline) {
		deadline = d
	}
	_ = s.conn.SetDeadline(deadline)
	if _, e := s.conn.Write([]byte(cmd + "\r")); e != nil {
		return "", e
	}
	var b strings.Builder
	for {
		ch, e := s.r.ReadByte()
		if e != nil {
			return "", fmt.Errorf("ELM command %s response: %w", cmd, e)
		}
		if ch == '>' {
			break
		}
		if ch != '\r' && ch != '\n' && ch != 0 {
			b.WriteByte(ch)
		}
	}
	out := strings.TrimSpace(b.String())
	up := strings.ToUpper(out)
	if strings.Contains(up, "?") || strings.Contains(up, "UNABLE TO CONNECT") || strings.Contains(up, "BUS INIT: ERROR") {
		return out, fmt.Errorf("ELM command %s failed: %s", cmd, out)
	}
	return out, nil
}
func (s *elmSession) init(ctx context.Context) (string, error) {
	// ATZ may reboot the adapter and returns its banner before the prompt.
	if _, e := s.command(ctx, "ATZ"); e != nil {
		return "", e
	}
	for _, cmd := range []string{"ATE0", "ATL0", "ATS0", "ATH0", "ATSP0"} {
		if _, e := s.command(ctx, cmd); e != nil {
			return "", e
		}
	}
	return "", nil
}
func (s *elmSession) supportedPIDs(ctx context.Context) (map[byte]bool, error) {
	all := map[byte]bool{}
	base := byte(0)
	for _, start := range []byte{0x00, 0x20, 0x40, 0x60, 0x80, 0xa0, 0xc0} {
		data, e := s.requestPID(ctx, start)
		if e != nil {
			if start == 0 {
				return nil, e
			}
			break
		}
		if len(data) < 4 {
			return nil, fmt.Errorf("PID %02X support bitmap has %d bytes", start, len(data))
		}
		bits := uint32(data[0])<<24 | uint32(data[1])<<16 | uint32(data[2])<<8 | uint32(data[3])
		for i := 0; i < 32; i++ {
			if bits&(uint32(1)<<uint(31-i)) != 0 {
				all[start+byte(i)+1] = true
			}
		}
		base = start
		if bits&1 == 0 {
			break
		}
	}
	_ = base
	return all, nil
}
func (s *elmSession) requestPID(ctx context.Context, pid byte) ([]byte, error) {
	text, e := s.command(ctx, fmt.Sprintf("01%02X", pid))
	if e != nil {
		return nil, e
	}
	clean := strings.NewReplacer(" ", "", "\t", "", ":", "").Replace(strings.ToUpper(text))
	// Strip any ELM chatter and accept responses with optional CAN headers by
	// finding the service/PID marker in a hex stream.
	for i := 0; i+4 <= len(clean); i += 2 {
		if clean[i:i+4] == fmt.Sprintf("41%02X", pid) {
			payload := clean[i+4:]
			if len(payload)%2 != 0 {
				payload = payload[:len(payload)-1]
			}
			out := make([]byte, 0, len(payload)/2)
			for j := 0; j+2 <= len(payload); j += 2 {
				n, err := strconv.ParseUint(payload[j:j+2], 16, 8)
				if err != nil {
					break
				}
				out = append(out, byte(n))
			}
			return out, nil
		}
	}
	return nil, fmt.Errorf("no 41 %02X response (ELM: %s)", pid, text)
}
func configInt(m map[string]any, k string, def int) int {
	switch v := m[k].(type) {
	case int:
		return v
	case int64:
		return int(v)
	case float64:
		return int(v)
	case string:
		if n, e := strconv.Atoi(v); e == nil {
			return n
		}
	}
	return def
}
