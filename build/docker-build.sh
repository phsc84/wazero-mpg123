#!/usr/bin/env bash
# Runs build/build.sh inside the pinned build container.
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
IMAGE=wazero-mpg123-build

docker build -t "$IMAGE" "$ROOT/build"
docker run --rm -u "$(id -u):$(id -g)" -v "$ROOT":/src "$IMAGE"
