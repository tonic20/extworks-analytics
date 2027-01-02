# Architecture review

The service uses one Go binary, one PostgreSQL database and one River worker. The review covered ingestion, authentication, browser transport, report calculations, migrations, the Vue build, operational scripts and CI. It did not include a production traffic benchmark or an external security audit.

## Design decisions

| Finding | Decision | Verification |
|---|---|---|
| The collector, funnel logic and dashboard maintained separate event definitions. JavaScript callers could submit unexpected properties before server validation. | Manage [project settings](../contracts/catalog.go) in PostgreSQL at runtime. Reject unapproved values in the SDK and validate again on the server. | SDK tests reject free text before storage. Go checks the wire envelope and project isolation. |
| A successful HTTP status without a valid receipt could clear a retry. | Require acknowledged inserted and duplicate counts to cover the batch. Keep original IDs on retry. | Missing receipt and lost response tests, including browser requests to real PostgreSQL. |
| The public page lived with documentation and the server selected live mode by rewriting HTML bytes. | Separate landing resources and Vue builds. Compile live mode by default and generate the offline demo separately. | Chromium checks both modes and ensures failed live requests never render sample data. |
| The ingestion package owned application migrations and startup tested only a subset of tables. | Use Goose's provider and PostgreSQL session lock, then River's own migrations. Validate both schemas before serving. | A disposable schema starts empty, migrates twice and reports all application files and the River count. |
| The HTTP layer executed report SQL. Fixed minute windows allowed a double burst at rollover. | Move report reads to the report package, use pgx row mapping and limit ingestion and owner logins independently. | HTTP tests exercise quotas, authentication and cross-origin rejection. No per-IP counter is retained. |

## Performance and simplification

- [Report reads](../internal/reports/query.go) own the cache and UTC cutoff. Go's `singleflight` shares a calculation across simultaneous requests for the same project and filters. An immutable snapshot replaces the lock previously held through database reads. Events can use the Overview aggregate while reading anonymous counts separately. Keep journeys uncached because they contain individual timelines.
- pgx `ForEachRow` manages row lifetimes for event scans and streams historical activity into daily membership sets. A retained activation can predate the first day of a chart. The rolling count only evicts days added during the scan. The [regression test](../internal/reports/retention_test.go) covers a returning installation on a seven-day chart.
- The worker selects the earliest daily goal before opening the write transaction and uses pgx `CopyFromSlice` for bulk inserts. Keep the existing uniqueness constraints and ordered event index. The [performance test](quality.md#local-performance-test) exercises both new writes and duplicate batches.
- Vue loads [the chart component](../web/dashboard/src/chart.ts) on demand. The production dashboard initially references 161 kB of uncompressed JavaScript, down from 690 kB. Opening a chart downloads the remaining modules. The browser test checks chart rendering and a direct reload of project management without ECharts or its renderer.
- The collector needs strict JSON field checks, batch validation and idempotent writes across multiple tables. Keep those checks explicit. The SDK queue must preserve event IDs across retries and stop on permission changes. A generic HTTP retry library would still need both rules.

## Boundaries and remaining risks

- Echo routes collection and the admin UI separately. Host dispatch and static assets use the standard HTTP mux. SCS and pgxstore handle owner sessions. Echo handles admin CSRF checks and limits HTTP requests separately for login, public keys and server keys. The per-project event quota counts each event in a batch using `rate.Limiter.AllowN`.
- Keep pgx, Goose and River. A separate ORM, queue server and scheduler would add operational dependencies without removing the need for explicit SQL, deduplication or late-event handling.
- The [report query](../internal/reports/query.go) reconstructs up to 90 days of attempts in memory. The worker also revisits the raw period hourly. The largest remaining cost is the full scan for a cold report or a journey page. Track peak memory, event growth and query latency as volume grows. If full scans become too slow, materialize completed attempts by project and day and rebuild the recent window for delayed events. Monitor the [cleanup backlog](production.md#deployment) separately.
- A browser origin is not proof of authenticity. Treat public counts as untrusted observations. Keep private producer secrets server-side. Inspect proxy log fields and retention separately from application storage before enabling real telemetry.
- The SDK uses a single writer per queue. Multi-tab sites must coordinate a shared store or supply tab-local storage. Browser tests use Playwright engines and a browser storage adapter. Verify actual extension background suspension, private tab messages, permissions and upgrades in each store build.
- The dashboard still has a large application component. Split individual reports as their controls diverge. Keep the route as the filter source and retain ECharts and Vue Router. A new global state library is unnecessary for the current number of shared filters.
