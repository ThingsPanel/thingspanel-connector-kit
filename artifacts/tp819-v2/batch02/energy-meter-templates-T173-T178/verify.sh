#!/usr/bin/env bash
set -euo pipefail
here="$(cd "$(dirname "$0")" && pwd)"
: "${MODBUS_REPO:?exact stock Modbus checkout}" "${SUNSPEC_REPO:?exact existing reader checkout}" "${ENCORE_DIR:?authorized native backend}"
tmp="$(mktemp -d)"; trap 'rm -rf "$tmp"' EXIT
python3 - "$here" "$MODBUS_REPO" "$SUNSPEC_REPO" "$ENCORE_DIR" "$tmp" <<'PY'
import json,pathlib,sys
here,mod,sun,enc,tmp=map(pathlib.Path,sys.argv[1:])
for tag,base in [('modbus',mod/'tp_config'),('sunspec',sun),('native',enc/'thingmodel')]:
 (tmp/(tag+'.json')).write_text(json.dumps({'Replace':{str(base/'tp819_temp_test.go'):str(here/('test_'+tag+'_overlay.go'))}}))
PY
export GOMAXPROCS=2
export TP819_TEMPLATE_DIR="$here/public-modbus"
(cd "$MODBUS_REPO"; go test -p 1 -count=1 -overlay "$tmp/modbus.json" ./tp_config -run 'TestTP819(ReadOnlyTemplates|StockDecoderLimit)' -v)
(cd "$ENCORE_DIR"; go test -p 1 -count=1 -overlay "$tmp/native.json" ./thingmodel -run TestTP819NativeDrafts -v)
export TP819_TEMPLATE_DIR="$here/reuse-sunspec"
(cd "$SUNSPEC_REPO"; go test -p 1 -race -count=1 -overlay "$tmp/sunspec.json" . -run 'TestTP819SolarEdgeInverterReadOnly|TestMalformedModelChains|TestMalformedModbusResponses|TestCancellationAndTimeout' -v)
(cd "$ENCORE_DIR"; go test -p 1 -count=1 -overlay "$tmp/native.json" ./thingmodel -run TestTP819NativeDrafts -v)
export TP819_TEMPLATE_DIR="$here/reuse-mqtt"
(cd "$ENCORE_DIR"; go test -p 1 -count=1 -overlay "$tmp/native.json" ./thingmodel -run TestTP819NativeDrafts -v)
(cd "$here"; PYTHONDONTWRITEBYTECODE=1 python3 -m unittest -v test_solaranzeige.py)
