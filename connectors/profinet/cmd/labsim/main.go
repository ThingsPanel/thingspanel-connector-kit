// labsim is a synthetic S7 controller peer for the shared ThingsPanel lab.
// It serves protocol bytes only and never connects to ThingsPanel or MQTT.
package main

import (
	"flag"
	"log"
	"net"
	"os"
	"time"

	"github.com/ThingsPanel/thingspanel-connector-kit/connectors/profinet/internal/s7fixture"
)

func main() {
	listen := flag.String("listen", "0.0.0.0:1102", "S7 TCP listen address")
	path := flag.String("sample", "process-image.json", "process image path, relative to /sim")
	flag.Parse()
	f, err := os.Open(*path)
	if err != nil {
		log.Fatal(err)
	}
	sample, err := s7fixture.Load(f)
	f.Close()
	if err != nil {
		log.Fatal(err)
	}
	ln, err := net.Listen("tcp", *listen)
	if err != nil {
		log.Fatal(err)
	}
	defer ln.Close()
	log.Printf("synthetic S7 IO controller peer listening on %s", ln.Addr())
	for {
		conn, err := ln.Accept()
		if err != nil {
			log.Fatal(err)
		}
		go func() {
			_ = conn.SetDeadline(time.Now().Add(30 * time.Second))
			_ = s7fixture.Serve(conn, sample, s7fixture.Options{})
		}()
	}
}
