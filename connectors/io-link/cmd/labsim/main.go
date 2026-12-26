// labsim serves the documented ifm IoT Core protocol for fleet platform acceptance.
package main

import (
	"flag"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/ThingsPanel/thingspanel-connector-kit/connectors/io-link/internal/ifmreplay"
)

func main() {
	listen := flag.String("listen", "0.0.0.0:8080", "listen address")
	fixture := flag.String("fixture", "master.json", "snapshot relative to /sim")
	flag.Parse()
	f, err := os.Open(*fixture)
	if err != nil {
		log.Fatal(err)
	}
	snapshot, err := ifmreplay.Load(f)
	_ = f.Close()
	if err != nil {
		log.Fatal(err)
	}
	server := &http.Server{Addr: *listen, Handler: ifmreplay.Handler(snapshot, "", ""), ReadHeaderTimeout: 3 * time.Second, ReadTimeout: 5 * time.Second, WriteTimeout: 5 * time.Second, IdleTimeout: 15 * time.Second}
	log.Printf("ifm IO-Link lab master on %s", *listen)
	log.Fatal(server.ListenAndServe())
}
