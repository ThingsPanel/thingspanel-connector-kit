package main

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"sort"
	"strconv"
	"time"

	"github.com/bluenviron/gomavlib/v3/pkg/dialect"
	"github.com/bluenviron/gomavlib/v3/pkg/dialects/common"
	"github.com/bluenviron/gomavlib/v3/pkg/frame"
	"github.com/bluenviron/gomavlib/v3/pkg/message"
)

// Each call opens a fresh, read-only sampling window. No stale cache or remote_id.
func Schema() map[string]any {
	return map[string]any{
		"type": "object", "title": "MAVLink 只读接入", "required": []string{"transport", "address"},
		"properties": map[string]any{
			"transport": map[string]any{"type": "string", "title": "接入方式", "enum": []string{"udp", "tcp"}, "default": "udp", "description": "udp 在本地监听；tcp 主动连接上游"},
			"address":   map[string]any{"type": "string", "title": "地址 host:port", "description": "UDP 例 0.0.0.0:14550；TCP 例 127.0.0.1:5760"},
			"sample_ms": map[string]any{"type": "integer", "title": "采样窗口（毫秒）", "minimum": 100, "maximum": 10000, "default": 3000},
		},
	}
}

type mavConfig struct {
	transport, address string
	window             time.Duration
}

func parseMAVConfig(cfg map[string]any) (mavConfig, error) {
	c := mavConfig{transport: value(cfg, "transport"), address: value(cfg, "address"), window: 3 * time.Second}
	if c.transport != "udp" && c.transport != "tcp" {
		return c, fmt.Errorf("transport must be udp or tcp")
	}
	host, port, err := net.SplitHostPort(c.address)
	if err != nil {
		return c, fmt.Errorf("address must be host:port: %w", err)
	}
	p, err := strconv.Atoi(port)
	if err != nil || p < 1 || p > 65535 || (c.transport == "tcp" && host == "") {
		return c, fmt.Errorf("address requires a valid numeric port and TCP requires a host")
	}
	if raw, ok := cfg["sample_ms"]; ok {
		var n float64
		switch v := raw.(type) {
		case float64:
			n = v
		case int:
			n = float64(v)
		default:
			return c, fmt.Errorf("sample_ms must be an integer")
		}
		if math.IsNaN(n) || math.IsInf(n, 0) || n != math.Trunc(n) || n < 100 || n > 10000 {
			return c, fmt.Errorf("sample_ms must be an integer from 100 to 10000")
		}
		c.window = time.Duration(n) * time.Millisecond
	}
	return c, nil
}

func Discover(ctx context.Context, cfg map[string]any) ([]Device, error) {
	readings, err := sampleMAV(ctx, cfg)
	if err != nil {
		return nil, err
	}
	devices := make([]Device, 0, len(readings))
	for id, data := range readings {
		devices = append(devices, Device{ID: id, Name: fmt.Sprintf("MAVLink 飞控 %v", data["system_id"]), Description: "只读 MAVLink 1/2 飞控心跳、电池和 GPS；system_id 必须在接入点内唯一"})
	}
	sort.Slice(devices, func(i, j int) bool { return devices[i].ID < devices[j].ID })
	return devices, nil
}

func Collect(ctx context.Context, cfg map[string]any) (map[string]map[string]any, error) {
	return sampleMAV(ctx, cfg)
}

type mavState struct {
	data      map[string]any
	groups    map[string][]string
	heartbeat bool
	peer      string
}

