// mock-service is an independently running stand-in for a third-party cloud API.
package main

import (
	"encoding/json"
	"log"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
)

type device struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Type      string    `json:"type"`
	Value     any       `json:"value"`
	Unit      string    `json:"unit"`
	UpdatedAt time.Time `json:"updated_at"`
}

var mu sync.Mutex
var devices = []device{{"weather-01", "Rooftop weather", "temperature", 22.4, "°C", time.Now().UTC()}, {"tank-01", "Water tank", "level", 74.0, "%", time.Now().UTC()}, {"pump-01", "Pump room", "running", true, "", time.Now().UTC()}}

func main() {
	key := os.Getenv("MOCK_API_KEY")
	if key == "" {
		key = "demo-token"
	}
	addr := os.Getenv("MOCK_LISTEN_ADDR")
	if addr == "" {
		addr = ":8080"
	}
	http.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(`{"status":"ok"}`)) })
	http.HandleFunc("GET /api/devices", func(w http.ResponseWriter, r *http.Request) {
		if strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ") != key {
			http.Error(w, "unauthorized", 401)
			return
		}
		mu.Lock()
		defer mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"devices": devices})
	})
	http.HandleFunc("POST /api/devices/{id}/value", func(w http.ResponseWriter, r *http.Request) {
		if strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ") != key {
			http.Error(w, "unauthorized", 401)
			return
		}
		var body struct {
			Value any `json:"value"`
		}
		if json.NewDecoder(r.Body).Decode(&body) != nil {
			http.Error(w, "invalid body", 400)
			return
		}
		mu.Lock()
		defer mu.Unlock()
		for i := range devices {
			if devices[i].ID == r.PathValue("id") {
				devices[i].Value = body.Value
				devices[i].UpdatedAt = time.Now().UTC()
				_ = json.NewEncoder(w).Encode(devices[i])
				return
			}
		}
		http.NotFound(w, r)
	})
	log.Printf("mock service listening on %s (API key configured)", addr)
	log.Fatal(http.ListenAndServe(addr, nil))
}
