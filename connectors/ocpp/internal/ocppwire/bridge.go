package ocppwire

import (
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/gorilla/websocket"
	"github.com/santhosh-tekuri/jsonschema/v5"

	ocppschemas "github.com/ThingsPanel/thingspanel-connector-kit/connectors/ocpp/schemas"
)

const SnapshotPath = "/api/v1/ocpp/snapshot"

// Deliberately accept a documented ASCII subset of the 48-character identity.
// ':' cannot occur in a Basic-auth username; escaped '|' is supported.
var StationIDPattern = regexp.MustCompile(`^[A-Za-z0-9_.@|+-]{1,48}$`)
var decimalPattern = regexp.MustCompile(`^[+-]?(?:[0-9]+(?:\.[0-9]*)?|\.[0-9]+)(?:[eE][+-]?[0-9]+)?$`)

type StationCredential struct {
	Password  string   `json:"password"`
	Protocols []string `json:"protocols,omitempty"`
}
type StationSnapshot struct {
	ID        string         `json:"id"`
	Protocol  string         `json:"protocol"`
	Vendor    string         `json:"vendor"`
	Model     string         `json:"model"`
	Connected bool           `json:"connected"`
	LastSeen  time.Time      `json:"last_seen"`
	Telemetry map[string]any `json:"telemetry"`
}
type Snapshot struct {
	Version     int               `json:"version"`
	GeneratedAt time.Time         `json:"generated_at"`
	Stations    []StationSnapshot `json:"stations"`
}
type Bridge struct {
	mu          sync.Mutex
	stations    map[string]StationSnapshot
	connections map[string]*websocket.Conn
	credentials map[string]StationCredential
	token       string
	heartbeat   int
	schemas     map[string]*jsonschema.Schema
}

func NewBridge(token string, credentials map[string]StationCredential, heartbeat int) (*Bridge, error) {
	if len(token) < 16 {
		return nil, fmt.Errorf("snapshot token must have at least 16 characters")
	}
	if heartbeat < 5 || heartbeat > 3600 {
		return nil, fmt.Errorf("heartbeat must be 5..3600 seconds")
	}
	if len(credentials) == 0 || len(credentials) > 1024 {
		return nil, fmt.Errorf("credentials must contain 1..1024 stations")
	}
	for id, cred := range credentials {
		if !StationIDPattern.MatchString(id) || len(cred.Password) < 16 {
			return nil, fmt.Errorf("invalid station identity or password shorter than 16 characters")
		}
		for _, p := range cred.Protocols {
			if ocppschemas.VersionDirectory(p) == "" {
				return nil, fmt.Errorf("unsupported credential protocol %q", p)
			}
		}
	}
	schemas, err := ocppschemas.Compile()
	if err != nil {
		return nil, err
	}
	return &Bridge{stations: map[string]StationSnapshot{}, connections: map[string]*websocket.Conn{}, credentials: credentials, token: token, heartbeat: heartbeat, schemas: schemas}, nil
}

