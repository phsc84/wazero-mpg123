# wazero-mpg123

[libmpg123](https://www.mpg123.de/) (the MPEG audio decoder of the mpg123 project) compiled to a WebAssembly module for [wazero](https://wazero.io), with a standard toolchain (wasi-sdk) and stripped down to decoding one stream to float samples. Built for [DeskSafe](https://github.com/phsc84/DeskSafe), which uses it to measure the loudness of MP3 files for ReplayGain. DeskSafe reads and writes the tags itself, in Go, and passes only the audio to the module.

## Status

| | |
|---|---|
| Upstream | mpg123 `1.34.1`, the release tarball pinned by SHA-256, see [`UPSTREAM.env`](UPSTREAM.env) |
| Toolchain | wasi-sdk 34 (`wasm32-wasip1`, WASI reactor), no compiler fork |
| setjmp/longjmp | Not used by the generic decoder (only by ARM CPU detection, which isn't built): no exception handling, no threads, no SIMD |
| Stripped to | The generic C decoder (`OPT_GENERIC`) with float output, Layers I to III, gapless playback, the portable reader API; a small C interface ([`shim/`](shim), ABI 1). No integer output, resampling, equalizer, ICY, ID3 parsing, output modules or programs |
| Patches | 0 ([`patches/`](patches)) |
| Module size | About 190 KB |
| Verified | In wazero v1.12.0 ([`test/wazero`](test/wazero)): hand-made frames decode to the expected silence; non-audio, empty and aborted streams are refused. In CI, MP3s made by lame (CBR, VBR with LAME tag, mono, MPEG-2) decode to the same number of samples as a native mpg123 built from the same tarball with the same decoder, and to the same values within 1e-5 of full scale (seen: about 2e-6, float rounding of clang for WebAssembly against gcc for x86) |
| Speed | 1 h of MP3 in about 10–19 s in wazero, on a GitHub runner |
| Reproducible | Two builds give the same SHA-256 (checked in CI) |

**Runtime requirement:** none beyond wazero's core features.

## Why a tarball, not a submodule

mpg123 is developed in Subversion and released as tarballs; there is no official git repository to pin. The build downloads the tarball named in `UPSTREAM.env` (from mpg123.de, or the SourceForge mirror) and refuses it unless its SHA-256 matches. Updates are found by the weekly check below.

## Layout

```
upstream/       the downloaded tarball (not in git)
patches/        numbered patches, each starting with why it is needed (none yet)
shim/           mpg123_shim.h/.c: the interface DeskSafe calls
build/          build.sh, common.sh (the same in all wazero forks), config.h, docker-build.sh,
                Dockerfile (pinned wasi-sdk)
test/wazero/    streams decoded in wazero (Go module), compared with native
                mpg123 in CI
UPSTREAM.env    tracked upstream: version, tarball URLs and SHA-256, release page
```

## How it is built

- wasi-sdk's `clang` compiles libmpg123's sources for the generic decoder directly ([`build/build.sh`](build/build.sh)); there is no configure step, because the target is fixed. [`build/config.h`](build/config.h) holds the answers configure would find and the features left out.
- `-O2 -fno-exceptions`, with unused functions removed at link time (`--gc-sections`, `--strip-all`).
- The shim is linked with the library into a reactor (`-mexec-model=reactor`) that exports only the shim's functions and `memory`.

## Usage

The module is a WASI reactor exporting `memory`, `_initialize`, `ds_abi_version`, `ds_open`, `ds_info`, `ds_decode`, `ds_buffer`, `ds_errors`, `ds_error` and `ds_close`, the same interface as [wazero-libflac](https://github.com/phsc84/wazero-libflac). It imports one function, `env.ds_read(ptr, len) -> n`, through which the host passes the stream (`n` bytes read, 0 at the end, -1 to abort); there is no seeking. `ds_decode` returns the frames of the next MPEG frame as interleaved float32 at `ds_buffer`. Encoder delay and padding from a LAME/Xing header are left out (gapless). Details are in [`shim/mpg123_shim.h`](shim/mpg123_shim.h). `ds_close` frees everything, so one instance can decode many streams.

The module needs no file system, environment or arguments. In wazero, provide `env.ds_read`, instantiate with `WithStartFunctions("_initialize")` and check `ds_abi_version` (currently 1).

## Build

```sh
git clone https://github.com/phsc84/wazero-mpg123
cd wazero-mpg123
build/docker-build.sh               # or: WASI_SDK=/path/to/wasi-sdk build/build.sh
cd test/wazero && go test ./...
```

A build takes a few seconds. Output: `out/mpg123.wasm`, `out/VERSION`, `out/SHA256SUMS`.

## Releases

A release `v*` publishes `mpg123.wasm`, `VERSION` and `SHA256SUMS`. Push a tag, or create the release in the GitHub UI: either way, `.github/workflows/build.yml` builds twice, checks that the SHA-256 matches, runs the tests and attaches the three files.

## Updates

A weekly workflow (`.github/workflows/upstream-check.yml`) opens an issue when mpg123.de has a newer release or when [OSV.dev](https://osv.dev) lists an advisory for the pinned version (OSV can't match mpg123 by commit, so it is asked for the Debian ecosystem, which compares versions as dpkg does). Dependabot keeps the GitHub Actions, the Go test module and the build image up to date. To update mpg123: change version, URLs and SHA-256 in `UPSTREAM.env`, check `build/config.h` and the source list against the new release, check that every patch is still needed, build, test, create a release.

## Credit

None taken over: the build, the shim and the tests are written for this repository.

## Licence

libmpg123 is under the GNU Lesser General Public License 2.1 ([`COPYING`](COPYING), from the mpg123 tarball). The build scripts, the shim and the tests in this repository are under the same licence.
