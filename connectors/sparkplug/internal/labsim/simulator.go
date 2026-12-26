// Package labsim provides a real MQTT broker and Sparkplug Protobuf source for
// isolated platform acceptance. It has no platform credentials or telemetry API.
package labsim

import (
	"context"
	"log/slog"
	"net"
	"sync"
	"time"

	pb "github.com/ThingsPanel/thingspanel-connector-kit/connectors/sparkplug/internal/tahu"
	mqtt "github.com/mochi-mqtt/server/v2"
	"github.com/mochi-mqtt/server/v2/hooks/auth"
	"github.com/mochi-mqtt/server/v2/listeners"
	"google.golang.org/protobuf/proto"
)

type Simulator struct {
	Server  *mqtt.Server
	Address string
	cancel  context.CancelFunc
	done    chan struct{}
	once    sync.Once
}

// Start binds address (0.0.0.0:1883 in the lab container, loopback:0 in tests).
func Start(parent context.Context, address string, logger *slog.Logger) (*Simulator, error) {
	server := mqtt.New(&mqtt.Options{InlineClient: true, Logger: logger})
	if err := server.AddHook(new(auth.AllowHook), nil); err != nil {
		return nil, err
	}
	listener := listeners.NewTCP(listeners.Config{ID: "sparkplug-lab", Address: address})
	if err := server.AddListener(listener); err != nil {
		return nil, err
	}
	if err := server.Serve(); err != nil {
		_ = server.Close()
		return nil, err
	}
	ctx, cancel := context.WithCancel(parent)
	s := &Simulator{Server: server, Address: listener.Address(), cancel: cancel, done: make(chan struct{})}
	go s.publishLoop(ctx, logger)
	return s, nil
}

func (s *Simulator) Close() { s.once.Do(s.cancel); <-s.done }

// URL is useful to local tests; callers in other containers use sim-sparkplug.
func (s *Simulator) URL() string {
	host, port, _ := net.SplitHostPort(s.Address)
	if host == "0.0.0.0" || host == "::" {
		host = "127.0.0.1"
	}
	return "tcp://" + net.JoinHostPort(host, port)
}

func (s *Simulator) publishLoop(ctx context.Context, logger *slog.Logger) {
	defer close(s.done)
	defer s.Server.Close()
	var seq uint64
	publish := func(kind string, metrics ...*pb.Payload_Metric) {
		p := &pb.Payload{Timestamp: proto.Uint64(uint64(time.Now().UnixMilli())), Seq: proto.Uint64(seq), Metrics: metrics}
		if kind == "NDEATH" {
			p.Timestamp = nil
			p.Seq = nil
		}
		wire, err := proto.Marshal(p)
		topic := "spBv1.0/Demo/" + kind + "/edge-1"
		if kind == "DBIRTH" || kind == "DDATA" || kind == "DDEATH" {
			topic += "/motor-1"
		}
		if err == nil {
			err = s.Server.Publish(topic, wire, false, 0)
		}
		if err != nil {
			logger.Error("Sparkplug simulator publish failed", "error", err)
		}
		seq = (seq + 1) % 256
	}
	bd := func() *pb.Payload_Metric {
		return &pb.Payload_Metric{Name: proto.String("bdSeq"), Datatype: proto.Uint32(8), Value: &pb.Payload_Metric_LongValue{LongValue: 7}}
	}
	load := func(birth bool) *pb.Payload_Metric {
		m := &pb.Payload_Metric{Alias: proto.Uint64(1), Value: &pb.Payload_Metric_IntValue{IntValue: 42}}
		if birth {
			m.Name = proto.String("load")
			m.Datatype = proto.Uint32(3)
		}
		return m
	}
	running := &pb.Payload_Metric{Name: proto.String("running"), Alias: proto.Uint64(2), Datatype: proto.Uint32(11), Value: &pb.Payload_Metric_BooleanValue{BooleanValue: true}}
	temp := func(birth bool) *pb.Payload_Metric {
		m := &pb.Payload_Metric{Alias: proto.Uint64(1), Value: &pb.Payload_Metric_DoubleValue{DoubleValue: 25.5}}
		if birth {
			m.Name = proto.String("temperature")
			m.Datatype = proto.Uint32(10)
		}
		return m
	}
	birth := func() { seq = 0; publish("NBIRTH", bd(), load(true), running); publish("DBIRTH", temp(true)) }
	birth()
	dataTicker := time.NewTicker(250 * time.Millisecond)
	defer dataTicker.Stop()
	birthTicker := time.NewTicker(time.Second)
	defer birthTicker.Stop()
	for {
		select {
		case <-ctx.Done():
			publish("DDEATH")
			publish("NDEATH", bd())
			return
		case <-birthTicker.C:
			birth()
		case <-dataTicker.C:
			publish("NDATA", load(false))
			publish("DDATA", temp(false))
		}
	}
}
