#!/usr/bin/env bash
set -euo pipefail
HERE="$(cd "$(dirname "$0")" && pwd)"
: "${MODBUS_REPO:?set stock Modbus exact source checkout}" "${ENCORE_DIR:?set authorized backend encore-api}"
TMP="$(mktemp -d)"; trap 'rm -rf "$TMP"' EXIT
python3 - "$HERE" "$MODBUS_REPO" "$ENCORE_DIR" "$TMP" <<'PY'
import json,pathlib,sys
here,mod,enc,tmp=map(pathlib.Path,sys.argv[1:])
for tag,base,source in [('modbus',mod/'tp_config','test_modbus_overlay.go'),('native',enc/'thingmodel','test_native_overlay.go')]:
 (tmp/(tag+'.json')).write_text(json.dumps({'Replace':{str(base/'tp819_temp_test.go'):str(here/source)}}))
PY
export TP819_TEMPLATE_DIR="$HERE"
(cd "$MODBUS_REPO"; GOMAXPROCS=2 go test -p 2 -count=1 -overlay "$TMP/modbus.json" ./tp_config -run 'TestTP819(ReadOnlyTemplates|StockDecoderLimit)' -v)
(cd "$ENCORE_DIR"; GOMAXPROCS=2 go test -p 2 -count=1 -overlay "$TMP/native.json" ./thingmodel -run TestTP819NativeDrafts -v)
