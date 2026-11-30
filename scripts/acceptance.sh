#!/usr/bin/env bash
set -euo pipefail
: "${CCLOW_TEST_MYSQL_DSN:?set an admin DSN for disposable test schemas}"
# Optional real Docker acceptance: caller prepares an isolated daemon and pulls
# a digest-pinned Python image. local acceptance needs no Docker.
if [[ -n "${CCLOW_TEST_DOCKER_SOCKET:-}" || -n "${CCLOW_TEST_EXECUTOR_IMAGE:-}" ]]; then
  : "${CCLOW_TEST_DOCKER_SOCKET:?set a Docker socket}"
  : "${CCLOW_TEST_EXECUTOR_IMAGE:?set the pinned Python execution image}"
  [[ -S "$CCLOW_TEST_DOCKER_SOCKET" ]] || { echo 'Docker socket is unavailable' >&2; exit 1; }
  [[ "$CCLOW_TEST_EXECUTOR_IMAGE" == *@sha256:* ]] || { echo 'Execution image must be digest-pinned' >&2; exit 1; }
fi
# Tests create/drop only their own random schemas; never point at a production account.
go test -race -count=1 ./...
go vet ./...
mkdir -p bin
go build -o bin/cclow ./cmd/cclow
go build -o bin/cclow-web ./cmd/cclow-web
go build -o bin/cclow-inspect ./cmd/cclow-inspect
npm --prefix web test
npm --prefix web run build
python3 scripts/generate-api.py --check
