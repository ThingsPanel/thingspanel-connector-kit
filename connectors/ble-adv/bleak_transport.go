//go:build !fleetlab

package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

func scanAdvertisements(ctx context.Context, cfg map[string]any) ([]Advertisement, error) {
	timeout := configNumber(cfg, "scan_timeout", 5)
	if timeout < 1 || timeout > 60 {
		return nil, fmt.Errorf("scan_timeout must be between 1 and 60 seconds")
	}
	bridgeURL := configString(cfg, "bridge_url", "")
	if bridgeURL == "" {
		return nil, fmt.Errorf("bridge_url is required; configure an external BLE gateway")
	}
	return scanRemoteBridge(ctx, bridgeURL, timeout, configString(cfg, "adapter", ""))
}

// scanRemoteBridge calls a separately managed BLE gateway that uses the same
// Bleak advertisement record contract. The gateway owns radio/BlueZ access.
func scanRemoteBridge(ctx context.Context, rawURL string, timeout int, adapter string) ([]Advertisement, error) {
	u, err := url.Parse(rawURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, fmt.Errorf("bridge_url must be an absolute http(s) URL")
	}
	q := u.Query()
	q.Set("timeout", strconv.Itoa(timeout))
	if adapter != "" {
		q.Set("adapter", adapter)
	}
	u.RawQuery = q.Encode()
	callCtx, cancel := context.WithTimeout(ctx, time.Duration(timeout+5)*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(callCtx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, fmt.Errorf("create BLE gateway request: %w", err)
	}
	resp, err := (&http.Client{Timeout: time.Duration(timeout+5) * time.Second}).Do(req)
	if err != nil {
		return nil, fmt.Errorf("BLE gateway request failed: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("BLE gateway returned HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, (4<<20)+1))
	if err != nil {
		return nil, fmt.Errorf("read BLE gateway response: %w", err)
	}
	if len(body) > 4<<20 {
		return nil, fmt.Errorf("BLE gateway response exceeds 4 MiB")
	}
	var ads []Advertisement
	if err := json.Unmarshal(body, &ads); err != nil {
		return nil, fmt.Errorf("invalid BLE gateway response: %w", err)
	}
	return ads, nil
}
