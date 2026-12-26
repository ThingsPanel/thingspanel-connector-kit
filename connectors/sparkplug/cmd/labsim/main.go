package main

import (
	"context"
	"flag"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/ThingsPanel/thingspanel-connector-kit/connectors/sparkplug/internal/labsim"
)

func main() {
	address := flag.String("listen", "0.0.0.0:1883", "MQTT bind address")
	flag.Parse()
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	s, err := labsim.Start(ctx, *address, slog.Default())
	if err != nil {
		slog.Error("simulator failed", "error", err)
		os.Exit(1)
	}
	slog.Info("Sparkplug MQTT source ready", "listen", s.Address, "group", "Demo", "node", "edge-1")
	<-ctx.Done()
	s.Close()
}
