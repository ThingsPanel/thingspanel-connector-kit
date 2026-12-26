#!/bin/sh
set -eu
cd "$(dirname "$0")/.."
mkdir -p .tools
GOBIN="$PWD/.tools" go install google.golang.org/protobuf/cmd/protoc-gen-go@v1.36.6
protoc --plugin="protoc-gen-go=$PWD/.tools/protoc-gen-go" \
  --go_out=. \
  --go_opt=module=github.com/ThingsPanel/thingspanel-connector-kit/connectors/sparkplug \
  --go_opt=Minternal/tahu/sparkplug_b.proto=github.com/ThingsPanel/thingspanel-connector-kit/connectors/sparkplug/internal/tahu \
  internal/tahu/sparkplug_b.proto
for sample in testdata/*.textproto; do
  protoc --encode=org.eclipse.tahu.protobuf.Payload internal/tahu/sparkplug_b.proto \
    < "$sample" > "${sample%.textproto}.pb"
done
