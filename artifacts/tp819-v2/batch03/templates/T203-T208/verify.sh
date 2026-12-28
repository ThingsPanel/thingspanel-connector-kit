#!/usr/bin/env bash
set -euo pipefail
here="$(cd "$(dirname "$0")" && pwd)"
: "${MODBUS_REPO:?set stock Modbus exact source}" "${ENCORE_DIR:?set authorized native backend}"
tmp="$(mktemp -d)"; trap 'rm -rf "$tmp"' EXIT
python3 - "$here" "$MODBUS_REPO" "$ENCORE_DIR" "$tmp" <<'PY'
import json,pathlib,sys
here,mod,enc,tmp=map(pathlib.Path,sys.argv[1:])
for tag,base in [('modbus',mod/'tp_config'),('native',enc/'thingmodel')]:
 (tmp/(tag+'.json')).write_text(json.dumps({'Replace':{str(base/'tp819_temp_test.go'):str(here/('test_'+tag+'_overlay.go'))}}))
PY
export GOMAXPROCS=2
export TP819_TEMPLATE_DIR="$here/public-modbus"
(cd "$MODBUS_REPO"; go test -p 2 -count=1 -overlay "$tmp/modbus.json" ./tp_config -run 'TestTP819(ReadOnlyTemplates|StockDecoderLimit)' -v)
(cd "$ENCORE_DIR"; go test -p 2 -count=1 -overlay "$tmp/native.json" ./thingmodel -run TestTP819NativeDrafts -v)
: "${HTTP_REPO:?set exact P001 source}" "${TASMOTA_REPO:?set existing tasmota source}"
export TP819_HTTP_MAPPING="$here/http-mappings"
python3 - "$here" "$HTTP_REPO" "$TASMOTA_REPO" "$tmp" <<'PY'
import json,pathlib,sys
here,http,tasmota,tmp=map(pathlib.Path,sys.argv[1:])
for key,repo in [('http',http),('tasmota',tasmota)]:
 (tmp/(key+'.json')).write_text(json.dumps({'Replace':{str(repo/'tp819_t203_test.go'):str(here/('test_'+key+'_overlay.go'))}}))
PY
(cd "$HTTP_REPO"; go test -p 2 -count=1 -overlay "$tmp/http.json" . -run 'TestTP819HTTPReferences|TestTP819HTTPKnownLimits' -v)
(cd "$TASMOTA_REPO"; go test -p 2 -count=1 -overlay "$tmp/tasmota.json" . -run TestTP819TasmotaMeterReuse -v)
