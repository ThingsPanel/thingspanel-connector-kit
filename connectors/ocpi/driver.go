package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const defaultPageLimit = 100
const maxPages = 10000

type ocpiClient struct {
	locationsURL string
	token        string
	pageLimit    int
	httpClient   *http.Client
}

type ocpiEnvelope struct {
	StatusCode    int             `json:"status_code"`
	StatusMessage string          `json:"status_message"`
	Data          json.RawMessage `json:"data"`
}

type location struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Address     string `json:"address"`
	City        string `json:"city"`
	Country     string `json:"country"`
	Coordinates struct {
		Latitude  float64 `json:"latitude"`
		Longitude float64 `json:"longitude"`
	} `json:"coordinates"`
	EVSEs       []evse `json:"evses"`
	LastUpdated string `json:"last_updated"`
}
type evse struct {
	UID               string      `json:"uid"`
	Status            string      `json:"status"`
	PhysicalReference string      `json:"physical_reference"`
	Connectors        []connector `json:"connectors"`
	LastUpdated       string      `json:"last_updated"`
}
type connector struct {
	ID               string   `json:"id"`
	Standard         string   `json:"standard"`
	Format           string   `json:"format"`
	PowerType        string   `json:"power_type"`
	MaxVoltage       int      `json:"max_voltage"`
	MaxAmperage      int      `json:"max_amperage"`
	MaxElectricPower int      `json:"max_electric_power"`
	TariffIDs        []string `json:"tariff_ids"`
}

// Schema configures one OCPI 2.2.1 CPO Locations Sender endpoint.
func Schema() map[string]any {
	return map[string]any{
		"type":     "object",
		"required": []string{"locations_url", "token"},
		"properties": map[string]any{
			"locations_url":   map[string]any{"type": "string", "title": "Locations 接口地址", "description": "OCPI 2.2.1 CPO Locations GET List 的完整 URL，可带尾部斜线"},
			"token":           map[string]any{"type": "string", "title": "OCPI Token", "description": "通过 Authorization: Token <token> 发送"},
			"page_limit":      map[string]any{"type": "integer", "title": "每页请求上限", "default": defaultPageLimit, "minimum": 1, "maximum": 1000},
			"timeout_seconds": map[string]any{"type": "integer", "title": "请求超时秒数", "default": 15, "minimum": 1, "maximum": 120},
		},
	}
}

func newOCPIClient(ctx context.Context, cfg map[string]any) (*ocpiClient, error) {
	endpoint := strings.TrimSpace(value(cfg, "locations_url"))
	u, err := url.Parse(endpoint)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, errors.New("locations_url must be an absolute HTTP(S) URL")
	}
	if strings.TrimSpace(value(cfg, "token")) == "" {
		return nil, errors.New("token is required")
	}
	limit := intConfig(cfg, "page_limit", defaultPageLimit)
	if limit < 1 || limit > 1000 {
		return nil, errors.New("page_limit must be between 1 and 1000")
	}
	seconds := intConfig(cfg, "timeout_seconds", 15)
	if seconds < 1 || seconds > 120 {
		return nil, errors.New("timeout_seconds must be between 1 and 120")
	}
	return &ocpiClient{locationsURL: u.String(), token: strings.TrimSpace(value(cfg, "token")), pageLimit: limit, httpClient: &http.Client{Timeout: time.Duration(seconds) * time.Second}}, nil
}

func intConfig(cfg map[string]any, key string, fallback int) int {
	switch v := cfg[key].(type) {
	case int:
		return v
	case int64:
		return int(v)
	case float64:
		return int(v)
	case json.Number:
		n, _ := v.Int64()
		return int(n)
	case string:
		n, err := strconv.Atoi(strings.TrimSpace(v))
		if err == nil {
			return n
		}
	}
	return fallback
}

func (c *ocpiClient) locations(ctx context.Context) ([]location, error) {
	first, err := url.Parse(c.locationsURL)
	if err != nil {
		return nil, err
	}
	q := first.Query()
	if q.Get("limit") == "" {
		q.Set("limit", strconv.Itoa(c.pageLimit))
	}
	if q.Get("offset") == "" {
		q.Set("offset", "0")
	}
	first.RawQuery = q.Encode()
	next := first.String()
	seenURLs := map[string]bool{}
	var all []location
	for page := 0; next != ""; page++ {
		if page >= maxPages {
			return nil, fmt.Errorf("OCPI pagination exceeded %d pages", maxPages)
		}
		if seenURLs[next] {
			return nil, fmt.Errorf("OCPI pagination loop at %s", next)
		}
		seenURLs[next] = true
		locations, link, err := c.getLocationPage(ctx, next)
		if err != nil {
			return nil, err
		}
		all = append(all, locations...)
		next, err = nextPageURL(link, next)
		if err != nil {
			return nil, err
		}
	}
	return all, nil
}

