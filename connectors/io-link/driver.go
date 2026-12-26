package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

const maxResponseBytes = 1 << 20

type accessConfig struct {
	BaseURL   string        `json:"base_url"`
	Ports     []int         `json:"ports"`
	TimeoutMS int           `json:"timeout_ms"`
	Username  string        `json:"username"`
	Password  string        `json:"password"`
	Decoders  []portDecoder `json:"decoders"`
}

type portDecoder struct {
	Port          int     `json:"port"`
	IODDFile      string  `json:"iodd_file"`
	ProcessDataID string  `json:"process_data_id"`
	VendorID      int     `json:"vendor_id"`
	DeviceID      int     `json:"device_id"`
	BitLength     int     `json:"bit_length"`
	Fields        []Field `json:"fields"`
	layout        *Layout
}

// Schema has no source_id: the shared runtime adds it.
func Schema() map[string]any {
	integer := func(min, max int) map[string]any {
		return map[string]any{"type": "integer", "minimum": min, "maximum": max}
	}
	return map[string]any{
		"type": "object", "title": "ifm IO-Link 主站（IoT Core HTTP JSON）", "required": []string{"base_url"},
		"properties": map[string]any{
			"base_url":   map[string]any{"type": "string", "title": "IoT 接口地址", "description": "例如 http://192.168.1.250/；不是 PLC 现场总线接口"},
			"ports":      map[string]any{"type": "array", "title": "读取端口", "items": integer(1, 8), "uniqueItems": true, "minItems": 1, "maxItems": 8, "default": []int{1, 2, 3, 4}},
			"timeout_ms": map[string]any{"type": "integer", "title": "单次 HTTP 超时（毫秒）", "minimum": 100, "maximum": 30000, "default": 5000},
			"username":   map[string]any{"type": "string", "title": "IoT Core 用户名（安全模式）"},
			"password":   map[string]any{"type": "string", "format": "password", "title": "IoT Core 密码"},
			"decoders": map[string]any{"type": "array", "title": "各端口过程数据解析（可选）", "maxItems": 8, "items": map[string]any{
				"type": "object", "required": []string{"port"}, "properties": map[string]any{
					"port": integer(1, 8), "iodd_file": map[string]any{"type": "string", "title": "容器内 IODD XML 绝对路径"},
					"process_data_id": map[string]any{"type": "string", "title": "ProcessData id（多布局必填，需人工确认当前布局）"},
					"vendor_id":       integer(1, 65535), "device_id": integer(1, 16777215), "bit_length": integer(1, 256),
					"fields": map[string]any{"type": "array", "minItems": 1, "items": map[string]any{
						"type": "object", "required": []string{"name", "type", "bit_offset", "bit_length"}, "properties": map[string]any{
							"name":       map[string]any{"type": "string", "pattern": "^[A-Za-z][A-Za-z0-9_]*$"},
							"type":       map[string]any{"type": "string", "enum": []string{"UIntegerT", "IntegerT", "BooleanT", "Float32T"}},
							"bit_offset": integer(0, 255), "bit_length": integer(1, 64),
							"scale": map[string]any{"type": "number", "default": 1}, "offset": map[string]any{"type": "number", "default": 0},
						},
					}},
				},
			}},
		},
	}
}

