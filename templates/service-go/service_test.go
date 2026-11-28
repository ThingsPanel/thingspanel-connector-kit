package main

import (
	"context"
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
}

func TestServiceClientRejectsMissingCredential(t *testing.T) {
	if _, err := newServiceClient(map[string]any{"base_url": "http://localhost:8080"}); err == nil {
		t.Fatal("expected missing API key error")
	}
}
