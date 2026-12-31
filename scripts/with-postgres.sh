#!/usr/bin/env bash
# Always isolate integration tests from developer and production databases.
set -euo pipefail
unset DATABASE_URL TEST_DATABASE_URL
password=$(openssl rand -hex 16)
id=$(docker run --rm --detach --publish 127.0.0.1::5432 \
  --tmpfs /var/lib/postgresql \
  -e POSTGRES_PASSWORD="$password" -e POSTGRES_DB=analytics_test postgres:19.0-trixie)
trap 'docker stop --time 3 "$id" >/dev/null' EXIT
trap 'exit 1' INT TERM
# Wait for Docker to publish the ephemeral port. Never fall back to a host database.
for ((i = 0; i < 30; i++)); do
  port=$(docker port "$id" 5432/tcp | cut -d: -f2)
  if [[ $port =~ ^[1-9][0-9]+$ ]]; then break; fi
  sleep 0.2
done
[[ $port =~ ^[1-9][0-9]+$ ]] || exit 1
export TEST_DATABASE_URL="postgres://postgres:$password@127.0.0.1:$port/analytics_test?sslmode=disable"
for ((i = 0; i < 60; i++)); do
  if docker exec "$id" pg_isready -h 127.0.0.1 -U postgres -d analytics_test >/dev/null; then
    docker exec "$id" psql -U postgres -d analytics_test -Atc 'SHOW server_version'
    "$@"
    exit 0
  fi
  sleep 0.5
done
echo "PostgreSQL did not become ready" >&2
exit 1
