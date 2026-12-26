package main

import (
	"flag"
	"log"
	"net"
	"os"
	"os/signal"
	"syscall"

	"github.com/ThingsPanel/thingspanel-connector-kit/connectors/dnp3/internal/sample"
)

func main() {
	addr := flag.String("listen", "127.0.0.1:20000", "local DNP3 TCP listen address")
	flag.Parse()
	s, err := sample.New()
	if err != nil {
		log.Fatal(err)
	}
	defer s.Close()
	l, err := net.Listen("tcp", *addr)
	if err != nil {
		log.Fatal(err)
	}
	defer l.Close()
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(stop)
	go func() { <-stop; s.Close(); l.Close() }()
	log.Printf("offline sample DNP3 outstation=10 master=1 listening=%s", l.Addr())
	if err := s.Serve(l); err != nil {
		log.Print(err)
	}
}
