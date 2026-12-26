package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	neturl "net/url"
	"sort"
	"strings"
	"time"

	native "github.com/ThingsPanel/thingspanel-connector-kit/connectors/ble-gatt/internal/bluez"
)

type characteristic struct {
	UUID        string  `json:"uuid"`
	Name        string  `json:"name"`
	Type        string  `json:"type"`
	Scale       float64 `json:"scale"`
	ByteOffset  int     `json:"byte_offset"`
	ValueOffset float64 `json:"value_offset"`
	Endian      string  `json:"endian"`
}

type bleDevice struct{ ID, Name, Description string }

// bleClient isolates the BlueZ boundary so the complete driver can be tested offline.
type bleClient interface {
	discover(context.Context, string, time.Duration) ([]bleDevice, error)
	read(context.Context, string, []characteristic) (map[string]any, error)
}

var makeBLEClient = newBLEClient

func Schema() map[string]any {
	return map[string]any{"type": "object", "required": []string{"adapter", "characteristics"}, "properties": map[string]any{
		"adapter":           map[string]any{"type": "string", "title": "BlueZ 适配器", "default": "hci0", "description": "Linux BlueZ 的适配器名，例如 hci0"},
		"bridge_url":        map[string]any{"type": "string", "title": "远端 BLE 网关地址", "description": "留空使用本机 BlueZ；例如 http://sim-ble-gatt:8080"},
		"bridge_token":      map[string]any{"type": "string", "title": "远端网关令牌", "writeOnly": true},
		"bridge_timeout_ms": map[string]any{"type": "integer", "title": "远端网关超时毫秒", "default": 5000, "minimum": 100, "maximum": 30000},
		"scan_seconds":      map[string]any{"type": "integer", "title": "扫描时长（秒）", "default": 5, "minimum": 1, "maximum": 60},
		"address":           map[string]any{"type": "string", "title": "目标设备地址", "description": "留空时发现适配器可见的全部 BLE 设备"},
		"characteristics": map[string]any{"type": "array", "title": "读取的 GATT 特征", "minItems": 1, "items": map[string]any{"type": "object", "required": []string{"uuid", "name"}, "properties": map[string]any{
			"uuid": map[string]any{"type": "string", "title": "特征 UUID"}, "name": map[string]any{"type": "string", "title": "遥测字段名"},
			"type":  map[string]any{"type": "string", "enum": []string{"uint8", "int8", "uint16", "int16", "uint32", "int32", "uint64", "int64", "float32", "float64", "bool", "string", "hex"}, "default": "uint16"},
			"scale": map[string]any{"type": "number", "default": 1}, "byte_offset": map[string]any{"type": "integer", "default": 0, "minimum": 0}, "value_offset": map[string]any{"type": "number", "default": 0}, "endian": map[string]any{"type": "string", "enum": []string{"little", "big"}, "default": "little"},
		}}},
	}}
}

