#!/bin/sh
set -eu
cd "$(dirname "$0")/.."
mkdir -p bin
export CGO_ENABLED=0
export GOMAXPROCS="${GOMAXPROCS:-2}"
go build -p 2 -trimpath -o bin/io-link .
go build -p 2 -trimpath -o bin/ifm-replay ./cmd/ifm-replay
