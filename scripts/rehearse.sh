#!/usr/bin/env bash
# The entire stack is disposable. Never inherit remote host or production credentials.
set -euo pipefail
cd "$(dirname "$0")/.."
umask 077
revision=$(git rev-parse HEAD)
tmp=$(mktemp -d)
project="analytics-test-$(openssl rand -hex 6)"
export SITE_HOST=site.test API_HOST=api.test TLS_OPTION=local_certs
export MCP_AUTH=off MCP_URL='' MCP_ORIGINS='' MCP_ISSUER='' MCP_JWKS_URL=''
export HTTP_BIND=127.0.0.1: HTTPS_BIND=127.0.0.1: PRUNE_EVENTS=true
export ANALYTICS_IMAGE="$project:$revision"
POSTGRES_PASSWORD=$(openssl rand -hex 24)
APP_PASSWORD=$(openssl rand -hex 24)
OWNER_TOKEN=$(openssl rand -hex 32)
export POSTGRES_PASSWORD APP_PASSWORD OWNER_TOKEN
(umask 022 && git archive "$revision" | tar -xf - -C "$tmp")
stack() { docker compose --env-file /dev/null -p "$project" -f "$tmp/ops/production/compose.yaml" "$@"; }
cleanup() {
  stack down --volumes --remove-orphans >/dev/null
  docker image rm "$ANALYTICS_IMAGE" >/dev/null 2>&1 || true
  rm -rf "$tmp"
}
trap cleanup EXIT
sql() { stack exec -T db psql -X -v ON_ERROR_STOP=1 -At -U postgres -d "$1" -c "$2"; }
docker build --build-arg "REVISION=$revision" -t "$ANALYTICS_IMAGE" "$tmp"
stack up -d
EDGE_PORT=$(stack port edge 443 | cut -d: -f2)
plain=$(stack port edge 80 | cut -d: -f2)
export EDGE_PORT TEST_CA="$tmp/ca.crt"
for _ in {1..30}; do
  if stack exec -T edge cat /data/caddy/pki/authorities/local/root.crt > "$TEST_CA" 2>/dev/null; then break; fi
  sleep 1
done
curl --noproxy '*' -sSI -H "Host: $SITE_HOST" "http://127.0.0.1:$plain/" > "$tmp/headers"
grep -q '308' "$tmp/headers"
grep -qi "Location: https://$SITE_HOST/" "$tmp/headers"
ready() {
  curl --noproxy '*' --cacert "$TEST_CA" --resolve "$API_HOST:$EDGE_PORT:127.0.0.1" \
    --retry 10 --retry-delay 1 --retry-all-errors -fsS "https://$API_HOST:$EDGE_PORT/readyz"
}
ready
node "$tmp/ops/production/probe.mjs"
counts="SELECT string_agg(project||'='||n, ',' ORDER BY project) FROM (SELECT project,count(*) n FROM events GROUP BY project) totals"
expected="sample-board=3,sample-editor=4"
[[ $(sql analytics "$counts") == "$expected" ]]
# Shift only synthetic timestamps into the last complete report day.
sql analytics "UPDATE events SET occurred_at=date_trunc('day',now(),'UTC')-interval '1 hour'+seq*interval '1 second'"
node "$tmp/ops/production/probe.mjs" reports
stack exec -T db pg_dump -U postgres -Fc analytics > "$tmp/backup.dump"
stack exec -T db createdb -U postgres -O collector restored
stack exec -T db pg_restore -U postgres --exit-on-error -d restored < "$tmp/backup.dump"
sql restored "DELETE FROM owner_sessions; DELETE FROM agent_changes; UPDATE agent_grants SET revoked_at=now() WHERE revoked_at IS NULL"
[[ $(sql restored "$counts") == "$expected" ]]
sql analytics "UPDATE events SET occurred_at=occurred_at-interval '100 days'"
# Reuse the same browser cookie after a full app replacement.
owner() {
  curl --noproxy '*' --cacert "$TEST_CA" --resolve "$SITE_HOST:$EDGE_PORT:127.0.0.1" \
    -sS -o /dev/null -w '%{http_code}' -b "$tmp/cookies" -H 'Sec-Fetch-Site: same-origin' "$@"
}
base="https://$SITE_HOST:$EDGE_PORT"
touch "$tmp/cookies"
[[ $(printf 'key=%s' "$OWNER_TOKEN" | owner -c "$tmp/cookies" --data-binary @- "$base/admin/login") == 303 ]]
stack up -d --force-recreate --no-deps app
ready
[[ $(owner "$base/v1/projects") == 200 ]]
[[ $(owner -X POST "$base/admin/logout") == 303 ]]
[[ $(owner "$base/v1/projects") == 401 ]]
echo "Owner session survived app replacement and failed replay after logout"
for _ in {1..30}; do
  if [[ $(sql analytics 'SELECT count(*) FROM events') == 0 ]]; then break; fi
  sleep 1
done
[[ $(sql analytics 'SELECT count(*) FROM events') == 0 ]]
stack stop app
sql postgres "ALTER DATABASE analytics RENAME TO pre_restore"
sql postgres "ALTER DATABASE restored RENAME TO analytics"
stack start app
ready
[[ $(sql analytics "$counts") == "$expected" ]]
node "$tmp/ops/production/probe.mjs" reports
if stack logs --no-color | grep -E 'installation_id|analytics_session|task_opened|edit_saved' >/dev/null; then
  echo 'Unexpected analytics fields in service logs' >&2
  exit 1
fi
echo "PostgreSQL backup, startup cleanup and database rollback verified"
