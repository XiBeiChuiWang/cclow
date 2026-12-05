#!/usr/bin/env sh
set -eu
cd "$(dirname "$0")/.."

if [ -z "${AGENT_MYSQL_TEST_DSN:-}" ]; then
    if [ ! -f .env ]; then
        printf '%s\n' 'Run ./scripts/setup-local.sh or supply AGENT_MYSQL_TEST_DSN.' >&2
        exit 1
    fi
    AGENT_MYSQL_TEST_DSN="$(sed -n 's/^AGENT_MYSQL_TEST_DSN=//p' .env)"
    export AGENT_MYSQL_TEST_DSN
fi
if [ -z "$AGENT_MYSQL_TEST_DSN" ]; then
    printf '%s\n' 'Run ./scripts/setup-local.sh to configure the dedicated MySQL test database.' >&2
    exit 1
fi

go test -race -count=1 ./...
go vet ./...
npm --prefix web test
npm --prefix web run build
