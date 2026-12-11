#!/bin/bash
set -euo pipefail

cd "$(dirname "$0")/../.."

run_one() {
  name=$1
  base=$2
  echo "== $name ($base) =="
  docker build \
    -f test/e2e/Dockerfile.matrix \
    --build-arg BASE="$base" \
    --build-arg DISTRO="$name" \
    -t "lsinst-e2e-$name" .
  docker run --rm "lsinst-e2e-$name"
}

run_one debian debian:bookworm-slim
run_one ubuntu ubuntu:24.04
run_one fedora fedora:latest
run_one arch archlinux:base
run_one alpine alpine:3.20
