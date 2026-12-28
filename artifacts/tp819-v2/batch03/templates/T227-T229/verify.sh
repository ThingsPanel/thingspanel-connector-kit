#!/usr/bin/env bash
set -euo pipefail
here="$(cd "$(dirname "$0")" && pwd)"
: "${HTTP_REPO:?set P001 exact source}"
tmp="$(mktemp -d)";trap 'rm -rf "$tmp"' EXIT
python3 - "$here" "$HTTP_REPO" "$tmp" <<'PY'
import json,pathlib,sys
here,repo,tmp=map(pathlib.Path,sys.argv[1:])
(tmp/'http.json').write_text(json.dumps({'Replace':{str(repo/'tp819_t228_test.go'):str(here/'test_http_overlay.go')}}))
PY
export TP819_TEMPLATE_DIR="$here" GOMAXPROCS=2
(cd "$HTTP_REPO";go test -p 2 -count=1 -overlay "$tmp/http.json" . -run TestTP819T228CachedReference -v)
python3 "$here/test_mqtt_reference.py"
: "${MQTT_CONVERTER_REPO:?set exact mqtt-converter source}"
python3 - "$here" "$MQTT_CONVERTER_REPO" "$tmp" <<'PY'
import json,pathlib,sys
here,repo,tmp=map(pathlib.Path,sys.argv[1:])
(tmp/'mqtt.json').write_text(json.dumps({'Replace':{str(repo/'tp819_t229_test.go'):str(here/'test_mqtt_converter_overlay.go')}}))
PY
(cd "$MQTT_CONVERTER_REPO";go test -p 2 -count=1 -overlay "$tmp/mqtt.json" . -run TestTP819TeslaMateStockConverterLimitation -v)
