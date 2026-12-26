package main

import (
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	defaultEventPath = "/OpenADR2/Simple/2.0b/EiEvent"
)

// OpenADR 2.0b simple-HTTP VEN pull request. VTN authentication is optional
// because deployments commonly use mutual TLS at the HTTP client/proxy layer.
type requestPayload struct {
	XMLName xml.Name      `xml:"http://openadr.org/oadr-2.0b/2012/07 oadrPayload"`
	Signed  requestSigned `xml:"http://openadr.org/oadr-2.0b/2012/07 oadrSignedObject"`
}
type requestSigned struct {
	Request requestEvent `xml:"http://openadr.org/oadr-2.0b/2012/07 oadrRequestEvent"`
}
type requestEvent struct {
	RequestID string         `xml:"http://docs.oasis-open.org/ns/energyinterop/201110/payloads requestID"`
	Event     eiRequestEvent `xml:"http://docs.oasis-open.org/ns/energyinterop/201110 eiRequestEvent"`
}
type eiRequestEvent struct {
	VENID      string `xml:"http://docs.oasis-open.org/ns/energyinterop/201110 venID"`
	ReplyLimit int    `xml:"http://docs.oasis-open.org/ns/energyinterop/201110/payloads replyLimit,omitempty"`
}

type responsePayload struct {
	Signed responseSigned `xml:"oadrSignedObject"`
}
type responseSigned struct {
	Distribute distributeEvent `xml:"oadrDistributeEvent"`
	Response   *eiResponse     `xml:"oadrResponse"`
}
type eiResponse struct {
	Code        string `xml:"eiResponse>responseCode"`
	Description string `xml:"eiResponse>responseDescription"`
}
type distributeEvent struct {
	Events []adrEvent `xml:"oadrEvent"`
}
type adrEvent struct {
	Descriptor   eventDescriptor `xml:"eiEvent>eventDescriptor"`
	ActivePeriod activePeriod    `xml:"eiEvent>eiActivePeriod"`
	Signals      []eventSignal   `xml:"eiEvent>eiEventSignals>eiEventSignal"`
}
type eventDescriptor struct {
	ID           string `xml:"eventID"`
	Modification uint32 `xml:"modificationNumber"`
	Status       string `xml:"eventStatus"`
	Created      string `xml:"createdDateTime"`
	Comment      string `xml:"vtnComment"`
}
type activePeriod struct {
	Start    string `xml:"properties>dtstart>date-time"`
	Duration string `xml:"properties>duration>duration"`
}
type eventSignal struct {
	Name      string     `xml:"signalName"`
	Type      string     `xml:"signalType"`
	ID        string     `xml:"signalID"`
	Intervals []interval `xml:"intervals>interval"`
}
type interval struct {
	Start    int    `xml:"uid>text"`
	Duration string `xml:"duration>duration"`
	Value    string `xml:"signalPayload>payloadFloat>value"`
}

func Schema() map[string]any {
	return map[string]any{
		"type": "object", "title": "OpenADR 2.0b 事件接入点",
		"required": []string{"endpoint", "ven_id"},
		"properties": map[string]any{
			"endpoint":        map[string]any{"type": "string", "title": "VTN EiEvent 地址", "description": "OpenADR 2.0b Simple HTTP EiEvent 地址，或 VTN 根 URL"},
			"ven_id":          map[string]any{"type": "string", "title": "VEN ID"},
			"username":        map[string]any{"type": "string", "title": "HTTP 用户名（可选）"},
			"password":        map[string]any{"type": "string", "title": "HTTP 密码（可选）", "format": "password"},
			"timeout_seconds": map[string]any{"type": "integer", "title": "请求超时秒数", "default": 15, "minimum": 1, "maximum": 120},
		},
	}
}

func Discover(ctx context.Context, cfg map[string]any) ([]Device, error) {
	events, err := fetchEvents(ctx, cfg)
	if err != nil {
		return nil, err
	}
	devices := make([]Device, 0, len(events))
	seen := make(map[string]bool)
	for _, e := range events {
		id := strings.TrimSpace(e.Descriptor.ID)
		if id == "" {
			return nil, errors.New("VTN returned an event without eventID")
		}
		if seen[id] {
			continue
		}
		seen[id] = true
		name := id
		if e.Descriptor.Comment != "" {
			name += " — " + e.Descriptor.Comment
		}
		devices = append(devices, Device{ID: id, Name: name, Description: fmt.Sprintf("OpenADR event status=%s modification=%d", e.Descriptor.Status, e.Descriptor.Modification)})
	}
	return devices, nil
}

