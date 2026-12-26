package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// The bridge executable is configured by the administrator, never by voucher input.
func Schema() map[string]any {
	return map[string]any{"type": "object", "title": "FANUC FOCAS（厂家库只读桥）", "required": []string{"host"}, "properties": map[string]any{
		"bridge_url":             map[string]any{"type": "string", "title": "远程只读桥地址（留空使用本地厂家库）"},
		"bridge_token":           map[string]any{"type": "string", "title": "桥接 Bearer 令牌", "format": "password"},
		"bridge_allow_http":      map[string]any{"type": "boolean", "default": false, "title": "允许可信隔离网络明文 HTTP"},
		"bridge_timeout_seconds": map[string]any{"type": "integer", "default": 3, "minimum": 1, "maximum": 14},
		"host":                   map[string]any{"type": "string", "title": "机床 IP 或主机名"},
		"port":                   map[string]any{"type": "integer", "title": "FOCAS TCP 端口", "default": 8193, "minimum": 1, "maximum": 65535},
		"path":                   map[string]any{"type": "integer", "title": "CNC 路径号（一接入点一路径）", "default": 1, "minimum": 1, "maximum": 10},
		"timeout_seconds":        map[string]any{"type": "integer", "title": "厂家库单调用超时（秒）", "default": 1, "minimum": 1, "maximum": 10},
	}}
}

type focasConfig struct {
	host                string
	remote              *remoteFOCAS
	port, path, timeout int
}

func parseFOCASConfig(cfg map[string]any) (focasConfig, error) {
	c := focasConfig{host: strings.ToLower(strings.TrimSpace(value(cfg, "host")))}
	c.host = strings.TrimSuffix(c.host, ".")
	if ip := net.ParseIP(c.host); ip != nil {
		c.host = ip.String()
	} else {
		if len(c.host) == 0 || len(c.host) > 253 {
			return c, fmt.Errorf("host must be an IP address or DNS name")
		}
		for _, label := range strings.Split(c.host, ".") {
			if len(label) == 0 || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
				return c, fmt.Errorf("invalid host")
			}
			for _, r := range label {
				if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-') {
					return c, fmt.Errorf("invalid host")
				}
			}
		}
	}
	var err error
	if c.port, err = integerConfig(cfg, "port", 8193, 1, 65535); err != nil {
		return c, err
	}
	if c.path, err = integerConfig(cfg, "path", 1, 1, 10); err != nil {
		return c, err
	}
	if c.timeout, err = integerConfig(cfg, "timeout_seconds", 1, 1, 10); err != nil {
		return c, err
	}
	c.remote, err = parseRemoteFOCAS(cfg)
	return c, err
}
func integerConfig(cfg map[string]any, key string, def, low, high int) (int, error) {
	v, ok := cfg[key]
	if !ok {
		return def, nil
	}
	var n float64
	switch x := v.(type) {
	case float64:
		n = x
	case int:
		n = float64(x)
	case json.Number:
		var err error
		n, err = x.Float64()
		if err != nil {
			return 0, fmt.Errorf("invalid %s", key)
		}
	default:
		return 0, fmt.Errorf("%s must be an integer", key)
	}
	if math.IsNaN(n) || math.IsInf(n, 0) || n != math.Trunc(n) || n < float64(low) || n > float64(high) {
		return 0, fmt.Errorf("%s must be an integer in [%d,%d]", key, low, high)
	}
	return int(n), nil
}
func (c focasConfig) id() string {
	d := sha256.Sum256([]byte(fmt.Sprintf("focas/1\x00%s\x00%d\x00%d", c.host, c.port, c.path)))
	return fmt.Sprintf("focas-%x", d[:16])
}

type systemInfo struct {
	CNCType string `json:"cnc_type"`
	MTType  string `json:"mt_type"`
	Series  string `json:"series"`
	Version string `json:"version"`
	Axes    string `json:"axes"`
}
type cncStatus struct {
	Mode      *int `json:"mode"`
	Run       *int `json:"run"`
	Motion    *int `json:"motion"`
	MSTB      *int `json:"mstb"`
	Emergency *int `json:"emergency"`
	Alarm     *int `json:"alarm"`
	Edit      *int `json:"edit"`
}
type focasSnapshot struct {
	Protocol string      `json:"protocol"`
	Path     int         `json:"path"`
	System   *systemInfo `json:"system"`
	Status   *cncStatus  `json:"status,omitempty"`
	Spindle  *int64      `json:"spindle_speed_raw,omitempty"`
	Feed     *int64      `json:"feedrate_raw,omitempty"`
}

// Bound retained output even if a faulty bridge floods stdout/stderr.
type limitedOutput struct {
	buffer   bytes.Buffer
	limit    int
	overflow bool
}

