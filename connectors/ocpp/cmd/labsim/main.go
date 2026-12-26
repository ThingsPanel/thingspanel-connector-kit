package main

import (
	"context"
	"flag"
	"log"
	"os/signal"
	"syscall"

	"github.com/ThingsPanel/thingspanel-connector-kit/connectors/ocpp/internal/labsim"
)

func main() {
	listen := flag.String("listen", "0.0.0.0:9220", "OCPP bridge listen address")
	flag.Parse()
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	s, err := labsim.Start(ctx, *listen)
	if err != nil {
		log.Fatal(err)
	}
	defer s.Close()
	log.Printf("OCPP lab ready on %s; three authenticated WebSocket charge points active", *listen)
	<-ctx.Done()
}
