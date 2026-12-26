package main

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	eapi "github.com/enbility/eebus-go/api"
	"github.com/enbility/eebus-go/service"
	"github.com/enbility/eebus-go/usecases/ma/mpc"
	"github.com/enbility/ship-go/cert"
	spineapi "github.com/enbility/spine-go/api"
	"github.com/enbility/spine-go/model"
	"github.com/enbility/spine-go/spine"
)

const testSKI = "0123456789abcdef0123456789abcdef01234567"

type offlineWriter struct {
	mu       sync.Mutex
	messages [][]byte
}

func (w *offlineWriter) WriteShipMessageWithPayload(b []byte) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.messages = append(w.messages, append([]byte{}, b...))
}
func (w *offlineWriter) readCount() int {
	w.mu.Lock()
	defer w.mu.Unlock()
	count := 0
	for _, b := range w.messages {
		if strings.Contains(string(b), `"measurementListData"`) && strings.Contains(string(b), `"read"`) {
			count++
		}
	}
	return count
}

func (w *offlineWriter) lastMeasurementRead() *model.MsgCounterType {
	w.mu.Lock()
	defer w.mu.Unlock()
	for i := len(w.messages) - 1; i >= 0; i-- {
		b := w.messages[i]
		if !strings.Contains(string(b), `"measurementListData"`) || !strings.Contains(string(b), `"read"`) {
			continue
		}
		var d model.Datagram
		if json.Unmarshal(b, &d) == nil {
			return d.Datagram.Header.MsgCounter
		}
	}
	return nil
}

type offlineEndpoint struct{ *nativeEndpoint }

