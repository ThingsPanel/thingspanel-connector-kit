package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	mqtt "github.com/eclipse/paho.mqtt.golang"
	sdk "github.com/thingspanel/device-connector-sdk-go"
)

// Frame is one newline-delimited JSON telemetry frame from a device.
type Frame struct {
	DeviceNumber string         `json:"device_number"`
	Temperature  float64        `json:"temperature"`
	Humidity     float64        `json:"humidity"`
	Sequence     int64          `json:"sequence"`
	Values       map[string]any `json:"values,omitempty"`
}

type connector struct {
	info     sdk.ConnectorInfo
	platform *sdk.PlatformClient
}

func (c *connector) FormConfig(context.Context) (sdk.FormConfig, error) {
	return sdk.FormConfig{Schema: map[string]any{
		"type": "object", "title": "TCP JSON 接入",
		"properties": map[string]any{
			"listen_addr":                map[string]any{"type": "string", "title": "设备 TCP 监听地址", "default": ":9002"},
			"frame_mode":                 map[string]any{"type": "string", "title": "分帧方式", "enum": []string{"newline_json"}, "default": "newline_json"},
			"telemetry_interval_seconds": map[string]any{"type": "integer", "title": "示例采样间隔（秒）", "default": 5},
		},
	}}, nil
}

func (c *connector) ListDevices(_ context.Context, req sdk.DeviceListRequest) (sdk.DeviceListResponse, error) {
	// In production, discover IDs from the protocol gateway or provisioned inventory.
	// This deterministic sample matches cmd/device-simulator.
	all := []sdk.DiscoveredDevice{{DeviceName: "模拟温湿度计", DeviceNumber: "demo-001", Description: "TCP JSON line simulator", ProtocolConfig: `{"address":"127.0.0.1:9002"}`}}
	page, size := req.Page, req.PageSize
	if page < 1 {
		page = 1
	}
	if size < 1 {
		size = 20
	}
	start := (page - 1) * size
	if start >= len(all) {
		return sdk.DeviceListResponse{Total: len(all), List: []sdk.DiscoveredDevice{}}, nil
	}
	end := start + size
	if end > len(all) {
		end = len(all)
	}
	return sdk.DeviceListResponse{Total: len(all), List: all[start:end]}, nil
}

func (c *connector) runTCP(ctx context.Context, addr string) error {
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	defer ln.Close()
	slog.Info("TCP protocol listener started", "addr", addr)
	go func() { <-ctx.Done(); _ = ln.Close() }()
	for {
		conn, err := ln.Accept()
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return err
		}
		go c.readFrames(ctx, conn)
	}
}

func (c *connector) readFrames(ctx context.Context, conn net.Conn) {
	defer conn.Close()
	scanner := bufio.NewScanner(conn)
	for {
		_ = conn.SetReadDeadline(time.Now().Add(90 * time.Second))
		if !scanner.Scan() {
			break
		}
		var frame Frame
		if err := json.Unmarshal(scanner.Bytes(), &frame); err != nil {
			slog.Warn("invalid TCP frame", "err", err)
			continue
		}
		if err := frame.Validate(); err != nil {
			slog.Warn("invalid telemetry", "err", err)
			continue
		}
		if err := c.publish(ctx, frame); err != nil {
			slog.Warn("telemetry publish failed", "device", frame.DeviceNumber, "err", err)
		}
	}
	if err := scanner.Err(); err != nil && ctx.Err() == nil {
		slog.Warn("TCP frame read failed", "err", err)
	}
}

func (f Frame) Validate() error {
	if strings.TrimSpace(f.DeviceNumber) == "" {
		return fmt.Errorf("device_number is required")
	}
	return nil
}

func (c *connector) publish(ctx context.Context, f Frame) error {
	username, password := "", ""
	if c.info.BackendURL != "" {
		raw, err := c.platform.DeviceConfig(ctx, "", "", f.DeviceNumber)
		if err != nil {
			return err
		}
		var device struct {
			Voucher string `json:"voucher"`
		}
		if err := json.Unmarshal(raw, &device); err != nil {
			return err
		}
		var credentials struct {
			Username string `json:"username"`
			Password string `json:"password"`
		}
		if err := json.Unmarshal([]byte(device.Voucher), &credentials); err != nil || credentials.Username == "" {
			return fmt.Errorf("bound device has no MQTT credentials")
		}
		username, password = credentials.Username, credentials.Password
	} else {
		if f.DeviceNumber == "demo-001" {
			username = strings.TrimSpace(os.Getenv("DEMO_MQTT_USERNAME"))
			password = os.Getenv("DEMO_MQTT_PASSWORD")
		}
		if username == "" {
			slog.Info("frame received in local mode", "device", f.DeviceNumber, "sequence", f.Sequence)
			return nil
		}
	}
	if c.info.MQTTBroker == "" {
		return fmt.Errorf("TP_MQTT_BROKER is not set")
	}
	opts := mqtt.NewClientOptions().AddBroker(c.info.MQTTBroker).SetUsername(username).SetClientID("protocol-go-" + f.DeviceNumber).SetConnectTimeout(5 * time.Second).SetAutoReconnect(false)
	if password != "" {
		opts.SetPassword(password)
	}
	client := mqtt.NewClient(opts)
	token := client.Connect()
	if !token.WaitTimeout(8 * time.Second) {
		return fmt.Errorf("MQTT connect timed out")
	}
	if token.Error() != nil {
		return token.Error()
	}
	defer client.Disconnect(100)
	values := f.Values
	if values == nil {
		values = map[string]any{"temperature": f.Temperature, "humidity": f.Humidity, "sequence": f.Sequence}
	}
	payload, err := json.Marshal(values)
	if err != nil {
		return err
	}
	t := client.Publish("devices/telemetry", 0, false, payload)
	if !t.WaitTimeout(5 * time.Second) {
		return fmt.Errorf("MQTT publish timed out")
	}
	return t.Error()
}

func main() {
	info := sdk.FromEnv()
	if info.ServiceIdentifier == "" || info.InstanceID == "" {
		slog.Error("CONNECTOR_SERVICE_IDENTIFIER and CONNECTOR_INSTANCE_ID are required")
		os.Exit(1)
	}
	addr := strings.TrimSpace(os.Getenv("TCP_LISTEN_ADDR"))
	if addr == "" {
		addr = ":9002"
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	c := &connector{info: info, platform: sdk.NewPlatformClient(info, nil)}
	go func() {
		if err := c.runTCP(ctx, addr); err != nil && ctx.Err() == nil {
			slog.Error("TCP server stopped", "err", err)
			stop()
		}
	}()
	if err := sdk.NewServer(info, c).Run(ctx); err != nil {
		slog.Error("connector stopped", "err", err)
		os.Exit(1)
	}
}
