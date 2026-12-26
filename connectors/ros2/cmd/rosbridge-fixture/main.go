// Offline protocol fixture only: it has no ROS graph or DDS connection.
package main

import (
	"encoding/json"
	"flag"
	"github.com/gorilla/websocket"
	"log"
	"net/http"
	"os"
	"time"
)

func main() {
	addr := flag.String("listen", "127.0.0.1:9090", "local fixture address")
	path := flag.String("sample", "testdata/rosbridge.json", "sample path")
	flag.Parse()
	b, err := os.ReadFile(*path)
	if err != nil {
		log.Fatal(err)
	}
	var sample struct {
		Response     map[string]any    `json:"topics_response"`
		Publications []json.RawMessage `json:"publications"`
	}
	if err = json.Unmarshal(b, &sample); err != nil {
		log.Fatal(err)
	}
	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		c, err := (&websocket.Upgrader{}).Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer c.Close()
		// Single goroutine owns WebSocket writes and the subscription map.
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
		subs := map[string]bool{}
		ticker := time.NewTicker(200 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case m, ok := <-requests:
				if !ok {
					return
				}
				switch m["op"] {
				case "call_service":
					// Copy to avoid concurrent mutation between clients.
					response := map[string]any{}
					for k, v := range sample.Response {
						response[k] = v
					}
					response["id"] = m["id"]
					response["service"] = m["service"]
					if err := c.WriteJSON(response); err != nil {
						return
					}
				case "subscribe":
					topic, _ := m["topic"].(string)
					subs[topic] = true
				case "unsubscribe":
					topic, _ := m["topic"].(string)
					delete(subs, topic)
				}
			case <-ticker.C:
				for _, raw := range sample.Publications {
					var m struct {
						Topic string `json:"topic"`
					}
					json.Unmarshal(raw, &m)
					if subs[m.Topic] {
						if c.WriteMessage(websocket.TextMessage, raw) != nil {
							return
						}
					}
				}
			}
		}
	})
	log.Printf("OFFLINE FIXTURE, no ROS/DDS: ws://%s", *addr)
	log.Fatal(http.ListenAndServe(*addr, nil))
}
