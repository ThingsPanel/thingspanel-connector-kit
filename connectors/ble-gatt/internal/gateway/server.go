// Package gateway exposes only BlueZ discovery and raw GATT reads.
package gateway

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"net/http"
	"regexp"
	"sync"
	"time"

	"github.com/ThingsPanel/thingspanel-connector-kit/connectors/ble-gatt/internal/bluez"
)

type Backend interface {
	Discover(context.Context, string, time.Duration) ([]bluez.Device, error)
	Read(context.Context, string, []string) (map[string][]byte, error)
}

var adapterPattern = regexp.MustCompile(`^hci[0-9]+$`)
var addressPattern = regexp.MustCompile(`(?i)^([0-9a-f]{2}:){5}[0-9a-f]{2}$`)
var uuidPattern = regexp.MustCompile(`(?i)^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

func Handler(backend Backend, token string) http.Handler {
	var mu sync.Mutex
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if token == "" || subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+token)) != 1 {
			http.Error(w, "unauthorized", 401)
			return
		}
		if r.Method != http.MethodPost {
			http.Error(w, "POST required", 405)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
		defer cancel()
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 65536))
		dec.DisallowUnknownFields()
		var result any
		switch r.URL.Path {
		case "/v1/discover":
			var req struct {
				Adapter string `json:"adapter"`
				ScanMS  int    `json:"scan_ms"`
			}
			if dec.Decode(&req) != nil || !adapterPattern.MatchString(req.Adapter) || req.ScanMS < 1 || req.ScanMS > 60000 {
				http.Error(w, "invalid discovery request (scan_ms 1..60000)", 400)
				return
			}
			mu.Lock()
			devices, err := backend.Discover(ctx, req.Adapter, time.Duration(req.ScanMS)*time.Millisecond)
			mu.Unlock()
			if err != nil {
				http.Error(w, "BlueZ discovery failed", 502)
				return
			}
			result = map[string]any{"devices": devices}
		case "/v1/read":
			var req struct {
				Address string   `json:"address"`
				UUIDs   []string `json:"uuids"`
			}
			if dec.Decode(&req) != nil || !addressPattern.MatchString(req.Address) || len(req.UUIDs) < 1 || len(req.UUIDs) > 64 {
				http.Error(w, "invalid read request", 400)
				return
			}
			for _, uuid := range req.UUIDs {
				if !uuidPattern.MatchString(uuid) {
					http.Error(w, "invalid uuid", 400)
					return
				}
			}
			mu.Lock()
			raw, err := backend.Read(ctx, req.Address, req.UUIDs)
			mu.Unlock()
			if err != nil {
				http.Error(w, "BlueZ GATT read failed", 502)
				return
			}
			result = map[string]any{"raw": raw}
		default:
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(result)
	})
}
