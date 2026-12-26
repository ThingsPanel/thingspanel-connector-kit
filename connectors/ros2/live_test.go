package main

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/ThingsPanel/thingspanel-connector-kit/connectors/ros2/internal/labsim"
)

func TestLiveROS2Case(t *testing.T) {
	b, err := os.ReadFile("live/case.json")
	if err != nil {
		t.Fatal(err)
	}
	var c struct {
		Config   map[string]any `json:"config"`
		ID       string         `json:"remote_id"`
		Expected map[string]any `json:"expected"`
	}
	if err = json.Unmarshal(b, &c); err != nil {
		t.Fatal(err)
	}
	if c.Config["source_id"] != "lab-ros2" || c.Config["url"] != "ws://sim-ros2:9090" {
		t.Fatal("unexpected fleet case identity or address")
	}
	if endpoint := os.Getenv("ROS2_LIVE_URL"); endpoint != "" {
		c.Config["url"] = endpoint
	} else {
		srv := httptest.NewServer(labsim.NewHandler())
		defer srv.Close()
		c.Config["url"] = "ws" + strings.TrimPrefix(srv.URL, "http")
	}
	// The config and real driver are identical to platform input; only the address
	// is replaced for a local isolated test. Each poll reconnects and rediscovers.
	for i := 0; i < 3; i++ {
		started := time.Now()
		devices, err := Discover(context.Background(), c.Config)
		if err != nil {
			t.Fatal(err)
		}
		if time.Since(started) >= 4*time.Second {
			t.Fatal("discovery exceeded 4 seconds")
		}
		if len(devices) != 1 || devices[0].ID != c.ID {
			t.Fatalf("discovery: %+v", devices)
		}
		got, err := Collect(context.Background(), c.Config)
		if err != nil {
			t.Fatal(err)
		}
		raw, err := json.Marshal(got[c.ID])
		if err != nil {
			t.Fatal(err)
		}
		var decoded map[string]any
		if err = json.Unmarshal(raw, &decoded); err != nil {
			t.Fatal(err)
		}
		for key, want := range c.Expected {
			if decoded[key] != want {
				t.Fatalf("poll %d %s: want %v got %v", i, key, want, decoded[key])
			}
		}
		t.Logf("poll %d: discovered %s, verified %v", i, c.ID, c.Expected)
	}
}

func TestLiveROS2SimRejectsInvalidSubscription(t *testing.T) {
	srv := httptest.NewServer(labsim.NewHandler())
	defer srv.Close()
	c, err := parseROSConfig(map[string]any{"url": "ws" + strings.TrimPrefix(srv.URL, "http")})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	s, err := openROS(ctx, c)
	if err != nil {
		t.Fatal(err)
	}
	defer s.close()
	if err = s.send(map[string]any{"op": "subscribe", "topic": "/battery", "type": "std_msgs/msg/String"}); err != nil {
		t.Fatal(err)
	}
	if _, err = s.read(); err == nil || !strings.Contains(err.Error(), "type mismatch") {
		t.Fatalf("expected rosbridge status error: %v", err)
	}
}
