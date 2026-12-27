#!/usr/bin/env bash
set -euo pipefail
HERE="$(cd "$(dirname "$0")" && pwd)"
MODBUS="${MODBUS_REPO:-/Volumes/KIOXIA/code/thingspanel-modbus-protocol-plugin}"
ENCORE="${ENCORE_DIR:-/Volumes/KIOXIA/code/thingspanel-backend-enterprise/encore-api}"
TMP="$(mktemp -d)"; trap 'rm -rf "$TMP"' EXIT
export TP819_TEMPLATE_DIR="$HERE"
export GOMAXPROCS=2
python3 - "$HERE" "$MODBUS" "$ENCORE" "$TMP" <<'PY'
import json,os,sys
here,mod,enc,tmp=sys.argv[1:]
for name,base,package,source in [('modbus',mod,'tp_config','test_modbus_overlay.go'),('native',enc,'thingmodel','test_native_overlay.go')]:
    open(os.path.join(tmp,name+'.json'),'w').write(json.dumps({'Replace':{os.path.join(base,package,'tp819_offline_overlay_test.go'):os.path.join(here,source)}}))
PY
(cd "$MODBUS"; go test -p 2 -overlay "$TMP/modbus.json" ./tp_config -run TestTP819ReadOnlyTemplates -v)
(cd "$ENCORE"; go test -p 2 -overlay "$TMP/native.json" ./thingmodel -run TestTP819NativeDrafts -v)
if [[ -n "${P001_REPO:-}" ]]; then
  (cd "$P001_REPO"; go test -v -run TestTP819Batch01TemplateProfiles)
else
  echo "P001 profile replay skipped locally: supply P001_REPO to reproduce the previously passed actual driver test."
fi
