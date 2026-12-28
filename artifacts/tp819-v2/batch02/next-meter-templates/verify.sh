#!/usr/bin/env bash
set -euo pipefail
here="$(cd "$(dirname "$0")" && pwd)"
: "${MODBUS_REPO:?set stock Modbus exact source}" "${P001_REPO:?set P001 exact checkout}" "${ENCORE_DIR:?set authorized native backend}"
tmp="$(mktemp -d)"; trap 'rm -rf "$tmp"' EXIT
python3 - "$here" "$MODBUS_REPO" "$P001_REPO" "$ENCORE_DIR" "$tmp" <<'PY'
import json,pathlib,sys
here,mod,p001,enc,tmp=map(pathlib.Path,sys.argv[1:])
for tag,base in [('modbus',mod/'tp_config'),('http',p001),('native',enc/'thingmodel')]:
 (tmp/(tag+'.json')).write_text(json.dumps({'Replace':{str(base/'tp819_temp_test.go'):str(here/('test_'+tag+'_overlay.go'))}}))
PY
export GOMAXPROCS=2
export TP819_TEMPLATE_DIR="$here/public-modbus"
(cd "$MODBUS_REPO"; go test -p 2 -count=1 -overlay "$tmp/modbus.json" ./tp_config -run 'TestTP819(ReadOnlyTemplates|StockDecoderLimit)' -v)
(cd "$ENCORE_DIR"; go test -p 2 -count=1 -overlay "$tmp/native.json" ./thingmodel -run TestTP819NativeDrafts -v)
for profile in public-http private; do
 [[ -d "$here/$profile" ]] || continue
 export TP819_TEMPLATE_DIR="$here/$profile"
 (cd "$P001_REPO"; go test -p 2 -count=1 -overlay "$tmp/http.json" . -run TestTP819HTTPTemplateCases -v)
 (cd "$ENCORE_DIR"; go test -p 2 -count=1 -overlay "$tmp/native.json" ./thingmodel -run TestTP819NativeDrafts -v)
done
