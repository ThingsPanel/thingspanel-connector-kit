package main

import (
	"bytes"
	"context"
	"log"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	mqtt "github.com/eclipse/paho.mqtt.golang"
	broker "github.com/mochi-mqtt/server/v2"
	"github.com/mochi-mqtt/server/v2/listeners"
	"github.com/mochi-mqtt/server/v2/packets"
)

const (
	defaultListenerAddress = "0.0.0.0:1883"
	topic                  = "thing/product/LAB-DJI-DOCK-001/osd"
	payload                = `{"tid":"labsim-osd","bid":"labsim-batch","timestamp":1700000000000,"data":{"latitude":39.9,"longitude":116.4,"height":34.17,"mode_code":3,"position_state":{"is_fixed":2,"quality":5}}}`
)

func main() {
	listenerAddress := os.Getenv("DJI_LABSIM_LISTEN")
	if listenerAddress == "" {
		listenerAddress = defaultListenerAddress
	}
	s := broker.New(nil)
	if err := s.AddHook(new(allowFixtureClients), nil); err != nil {
		log.Fatal(err)
	}
	if err := s.AddListener(listeners.NewTCP(listeners.Config{ID: "dji-labsim-mqtt", Address: listenerAddress})); err != nil {
		log.Fatal(err)
	}
	go func() {
		if err := s.Serve(); err != nil {
			log.Printf("MQTT broker stopped: %v", err)
		}
	}()
	time.Sleep(100 * time.Millisecond)
	localAddress := strings.Replace(listenerAddress, "0.0.0.0", "127.0.0.1", 1)
	publisher := mqtt.NewClient(mqtt.NewClientOptions().AddBroker("tcp://" + localAddress).SetClientID("dji-labsim-publisher").SetUsername("lab").SetPassword("lab"))
	ct := publisher.Connect()
	if !ct.WaitTimeout(5*time.Second) || ct.Error() != nil {
		log.Fatalf("simulator MQTT publisher failed to connect: %v", ct.Error())
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	log.Printf("DJI OSD simulator listening on %s, publishing %s", listenerAddress, topic)
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			publisher.Disconnect(100)
			_ = s.Close()
			return
		case <-ticker.C:
			p := publisher.Publish(topic, 0, false, []byte(payload))
			if !p.WaitTimeout(time.Second) || p.Error() != nil {
				log.Printf("publish OSD: %v", p.Error())
			}
		}
	}
}

type allowFixtureClients struct{ broker.HookBase }

func (h *allowFixtureClients) ID() string { return "dji-labsim-allow-test-clients" }
func (h *allowFixtureClients) Provides(b byte) bool {
	return bytes.Contains([]byte{broker.OnConnectAuthenticate, broker.OnACLCheck}, []byte{b})
}
func (h *allowFixtureClients) OnConnectAuthenticate(_ *broker.Client, _ packets.Packet) bool {
	return true
}
func (h *allowFixtureClients) OnACLCheck(_ *broker.Client, _ string, _ bool) bool { return true }
