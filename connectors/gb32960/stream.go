package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"time"

	"github.com/ThingsPanel/thingspanel-connector-kit/connectors/gb32960/internal/gb2016"
)

// collectStream consumes original GB32960 bytes from a trusted raw TCP mirror.
// This optional bridge transport is distinct from a T-BOX's outbound session:
// it does not log into a vehicle, send commands or acknowledge mirrored frames.
func collectStream(parent context.Context, address string, maxAge time.Duration) (map[string]map[string]any, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil || host == "" || port == "" {
		return nil, fmt.Errorf("tcp_address must be host:port")
	}
	ctx, cancel := context.WithTimeout(parent, 2*time.Second)
	defer cancel()
	conn, err := (&net.Dialer{Timeout: time.Second}).DialContext(ctx, "tcp", address)
	if err != nil {
		return nil, fmt.Errorf("connect GB32960 raw mirror: %w", err)
	}
	defer conn.Close()
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	defer stop()
	deadline, _ := ctx.Deadline()
	_ = conn.SetReadDeadline(deadline)
	out := map[string]map[string]any{}
	stamps := map[string]time.Time{}
	for i := 0; i < 256; i++ {
		frame, err := gb2016.Read(conn)
		if err != nil {
			if parent.Err() != nil {
				return nil, parent.Err()
			}
			var ne net.Error
			if len(out) > 0 && (errors.Is(err, io.EOF) || (errors.As(err, &ne) && ne.Timeout())) {
				return out, nil
			}
			return nil, fmt.Errorf("read GB32960 raw mirror: %w", err)
		}
		switch frame.Command {
		case 1:
			if err := frame.ValidateLogin(); err != nil {
				return nil, err
			}
			continue
		case 7, 8:
			if len(frame.Data) != 0 {
				return nil, fmt.Errorf("invalid mirrored heartbeat/time request")
			}
			continue
		case 2, 3:
		default:
			return nil, fmt.Errorf("unsupported mirrored command %02x", frame.Command)
		}
		data, stamp, err := frame.Telemetry()
		if err != nil {
			return nil, err
		}
		now := time.Now()
		if now.Sub(stamp) > maxAge || stamp.After(now.Add(5*time.Minute)) {
			continue
		}
		if t, exists := stamps[frame.VIN]; exists && !stamp.After(t) {
			continue
		}
		if len(out) == 0 {
			// Gather any concatenated VINs for a short bounded window; first discovery
			// remains well below four seconds, including when the source stays open.
			end := now.Add(250 * time.Millisecond)
			if end.Before(deadline) {
				_ = conn.SetReadDeadline(end)
			}
		}
		data["received_at"] = now.UTC().Format(time.RFC3339Nano)
		out[frame.VIN] = data
		stamps[frame.VIN] = stamp
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no fresh GB32960 reports in mirror stream")
	}
	return out, nil
}
