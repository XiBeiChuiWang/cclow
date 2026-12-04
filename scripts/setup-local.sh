#!/usr/bin/env sh
set -eu
cd "$(dirname "$0")/.."

if [ ! -f .env ]; then
    umask 077
    db_password="$(openssl rand -hex 20)"
    db_root_password="$(openssl rand -hex 20)"
    admin_password="$(openssl rand -hex 16)"
    master_key="$(openssl rand -base64 32)"
    {
        printf 'AGENT_DB_PORT=13306\n'
        printf 'AGENT_DB_PASSWORD=%s\n' "$db_password"
        printf 'AGENT_DB_ROOT_PASSWORD=%s\n' "$db_root_password"
        printf 'AGENT_MYSQL_DSN=agentcore:%s@tcp(127.0.0.1:13306)/agentcore?parseTime=true&loc=UTC\n' "$db_password"
        printf 'AGENT_MYSQL_TEST_DSN=agentcore:%s@tcp(127.0.0.1:13306)/agentcore_test?parseTime=true&loc=UTC\n' "$db_password"
        printf 'AGENT_ADMIN_USER=admin\n'
        printf 'AGENT_ADMIN_PASSWORD=%s\n' "$admin_password"
        printf 'AGENT_MASTER_KEY=%s\n' "$master_key"
        printf 'AGENT_LISTEN=127.0.0.1:18080\n'
    } > .env
fi

mkdir -p .local/data .local/cli/skills
docker compose up -d --wait mysql
docker compose exec -T mysql sh -c 'MYSQL_PWD="$MYSQL_ROOT_PASSWORD" exec mysql -u root' <<'SQL'
CREATE DATABASE IF NOT EXISTS agentcore_test;
GRANT ALL PRIVILEGES ON agentcore_test.* TO 'agentcore'@'%';
SQL
if ! sed -n 's/^AGENT_MYSQL_TEST_DSN=//p' .env | read -r test_dsn; then
    test_dsn="$(sed -n 's/^AGENT_MYSQL_DSN=//p' .env | sed 's@/agentcore[?]@/agentcore_test?@')"
    if [ -z "$test_dsn" ]; then
        printf '%s\n' 'Set AGENT_MYSQL_TEST_DSN to use the dedicated MySQL test database.' >&2
        exit 1
    fi
    printf '\nAGENT_MYSQL_TEST_DSN=%s\n' "$test_dsn" >> .env
fi
npm --prefix web ci
npm --prefix web run build
