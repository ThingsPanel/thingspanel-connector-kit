package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestTP819T197ExactExistingReaderRejectsDifferentModel(t *testing.T) {
	c := pollConfig{Username: "admin", Password: "fixture-only", TimeoutSeconds: 5, Pro4Preview: true}
	id := "sonoffpro3pct120-001122334455"
	info := map[string]any{"id": id, "mac": "00:11:22:33:44:55", "model": "PRO-3PCT120", "initial_password": true, "auth_en": true, "auth_domain": id}
	if _, _, _, e := identity(info, c); e == nil {
		t.Fatal("different meter alias must be rejected")
	}
	hits := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		t.Error("unsupported method contacted network")
		w.WriteHeader(400)
	}))
	defer srv.Close()
	c.Endpoint = srv.URL
	if _, e := rpc(context.Background(), c, srv.Client(), "EnergyMeter.GetStatus", 0, 1, id, time.Now()); e == nil || hits != 0 {
		t.Fatal("unsupported method unexpectedly allowed", e, hits)
	}
	t.Log("existing 1.0.1 model and method guards reject T197; no auth changes or fallback")
}
