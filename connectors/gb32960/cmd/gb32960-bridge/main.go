package main

import (
	"context"
	"flag"
	"github.com/ThingsPanel/thingspanel-connector-kit/connectors/gb32960/internal/gb2016"
	"log"
	"net"
	"os/signal"
	"strings"
	"syscall"
)

func main() {
	addr := flag.String("listen", "127.0.0.1:32960", "T-BOX TCP listen address")
	dir := flag.String("spool-dir", "", "absolute raw frame spool directory")
	vins := flag.String("vins", "", "required comma-separated VIN admission allowlist")
	flag.Parse()
	allowed := map[string]bool{}
	for _, v := range strings.Split(*vins, ",") {
		v = strings.TrimSpace(v)
		if !gb2016.ValidVIN(v) {
			log.Fatal("-vins requires valid 17-character VINs")
		}
		allowed[v] = true
	}
	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()
	l, e := net.Listen("tcp", *addr)
	if e != nil {
		log.Fatal(e)
	}
	defer l.Close()
	log.Printf("GB/T 32960.3-2016 TCP receiver: %s", l.Addr())
	if e = (&gb2016.Bridge{Dir: *dir, Allowed: allowed}).Serve(ctx, l); e != nil {
		log.Fatal(e)
	}
}
