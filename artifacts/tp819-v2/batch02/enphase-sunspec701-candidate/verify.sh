#!/usr/bin/env bash
set -euo pipefail
here="$(cd "$(dirname "$0")" && pwd)"
: "${SUNSPEC_REPO:?set candidate SunSpec exact checkout}" "${ENCORE_DIR:?set authorized backend encore-api}"
[[ "$(git -C "$SUNSPEC_REPO" rev-parse HEAD)" == 15d38c4d981e282b40690efd6fa7ee69318617d1 ]]
tmp="$(mktemp -d)";trap 'rm -rf "$tmp"' EXIT
python3 - "$here" "$ENCORE_DIR" "$tmp" <<'PY'
import json,pathlib,sys
here,enc,tmp=map(pathlib.Path,sys.argv[1:]);(tmp/'overlay.json').write_text(json.dumps({'Replace':{str(enc/'thingmodel'/'tp819_t070_test.go'):str(here/'test_native_overlay.go')}}))
PY
export GOMAXPROCS=2 TP819_TEMPLATE_DIR="$here"
(cd "$SUNSPEC_REPO"; go test -p 2 -count=1 ./...)
(cd "$ENCORE_DIR"; go test -p 2 -count=1 -overlay "$tmp/overlay.json" ./thingmodel -run TestTP819NativeDrafts -v)
