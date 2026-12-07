# syntax=docker/dockerfile:1

FROM --platform=$BUILDPLATFORM golang:1.26-bookworm AS server-build
WORKDIR /src
COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download
COPY cmd/ ./cmd/
COPY internal/ ./internal/
ARG TARGETOS
ARG TARGETARCH
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOOS="$TARGETOS" GOARCH="$TARGETARCH" \
    go build -trimpath -o /out/cclow ./cmd/cclow

FROM --platform=$BUILDPLATFORM node:24-bookworm-slim AS web-build
WORKDIR /src
COPY web/package.json web/package-lock.json ./
RUN --mount=type=cache,target=/root/.npm npm ci
COPY web/ ./
RUN npm run build

FROM --platform=$BUILDPLATFORM debian:bookworm-slim AS cli-build
RUN apt-get update \
    && apt-get install -y --no-install-recommends ca-certificates curl \
    && rm -r /var/lib/apt/lists/*
WORKDIR /downloads
ARG TARGETARCH
ARG LARK_CLI_VERSIONS
ARG GH_VERSIONS
RUN set -efu; \
    case "$TARGETARCH" in amd64|arm64) ;; *) echo "Unsupported CLI architecture: $TARGETARCH" >&2; exit 1 ;; esac; \
    download() { curl --fail --silent --show-error --location --retry 3 --proto '=https' --proto-redir '=https' "$1" -o "$2"; }; \
    check_version() { \
      case "$1" in .*|*[!0-9A-Za-z.+-]*) echo "Invalid CLI version: $1" >&2; exit 1 ;; esac; \
    }; \
    for version in ${LARK_CLI_VERSIONS:-1.0.100}; do \
      check_version "$version"; \
      release="https://github.com/larksuite/cli/releases/download/v${version}"; \
      archive="lark-cli-${version}-linux-${TARGETARCH}.tar.gz"; \
      destination="/out/lark-cli/${version}"; \
      download "$release/$archive" "$archive"; \
      download "$release/checksums.txt" lark-checksums.txt; \
      sha256sum --ignore-missing -c lark-checksums.txt; \
      tar -xzf "$archive" lark-cli LICENSE; \
      install -Dm755 lark-cli "$destination/bin/lark-cli"; \
      install -Dm644 LICENSE "$destination/LICENSE"; \
    done; \
    for version in ${GH_VERSIONS:-2.106.1}; do \
      check_version "$version"; \
      release="https://github.com/cli/cli/releases/download/v${version}"; \
      package="gh_${version}_linux_${TARGETARCH}"; \
      destination="/out/gh/${version}"; \
      download "$release/$package.tar.gz" "$package.tar.gz"; \
      download "$release/gh_${version}_checksums.txt" gh-checksums.txt; \
      sha256sum --ignore-missing -c gh-checksums.txt; \
      tar -xzf "$package.tar.gz" "$package/bin/gh" "$package/LICENSE"; \
      install -Dm755 "$package/bin/gh" "$destination/bin/gh"; \
      install -Dm644 "$package/LICENSE" "$destination/LICENSE"; \
    done

FROM debian:bookworm-slim
RUN apt-get update \
    && apt-get install -y --no-install-recommends ca-certificates curl git \
    && rm -r /var/lib/apt/lists/* \
    && install -d -m 0700 -o 10001 -g 10001 /var/lib/cclow
COPY --from=server-build /out/cclow /usr/local/bin/cclow
COPY --from=web-build /src/dist /opt/cclow/web
COPY --from=cli-build /out/ /opt/cclow/cli/
ENV AGENT_DATA_DIR=/var/lib/cclow \
    AGENT_CLI_ROOT=/opt/cclow/cli \
    AGENT_WEB_ROOT=/opt/cclow/web \
    AGENT_LISTEN=0.0.0.0:18080
USER 10001:10001
WORKDIR /opt/cclow
EXPOSE 18080
HEALTHCHECK --interval=10s --timeout=3s --start-period=20s \
    CMD curl --fail --silent http://127.0.0.1:18080/readyz || exit 1
ENTRYPOINT ["/usr/local/bin/cclow"]
CMD ["--env", ""]
