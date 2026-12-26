#!/bin/sh
set -eu
dlms_dir=$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)
cd "$dlms_dir"
python3 -m venv .venv
.venv/bin/python -m pip --disable-pip-version-check --no-cache-dir install \
  --require-hashes -r bridge/requirements.txt "$@"
.venv/bin/python -B bridge/gurux_bridge.py --self-check
