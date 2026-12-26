// s7-fixture serves synthetic process image bytes over a real S7 TCP session.
package main

import (
	"flag"
	"log"
	"net"
	"os"

	"github.com/ThingsPanel/thingspanel-connector-kit/connectors/profinet/internal/s7fixture"
)

func main() {
	listen := flag.String("listen", "127.0.0.1:1102", "local S7 test peer address")
	path := flag.String("sample", "testdata/process-image.json", "synthetic process image sample")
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
	log.Printf("OFFLINE SYNTHETIC S7 peer at %s, not a physical PROFINET controller", ln.Addr())
	for {
		conn, err := ln.Accept()
		if err != nil {
			log.Fatal(err)
		}
		go func() { _ = s7fixture.Serve(conn, sample, s7fixture.Options{}) }()
	}
}
