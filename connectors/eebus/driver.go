package main

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"net"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// The SDK owns platform binding and publishing. The driver owns one persistent
// native SHIP/SPINE endpoint, so subscriptions survive individual SDK calls.
func Schema() map[string]any {
	return map[string]any{"type": "object", "required": []string{"trusted_skis"}, "properties": map[string]any{
		"certificate_file": map[string]any{"type": "string", "title": "可选证书文件绝对路径"},
		"certificate_pem":  map[string]any{"type": "string", "title": "租户 EEBUS 证书 PEM（优先于文件路径）"},
		"private_key_pem":  map[string]any{"type": "string", "title": "租户 EEBUS 私钥 PEM（优先于文件路径）", "writeOnly": true, "format": "password"},
		"key_file":         map[string]any{"type": "string", "title": "EEBUS 私钥绝对路径（PEM）"},
		"trusted_skis":     map[string]any{"type": "string", "title": "已确认的设备 SKI，多个用逗号分隔"},
		"peer_address":     map[string]any{"type": "string", "title": "可选远端 EEBUS 网关 host:port，留空使用局域网 mDNS"},
		"ship_port":        map[string]any{"type": "integer", "title": "本机 SHIP TCP 端口", "default": 4715, "minimum": 1024, "maximum": 65535},
		"interface":        map[string]any{"type": "string", "title": "局域网网卡名，空值使用全部网卡"},
		"wait_seconds":     map[string]any{"type": "integer", "title": "每次发现/读取等待秒数", "default": 5, "minimum": 1, "maximum": 10},
		"max_age_seconds":  map[string]any{"type": "integer", "title": "遥测最长有效秒数", "default": 60, "minimum": 1, "maximum": 3600},
	}}
}

type eebusConfig struct {
	CertFile       string
	CertificatePEM string
	PrivateKeyPEM  string
	KeyFile        string
	SKIs           []string
	Port           int
	Interface      string
	PeerAddress    string
	Wait           time.Duration
	MaxAge         time.Duration
}

func (c eebusConfig) identity() string {
	sum := sha256.Sum256([]byte(c.CertificatePEM + c.PrivateKeyPEM))
	return marshal([]any{c.CertFile, c.KeyFile, c.SKIs, c.Port, c.Interface, c.PeerAddress, hex.EncodeToString(sum[:])})
}
func parseDriverConfig(cfg map[string]any) (eebusConfig, error) {
	c := eebusConfig{CertFile: value(cfg, "certificate_file"), KeyFile: value(cfg, "key_file"), Interface: value(cfg, "interface"), PeerAddress: value(cfg, "peer_address"), CertificatePEM: value(cfg, "certificate_pem"), PrivateKeyPEM: value(cfg, "private_key_pem")}
	if (c.CertificatePEM == "") != (c.PrivateKeyPEM == "") {
		return c, fmt.Errorf("certificate_pem and private_key_pem must be provided together")
	}
	if c.CertificatePEM == "" && (!filepath.IsAbs(c.CertFile) || !filepath.IsAbs(c.KeyFile)) {
		return c, fmt.Errorf("certificate_file and key_file must be absolute PEM file paths")
	}
	seen := map[string]bool{}
	for _, raw := range strings.Split(value(cfg, "trusted_skis"), ",") {
		ski := strings.ToLower(strings.NewReplacer(":", "", "-", "", " ", "").Replace(strings.TrimSpace(raw)))
		if len(ski) != 40 {
			return c, fmt.Errorf("trusted_skis must contain 40-hex-character SHIP certificate SKIs")
		}
		for _, ch := range ski {
			if !strings.ContainsRune("0123456789abcdef", ch) {
				return c, fmt.Errorf("invalid trusted SKI")
			}
		}
		if !seen[ski] {
			c.SKIs = append(c.SKIs, ski)
			seen[ski] = true
		}
	}
	sort.Strings(c.SKIs)
	if c.PeerAddress != "" {
		host, port, err := net.SplitHostPort(c.PeerAddress)
		n, portErr := strconv.Atoi(port)
		if err != nil || host == "" || portErr != nil || n < 1 || n > 65535 {
			return c, fmt.Errorf("peer_address must be host:port with port 1–65535")
		}
		if len(c.SKIs) != 1 {
			return c, fmt.Errorf("peer_address requires exactly one trusted SKI")
		}
	}
	var err error
	if c.Port, err = configInt(cfg, "ship_port", 4715, 1024, 65535); err != nil {
		return c, err
	}
	seconds, err := configInt(cfg, "wait_seconds", 5, 1, 10)
	if err != nil {
		return c, err
	}
	c.Wait = time.Duration(seconds) * time.Second
	seconds, err = configInt(cfg, "max_age_seconds", 60, 1, 3600)
	if err != nil {
		return c, err
	}
	c.MaxAge = time.Duration(seconds) * time.Second
	return c, nil
}
func configInt(cfg map[string]any, key string, def, low, high int) (int, error) {
	raw, ok := cfg[key]
	if !ok {
		return def, nil
	}
	n, err := strconv.ParseFloat(fmt.Sprint(raw), 64)
	if err != nil || math.IsNaN(n) || math.IsInf(n, 0) || math.Trunc(n) != n || n < float64(low) || n > float64(high) {
		return 0, fmt.Errorf("%s must be an integer between %d and %d", key, low, high)
	}
	return int(n), nil
}

