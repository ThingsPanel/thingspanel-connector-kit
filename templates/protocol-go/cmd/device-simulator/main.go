package main

import (
	"bufio"
	"encoding/json"
	"flag"
	"log"
	"math"
	"net"
	"time"
)

type frame struct {
	DeviceNumber string  `json:"device_number"`
	Temperature  float64 `json:"temperature"`
	Humidity     float64 `json:"humidity"`
	Sequence     int64   `json:"sequence"`
}

func main() {
	addr := flag.String("addr", "127.0.0.1:9002", "connector TCP address")
	device := flag.String("device", "demo-001", "device number")
	interval := flag.Duration("interval", 2*time.Second, "send interval")
	flag.Parse()
	for {
		conn, err := net.Dial("tcp", *addr)
		if err != nil {
			log.Printf("connect: %v; retrying", err)
			time.Sleep(time.Second)
			continue
		}
		log.Printf("connected to %s as %s", *addr, *device)
		w := bufio.NewWriter(conn)
		for seq := int64(1); ; seq++ {
			msg := frame{DeviceNumber: *device, Temperature: 20 + 5*math.Sin(float64(seq)/8), Humidity: 50 + 10*math.Sin(float64(seq)/11), Sequence: seq}
			if err := json.NewEncoder(w).Encode(msg); err != nil {
				log.Printf("write: %v", err)
				break
			}
			if err := w.Flush(); err != nil {
				log.Printf("flush: %v", err)
				break
			}
			time.Sleep(*interval)
		}
		_ = conn.Close()
		time.Sleep(time.Second)
	}
}
