#!/usr/bin/env bash
set -euo pipefail
here="$(cd "$(dirname "$0")" && pwd)"
: "${MODBUS_REPO:?exact stock Modbus checkout}" "${P001_REPO:?exact P001 checkout}" "${ENCORE_DIR:?authorized native backend}" "${ESPHOME_REPO:?exact ESPHome checkout}"
tmp="$(mktemp -d)"; trap 'rm -rf "$tmp"' EXIT
python3 - "$here" "$MODBUS_REPO" "$P001_REPO" "$ENCORE_DIR" "$tmp" <<'PY'
import json,pathlib,sys
here,mod,p001,enc,tmp=map(pathlib.Path,sys.argv[1:])
for tag,base in [('modbus',mod/'tp_config'),('http',p001),('native',enc/'thingmodel'),('esphome',pathlib.Path(__import__('os').environ['ESPHOME_REPO']))]:
 (tmp/(tag+'.json')).write_text(json.dumps({'Replace':{str(base/'tp819_temp_test.go'):str(here/('test_'+tag+'_overlay.go'))}}))
PY
export GOMAXPROCS=2
export TP819_TEMPLATE_DIR="$here/public-modbus"
(cd "$MODBUS_REPO"; go test -p 2 -count=1 -overlay "$tmp/modbus.json" ./tp_config -run 'TestTP819(ReadOnlyTemplates|StockDecoderLimit)' -v)
(cd "$ENCORE_DIR"; go test -p 2 -count=1 -overlay "$tmp/native.json" ./thingmodel -run TestTP819NativeDrafts -v)
export TP819_TEMPLATE_DIR="$here/public-http"
(cd "$P001_REPO"; go test -p 2 -count=1 -overlay "$tmp/http.json" . -run TestTP819HTTPTemplateCases -v)
(cd "$ENCORE_DIR"; go test -p 2 -count=1 -overlay "$tmp/native.json" ./thingmodel -run TestTP819NativeDrafts -v)

export TP819_TEMPLATE_DIR="$here/public-esphome"
(cd "$ESPHOME_REPO"; go test -p 1 -count=1 -overlay "$tmp/esphome.json" . -run TestTP819ESPHomeDLMS -v)
(cd "$ENCORE_DIR"; go test -p 1 -count=1 -overlay "$tmp/native.json" ./thingmodel -run TestTP819NativeDrafts -v)