func (b *Bridge) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	if r.URL.Path == SnapshotPath {
		if subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+b.token)) != 1 {
			http.Error(w, "unauthorized", 401)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		b.mu.Lock()
		s := Snapshot{Version: 1, GeneratedAt: time.Now().UTC(), Stations: make([]StationSnapshot, 0, len(b.stations))}
		for _, st := range b.stations {
			st.Telemetry = clone(st.Telemetry)
			s.Stations = append(s.Stations, st)
		}
		b.mu.Unlock()
		sort.Slice(s.Stations, func(i, j int) bool { return s.Stations[i].ID < s.Stations[j].ID })
		_ = json.NewEncoder(w).Encode(s)
		return
	}
	if !strings.HasPrefix(r.URL.Path, "/ocpp/") {
		http.NotFound(w, r)
		return
	}
	id := strings.TrimPrefix(r.URL.Path, "/ocpp/")
	if !StationIDPattern.MatchString(id) {
		http.Error(w, "invalid station identity", 400)
		return
	}
	cred, exists := b.credentials[id]
	if !exists {
		http.NotFound(w, r)
		return
	}
	user, password, ok := r.BasicAuth()
	if !exists || !ok || user != id || subtle.ConstantTimeCompare([]byte(password), []byte(cred.Password)) != 1 {
		w.Header().Set("WWW-Authenticate", `Basic realm="ocpp"`)
		http.Error(w, "unauthorized station", 401)
		return
	}
	protocol := ""
	for _, offered := range websocket.Subprotocols(r) {
		if ocppschemas.VersionDirectory(offered) == "" {
			continue
		}
		allowed := len(cred.Protocols) == 0
		for _, p := range cred.Protocols {
			if offered == p {
				allowed = true
			}
		}
		if allowed {
			protocol = offered
			break
		}
	}
	if protocol == "" {
		// OCPP Part 4 section 3.3 requires completing the handshake without a
		// selected subprotocol, followed immediately by closing the connection.
		u := websocket.Upgrader{HandshakeTimeout: 5 * time.Second}
		if c, e := u.Upgrade(w, r, nil); e == nil {
			closeProtocol(c, websocket.CloseProtocolError, "no supported OCPP subprotocol")
			_ = c.Close()
		}
		return
	}
	b.mu.Lock()
	if _, exists = b.connections[id]; exists {
		b.mu.Unlock()
		http.Error(w, "station already connected", 409)
		return
	}
	// Reserve the identity while the handshake is in progress.
	b.connections[id] = nil
	b.mu.Unlock()
	upgrader := websocket.Upgrader{Subprotocols: []string{protocol}, HandshakeTimeout: 5 * time.Second}
	c, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		b.mu.Lock()
		delete(b.connections, id)
		b.mu.Unlock()
		return
	}
	b.mu.Lock()
	b.connections[id] = c
	b.mu.Unlock()
	defer func() {
		_ = c.Close()
		b.mu.Lock()
		delete(b.connections, id)
		if st, ok := b.stations[id]; ok {
			st.Connected = false
			b.stations[id] = st
		}
		b.mu.Unlock()
	}()
	c.SetReadLimit(1024 * 1024)
	// Detect idle/dead TCP sessions without needing operating-system timeouts.
	idle := time.Duration(b.heartbeat*3) * time.Second
	if idle < 60*time.Second {
		idle = 60 * time.Second
	}
	_ = c.SetReadDeadline(time.Now().Add(idle))
	c.SetPongHandler(func(string) error { return c.SetReadDeadline(time.Now().Add(idle)) })
	booted := false
	cache := map[string]cachedCall{}
	order := []string{}
	for {
		kind, raw, err := c.ReadMessage()
		if err != nil {
			return
		}
		_ = c.SetReadDeadline(time.Now().Add(idle))
		if kind != websocket.TextMessage {
			closeProtocol(c, websocket.CloseUnsupportedData, "OCPP requires text JSON")
			return
		}
		frame, err := ParseCall(raw)
		if err != nil {
			closeProtocol(c, websocket.CloseProtocolError, "invalid OCPP CALL frame")
			return
		}
		if old, ok := cache[frame.ID]; ok {
			if old.Request != string(raw) {
				if !writeFrame(c, []any{4, frame.ID, "ProtocolError", "unique id reused with different request", map[string]any{}}) {
					return
				}
				continue
			}
			if !writeFrame(c, old.Response) {
				return
			}
			continue
		}
		response := b.call(id, protocol, frame, &booted)
		cache[frame.ID] = cachedCall{Request: string(raw), Response: response}
		order = append(order, frame.ID)
		if len(order) > 128 {
			delete(cache, order[0])
			order = order[1:]
		}
		if !writeFrame(c, response) {
			return
		}
	}
}

func (b *Bridge) Close() {
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, c := range b.connections {
		if c != nil {
			_ = c.Close()
		}
	}
}

type cachedCall struct {
	Request  string
	Response []any
}
type Call struct {
	ID, Action string
	Payload    map[string]any
}

func ParseCall(raw []byte) (Call, error) {
	var f []json.RawMessage
	var out Call
	if !utf8.Valid(raw) {
		return out, fmt.Errorf("OCPP frames must be UTF-8")
	}
	if err := json.Unmarshal(raw, &f); err != nil || len(f) != 4 {
		return out, fmt.Errorf("CALL must have 4 fields")
	}
	var kind int
	if json.Unmarshal(f[0], &kind) != nil || kind != 2 {
		return out, fmt.Errorf("only CALL (2) supported")
	}
	if json.Unmarshal(f[1], &out.ID) != nil || len(out.ID) == 0 || len(out.ID) > 36 {
		return out, fmt.Errorf("invalid unique id")
	}
	if json.Unmarshal(f[2], &out.Action) != nil || len(out.Action) == 0 || len(out.Action) > 64 {
		return out, fmt.Errorf("invalid action")
	}
	if json.Unmarshal(f[3], &out.Payload) != nil || out.Payload == nil {
		return out, fmt.Errorf("payload must be an object")
	}
	return out, nil
}
func closeProtocol(c *websocket.Conn, code int, message string) {
	_ = c.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(code, message), time.Now().Add(time.Second))
}
func writeFrame(c *websocket.Conn, frame []any) bool {
	_ = c.SetWriteDeadline(time.Now().Add(5 * time.Second))
	return c.WriteJSON(frame) == nil
}

