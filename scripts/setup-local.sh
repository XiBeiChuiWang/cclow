#!/usr/bin/env sh
set -eu
cd "$(dirname "$0")/.."

if [ ! -f .env ]; then
    umask 077
    db_port="${AGENT_DB_PORT:-13306}"
    case "$db_port" in
        *[!0-9]*)
            printf '%s\n' 'AGENT_DB_PORT must be a TCP port between 1 and 65535.' >&2
            exit 1
            ;;
    esac
    if ! [ "$db_port" -ge 1 ] || ! [ "$db_port" -le 65535 ]; then
        printf '%s\n' 'AGENT_DB_PORT must be a TCP port between 1 and 65535.' >&2
        exit 1
    fi
    db_password="$(openssl rand -hex 20)"
    db_root_password="$(openssl rand -hex 20)"
    admin_password="$(openssl rand -hex 16)"
    master_key="$(openssl rand -hex 32)"
    {
        printf 'AGENT_DB_PORT=%s\n' "$db_port"
        printf 'AGENT_DB_PASSWORD=%s\n' "$db_password"
        printf 'AGENT_DB_ROOT_PASSWORD=%s\n' "$db_root_password"
        printf 'AGENT_MYSQL_DSN=agentcore:%s@tcp(127.0.0.1:%s)/agentcore?parseTime=true&loc=UTC\n' "$db_password" "$db_port"
        printf 'AGENT_MYSQL_TEST_DSN=agentcore:%s@tcp(127.0.0.1:%s)/agentcore_test?parseTime=true&loc=UTC\n' "$db_password" "$db_port"
        printf 'AGENT_ADMIN_USER=admin\n'
        printf 'AGENT_ADMIN_PASSWORD=%s\n' "$admin_password"
        printf 'AGENT_MASTER_KEY=%s\n' "$master_key"
        printf 'AGENT_LISTEN=127.0.0.1:18080\n'
    } > .env
fi

if [ -z "${AGENT_MYSQL_TEST_DSN:-}" ] && ! grep -q '^AGENT_MYSQL_TEST_DSN=.' .env; then
    printf '%s\n' 'To run integration tests, set AGENT_MYSQL_TEST_DSN to a dedicated MySQL test database.' >&2
fi
configured_port="$(sed -n 's/^AGENT_DB_PORT=//p' .env)"
if [ -n "${AGENT_DB_PORT:-}" ] && [ "$AGENT_DB_PORT" != "${configured_port:-13306}" ]; then
    printf '%s\n' 'Update AGENT_DB_PORT and the local DSN ports together in .env.' >&2
    exit 1
fi
mkdir -p .local/data .local/cli/skills
docker compose up -d --wait mysql
docker compose exec -T mysql sh -c 'MYSQL_PWD="$MYSQL_ROOT_PASSWORD" exec mysql -u root' <<'SQL'
CREATE DATABASE IF NOT EXISTS agentcore_test;
GRANT ALL PRIVILEGES ON agentcore_test.* TO 'agentcore'@'%';
SQL
npm --prefix web ci
npm --prefix web run build
