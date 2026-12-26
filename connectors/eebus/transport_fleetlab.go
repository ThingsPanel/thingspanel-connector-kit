//go:build fleetlab

package main

import (
	"crypto/tls"
	"fmt"
	"os"

	"github.com/ThingsPanel/thingspanel-connector-kit/connectors/eebus/internal/labship"
	shipapi "github.com/enbility/ship-go/api"
	"github.com/enbility/ship-go/hub"
)

func startEndpointTransport(n *nativeEndpoint, c eebusConfig, certificate tls.Certificate) (func(), error) {
	address := os.Getenv("EEBUS_LAB_PEER")
	if address == "" {
		return nil, fmt.Errorf("fleetlab requires EEBUS_LAB_PEER=host:port; multicast is intentionally disabled")
	}
	if len(c.SKIs) != 1 {
		return nil, fmt.Errorf("fleetlab requires exactly one trusted simulator SKI")
	}
	discovery := &labship.Discovery{Address: address, SKI: c.SKIs[0]}
	transport := hub.NewHub(n.service, discovery, c.Port, certificate, n.service.LocalService())
	transport.RegisterRemoteSKI(c.SKIs[0])
	// Queue the first initiation explicitly, avoiding SHIP's randomized mDNS
	// double-connection delay. The lab peer only accepts incoming connections.
	transport.ServiceForSKI(c.SKIs[0]).ConnectionStateDetail().SetState(shipapi.ConnectionStateQueued)
	transport.Start()
	return transport.Shutdown, nil
}
