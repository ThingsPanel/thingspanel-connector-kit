package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	mqtt "github.com/eclipse/paho.mqtt.golang"
)

const defaultListenTimeout = 3 * time.Second

var mqttClientSequence atomic.Uint64

// Schema describes credentials for the DJI Cloud API MQTT endpoint. The DJI
// platform must already authorize this client to subscribe to the airport OSD.
func Schema() map[string]any {
	return map[string]any{
		"type":     "object",
		"title":    "DJI Cloud API MQTT 接入点",
		"required": []string{"broker_url", "gateway_sn", "username", "password"},
		"properties": map[string]any{
			"broker_url":             map[string]any{"type": "string", "title": "MQTT Broker 地址", "description": "例如 ssl://broker.example.com:8883"},
			"gateway_sn":             map[string]any{"type": "string", "title": "机场序列号（SN）"},
			"username":               map[string]any{"type": "string", "title": "DJI Cloud API MQTT 用户名"},
			"password":               map[string]any{"type": "string", "title": "DJI Cloud API MQTT 密码", "x-ui-widget": "password"},
			"client_id":              map[string]any{"type": "string", "title": "MQTT 客户端 ID（可选）"},
			"listen_timeout_seconds": map[string]any{"type": "integer", "title": "发现等待秒数", "minimum": 1, "maximum": 30, "default": 3},
		},
	}
}

func Discover(ctx context.Context, cfg map[string]any) ([]Device, error) {
	c, err := parseConfig(cfg)
	if err != nil {
		return nil, err
	}
	latest, err := receiveOSD(ctx, c, listenTimeout(c))
	if err != nil {
		return nil, err
	}
	if _, ok := latest[c.gatewaySN]; !ok {
		return nil, fmt.Errorf("no valid OSD received for airport %s during discovery window", c.gatewaySN)
	}
	return []Device{{ID: c.gatewaySN, Name: "DJI 机场 " + c.gatewaySN, Description: "DJI Cloud API OSD"}}, nil
}

func Collect(ctx context.Context, cfg map[string]any) (map[string]map[string]any, error) {
	c, err := parseConfig(cfg)
	if err != nil {
		return nil, err
	}
	latest, err := receiveOSD(ctx, c, listenTimeout(c))
	if err != nil {
		return nil, err
	}
	if data, ok := latest[c.gatewaySN]; ok {
		return map[string]map[string]any{c.gatewaySN: data}, nil
	}
	return map[string]map[string]any{}, nil
}

type djiConfig struct {
	brokerURL, gatewaySN, username, password, clientID string
	listenTimeout                                      time.Duration
}

func parseConfig(cfg map[string]any) (djiConfig, error) {
	c := djiConfig{
		brokerURL: strings.TrimSpace(value(cfg, "broker_url")), gatewaySN: strings.TrimSpace(value(cfg, "gateway_sn")),
		username: value(cfg, "username"), password: value(cfg, "password"), clientID: strings.TrimSpace(value(cfg, "client_id")),
		listenTimeout: defaultListenTimeout,
	}
	u, err := url.Parse(c.brokerURL)
	if err != nil || u.Host == "" || (u.Scheme != "tcp" && u.Scheme != "ssl" && u.Scheme != "ws" && u.Scheme != "wss") {
		return djiConfig{}, errors.New("broker_url must be a valid tcp, ssl, ws, or wss MQTT URL")
	}
	if c.gatewaySN == "" || strings.ContainsAny(c.gatewaySN, "+/# ") {
		return djiConfig{}, errors.New("gateway_sn must be a single DJI airport serial number")
	}
	if c.username == "" || c.password == "" {
		return djiConfig{}, errors.New("DJI Cloud API MQTT username and password are required")
	}
	if n, ok := cfg["listen_timeout_seconds"].(float64); ok && n >= 1 && n <= 30 {
		c.listenTimeout = time.Duration(n) * time.Second
	} else if n, ok := cfg["listen_timeout_seconds"].(int); ok && n >= 1 && n <= 30 {
		c.listenTimeout = time.Duration(n) * time.Second
	}
	if c.clientID == "" {
		c.clientID = "thingspanel-dji-" + c.gatewaySN
	}
	return c, nil
}

func listenTimeout(c djiConfig) time.Duration { return c.listenTimeout }

func receiveOSD(ctx context.Context, c djiConfig, window time.Duration) (map[string]map[string]any, error) {
	var mu sync.Mutex
	latest := map[string]map[string]any{}
	connected := make(chan error, 1)
	// A fresh suffix prevents short-lived Discover and Collect subscriptions
	// from evicting each other when the broker enforces MQTT client ID uniqueness.
	clientID := c.clientID + "-" + strconv.FormatInt(time.Now().UnixNano(), 36) + "-" + strconv.FormatUint(mqttClientSequence.Add(1), 36)
	if len(clientID) > 120 {
		clientID = clientID[:120]
	}
	opts := mqtt.NewClientOptions().AddBroker(c.brokerURL).SetClientID(clientID).
		SetUsername(c.username).SetPassword(c.password).SetConnectTimeout(5 * time.Second).
		SetAutoReconnect(false).SetConnectRetry(false)
	opts.SetOnConnectHandler(func(client mqtt.Client) {
		t := client.Subscribe("thing/product/"+c.gatewaySN+"/osd", 0, func(_ mqtt.Client, msg mqtt.Message) {
			data, err := parseOSD(msg.Topic(), msg.Payload(), c.gatewaySN)
			if err == nil {
				mu.Lock()
				latest[c.gatewaySN] = data
				mu.Unlock()
			}
		})
		if !t.WaitTimeout(5 * time.Second) {
			select {
			case connected <- errors.New("MQTT OSD subscription timed out"):
			default:
			}
		} else if t.Error() != nil {
			select {
			case connected <- fmt.Errorf("MQTT OSD subscription failed: %w", t.Error()):
			default:
			}
		} else {
			select {
			case connected <- nil:
			default:
			}
		}
	})
	client := mqtt.NewClient(opts)
	t := client.Connect()
	if !t.WaitTimeout(7 * time.Second) {
		client.Disconnect(100)
		return nil, errors.New("MQTT connection timed out")
	}
	if t.Error() != nil {
		return nil, fmt.Errorf("MQTT connection failed: %w", t.Error())
	}
	defer client.Disconnect(100)
	select {
	case err := <-connected:
		if err != nil {
			return nil, err
		}
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-time.After(5 * time.Second):
		return nil, errors.New("MQTT connection completed without OSD subscription")
	}
	timer := time.NewTimer(window)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-timer.C:
	}
	mu.Lock()
	defer mu.Unlock()
	out := make(map[string]map[string]any, len(latest))
	for id, data := range latest {
		out[id] = data
	}
	return out, nil
}

func parseOSD(topic string, payload []byte, expectedSN string) (map[string]any, error) {
	want := "thing/product/" + expectedSN + "/osd"
	if topic != want {
		return nil, fmt.Errorf("unexpected OSD topic %q", topic)
	}
	var message struct {
		Data map[string]any `json:"data"`
	}
	if err := json.Unmarshal(payload, &message); err != nil {
		return nil, fmt.Errorf("invalid DJI OSD JSON: %w", err)
	}
	if message.Data == nil {
		return nil, errors.New("DJI OSD message has no data object")
	}
	return message.Data, nil
}
