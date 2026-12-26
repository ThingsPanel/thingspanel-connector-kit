// nmea-fixture serves a repeatable, checksum-valid GGA/RMC sample over TCP.
package main

import (
	"bufio"
	"flag"
	"fmt"
	"log"
	"net"
	"time"
)

func main() {
	addr := flag.String("listen", "127.0.0.1:10110", "TCP listen address")
	flag.Parse()
	listener, err := net.Listen("tcp", *addr)
	if err != nil {
		log.Fatal(err)
	}
	defer listener.Close()
	log.Printf("serving NMEA sample at tcp://%s", listener.Addr())
	for {
		conn, err := listener.Accept()
		if err != nil {
			log.Printf("accept: %v", err)
			continue
		}
		go serve(conn)
	}
}

func serve(conn net.Conn) {
	defer conn.Close()
	w := bufio.NewWriter(conn)
	for {
		if _, err := fmt.Fprintln(w, "$GPGGA,123519,4807.038,N,01131.000,E,1,08,0.9,545.4,M,46.9,M,,*47"); err != nil {
			return
		}
		if _, err := fmt.Fprintln(w, "$GPRMC,123519,A,4807.038,N,01131.000,E,022.4,084.4,230394,003.1,W*6A"); err != nil {
			return
		}
		if err := w.Flush(); err != nil {
			return
		}
		time.Sleep(time.Second)
	}
}
