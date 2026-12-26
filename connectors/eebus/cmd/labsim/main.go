// labsim runs a real SHIP/TLS/SPINE MonitoredUnit on an isolated lab network.
package main

import (
	"context"
	"crypto/tls"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/ThingsPanel/thingspanel-connector-kit/connectors/eebus/internal/labship"
	eapi "github.com/enbility/eebus-go/api"
	"github.com/enbility/eebus-go/service"
	shipapi "github.com/enbility/ship-go/api"
	"github.com/enbility/ship-go/hub"
	spineapi "github.com/enbility/spine-go/api"
	"github.com/enbility/spine-go/model"
	"github.com/enbility/spine-go/util"
)

type simulator struct{}

func (simulator) RemoteSKIConnected(_ eapi.ServiceInterface, ski string) {
	log.Println("SHIP connected", ski)
}
func (simulator) RemoteSKIDisconnected(_ eapi.ServiceInterface, ski string) {
	log.Println("SHIP disconnected", ski)
}
func (simulator) VisibleRemoteServicesUpdated(eapi.ServiceInterface, []shipapi.RemoteService) {}
func (simulator) ServiceShipIDUpdate(string, string)                                          {}
func (simulator) ServicePairingDetailUpdate(ski string, detail *shipapi.ConnectionStateDetail) {
	log.Println("SHIP pairing", ski, detail.State())
}

func enableReads(feature spineapi.FeatureLocalInterface, functions ...model.FunctionType) {
	for _, f := range functions {
		feature.AddFunctionType(f, true, false)
	}
}
func configureMeter(entity spineapi.EntityLocalInterface) spineapi.FeatureLocalInterface {
	entity.AddUseCaseSupport(model.UseCaseActorTypeMonitoredUnit, model.UseCaseNameTypeMonitoringOfPowerConsumption, "1.0.0", "release", true, []model.UseCaseScenarioSupportType{1, 2, 3, 4, 5})
	measurement := entity.GetOrAddFeature(model.FeatureTypeTypeMeasurement, model.RoleTypeServer)
	enableReads(measurement, model.FunctionTypeMeasurementDescriptionListData, model.FunctionTypeMeasurementConstraintsListData, model.FunctionTypeMeasurementListData)
	desc := &model.MeasurementDescriptionListDataType{MeasurementDescriptionData: []model.MeasurementDescriptionDataType{
		{MeasurementId: util.Ptr(model.MeasurementIdType(0)), MeasurementType: util.Ptr(model.MeasurementTypeTypePower), CommodityType: util.Ptr(model.CommodityTypeTypeElectricity), ScopeType: util.Ptr(model.ScopeTypeTypeACPowerTotal), Unit: util.Ptr(model.UnitOfMeasurementTypeW)},
		{MeasurementId: util.Ptr(model.MeasurementIdType(1)), MeasurementType: util.Ptr(model.MeasurementTypeTypeEnergy), CommodityType: util.Ptr(model.CommodityTypeTypeElectricity), ScopeType: util.Ptr(model.ScopeTypeTypeACEnergyConsumed), Unit: util.Ptr(model.UnitOfMeasurementTypeWh)},
		{MeasurementId: util.Ptr(model.MeasurementIdType(2)), MeasurementType: util.Ptr(model.MeasurementTypeTypeFrequency), CommodityType: util.Ptr(model.CommodityTypeTypeElectricity), ScopeType: util.Ptr(model.ScopeTypeTypeACFrequency), Unit: util.Ptr(model.UnitOfMeasurementTypeHz)},
	}}
	measurement.SetData(model.FunctionTypeMeasurementDescriptionListData, desc)
	measurement.SetData(model.FunctionTypeMeasurementConstraintsListData, &model.MeasurementConstraintsListDataType{})
	electrical := entity.GetOrAddFeature(model.FeatureTypeTypeElectricalConnection, model.RoleTypeServer)
	enableReads(electrical, model.FunctionTypeElectricalConnectionDescriptionListData, model.FunctionTypeElectricalConnectionParameterDescriptionListData)
	electrical.SetData(model.FunctionTypeElectricalConnectionDescriptionListData, &model.ElectricalConnectionDescriptionListDataType{ElectricalConnectionDescriptionData: []model.ElectricalConnectionDescriptionDataType{{ElectricalConnectionId: util.Ptr(model.ElectricalConnectionIdType(0)), PositiveEnergyDirection: util.Ptr(model.EnergyDirectionTypeConsume)}}})
	electrical.SetData(model.FunctionTypeElectricalConnectionParameterDescriptionListData, &model.ElectricalConnectionParameterDescriptionListDataType{ElectricalConnectionParameterDescriptionData: []model.ElectricalConnectionParameterDescriptionDataType{{ElectricalConnectionId: util.Ptr(model.ElectricalConnectionIdType(0)), ParameterId: util.Ptr(model.ElectricalConnectionParameterIdType(0)), MeasurementId: util.Ptr(model.MeasurementIdType(0)), AcMeasuredPhases: util.Ptr(model.ElectricalConnectionPhaseNameTypeAbc)}}})
	updateMeter(measurement)
	return measurement
}
func updateMeter(feature spineapi.FeatureLocalInterface) {
	data := &model.MeasurementListDataType{}
	for id, v := range []float64{1234, 12500, 50} {
		data.MeasurementData = append(data.MeasurementData, model.MeasurementDataType{MeasurementId: util.Ptr(model.MeasurementIdType(id)), Value: model.NewScaledNumberType(v), ValueType: util.Ptr(model.MeasurementValueTypeTypeValue), ValueState: util.Ptr(model.MeasurementValueStateTypeNormal), Timestamp: model.NewAbsoluteOrRelativeTimeTypeFromTime(time.Now())})
	}
	feature.SetData(model.FunctionTypeMeasurementListData, data)
}
func main() {
	port := flag.Int("port", 4716, "SHIP TCP listener, binds all interfaces")
	certFile := flag.String("cert", "simulator-identity/cert.pem", "lab simulator certificate")
	keyFile := flag.String("key", "simulator-identity/key.pem", "lab simulator key")
	clientSKI := flag.String("client-ski", "", "only trusted connector certificate SKI")
	flag.Parse()
	if *clientSKI == "" {
		*clientSKI = labClientSKI
	}
	certificate, err := tls.LoadX509KeyPair(*certFile, *keyFile)
	if err != nil {
		log.Fatal(err)
	}
	cfg, err := eapi.NewConfiguration("ThingsPanelLab", "ThingsPanelLab", "EEBUS-MPC-meter", "lab-1", model.DeviceTypeTypeSubmeter, []model.EntityTypeType{model.EntityTypeTypeSubMeterElectricity}, *port, certificate, time.Minute)
	if err != nil {
		log.Fatal(err)
	}
	cfg.SetAlternateIdentifier("ThingsPanel-EEBUS-lab-meter")
	svc := service.NewService(cfg, simulator{})
	if err = svc.Setup(); err != nil {
		log.Fatal(err)
	}
	measurement := configureMeter(svc.LocalDevice().EntityForType(model.EntityTypeTypeSubMeterElectricity))
	transport := hub.NewHub(svc, &labship.Discovery{}, *port, certificate, svc.LocalService())
	transport.RegisterRemoteSKI(*clientSKI)
	transport.Start()
	defer transport.Shutdown()
	fmt.Printf("EEBUS lab listening 0.0.0.0:%d SKI=%s values=1234W,12500Wh,50Hz\n", *port, svc.LocalService().SKI())
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			updateMeter(measurement)
		}
	}
}