func sampleMAV(parent context.Context, cfg map[string]any) (map[string]map[string]any, error) {
	c, err := parseMAVConfig(cfg)
	if err != nil {
		return nil, err
	}
	if err := parent.Err(); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(parent, c.window)
	defer cancel()
	// Only these five standard messages are decoded and CRC-checked. Unknown IDs are ignored.
	rw := &dialect.ReadWriter{Dialect: &dialect.Dialect{Messages: []message.Message{
		&common.MessageHeartbeat{}, &common.MessageSysStatus{}, &common.MessageBatteryStatus{}, &common.MessageGpsRawInt{}, &common.MessageGlobalPositionInt{},
	}}}
	if err := rw.Initialize(); err != nil {
		return nil, err
	}
	states := map[byte]*mavState{}
	accept := func(f frame.Frame, peer string) error {
		if f.GetSystemID() == 0 || f.GetComponentID() == 0 {
			return nil
		}
		// Without a signing key we cannot authenticate signed traffic. Reject those frames.
		if v2, ok := f.(*frame.V2Frame); ok && (v2.IncompatibilityFlag != 0 || v2.Signature != nil) {
			return nil
		}
		if rw.GetMessage(f.GetMessage().GetID()) == nil {
			return nil
		}
		id := f.GetSystemID()
		s := states[id]
		if s == nil {
			s = &mavState{data: map[string]any{"system_id": int(id)}, groups: map[string][]string{}}
			states[id] = s
		}
		if hb, ok := f.GetMessage().(*common.MessageHeartbeat); ok {
			if f.GetComponentID() != 1 || hb.Autopilot == common.MAV_AUTOPILOT_INVALID || hb.Type == common.MAV_TYPE_GCS {
				return nil
			}
			if s.heartbeat && s.peer != peer {
				return fmt.Errorf("duplicate MAVLink system_id %d from multiple UDP peers", id)
			}
			s.heartbeat, s.peer = true, peer
			s.data["heartbeat_component_id"] = 1
			s.data["vehicle_type"] = int(hb.Type)
			s.data["autopilot"] = int(hb.Autopilot)
			s.data["base_mode"] = int(hb.BaseMode)
			s.data["custom_mode"] = hb.CustomMode
			s.data["system_status"] = int(hb.SystemStatus)
			s.data["armed"] = hb.BaseMode&common.MAV_MODE_FLAG_SAFETY_ARMED != 0
			s.data["heartbeat_received_at"] = time.Now().UTC().Format(time.RFC3339Nano)
			return nil
		}
		// Battery IDs are scoped by source component as required by MAVLink.
		if battery, ok := f.GetMessage().(*common.MessageBatteryStatus); ok {
			prefix := fmt.Sprintf("battery_c%d_%d_", f.GetComponentID(), battery.Id)
			s.replace(prefix, batteryValues(battery, prefix))
			return nil
		}
		// Other telemetry is accepted only from the primary autopilot component.
		if f.GetComponentID() != 1 {
			return nil
		}
		switch m := f.GetMessage().(type) {
		case *common.MessageSysStatus:
			d := map[string]any{}
			if m.VoltageBattery != 65535 {
				d["system_battery_voltage_v"] = float64(m.VoltageBattery) / 1000
			}
			if m.CurrentBattery != -1 {
				d["system_battery_current_a"] = float64(m.CurrentBattery) / 100
			}
			if m.BatteryRemaining >= 0 && m.BatteryRemaining <= 100 {
				d["system_battery_remaining_pct"] = int(m.BatteryRemaining)
			}
			s.replace("sys", d)
		case *common.MessageGpsRawInt:
			d := map[string]any{"gps_fix_type": int(m.FixType)}
			if m.SatellitesVisible != 255 {
				d["gps_satellites"] = int(m.SatellitesVisible)
			}
			if m.Eph != 65535 {
				d["gps_hdop"] = float64(m.Eph) / 100
			}
			if m.Epv != 65535 {
				d["gps_vdop"] = float64(m.Epv) / 100
			}
			if m.FixType >= 2 && validLocation(m.Lat, m.Lon) {
				d["gps_latitude_deg"], d["gps_longitude_deg"] = float64(m.Lat)/1e7, float64(m.Lon)/1e7
				if m.FixType >= 3 {
					d["gps_altitude_msl_m"] = float64(m.Alt) / 1000
				}
				if m.Vel != 65535 {
					d["gps_speed_mps"] = float64(m.Vel) / 100
				}
				if m.Cog < 36000 {
					d["gps_course_deg"] = float64(m.Cog) / 100
				}
			}
			s.replace("gps", d)
		case *common.MessageGlobalPositionInt:
			d := map[string]any{}
			if validLocation(m.Lat, m.Lon) {
				d["position_latitude_deg"], d["position_longitude_deg"] = float64(m.Lat)/1e7, float64(m.Lon)/1e7
				d["position_altitude_msl_m"], d["position_relative_altitude_m"] = float64(m.Alt)/1000, float64(m.RelativeAlt)/1000
				d["velocity_north_mps"], d["velocity_east_mps"], d["velocity_down_mps"] = float64(m.Vx)/100, float64(m.Vy)/100, float64(m.Vz)/100
				if m.Hdg < 36000 {
					d["heading_deg"] = float64(m.Hdg) / 100
				}
			}
			s.replace("position", d)
		}
		return nil
	}
	if c.transport == "udp" {
		var conn net.PacketConn
		conn, err = (&net.ListenConfig{}).ListenPacket(ctx, "udp", c.address)
		if err == nil {
			defer conn.Close()
			stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
			defer stop()
			buf := make([]byte, 65535)
			for ctx.Err() == nil {
				var n int
				var peer net.Addr
				n, peer, err = conn.ReadFrom(buf)
				if err != nil {
					break
				}
				// UDP frames must be complete within one datagram; multiple frames per datagram are supported.
				r := &frame.Reader{BufByteReader: bufio.NewReader(bytes.NewReader(buf[:n])), DialectRW: rw}
				if err = r.Initialize(); err != nil {
					break
				}
				for ctx.Err() == nil {
					f, e := r.Read()
					if e != nil {
						if errors.Is(e, io.EOF) || errors.Is(e, io.ErrUnexpectedEOF) {
							break
						}
						var parse frame.ReadError
						if errors.As(e, &parse) {
							continue
						}
						break
					}
					if err = accept(f, peer.String()); err != nil {
						return nil, err
					}
				}
			}
		}
	} else {
		var conn net.Conn
		conn, err = (&net.Dialer{}).DialContext(ctx, "tcp", c.address)
		if err == nil {
			defer conn.Close()
			stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
			defer stop()
			r := &frame.Reader{BufByteReader: bufio.NewReader(conn), DialectRW: rw}
			if err = r.Initialize(); err == nil {
				for ctx.Err() == nil {
					var f frame.Frame
					f, err = r.Read()
					if err != nil {
						var parse frame.ReadError
						if errors.As(err, &parse) {
							continue
						}
						break
					}
					if err = accept(f, c.address); err != nil {
						return nil, err
					}
				}
			}
		}
	}
	if parent.Err() != nil {
		return nil, parent.Err()
	}
	if err != nil && ctx.Err() == nil && !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("MAVLink %s read: %w", c.transport, err)
	}
	result := map[string]map[string]any{}
	for id, s := range states {
		if s.heartbeat {
			result[fmt.Sprintf("mavlink-system-%d", id)] = s.data
		}
	}
	if len(result) == 0 {
		return nil, fmt.Errorf("no valid unsigned autopilot heartbeat (component 1) in sampling window")
	}
	return result, nil
}

