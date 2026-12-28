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
(cd "$MODBUS"; go test -p 2 -count=1 -overlay "$TMP/modbus.json" ./tp_config -run TestTP819ReadOnlyTemplates -v)
(cd "$ENCORE"; go test -p 2 -count=1 -overlay "$TMP/native.json" ./thingmodel -run TestTP819NativeDrafts -v)
P001="${P001_REPO:?Set P001_REPO to approved http-poll source cb80cab0}"
[[ "$(git -C "$P001" rev-parse HEAD)" == cb80cab0f874824e4af2f2d309614c023914072f ]] || { echo "Wrong P001 revision; expected approved 1.0.0 exact source" >&2; exit 1; }
python3 - "$HERE" "$P001" "$TMP" <<'PY'
import json,os,sys
here,repo,tmp=sys.argv[1:]
open(os.path.join(tmp,"http.json"),"w").write(json.dumps({"Replace":{os.path.join(repo,"tp819_http_overlay_test.go"):os.path.join(here,"test_http_overlay.go")}}))
PY
(cd "$P001"; go test -p 2 -count=1 -overlay "$TMP/http.json" . -run TestTP819HTTPTemplateCases -v)
HOYMILES="${HOYMILES_REPO:?Set HOYMILES_REPO to approved exact Hoymiles DTU source 3c383a99}"
[[ "$(git -C "$HOYMILES" rev-parse HEAD)" == 3c383a998f1d9b42c9717bca51d3f929dff9ffd4 ]] || exit 1
python3 - "$HERE" "$HOYMILES" "$TMP" <<'PY'
import json,os,sys
here,repo,tmp=sys.argv[1:]
open(os.path.join(tmp,"hoy.json"),"w").write(json.dumps({"Replace":{os.path.join(repo,"tp819_hoy_overlay_test.go"):os.path.join(here,"test_hoymiles_overlay.go")}}))
PY
(cd "$HOYMILES"; DEVICE_ALLOWED_CIDRS=127.0.0.1/32 go test -p 2 -count=1 -overlay "$TMP/hoy.json" . -run 'TestTP819OpenDTUNativeMapping|TestOpen|TestStale|TestRedirect' -v)
