#!/usr/bin/env bash
set -euo pipefail
: "${CCLOW_TEST_MYSQL_DSN:?set an admin DSN for disposable test schemas}"
: "${CCLOW_TEST_DOCKER_SOCKET:?set a Docker socket}"
: "${CCLOW_TEST_EXECUTOR_IMAGE:?set the pinned Python execution image}"
[[ -S "$CCLOW_TEST_DOCKER_SOCKET" ]] || { echo 'Docker socket is unavailable' >&2; exit 1; }
[[ "$CCLOW_TEST_EXECUTOR_IMAGE" == *@sha256:* ]] || { echo 'Execution image must be digest-pinned' >&2; exit 1; }
# The caller prepares MySQL and pulls the image. Tests create/drop only their own random schemas.
go test -race -count=1 ./...
go vet ./...
go build -o bin/cclow ./cmd/cclow
