package main

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/godbus/dbus/v5"
)

const (
	wsbrService = "com.silabs.Wisun.BorderRouter"
	wsbrPath    = dbus.ObjectPath("/com/silabs/Wisun/BorderRouter")
	properties  = "org.freedesktop.DBus.Properties.Get"
)

// Only Properties.Get is used: GetAll would also fetch network key material.
func Schema() map[string]any {
	return map[string]any{
		"type": "object", "title": "Silicon Labs wsbrd（本机 D-Bus 或远程只读桥）",
		"properties": map[string]any{
			"bus_socket":         map[string]any{"type": "string", "title": "D-Bus Unix socket 路径", "default": "/run/dbus/system_bus_socket"},
			"gateway_url":        map[string]any{"type": "string", "title": "远程只读桥接地址（HTTPS）"},
			"gateway_allow_http": map[string]any{"type": "boolean", "title": "允许隔离网络 HTTP", "default": false},
			"gateway_token":      map[string]any{"type": "string", "title": "远程桥接 Bearer token", "format": "password"},
			"timeout_seconds":    map[string]any{"type": "integer", "title": "整轮读取超时（秒）", "default": 10, "minimum": 1, "maximum": 60},
		},
	}
}

func Discover(ctx context.Context, cfg map[string]any) ([]Device, error) {
	readings, err := readWSBR(ctx, cfg)
	if err != nil {
		return nil, err
	}
	devices := make([]Device, 0, len(readings))
	for id, data := range readings {
		name := "Wi-SUN 节点 " + strings.TrimPrefix(id, "eui64:")
		if data["is_border_router"] == true {
			name = "Wi-SUN 边界路由器 " + data["network_name"].(string)
		}
		devices = append(devices, Device{ID: id, Name: name, Description: "Silicon Labs wsbrd D-Bus; EUI-64=" + data["eui64"].(string)})
	}
	sort.Slice(devices, func(i, j int) bool { return devices[i].ID < devices[j].ID })
	return devices, nil
}

func Collect(ctx context.Context, cfg map[string]any) (map[string]map[string]any, error) {
	return readWSBR(ctx, cfg)
}

type wsbrConfig struct {
	socket  string
	gateway string
	token   string
	timeout time.Duration
}

func parseWSBRConfig(cfg map[string]any) (wsbrConfig, error) {
	c := wsbrConfig{socket: "/run/dbus/system_bus_socket", timeout: 10 * time.Second}
	if v, ok := cfg["bus_socket"]; ok {
		s, ok := v.(string)
		if !ok || !filepath.IsAbs(s) || strings.ContainsRune(s, 0) {
			return c, fmt.Errorf("bus_socket must be an absolute Unix socket path")
		}
		c.socket = s
	}
	if v, ok := cfg["gateway_url"]; ok {
		gateway, ok := v.(string)
		if !ok {
			return c, fmt.Errorf("gateway_url must be an HTTPS URL")
		}
		gateway = strings.TrimRight(gateway, "/")
		u, err := url.Parse(gateway)
		allowHTTP, _ := cfg["gateway_allow_http"].(bool)
		if err != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Scheme != "https" && !(u.Scheme == "http" && allowHTTP)) {
			return c, fmt.Errorf("gateway_url requires HTTPS or explicit gateway_allow_http")
		}
		c.gateway = gateway
	}
	if v, ok := cfg["gateway_token"]; ok {
		token, ok := v.(string)
		if !ok || strings.ContainsAny(token, "\r\n") {
			return c, fmt.Errorf("gateway_token is invalid")
		}
		c.token = token
	}
	if c.gateway != "" && c.token == "" {
		return c, fmt.Errorf("gateway_token is required with gateway_url")
	}
	if v, ok := cfg["timeout_seconds"]; ok {
		var seconds float64
		switch n := v.(type) {
		case float64:
			seconds = n
		case int:
			seconds = float64(n)
		default:
			return c, fmt.Errorf("timeout_seconds must be an integer from 1 to 60")
		}
		if math.IsNaN(seconds) || math.IsInf(seconds, 0) || seconds < 1 || seconds > 60 || math.Trunc(seconds) != seconds {
			return c, fmt.Errorf("timeout_seconds must be an integer from 1 to 60")
		}
		c.timeout = time.Duration(seconds) * time.Second
	}
	return c, nil
}

