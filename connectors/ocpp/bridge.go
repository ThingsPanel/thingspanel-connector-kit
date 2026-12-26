package main

import "github.com/ThingsPanel/thingspanel-connector-kit/connectors/ocpp/internal/ocppwire"

// Keep the driver/CLI contract while sharing the real transport with labsim.
const snapshotPath = ocppwire.SnapshotPath

var stationIDPattern = ocppwire.StationIDPattern
var newBridge = ocppwire.NewBridge
var parseCall = ocppwire.ParseCall

type stationCredential = ocppwire.StationCredential
type stationSnapshot = ocppwire.StationSnapshot
type snapshot = ocppwire.Snapshot
type ocppBridge = ocppwire.Bridge
