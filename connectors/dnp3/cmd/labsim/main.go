// labsim is a network DNP3 outstation used by the coordinated platform lab.
package main

import (
	"flag"
	"fmt"
	"log"
	"net"
	"os"
	"os/signal"
	"syscall"

	"github.com/ThingsPanel/thingspanel-connector-kit/connectors/dnp3/internal/sample"
)

func main() {
	addr := flag.String("listen", "0.0.0.0:20000", "DNP3 TCP listen endpoint")
	flag.Parse()
	station, err := sample.New()
	if err != nil {
		log.Fatal(err)
	}
	defer station.Close()
	listener, err := net.Listen("tcp", *addr)
	if err != nil {
		log.Fatal(err)
	}
	defer listener.Close()
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(stop)
	go func() { <-stop; _ = station.Close() }()
	fmt.Printf("DNP3_READY endpoint=%s outstation=10 master=1\n", listener.Addr())
	if err := station.Serve(listener); err != nil {
		log.Fatal(err)
	}
}