func Discover(ctx context.Context, cfg map[string]any) ([]Device, error) {
	adapter := stringValue(cfg["adapter"])
	if adapter == "" {
		adapter = "hci0"
	}
	seconds := intValue(cfg["scan_seconds"], 5)
	if seconds < 1 || seconds > 60 {
		return nil, fmt.Errorf("scan_seconds must be between 1 and 60")
	}
	client, err := clientFor(cfg)
	if err != nil {
		return nil, err
	}
	devices, err := client.discover(ctx, adapter, time.Duration(seconds)*time.Second)
	if err != nil {
		return nil, err
	}
	filter := strings.ToUpper(strings.TrimSpace(stringValue(cfg["address"])))
	out := make([]Device, 0, len(devices))
	seen := map[string]bool{}
	for _, d := range devices {
		id := strings.ToUpper(strings.TrimSpace(d.ID))
		if id == "" || (filter != "" && id != filter) || seen[id] {
			continue
		}
		seen[id] = true
		name := d.Name
		if strings.TrimSpace(name) == "" {
			name = id
		}
		out = append(out, Device{ID: id, Name: name, Description: d.Description})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

func Collect(ctx context.Context, cfg map[string]any) (map[string]map[string]any, error) {
	chars, err := parseCharacteristics(cfg["characteristics"])
	if err != nil {
		return nil, err
	}
	if len(chars) == 0 {
		return nil, errors.New("at least one GATT characteristic is required")
	}
	adapter := stringValue(cfg["adapter"])
	if adapter == "" {
		adapter = "hci0"
	}
	// A short refresh scan makes current adapter objects available without
	// turning the configured interactive discovery delay into every poll's cost.
	client, err := clientFor(cfg)
	if err != nil {
		return nil, err
	}
	devices, err := client.discover(ctx, adapter, time.Second)
	if err != nil {
		return nil, err
	}
	filter := strings.ToUpper(strings.TrimSpace(stringValue(cfg["address"])))
	out := make(map[string]map[string]any)
	for _, dev := range devices {
		id := strings.ToUpper(dev.ID)
		if filter != "" && id != filter {
			continue
		}
		values, e := client.read(ctx, id, chars)
		if e != nil {
			return nil, fmt.Errorf("read BLE device %s: %w", id, e)
		}
		out[id] = values
	}
	return out, nil
}

func clientFor(cfg map[string]any) (bleClient, error) {
	url := strings.TrimRight(strings.TrimSpace(stringValue(cfg["bridge_url"])), "/")
	if url == "" {
		return makeBLEClient(), nil
	}
	parsed, parseErr := neturl.Parse(url)
	if parseErr != nil || parsed.Host == "" || parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return nil, errors.New("bridge_url must use http:// or https://")
	}
	timeout := intValue(cfg["bridge_timeout_ms"], 5000)
	if timeout < 100 || timeout > 30000 {
		return nil, errors.New("bridge_timeout_ms must be 100..30000")
	}
	return &remoteBLE{base: url, token: stringValue(cfg["bridge_token"]), http: &http.Client{Timeout: time.Duration(timeout) * time.Millisecond, CheckRedirect: func(*http.Request, []*http.Request) error { return errors.New("bridge redirects are disabled") }}}, nil
}

type remoteBLE struct {
	base, token string
	http        *http.Client
}

func (r *remoteBLE) request(ctx context.Context, path string, body any, out any) error {
	b, _ := json.Marshal(body)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, r.base+path, bytes.NewReader(b))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	if r.token != "" {
		req.Header.Set("Authorization", "Bearer "+r.token)
	}
	resp, err := r.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("BLE bridge %s returned %s", path, resp.Status)
	}
	return json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(out)
}
func (r *remoteBLE) discover(ctx context.Context, adapter string, d time.Duration) ([]bleDevice, error) {
	var v struct {
		Devices []bleDevice `json:"devices"`
	}
	err := r.request(ctx, "/v1/discover", map[string]any{"adapter": adapter, "scan_ms": d.Milliseconds()}, &v)
	return v.Devices, err
}
func (r *remoteBLE) read(ctx context.Context, id string, cs []characteristic) (map[string]any, error) {
	var v struct {
		Raw map[string][]byte `json:"raw"`
	}
	err := r.request(ctx, "/v1/read", map[string]any{"address": id, "uuids": characteristicUUIDs(cs)}, &v)
	if err != nil {
		return nil, err
	}
	return decodeRaw(v.Raw, cs)
}

func characteristicUUIDs(cs []characteristic) []string {
	out := make([]string, 0, len(cs))
	for _, c := range cs {
		out = append(out, c.UUID)
	}
	return out
}

func parseCharacteristics(raw any) ([]characteristic, error) {
	var rows []any
	switch v := raw.(type) {
	case []any:
		rows = v
	case []map[string]any:
		for _, m := range v {
			rows = append(rows, m)
		}
	case nil:
		return nil, nil
	default:
		return nil, errors.New("characteristics must be an array")
	}
	out := make([]characteristic, 0, len(rows))
	names := map[string]bool{}
	for i, rawRow := range rows {
		m, ok := rawRow.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("characteristics[%d] must be an object", i)
		}
		c := characteristic{UUID: strings.ToLower(strings.TrimSpace(stringValue(m["uuid"]))), Name: strings.TrimSpace(stringValue(m["name"])), Type: strings.ToLower(stringValue(m["type"])), Scale: numberValue(m["scale"], 1), ByteOffset: intValue(m["byte_offset"], 0), ValueOffset: numberValue(m["value_offset"], 0), Endian: strings.ToLower(stringValue(m["endian"]))}
		if c.UUID == "" || c.Name == "" {
			return nil, fmt.Errorf("characteristics[%d] requires uuid and name", i)
		}
		if names[c.Name] {
			return nil, fmt.Errorf("duplicate telemetry name %q", c.Name)
		}
		names[c.Name] = true
		if c.Type == "" {
			c.Type = "uint16"
		}
		if c.Endian == "" {
			c.Endian = "little"
		}
		if !validType(c.Type) {
			return nil, fmt.Errorf("unsupported characteristic type %q", c.Type)
		}
		if c.Endian != "little" && c.Endian != "big" {
			return nil, fmt.Errorf("unsupported endian %q", c.Endian)
		}
		out = append(out, c)
	}
	return out, nil
}