type endpoint interface {
	devices() []Device
	readings(time.Time, time.Duration) map[string]map[string]any
	refresh()
	updates() <-chan struct{}
	close()
}
type endpointManager struct {
	mu       sync.Mutex
	identity string
	endpoint endpoint
}

var nativeEndpoints endpointManager
var openEndpoint = startNativeEndpoint

func (m *endpointManager) get(ctx context.Context, c eebusConfig) (endpoint, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.endpoint != nil {
		if m.identity != c.identity() {
			return nil, fmt.Errorf("this process already runs a different EEBUS endpoint; restart it to change certificates, trusted SKIs, port or interface")
		}
		return m.endpoint, nil
	}
	var certificate tls.Certificate
	var err error
	if c.CertificatePEM != "" {
		certificate, err = tls.X509KeyPair([]byte(c.CertificatePEM), []byte(c.PrivateKeyPEM))
	} else {
		certificate, err = tls.LoadX509KeyPair(c.CertFile, c.KeyFile)
	}
	if err != nil {
		return nil, fmt.Errorf("load EEBUS identity: %w", err)
	}
	ep, err := openEndpoint(c, certificate)
	if err != nil {
		return nil, err
	}
	m.endpoint = ep
	m.identity = c.identity()
	return ep, nil
}
func closeNativeEndpoints() {
	nativeEndpoints.mu.Lock()
	defer nativeEndpoints.mu.Unlock()
	if nativeEndpoints.endpoint != nil {
		nativeEndpoints.endpoint.close()
		nativeEndpoints.endpoint = nil
		nativeEndpoints.identity = ""
	}
}
func Discover(ctx context.Context, cfg map[string]any) ([]Device, error) {
	c, err := parseDriverConfig(cfg)
	if err != nil {
		return nil, err
	}
	ep, err := nativeEndpoints.get(ctx, c)
	if err != nil {
		return nil, err
	}
	call, cancel := context.WithTimeout(ctx, c.Wait)
	defer cancel()
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if devices := ep.devices(); len(devices) > 0 {
			return devices, nil
		}
		select {
		case <-call.Done():
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			return nil, fmt.Errorf("no connected trusted MPC entity: confirm peer pairing, same-LAN mDNS and MonitoringOfPowerConsumption support")
		case <-ep.updates():
		}
	}
}
func Collect(ctx context.Context, cfg map[string]any) (map[string]map[string]any, error) {
	c, err := parseDriverConfig(cfg)
	if err != nil {
		return nil, err
	}
	ep, err := nativeEndpoints.get(ctx, c)
	if err != nil {
		return nil, err
	}
	ep.refresh()
	call, cancel := context.WithTimeout(ctx, c.Wait)
	defer cancel()
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if data := ep.readings(time.Now(), c.MaxAge); len(data) > 0 {
			return data, nil
		}
		select {
		case <-call.Done():
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			return nil, fmt.Errorf("no fresh MPC measurements: awaiting SPINE replies; disconnected, expired, invalid or unsupported-unit data is excluded")
		case <-ep.updates():
		}
	}
}

// remoteID deliberately excludes SPINE's mutable device address and display name.
func remoteID(ski string, entity any) string {
	b, _ := json.Marshal(entity)
	return "eebus:" + strings.ToLower(ski) + ":" + string(b)
}
