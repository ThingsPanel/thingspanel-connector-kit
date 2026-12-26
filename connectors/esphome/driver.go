package main

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net"
	"strconv"
	"strings"
	"time"

	esphome "github.com/richard87/esphome-apiclient"
	"github.com/richard87/esphome-apiclient/pb"
	"google.golang.org/protobuf/proto"
)

const defaultPort = "6053"

// nativeClient is the small read-only surface used by the driver and tests.
type nativeClient interface {
	DeviceInfo() (*pb.DeviceInfoResponse, error)
	ListEntitiesWithTimeout(time.Duration) ([]proto.Message, error)
	Entities() *esphome.EntityRegistry
	SubscribeStates(func(proto.Message)) (func(), error)
	Close() error
}

var dialNative = func(ctx context.Context, address, key string, timeout time.Duration) (nativeClient, error) {
	options := []esphome.Option{esphome.WithClientInfo("ThingsPanel ESPHome connector")}
	if key != "" {
		options = append(options, esphome.WithEncryptionKey(key))
	}
	return esphome.DialWithContext(ctx, address, timeout, options...)
}

func Schema() map[string]any {
	return map[string]any{
		"type":     "object",
		"required": []string{"host"},
		"properties": map[string]any{
			"host":            map[string]any{"type": "string", "title": "ESPHome 地址", "description": "主机名或 IP，可带端口；默认端口 6053", "examples": []string{"192.168.1.20:6053"}},
			"encryption_key":  map[string]any{"type": "string", "format": "password", "title": "Native API 加密密钥", "description": "ESPHome api.encryption.key 的 Base64 值。留空时连接未加密 API。"},
			"timeout_seconds": map[string]any{"type": "integer", "title": "连接超时（秒）", "default": 8, "minimum": 1, "maximum": 30},
		},
	}
}

func Discover(ctx context.Context, cfg map[string]any) ([]Device, error) {
	conn, err := connect(ctx, cfg)
	if err != nil {
		return nil, err
	}
	defer conn.client.Close()
	if _, err := conn.client.ListEntitiesWithTimeout(conn.timeout); err != nil {
		return nil, fmt.Errorf("list ESPHome entities: %w", err)
	}
	info, err := conn.client.DeviceInfo()
	if err != nil {
		return nil, fmt.Errorf("read ESPHome device info: %w", err)
	}
	name := strings.TrimSpace(info.Name)
	if name == "" {
		name = strings.TrimSpace(info.FriendlyName)
	}
	if name == "" {
		name = conn.host
	}
	devices := make([]Device, 0)
	for _, e := range conn.client.Entities().Sensors() {
		devices = append(devices, Device{ID: entityID("sensor", e.Key), Name: entityName(e.Name, e.ObjectID), Description: sensorDescription(e.UnitOfMeasurement, e.DeviceClass)})
	}
	for _, e := range conn.client.Entities().BinarySensors() {
		devices = append(devices, Device{ID: entityID("binary_sensor", e.Key), Name: entityName(e.Name, e.ObjectID), Description: e.DeviceClass})
	}
	for _, e := range conn.client.Entities().TextSensors() {
		devices = append(devices, Device{ID: entityID("text_sensor", e.Key), Name: entityName(e.Name, e.ObjectID), Description: e.DeviceClass})
	}
	for i := range devices {
		devices[i].Description = strings.TrimSpace(name + " · " + devices[i].Description)
	}
	sortDevices(devices)
	if len(devices) == 0 {
		return nil, errors.New("ESPHome API returned no supported sensor entities")
	}
	return devices, nil
}

