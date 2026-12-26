//go:build !linux

package main

import (
	"context"
	"errors"
)

func readSocketCAN(context.Context, string, int) ([]canFrame, error) {
	return nil, errors.New("SocketCAN raw sockets are supported on Linux only")
}
