// replay sends deterministic, real MAVLink binary frames to a local test endpoint.
package main

import (
	"bufio"
	"encoding/hex"
	"flag"
	"fmt"
	"net"
	"os"
	"time"
)

func main() {
	transport := flag.String("transport", "udp", "udp sends to address; tcp listens for connector connections")
	address := flag.String("address", "127.0.0.1:14550", "target UDP address or local TCP listen address")
	fixture := flag.String("fixture", "testdata/telemetry.hex", "one complete MAVLink frame per hex line")
	interval := flag.Duration("interval", 250*time.Millisecond, "repeat interval")
	flag.Parse()
	if *interval <= 0 {
		fatal(fmt.Errorf("interval must be positive"))
	}
	file, err := os.Open(*fixture)
	if err != nil {
		fatal(err)
	}
	defer file.Close()
	var frames [][]byte
	scan := bufio.NewScanner(file)
	for scan.Scan() {
		b, e := hex.DecodeString(scan.Text())
		if e != nil {
			fatal(e)
		}
		if len(b) > 0 {
			frames = append(frames, b)
		}
	}
	if err := scan.Err(); err != nil {
		fatal(err)
	}
	if len(frames) == 0 {
		fatal(fmt.Errorf("empty fixture"))
	}
	send := func(conn net.Conn) {
		defer conn.Close()
		for {
			for _, frame := range frames {
				_ = conn.SetWriteDeadline(time.Now().Add(time.Second))
				if _, err := conn.Write(frame); err != nil {
					return
				}
			}
			time.Sleep(*interval)
		}
	}
	switch *transport {
	case "udp":
		conn, err := net.Dial("udp", *address)
		if err != nil {
			fatal(err)
		}
		// UDP may receive ICMP while the connector's sampling listener is closed. Reopen and retry.
		for {
			send(conn)
			time.Sleep(*interval)
			conn, err = net.Dial("udp", *address)
			if err != nil {
				fatal(err)
			}
		}
	case "tcp":
		listener, err := net.Listen("tcp", *address)
		if err != nil {
			fatal(err)
		}
		defer listener.Close()
		fmt.Fprintf(os.Stderr, "MAVLink fixture TCP listening on %s\n", listener.Addr())
		for {
			conn, err := listener.Accept()
			if err != nil {
				fatal(err)
			}
			go send(conn)
		}
	default:
		fatal(fmt.Errorf("transport must be udp or tcp"))
	}
}
func fatal(err error) { fmt.Fprintln(os.Stderr, err); os.Exit(1) }
