package main

import (
	"context"
	"net"
)

func dialWSBRTransport(ctx context.Context, socket string) (net.Conn, error) {
	return (&net.Dialer{}).DialContext(ctx, "unix", socket)
}