func parseAccessConfig(cfg map[string]any) (accessConfig, error) {
	var c accessConfig
	b, err := json.Marshal(cfg)
	if err != nil {
		return c, fmt.Errorf("invalid configuration: %w", err)
	}
	if err = json.Unmarshal(b, &c); err != nil {
		return c, fmt.Errorf("invalid configuration: %w", err)
	}
	u, err := url.Parse(c.BaseURL)
	if err != nil || u.Hostname() == "" || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return c, errors.New("base_url must be an http(s) URL without credentials, query or fragment")
	}
	if len(c.Ports) == 0 {
		if _, supplied := cfg["ports"]; supplied {
			return c, errors.New("ports must not be empty")
		}
		c.Ports = []int{1, 2, 3, 4}
	}
	ports := map[int]bool{}
	for _, p := range c.Ports {
		if p < 1 || p > 8 || ports[p] {
			return c, errors.New("ports must be unique integers in 1..8")
		}
		ports[p] = true
	}
	sort.Ints(c.Ports)
	if c.TimeoutMS == 0 {
		if _, supplied := cfg["timeout_ms"]; supplied {
			return c, errors.New("timeout_ms must be 100..30000")
		}
		c.TimeoutMS = 5000
	}
	if c.TimeoutMS < 100 || c.TimeoutMS > 30000 {
		return c, errors.New("timeout_ms must be 100..30000")
	}
	if c.Password != "" && c.Username == "" {
		return c, errors.New("username is required with password")
	}
	if c.Username != "" && u.Scheme != "https" {
		return c, errors.New("IoT Core authenticated access requires https")
	}
	seen := map[int]bool{}
	for i := range c.Decoders {
		d := &c.Decoders[i]
		if !ports[d.Port] || seen[d.Port] {
			return c, errors.New("decoder port must be selected and unique")
		}
		seen[d.Port] = true
		if d.IODDFile != "" {
			if len(d.Fields) != 0 || d.BitLength != 0 || d.VendorID != 0 || d.DeviceID != 0 {
				return c, errors.New("iodd_file cannot be combined with manual layout/identity")
			}
			d.layout, err = loadIODD(d.IODDFile, d.ProcessDataID)
		} else {
			if d.ProcessDataID != "" {
				return c, errors.New("process_data_id requires iodd_file")
			}
			d.layout = &Layout{VendorID: d.VendorID, DeviceID: d.DeviceID, BitLength: d.BitLength, Fields: d.Fields}
			err = d.layout.validate()
		}
		if err != nil {
			return c, fmt.Errorf("decoder port %d: %w", d.Port, err)
		}
	}
	return c, nil
}

type pointResult struct {
	Code int             `json:"code"`
	Data json.RawMessage `json:"data"`
}
type coreResponse struct {
	CID  *int                   `json:"cid"`
	Code int                    `json:"code"`
	Data map[string]pointResult `json:"data"`
}

// ifm uses an HTTP POST to the IoT endpoint; adr is a service in its JSON body.
func readPoints(ctx context.Context, c accessConfig, paths []string) (map[string]pointResult, error) {
	const cid = 4711
	reqBody := map[string]any{"code": "request", "cid": cid, "adr": "/getdatamulti", "data": map[string]any{"datatosend": paths}}
	if c.Username != "" {
		reqBody["auth"] = map[string]string{"user": base64.StdEncoding.EncodeToString([]byte(c.Username)), "passwd": base64.StdEncoding.EncodeToString([]byte(c.Password))}
	}
	body, _ := json.Marshal(reqBody)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.BaseURL, bytes.NewReader(body))
	if err != nil {
		return nil, errors.New("cannot create IoT Core request")
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	client := &http.Client{Timeout: time.Duration(c.TimeoutMS) * time.Millisecond, CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, errors.New("IoT Core HTTP request failed (network, TLS or timeout)")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("IoT Core HTTP status %d", resp.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes+1))
	if err != nil {
		return nil, errors.New("cannot read IoT Core response")
	}
	if len(b) > maxResponseBytes {
		return nil, errors.New("IoT Core response exceeds 1 MiB")
	}
	var reply coreResponse
	if err = json.Unmarshal(b, &reply); err != nil {
		return nil, errors.New("invalid IoT Core getdatamulti response")
	}
	if reply.CID == nil || *reply.CID != cid {
		return nil, errors.New("IoT Core response cid mismatch")
	}
	if reply.Code != 200 {
		return nil, fmt.Errorf("IoT Core diagnostic code %d", reply.Code)
	}
	if reply.Data == nil {
		return nil, errors.New("IoT Core response has no data")
	}
	out := make(map[string]pointResult, len(reply.Data))
	for k, v := range reply.Data {
		key := strings.TrimPrefix(k, "/")
		if _, exists := out[key]; exists {
			return nil, fmt.Errorf("duplicate IoT Core data point %s", key)
		}
		out[key] = v
	}
	return out, nil
}

