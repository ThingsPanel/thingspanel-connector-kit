package main

import (
	"encoding/base64"
	"fmt"
	"math"
	"net/url"
	"strconv"
	"strings"
	"time"

	pb "github.com/ThingsPanel/thingspanel-connector-kit/connectors/sparkplug/internal/tahu"
	"google.golang.org/protobuf/proto"
)

type sparkEntity struct {
	name, path, nodeID, reason string
	aliases                    map[uint64]string
	types                      map[string]uint32
	values                     map[string]any
	online                     bool
	timestamp, lastSeen        uint64
}
type sparkNode struct {
	bdSeq, seq uint64
	online     bool
}
type sparkState struct {
	entities   map[string]*sparkEntity
	nodes      map[string]*sparkNode
	lastAccess time.Time
	lastError  string
	rejected   uint64
}

func newSparkState() *sparkState {
	return &sparkState{entities: map[string]*sparkEntity{}, nodes: map[string]*sparkNode{}, lastAccess: time.Now()}
}

type sparkTopic struct{ group, kind, node, device string }

func parseTopic(topic string) (sparkTopic, error) {
	p := strings.Split(topic, "/")
	if len(p) < 4 || len(p) > 5 || p[0] != "spBv1.0" {
		return sparkTopic{}, fmt.Errorf("invalid Sparkplug B topic")
	}
	for _, level := range p {
		if level == "" || strings.ContainsAny(level, "+#\x00") {
			return sparkTopic{}, fmt.Errorf("invalid Sparkplug topic level")
		}
	}
	t := sparkTopic{group: p[1], kind: p[2], node: p[3]}
	if len(p) == 5 {
		t.device = p[4]
	}
	switch t.kind {
	case "NBIRTH", "NDATA", "NDEATH":
		if len(p) != 4 {
			return t, fmt.Errorf("node topic has device level")
		}
	case "DBIRTH", "DDATA", "DDEATH":
		if len(p) != 5 {
			return t, fmt.Errorf("device topic missing device level")
		}
	default:
		return t, fmt.Errorf("not a telemetry message")
	}
	return t, nil
}
func stableSparkID(group, node, device string) string {
	id := "spBv1.0/" + url.PathEscape(group) + "/" + url.PathEscape(node)
	if device != "" {
		id += "/" + url.PathEscape(device)
	}
	return id
}
func (s *sparkState) invalidate(nodeID, reason string) {
	if n := s.nodes[nodeID]; n != nil {
		n.online = false
	}
	for _, e := range s.entities {
		if e.nodeID == nodeID {
			e.online = false
			e.reason = reason
		}
	}
}
func (s *sparkState) invalidateAll(reason string) {
	for id := range s.nodes {
		s.invalidate(id, reason)
	}
}

