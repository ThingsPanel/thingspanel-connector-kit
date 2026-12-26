package main

import (
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"log/slog"
	"math"
	"net"
	"sort"
	"strings"
	"sync"
	"time"

	eapi "github.com/enbility/eebus-go/api"
	"github.com/enbility/eebus-go/features/client"
	"github.com/enbility/eebus-go/service"
	"github.com/enbility/eebus-go/usecases/ma/mpc"
	shipapi "github.com/enbility/ship-go/api"
	shipcert "github.com/enbility/ship-go/cert"
	"github.com/enbility/ship-go/mdns"
	spineapi "github.com/enbility/spine-go/api"
	"github.com/enbility/spine-go/model"
	"github.com/enbility/spine-go/spine"
)

type timedValue struct {
	value    float64
	received time.Time
	sampled  time.Time
	metadata string
}
type entityState struct {
	device  Device
	entity  spineapi.EntityRemoteInterface
	ski     string
	metrics map[string]timedValue
}
type nativeEndpoint struct {
	service       *service.Service
	uc            *mpc.MPC
	mu            sync.Mutex
	allowed       map[string]bool
	connected     map[string]bool
	entities      map[string]*entityState
	changed       chan struct{}
	closed        bool
	stopTransport func()
}

func newNativeState(skis []string) *nativeEndpoint {
	n := &nativeEndpoint{allowed: map[string]bool{}, connected: map[string]bool{}, entities: map[string]*entityState{}, changed: make(chan struct{}, 1)}
	for _, ski := range skis {
		n.allowed[ski] = true
	}
	return n
}
func startNativeEndpoint(c eebusConfig, certificate tls.Certificate) (endpoint, error) {
	if c.Interface != "" {
		if _, err := net.InterfaceByName(c.Interface); err != nil {
			return nil, fmt.Errorf("EEBUS interface: %w", err)
		}
	}
	// Upstream Start has no error return. Detect a common bind failure beforehand.
	listener, err := net.Listen("tcp", fmt.Sprintf(":%d", c.Port))
	if err != nil {
		return nil, fmt.Errorf("SHIP listener preflight: %w", err)
	}
	_ = listener.Close()
	leaf, err := x509.ParseCertificate(certificate.Certificate[0])
	if err != nil {
		return nil, err
	}
	localSKI, err := shipcert.SkiFromCertificate(leaf)
	if err != nil {
		return nil, err
	}
	n := newNativeState(c.SKIs)
	configuration, err := eapi.NewConfiguration("ThingsPanel", "ThingsPanel", "EEBUS-MPC", localSKI[:12], model.DeviceTypeTypeEnergyManagementSystem, []model.EntityTypeType{model.EntityTypeTypeCEM}, c.Port, certificate, 60*time.Second)
	if err != nil {
		return nil, err
	}
	configuration.SetAlternateIdentifier("ThingsPanel-" + localSKI)
	configuration.SetMdnsProviderSelection(mdns.MdnsProviderSelectionGoZeroConfOnly)
	if c.Interface != "" {
		configuration.SetInterfaces([]string{c.Interface})
	}
	n.service = service.NewService(configuration, n)
	n.service.SetLogging(protocolLogger{})
	if err = n.service.Setup(); err != nil {
		return nil, fmt.Errorf("EEBUS setup: %w", err)
	}
	n.uc = mpc.NewMPC(n.service.LocalDevice().EntityForType(model.EntityTypeTypeCEM), n.onMPCEvent)
	n.service.AddUseCase(n.uc)
	_ = spine.Events.Subscribe(n)
	stop, err := startEndpointTransport(n, c, certificate)
	if err != nil {
		_ = spine.Events.Unsubscribe(n)
		_ = spine.Events.Unsubscribe(n.uc)
		_ = spine.Events.Unsubscribe(n.uc.UseCaseBase)
		return nil, err
	}
	n.stopTransport = stop
	slog.Info("native EEBUS endpoint started", "ski", n.service.LocalService().SKI(), "ship_port", c.Port, "trusted_peers", len(c.SKIs))
	return n, nil
}
func (n *nativeEndpoint) signal() {
	select {
	case n.changed <- struct{}{}:
	default:
	}
}
func (n *nativeEndpoint) updates() <-chan struct{} { return n.changed }
func (n *nativeEndpoint) devices() []Device {
	n.mu.Lock()
	defer n.mu.Unlock()
	devices := []Device{}
	for _, e := range n.entities {
		if n.connected[e.ski] {
			devices = append(devices, e.device)
		}
	}
	sort.Slice(devices, func(i, j int) bool { return devices[i].ID < devices[j].ID })
	return devices
}
func (n *nativeEndpoint) readings(now time.Time, maxAge time.Duration) map[string]map[string]any {
	n.mu.Lock()
	defer n.mu.Unlock()
	out := map[string]map[string]any{}
	for id, e := range n.entities {
		if !n.connected[e.ski] {
			continue
		}
		data := map[string]any{}
		var oldest time.Time
		for key, m := range e.metrics {
			if age := now.Sub(m.received); age >= 0 && age <= maxAge && (m.sampled.IsZero() || now.Sub(m.sampled) <= maxAge) && m.metadata == measurementMetadata(e.entity) {
				data[key] = m.value
				if oldest.IsZero() || m.received.Before(oldest) {
					oldest = m.received
				}
			}
		}
		if len(data) > 0 {
			data["connected"] = true
			data["received_at"] = oldest.UTC().Format(time.RFC3339Nano)
			out[id] = data
		}
	}
	return out
}
func (n *nativeEndpoint) refresh() {
	n.mu.Lock()
	entities := []spineapi.EntityRemoteInterface{}
	for _, e := range n.entities {
		if n.connected[e.ski] {
			entities = append(entities, e.entity)
		}
	}
	n.mu.Unlock()
	for _, entity := range entities {
		if measurement, err := client.NewMeasurement(n.uc.LocalEntity, entity); err == nil {
			_, _ = measurement.RequestData(nil, nil)
		}
	}
}
func (n *nativeEndpoint) close() {
	n.mu.Lock()
	if n.closed {
		n.mu.Unlock()
		return
	}
	n.closed = true
	n.entities = map[string]*entityState{}
	n.mu.Unlock()
	if n.stopTransport != nil {
		n.stopTransport()
	} else if n.service != nil {
		n.service.Shutdown()
	}
	_ = spine.Events.Unsubscribe(n)
	if n.uc != nil {
		_ = spine.Events.Unsubscribe(n.uc)
		_ = spine.Events.Unsubscribe(n.uc.UseCaseBase)
	}
	n.signal()
}
func (n *nativeEndpoint) RemoteSKIConnected(_ eapi.ServiceInterface, ski string) {
	n.mu.Lock()
	if n.allowed[ski] && !n.closed {
		n.connected[ski] = true
	}
	n.mu.Unlock()
	n.signal()
}
func (n *nativeEndpoint) RemoteSKIDisconnected(_ eapi.ServiceInterface, ski string) {
	n.mu.Lock()
	delete(n.connected, ski)
	removed := []spineapi.EntityRemoteInterface{}
	for id, e := range n.entities {
		if e.ski == ski {
			removed = append(removed, e.entity)
			delete(n.entities, id)
		}
	}
	n.mu.Unlock()
	// eebus-go v0.7.0 receives a DeviceChange removal with Entity=nil. Its
	// UseCaseBase removes by entity address, so that event leaves the old MPC
	// scenarios cached and suppresses an identical support update on reconnect.
	// Explicitly remove each actual entity from the use-case cache as well.
	if n.uc != nil {
		for _, entity := range removed {
			n.uc.UseCaseBase.HandleEvent(spineapi.EventPayload{Ski: ski, Device: entity.Device(), Entity: entity, EventType: spineapi.EventTypeEntityChange, ChangeType: spineapi.ElementChangeRemove})
		}
	}
	n.signal()
}
func (n *nativeEndpoint) VisibleRemoteServicesUpdated(eapi.ServiceInterface, []shipapi.RemoteService) {
}
func (n *nativeEndpoint) ServiceShipIDUpdate(string, string) {}
func (n *nativeEndpoint) ServicePairingDetailUpdate(ski string, detail *shipapi.ConnectionStateDetail) {
	slog.Info("EEBUS pairing state", "ski", ski, "state", detail.State())
}
func (n *nativeEndpoint) onMPCEvent(ski string, _ spineapi.DeviceRemoteInterface, entity spineapi.EntityRemoteInterface, event eapi.EventType) {
	if event != mpc.UseCaseSupportUpdate || entity == nil || entity.Address() == nil {
		return
	}
	id := remoteID(ski, entity.Address().Entity)
	supported := n.uc.IsScenarioAvailableAtEntity(entity, 1)
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.closed || !n.allowed[ski] || !n.connected[ski] {
		return
	}
	if !supported {
		delete(n.entities, id)
	} else if n.entities[id] == nil {
		n.entities[id] = &entityState{device: Device{ID: id, Name: "EEBUS " + string(entity.EntityType()) + " " + fmt.Sprint(entity.Address().Entity), Description: "Native SHIP/SPINE; MonitoringOfPowerConsumption"}, entity: entity, ski: ski, metrics: map[string]timedValue{}}
	}
	n.signal()
}

