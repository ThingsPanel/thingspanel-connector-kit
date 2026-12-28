package main

import (
	"context"
	"encoding/json"
	"errors"
	esphome "github.com/richard87/esphome-apiclient"
	"github.com/richard87/esphome-apiclient/pb"
	"google.golang.org/protobuf/proto"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"
)

type dlmsFixture struct {
	fakeNative
	states []proto.Message
}

func (d *dlmsFixture) SubscribeStates(cb func(proto.Message)) (func(), error) {
	for _, m := range d.states {
		d.registry.HandleStateMessage(m)
		cb(m)
	}
	return func() {}, nil
}
func TestTP819ESPHomeDLMS(t *testing.T) {
	b, e := os.ReadFile(filepath.Join(os.Getenv("TP819_TEMPLATE_DIR"), "T071-esphome-dlms-austria.json"))
	if e != nil {
		t.Fatal(e)
	}
	var doc struct {
		Profiles []struct {
			Selector struct {
				Object string `json:"object_id_hint"`
				Name   string `json:"entity_name_hint"`
				Unit   string `json:"unit_required"`
			} `json:"entity_selector"`
		} `json:"profiles"`
	}
	if e = json.Unmarshal(b, &doc); e != nil || len(doc.Profiles) != 9 {
		t.Fatal(e)
	}
	old := dialNative
	defer func() { dialNative = old }()
	r := esphome.NewEntityRegistry()
	f := &dlmsFixture{fakeNative: fakeNative{registry: r, info: &pb.DeviceInfoResponse{Name: "synthetic-dlms"}}}
	values := []float32{0, 123.5, 9000, 1.25, 2.5, 0, 230, 231, 232}
	for i, p := range doc.Profiles {
		k := uint32(501 + i)
		r.HandleListEntityMessage(&pb.ListEntitiesSensorResponse{Key: k, ObjectId: p.Selector.Object, Name: p.Selector.Name, UnitOfMeasurement: p.Selector.Unit})
		f.states = append(f.states, &pb.SensorStateResponse{Key: k, State: values[i]})
	}
	dialNative = func(context.Context, string, string, time.Duration) (nativeClient, error) { return f, nil }
	ctx := context.Background()
	cfg := map[string]any{"host": "synthetic.invalid", "source_id": "fixture", "timeout_seconds": 1}
	ds, e := Discover(ctx, cfg)
	if e != nil || len(ds) != 9 {
		t.Fatal(ds, e)
	}
	for i, p := range doc.Profiles {
		if ds[i].ID != entityID("sensor", uint32(501+i)) || ds[i].Name != p.Selector.Name {
			t.Fatal("entity identity", ds[i])
		}
	}
	rows, e := Collect(ctx, cfg)
	if e != nil || len(rows) != 9 {
		t.Fatal(rows, e)
	}
	for i, p := range doc.Profiles {
		id := entityID("sensor", uint32(501+i))
		if rows[id]["value"] != float64(values[i]) || rows[id]["unit"] != p.Selector.Unit {
			t.Fatal(id, rows[id])
		}
	}
	f.states[0] = &pb.SensorStateResponse{Key: 501, MissingState: true}
	f.states[1] = &pb.SensorStateResponse{Key: 502, State: float32(math.NaN())}
	rows, e = Collect(ctx, cfg)
	if e != nil || len(rows) != 7 || rows["sensor:501"] != nil || rows["sensor:502"] != nil {
		t.Fatal("missing/nonfinite", rows, e)
	}
	dialNative = func(context.Context, string, string, time.Duration) (nativeClient, error) {
		return nil, errors.New("synthetic offline")
	}
	if _, e = Collect(ctx, cfg); e == nil {
		t.Fatal("outage hidden")
	}
	f.states[0] = &pb.SensorStateResponse{Key: 501, State: 250}
	f.states[1] = &pb.SensorStateResponse{Key: 502, State: 0}
	dialNative = func(context.Context, string, string, time.Duration) (nativeClient, error) { return f, nil }
	rows, e = Collect(ctx, cfg)
	if e != nil || rows["sensor:501"]["value"] != float64(250) || rows["sensor:502"]["value"] != float64(0) {
		t.Fatal("recovery", rows, e)
	}
	t.Log("9 exact entity hints and actual native protobuf registry/Discover/Collect; raw unit and zero/missing/NaN/outage/recovery verified; no derived net power")
}
