package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	sdk "github.com/thingspanel/device-connector-sdk-go"
)

func main() {
	if len(os.Args) > 1 && (os.Args[1] == "bridge" || os.Args[1] == "replay") {
		var err error
		if os.Args[1] == "bridge" {
			err = runBridge(os.Args[2:])
		} else {
			err = runReplay(os.Args[2:])
		}
		if err != nil {
			slog.Error("OCPP command failed", "error", err)
			os.Exit(1)
		}
		return
	}
	info := sdk.FromEnv()
	if info.ServiceIdentifier == "" || info.InstanceID == "" {
		slog.Error("CONNECTOR_SERVICE_IDENTIFIER and CONNECTOR_INSTANCE_ID are required")
		os.Exit(1)
	}
	h := newHandler(info)
	server := sdk.NewServer(info, h)
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	go h.runTelemetry(ctx)
	go startReconciliation(ctx, server.Platform(), h)
	if err := server.Run(ctx); err != nil {
		slog.Error("connector stopped", "error", err)
		os.Exit(1)
	}
}
