#!/bin/bash
set -eu
cd "$(dirname "$0")/../.."
dest="$PWD/dist/official"
for a in ${ARCHS:-amd64 arm64}; do
 for k in ${TARGETS:-dlms oms}; do
  (
  set -eu
  if [ -s "$dest/$k-$a.tar" ];then exit;fi
  cd "connectors/$k"
  tmp=$(mktemp -d)
  trap 'rm -r "$tmp"' EXIT
  awk '/^FROM (python|debian)/{on=1} /^COPY --from=build/{exit} on{print}' Dockerfile > "$tmp/Dockerfile"
  if [ "$k" = dlms ];then cp -R bridge README.md THIRD_PARTY_NOTICES.md "$tmp";fi
  tag="fleet48-runtime-$k:$a"
  docker build --platform "linux/$a" --provenance=false --progress plain -t "$tag" "$tmp"
  c=$(docker create --platform "linux/$a" "$tag" /bin/true)
  docker export "$c" > "$dest/$k-$a.tar.tmp"
  docker rm "$c"
  mv "$dest/$k-$a.tar.tmp" "$dest/$k-$a.tar"
  ) > "$dest/logs/$k-$a.runtime" 2>&1
 done
done
