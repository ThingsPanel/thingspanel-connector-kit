#!/usr/bin/env bash
set -euo pipefail
HERE="$(cd "$(dirname "$0")" && pwd)"
P001="${P001_REPO:?approved 1.0.1 P001 exactly 3f4a5f41}"
ENCORE="${ENCORE_DIR:-/Volumes/KIOXIA/code/thingspanel-backend-enterprise/encore-api}"
[[ "$(git -C "$P001" rev-parse HEAD)" == 3f4a5f419ca369aee60238ba561fdfd55ea7d662 ]]
TMP="$(mktemp -d)";trap 'rm -rf "$TMP"' EXIT
export TP819_TEMPLATE_DIR="$HERE" GOMAXPROCS=2
python3 - "$HERE" "$P001" "$ENCORE" "$TMP" <<'PY'
import json,os,sys
here,repo,enc,tmp=sys.argv[1:]
for name,base,src in [('http',repo,'test_http_overlay.go'),('native',enc+'/thingmodel','test_native_overlay.go')]:
 open(os.path.join(tmp,name+'.json'),'w').write(json.dumps({'Replace':{os.path.join(base,'tp819_template_overlay_test.go'):os.path.join(here,src)}}))
PY
(cd "$P001";go test -p 2 -count=1 -overlay "$TMP/http.json" . -run TestTP819HTTPTemplateCases -v)
(cd "$ENCORE";go test -p 2 -count=1 -overlay "$TMP/native.json" ./thingmodel -run TestTP819NativeDrafts -v)
