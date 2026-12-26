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
	listen := flag.String("listen", "127.0.0.1:18080", "listen address")
	fixture := flag.String("fixture", "testdata/master.json", "ifm response fixture")
	cert := flag.String("tls-cert", "", "optional TLS PEM certificate")
	key := flag.String("tls-key", "", "optional TLS PEM private key")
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
	server := &http.Server{Addr: *listen, Handler: ifmreplay.Handler(snapshot, os.Getenv("IFM_REPLAY_USER"), os.Getenv("IFM_REPLAY_PASSWORD")), ReadHeaderTimeout: 3 * time.Second, ReadTimeout: 5 * time.Second, WriteTimeout: 5 * time.Second, IdleTimeout: 15 * time.Second}
	log.Printf("offline ifm getdatamulti replay on %s; fixture=%s", *listen, *fixture)
	if *cert != "" || *key != "" {
		err = server.ListenAndServeTLS(*cert, *key)
	} else {
		err = server.ListenAndServe()
	}
	log.Fatal(err)
}
