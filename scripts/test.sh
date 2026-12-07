#!/usr/bin/env sh
set -eu
cd "$(dirname "$0")/.."

dotenv_dsn() {
    value="$(sed -n "s/^[[:space:]]*$1=//p" .env | sed -n '1s/[[:space:]]*$//p')"
    case "$value" in
        \"*\") value="${value#\"}"; value="${value%\"}" ;;
        \'*\') value="${value#\'}"; value="${value%\'}" ;;
    esac
    printf '%s' "$value"
}

if [ -z "${AGENT_MYSQL_TEST_DSN:-}" ]; then
    if [ ! -f .env ]; then
        printf '%s\n' 'Run ./scripts/setup-local.sh or supply AGENT_MYSQL_TEST_DSN.' >&2
        exit 1
    fi
    AGENT_MYSQL_TEST_DSN="$(dotenv_dsn AGENT_MYSQL_TEST_DSN)"
fi
if [ -z "$AGENT_MYSQL_TEST_DSN" ]; then
    printf '%s\n' 'Run ./scripts/setup-local.sh to configure the dedicated MySQL test database.' >&2
    exit 1
fi
export AGENT_MYSQL_TEST_DSN
if [ -z "${AGENT_MYSQL_DSN+x}" ] && [ -f .env ]; then
    AGENT_MYSQL_DSN="$(dotenv_dsn AGENT_MYSQL_DSN)"
    export AGENT_MYSQL_DSN
fi

go test -count=1 ./internal/adapters/mysql -run '^TestConfiguredTestDatabase$'
go test -race -count=1 ./...
go vet ./...
npm --prefix web test
npm --prefix web run build