// HandleEvent consumes actual SPINE measurement notifications/replies. Updating
// only IDs present in this event prevents an unrelated update refreshing old data.
func (n *nativeEndpoint) HandleEvent(payload spineapi.EventPayload) {
	if payload.EventType != spineapi.EventTypeDataChange || payload.ChangeType != spineapi.ElementChangeUpdate || payload.Entity == nil || payload.Entity.Address() == nil {
		return
	}
	measurements, ok := payload.Data.(*model.MeasurementListDataType)
	if !ok {
		return
	}
	id := remoteID(payload.Ski, payload.Entity.Address().Entity)
	n.mu.Lock()
	e := n.entities[id]
	valid := !n.closed && e != nil && n.allowed[payload.Ski] && n.connected[payload.Ski]
	n.mu.Unlock()
	if !valid {
		return
	}
	feature := payload.Entity.Device().FeatureByEntityTypeAndRole(payload.Entity, model.FeatureTypeTypeMeasurement, model.RoleTypeServer)
	if feature == nil {
		return
	}
	descriptions, ok := feature.DataCopy(model.FunctionTypeMeasurementDescriptionListData).(*model.MeasurementDescriptionListDataType)
	if !ok || descriptions == nil {
		return
	}
	for _, measurement := range measurements.MeasurementData {
		if measurement.MeasurementId == nil {
			continue
		}
		for _, description := range descriptions.MeasurementDescriptionData {
			if description.MeasurementId == nil || *description.MeasurementId != *measurement.MeasurementId {
				continue
			}
			key, factor := metricDefinition(description)
			if key == "" {
				continue
			}
			var v float64
			var err error
			switch key {
			case "power_w":
				v, err = n.uc.Power(payload.Entity)
			case "energy_consumed_wh":
				v, err = n.uc.EnergyConsumed(payload.Entity)
			case "energy_produced_wh":
				v, err = n.uc.EnergyProduced(payload.Entity)
			case "frequency_hz":
				v, err = n.uc.Frequency(payload.Entity)
			}
			// Use this event's value, rather than a newer value already in the cache.
			if measurement.Value != nil {
				v = measurement.Value.GetValue() * factor
			}
			sampled := time.Time{}
			timestampOK := true
			if measurement.Timestamp != nil {
				var timestampErr error
				sampled, timestampErr = measurement.Timestamp.GetTime()
				timestampOK = timestampErr == nil && !sampled.After(time.Now().Add(5*time.Second))
			}
			matches := 0
			for _, candidate := range descriptions.MeasurementDescriptionData {
				if candidate.ScopeType != nil && description.ScopeType != nil && *candidate.ScopeType == *description.ScopeType {
					matches++
				}
			}
			validValue := timestampOK && matches == 1 && measurement.Value != nil && measurement.Value.Number != nil && (measurement.ValueType == nil || *measurement.ValueType == model.MeasurementValueTypeTypeValue) && (measurement.ValueState == nil || *measurement.ValueState == model.MeasurementValueStateTypeNormal) && err == nil && !math.IsInf(v, 0) && !math.IsNaN(v)
			n.mu.Lock()
			if current := n.entities[id]; current == e && n.connected[payload.Ski] && !n.closed {
				if validValue {
					current.metrics[key] = timedValue{value: v, received: time.Now(), sampled: sampled, metadata: marshal(descriptions)}
				} else {
					delete(current.metrics, key)
				}
			}
			n.mu.Unlock()
		}
	}
	n.signal()
}
func measurementMetadata(entity spineapi.EntityRemoteInterface) string {
	feature := entity.Device().FeatureByEntityTypeAndRole(entity, model.FeatureTypeTypeMeasurement, model.RoleTypeServer)
	if feature == nil {
		return ""
	}
	return marshal(feature.DataCopy(model.FunctionTypeMeasurementDescriptionListData))
}

