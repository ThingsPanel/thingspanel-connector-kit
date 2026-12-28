#!/usr/bin/env bash
set -euo pipefail
here="$(cd "$(dirname "$0")" && pwd)"
: "${MODBUS_REPO:?exact stock Modbus checkout}" "${ENCORE_DIR:?authorized native backend}" "${HTTP_REPO:?exact stock P001 checkout}"
tmp="$(mktemp -d)";trap 'rm -rf "$tmp"' EXIT
python3 - "$here" "$MODBUS_REPO" "$ENCORE_DIR" "$HTTP_REPO" "$tmp" <<'PY'
import json,pathlib,sys
here,mod,enc,http,tmp=map(pathlib.Path,sys.argv[1:])
for tag,base in [('modbus',mod/'tp_config'),('native',enc/'thingmodel'),('http',http)]:
 (tmp/(tag+'.json')).write_text(json.dumps({'Replace':{str(base/'tp819_temp_test.go'):str(here/('test_'+tag+'_overlay.go'))}}))
PY
export GOMAXPROCS=2
export TP819_TEMPLATE_DIR="$here/public-modbus"
(cd "$MODBUS_REPO"; go test -p 2 -count=1 -overlay "$tmp/modbus.json" ./tp_config -run 'TestTP819(ReadOnlyTemplates|StockDecoderLimit)' -v)
(cd "$ENCORE_DIR"; go test -p 2 -count=1 -overlay "$tmp/native.json" ./thingmodel -run TestTP819NativeDrafts -v)

export TP819_TEMPLATE_DIR="$here/public-http"
(cd "$HTTP_REPO"; go test -p 2 -count=1 -overlay "$tmp/http.json" . -run TestTP819HTTPTemplateCases -v)
(cd "$ENCORE_DIR"; go test -p 2 -count=1 -overlay "$tmp/native.json" ./thingmodel -run TestTP819NativeDrafts -v)
python3 - "$here" "$HTTP_REPO" "$tmp" <<'PY'
import json,pathlib,sys
h,r,t=map(pathlib.Path,sys.argv[1:]);(t/'xml-blocker.json').write_text(json.dumps({'Replace':{str(r/'tp819_blocker_test.go'):str(h/'test_xml_blocker_overlay.go')}}))
PY
(cd "$HTTP_REPO"; go test -p 2 -count=1 -overlay "$tmp/xml-blocker.json" . -run TestTP819SmartfoxXMLBlocker -v)
