#!/usr/bin/env bash
set -euo pipefail
here="$(cd "$(dirname "$0")" && pwd)"
: "${P001_DIR:?exact approved P001 source checkout}"
: "${ENCORE_DIR:?local exact native validation source directory}"
[[ "$(git -C "$P001_DIR" rev-parse HEAD)" == 3f4a5f419ca369aee60238ba561fdfd55ea7d662 ]]
[[ "$(git -C "$ENCORE_DIR" rev-parse HEAD)" == 7014310ce5296b269c0bcd086713aaa72f7fe9c2 ]]
tmp="$(mktemp -d)"; trap 'rm -rf "$tmp"' EXIT
python3 - "$here" "$P001_DIR" "$ENCORE_DIR" "$tmp" <<'PY'
import pathlib,json,sys
h,p,e,tmp=map(lambda i:pathlib.Path(i).resolve(),sys.argv[1:])
for tag,base in [('p001',p),('native',e/'thingmodel')]:
 (tmp/(tag+'.json')).write_text(json.dumps({'Replace':{str(base/'tp819_p069_temp_test.go'):str(h/('test_'+tag+'_overlay.go'))}}))
PY
export GOMAXPROCS=2 TP819_P069_SUPPLEMENT_DIR="$here" TP819_TEMPLATE_DIR="$here"
(cd "$P001_DIR";go test -race -p 1 -count=1 -overlay "$tmp/p001.json" . -run 'TestTP819P069SerialGuardSupplement|TestStockOperatorCIDRPatternAndRuntimeGuard' -v)
(cd "$ENCORE_DIR";go test -p 1 -count=1 -overlay "$tmp/native.json" ./thingmodel -run TestTP819NativeDrafts -v)
