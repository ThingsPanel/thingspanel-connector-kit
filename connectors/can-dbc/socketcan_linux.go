//go:build linux

package main

import (
	"context"
	"errors"
	"fmt"
	"golang.org/x/sys/unix"
	"net"
	"time"
)

func readSocketCAN(ctx context.Context, name string, timeoutMS int) ([]canFrame, error) {
	if name == "" {
		return nil, errors.New("interface is required for source_type=socketcan")
	}
	iface, err := net.InterfaceByName(name)
	if err != nil {
		return nil, fmt.Errorf("find SocketCAN interface: %w", err)
	}
	fd, err := unix.Socket(unix.AF_CAN, unix.SOCK_RAW, unix.CAN_RAW)
	if err != nil {
		return nil, fmt.Errorf("open CAN_RAW socket: %w", err)
	}
	defer unix.Close(fd)
	if err = unix.Bind(fd, &unix.SockaddrCAN{Ifindex: iface.Index}); err != nil {
		return nil, fmt.Errorf("bind SocketCAN interface %s: %w", name, err)
	}
	if timeoutMS < 1 {
		timeoutMS = 200
	}
	tv := unix.NsecToTimeval((time.Duration(timeoutMS) * time.Millisecond).Nanoseconds())
	if err = unix.SetsockoptTimeval(fd, unix.SOL_SOCKET, unix.SO_RCVTIMEO, &tv); err != nil {
		return nil, err
	}
	out := []canFrame{}
	buf := make([]byte, 72)
	for {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		n, _, e := unix.Recvfrom(fd, buf, 0)
		if e != nil {
			if e == unix.EAGAIN || e == unix.EWOULDBLOCK || e == unix.EINTR {
				break
			}
			return nil, fmt.Errorf("read SocketCAN: %w", e)
		}
		if n < 8 {
			continue
		}
		id := uint32(buf[0]) | uint32(buf[1])<<8 | uint32(buf[2])<<16 | uint32(buf[3])<<24
		dlc := int(buf[4])
		if dlc > 8 {
			dlc = 8
		}
		if n < 8+dlc {
			continue
		}
		out = append(out, canFrame{id: id & 0x1fffffff, data: append([]byte(nil), buf[8:8+dlc]...)})
	}
	return out, nil
}
