#!/usr/bin/env bash
# Runs build/build.sh inside the pinned build container. This file is
# identical in all wazero-* forks (DeskSafe SPEC-thirdparty TP-1c).
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
IMAGE="$(basename "$ROOT" | tr '[:upper:]' '[:lower:]')-build"

docker build -t "$IMAGE" "$ROOT/build"
docker run --rm -u "$(id -u):$(id -g)" -v "$ROOT":/src "$IMAGE"
