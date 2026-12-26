// labsim is only a rosbridge protocol simulator; it never connects to ThingsPanel.
package main

import (
	"flag"
	"log"
	"net/http"
	"time"

	"github.com/ThingsPanel/thingspanel-connector-kit/connectors/ros2/internal/labsim"
)

func main() {
	addr := flag.String("listen", "0.0.0.0:9090", "rosbridge protocol simulator listen address")
	flag.Parse()
	log.Printf("ROS2 LAB SIMULATOR (no DDS/hardware) ws://%s", *addr)
	server := &http.Server{Addr: *addr, Handler: labsim.NewHandler(), ReadHeaderTimeout: 5 * time.Second}
	log.Fatal(server.ListenAndServe())
}