func scalar(points map[string]pointResult, path string) (any, error) {
	r, ok := points[strings.TrimPrefix(path, "/")]
	if !ok {
		return nil, fmt.Errorf("missing data point %s", path)
	}
	if r.Code != 200 {
		return nil, fmt.Errorf("data point %s diagnostic code %d", path, r.Code)
	}
	var v any
	dec := json.NewDecoder(bytes.NewReader(r.Data))
	dec.UseNumber()
	if err := dec.Decode(&v); err != nil {
		return nil, fmt.Errorf("invalid data point %s", path)
	}
	if m, ok := v.(map[string]any); ok {
		v = m["value"]
	}
	return v, nil
}
func textPoint(points map[string]pointResult, path string) (string, error) {
	v, err := scalar(points, path)
	if err != nil {
		return "", err
	}
	s, ok := v.(string)
	if !ok {
		return "", fmt.Errorf("data point %s must be a string", path)
	}
	return strings.TrimSpace(s), nil
}
func intPoint(points map[string]pointResult, path string, min, max int) (int, error) {
	v, err := scalar(points, path)
	if err != nil {
		return 0, err
	}
	var s string
	switch n := v.(type) {
	case json.Number:
		s = string(n)
	case string:
		s = n
	default:
		return 0, fmt.Errorf("data point %s must be an integer", path)
	}
	n, err := strconv.Atoi(s)
	if err != nil || n < min || n > max {
		return 0, fmt.Errorf("data point %s outside %d..%d", path, min, max)
	}
	return n, nil
}
func portPath(port int, field string) string {
	return fmt.Sprintf("/iolinkmaster/port[%d]/iolinkdevice/%s", port, field)
}
func identityPaths(c accessConfig, withPD bool) []string {
	paths := []string{"/deviceinfo/serialnumber"}
	for _, p := range c.Ports {
		for _, field := range []string{"status", "vendorid", "deviceid", "serial", "productname"} {
			paths = append(paths, portPath(p, field))
		}
		if withPD {
			paths = append(paths, portPath(p, "pdin"))
		}
	}
	return paths
}

type portDevice struct {
	Port, VendorID, DeviceID int
	Serial, Product, ID      string
}