type wsbrNode struct {
	EUI64 []byte
	Props map[string]dbus.Variant
}

// connectWSBR uses a deadline on the socket as well as the call context, so the
// SASL authentication and Hello exchange are bounded too (not just Get calls).
func connectWSBR(ctx context.Context, socket string) (*dbus.Conn, error) {
	raw, err := dialWSBRTransport(ctx, socket)
	if err != nil {
		return nil, fmt.Errorf("connect D-Bus Unix socket: %w", err)
	}
	if deadline, ok := ctx.Deadline(); ok {
		if err = raw.SetDeadline(deadline); err != nil {
			raw.Close()
			return nil, err
		}
	}
	conn, err := dbus.NewConn(raw, dbus.WithContext(ctx))
	if err != nil {
		raw.Close()
		return nil, err
	}
	stop := context.AfterFunc(ctx, func() { _ = raw.Close() })
	defer stop()
	if err = conn.Auth([]dbus.Auth{dbus.AuthExternal(strconv.Itoa(os.Getuid()))}); err == nil {
		err = conn.Hello()
	}
	if err != nil {
		conn.Close()
		return nil, fmt.Errorf("D-Bus EXTERNAL authentication/Hello: %w", err)
	}
	return conn, nil
}

type networkProperty struct {
	name, field, signature string
	required               bool
}

var networkProperties = []networkProperty{
	{"WisunNetworkName", "network_name", "s", true},
	{"WisunPanId", "pan_id", "q", true},
	{"WisunSize", "network_size", "s", false},
	{"WisunDomain", "regulatory_domain", "s", false},
	{"WisunMode", "operating_mode", "u", false},
	{"WisunClass", "operating_class", "u", false},
	{"WisunPhyModeId", "phy_mode_id", "u", false},
	{"WisunChanPlanId", "channel_plan_id", "u", false},
	{"WisunFanVersion", "fan_version", "y", false},
}

func readWSBR(parent context.Context, cfg map[string]any) (map[string]map[string]any, error) {
	cfgParsed, err := parseWSBRConfig(cfg)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(parent, cfgParsed.timeout)
	defer cancel()
	if cfgParsed.gateway != "" {
		return readWSBRGateway(ctx, cfgParsed.gateway, cfgParsed.token)
	}
	conn, err := connectWSBR(ctx, cfgParsed.socket)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	// Pin this wsbrd process: never mix properties from two service owners.
	var owner string
	if err = conn.BusObject().CallWithContext(ctx, "org.freedesktop.DBus.GetNameOwner", 0, wsbrService).Store(&owner); err != nil {
		return nil, fmt.Errorf("resolve wsbrd service owner: %w", err)
	}
	obj := conn.Object(owner, wsbrPath)
	get := func(name string) (dbus.Variant, error) {
		var v dbus.Variant
		err := obj.CallWithContext(ctx, properties, dbus.FlagNoAutoStart, wsbrService, name).Store(&v)
		return v, err
	}
	return parseWSBRProperties(get)
}

