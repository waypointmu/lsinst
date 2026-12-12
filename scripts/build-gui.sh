#!/bin/sh
set -eu
cd "$(dirname "$0")/.."
mkdir -p artifacts
docker build --platform linux/amd64 -f ../lsinst-tests/docker/gui-build.Dockerfile -t lsinst-gui-build .
id=$(docker create lsinst-gui-build)
docker cp "$id:/out/lsinst-gui" artifacts/lsinst-gui-linux-amd64
docker rm "$id" >/dev/null
echo "artifacts/lsinst-gui-linux-amd64"
