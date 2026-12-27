package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	sdk "github.com/thingspanel/device-connector-sdk-go"
)

func TestListDevicesDiscoversAndPaginates(t *testing.T) {
	service := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer test-key" {
			t.Fatalf("unexpected auth header")
		}
		_, _ = w.Write([]byte(`{"devices":[{"id":"weather-1","name":"Weather","type":"temperature","value":21.5,"unit":"C"},{"id":"tank-2","name":"Tank","type":"level","value":75,"unit":"%"}]}`))
	}))
	defer service.Close()
	h := newHandler(sdk.ConnectorInfo{})
	resp, err := h.ListDevices(context.Background(), sdk.DeviceListRequest{Voucher: `{"base_url":"` + service.URL + `","api_key":"test-key"}`, Page: 2, PageSize: 1})
	if err != nil {
		t.Fatal(err)
	}
	if resp.Total != 2 || len(resp.List) != 1 || resp.List[0].DeviceName != "Weather" {
		t.Fatalf("unexpected discovery response: %#v", resp)
	}
	var cfg map[string]any
	if err := json.Unmarshal([]byte(resp.List[0].ProtocolConfig), &cfg); err != nil {
		t.Fatal(err)
	}
	if cfg["remote_id"] != "weather-1" || cfg["device_number"] != resp.List[0].DeviceNumber {
		t.Fatal("discovery identity must preserve original device_number")
	}
}

func TestServiceClientRejectsMissingCredential(t *testing.T) {
	if _, err := newServiceClient(map[string]any{"base_url": "http://localhost:8080"}); err == nil {
		t.Fatal("expected missing API key error")
	}
}

func TestReconcilePreservesDiscoveryIdentity(t *testing.T) {
	context := context.Background()
	number := deviceNumber("weather-1")
	backend := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.URL.Path != "/api/v1/plugin/service/access/list" || r.Header.Get("Authorization") != "Bearer runtime-only" {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"data": []map[string]any{
			{"voucher": map[string]any{"api_key": "tenant-fixture", "base_url": "http://example.invalid"}, "devices": []map[string]any{
				{"id": "platform-id", "device_number": "svc-platform-namespaced", "protocol_config": map[string]any{"device_number": number, "remote_id": "weather-1", "metric": "temperature", "api_key": "bad-override", "base_url": "http://other.invalid"}, "voucher": map[string]any{"username": "mqtt-only"}},
			}},
		}})
	}))
	defer backend.Close()
	info := sdk.ConnectorInfo{BackendURL: backend.URL, RuntimeToken: "runtime-only", ServiceIdentifier: "example-service"}
	h := newHandler(info)
	if err := reconcileOnce(context, sdk.NewPlatformClient(info, nil), h); err != nil {
		t.Fatal(err)
	}
	bindings, tokens := h.snapshot()
	c := bindings["platform-id"]
	if c["device_number"] != number || c["remote_id"] != "weather-1" || c["metric"] != "temperature" || c["api_key"] != "tenant-fixture" || c["base_url"] != "http://example.invalid" || tokens["platform-id"] != "mqtt-only" {
		t.Fatal("binding lost original identity or changed access-point credentials")
	}
}
