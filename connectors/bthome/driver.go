package main

import (
	"bufio"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net"
	"strings"
	"time"

	"github.com/godbus/dbus/v5"
)

const bthomeUUID = "0000fcd2-0000-1000-8000-00805f9b34fb"

var scanAdvertisements = scanBTHome

func Schema() map[string]any {
	return map[string]any{"type": "object", "title": "BTHome 蓝牙接入点", "properties": map[string]any{
		"bridge_address": map[string]any{"type": "string", "title": "远程广播桥地址（可选）", "description": "TCP bridge host:port，逐行输出包含 address、name、service_data_hex 的 BLE 广播 JSON；留空使用本机 BlueZ"},
		"adapter":        map[string]any{"type": "string", "title": "BlueZ 蓝牙适配器", "default": "hci0", "description": "Linux BlueZ 适配器名称，例如 hci0"},
		"scan_seconds":   map[string]any{"type": "integer", "title": "每次扫描时长（秒）", "default": 5, "minimum": 1, "maximum": 30},
	}}
}

func Discover(ctx context.Context, cfg map[string]any) ([]Device, error) {
	packets, err := scanAdvertisements(ctx, cfg)
	if err != nil {
		return nil, err
	}
	devices := make([]Device, 0, len(packets))
	for id, p := range packets {
		name := p.name
		if name == "" {
			name = "BTHome " + id
		}
		devices = append(devices, Device{ID: id, Name: name, Description: "BTHome v2 BLE 广播，地址 " + id})
	}
	return devices, nil
}

func Collect(ctx context.Context, cfg map[string]any) (map[string]map[string]any, error) {
	packets, err := scanAdvertisements(ctx, cfg)
	if err != nil {
		return nil, err
	}
	out := make(map[string]map[string]any, len(packets))
	for id, p := range packets {
		values, err := decodeBTHomeV2(p.data)
		if err != nil {
			continue
		}
		if len(values) != 0 {
			out[id] = values
		}
	}
	return out, nil
}

type advertisement struct {
	name string
	data []byte
}

// scanBTHome uses BlueZ's system D-Bus API, so it needs a Linux host with
// bluetoothd and permission to access the system bus and adapter.
func scanBTHome(ctx context.Context, cfg map[string]any) (map[string]advertisement, error) {
	if addr := stringValue(cfg["bridge_address"]); addr != "" {
		return scanBridge(ctx, addr)
	}
	adapter := stringValue(cfg["adapter"])
	if adapter == "" {
		adapter = "hci0"
	}
	if strings.Contains(adapter, "/") || strings.Contains(adapter, "..") {
		return nil, errors.New("adapter must be a BlueZ adapter name such as hci0")
	}
	seconds := 5
	switch n := cfg["scan_seconds"].(type) {
	case int:
		seconds = n
	case int64:
		seconds = int(n)
	case float64:
		seconds = int(n)
	}
	if seconds < 1 || seconds > 30 {
		return nil, errors.New("scan_seconds must be between 1 and 30")
	}
	conn, err := dbus.SystemBus()
	if err != nil {
		return nil, fmt.Errorf("connect to system D-Bus: %w", err)
	}
	defer conn.Close()
	path := dbus.ObjectPath("/org/bluez/" + adapter)
	obj := conn.Object("org.bluez", path)
	if err := obj.Call("org.bluez.Adapter1.SetDiscoveryFilter", 0, map[string]any{"Transport": "le", "DuplicateData": true}).Err; err != nil {
		return nil, fmt.Errorf("set BlueZ LE discovery filter on %s: %w", adapter, err)
	}
	if err := obj.Call("org.bluez.Adapter1.StartDiscovery", 0).Err; err != nil {
		return nil, fmt.Errorf("start BlueZ discovery on %s: %w", adapter, err)
	}
	defer obj.Call("org.bluez.Adapter1.StopDiscovery", 0)
	timer := time.NewTimer(time.Duration(seconds) * time.Second)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-timer.C:
	}
	var managed map[dbus.ObjectPath]map[string]map[string]dbus.Variant
	if err := conn.Object("org.bluez", "/").Call("org.freedesktop.DBus.ObjectManager.GetManagedObjects", 0).Store(&managed); err != nil {
		return nil, fmt.Errorf("read BlueZ advertisements: %w", err)
	}
	out := map[string]advertisement{}
	for objPath, interfaces := range managed {
		if !strings.HasPrefix(string(objPath), string(path)+"/dev_") {
			continue
		}
		props, ok := interfaces["org.bluez.Device1"]
		if !ok {
			continue
		}
		serviceMap, ok := props["ServiceData"].Value().(map[string]dbus.Variant)
		if !ok {
			continue
		}
		for uuid, raw := range serviceMap {
			if !strings.EqualFold(uuid, bthomeUUID) {
				continue
			}
			data, ok := raw.Value().([]byte)
			if !ok {
				continue
			}
			addr := variantString(props["Address"])
			if addr == "" {
				continue
			}
			name := variantString(props["Name"])
			if name == "" {
				name = variantString(props["Alias"])
			}
			out[strings.ToUpper(addr)] = advertisement{name: name, data: append([]byte(nil), data...)}
		}
	}
	return out, nil
}