func (b *limitedOutput) Len() int       { return b.buffer.Len() }
func (b *limitedOutput) Bytes() []byte  { return b.buffer.Bytes() }
func (b *limitedOutput) String() string { return b.buffer.String() }

func (b *limitedOutput) Write(p []byte) (int, error) {
	n := len(p)
	if len(p) > b.limit-b.Len() {
		p = p[:b.limit-b.Len()]
		b.overflow = true
	}
	_, _ = b.buffer.Write(p)
	return n, nil
}
func readFOCAS(ctx context.Context, c focasConfig, operation string) (focasSnapshot, error) {
	if c.remote != nil {
		b, err := c.remote.read(ctx, c.path, operation)
		if err != nil {
			return focasSnapshot{}, err
		}
		return decodeFOCAS(b, c, operation)
	}
	var snap focasSnapshot
	bridge := os.Getenv("FOCAS_BRIDGE_PATH")
	if bridge == "" {
		bridge = "/opt/focas/focas-read"
	}
	// Runtime grants 15 seconds per collection; leave time to unwind cancellation.
	budget := min(time.Duration(c.timeout*8+2)*time.Second, 14*time.Second)
	call, cancel := context.WithTimeout(ctx, budget)
	defer cancel()
	cmd := exec.CommandContext(call, bridge, operation, c.host, strconv.Itoa(c.port), strconv.Itoa(c.timeout), strconv.Itoa(c.path))
	cmd.WaitDelay = time.Second
	out, stderr := &limitedOutput{limit: 65536}, &limitedOutput{limit: 4096}
	cmd.Stdout, cmd.Stderr = out, stderr
	if err := cmd.Run(); err != nil {
		if call.Err() != nil {
			return snap, fmt.Errorf("FOCAS bridge: %w", call.Err())
		}
		return snap, fmt.Errorf("FOCAS bridge failed: %w: %s", err, strings.TrimSpace(stderr.String()))
	}
	if out.overflow || stderr.overflow {
		return snap, fmt.Errorf("FOCAS bridge output exceeds limit")
	}
	return decodeFOCAS(out.Bytes(), c, operation)
}

func decodeFOCAS(data []byte, c focasConfig, operation string) (focasSnapshot, error) {
	var snap focasSnapshot
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&snap); err != nil {
		return snap, fmt.Errorf("invalid FOCAS bridge snapshot: %w", err)
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		return snap, fmt.Errorf("trailing FOCAS bridge output")
	}
	if snap.Protocol != "focas-read/1" || snap.Path != c.path || snap.System == nil || snap.System.CNCType == "" || snap.System.Series == "" {
		return snap, fmt.Errorf("incomplete or incompatible FOCAS bridge snapshot")
	}
	if operation == "collect" {
		s := snap.Status
		if s == nil || s.Mode == nil || s.Run == nil || s.Motion == nil || s.MSTB == nil || s.Emergency == nil || s.Alarm == nil || s.Edit == nil || snap.Spindle == nil || snap.Feed == nil {
			return snap, fmt.Errorf("incomplete FOCAS telemetry; refusing synthetic zero values")
		}
	}
	return snap, nil
}
func Discover(ctx context.Context, cfg map[string]any) ([]Device, error) {
	c, err := parseFOCASConfig(cfg)
	if err != nil {
		return nil, err
	}
	s, err := readFOCAS(ctx, c, "discover")
	if err != nil {
		return nil, err
	}
	return []Device{{ID: c.id(), Name: fmt.Sprintf("FANUC %s %s path %d", s.System.CNCType, c.host, c.path), Description: fmt.Sprintf("FOCAS Ethernet %s:%d; series=%s version=%s axes=%s", c.host, c.port, s.System.Series, s.System.Version, s.System.Axes)}}, nil
}
func Collect(ctx context.Context, cfg map[string]any) (map[string]map[string]any, error) {
	c, err := parseFOCASConfig(cfg)
	if err != nil {
		return nil, err
	}
	s, err := readFOCAS(ctx, c, "collect")
	if err != nil {
		return nil, err
	}
	return map[string]map[string]any{c.id(): {
		"cnc_type": s.System.CNCType, "mt_type": s.System.MTType, "series": s.System.Series, "version": s.System.Version, "axes": s.System.Axes,
		"path": c.path, "mode_code": *s.Status.Mode, "run_code": *s.Status.Run, "motion_code": *s.Status.Motion, "mstb_code": *s.Status.MSTB,
		"emergency_code": *s.Status.Emergency, "alarm_code": *s.Status.Alarm, "edit_code": *s.Status.Edit,
		"spindle_speed_raw": *s.Spindle, "feedrate_raw": *s.Feed,
	}}, nil
}
