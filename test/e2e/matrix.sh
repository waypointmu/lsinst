#!/bin/bash
set -euo pipefail

cd "$(dirname "$0")/../.."

scripts/build-artifacts.sh

run_one() {
  name=$1
  base=$2
  platform=${3:-}
  echo "== $name ($base) =="
  platform_args=""
  if [ -n "$platform" ]; then
    platform_args="--platform $platform"
  fi
  # shellcheck disable=SC2086
  docker build $platform_args \
    -f ../lsinst-tests/docker/e2e-matrix.Dockerfile \
    --build-arg BASE="$base" \
    --build-arg DISTRO="$name" \
    -t "lsinst-e2e-$name" .
  # shellcheck disable=SC2086
  docker run --rm $platform_args "lsinst-e2e-$name"
}

run_one debian debian:bookworm-slim
run_one ubuntu ubuntu:24.04
run_one fedora fedora:latest
run_one arch archlinux:base linux/amd64
run_one alpine alpine:3.20
