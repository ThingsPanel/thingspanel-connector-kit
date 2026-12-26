package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

// The MassRobotics standard defines AMRs as WebSocket clients that send
// identityReport and statusReport JSON messages to a receiver.
var reportCache = struct {
	sync.RWMutex
	items map[string]*observedReport
}{items: map[string]*observedReport{}}

func Schema() map[string]any {
	return map[string]any{
		"type": "object",
		"properties": map[string]any{
			"source_id": map[string]any{"type": "string", "title": "接入点唯一编号", "description": "由平台运行时注入，用于区分不同接入点"},
		},
	}
}

type observedReport struct {
	identity map[string]any
	status   map[string]any
	statusAt time.Time
}

// Discover reports UUIDs from identityReport messages already received by the
// WebSocket listener. UUID is the stable identity defined by the standard.
func Discover(ctx context.Context, _ map[string]any) ([]Device, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	reportCache.RLock()
	defer reportCache.RUnlock()
	devices := make([]Device, 0, len(reportCache.items))
	for id, report := range reportCache.items {
		if report.identity == nil {
			continue
		}
		name := stringValue(report.identity, "robotSerialNumber")
		if name == "" {
			name = stringValue(report.identity, "robotModel")
		}
		if name == "" {
			name = id
		}
		description := strings.TrimSpace(stringValue(report.identity, "manufacturerName") + " " + stringValue(report.identity, "robotModel"))
		devices = append(devices, Device{ID: id, Name: name, Description: description})
	}
	sort.Slice(devices, func(i, j int) bool { return devices[i].ID < devices[j].ID })
	return devices, nil
}

// Collect returns the newest valid statusReport received for each standard UUID.
func Collect(ctx context.Context, _ map[string]any) (map[string]map[string]any, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	reportCache.RLock()
	defer reportCache.RUnlock()
	readings := make(map[string]map[string]any, len(reportCache.items))
	for id, report := range reportCache.items {
		if report.status != nil && time.Since(report.statusAt) <= 2*time.Minute {
			readings[id] = clone(report.status)
		}
	}
	return readings, nil
}

func startAMRReceiver(ctx context.Context, addr string) error {
	mux := http.NewServeMux()
	upgrader := websocket.Upgrader{CheckOrigin: func(r *http.Request) bool { return r.Header.Get("Origin") == "" }}
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		conn, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		go receiveReports(ctx, conn)
	})
	server := &http.Server{Addr: addr, Handler: mux}
	go func() {
		<-ctx.Done()
		_ = server.Close()
	}()
	if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("MassRobotics WebSocket receiver: %w", err)
	}
	return nil
}

func receiveReports(ctx context.Context, conn *websocket.Conn) {
	defer conn.Close()
	stopOnShutdown := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stopOnShutdown()
	for {
		if err := ctx.Err(); err != nil {
			return
		}
		_, payload, err := conn.ReadMessage()
		if err != nil {
			return
		}
		if err := acceptReport(payload); err != nil {
			slog.Debug("ignored invalid MassRobotics report", "error", err)
		}
	}
}

func acceptReport(payload []byte) error {
	var fields map[string]any
	if err := json.Unmarshal(payload, &fields); err != nil {
		return fmt.Errorf("invalid JSON: %w", err)
	}
	id, _ := fields["uuid"].(string)
	if !validUUID(id) {
		return errors.New("invalid lowercase RFC 4122 UUID")
	}
	isIdentity := validIdentity(fields)
	isStatus := validStatus(fields)
	if isIdentity == isStatus {
		return errors.New("message must satisfy exactly one of identityReport or statusReport")
	}
	reportCache.Lock()
	defer reportCache.Unlock()
	entry := reportCache.items[id]
	if entry == nil {
		entry = &observedReport{}
		reportCache.items[id] = entry
	}
	if isIdentity {
		entry.identity = fields
	}
	if isStatus {
		entry.status = fields
		entry.statusAt = time.Now()
	}
	return nil
}

func validUUID(s string) bool {
	if len(s) != 36 || s[8] != '-' || s[13] != '-' || s[18] != '-' || s[23] != '-' {
		return false
	}
	for i, r := range s {
		if i == 8 || i == 13 || i == 18 || i == 23 {
			continue
		}
		if !((r >= '0' && r <= '9') || (r >= 'a' && r <= 'f')) {
			return false
		}
	}
	return true
}

func validIdentity(v map[string]any) bool {
	return nonemptyString(v, "manufacturerName") && nonemptyString(v, "robotModel") &&
		nonemptyString(v, "robotSerialNumber") && nonemptyString(v, "timestamp") &&
		validEnvelope(v["baseRobotEnvelope"])
}

func validEnvelope(v any) bool {
	m, ok := v.(map[string]any)
	if !ok {
		return false
	}
	_, x := m["x"].(float64)
	_, y := m["y"].(float64)
	return x && y
}

func validStatus(v map[string]any) bool {
	if !nonemptyString(v, "timestamp") {
		return false
	}
	state, ok := v["operationalState"].(string)
	if !ok || !validOperationalState(state) {
		return false
	}
	loc, ok := v["location"].(map[string]any)
	if !ok {
		return false
	}
	planarDatum, _ := loc["planarDatum"].(string)
	if !validUUID(planarDatum) {
		return false
	}
	_, x := loc["x"].(float64)
	_, y := loc["y"].(float64)
	angle, a := loc["angle"].(map[string]any)
	return x && y && a && number(angle["x"]) && number(angle["y"]) && number(angle["z"]) && number(angle["w"])
}

func validOperationalState(s string) bool {
	switch s {
	case "navigating", "idle", "disabled", "offline", "charging", "waitingHumanEvent", "waitingExternalEvent", "waitingInternalEvent", "manualOverride":
		return true
	default:
		return false
	}
}

func nonemptyString(v map[string]any, k string) bool {
	s, ok := v[k].(string)
	return ok && strings.TrimSpace(s) != ""
}

func stringValue(v map[string]any, k string) string {
	s, _ := v[k].(string)
	return strings.TrimSpace(s)
}

func number(v any) bool {
	_, ok := v.(float64)
	return ok
}
