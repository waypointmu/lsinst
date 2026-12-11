#!/bin/sh
set -eu
cd "$(dirname "$0")/.."
mkdir -p artifacts
for arch in amd64 arm64; do
  GOWORK=off CGO_ENABLED=0 GOOS=linux GOARCH="$arch" \
    go build -trimpath -ldflags "-s -w" \
    -o "artifacts/lsinst-linux-$arch" ./cmd/lsinst
  echo "artifacts/lsinst-linux-$arch"
done