func Collect(ctx context.Context, cfg map[string]any) (map[string]map[string]any, error) {
	conn, err := connect(ctx, cfg)
	if err != nil {
		return nil, err
	}
	defer conn.client.Close()
	if _, err := conn.client.ListEntitiesWithTimeout(conn.timeout); err != nil {
		return nil, fmt.Errorf("list ESPHome entities: %w", err)
	}
	updates := make(chan struct{}, 1)
	unsubscribe, err := conn.client.SubscribeStates(func(proto.Message) {
		select {
		case updates <- struct{}{}:
		default:
		}
	})
	if err != nil {
		return nil, fmt.Errorf("subscribe to ESPHome states: %w", err)
	}
	defer unsubscribe()
	// A fresh native API connection emits the current states after subscription.
	// Wait briefly for those frames, with a hard cap from the configured timeout.
	wait := 1200 * time.Millisecond
	if conn.timeout < wait {
		wait = conn.timeout
	}
	deadline := time.NewTimer(wait)
	defer deadline.Stop()
	quiet := time.NewTimer(wait)
	defer quiet.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-deadline.C:
			return snapshot(conn.client.Entities()), nil
		case <-quiet.C:
			return snapshot(conn.client.Entities()), nil
		case <-updates:
			if !quiet.Stop() {
				select {
				case <-quiet.C:
				default:
				}
			}
			quiet.Reset(250 * time.Millisecond)
		}
	}
}

type connection struct {
	client  nativeClient
	host    string
	timeout time.Duration
}

func connect(ctx context.Context, cfg map[string]any) (*connection, error) {
	host := strings.TrimSpace(value(cfg, "host"))
	if host == "" {
		return nil, errors.New("host is required")
	}
	if _, _, err := net.SplitHostPort(host); err != nil {
		bareHost := strings.Trim(host, "[]")
		if strings.Contains(err.Error(), "missing port in address") || net.ParseIP(bareHost) != nil {
			host = net.JoinHostPort(bareHost, defaultPort)
		} else {
			return nil, fmt.Errorf("invalid host %q: %w", host, err)
		}
	}
	key := value(cfg, "encryption_key")
	seconds := 8
	if raw, ok := cfg["timeout_seconds"]; ok {
		switch n := raw.(type) {
		case float64:
			seconds = int(n)
		case int:
			seconds = n
		case string:
			if v, err := strconv.Atoi(n); err == nil {
				seconds = v
			}
		}
	}
	if seconds < 1 || seconds > 30 {
		return nil, errors.New("timeout_seconds must be between 1 and 30")
	}
	timeout := time.Duration(seconds) * time.Second
	client, err := dialNative(ctx, host, key, timeout)
	if err != nil {
		return nil, fmt.Errorf("connect ESPHome Native API at %s: %w", host, err)
	}
	return &connection{client: client, host: host, timeout: timeout}, nil
}

func entityID(domain string, key uint32) string {
	return domain + ":" + strconv.FormatUint(uint64(key), 10)
}
func entityName(name, objectID string) string {
	if strings.TrimSpace(name) != "" {
		return strings.TrimSpace(name)
	}
	return strings.TrimSpace(objectID)
}
func sensorDescription(unit, class string) string {
	parts := []string{}
	if class != "" {
		parts = append(parts, class)
	}
	if unit != "" {
		parts = append(parts, unit)
	}
	return strings.Join(parts, ", ")
}
func sortDevices(ds []Device) {
	for i := 1; i < len(ds); i++ {
		for j := i; j > 0 && ds[j].ID < ds[j-1].ID; j-- {
			ds[j], ds[j-1] = ds[j-1], ds[j]
		}
	}
}

func snapshot(reg *esphome.EntityRegistry) map[string]map[string]any {
	out := map[string]map[string]any{}
	for _, e := range reg.Sensors() {
		if !e.MissingState && !math.IsNaN(float64(e.State)) && !math.IsInf(float64(e.State), 0) {
			out[entityID("sensor", e.Key)] = map[string]any{"value": float64(e.State), "unit": e.UnitOfMeasurement}
		}
	}
	for _, e := range reg.BinarySensors() {
		if !e.MissingState {
			out[entityID("binary_sensor", e.Key)] = map[string]any{"value": e.State}
		}
	}
	for _, e := range reg.TextSensors() {
		if !e.MissingState {
			out[entityID("text_sensor", e.Key)] = map[string]any{"value": e.State}
		}
	}
	return out
}
