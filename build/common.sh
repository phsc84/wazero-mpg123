# Sourced by build.sh. This file is identical in all wazero-* forks
# (DeskSafe SPEC-thirdparty TP-1c): change it in all of them at once.
#
# build.sh sets NAME (the module is out/$NAME.wasm) before sourcing it.

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
WASI_SDK="${WASI_SDK:-/opt/wasi-sdk}"
WORK="${WORK:-$ROOT/work}"
OUT="${OUT:-$ROOT/out}"
JOBS="${JOBS:-$(nproc)}"

[ -x "$WASI_SDK/bin/clang" ] || { echo "wasi-sdk not found in $WASI_SDK (set WASI_SDK)" >&2; exit 1; }

# pinned <key>: a value from UPSTREAM.env.
pinned() { sed -n "s/^$1=//p" "$ROOT/UPSTREAM.env"; }

# start: empties work/ and out/.
start() {
  rm -rf "$WORK" "$OUT"
  mkdir -p "$WORK/src" "$OUT"
}

# apply_patches: applies patches/*.patch to work/src, in order.
apply_patches() {
  local p
  for p in "$ROOT"/patches/*.patch; do
    [ -e "$p" ] || continue
    echo "   $(basename "$p")"
    patch -d "$WORK/src" -p1 --forward --batch --quiet < "$p"
  done
}

# unpack_submodule <name>: copies upstream/<name> to work/src and patches it.
unpack_submodule() {
  echo "== copy upstream and apply patches"
  git -C "$ROOT/upstream/$1" archive --format=tar HEAD | tar -x -C "$WORK/src"
  apply_patches
}

# submodule_version <name>: tag and commit of upstream/<name>, for finish.
submodule_version() { echo "$(pinned tag) ($(git -C "$ROOT/upstream/$1" rev-parse HEAD))"; }

# finish <upstream> <flags> [<line>...]: writes out/VERSION (with the extra
# lines before the patch count) and out/SHA256SUMS, and shows them.
finish() {
  local upstream="$1" flags="$2"
  shift 2
  echo "== VERSION and SHA256SUMS"
  {
    echo "upstream: $upstream"
    echo "fork: $(git -C "$ROOT" describe --tags --always --dirty 2>/dev/null || echo unknown) ($(git -C "$ROOT" rev-parse --verify -q HEAD || echo none))"
    echo "toolchain: wasi-sdk $(head -1 "$WASI_SDK/VERSION")"
    echo "flags: $flags"
    [ $# -eq 0 ] || printf '%s\n' "$@"
    echo "patches: $(ls "$ROOT"/patches/*.patch 2>/dev/null | wc -l)"
  } > "$OUT/VERSION"
  (cd "$OUT" && sha256sum "$NAME.wasm" > SHA256SUMS)

  cat "$OUT/VERSION" "$OUT/SHA256SUMS"
  ls -l "$OUT/$NAME.wasm"
}
