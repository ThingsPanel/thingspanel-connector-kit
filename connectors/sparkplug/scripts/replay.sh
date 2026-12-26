#!/bin/sh
set -eu
cd "$(dirname "$0")/.."
publish() {
  mosquitto_pub -h "${MQTT_HOST:-127.0.0.1}" -p "${MQTT_PORT:-1883}" \
    -q 1 -t "$1" -f "testdata/$2.pb"
}
publish spBv1.0/Demo/NBIRTH/edge-1 nbirth
publish spBv1.0/Demo/DBIRTH/edge-1/motor-1 dbirth
publish spBv1.0/Demo/DDATA/edge-1/motor-1 ddata
publish spBv1.0/Demo/NDATA/edge-1 ndata
if [ "${INCLUDE_DEATH:-0}" = 1 ]; then
  publish spBv1.0/Demo/NDEATH/edge-1 stale-ndeath
  publish spBv1.0/Demo/DDEATH/edge-1/motor-1 ddeath
  publish spBv1.0/Demo/NDEATH/edge-1 ndeath
fi
