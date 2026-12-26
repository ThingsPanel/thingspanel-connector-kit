package main

import (
	"context"
	"flag"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	sdk "github.com/thingspanel/device-connector-sdk-go"
)

func main() {
	probePath := flag.String("probe-config", "", "读取接入点 JSON 配置，执行真实 Modbus TCP 发现和采集后退出")
	flag.Parse()
	if *probePath != "" {
		if err := probe(*probePath, os.Stdout); err != nil {
			slog.Error("SunSpec probe failed", "error", err)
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
