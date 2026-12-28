#!/usr/bin/env bash
set -euo pipefail
HERE="$(cd "$(dirname "$0")" && pwd)"
: "${P001_REPO:?set exact P001 release source checkout}" "${ENCORE_DIR:?set current authorized backend encore-api directory}"
TMP="$(mktemp -d)"; trap 'rm -rf "$TMP"' EXIT
python3 - "$HERE" "$P001_REPO" "$ENCORE_DIR" "$TMP" <<'PY'
import json,pathlib,sys
here,p001,enc,tmp=map(pathlib.Path,sys.argv[1:])
for tag,base,source in [('http',p001,'test_http_overlay.go'),('native',enc/'thingmodel','test_native_overlay.go')]:
 (tmp/(tag+'.json')).write_text(json.dumps({'Replace':{str(base/'tp819_temp_http_test.go'):str(here/source)}}))
PY
export TP819_TEMPLATE_DIR="$HERE"
(cd "$P001_REPO"; go test -count=1 -overlay "$TMP/http.json" -run TestTP819HTTPTemplateCases -v .)
(cd "$ENCORE_DIR"; GOMAXPROCS=2 go test -p 2 -count=1 -overlay "$TMP/native.json" ./thingmodel -run TestTP819NativeDrafts -v)
