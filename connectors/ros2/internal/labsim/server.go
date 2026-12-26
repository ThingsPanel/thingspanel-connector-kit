// Package labsim simulates the rosbridge wire boundary, without ROS/DDS or any
// ThingsPanel reporting path. Every connection has independent subscriptions.
package labsim

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/gorilla/websocket"
)

var topicTypes = map[string]string{"/battery": "sensor_msgs/msg/BatteryState", "/odom": "nav_msgs/msg/Odometry"}
var publications = map[string]json.RawMessage{
	"/battery": json.RawMessage(`{"op":"publish","topic":"/battery","msg":{"voltage":24.5,"percentage":0.8,"present":true,"cell_voltage":[4.1,4.2],"header":{"frame_id":"base_link"}}}`),
	"/odom":    json.RawMessage(`{"op":"publish","topic":"/odom","msg":{"pose":{"pose":{"position":{"x":1.25,"y":-2.5,"z":0}}}}}`),
}

func NewHandler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("rosbridge protocol simulator\n")) })
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		c, err := (&websocket.Upgrader{}).Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer c.Close()
		c.SetReadLimit(1 << 20)
		requests := make(chan map[string]any)
		done := make(chan struct{})
		defer close(done)
		go func() {
			defer close(requests)
			for {
				var m map[string]any
				if c.ReadJSON(&m) != nil {
					return
				}
				select {
				case requests <- m:
				case <-done:
					return
				}
			}
		}()
		// Only this goroutine writes to the connection or accesses subs.
		subs := map[string]string{}
		ticker := time.NewTicker(100 * time.Millisecond)
		defer ticker.Stop()
		send := func(v any) bool { c.SetWriteDeadline(time.Now().Add(2 * time.Second)); return c.WriteJSON(v) == nil }
		status := func(m map[string]any, why string) bool {
			return send(map[string]any{"op": "status", "level": "error", "id": m["id"], "msg": why})
		}
		for {
			select {
			case m, ok := <-requests:
				if !ok {
					return
				}
				switch m["op"] {
				case "call_service":
					response := map[string]any{"op": "service_response", "id": m["id"], "service": m["service"], "result": m["service"] == "/rosapi/topics"}
					if response["result"] == true {
						response["values"] = map[string]any{"topics": []string{"/battery", "/odom"}, "types": []string{topicTypes["/battery"], topicTypes["/odom"]}}
					} else {
						response["values"] = map[string]any{"message": "service not found"}
					}
					if !send(response) {
						return
					}
				case "subscribe":
					topic, _ := m["topic"].(string)
					typ, exists := topicTypes[topic]
					if !exists || (m["type"] != nil && m["type"] != typ) || (m["compression"] != nil && m["compression"] != "none") {
						if !status(m, "unknown topic, type mismatch, or unsupported compression") {
							return
						}
						continue
					}
					id, _ := m["id"].(string)
					subs[topic] = id
				case "unsubscribe":
					topic, _ := m["topic"].(string)
					if m["id"] == nil || m["id"] == subs[topic] {
						delete(subs, topic)
					}
				default:
					if !status(m, "unsupported operation") {
						return
					}
				}
			case <-ticker.C:
				for topic := range subs {
					if !send(publications[topic]) {
						return
					}
				}
			}
		}
	})
	return mux
}
