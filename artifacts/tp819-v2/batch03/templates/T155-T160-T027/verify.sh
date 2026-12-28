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
: "${ESPHOME_REPO:?set exact existing ESPHome repository}"
export TP819_ESP_MAPPING="$here/esphome"
python3 - "$here" "$ESPHOME_REPO" "$tmp" <<'PY'
import json,pathlib,sys
here,repo,tmp=map(pathlib.Path,sys.argv[1:])
(tmp/'esphome.json').write_text(json.dumps({'Replace':{str(repo/'tp819_slimmelezer_test.go'):str(here/'test_esphome_overlay.go')}}))
PY
(cd "$ESPHOME_REPO"; go test -p 2 -count=1 -overlay "$tmp/esphome.json" . -run 'TestTP819SlimmeLezerRawMapping|TestDiscoverAndCollectAgainstNativeProtocolSample' -v)