func parseWSBRProperties(get func(string) (dbus.Variant, error)) (map[string]map[string]any, error) {
	hw, err := get("HwAddress")
	if err != nil {
		return nil, fmt.Errorf("read HwAddress: %w", err)
	}
	mac, ok := hw.Value().([]byte)
	if !ok || len(mac) != 8 {
		return nil, fmt.Errorf("HwAddress must be an 8-byte EUI-64")
	}
	routerID := euiID(mac)
	router := map[string]any{"eui64": hex.EncodeToString(mac), "is_border_router": true}
	for _, p := range networkProperties {
		v, err := get(p.name)
		if err != nil {
			var remote dbus.Error
			if !p.required && errors.As(err, &remote) && remote.Name == "org.freedesktop.DBus.Error.UnknownProperty" {
				continue
			}
			return nil, fmt.Errorf("read %s: %w", p.name, err)
		}
		if v.Signature().String() != p.signature {
			return nil, fmt.Errorf("%s: expected D-Bus signature %s, got %s", p.name, p.signature, v.Signature())
		}
		router[p.field] = v.Value()
	}
	v, err := get("Nodes")
	if err != nil {
		return nil, fmt.Errorf("read Nodes: %w", err)
	}
	if v.Signature().String() != "a(aya{sv})" {
		return nil, fmt.Errorf("Nodes: expected D-Bus signature a(aya{sv}), got %s", v.Signature())
	}
	var nodes []wsbrNode
	if err = dbus.Store([]any{v.Value()}, &nodes); err != nil {
		return nil, fmt.Errorf("decode Nodes: %w", err)
	}
	result := map[string]map[string]any{}
	neighbors := 0
	for _, node := range nodes {
		if len(node.EUI64) != 8 {
			return nil, fmt.Errorf("Nodes contains an EUI-64 with length %d", len(node.EUI64))
		}
		id := euiID(node.EUI64)
		if _, duplicate := result[id]; duplicate {
			return nil, fmt.Errorf("Nodes contains duplicate EUI-64 %s", id)
		}
		data, err := nodeTelemetry(node)
		if err != nil {
			return nil, fmt.Errorf("node %s: %w", id, err)
		}
		if id != routerID && data["is_border_router"] == true {
			return nil, fmt.Errorf("Nodes border router EUI-64 differs from HwAddress")
		}
		if id == routerID {
			for k, val := range router {
				data[k] = val
			}
			router = data
		} else if data["is_neighbor"] == true {
			neighbors++
		}
		result[id] = data
	}
	result[routerID] = router
	router["node_count"] = len(result) - 1
	router["neighbor_count"] = neighbors
	return result, nil
}

func euiID(mac []byte) string { return "eui64:" + hex.EncodeToString(mac) }

func nodeTelemetry(node wsbrNode) (map[string]any, error) {
	data := map[string]any{"eui64": hex.EncodeToString(node.EUI64)}
	for key, v := range node.Props {
		var expected string
		switch key {
		case "is_border_router", "is_authenticated", "is_neighbor", "mdr_cmd_capable":
			expected = "b"
		case "node_role", "lqi":
			expected = "y"
		case "rsl", "rsl_adv":
			expected = "i"
		case "rssi":
			// wsbrd v2.11 encodes dBm + 174 as a byte. Older versions
			// used signed int32 dBm. Keep the raw byte to avoid confusing units.
			switch n := v.Value().(type) {
			case byte:
				data["rssi_raw"] = n
				data["rssi_dbm"] = int(n) - 174
			case int32:
				data["rssi_dbm"] = n
			default:
				return nil, fmt.Errorf("rssi must be y or i")
			}
			continue
		case "parent", "eapol_target", "pom":
			expected = "ay"
		case "ipv6":
			expected = "aay"
		default:
			continue // never forward unknown fields (including vendor secrets)
		}
		if v.Signature().String() != expected {
			return nil, fmt.Errorf("%s: expected D-Bus signature %s, got %s", key, expected, v.Signature())
		}
		switch key {
		case "parent":
			mac := v.Value().([]byte)
			if len(mac) != 8 {
				return nil, fmt.Errorf("parent must be an 8-byte EUI-64")
			}
			data["parent_eui64"] = hex.EncodeToString(mac)
		case "eapol_target":
			ip := v.Value().([]byte)
			if len(ip) != net.IPv6len {
				return nil, fmt.Errorf("eapol_target must be a 16-byte IPv6 address")
			}
			data[key] = net.IP(ip).String()
		case "ipv6":
			ips := []string{}
			for _, ip := range v.Value().([][]byte) {
				if len(ip) != net.IPv6len {
					return nil, fmt.Errorf("ipv6 contains a non-16-byte address")
				}
				ips = append(ips, net.IP(ip).String())
			}
			data[key] = ips
		case "pom":
			modes := []int{} // []byte would be encoded as base64 in JSON
			for _, mode := range v.Value().([]byte) {
				modes = append(modes, int(mode))
			}
			data["phy_modes"] = modes
		default:
			data[key] = v.Value()
		}
	}
	if role, ok := data["node_role"].(byte); ok {
		data["is_border_router"] = role == 0
	}
	return data, nil
}