func Collect(ctx context.Context, cfg map[string]any) (map[string]map[string]any, error) {
	events, err := fetchEvents(ctx, cfg)
	if err != nil {
		return nil, err
	}
	result := make(map[string]map[string]any, len(events))
	for _, e := range events {
		id := strings.TrimSpace(e.Descriptor.ID)
		if id == "" {
			continue
		}
		data := map[string]any{
			"event_id":            id,
			"modification_number": e.Descriptor.Modification,
			"event_status":        e.Descriptor.Status,
			"created_at":          e.Descriptor.Created,
			"active_start":        e.ActivePeriod.Start,
			"active_duration":     e.ActivePeriod.Duration,
			"signals":             collectSignals(e.Signals),
		}
		if e.Descriptor.Comment != "" {
			data["comment"] = e.Descriptor.Comment
		}
		result[id] = data
	}
	return result, nil
}

func collectSignals(signals []eventSignal) []map[string]any {
	out := make([]map[string]any, 0, len(signals))
	for _, s := range signals {
		intervals := make([]map[string]any, 0, len(s.Intervals))
		for i, in := range s.Intervals {
			m := map[string]any{"index": i, "interval_id": in.Start, "value": in.Value}
			if in.Duration != "" {
				m["duration"] = in.Duration
			}
			intervals = append(intervals, m)
		}
		out = append(out, map[string]any{"signal_id": s.ID, "name": s.Name, "type": s.Type, "intervals": intervals})
	}
	return out
}

func fetchEvents(ctx context.Context, cfg map[string]any) ([]adrEvent, error) {
	endpoint, err := eventEndpoint(stringValue(cfg, "endpoint"))
	if err != nil {
		return nil, err
	}
	ven := strings.TrimSpace(stringValue(cfg, "ven_id"))
	if ven == "" {
		return nil, errors.New("ven_id is required")
	}
	requestID := fmt.Sprintf("tp-%d", time.Now().UnixNano())
	body, err := xml.Marshal(requestPayload{Signed: requestSigned{Request: requestEvent{RequestID: requestID, Event: eiRequestEvent{VENID: ven, ReplyLimit: 100}}}})
	if err != nil {
		return nil, fmt.Errorf("encode OpenADR request: %w", err)
	}
	body = append([]byte(xml.Header), body...)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("create VTN request: %w", err)
	}
	req.Header.Set("Content-Type", "application/xml; charset=utf-8")
	req.Header.Set("Accept", "application/xml, text/xml")
	if user := stringValue(cfg, "username"); user != "" {
		req.SetBasicAuth(user, stringValue(cfg, "password"))
	}
	client := &http.Client{Timeout: time.Duration(intValue(cfg, "timeout_seconds", 15)) * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("request OpenADR events: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		return nil, fmt.Errorf("VTN returned HTTP %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return nil, fmt.Errorf("read VTN response: %w", err)
	}
	var payload responsePayload
	if err := xml.Unmarshal(data, &payload); err != nil {
		return nil, fmt.Errorf("decode OpenADR response: %w", err)
	}
	if payload.Signed.Response != nil && payload.Signed.Response.Code != "200" && payload.Signed.Response.Code != "" {
		return nil, fmt.Errorf("VTN OpenADR response %s: %s", payload.Signed.Response.Code, payload.Signed.Response.Description)
	}
	return payload.Signed.Distribute.Events, nil
}

func eventEndpoint(raw string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "", errors.New("endpoint must be an absolute http(s) URL")
	}
	if u.Path == "" || u.Path == "/" {
		u.Path = defaultEventPath
	}
	return u.String(), nil
}
func stringValue(m map[string]any, key string) string {
	v, _ := m[key].(string)
	return strings.TrimSpace(v)
}
func intValue(m map[string]any, key string, fallback int) int {
	switch v := m[key].(type) {
	case int:
		if v > 0 {
			return v
		}
	case int64:
		if v > 0 {
			return int(v)
		}
	case float64:
		if v > 0 {
			return int(v)
		}
	}
	return fallback
}
