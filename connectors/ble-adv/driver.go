package main

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
)

// Advertisement is the stable JSON contract emitted by the Bleak/BlueZ bridge.
type Advertisement struct {
	Address      string            `json:"address"`
	Name         string            `json:"name"`
	RSSI         int               `json:"rssi"`
	Manufacturer map[string]string `json:"manufacturer_data"`
	ServiceData  map[string]string `json:"service_data"`
}

func Schema() map[string]any {
	return map[string]any{
		"type": "object", "title": "BLE 广播接入点", "required": []string{"bridge_url"},
		"properties": map[string]any{
			"adapter":      map[string]any{"type": "string", "title": "BlueZ 适配器", "description": "例如 hci0，留空使用系统默认适配器"},
			"scan_timeout": map[string]any{"type": "number", "title": "单次扫描时长（秒）", "minimum": 1, "maximum": 60, "default": 5},
			"bridge_url":   map[string]any{"type": "string", "title": "远程 BLE 网关地址", "description": "必填。由独立 Bleak/BlueZ 网关执行扫描，例如 http://ble-gateway:8765/scan"},
		},
	}
}

// Discover returns every BLE advertiser that exposes manufacturer or service data.
// The address is used as the remote ID. Random/private addresses can rotate, so
// callers should expect a changed ID when the broadcaster uses address privacy.
func Discover(ctx context.Context, cfg map[string]any) ([]Device, error) {
	ads, err := scanAdvertisements(ctx, cfg)
	if err != nil {
		return nil, err
	}
	byID := make(map[string]Device, len(ads))
	for _, a := range ads {
		id := normalizeAddress(a.Address)
		if id == "" {
			continue
		}
		name := strings.TrimSpace(a.Name)
		if name == "" {
			name = "BLE " + strings.ToUpper(id)
		}
		byID[id] = Device{ID: id, Name: name, Description: fmt.Sprintf("BLE 广播，RSSI %d dBm", a.RSSI)}
	}
	ids := make([]string, 0, len(byID))
	for id := range byID {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	devices := make([]Device, 0, len(ids))
	for _, id := range ids {
		devices = append(devices, byID[id])
	}
	return devices, nil
}

// Collect scans the same access point and returns current readings keyed by the
// same stable advertisement address used by Discover.
func Collect(ctx context.Context, cfg map[string]any) (map[string]map[string]any, error) {
	ads, err := scanAdvertisements(ctx, cfg)
	if err != nil {
		return nil, err
	}
	readings := make(map[string]map[string]any, len(ads))
	for _, a := range ads {
		id := normalizeAddress(a.Address)
		if id == "" {
			continue
		}
		reading := map[string]any{"rssi_dbm": a.RSSI, "address": id}
		if a.Name != "" {
			reading["advertised_name"] = a.Name
		}
		manufacturer := make(map[string]string, len(a.Manufacturer))
		for company, payload := range a.Manufacturer {
			manufacturer[company] = strings.ToLower(payload)
			if companyID, parseErr := strconv.ParseUint(company, 10, 16); parseErr == nil && companyID == 0x004c {
				if fields, ok := parseIBeacon(payload); ok {
					reading["ibeacon_uuid"] = fields.UUID
					reading["ibeacon_major"] = fields.Major
					reading["ibeacon_minor"] = fields.Minor
					reading["ibeacon_tx_power_dbm"] = fields.TxPower
				}
			}
		}
		if len(manufacturer) > 0 {
			reading["manufacturer_data_hex"] = manufacturer
		}
		if len(a.ServiceData) > 0 {
			service := make(map[string]string, len(a.ServiceData))
			for uuid, payload := range a.ServiceData {
				service[strings.ToLower(uuid)] = strings.ToLower(payload)
			}
			reading["service_data_hex"] = service
		}
		readings[id] = reading
	}
	return readings, nil
}

type iBeaconFields struct {
	UUID         string
	Major, Minor int
	TxPower      int
}

// Bleak's manufacturer_data value excludes the two-byte company ID. The
// iBeacon payload must therefore start with 02 15 and contain 21 further bytes.
func parseIBeacon(raw string) (iBeaconFields, bool) {
	b, err := hex.DecodeString(strings.TrimSpace(raw))
	if err != nil || len(b) != 23 || b[0] != 0x02 || b[1] != 0x15 {
		return iBeaconFields{}, false
	}
	u := hex.EncodeToString(b[2:18])
	uuid := u[:8] + "-" + u[8:12] + "-" + u[12:16] + "-" + u[16:20] + "-" + u[20:]
	return iBeaconFields{UUID: uuid, Major: int(b[18])<<8 | int(b[19]), Minor: int(b[20])<<8 | int(b[21]), TxPower: int(int8(b[22]))}, true
}

func normalizeAddress(s string) string { return strings.ToLower(strings.TrimSpace(s)) }
func configString(cfg map[string]any, key, fallback string) string {
	if s, ok := cfg[key].(string); ok && strings.TrimSpace(s) != "" {
		return strings.TrimSpace(s)
	}
	return fallback
}
func configNumber(cfg map[string]any, key string, fallback int) int {
	switch n := cfg[key].(type) {
	case float64:
		return int(n)
	case int:
		return n
	case json.Number:
		v, _ := n.Int64()
		return int(v)
	default:
		return fallback
	}
}