func metricDefinition(d model.MeasurementDescriptionDataType) (string, float64) {
	if d.ScopeType == nil || d.Unit == nil || d.CommodityType == nil || *d.CommodityType != model.CommodityTypeTypeElectricity || d.MeasurementType == nil {
		return "", 0
	}
	unit := string(*d.Unit)
	switch *d.ScopeType {
	case model.ScopeTypeTypeACPowerTotal:
		if *d.MeasurementType == model.MeasurementTypeTypePower {
			if unit == "W" {
				return "power_w", 1
			}
			if unit == "kW" {
				return "power_w", 1000
			}
		}
	case model.ScopeTypeTypeACEnergyConsumed, model.ScopeTypeTypeACEnergyProduced:
		if *d.MeasurementType != model.MeasurementTypeTypeEnergy {
			return "", 0
		}
		key := "energy_consumed_wh"
		if *d.ScopeType == model.ScopeTypeTypeACEnergyProduced {
			key = "energy_produced_wh"
		}
		if unit == "Wh" {
			return key, 1
		}
		if unit == "kWh" {
			return key, 1000
		}
	case model.ScopeTypeTypeACFrequency:
		if *d.MeasurementType == model.MeasurementTypeTypeFrequency && unit == "Hz" {
			return "frequency_hz", 1
		}
	}
	return "", 0
}

// Preserve upstream diagnostics without enabling verbose protocol payload logs.
type protocolLogger struct{}

func (protocolLogger) Trace(...interface{})                 {}
func (protocolLogger) Tracef(string, ...interface{})        {}
func (protocolLogger) Debug(args ...interface{})            { protocolDebug(fmt.Sprint(args...)) }
func (protocolLogger) Debugf(f string, args ...interface{}) { protocolDebug(fmt.Sprintf(f, args...)) }
func (protocolLogger) Info(args ...interface{})             { slog.Info(fmt.Sprint(args...)) }
func (protocolLogger) Infof(f string, args ...interface{})  { slog.Info(fmt.Sprintf(f, args...)) }
func (protocolLogger) Error(args ...interface{})            { slog.Error(fmt.Sprint(args...)) }
func (protocolLogger) Errorf(f string, args ...interface{}) { slog.Error(fmt.Sprintf(f, args...)) }

func protocolDebug(message string) {
	if strings.Contains(strings.ToLower(message), "error") {
		slog.Warn(message)
	} else {
		slog.Debug(message)
	}
}
