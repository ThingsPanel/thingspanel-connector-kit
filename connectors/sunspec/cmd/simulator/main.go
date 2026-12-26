// Command simulator serves a synthetic, reproducible SunSpec register map locally.
package main

import (
	"context"
	"flag"
	"log"
	"net"
	"os"
	"os/signal"
	"syscall"

	"github.com/ThingsPanel/thingspanel-connector-kit/connectors/sunspec/internal/modbussim"
)

func main() {
	path := flag.String("fixture", "testdata/sunspec-registers.json", "register capture JSON")
	address := flag.String("listen", "127.0.0.1:15020", "Modbus TCP listen address")
	flag.Parse()
	file, err := os.Open(*path)
	if err != nil {
		log.Fatal(err)
	}
	f, err := modbussim.Load(file)
	_ = file.Close()
	if err != nil {
		log.Fatal(err)
	}
	ln, err := net.Listen("tcp", *address)
	if err != nil {
		log.Fatal(err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	log.Printf("synthetic Modbus TCP fixture: %s unit=%d base=%d", ln.Addr(), f.UnitID, f.Base)
	if err = modbussim.Serve(ctx, ln, f); err != nil {
		log.Fatal(err)
	}
}
