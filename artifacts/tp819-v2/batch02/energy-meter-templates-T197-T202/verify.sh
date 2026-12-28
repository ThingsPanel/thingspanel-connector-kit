#!/usr/bin/env bash
set -euo pipefail
here="$(cd "$(dirname "$0")" && pwd)"
: "${P001_DIR:?exact P001 checkout}" "${SONOFF_DIR:?exact P051 checkout}" "${TASMOTA_DIR:?exact Tasmota checkout}" "${ENCORE_DIR:?native backend}"
tmp="$(mktemp -d)"; trap 'rm -rf "$tmp"' EXIT
python3 - "$here" "$P001_DIR" "$SONOFF_DIR" "$TASMOTA_DIR" "$ENCORE_DIR" "$tmp" <<'PY'
import json,sys,pathlib
h,p,s,t,e,tmp=map(pathlib.Path,sys.argv[1:])
for tag,base in [('http',p),('sonoff',s),('tasmota',t),('native',e/'thingmodel')]:
 (tmp/(tag+'.json')).write_text(json.dumps({'Replace':{str(base/'tp819_temp_test.go'):str(h/('test_'+tag+'_overlay.go'))}}))
PY
export GOMAXPROCS=2 TP819_TEMPLATE_DIR="$here/public-http"
(cd "$P001_DIR";go test -p 1 -race -count=1 -overlay "$tmp/http.json" . -run 'TestTP819HTTPTemplateCases|TestTP819T199|TestTP819T202' -v)
(cd "$SONOFF_DIR";go test -p 1 -race -count=1 -overlay "$tmp/sonoff.json" . -run 'TestTP819T197' -v)
export TP819_TEMPLATE_DIR="$here"
(cd "$TASMOTA_DIR";go test -p 1 -race -count=1 -overlay "$tmp/tasmota.json" . -run 'TestTP819T202ExistingMQTTEnergyShape|TestLiveMQTT' -v)
for dir in public-http reference-normalizer reuse-mqtt; do
 export TP819_TEMPLATE_DIR="$here/$dir"
 (cd "$ENCORE_DIR";go test -p 1 -count=1 -overlay "$tmp/native.json" ./thingmodel -run TestTP819NativeDrafts -v)
done
(cd "$here";PYTHONDONTWRITEBYTECODE=1 python3 -m unittest -v test_stromleser.py)
