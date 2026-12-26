package main

import (
	"bytes"
	"embed"
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/santhosh-tekuri/jsonschema/v5"
)

// Official MIT-licensed schema snapshots: see schemas/LICENSE.txt and README.md.
//
//go:embed schemas/state-*.schema.json
var officialSchemas embed.FS

var schemaOnce sync.Once
var stateSchemas map[string]*jsonschema.Schema
var schemaError error
var supportedVersion = regexp.MustCompile(`^(2\.[01]|3\.0)\.[0-9]+$`)

func loadSchemas() {
	stateSchemas = map[string]*jsonschema.Schema{}
	for _, v := range []string{"2.0.0", "2.1.0", "3.0.0"} {
		b, err := officialSchemas.ReadFile("schemas/state-" + v + ".schema.json")
		if err != nil {
			schemaError = err
			return
		}
		c := jsonschema.NewCompiler()
		c.AssertFormat = true
		name := "https://local.invalid/state-" + v + ".json"
		if err = c.AddResource(name, bytes.NewReader(b)); err != nil {
			schemaError = err
			return
		}
		s, err := c.Compile(name)
		if err != nil {
			schemaError = err
			return
		}
		stateSchemas[strings.TrimSuffix(v, ".0")] = s
	}
}

func object(m map[string]any, key string) map[string]any {
	out, _ := m[key].(map[string]any)
	return out
}
func rawString(m map[string]any, key string) string { s, _ := m[key].(string); return s }
func copyFields(to, from map[string]any, fields map[string]string) {
	for src, dst := range fields {
		if v, ok := from[src]; ok {
			to[dst] = v
		}
	}
}

func decodeState(c upstreamConfig, topic string, payload []byte, now time.Time) (stateRecord, error) {
	var out stateRecord
	parts := strings.Split(topic, "/")
	if len(parts) != 5 || parts[0] != c.Interface || parts[4] != "state" || (parts[1] != "v2" && parts[1] != "v3") {
		return out, fmt.Errorf("unexpected VDA state topic")
	}
	if c.Major != "both" && c.Major != parts[1] {
		return out, fmt.Errorf("filtered major version")
	}
	for _, p := range parts {
		if p == "" || strings.ContainsAny(p, "+#\x00") {
			return out, fmt.Errorf("invalid topic identity")
		}
	}
	if (c.Manufacturer != "" && c.Manufacturer != parts[2]) || (c.Serial != "" && c.Serial != parts[3]) {
		return out, fmt.Errorf("filtered robot")
	}
	if len(payload) == 0 || len(payload) > 1024*1024 {
		return out, fmt.Errorf("state payload must be 1..1048576 bytes")
	}
	var m map[string]any
	if err := json.Unmarshal(payload, &m); err != nil {
		return out, fmt.Errorf("invalid state JSON")
	}
	v := rawString(m, "version")
	if !supportedVersion.MatchString(v) {
		return out, fmt.Errorf("supported state versions: 2.0.x, 2.1.x, 3.0.x")
	}
	if "v"+v[:1] != parts[1] || rawString(m, "manufacturer") != parts[2] || rawString(m, "serialNumber") != parts[3] {
		return out, fmt.Errorf("topic and state identity/version mismatch")
	}
	schemaOnce.Do(loadSchemas)
	if schemaError != nil {
		return out, fmt.Errorf("load embedded schemas: %w", schemaError)
	}
	minor := v[:strings.LastIndex(v, ".")]
	if err := stateSchemas[minor].Validate(m); err != nil {
		return out, fmt.Errorf("state does not satisfy official %s schema: %w", minor, err)
	}
	ts, err := time.Parse(time.RFC3339Nano, rawString(m, "timestamp"))
	if err != nil {
		return out, fmt.Errorf("invalid state timestamp")
	}
	if now.Sub(ts) > c.MaxAge || ts.Sub(now) > 5*time.Second {
		return out, fmt.Errorf("stale state or robot clock more than 5 seconds ahead")
	}
	// Identity deliberately excludes protocol version, preserving platform bindings on upgrades.
	out.ID = "vda5050:" + url.PathEscape(parts[0]) + "/" + url.PathEscape(parts[2]) + "/" + url.PathEscape(parts[3])
	out.Name, out.Version, out.Timestamp = parts[2]+" "+parts[3], v, ts
	t := map[string]any{"protocol_version": v, "manufacturer": parts[2], "serial_number": parts[3], "state_timestamp": ts.Format(time.RFC3339Nano), "state_topic": topic}
	copyFields(t, m, map[string]string{"headerId": "header_id", "orderId": "order_id", "orderUpdateId": "order_update_id", "lastNodeId": "last_node_id", "lastNodeSequenceId": "last_node_sequence_id", "driving": "driving", "paused": "paused", "operatingMode": "operating_mode", "distanceSinceLastNode": "distance_since_last_node"})
	battery, position := object(m, "batteryState"), object(m, "agvPosition")
	chargeKey, reachKey, localizedKey, estopKey := "batteryCharge", "reach", "positionInitialized", "eStop"
	if parts[1] == "v3" {
		battery, position = object(m, "powerSupply"), object(m, "mobileRobotPosition")
		chargeKey, reachKey, localizedKey, estopKey = "stateOfCharge", "range", "localized", "activeEmergencyStop"
	}
	charge := battery[chargeKey].(float64)
	if charge < 0 || charge > 100 {
		return out, fmt.Errorf("battery charge must be in [0,100]")
	}
	copyFields(t, battery, map[string]string{chargeKey: "battery_charge", "charging": "charging", "batteryVoltage": "battery_voltage", "batteryCurrent": "battery_current", "batteryHealth": "battery_health", reachKey: "battery_range"})
	t["position_available"] = position != nil
	copyFields(t, position, map[string]string{"x": "position_x", "y": "position_y", "theta": "position_theta", "mapId": "map_id", localizedKey: "position_localized", "localizationScore": "localization_score"})
	copyFields(t, object(m, "velocity"), map[string]string{"vx": "velocity_x", "vy": "velocity_y", "omega": "velocity_omega"})
	copyFields(t, object(m, "safetyState"), map[string]string{estopKey: "safety_estop", "fieldViolation": "field_violation"})
	errors := m["errors"].([]any)
	t["errors_json"], t["error_count"] = marshal(errors), len(errors)
	worst, severity := "NONE", 0
	levels := map[string]int{"WARNING": 1, "URGENT": 2, "CRITICAL": 3, "FATAL": 4}
	for _, item := range errors {
		e := item.(map[string]any)
		level := rawString(e, "errorLevel")
		if levels[level] > severity {
			worst, severity = level, levels[level]
		}
	}
	t["error_level"], t["has_error"] = worst, len(errors) > 0
	t["action_count"] = len(m["actionStates"].([]any))
	if actions, ok := m["instantActionStates"].([]any); ok {
		t["instant_action_count"] = len(actions)
	}
	out.Telemetry = t
	return out, nil
}
