//go:build !fleetlab

package main

import (
	"crypto/tls"
	"fmt"
	"github.com/ThingsPanel/thingspanel-connector-kit/connectors/eebus/internal/labship"
	shipapi "github.com/enbility/ship-go/api"
	"github.com/enbility/ship-go/hub"
)

func startEndpointTransport(n *nativeEndpoint, c eebusConfig, certificate tls.Certificate) (func(), error) {
	if c.PeerAddress != "" {
		if len(c.SKIs) != 1 {
			return nil, fmt.Errorf("peer_address requires exactly one trusted SKI")
		}
		discovery := &labship.Discovery{Address: c.PeerAddress, SKI: c.SKIs[0]}
		transport := hub.NewHub(n.service, discovery, c.Port, certificate, n.service.LocalService())
		transport.RegisterRemoteSKI(c.SKIs[0])
		transport.ServiceForSKI(c.SKIs[0]).ConnectionStateDetail().SetState(shipapi.ConnectionStateQueued)
		transport.Start()
		return transport.Shutdown, nil
	}
	for _, ski := range c.SKIs {
		n.service.RegisterRemoteSKI(ski)
	}
	n.service.Start()
	return n.service.Shutdown, nil
}
