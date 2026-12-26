package main

import (
	"context"
	"errors"
	"testing"
	"time"

	esphome "github.com/richard87/esphome-apiclient"
	"github.com/richard87/esphome-apiclient/pb"
	"google.golang.org/protobuf/proto"
)

type fakeNative struct {
	registry *esphome.EntityRegistry
	info     *pb.DeviceInfoResponse
	listErr  error
	subErr   error
	closed   bool
}

func newFakeNative() *fakeNative {
	r := esphome.NewEntityRegistry()
	r.HandleListEntityMessage(&pb.ListEntitiesSensorResponse{Key: 41, ObjectId: "room_temp", Name: "Room temperature", UnitOfMeasurement: "°C", DeviceClass: "temperature"})
	r.HandleListEntityMessage(&pb.ListEntitiesBinarySensorResponse{Key: 77, ObjectId: "door", Name: "Door"})
	r.HandleListEntityMessage(&pb.ListEntitiesTextSensorResponse{Key: 91, ObjectId: "status", Name: "Status"})
	return &fakeNative{registry: r, info: &pb.DeviceInfoResponse{Name: "sample-node"}}
}
func (f *fakeNative) DeviceInfo() (*pb.DeviceInfoResponse, error) { return f.info, nil }
func (f *fakeNative) ListEntitiesWithTimeout(time.Duration) ([]proto.Message, error) {
	return nil, f.listErr
}
func (f *fakeNative) Entities() *esphome.EntityRegistry { return f.registry }
func (f *fakeNative) SubscribeStates(fn func(proto.Message)) (func(), error) {
	if f.subErr != nil {
		return nil, f.subErr
	}
	msgs := []proto.Message{
		&pb.SensorStateResponse{Key: 41, State: 22.5},
		&pb.BinarySensorStateResponse{Key: 77, State: true},
		&pb.TextSensorStateResponse{Key: 91, State: "open"},
	}
	for _, msg := range msgs {
		f.registry.HandleStateMessage(msg)
		fn(msg)
	}
	return func() {}, nil
}
func (f *fakeNative) Close() error { f.closed = true; return nil }

func TestDiscoverAndCollectAgainstNativeProtocolSample(t *testing.T) {
	fake := newFakeNative()
	old := dialNative
	dialNative = func(_ context.Context, address, key string, timeout time.Duration) (nativeClient, error) {
		if address != "node.local:6053" || key != "sample-key" || timeout != 8*time.Second {
			t.Fatalf("unexpected dial args %q %q %v", address, key, timeout)
		}
		return fake, nil
	}
	defer func() { dialNative = old }()
	cfg := map[string]any{"host": "node.local", "encryption_key": "sample-key", "source_id": "lab"}
	devices, err := Discover(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	if len(devices) != 3 || devices[0].ID != "binary_sensor:77" || devices[1].ID != "sensor:41" || devices[2].ID != "text_sensor:91" {
		t.Fatalf("unexpected stable entity IDs: %#v", devices)
	}
	readings, err := Collect(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	if got := readings["sensor:41"]["value"]; got != float64(22.5) {
		t.Fatalf("sensor value=%v", got)
	}
	if got := readings["sensor:41"]["unit"]; got != "°C" {
		t.Fatalf("sensor unit=%v", got)
	}
	if got := readings["binary_sensor:77"]["value"]; got != true {
		t.Fatalf("binary value=%v", got)
	}
	if got := readings["text_sensor:91"]["value"]; got != "open" {
		t.Fatalf("text value=%v", got)
	}
	if !fake.closed {
		t.Fatal("native session was not closed")
	}
}

func TestDriverRejectsInvalidOrFailedConnection(t *testing.T) {
	if _, err := Discover(context.Background(), map[string]any{"source_id": "x"}); err == nil {
		t.Fatal("missing host accepted")
	}
	old := dialNative
	dialNative = func(context.Context, string, string, time.Duration) (nativeClient, error) {
		return nil, errors.New("refused")
	}
	defer func() { dialNative = old }()
	if _, err := Collect(context.Background(), map[string]any{"host": "127.0.0.1"}); err == nil {
		t.Fatal("connection failure hidden")
	}
}

func TestDiscoverRejectsEmptyNativeNode(t *testing.T) {
	fake := &fakeNative{registry: esphome.NewEntityRegistry(), info: &pb.DeviceInfoResponse{Name: "empty"}}
	old := dialNative
	dialNative = func(context.Context, string, string, time.Duration) (nativeClient, error) { return fake, nil }
	defer func() { dialNative = old }()
	if _, err := Discover(context.Background(), map[string]any{"host": "node.local"}); err == nil {
		t.Fatal("empty node should be a clear negative result")
	}
}
