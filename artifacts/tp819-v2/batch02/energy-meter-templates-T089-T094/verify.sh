#!/usr/bin/env bash
set -euo pipefail
here="$(cd "$(dirname "$0")" && pwd)"
: "${MODBUS_REPO:?exact stock Modbus checkout}" "${HOYMILES_REPO:?exact existing reader checkout}" "${ENCORE_DIR:?authorized native backend}"
tmp="$(mktemp -d)"; trap 'rm -rf "$tmp"' EXIT
python3 - "$here" "$MODBUS_REPO" "$HOYMILES_REPO" "$ENCORE_DIR" "$tmp" <<'PY'
import json,pathlib,sys
here,mod,hoy,enc,tmp=map(pathlib.Path,sys.argv[1:])
for tag,base in [('modbus',mod/'tp_config'),('hoymiles',hoy),('native',enc/'thingmodel')]:
 (tmp/(tag+'.json')).write_text(json.dumps({'Replace':{str(base/'tp819_temp_test.go'):str(here/('test_'+tag+'_overlay.go'))}}))
PY
export GOMAXPROCS=2
export TP819_TEMPLATE_DIR="$here/public-modbus"
(cd "$MODBUS_REPO"; go test -p 1 -count=1 -overlay "$tmp/modbus.json" ./tp_config -run 'TestTP819(ReadOnlyTemplates|StockDecoderLimit)' -v)
(cd "$ENCORE_DIR"; go test -p 1 -count=1 -overlay "$tmp/native.json" ./thingmodel -run TestTP819NativeDrafts -v)
export TP819_TEMPLATE_DIR="$here/reuse-hoymiles"
(cd "$HOYMILES_REPO"; go test -p 1 -race -count=1 -overlay "$tmp/hoymiles.json" . -run 'TestTP819AhoyReadOnlyTemplate|TestAhoy' -v)
(cd "$ENCORE_DIR"; go test -p 1 -count=1 -overlay "$tmp/native.json" ./thingmodel -run TestTP819NativeDrafts -v)