func validType(t string) bool {
	switch t {
	case "uint8", "int8", "uint16", "int16", "uint32", "int32", "uint64", "int64", "float32", "float64", "bool", "string", "hex":
		return true
	}
	return false
}

func decodeValue(raw []byte, c characteristic) (any, error) {
	if c.ByteOffset < 0 || c.ByteOffset > len(raw) {
		return nil, errors.New("offset out of range")
	}
	raw = raw[c.ByteOffset:]
	if c.Type == "string" {
		return strings.TrimRight(string(raw), "\x00"), nil
	}
	if c.Type == "hex" {
		return hex.EncodeToString(raw), nil
	}
	if c.Type == "bool" {
		if len(raw) < 1 {
			return nil, errors.New("value too short for bool")
		}
		return raw[0] != 0, nil
	}
	order := binary.ByteOrder(binary.LittleEndian)
	if c.Endian == "big" {
		order = binary.BigEndian
	}
	var n float64
	switch c.Type {
	case "uint8":
		if len(raw) < 1 {
			return nil, errors.New("value too short")
		}
		n = float64(raw[0])
	case "int8":
		if len(raw) < 1 {
			return nil, errors.New("value too short")
		}
		n = float64(int8(raw[0]))
	case "uint16":
		if len(raw) < 2 {
			return nil, errors.New("value too short")
		}
		n = float64(order.Uint16(raw))
	case "int16":
		if len(raw) < 2 {
			return nil, errors.New("value too short")
		}
		n = float64(int16(order.Uint16(raw)))
	case "uint32":
		if len(raw) < 4 {
			return nil, errors.New("value too short")
		}
		n = float64(order.Uint32(raw))
	case "int32":
		if len(raw) < 4 {
			return nil, errors.New("value too short")
		}
		n = float64(int32(order.Uint32(raw)))
	case "uint64":
		if len(raw) < 8 {
			return nil, errors.New("value too short")
		}
		n = float64(order.Uint64(raw))
	case "int64":
		if len(raw) < 8 {
			return nil, errors.New("value too short")
		}
		n = float64(int64(order.Uint64(raw)))
	case "float32":
		if len(raw) < 4 {
			return nil, errors.New("value too short")
		}
		n = float64(math.Float32frombits(order.Uint32(raw)))
	case "float64":
		if len(raw) < 8 {
			return nil, errors.New("value too short")
		}
		n = math.Float64frombits(order.Uint64(raw))
	}
	return n*c.Scale + c.ValueOffset, nil
}

type bluezClient struct{}

func (bluezClient) discover(ctx context.Context, adapter string, d time.Duration) ([]bleDevice, error) {
	devices, err := (native.Client{}).Discover(ctx, adapter, d)
	out := make([]bleDevice, 0, len(devices))
	for _, d := range devices {
		out = append(out, bleDevice{ID: d.ID, Name: d.Name, Description: d.Description})
	}
	return out, err
}
func (bluezClient) read(ctx context.Context, address string, cs []characteristic) (map[string]any, error) {
	uuids := make([]string, 0, len(cs))
	for _, c := range cs {
		uuids = append(uuids, c.UUID)
	}
	raw, err := (native.Client{}).Read(ctx, address, uuids)
	if err != nil {
		return nil, err
	}
	return decodeRaw(raw, cs)
}
func decodeRaw(raw map[string][]byte, cs []characteristic) (map[string]any, error) {
	out := map[string]any{}
	for _, c := range cs {
		b, ok := raw[c.UUID]
		if !ok {
			return nil, fmt.Errorf("bridge omitted GATT characteristic %s", c.UUID)
		}
		v, err := decodeValue(b, c)
		if err != nil {
			return nil, err
		}
		out[c.Name] = v
	}
	return out, nil
}
func stringValue(v any) string { s, _ := v.(string); return s }
func intValue(v any, def int) int {
	switch n := v.(type) {
	case int:
		return n
	case int64:
		return int(n)
	case float64:
		return int(n)
	case uint64:
		return int(n)
	}
	return def
}
func numberValue(v any, def float64) float64 {
	switch n := v.(type) {
	case float64:
		return n
	case int:
		return float64(n)
	case int64:
		return float64(n)
	}
	return def
}
