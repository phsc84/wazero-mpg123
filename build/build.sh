#!/usr/bin/env bash
# Builds mpg123.wasm: libmpg123 (the release tarball named in UPSTREAM.env,
# checked by SHA-256, + patches/) and the shim (shim/) as a WASI preview 1
# reactor module, compiled with wasi-sdk's clang directly from a fixed list
# of sources (no configure: the target is fixed, see build/config.h).
#
# mpg123 is developed in Subversion and released as tarballs, so the source
# is the tarball, not a git submodule (DeskSafe SPEC-audio AS-4).
#
# Usage:  build/build.sh            (needs WASI_SDK, curl, tar with bzip2)
#         build/docker-build.sh     (same, inside the pinned container)
#
# Output: out/mpg123.wasm, out/VERSION, out/SHA256SUMS
set -euo pipefail

NAME=mpg123
. "$(dirname "$0")/common.sh"

VERSION="$(pinned version)"
TARBALL="$ROOT/upstream/mpg123-$VERSION.tar.bz2"

# No exceptions, no threads, no SIMD: the generic decoder needs none of them.
CFLAGS_COMMON="-O2 -fno-exceptions -ffunction-sections -fdata-sections"

# The library's sources for the generic decoder with float output.
SOURCES="libmpg123/parse libmpg123/frame libmpg123/format libmpg123/dct64 libmpg123/equalizer
  libmpg123/id3 libmpg123/optimize libmpg123/readers libmpg123/tabinit libmpg123/libmpg123
  libmpg123/index libmpg123/layer1 libmpg123/layer2 libmpg123/layer3 libmpg123/synth_real
  libmpg123/stringbuf libmpg123/feature compat/compat compat/compat_str"

echo "== get the release tarball"
mkdir -p "$ROOT/upstream"
if [ ! -f "$TARBALL" ]; then
  curl -fsSL -o "$TARBALL.part" "$(pinned url)" || curl -fsSL -o "$TARBALL.part" "$(pinned mirror)"
  mv "$TARBALL.part" "$TARBALL"
fi
echo "$(pinned sha256)  $TARBALL" | sha256sum -c - >/dev/null || { echo "SHA-256 mismatch: $TARBALL" >&2; exit 1; }

start
echo "== unpack and apply patches"
tar -xjf "$TARBALL" -C "$WORK/src" --strip-components=1
apply_patches

echo "== compile and link mpg123.wasm (reactor)"
files=()
for s in $SOURCES; do files+=("$WORK/src/src/$s.c"); done
"$WASI_SDK/bin/clang" --target=wasm32-wasip1 $CFLAGS_COMMON \
  -mexec-model=reactor \
  -DHAVE_CONFIG_H -DPACKAGE_VERSION="\"$VERSION\"" -DOPT_GENERIC -DREAL_IS_FLOAT -DNDEBUG \
  -I "$ROOT/build" -I "$WORK/src/src" -I "$WORK/src/src/include" -I "$WORK/src/src/compat" -I "$WORK/src/src/libmpg123" -I "$ROOT/shim" \
  -Wno-unused-command-line-argument \
  "$ROOT/shim/mpg123_shim.c" "${files[@]}" \
  -Wl,--gc-sections -Wl,--strip-all \
  -o "$OUT/$NAME.wasm"

finish "mpg123 $VERSION ($(basename "$TARBALL"), sha256 $(pinned sha256))" \
  "$CFLAGS_COMMON, OPT_GENERIC, float output, wasm32-wasip1, reactor"
