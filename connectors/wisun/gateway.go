package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"

	"github.com/ThingsPanel/thingspanel-connector-kit/connectors/wisun/internal/bridge"
	"github.com/godbus/dbus/v5"
)

func readWSBRGateway(ctx context.Context, base, token string) (map[string]map[string]any, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+bridge.Path, nil)
	if err != nil {
		return nil, fmt.Errorf("invalid gateway URL")
	}
	req.Header.Set("Authorization", "Bearer "+token)
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("remote wsbr bridge request failed")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("remote wsbr bridge returned HTTP %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, (1<<20)+1))
	if err != nil || len(data) > 1<<20 {
		return nil, fmt.Errorf("remote snapshot read failed or exceeds 1 MiB")
	}
	var snap bridge.Snapshot
	if err = json.Unmarshal(data, &snap); err != nil || snap.Version != 1 {
		return nil, fmt.Errorf("invalid remote snapshot version or JSON")
	}
	return parseWSBRProperties(func(name string) (dbus.Variant, error) {
		f, ok := snap.Properties[name]
		if !ok {
			return dbus.Variant{}, dbus.Error{Name: "org.freedesktop.DBus.Error.UnknownProperty"}
		}
		return bridge.Decode(f)
	})
}