func identify(c accessConfig, points map[string]pointResult) ([]portDevice, error) {
	master, err := textPoint(points, "/deviceinfo/serialnumber")
	if err != nil {
		return nil, err
	}
	if master == "" {
		return nil, errors.New("master serialnumber must not be empty")
	}
	var devices []portDevice
	for _, p := range c.Ports {
		status, err := intPoint(points, portPath(p, "status"), 0, 3)
		if err != nil {
			return nil, err
		}
		if status != 2 {
			continue
		} // Only SENSOR_IN_OPERATE has live process input.
		d := portDevice{Port: p}
		if d.VendorID, err = intPoint(points, portPath(p, "vendorid"), 1, 65535); err != nil {
			return nil, err
		}
		if d.DeviceID, err = intPoint(points, portPath(p, "deviceid"), 1, 16777215); err != nil {
			return nil, err
		}
		if d.Serial, err = textPoint(points, portPath(p, "serial")); err != nil {
			return nil, err
		}
		if d.Product, err = textPoint(points, portPath(p, "productname")); err != nil {
			return nil, err
		}
		identity, _ := json.Marshal([]any{master, p, d.VendorID, d.DeviceID, d.Serial})
		digest := sha256.Sum256(identity)
		d.ID = fmt.Sprintf("ifm-iol-%x", digest[:])
		devices = append(devices, d)
	}
	return devices, nil
}
func validateIdentity(c accessConfig, devices []portDevice) error {
	for _, device := range devices {
		for _, decoder := range c.Decoders {
			if decoder.Port == device.Port && (decoder.layout.VendorID != device.VendorID || decoder.layout.DeviceID != device.DeviceID) {
				return fmt.Errorf("port %d device identity does not match decoder (vendor/device %d/%d)", device.Port, decoder.layout.VendorID, decoder.layout.DeviceID)
			}
		}
	}
	return nil
}
func Discover(ctx context.Context, cfg map[string]any) ([]Device, error) {
	c, err := parseAccessConfig(cfg)
	if err != nil {
		return nil, err
	}
	points, err := readPoints(ctx, c, identityPaths(c, false))
	if err != nil {
		return nil, err
	}
	devices, err := identify(c, points)
	if err != nil {
		return nil, err
	}
	if err = validateIdentity(c, devices); err != nil {
		return nil, err
	}
	out := make([]Device, 0, len(devices))
	for _, d := range devices {
		name := d.Product
		if name == "" {
			name = "IO-Link device"
		}
		desc := fmt.Sprintf("ifm port %d; vendor=%d device=%d serial=%s", d.Port, d.VendorID, d.DeviceID, d.Serial)
		if d.Serial == "" {
			desc += "; no serial: same-model replacement at this port cannot be distinguished"
		}
		out = append(out, Device{ID: d.ID, Name: fmt.Sprintf("%s · Port %d", name, d.Port), Description: desc})
	}
	return out, nil
}
func Collect(ctx context.Context, cfg map[string]any) (map[string]map[string]any, error) {
	c, err := parseAccessConfig(cfg)
	if err != nil {
		return nil, err
	}
	points, err := readPoints(ctx, c, identityPaths(c, true))
	if err != nil {
		return nil, err
	}
	devices, err := identify(c, points)
	if err != nil {
		return nil, err
	}
	if err = validateIdentity(c, devices); err != nil {
		return nil, err
	}
	out := make(map[string]map[string]any, len(devices))
	for _, d := range devices {
		hexValue, err := textPoint(points, portPath(d.Port, "pdin"))
		if err != nil {
			return nil, err
		}
		if len(hexValue) == 0 || len(hexValue) > 64 {
			return nil, fmt.Errorf("port %d pdin must contain 1..32 hex bytes", d.Port)
		}
		raw, err := hex.DecodeString(hexValue)
		if err != nil {
			return nil, fmt.Errorf("port %d pdin is not an even-length hex string", d.Port)
		}
		data := map[string]any{"iol_port": d.Port, "iol_status": 2, "iol_vendor_id": d.VendorID, "iol_device_id": d.DeviceID, "iol_serial": d.Serial, "iol_pdin_hex": strings.ToUpper(hexValue), "iol_pdin_bytes": len(raw)}
		for _, decoder := range c.Decoders {
			if decoder.Port != d.Port {
				continue
			}
			decoded, err := decoder.layout.Decode(raw)
			if err != nil {
				return nil, fmt.Errorf("port %d: %w", d.Port, err)
			}
			for k, v := range decoded {
				data[k] = v
			}
		}
		out[d.ID] = data
	}
	if len(devices) == 0 {
		return out, nil
	}
	// getdatamulti is sequential, not atomic. Catch observable hot swaps before publishing.
	check, err := readPoints(ctx, c, identityPaths(c, false))
	if err != nil {
		return nil, err
	}
	after, err := identify(c, check)
	if err != nil {
		return nil, err
	}
	if len(devices) != len(after) {
		return nil, errors.New("IO-Link topology changed during collection; retry next cycle")
	}
	for i := range devices {
		if devices[i].ID != after[i].ID {
			return nil, errors.New("IO-Link identity changed during collection; retry next cycle")
		}
	}
	return out, nil
}