// scanBridge accepts newline-delimited records containing actual BLE ServiceData bytes.
func scanBridge(ctx context.Context, addr string) (map[string]advertisement, error) {
	d := net.Dialer{Timeout: 3 * time.Second}
	c, err := d.DialContext(ctx, "tcp", addr)
	if err != nil {
		return nil, fmt.Errorf("connect broadcast bridge: %w", err)
	}
	defer c.Close()
	stop := context.AfterFunc(ctx, func() { c.Close() })
	defer stop()
	deadline := time.Now().Add(3 * time.Second)
	if end, ok := ctx.Deadline(); ok && end.Before(deadline) {
		deadline = end
	}
	_ = c.SetReadDeadline(deadline)
	out := map[string]advertisement{}
	sc := bufio.NewScanner(c)
	sc.Buffer(make([]byte, 1024), 65536)
	for sc.Scan() {
		var rec struct {
			Address string `json:"address"`
			Name    string `json:"name"`
			Data    string `json:"service_data_hex"`
		}
		if err := json.Unmarshal(sc.Bytes(), &rec); err != nil {
			return nil, err
		}
		b, err := hex.DecodeString(rec.Data)
		if err != nil {
			return nil, err
		}
		mac, err := net.ParseMAC(rec.Address)
		if err != nil || len(mac) != 6 {
			return nil, fmt.Errorf("invalid bridge BLE address %q", rec.Address)
		}
		if _, err := decodeBTHomeV2(b); err != nil {
			return nil, fmt.Errorf("bridge device %s: %w", rec.Address, err)
		}
		out[strings.ToUpper(mac.String())] = advertisement{name: rec.Name, data: b}
		if len(out) > 4096 {
			return nil, errors.New("bridge snapshot exceeds 4096 devices")
		}
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	return out, nil
}

func stringValue(v any) string            { s, _ := v.(string); return strings.TrimSpace(s) }
func variantString(v dbus.Variant) string { s, _ := v.Value().(string); return strings.TrimSpace(s) }

type objectSpec struct {
	name    string
	size    int
	signed  bool
	factor  float64
	text    bool
	raw     bool
	boolean bool
}

var objectSpecs = map[byte]objectSpec{
	0x00: {"packet_id", 1, false, 1, false, false, false}, 0x01: {"battery", 1, false, 1, false, false, false},
	0x02: {"temperature", 2, true, .01, false, false, false}, 0x03: {"humidity", 2, false, .01, false, false, false},
	0x04: {"pressure", 3, false, .01, false, false, false}, 0x05: {"illuminance", 3, false, .01, false, false, false},
	0x08: {"dewpoint", 2, true, .01, false, false, false}, 0x09: {"count", 1, false, 1, false, false, false},
	0x0b: {"power", 3, false, .01, false, false, false}, 0x0c: {"voltage", 2, false, .001, false, false, false},
	0x12: {"co2", 2, false, 1, false, false, false}, 0x13: {"tvoc", 2, false, 1, false, false, false},
	0x14: {"moisture", 2, false, .01, false, false, false}, 0x2e: {"humidity", 1, false, 1, false, false, false}, 0x2f: {"moisture", 1, false, 1, false, false, false},
	0x15: {"battery_low", 1, false, 1, false, false, true}, 0x16: {"battery_charging", 1, false, 1, false, false, true},
	0x17: {"carbon_monoxide", 1, false, 1, false, false, true}, 0x18: {"cold", 1, false, 1, false, false, true},
	0x19: {"connectivity", 1, false, 1, false, false, true}, 0x1a: {"door", 1, false, 1, false, false, true},
	0x1b: {"garage_door", 1, false, 1, false, false, true}, 0x1c: {"gas_detected", 1, false, 1, false, false, true},
	0x0f: {"boolean", 1, false, 1, false, false, true}, 0x1d: {"heat", 1, false, 1, false, false, true},
	0x23: {"occupancy", 1, false, 1, false, false, true}, 0x11: {"opening", 1, false, 1, false, false, true},
	0x24: {"plug", 1, false, 1, false, false, true}, 0x10: {"power_on", 1, false, 1, false, false, true},
	0x25: {"presence", 1, false, 1, false, false, true}, 0x26: {"problem", 1, false, 1, false, false, true},
	0x27: {"running", 1, false, 1, false, false, true}, 0x28: {"safety", 1, false, 1, false, false, true},
	0x29: {"smoke", 1, false, 1, false, false, true}, 0x2a: {"sound", 1, false, 1, false, false, true},
	0x2b: {"tamper", 1, false, 1, false, false, true}, 0x2c: {"vibration", 1, false, 1, false, false, true},
	0x40: {"distance_mm", 2, false, 1, false, false, false}, 0x41: {"distance_m", 2, false, .1, false, false, false},
	0x43: {"current", 2, false, .001, false, false, false}, 0x44: {"speed", 2, false, .01, false, false, false},
	0x45: {"temperature", 2, true, .1, false, false, false}, 0x46: {"uv_index", 1, false, .1, false, false, false},
	0x4a: {"voltage", 2, false, .1, false, false, false}, 0x50: {"timestamp", 4, false, 1, false, false, false},
	0x51: {"acceleration", 2, false, .001, false, false, false}, 0x52: {"gyroscope", 2, false, .001, false, false, false},
	0x53: {"text", 0, false, 1, true, false, false}, 0x54: {"raw", 0, false, 1, false, true, false},
	0x57: {"temperature", 1, true, 1, false, false, false}, 0x58: {"temperature", 1, true, .35, false, false, false},
	0x5d: {"current", 2, true, .001, false, false, false}, 0x5e: {"direction", 2, false, .01, false, false, false},
	0x5f: {"precipitation", 2, false, .1, false, false, false}, 0x60: {"channel", 1, false, 1, false, false, false},
	0x61: {"rotational_speed", 2, false, 1, false, false, false}, 0x64: {"light_level", 1, false, 1, false, false, false},
	0x65: {"settings_revision", 1, false, 1, false, false, false}, 0x66: {"frequency", 2, false, .01, false, false, false}, 0x67: {"progress", 1, false, 1, false, false, false},
}

func decodeBTHomeV2(data []byte) (map[string]any, error) {
	if len(data) < 1 {
		return nil, errors.New("missing device information byte")
	}
	info := data[0]
	if info&1 != 0 {
		return nil, errors.New("encrypted BTHome v2 advertisements are unsupported")
	}
	if (info>>5)&7 != 2 {
		return nil, fmt.Errorf("unsupported BTHome version %d", (info>>5)&7)
	}
	values := map[string]any{}
	counts := map[string]int{}
	for pos := 1; pos < len(data); {
		id := data[pos]
		pos++
		spec, ok := objectSpecs[id]
		if !ok {
			return nil, fmt.Errorf("unsupported BTHome object id 0x%02x", id)
		}
		n := spec.size
		if spec.text || spec.raw {
			if pos >= len(data) {
				return nil, fmt.Errorf("object 0x%02x missing variable length", id)
			}
			n = int(data[pos])
			pos++
		}
		if len(data)-pos < n {
			return nil, fmt.Errorf("object 0x%02x truncated: need %d bytes", id, n)
		}
		b := data[pos : pos+n]
		pos += n
		var value any
		switch {
		case spec.text:
			value = string(b)
		case spec.raw:
			value = hex.EncodeToString(b)
		case spec.boolean:
			if b[0] > 1 {
				return nil, fmt.Errorf("object 0x%02x boolean must be 0 or 1", id)
			}
			value = b[0] == 1
		default:
			var u uint64
			for i := len(b) - 1; i >= 0; i-- {
				u = u<<8 | uint64(b[i])
			}
			f := float64(u)
			if spec.signed {
				bits := uint(len(b) * 8)
				if u&(uint64(1)<<(bits-1)) != 0 {
					f = float64(int64(u | (^uint64(0) << bits)))
				}
			}
			f *= spec.factor
			f = math.Round(f*1_000_000) / 1_000_000
			if math.Trunc(f) == f {
				value = int64(f)
			} else {
				value = f
			}
		}
		counts[spec.name]++
		key := spec.name
		if counts[key] > 1 {
			key = fmt.Sprintf("%s_%d", key, counts[key])
		}
		values[key] = value
	}
	return values, nil
}