func (s *sparkState) apply(topic string, wire []byte, retained bool) error {
	t, err := parseTopic(topic)
	if err != nil {
		return err
	}
	nodeID := stableSparkID(t.group, t.node, "")
	id := stableSparkID(t.group, t.node, t.device)
	bad := func(err error) error { s.invalidate(nodeID, "invalid_message_awaiting_birth"); return err }
	if retained {
		return bad(fmt.Errorf("retained Sparkplug telemetry is not accepted"))
	}
	if len(wire) == 0 || len(wire) > 1024*1024 {
		return bad(fmt.Errorf("payload size outside 1..1048576 bytes"))
	}
	var p pb.Payload
	if err := (proto.UnmarshalOptions{RecursionLimit: 64}).Unmarshal(wire, &p); err != nil {
		return bad(fmt.Errorf("malformed Sparkplug Protobuf"))
	}
	if len(p.Metrics) > 4096 {
		return bad(fmt.Errorf("too many metrics"))
	}
	n := s.nodes[nodeID]
	if t.kind == "NDEATH" {
		bd, err := birthDeathSeq(p.Metrics)
		if err != nil {
			return bad(err)
		}
		// An old session's delayed will must not kill a newer NBIRTH session.
		if n != nil && n.bdSeq == bd {
			s.invalidate(nodeID, "ndeath")
		}
		return nil
	}
	if p.Timestamp == nil || p.Seq == nil || p.GetSeq() > 255 {
		return bad(fmt.Errorf("timestamp and seq in 0..255 are required"))
	}
	if t.kind == "NBIRTH" {
		if p.GetSeq() != 0 {
			return bad(fmt.Errorf("NBIRTH seq must be zero"))
		}
		bd, err := birthDeathSeq(p.Metrics)
		if err != nil {
			return bad(err)
		}
		e, err := birthEntity(t, nodeID, &p)
		if err != nil {
			return bad(err)
		}
		if s.entities[id] == nil && len(s.entities) >= 4096 {
			return bad(fmt.Errorf("entity limit reached"))
		}
		s.invalidate(nodeID, "awaiting_dbirth")
		s.nodes[nodeID] = &sparkNode{bdSeq: bd, seq: 0, online: true}
		s.entities[id] = e
		return nil
	}
	if n == nil || !n.online {
		return fmt.Errorf("%s before valid NBIRTH", t.kind)
	}
	if p.GetSeq() != (n.seq+1)%256 {
		s.invalidate(nodeID, "sequence_gap_awaiting_birth")
		return fmt.Errorf("out of order Sparkplug seq")
	}
	if t.kind == "DBIRTH" {
		e, err := birthEntity(t, nodeID, &p)
		if err != nil {
			return bad(err)
		}
		if s.entities[id] == nil && len(s.entities) >= 4096 {
			return bad(fmt.Errorf("entity limit reached"))
		}
		s.entities[id] = e
		n.seq = p.GetSeq()
		return nil
	}
	e := s.entities[id]
	if e == nil || !e.online {
		return bad(fmt.Errorf("%s before valid birth", t.kind))
	}
	if t.kind == "DDEATH" {
		e.online = false
		e.reason = "ddeath"
		e.timestamp = p.GetTimestamp()
		e.lastSeen = uint64(time.Now().UnixMilli())
		n.seq = p.GetSeq()
		return nil
	}
	// Validate the complete message before committing any values.
	next := make(map[string]any, len(e.values))
	for k, v := range e.values {
		next[k] = v
	}
	seen := map[string]bool{}
	for _, m := range p.Metrics {
		name := m.GetName()
		if m.Alias != nil {
			resolved, ok := e.aliases[m.GetAlias()]
			if !ok || (name != "" && name != resolved) {
				return bad(fmt.Errorf("unknown or conflicting metric alias"))
			}
			name = resolved
		}
		dt, exists := e.types[name]
		if !exists || seen[name] {
			return bad(fmt.Errorf("unknown or duplicate metric"))
		}
		seen[name] = true
		if m.Datatype != nil && m.GetDatatype() != dt {
			return bad(fmt.Errorf("metric datatype changed without birth"))
		}
		v, err := metricValue(m, dt)
		if err != nil {
			return bad(err)
		}
		if !m.GetIsHistorical() && !m.GetIsTransient() {
			next[name] = v
		}
	}
	e.values = next
	e.timestamp = p.GetTimestamp()
	e.lastSeen = uint64(time.Now().UnixMilli())
	n.seq = p.GetSeq()
	return nil
}

func birthDeathSeq(metrics []*pb.Payload_Metric) (uint64, error) {
	var found bool
	var value uint64
	for _, m := range metrics {
		if m.GetName() == "bdSeq" {
			if found || m.GetDatatype() != uint32(pb.DataType_UInt64) || m.GetIsNull() {
				return 0, fmt.Errorf("invalid bdSeq")
			}
			v, ok := m.Value.(*pb.Payload_Metric_LongValue)
			if !ok {
				return 0, fmt.Errorf("bdSeq must carry long_value")
			}
			value = v.LongValue
			found = true
		}
	}
	if !found {
		return 0, fmt.Errorf("missing bdSeq")
	}
	return value, nil
}

