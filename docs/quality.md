# Quality checks

The [Dev Quality Gates catalog](https://github.com/mokevnin/dev-quality-gates) informed this selection. The project keeps its existing TypeScript checks, Prettier configuration and browser suite. The [workflow](../.github/workflows/quality.yml) uses read-only repository permissions. CI runs on GitHub-hosted Ubuntu.

## Install

Review [mise.toml](../mise.toml), then run `mise trust`, `mise install` and `mise run setup` from the repository root. Start Docker before running the database checks. The lockfile targets Linux x64 and macOS arm64. CI installs with `--locked`. If parent directories supply other tools, limit a strict local installation to the project.

```sh
mise ls --project --no-header | awk '{print $1}' | xargs mise install --locked
```

Update version pins in `mise.toml`, regenerate both targets with `mise lock -p linux-x64,macos-arm64` and review the lockfile diff. Keep the hk version in [hk.pkl](../hk.pkl) synchronized. Refresh the PostgreSQL 19 image tag in [the test harness](../scripts/with-postgres.sh) as new minor versions ship.

## Run

| Command | Scope |
|---|---|
| `mise run setup` | Install npm dependencies from both lockfiles, Chromium, Firefox, WebKit and the local hk pre-commit hook |
| `mise run check` | Check code, migrations, docs and workflows. Run Go tests on PostgreSQL 19 with race detection and at least 80% total statement coverage. Type-check and build the dashboard and SDK, run unit tests and open the result in Chromium |
| `mise run test` | Run Go tests with an isolated PostgreSQL 19 container |
| `mise run secrets` | Scan Git history with Betterleaks, redact results and disable live validation |
| `mise run security` | Check reachable Go vulnerabilities with govulncheck and the npm lockfiles with OSV-Scanner. Requires network access |

The hook runs staged secret detection, Go formatting, ShellCheck and Oxlint. CI runs history scanning, the full check and dependency scans on pull requests, pushes to main, weekly and on manual dispatch. The workflow can fail a build. Enforcing a merge restriction requires a separate GitHub repository rule.

Run `mise run setup` before standalone Go commands in a new checkout. The Go embed directive requires Vite output in `web/dist`. CI and release builds regenerate it from source.

## What fails the build

- Go module drift, failed module verification, vet and golangci-lint findings, including unformatted files. The [import rules](../.go-arch-lint.yml) allow Echo in ingestion and admin, restrict SCS to admin and keep Goose in the migration package. The command configures the PostgreSQL pool.
- Squawk findings in forward Goose migrations. The current migrations share a transaction per file. Update the checker when adding non-transactional migrations. The flow sequence uses a bounded 32-bit counter that restarts on every attempt. Its exception applies to that column alone.
- ShellCheck, Arbitre, spelling or Markdown errors. Long Markdown lines are allowed for prose and tables.
- Oxlint warnings, Prettier differences, TypeScript errors, failed tests or an unsuccessful build. The browser test checks for external network requests in the offline demo.
- Failed PostgreSQL startup or insufficient Go coverage. The harness clears inherited database URLs. Local and GitHub-hosted runs require Docker and use a temporary port on loopback. Direct `go test` without `TEST_DATABASE_URL` skips database cases.

Keep checks scoped to maintained source. Avoid global suppressions for individual findings. Give any local exception a reason and a narrow scope.

## Local performance test

Run this opt-in workload separately from CI. It uses a fresh PostgreSQL 19 container and a loopback HTTP server. Never point it at a shared database.

```sh
GOMEMLIMIT=384MiB GOMAXPROCS=2 ANALYTICS_BENCH=1 bash scripts/with-postgres.sh go test -timeout 8m -v -count=1 -run '^TestPerformance$' ./cmd/analytics
```

The fixture contains 162,000 linked events in 54,000 successful attempts over 90 UTC days, 8,000 installation IDs and 27,000 anonymous events. The test verifies report totals and write acknowledgements. It measures two activity refreshes, 20 uncached and 20 cached reads per range after warmup, and 800 single-event requests from eight writers. Set `ANALYTICS_MIXED=1` for 8,000 writes to a second project alongside reports and another refresh. Only the loopback collector has raised limits. Both runs also check health, readiness, landing assets, owner sessions, project listing, key rotation, CORS preflights and 50-event batches with retries.

### Reference run

These local HTTP p95 measurements compare the same harness on the previous Go implementation and the revised service. PostgreSQL 19 used temporary Docker storage. Go used two logical processors and a 384 MiB soft memory limit. The results include reading the response body and exclude public network latency, proxy TLS, third-party favicons and browser rendering. Small sample sizes make the tail sensitive to background load.

| Operation | Before | After |
| --- | ---: | ---: |
| Overview, 7 days, cache miss | 110 ms | 84 ms |
| Overview, 30 days, cache miss | 233 ms | 224 ms |
| Overview, 90 days, cache miss | 385 ms | 294 ms |
| Overview, 90 days, cache hit | 1.11 ms | 0.96 ms |
| Events after Overview, 90 days | 274 ms | 7.85 ms |
| Retention after Overview | 1.02 ms | 0.84 ms |
| Versions after Overview | 0.91 ms | 0.92 ms |
| Funnels after Overview | 0.91 ms | 0.90 ms |
| Daily CSV after Overview | 0.81 ms | 0.83 ms |
| Journeys, 90 days | 283 ms | 276 ms |
| Journey details, 90 days | 374 ms | 292 ms |
| Single-event POST, eight writers | 5.22 ms | 4.27 ms |

The dashboard shares one aggregate per process for up to 30 seconds within the same UTC day. Live reports also invalidate it after ingestion for the selected project. The performance test measures live refreshes and conditional requests separately. Journey requests always reconstruct attempts. Events reuses the aggregate and reads anonymous counts separately. The two activity refreshes took 526 and 520 ms after the changes. Single-event ingestion reached 2,495 requests per second locally. These measurements do not establish production capacity.

### Agent workload

Run the mixed benchmark once with MCP off and once with additional MCP overview queries. Both runs use temporary owner credentials and a synthetic database. The harness reports ingestion latency, the heap in use after the workload and cumulative connection pool waits. Repeat runs before drawing performance conclusions.

```sh
for enabled in 0 1; do
  GOMEMLIMIT=384MiB GOMAXPROCS=2 ANALYTICS_BENCH=1 ANALYTICS_MIXED=1 ANALYTICS_MCP="$enabled" \
    mise exec -- bash scripts/with-postgres.sh go test -timeout 8m -v -count=1 -run '^TestPerformance$' ./cmd/analytics
done
```

### Concurrent workload

Eight writers completed 8,000 acknowledged requests at 2,225 requests per second, with p50 of 3.08 ms and p95 of 6.12 ms. A concurrent reader checked the totals while the worker refreshed activity. The 90-day Overview, Events and Journeys requests took 414, 10 and 382 ms respectively. These are individual timings. Across the two runs, the separate 20-read Journeys test varied from 276 to 485 ms at p95.

After the mixed run, 100 batches of 50 new events per channel took 5.81 ms for extensions, 6.87 ms for websites and 3.66 ms for server-side anonymous events at p95. Each channel also replayed one batch 100 times and verified all 50 events were duplicates on every retry.

### Storage

An earlier compression experiment measured an average row width of 126 bytes including 11 bytes of properties. Copying the fixture with LZ4 on `props` left both heaps at 22,102,016 bytes and compressed zero values. Removing the unused `flows_installation` index saved about 4.2 MiB. Keep the primary and sequence keys for deduplication and ordered reads, and the time index for date ranges and the collection start.
