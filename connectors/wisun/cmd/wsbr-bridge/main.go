// wsbr-bridge exposes only the fixed read-only wsbrd snapshot operation.
package main

import (
	"github.com/ThingsPanel/thingspanel-connector-kit/connectors/wisun/internal/bridge"
	"log"
	"net/http"
	"os"
	"strings"
	"time"
)

func main() {
	tokenFile := os.Getenv("WSBR_BRIDGE_TOKEN_FILE")
	token, err := os.ReadFile(tokenFile)
	if err != nil || len(strings.TrimSpace(string(token))) == 0 {
		log.Fatal("WSBR_BRIDGE_TOKEN_FILE must contain a nonempty token")
	}
	socket := os.Getenv("WSBR_BUS_SOCKET")
	if socket == "" {
		socket = "/run/dbus/system_bus_socket"
	}
	addr := os.Getenv("WSBR_BRIDGE_LISTEN")
	if addr == "" {
		addr = "127.0.0.1:8443"
	}
	server := &http.Server{Addr: addr, Handler: bridge.Handler(socket, strings.TrimSpace(string(token))), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 10 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 8192}
	cert, key := os.Getenv("WSBR_BRIDGE_TLS_CERT"), os.Getenv("WSBR_BRIDGE_TLS_KEY")
	if cert != "" && key != "" {
		err = server.ListenAndServeTLS(cert, key)
	} else if os.Getenv("WSBR_BRIDGE_ALLOW_HTTP") == "true" {
		err = server.ListenAndServe()
	} else {
		log.Fatal("TLS certificate/key required, or explicitly set WSBR_BRIDGE_ALLOW_HTTP=true behind a TLS proxy or on an isolated network")
	}
	log.Fatal(err)
}