func birthEntity(t sparkTopic, nodeID string, p *pb.Payload) (*sparkEntity, error) {
	name := t.node
	if t.device != "" {
		name = t.device
	}
	e := &sparkEntity{name: name, path: t.group + "/" + t.node, nodeID: nodeID, aliases: map[uint64]string{}, types: map[string]uint32{}, values: map[string]any{}, online: true, reason: "online", timestamp: p.GetTimestamp(), lastSeen: uint64(time.Now().UnixMilli())}
	if t.device != "" {
		e.path += "/" + t.device
	}
	for _, m := range p.Metrics {
		name := m.GetName()
		if name == "" || strings.HasPrefix(name, "_sparkplug_") || m.Datatype == nil {
			return nil, fmt.Errorf("birth metric needs name and datatype; _sparkplug_ is reserved")
		}
		if _, exists := e.types[name]; exists {
			return nil, fmt.Errorf("duplicate birth metric name")
		}
		if m.Alias != nil {
			if _, exists := e.aliases[m.GetAlias()]; exists {
				return nil, fmt.Errorf("duplicate birth alias")
			}
			e.aliases[m.GetAlias()] = name
		}
		v, err := metricValue(m, m.GetDatatype())
		if err != nil {
			return nil, err
		}
		e.types[name] = m.GetDatatype()
		if !m.GetIsHistorical() && !m.GetIsTransient() {
			e.values[name] = v
		}
	}
	return e, nil
}

func metricValue(m *pb.Payload_Metric, dt uint32) (any, error) {
	if !((dt >= 1 && dt <= 15) || dt == 17 || dt == 18) {
		return nil, fmt.Errorf("unsupported Sparkplug datatype %d (only scalar, Bytes and File supported)", dt)
	}
	if m.GetIsNull() {
		return nil, nil
	}
	bad := func() (any, error) { return nil, fmt.Errorf("value does not match Sparkplug datatype %d", dt) }
	switch dt {
	case 1, 2, 3, 5, 6, 7:
		v, ok := m.Value.(*pb.Payload_Metric_IntValue)
		if !ok {
			return bad()
		}
		switch dt {
		case 1:
			if v.IntValue > 255 {
				return bad()
			}
			return int8(v.IntValue), nil
		case 2:
			if v.IntValue > 65535 {
				return bad()
			}
			return int16(v.IntValue), nil
		case 3:
			return int32(v.IntValue), nil
		case 5:
			if v.IntValue > 255 {
				return bad()
			}
		case 6:
			if v.IntValue > 65535 {
				return bad()
			}
		}
		return v.IntValue, nil
	case 4, 8, 13:
		v, ok := m.Value.(*pb.Payload_Metric_LongValue)
		if !ok {
			return bad()
		}
		if dt == 4 {
			return strconv.FormatInt(int64(v.LongValue), 10), nil
		}
		return strconv.FormatUint(v.LongValue, 10), nil
	case 9:
		v, ok := m.Value.(*pb.Payload_Metric_FloatValue)
		if !ok || math.IsNaN(float64(v.FloatValue)) || math.IsInf(float64(v.FloatValue), 0) {
			return bad()
		}
		return v.FloatValue, nil
	case 10:
		v, ok := m.Value.(*pb.Payload_Metric_DoubleValue)
		if !ok || math.IsNaN(v.DoubleValue) || math.IsInf(v.DoubleValue, 0) {
			return bad()
		}
		return v.DoubleValue, nil
	case 11:
		v, ok := m.Value.(*pb.Payload_Metric_BooleanValue)
		if !ok {
			return bad()
		}
		return v.BooleanValue, nil
	case 12, 14, 15:
		v, ok := m.Value.(*pb.Payload_Metric_StringValue)
		if !ok {
			return bad()
		}
		return v.StringValue, nil
	case 17, 18:
		v, ok := m.Value.(*pb.Payload_Metric_BytesValue)
		if !ok {
			return bad()
		}
		return base64.StdEncoding.EncodeToString(v.BytesValue), nil
	}
	return bad()
}

func (s *sparkState) snapshot() map[string]map[string]any {
	out := make(map[string]map[string]any, len(s.entities))
	for id, e := range s.entities {
		data := map[string]any{"_sparkplug_online": e.online, "_sparkplug_state": e.reason, "_sparkplug_timestamp": e.timestamp, "_sparkplug_last_seen": e.lastSeen, "_sparkplug_rejected_messages": s.rejected}
		if s.lastError != "" {
			data["_sparkplug_last_error"] = s.lastError
		}
		if e.online {
			for k, v := range e.values {
				data[k] = v
			}
		}
		out[id] = data
	}
	return out
}
