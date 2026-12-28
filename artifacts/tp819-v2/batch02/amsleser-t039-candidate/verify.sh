#!/usr/bin/env bash
set -euo pipefail
d="$(cd "$(dirname "$0")" && pwd)"
: "${P001_REPO:?candidate exact P001 checkout}" "${ENCORE_DIR:?authorized backend encore-api}"
t="$(mktemp -d)";trap 'rm -rf "$t"' EXIT
python3 - "$d" "$P001_REPO" "$ENCORE_DIR" "$t" <<'PY'
import pathlib,json,sys
d,p,e,t=map(pathlib.Path,sys.argv[1:])
for tag,b in [('http',p),('native',e/'thingmodel')]:
 (t/(tag+'.json')).write_text(json.dumps({'Replace':{str(b/'tp819_t039_test.go'):str(d/('test_'+tag+'_overlay.go'))}}))
PY
export TP819_TEMPLATE_DIR="$d" GOMAXPROCS=2
(cd "$P001_REPO"; env -u TP819_TEMPLATE_DIR go test -p 2 -count=1 ./...; go test -p 2 -count=1 -overlay "$t/http.json" . -run TestTP819HTTPTemplateCases -v)
(cd "$ENCORE_DIR"; go test -p 2 -count=1 -overlay "$t/native.json" ./thingmodel -run TestTP819NativeDrafts -v)
