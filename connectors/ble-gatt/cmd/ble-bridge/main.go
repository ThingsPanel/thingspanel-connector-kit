// ble-bridge runs on a Linux BLE gateway with system D-Bus access.
package main

import (
	"flag"
	"github.com/ThingsPanel/thingspanel-connector-kit/connectors/ble-gatt/internal/bluez"
	"github.com/ThingsPanel/thingspanel-connector-kit/connectors/ble-gatt/internal/gateway"
	"log"
	"net/http"
	"os"
	"time"
)

func main() {
	listen := flag.String("listen", "127.0.0.1:8080", "listen address")
	cert := flag.String("tls-cert", "", "TLS certificate file")
	key := flag.String("tls-key", "", "TLS private key file")
	flag.Parse()
	token := os.Getenv("BLE_BRIDGE_TOKEN")
	if token == "" {
		log.Fatal("BLE_BRIDGE_TOKEN is required")
	}
	srv := &http.Server{Addr: *listen, Handler: gateway.Handler(bluez.Client{}, token), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: 60 * time.Second}
	var err error
	if *cert != "" || *key != "" {
		err = srv.ListenAndServeTLS(*cert, *key)
	} else {
		err = srv.ListenAndServe()
	}
	log.Fatal(err)
}
