#!/usr/bin/env bash
set -euo pipefail
here="$(cd "$(dirname "$0")" && pwd)"; tmp="$(mktemp -d)"; trap 'rm -rf "$tmp"' EXIT
: "${MODBUS_REPO:?}" "${ENCORE_DIR:?}" "${SESSY_REPO:?}" "${SHELLY_REPO:?}"
python3 - "$here" "$MODBUS_REPO/tp_config" "$ENCORE_DIR/thingmodel" "$SESSY_REPO" "$SHELLY_REPO" "$tmp" <<'PY'
import pathlib,json,sys
here,mod,enc,sessy,shelly,tmp=map(pathlib.Path,sys.argv[1:])
for k,r in [('modbus',mod),('native',enc),('sessy',sessy),('shelly',shelly)]: (tmp/(k+'.json')).write_text(json.dumps({'Replace':{str(r/'tp819_temp_test.go'):str(here/('test_'+k+'_overlay.go'))}}))
PY
export GOMAXPROCS=2 TP819_TEMPLATE_DIR="$here/public-modbus"
(cd "$MODBUS_REPO"; go test -p 2 -count=1 -overlay "$tmp/modbus.json" ./tp_config -run 'TestTP819(ReadOnlyTemplates|StockDecoderLimit|SiemensGroupedRead)' -v)
(cd "$ENCORE_DIR"; go test -p 2 -count=1 -overlay "$tmp/native.json" ./thingmodel -run TestTP819NativeDrafts -v)
export TP819_TEMPLATE_DIR="$here/reuse-sessy"
(cd "$SESSY_REPO"; go test -p 2 -count=1 -overlay "$tmp/sessy.json" . -run 'TestTP819SessyP1Template|TestBothModelPollAndFailClosed|TestDataErrorsAndUnitModes' -v)
(cd "$ENCORE_DIR"; go test -p 2 -count=1 -overlay "$tmp/native.json" ./thingmodel -run TestTP819NativeDrafts -v)
export TP819_TEMPLATE_DIR="$here/reuse-shelly"
(cd "$SHELLY_REPO"; go test -p 2 -count=1 -overlay "$tmp/shelly.json" . -run 'TestTP819Shelly3EMTemplate|TestSourceProfilesAndDirection|TestFreeModelAllowlistAndNoPaid' -v)
(cd "$ENCORE_DIR"; go test -p 2 -count=1 -overlay "$tmp/native.json" ./thingmodel -run TestTP819NativeDrafts -v)
