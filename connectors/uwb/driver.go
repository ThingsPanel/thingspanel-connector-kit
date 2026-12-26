package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"
)

const responseLimit = 4 << 20

// Schema describes an omlox Hub API v2 endpoint. source_id is added by runtime.go.
func Schema() map[string]any {
	return map[string]any{
		"type":     "object",
		"required": []string{"base_url", "bearer_token"},
		"properties": map[string]any{
			"base_url":     map[string]any{"type": "string", "title": "omlox Hub API 地址", "description": "填写 Hub 地址及 /v2，例如 https://hub.example/deephub/v2"},
			"bearer_token": map[string]any{"type": "string", "title": "Bearer Token", "writeOnly": true},
		},
	}
}

type hubClient struct {
	base  string
	token string
	http  *http.Client
}

func clientFor(cfg map[string]any) (*hubClient, error) {
	base := strings.TrimRight(strings.TrimSpace(value(cfg, "base_url")), "/")
	token := strings.TrimSpace(value(cfg, "bearer_token"))
	u, err := url.Parse(base)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, errors.New("base_url must be an absolute http or https URL")
	}
	if token == "" {
		return nil, errors.New("bearer_token is required")
	}
	if !strings.HasSuffix(u.Path, "/v2") {
		u.Path = strings.TrimRight(u.Path, "/") + "/v2"
	}
	return &hubClient{base: strings.TrimRight(u.String(), "/"), token: token, http: &http.Client{Timeout: 10 * time.Second}}, nil
}

func (c *hubClient) get(ctx context.Context, path string, dst any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base+path, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.token)
	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("omlox Hub request: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		return fmt.Errorf("omlox Hub returned HTTP %d for %s", resp.StatusCode, path)
	}
	dec := json.NewDecoder(io.LimitReader(resp.Body, responseLimit))
	if err := dec.Decode(dst); err != nil {
		return fmt.Errorf("decode omlox Hub response for %s: %w", path, err)
	}
	return nil
}

// Discover returns omlox trackable IDs. The Hub API defines these identifiers as
// stable resource IDs, so the same ID is used as the ThingsPanel remote ID.
func Discover(ctx context.Context, cfg map[string]any) ([]Device, error) {
	c, err := clientFor(cfg)
	if err != nil {
		return nil, err
	}
	var ids []string
	if err := c.get(ctx, "/trackables", &ids); err != nil {
		return nil, err
	}
	seen := make(map[string]struct{}, len(ids))
	devices := make([]Device, 0, len(ids))
	for _, raw := range ids {
		id := strings.TrimSpace(raw)
		if id == "" {
			return nil, errors.New("omlox Hub returned an empty trackable ID")
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		devices = append(devices, Device{ID: id, Name: "omlox trackable " + id, Description: "omlox Hub trackable position"})
	}
	sort.Slice(devices, func(i, j int) bool { return devices[i].ID < devices[j].ID })
	return devices, nil
}

type omloxLocation struct {
	Position struct {
		Coordinates []float64 `json:"coordinates"`
	} `json:"position"`
	ProviderID         string    `json:"provider_id"`
	ProviderType       string    `json:"provider_type"`
	TimestampGenerated time.Time `json:"timestamp_generated"`
	TimestampSent      time.Time `json:"timestamp_sent"`
	CRS                string    `json:"crs"`
	Accuracy           *float64  `json:"accuracy"`
	Floor              *float64  `json:"floor"`
}

// Collect reads the current locations for each discovered trackable.
func Collect(ctx context.Context, cfg map[string]any) (map[string]map[string]any, error) {
	c, err := clientFor(cfg)
	if err != nil {
		return nil, err
	}
	devices, err := Discover(ctx, cfg)
	if err != nil {
		return nil, err
	}
	out := make(map[string]map[string]any, len(devices))
	for _, d := range devices {
		var locations []omloxLocation
		path := "/trackables/" + url.PathEscape(d.ID) + "/locations"
		if err := c.get(ctx, path, &locations); err != nil {
			return nil, err
		}
		if len(locations) == 0 {
			continue
		}
		loc, err := latestLocation(locations)
		if err != nil {
			return nil, fmt.Errorf("trackable %s: %w", d.ID, err)
		}
		reading := map[string]any{
			"x": loc.Position.Coordinates[0], "y": loc.Position.Coordinates[1],
			"crs": loc.CRS, "provider_id": loc.ProviderID, "provider_type": loc.ProviderType,
		}
		if len(loc.Position.Coordinates) > 2 {
			reading["z"] = loc.Position.Coordinates[2]
		}
		if !loc.TimestampGenerated.IsZero() {
			reading["timestamp"] = loc.TimestampGenerated.UTC().Format(time.RFC3339Nano)
		} else if !loc.TimestampSent.IsZero() {
			reading["timestamp"] = loc.TimestampSent.UTC().Format(time.RFC3339Nano)
		}
		if loc.Accuracy != nil {
			reading["accuracy_m"] = *loc.Accuracy
		}
		if loc.Floor != nil {
			reading["floor"] = *loc.Floor
		}
		out[d.ID] = reading
	}
	return out, nil
}

func latestLocation(locations []omloxLocation) (omloxLocation, error) {
	valid := make([]omloxLocation, 0, len(locations))
	for _, loc := range locations {
		if len(loc.Position.Coordinates) < 2 || loc.Position.Coordinates[0] != loc.Position.Coordinates[0] || loc.Position.Coordinates[1] != loc.Position.Coordinates[1] {
			continue
		}
		valid = append(valid, loc)
	}
	if len(valid) == 0 {
		return omloxLocation{}, errors.New("no location has at least two valid coordinates")
	}
	sort.SliceStable(valid, func(i, j int) bool {
		a, b := valid[i].TimestampGenerated, valid[j].TimestampGenerated
		if a.IsZero() {
			a = valid[i].TimestampSent
		}
		if b.IsZero() {
			b = valid[j].TimestampSent
		}
		return a.After(b)
	})
	return valid[0], nil
}
