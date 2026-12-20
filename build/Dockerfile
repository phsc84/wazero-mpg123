# Build environment for mpg123.wasm (see build/build.sh).
#
# Base image pinned by digest (SPEC-thirdparty TP-1); Dependabot proposes updates.
FROM debian:bookworm-slim@sha256:e67eeead736ff7bbe258ef088bff683635c561b1fcfefad0806c1df4ab49ce0e

RUN apt-get update \
 && apt-get install -y --no-install-recommends \
      ca-certificates curl git patch xz-utils bzip2 \
 && rm -rf /var/lib/apt/lists/*

# wasi-sdk, pinned by version and checksum.
ARG WASI_SDK_VERSION=34
ARG WASI_SDK_SHA256=b761e3a0721dbae9c09a0059e5fdb2bf917d1b4a8a7b430fb3b5aafb0984b2c4
RUN curl -fsSL -o /tmp/wasi-sdk.tgz \
      "https://github.com/WebAssembly/wasi-sdk/releases/download/wasi-sdk-${WASI_SDK_VERSION}/wasi-sdk-${WASI_SDK_VERSION}.0-x86_64-linux.tar.gz" \
 && echo "${WASI_SDK_SHA256}  /tmp/wasi-sdk.tgz" | sha256sum -c - \
 && mkdir -p /opt/wasi-sdk \
 && tar -xzf /tmp/wasi-sdk.tgz -C /opt/wasi-sdk --strip-components=1 \
 && rm /tmp/wasi-sdk.tgz

# The repository is mounted at /src and may belong to another user.
RUN git config --system --add safe.directory '*'

ENV WASI_SDK=/opt/wasi-sdk
WORKDIR /src
CMD ["build/build.sh"]