func (b *Bridge) call(id, protocol string, f Call, booted *bool) []any {
	fail := func(code, message string) []any { return []any{4, f.ID, code, message, map[string]any{}} }
	s := b.schemas[protocol+"/"+f.Action]
	if s == nil {
		return fail("NotImplemented", "monitoring bridge does not implement this action")
	}
	if err := s.Validate(f.Payload); err != nil {
		code := "FormatViolation"
		if protocol == "ocpp1.6" {
			code = "FormationViolation"
		}
		return fail(code, "payload does not match negotiated OCPP version schema")
	}
	if f.Action != "BootNotification" && !*booted {
		return fail("SecurityError", "BootNotification must be accepted first")
	}
	now := time.Now().UTC()
	result := map[string]any{}
	update := map[string]any{}
	vendor, model := "", ""
	switch f.Action {
	case "BootNotification":
		station := f.Payload
		if protocol != "ocpp1.6" {
			station = f.Payload["chargingStation"].(map[string]any)
		}
		if protocol == "ocpp1.6" {
			vendor = value(station, "chargePointVendor")
			model = value(station, "chargePointModel")
		} else {
			vendor = value(station, "vendorName")
			model = value(station, "model")
		}
		update["vendor"] = vendor
		update["model"] = model
		update["firmware_version"] = value(station, "firmwareVersion")
		if protocol == "ocpp1.6" {
			update["serial_number"] = value(station, "chargePointSerialNumber")
		} else {
			update["serial_number"] = value(station, "serialNumber")
		}
		result = map[string]any{"status": "Accepted", "currentTime": now.Format(time.RFC3339Nano), "interval": b.heartbeat}
	case "Heartbeat":
		update["heartbeat_at"] = now.Format(time.RFC3339Nano)
		result = map[string]any{"currentTime": now.Format(time.RFC3339Nano)}
	case "StatusNotification":
		connector, ok := nonnegativeID(f.Payload["connectorId"])
		if !ok {
			return fail("PropertyConstraintViolation", "invalid connectorId")
		}
		prefix := "connector/" + connector
		status := value(f.Payload, "status")
		if protocol != "ocpp1.6" {
			evse, ok := nonnegativeID(f.Payload["evseId"])
			if !ok || evse == "0" || connector == "0" {
				return fail("PropertyConstraintViolation", "2.x status requires positive evseId and connectorId")
			}
			prefix = "evse/" + evse + "/connector/" + connector
			status = value(f.Payload, "connectorStatus")
		} else {
			update[prefix+"/error_code"] = value(f.Payload, "errorCode")
		}
		update[prefix+"/status"] = status
		timestamp := value(f.Payload, "timestamp")
		if timestamp == "" {
			timestamp = now.Format(time.RFC3339Nano)
		}
		update[prefix+"/status_timestamp"] = timestamp
	case "MeterValues":
		var err error
		update, err = meterTelemetry(protocol, f.Payload)
		if err != nil {
			return fail("PropertyConstraintViolation", err.Error())
		}
	}
	if err := b.schemas[protocol+"/"+f.Action+"Response"].Validate(result); err != nil {
		return fail("InternalError", "response validation failed")
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	st := b.stations[id]
	if f.Action == "BootNotification" {
		// A reconnect starts a new observation session; do not mix old protocol or meter data.
		st = StationSnapshot{ID: id, Protocol: protocol, Vendor: vendor, Model: model, Telemetry: map[string]any{}}
	}
	// A station may resend delayed samples after a network outage. Never let
	// an older sample replace the latest sample in a previous CALL.
	for key, v := range update {
		if !strings.HasSuffix(key, "/timestamp") && !strings.HasSuffix(key, "/status_timestamp") {
			continue
		}
		text, ok := v.(string)
		if !ok {
			continue
		}
		old, ok := st.Telemetry[key].(string)
		if !ok {
			continue
		}
		a, e1 := time.Parse(time.RFC3339Nano, old)
		z, e2 := time.Parse(time.RFC3339Nano, text)
		if e1 != nil || e2 != nil || !z.Before(a) {
			continue
		}
		delete(update, key)
		if strings.HasSuffix(key, "/status_timestamp") {
			root := strings.TrimSuffix(key, "/status_timestamp")
			delete(update, root+"/status")
			delete(update, root+"/error_code")
		} else {
			root := strings.TrimSuffix(key, "/timestamp")
			delete(update, root+"/value")
			delete(update, root+"/unit")
		}
	}
	fields := len(st.Telemetry)
	for key := range update {
		if _, exists := st.Telemetry[key]; !exists {
			fields++
		}
	}
	if fields > 4096 {
		return fail("PropertyConstraintViolation", "station telemetry field limit exceeded")
	}
	for k, v := range update {
		st.Telemetry[k] = v
	}
	st.LastSeen = now
	st.Connected = true
	b.stations[id] = st
	if f.Action == "BootNotification" {
		*booted = true
	}
	return []any{3, f.ID, result}
}

func nonnegativeID(v any) (string, bool) {
	f, ok := v.(float64)
	if !ok || f < 0 || f > 2147483647 || f != math.Trunc(f) {
		return "", false
	}
	return strconv.FormatInt(int64(f), 10), true
}

func meterTelemetry(protocol string, p map[string]any) (map[string]any, error) {
	key := "connectorId"
	scope := "connector"
	if protocol != "ocpp1.6" {
		key = "evseId"
		scope = "evse"
	}
	id, ok := nonnegativeID(p[key])
	if !ok {
		return nil, fmt.Errorf("invalid meter endpoint id")
	}
	root := scope + "/" + id
	out := map[string]any{}
	for _, item := range p["meterValue"].([]any) {
		mv := item.(map[string]any)
		for _, sample := range mv["sampledValue"].([]any) {
			sv := sample.(map[string]any)
			if protocol == "ocpp1.6" && value(sv, "format") == "SignedData" {
				return nil, fmt.Errorf("SignedData samples require a signature-aware billing implementation")
			}
			measurand := value(sv, "measurand")
			if measurand == "" {
				measurand = "Energy.Active.Import.Register"
			}
			phase := value(sv, "phase")
			if phase == "" {
				phase = "all"
			}
			location := value(sv, "location")
			if location == "" {
				location = "Outlet"
			}
			context := value(sv, "context")
			if context == "" {
				context = "Sample.Periodic"
			}
			unit := "Wh"
			multiplier := float64(0)
			var n float64
			if protocol == "ocpp1.6" {
				var err error
				text := sv["value"].(string)
				if !decimalPattern.MatchString(text) {
					return nil, fmt.Errorf("meter value must be a finite decimal number")
				}
				n, err = strconv.ParseFloat(text, 64)
				if err != nil {
					return nil, fmt.Errorf("meter value must be a finite decimal number")
				}
				if u := value(sv, "unit"); u != "" {
					unit = u
				}
			} else {
				n = sv["value"].(float64)
				if u, ok := sv["unitOfMeasure"].(map[string]any); ok {
					if s := value(u, "unit"); s != "" {
						unit = s
					}
					if m, ok := u["multiplier"].(float64); ok {
						multiplier = m
					}
				}
			}
			// Bound scaling before Pow10; preserve custom units and never guess conversions.
			if multiplier < -308 || multiplier > 308 {
				return nil, fmt.Errorf("unit multiplier outside finite float64 range")
			}
			n *= math.Pow10(int(multiplier))
			switch unit {
			case "kWh":
				n *= 1000
				unit = "Wh"
			case "kW":
				n *= 1000
				unit = "W"
			case "kvarh":
				n *= 1000
				unit = "varh"
			case "kvar":
				n *= 1000
				unit = "var"
			case "kVA":
				n *= 1000
				unit = "VA"
			case "kVAh":
				n *= 1000
				unit = "VAh"
			}
			if math.IsNaN(n) || math.IsInf(n, 0) {
				return nil, fmt.Errorf("meter value must be finite after scaling")
			}
			parts := []string{measurand, phase, location, context, unit}
			for i := range parts {
				parts[i] = url.PathEscape(parts[i])
			}
			prefix := root + "/meter/" + strings.Join(parts, "/")
			timestamp := mv["timestamp"].(string)
			// Batches need not be ordered; retain the newest sample for each dimension.
			if old, ok := out[prefix+"/timestamp"].(string); ok {
				a, _ := time.Parse(time.RFC3339Nano, old)
				z, _ := time.Parse(time.RFC3339Nano, timestamp)
				if z.Before(a) {
					continue
				}
			}
			out[prefix+"/value"] = n
			out[prefix+"/unit"] = unit
			out[prefix+"/timestamp"] = timestamp
		}
	}
	if protocol == "ocpp1.6" {
		if v, ok := p["transactionId"]; ok {
			out[root+"/transaction_id"] = v
		}
	}
	return out, nil
}

func value(m map[string]any, k string) string {
	s, _ := m[k].(string)
	return strings.TrimSpace(s)
}
func clone(m map[string]any) map[string]any {
	out := make(map[string]any, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}
