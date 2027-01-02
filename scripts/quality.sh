#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."

case "${1:-}" in
  check)
    shellcheck scripts/*.sh ops/production/*.sh
    arbitre
    typos README.md AGENTS.md docs cmd contracts internal db sdk/src sdk/tests scripts web/landing web/login web/dashboard/src web/dashboard/tests
    rumdl check README.md AGENTS.md docs sdk/README.md
    npm --prefix web run build
    npm --prefix web run demo
    npm --prefix sdk run build
    npm --prefix sdk test
    export LIVE_BROWSER=1
    go mod tidy -diff
    go mod verify
    go vet -mod=readonly ./...
    golangci-lint run ./...
    go-arch-lint check
    # Goose executes forward migrations in a transaction by default.
    for migration in db/migrations/*.sql; do
      options=(--stdin-filepath "$migration")
      if ! grep -q '^-- +goose NO TRANSACTION' "$migration"; then
        options+=(--assume-in-transaction)
      fi
      sed '/^-- +goose Down/,$d' "$migration" | squawk "${options[@]}"
    done
    profile=$(mktemp)
    trap 'rm "$profile"' EXIT
    bash scripts/with-postgres.sh go test -mod=readonly -race -count=1 -coverpkg=./... -coverprofile="$profile" ./...
    go tool cover -func="$profile" | awk '
      /^total:/ {print; coverage = $3 + 0}
      END {if (coverage < 80) {print "Go statement coverage must reach 80%"; exit 1}}'
    oxlint --deny-warnings ops/production/probe.mjs web/landing/javascript web/apidocs web/mcpdocs web/dashboard/src web/dashboard/tests web/vite.config.ts sdk/src sdk/tests
    web/node_modules/.bin/prettier --check --no-semi --single-quote --print-width 105 \
      'web/landing/**/*.{html,css,js}' 'web/apidocs/*.{html,css,js}' 'web/mcpdocs/*.{html,css,ts,vue}' 'web/login/*.{html,css}' 'web/dashboard/src/*.{ts,vue,css}' 'web/dashboard/tests/*.{ts,mjs}' sdk/src sdk/tests web/vite.config.ts ops/production/probe.mjs
    npm --prefix web test
    npm --prefix web run test:browser
    ;;
  security)
    govulncheck ./...
    osv-scanner scan source -L web/package-lock.json -L sdk/package-lock.json
    ;;
  *) echo "Usage: $0 check|security" >&2; exit 2 ;;
esac
