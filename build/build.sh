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

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
WASI_SDK="${WASI_SDK:-/opt/wasi-sdk}"
WORK="${WORK:-$ROOT/work}"
OUT="${OUT:-$ROOT/out}"

CC="$WASI_SDK/bin/clang"
[ -x "$CC" ] || [ -x "$CC.exe" ] || { echo "wasi-sdk not found in $WASI_SDK (set WASI_SDK)" >&2; exit 1; }

get() { sed -n "s/^$1=//p" "$ROOT/UPSTREAM.env"; }
VERSION="$(get version)"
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
  curl -fsSL -o "$TARBALL.part" "$(get url)" || curl -fsSL -o "$TARBALL.part" "$(get mirror)"
  mv "$TARBALL.part" "$TARBALL"
fi
echo "$(get sha256)  $TARBALL" | sha256sum -c - >/dev/null || { echo "SHA-256 mismatch: $TARBALL" >&2; exit 1; }

rm -rf "$WORK" "$OUT"
mkdir -p "$WORK" "$OUT"

echo "== unpack and apply patches"
mkdir "$WORK/src"
tar -xjf "$TARBALL" -C "$WORK/src" --strip-components=1
for p in "$ROOT"/patches/*.patch; do
  [ -e "$p" ] || continue
  echo "   $(basename "$p")"
  patch -d "$WORK/src" -p1 --forward --batch --quiet < "$p"
done

echo "== compile and link mpg123.wasm (reactor)"
files=()
for s in $SOURCES; do files+=("$WORK/src/src/$s.c"); done
"$CC" --target=wasm32-wasip1 $CFLAGS_COMMON \
  -mexec-model=reactor \
  -DHAVE_CONFIG_H -DOPT_GENERIC -DREAL_IS_FLOAT -DNDEBUG \
  -I "$ROOT/build" -I "$WORK/src/src" -I "$WORK/src/src/include" -I "$WORK/src/src/compat" -I "$WORK/src/src/libmpg123" -I "$ROOT/shim" \
  -Wno-unused-command-line-argument \
  "$ROOT/shim/mpg123_shim.c" "${files[@]}" \
  -Wl,--gc-sections -Wl,--strip-all \
  -o "$OUT/mpg123.wasm"

echo "== VERSION and SHA256SUMS"
{
  echo "upstream: mpg123 $VERSION ($(basename "$TARBALL"), sha256 $(get sha256))"
  echo "fork: $(git -C "$ROOT" describe --tags --always --dirty 2>/dev/null || echo unknown) ($(git -C "$ROOT" rev-parse --verify -q HEAD || echo none))"
  echo "toolchain: wasi-sdk $(head -1 "$WASI_SDK/VERSION")"
  echo "flags: $CFLAGS_COMMON, OPT_GENERIC, float output, wasm32-wasip1, reactor"
  echo "patches: $(ls "$ROOT"/patches/*.patch 2>/dev/null | wc -l)"
} > "$OUT/VERSION"
(cd "$OUT" && sha256sum mpg123.wasm > SHA256SUMS)

cat "$OUT/VERSION"
cat "$OUT/SHA256SUMS"
ls -l "$OUT/mpg123.wasm"