func validLocation(lat, lon int32) bool {
	return lat >= -900000000 && lat <= 900000000 && lon >= -1800000000 && lon <= 1800000000
}

// Replace a message group so a later unknown/no-fix reading clears earlier values.
func (s *mavState) replace(group string, values map[string]any) {
	for _, k := range s.groups[group] {
		delete(s.data, k)
	}
	keys := make([]string, 0, len(values))
	for k, v := range values {
		s.data[k] = v
		keys = append(keys, k)
	}
	s.groups[group] = keys
}

func batteryValues(m *common.MessageBatteryStatus, prefix string) map[string]any {
	d := map[string]any{}
	var voltage uint32
	present := false
	for _, v := range m.Voltages {
		if v != 65535 {
			voltage += uint32(v)
			present = true
		}
	}
	for _, v := range m.VoltagesExt {
		if v != 0 {
			voltage += uint32(v)
			present = true
		}
	}
	if present {
		d[prefix+"voltage_v"] = float64(voltage) / 1000
	}
	if m.CurrentBattery != -1 {
		d[prefix+"current_a"] = float64(m.CurrentBattery) / 100
	}
	if m.BatteryRemaining >= 0 && m.BatteryRemaining <= 100 {
		d[prefix+"remaining_pct"] = int(m.BatteryRemaining)
	}
	if m.Temperature != 32767 {
		d[prefix+"temperature_c"] = float64(m.Temperature) / 100
	}
	if m.CurrentConsumed >= 0 {
		d[prefix+"consumed_mah"] = m.CurrentConsumed
	}
	if m.EnergyConsumed >= 0 {
		d[prefix+"consumed_wh"] = float64(m.EnergyConsumed) / 36
	}
	if m.TimeRemaining > 0 {
		d[prefix+"remaining_s"] = m.TimeRemaining
	}
	return d
}
