// rest-fixture replays authored offline REST envelopes. It is not a Zenoh router.
package main

import (
	"flag"
	"log"
	"net/http"
	"os"
	"strings"
	"time"
)

func main() {
	listen := flag.String("listen", "127.0.0.1:18000", "local fixture address")
	query := flag.String("query", "testdata/query.json", "query response file, reread each request")
	events := flag.String("events", "testdata/events.sse", "SSE response fixture")
	flag.Parse()
	mux := http.NewServeMux()
	mux.HandleFunc("/thingspanel/demo/**", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/thingspanel/demo/**" {
			http.Error(w, "fixture supports only GET /thingspanel/demo/**", http.StatusBadRequest)
			return
		}
		path := *query
		stream := r.Header.Get("Accept") == "text/event-stream"
		if stream {
			path = *events
		}
		body, err := os.ReadFile(path)
		if err != nil {
			http.Error(w, "fixture unavailable", http.StatusInternalServerError)
			return
		}
		if !stream {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write(body)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-cache")
		flusher, ok := w.(http.Flusher)
		if !ok {
			http.Error(w, "streaming unavailable", http.StatusInternalServerError)
			return
		}
		flusher.Flush()
		for _, frame := range strings.Split(string(body), "\n\n") {
			if strings.TrimSpace(frame) == "" {
				continue
			}
			if _, err := w.Write([]byte(frame + "\n\n")); err != nil {
				return
			}
			flusher.Flush()
			timer := time.NewTimer(20 * time.Millisecond)
			select {
			case <-r.Context().Done():
				timer.Stop()
				return
			case <-timer.C:
			}
		}
		<-r.Context().Done()
	})
	server := &http.Server{Addr: *listen, Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	log.Printf("offline Zenoh REST fixture: http://%s/thingspanel/demo/**", *listen)
	log.Fatal(server.ListenAndServe())
}
