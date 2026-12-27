package main

import (
	"context"
	"encoding/json"
	"log/slog"
	"os"
	"strings"
	"time"

	sdk "github.com/thingspanel/device-connector-sdk-go"
)

func startReconciliation(ctx context.Context, platform *sdk.PlatformClient, h *handler) {
	if h.info.BackendURL == "" {
		slog.Warn("binding reconciliation disabled: THINGSPANEL_BACKEND_URL is empty")
		return
	}
	interval := 60 * time.Second
	if raw := strings.TrimSpace(getenv("SERVICE_SYNC_INTERVAL")); raw != "" {
		if d, e := time.ParseDuration(raw); e == nil && d >= 5*time.Second {
			interval = d
		}
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		if err := reconcileOnce(ctx, platform, h); err != nil {
			if sdk.IsAuthFailure(err) {
				slog.Error("reconciliation stopped: managed runtime identity rejected", "error", err)
				return
			}
			slog.Warn("binding reconciliation failed", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		case <-h.reconcile:
		}
	}
}

func reconcileOnce(ctx context.Context, platform *sdk.PlatformClient, h *handler) error {
	raw, err := platform.ServiceAccessList(ctx)
	if err != nil {
		return err
	}
	var accesses []map[string]any
	if len(raw) > 0 && string(raw) != "null" {
		if err = json.Unmarshal(raw, &accesses); err != nil {
			return err
		}
	}
	seen := map[string]bool{}
	current, tokens := h.snapshot()
	for _, access := range accesses {
		voucher := parseMap(access["voucher"])
		devices, _ := access["devices"].([]any)
		for _, item := range devices {
			dev, ok := item.(map[string]any)
			if !ok {
				continue
			}
			id, _ := dev["id"].(string)
			if id == "" {
				continue
			}
			cfg := clone(voucher)
			// The platform may namespace its stored device_number (svc-...). The
			// original external discovery identity stays in protocol_config.
			// Only identity and metric are device-scoped; connection credentials
			// remain in the authoritative tenant access-point voucher.
			protocol := parseMap(dev["protocol_config"])
			cfg["remote_id"] = protocol["remote_id"]
			cfg["metric"] = protocol["metric"]
			delete(cfg, "device_number")
			if n := value(protocol, "device_number"); n != "" {
				cfg["device_number"] = n
			}
			deviceVoucher := parseMap(dev["voucher"])
			token, _ := deviceVoucher["username"].(string)
			if old, ok := current[id]; !ok || tokens[id] != token {
				err = h.OnDeviceAdd(ctx, sdk.DeviceAddRequest{DeviceID: id, DeviceConfig: cfg, AccessToken: token})
			} else if !sameConfig(old, cfg) {
				err = h.OnConfigUpdate(ctx, sdk.ConfigUpdateRequest{DeviceID: id, DeviceConfig: cfg})
			} else {
				err = nil
			}
			if err != nil {
				slog.Warn("could not apply binding", "device_id", id, "error", err)
				continue
			}
			seen[id] = true
		}
	}
	for id := range current {
		if !seen[id] {
			_ = h.OnDeviceDelete(ctx, sdk.DeviceDeleteRequest{DeviceID: id})
		}
	}
	return nil
}

func parseMap(v any) map[string]any {
	out := map[string]any{}
	switch x := v.(type) {
	case string:
		_ = json.Unmarshal([]byte(x), &out)
	case map[string]any:
		for k, v := range x {
			out[k] = v
		}
	}
	return out
}
func sameConfig(a, b map[string]any) bool {
	x, _ := json.Marshal(a)
	y, _ := json.Marshal(b)
	return string(x) == string(y)
}
func getenv(k string) string { return strings.TrimSpace(os.Getenv(k)) }
