// labsim serves deterministic OPC UA Robotics-like telemetry over the real
// OPC UA TCP binary protocol. It is intended only for fleet live acceptance.
package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/gopcua/opcua/id"
	"github.com/gopcua/opcua/server"
	"github.com/gopcua/opcua/ua"
)

func main() {
	port := "4840"
	if p := os.Getenv("OPCUA_PORT"); p != "" {
		port = p
	}
	srv := server.New(server.EndPoint("0.0.0.0", mustPort(port)), server.EnableSecurity("None", ua.MessageSecurityModeNone))
	ns := server.NewNodeNameSpace(srv, "http://opcfoundation.org/UA/Robotics/")
	srv.AddNamespace(ns)
	base, err := srv.Namespace(0)
	if err != nil {
		log.Fatal(err)
	}
	base.Objects().AddRef(ns.Objects(), id.Organizes, true)
	joint := ns.AddNewVariableNode("ActualPosition", float64(12.5))
	ns.Objects().AddRef(joint, id.HasComponent, true)
	if err := srv.Start(context.Background()); err != nil {
		log.Fatal(err)
	}
	log.Printf("OPC UA Robotics lab simulator listening at opc.tcp://0.0.0.0:%s", port)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	<-ctx.Done()
	if err := srv.Close(); err != nil {
		log.Printf("close simulator: %v", err)
	}
}

func mustPort(raw string) int {
	var p int
	if _, err := fmt.Sscanf(raw, "%d", &p); err != nil || p < 1 || p > 65535 {
		log.Fatalf("invalid OPCUA_PORT %q", raw)
	}
	return p
}