func (c *ocpiClient) getLocationPage(ctx context.Context, endpoint string) ([]location, string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, "", fmt.Errorf("build OCPI request: %w", err)
	}
	req.Header.Set("Authorization", "Token "+c.token)
	req.Header.Set("Accept", "application/json")
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, "", fmt.Errorf("GET OCPI Locations: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return nil, "", fmt.Errorf("OCPI Locations HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	var envelope ocpiEnvelope
	if err := json.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(&envelope); err != nil {
		return nil, "", fmt.Errorf("decode OCPI response: %w", err)
	}
	if envelope.StatusCode < 1000 || envelope.StatusCode >= 2000 {
		return nil, "", fmt.Errorf("OCPI status %d: %s", envelope.StatusCode, envelope.StatusMessage)
	}
	if len(envelope.Data) == 0 || string(envelope.Data) == "null" {
		return []location{}, resp.Header.Get("Link"), nil
	}
	var locations []location
	if err := json.Unmarshal(envelope.Data, &locations); err != nil {
		return nil, "", fmt.Errorf("decode OCPI Locations data: %w", err)
	}
	return locations, resp.Header.Get("Link"), nil
}

func nextPageURL(link, current string) (string, error) {
	if strings.TrimSpace(link) == "" {
		return "", nil
	}
	for _, part := range strings.Split(link, ",") {
		left, right, ok := strings.Cut(strings.TrimSpace(part), ";")
		if !ok || !strings.Contains(strings.ToLower(right), `rel="next"`) {
			continue
		}
		target := strings.Trim(strings.TrimSpace(left), "<>")
		if target == "" {
			return "", errors.New("OCPI Link header has empty next URL")
		}
		base, err := url.Parse(current)
		if err != nil {
			return "", err
		}
		next, err := base.Parse(target)
		if err != nil {
			return "", fmt.Errorf("invalid OCPI next link: %w", err)
		}
		if next.Scheme != "http" && next.Scheme != "https" {
			return "", errors.New("OCPI next link must use HTTP(S)")
		}
		return next.String(), nil
	}
	return "", nil
}

// Discover exposes each EVSE as one stable ThingsPanel device.
func Discover(ctx context.Context, cfg map[string]any) ([]Device, error) {
	client, err := newOCPIClient(ctx, cfg)
	if err != nil {
		return nil, err
	}
	locations, err := client.locations(ctx)
	if err != nil {
		return nil, err
	}
	devices := make([]Device, 0)
	seen := map[string]bool{}
	for _, loc := range locations {
		if strings.TrimSpace(loc.ID) == "" {
			return nil, errors.New("OCPI Location has empty id")
		}
		for _, station := range loc.EVSEs {
			if strings.TrimSpace(station.UID) == "" {
				return nil, fmt.Errorf("OCPI Location %q has EVSE with empty uid", loc.ID)
			}
			id := remoteID(loc.ID, station.UID)
			if seen[id] {
				return nil, fmt.Errorf("duplicate OCPI EVSE id %q", id)
			}
			seen[id] = true
			name := strings.TrimSpace(loc.Name)
			if name == "" {
				name = loc.ID
			}
			if station.PhysicalReference != "" {
				name += " / " + station.PhysicalReference
			} else {
				name += " / " + station.UID
			}
			devices = append(devices, Device{ID: id, Name: name, Description: locationDescription(loc, station)})
		}
	}
	return devices, nil
}

func Collect(ctx context.Context, cfg map[string]any) (map[string]map[string]any, error) {
	client, err := newOCPIClient(ctx, cfg)
	if err != nil {
		return nil, err
	}
	locations, err := client.locations(ctx)
	if err != nil {
		return nil, err
	}
	readings := make(map[string]map[string]any)
	for _, loc := range locations {
		for _, station := range loc.EVSEs {
			if loc.ID == "" || station.UID == "" {
				return nil, errors.New("OCPI Location id and EVSE uid are required")
			}
			id := remoteID(loc.ID, station.UID)
			if _, ok := readings[id]; ok {
				return nil, fmt.Errorf("duplicate OCPI EVSE id %q", id)
			}
			readings[id] = evseTelemetry(loc, station)
		}
	}
	return readings, nil
}

func remoteID(locationID, evseUID string) string { return locationID + "/" + evseUID }
func locationDescription(loc location, station evse) string {
	parts := []string{strings.TrimSpace(loc.Address), strings.TrimSpace(loc.City), strings.TrimSpace(loc.Country), "EVSE " + station.UID}
	return strings.Trim(strings.Join(parts, ", "), ", ")
}
func evseTelemetry(loc location, station evse) map[string]any {
	lat, lon := loc.Coordinates.Latitude, loc.Coordinates.Longitude
	out := map[string]any{
		"ocpi_location_id": loc.ID, "evse_uid": station.UID, "status": station.Status,
		"location_name": loc.Name, "address": loc.Address, "city": loc.City, "country": loc.Country,
		"latitude": lat, "longitude": lon, "evse_last_updated": station.LastUpdated,
		"location_last_updated": loc.LastUpdated, "connector_count": len(station.Connectors),
	}
	maxPower := 0
	for _, c := range station.Connectors {
		if c.MaxElectricPower > maxPower {
			maxPower = c.MaxElectricPower
		}
	}
	out["max_electric_power_w"] = maxPower
	return out
}