func (n *offlineEndpoint) close() {
	_ = spine.Events.Unsubscribe(n.nativeEndpoint)
	_ = spine.Events.Unsubscribe(n.uc)
	_ = spine.Events.Unsubscribe(n.uc.UseCaseBase)
}
func testConfig(t *testing.T) map[string]any {
	t.Helper()
	c, err := cert.CreateCertificate("test", "ThingsPanel", "CN", "offline")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	key, err := x509.MarshalPKCS8PrivateKey(c.PrivateKey)
	if err != nil {
		t.Fatal(err)
	}
	cp, kp := filepath.Join(dir, "cert.pem"), filepath.Join(dir, "key.pem")
	if err = os.WriteFile(cp, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: c.Certificate[0]}), 0600); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(kp, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: key}), 0600); err != nil {
		t.Fatal(err)
	}
	return map[string]any{"certificate_file": cp, "key_file": kp, "trusted_skis": testSKI, "wait_seconds": 1, "max_age_seconds": 60, "source_id": "sdk-owned"}
}
func eventually(t *testing.T, f func() bool) {
	t.Helper()
	end := time.Now().Add(3 * time.Second)
	for time.Now().Before(end) {
		if f() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("condition not reached")
}
func TestNativeSPINEDiscoverCollect(t *testing.T) {
	cfg := testConfig(t)
	oldOpen := openEndpoint
	var n *nativeEndpoint
	writer := &offlineWriter{}
	var remote spineapi.DeviceRemoteInterface
	openEndpoint = func(c eebusConfig, certificate tls.Certificate) (endpoint, error) {
		n = newNativeState(c.SKIs)
		configuration, err := eapi.NewConfiguration("ThingsPanel", "ThingsPanel", "MPC", "offline", model.DeviceTypeTypeEnergyManagementSystem, []model.EntityTypeType{model.EntityTypeTypeCEM}, c.Port, certificate, time.Minute)
		if err != nil {
			return nil, err
		}
		n.service = service.NewService(configuration, n)
		if err = n.service.Setup(); err != nil {
			return nil, err
		}
		n.uc = mpc.NewMPC(n.service.LocalDevice().EntityForType(model.EntityTypeTypeCEM), n.onMPCEvent)
		n.service.AddUseCase(n.uc)
		_ = spine.Events.Subscribe(n)
		local := n.service.LocalDevice()
		remote = spine.NewDeviceRemote(local, testSKI, spine.NewSender(writer))
		local.AddRemoteDeviceForSki(testSKI, remote)
		n.RemoteSKIConnected(n.service, testSKI)
		return &offlineEndpoint{n}, nil
	}
	nativeEndpoints = endpointManager{}
	t.Cleanup(func() { closeNativeEndpoints(); openEndpoint = oldOpen })
	c, err := parseDriverConfig(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = nativeEndpoints.get(context.Background(), c); err != nil {
		t.Fatal(err)
	}
	replay := func(name string, edit func(*model.Datagram)) {
		t.Helper()
		b, err := os.ReadFile("testdata/" + name + ".json")
		if err != nil {
			t.Fatal(err)
		}
		var dg model.Datagram
		if err = json.Unmarshal(b, &dg); err != nil {
			t.Fatal(err)
		}
		for _, cmd := range dg.Datagram.Payload.Cmd {
			var typ model.FeatureTypeType
			if cmd.MeasurementDescriptionListData != nil || cmd.MeasurementListData != nil {
				typ = model.FeatureTypeTypeMeasurement
			}
			if cmd.ElectricalConnectionDescriptionListData != nil || cmd.ElectricalConnectionParameterDescriptionListData != nil {
				typ = model.FeatureTypeTypeElectricalConnection
			}
			if typ != "" {
				for _, f := range n.uc.LocalEntity.Features() {
					if f.Type() == typ && f.Role() == model.RoleTypeClient {
						dg.Datagram.Header.AddressDestination = f.Address()
					}
				}
			}
		}
		if edit != nil {
			edit(&dg)
		}
		b, err = json.Marshal(dg)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = remote.HandleSpineMesssage(b); err != nil {
			t.Fatalf("replay %s: %v", name, err)
		}
	}
	replay("01-discovery", nil)
	eventually(t, func() bool { return remote.Entity([]model.AddressEntityType{1}) != nil })
	replay("02-usecases", nil)
	devices, err := Discover(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	if len(devices) != 1 || devices[0].ID != "eebus:"+testSKI+":[1]" {
		t.Fatalf("unexpected discovery: %+v", devices)
	}
	replay("03-electrical-description", nil)
	replay("04-electrical-parameters", nil)
	replay("05-measurement-description", nil)
	eventually(t, func() bool { return writer.readCount() > 0 })
	replay("06-measurements", func(d *model.Datagram) {
		classifier := model.CmdClassifierTypeReply
		d.Datagram.Header.CmdClassifier = &classifier
		d.Datagram.Header.MsgCounterReference = writer.lastMeasurementRead()
	})
	var readings map[string]map[string]any
	eventually(t, func() bool { readings = n.readings(time.Now(), time.Minute); return len(readings[devices[0].ID]) == 6 })
	readsBeforeCollect := writer.readCount()
	readings, err = Collect(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	data := readings[devices[0].ID]
	for key, want := range map[string]float64{"power_w": 1234.5, "energy_consumed_wh": 12500, "energy_produced_wh": -500, "frequency_hz": 50.01} {
		if data[key] != want {
			t.Errorf("%s: got %v want %v", key, data[key], want)
		}
	}
	if writer.readCount() <= readsBeforeCollect {
		t.Error("Collect did not issue an actual SPINE measurement read")
	}
	if _, exists := Schema()["properties"].(map[string]any)["source_id"]; exists {
		t.Error("source_id must be supplied by runtime")
	}
	again, err := Discover(context.Background(), cfg)
	if err != nil || again[0].ID != devices[0].ID {
		t.Fatal("unstable ID", err)
	}

	// Changing protocol metadata invalidates cached readings until a new sample.
	replay("05-measurement-description", func(d *model.Datagram) {
		unit := model.UnitOfMeasurementTypeA
		d.Datagram.Payload.Cmd[0].MeasurementDescriptionListData.MeasurementDescriptionData[3].Unit = &unit
	})
	if len(n.readings(time.Now(), time.Minute)) != 0 {
		t.Fatal("metadata change reused cached values")
	}
	replay("06-measurements", nil)
	eventually(t, func() bool { return len(n.readings(time.Now(), time.Minute)[devices[0].ID]) == 5 })
	if _, ok := n.readings(time.Now(), time.Minute)[devices[0].ID]["frequency_hz"]; ok {
		t.Fatal("wrong-unit frequency reported")
	}
	replay("05-measurement-description", nil)
	replay("06-measurements", nil)
	eventually(t, func() bool { return len(n.readings(time.Now(), time.Minute)[devices[0].ID]) == 6 })
	if _, err := remote.HandleSpineMesssage([]byte("malformed SPINE")); err == nil {
		t.Fatal("malformed upstream payload accepted")
	}

	// A partial frequency update must not refresh an expired power value.
	n.mu.Lock()
	state := n.entities[devices[0].ID]
	for k, m := range state.metrics {
		m.received = time.Now().Add(-2 * time.Minute)
		state.metrics[k] = m
	}
	n.mu.Unlock()
	replay("06-measurements", func(d *model.Datagram) {
		cmd := &d.Datagram.Payload.Cmd[0]
		cmd.MeasurementListData.MeasurementData = cmd.MeasurementListData.MeasurementData[3:]
	})
	eventually(t, func() bool {
		d := n.readings(time.Now(), time.Minute)[devices[0].ID]
		return len(d) == 3 && d["frequency_hz"] == 50.01
	})
	if d := n.readings(time.Now().Add(2*time.Minute), time.Minute); len(d) != 0 {
		t.Fatal("expired data was reported")
	}

	// An old device timestamp must not be made fresh by receiving it again.
	replay("06-measurements", func(d *model.Datagram) {
		items := d.Datagram.Payload.Cmd[0].MeasurementListData.MeasurementData[3:]
		items[0].Timestamp = model.NewAbsoluteOrRelativeTimeTypeFromTime(time.Now().Add(-time.Hour))
		d.Datagram.Payload.Cmd[0].MeasurementListData.MeasurementData = items
	})
	eventually(t, func() bool { return len(n.readings(time.Now(), time.Minute)) == 0 })

	// Protocol error state invalidates this field, instead of publishing zero.
	replay("06-measurements", func(d *model.Datagram) {
		items := d.Datagram.Payload.Cmd[0].MeasurementListData.MeasurementData[3:]
		state := model.MeasurementValueStateTypeError
		items[0].ValueState = &state
		d.Datagram.Payload.Cmd[0].MeasurementListData.MeasurementData = items
	})
	eventually(t, func() bool { return len(n.readings(time.Now(), time.Minute)) == 0 })
	// Untrusted and disconnected peers cannot appear in discovery or telemetry.
	n.RemoteSKIConnected(nil, strings.Repeat("f", 40))
	n.mu.Lock()
	accepted := n.connected[strings.Repeat("f", 40)]
	n.mu.Unlock()
	if accepted {
		t.Error("accepted unknown SKI")
	}
	n.RemoteSKIDisconnected(nil, testSKI)
	if len(n.uc.AvailableScenariosForEntity(remote.Entity([]model.AddressEntityType{1}))) != 0 {
		t.Fatal("disconnect retained upstream MPC support cache")
	}
	if len(n.devices()) != 0 || len(n.readings(time.Now(), time.Minute)) != 0 {
		t.Fatal("disconnected peer still visible")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err = Collect(ctx, cfg); err != context.Canceled {
		t.Fatalf("cancellation: %v", err)
	}
	if _, err = Discover(context.Background(), cfg); err == nil {
		t.Error("expected no-device error")
	}
	if _, err = Collect(context.Background(), cfg); err == nil {
		t.Error("expected no-data error")
	}
	changed := clone(cfg)
	changed["ship_port"] = 4716
	if _, err = Discover(context.Background(), changed); err == nil {
		t.Error("expected endpoint conflict")
	}
}
func TestDriverValidation(t *testing.T) {
	cfg := testConfig(t)
	for key, bad := range map[string]any{"certificate_file": "relative.pem", "trusted_skis": "not-a-ski", "ship_port": 4715.5, "wait_seconds": 0, "max_age_seconds": 3601} {
		t.Run(key, func(t *testing.T) {
			broken := clone(cfg)
			broken[key] = bad
			if _, err := Discover(context.Background(), broken); err == nil {
				t.Fatal("accepted invalid configuration")
			}
		})
	}
	normalized := clone(cfg)
	normalized["trusted_skis"] = strings.ToUpper(testSKI) + "," + testSKI
	c, err := parseDriverConfig(normalized)
	if err != nil || len(c.SKIs) != 1 || c.SKIs[0] != testSKI {
		t.Fatal("SKI normalization", err)
	}
	missing := clone(cfg)
	missing["key_file"] = "/no/such/eebus-key.pem"
	manager := &endpointManager{}
	c, _ = parseDriverConfig(missing)
	if _, err = manager.get(context.Background(), c); err == nil {
		t.Fatal("accepted missing key")
	}
	for _, unit := range []string{"", "A", "V"} {
		u := model.UnitOfMeasurementType(unit)
		scope := model.ScopeTypeTypeACPowerTotal
		commodity := model.CommodityTypeTypeElectricity
		typ := model.MeasurementTypeTypePower
		if key, _ := metricDefinition(model.MeasurementDescriptionDataType{ScopeType: &scope, Unit: &u, CommodityType: &commodity, MeasurementType: &typ}); key != "" {
			t.Fatal("accepted unsupported unit")
		}
	}
}
