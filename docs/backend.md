# Local event collector

The Go binary embeds the dashboard, public site and application SQL. Use a dedicated database and synthetic data for development.

## Start the service

Use Go 1.26 or later. The [project toolchain](quality.md) pins Go 1.27.5. Use PostgreSQL 19 for development and CI. Keep the chosen major version on its [current minor release](https://www.postgresql.org/support/versioning/).

The local role needs permission to create the development database and schema objects. Set `DATABASE_URL` using your local connection settings. The example uses a local Unix socket with no password.

```sh
npm ci --prefix web
npm --prefix web run build
createdb extworks_analytics_dev
export DATABASE_URL='postgres:///extworks_analytics_dev?host=/tmp&sslmode=disable'
go build -o analytics ./cmd/analytics
./analytics migrate
./analytics status
./analytics serve
```

With mise and no shell activation, use `mise exec -- go build -o analytics ./cmd/analytics` for the build. Run migrations once before serving a new revision. Repeating the migration command is safe. The server binds to 127.0.0.1 and defaults to port 8080. Set `PORT` to change the port. Use Ctrl+C to drain requests and stop.

## API reference

Select **API docs** on the home page or in the dashboard sidebar to open Swagger UI at `/api-docs`. Use **Download OpenAPI YAML** to save the [OpenAPI 3.1 specification](../internal/admin/openapi.yaml) from `/openapi.yaml`. Both routes are public. The viewer runs locally in the browser with request execution and external validation disabled. Owner requests still require a session.

The dashboard and external clients use the same versioned API. On loopback, both use the same origin. On separate hosts, choose the host by credential. See the [MCP guide](mcp.md) for agent tools.

| Request | Site host with owner session | Collector host with Bearer key |
| --- | --- | --- |
| `POST /v1/events` | Unavailable | Public or server write key |
| `GET /v1/reports/{report}` | All reports | Aggregate reports for the key's project |
| `GET /v1/reports/journeys` | Individual attempts | Unavailable |
| `/v1/projects` and `/v1/agents` | Owner only | Unavailable |

Use one credential per request. Backend report keys cannot write events or change settings.
The collector rejects browser origins for reports. A report key grants access to all
aggregate reports of the selected project, including CSV. Check existing recipients
when upgrading from an activity-only report key.

Create projects with `POST /v1/projects`. Read the current `revision` from
`GET /v1/projects` and send it with the fields to change in `PATCH /v1/projects/{id}`.
Omitted fields keep their values. Supplied maps and lists replace the entire field.
Use `POST /v1/projects/{id}/keys/{action}` with the current revision for key changes.
Each successful write returns the next revision. On HTTP 409, reload the project
and review the intervening changes before retrying.

## Owner access and reports

Set `OWNER_TOKEN` to a private, randomly generated key of at least 32 characters before starting the process. Generate it once with `openssl rand -hex 32` and store it outside the checkout. Login is disabled if the key is missing or too short. Visit `/admin/login` on the same origin. Each browser gets a separate 180-day session that survives restarts and deployments. SCS uses pgxstore to persist the hashed session token, the owner key fingerprint and the expiry in PostgreSQL. Signing in again from the same browser replaces its token. Keep `OWNER_TOKEN` stable across releases. Submit `POST /admin/logout` to revoke the current session, or rotate the owner key to invalidate all sessions. Clear `owner_sessions` after restoring an older backup to prevent previously revoked sessions from returning.

Echo limits owner logins to a burst of 10 attempts and restores one attempt every six seconds per server process. Echo CSRF checks Fetch Metadata on admin requests. Clients without Fetch Metadata must first GET the login page, keep its cookies and submit the hidden `csrf` field. Use the dashboard's `csrf-token` meta value as `X-CSRF-Token` for JSON writes and as `csrf` for logout.

Authenticated clients can read `GET /v1/reports/{report}?project=sample-board&days=30`. Aggregate reports are `overview`, `events`, `funnels`, `retention`, `versions`, `activity` and `daily.csv`. The owner can also read `journeys`. By default the API returns 7, 30 or 90 complete UTC days. Set `includeToday=1` to end the range on the current UTC date or combine it with `days=1` for today alone. Live ranges omit prior-period comparisons. For projects with `allTime` enabled, `days=all&includeToday=1` includes every start since collection began. Numeric periods still select by start date. Use `channel`, `browser`, `version` and `input` for dimensions. Journey details also support `status`, `stage`, `day` (zero is the last selected day), `event`, `reason`, `choice`, `flow` and a zero-based `offset` for pages of 12.

The report reader shares one aggregate for up to 30 seconds within a UTC day. The cache key includes the project ID, settings revision, reporting period and dimension filters. Concurrent requests for the same aggregate share a single calculation. Journey details always read current rows. The Events panel fetches anonymous counts separately when building a response.

Live reports show committed events dated today even if a client clock is slightly ahead. Ingestion allows up to five minutes of clock skew. Attempts are grouped by their starting UTC date.

The dashboard requests live JSON reports by default. It checks every five seconds while visible and sends the previous `ETag` in `If-None-Match`. An unchanged request returns HTTP 304 after session and project validation, skipping all report queries. Each committed batch with new events advances the project version in the serving process. A 30-second fallback covers pending timeouts, worker updates and writes to another process. The hourly River job maintains historical activity. Live reads combine it with recent raw attempts, including at least two prior days for late arrivals.

## Account activity and MCP calls

Backends can attach an optional `activity` object to one event per action
in a server-key batch on the web or event channel without a browser ID.
Use a project-specific random UUIDv4 per account. Keep it separate from
credentials and browser IDs. Disclose account linkage before collecting it.

- Use `{"source":"web","account_id":"a6222215-28ff-4f4e-9dc1-a6395e531ee5"}` on a successful member action.
- For a signed-in MCP tool call, use `mcp` and supply the same account UUID only on success.
- Use `{"source":"guest"}` on an anonymous MCP tool call. Count each call once, including failures.

The marker is processed on the first insert of its event, using the event's
UTC date. Retries must keep the original event ID. The collector stores daily
account membership by source separately from event records, plus daily call
totals. The hourly worker retains 90 UTC dates including today independently
of raw event pruning. Browser retention and funnel conversion are unchanged.

In the project key settings, issue a **Report key**. Store this
secret on the consuming server. Send it as a Bearer token without Origin to
`GET /v1/reports/activity?project=sample-board&days=30&includeToday=1` on the collector host.
Rotation and revocation take effect on the next request. Activity accepts
only project, days and includeToday. Its 90-day history includes the current
UTC date. It returns an empty days array until the first retained observation.
Each daily row contains the date, active accounts on the web and through MCP,
their distinct union (`combined`), and `signed_in` and `anonymous` call totals.

## Send a synthetic request

On the **Projects** page, create an enabled extension project with funnel steps `started` and `completed`. Export its public write key as `PUBLIC_KEY`. Run this block in another terminal. It requires curl, date and uuidgen. Each execution creates new event and flow IDs. The two requests inside the loop deliberately reuse the same payload.

```sh
base="http://127.0.0.1:${PORT:-8080}"
curl -fsS "$base/healthz"
curl -fsS "$base/readyz"
body=$(cat <<JSON
{
  "channel": "extension",
  "browser": "firefox",
  "version": "1.3.0",
  "installation_id": "be865ab6-0994-4fd7-8e99-66ed62c50cb8",
  "events": [{
    "event_id": "$(uuidgen | tr A-F a-f)",
    "flow_id": "$(uuidgen | tr A-F a-f)",
    "seq": 1,
    "occurred_at": "$(date -u +%Y-%m-%dT%H:%M:%SZ)",
    "name": "started"
  }]
}
JSON
)
for attempt in 1 2; do
  curl -fsS -H "Authorization: Bearer $PUBLIC_KEY" -H 'Content-Type: application/json' \
    --data-binary "$body" "$base/v1/events"
done
```

The first response reports one insert and zero duplicates. The second reports zero inserts and one duplicate. Check the stored counts in a shell with the same database configuration.

```sh
psql "$DATABASE_URL" -c 'SELECT project, name, count(*) FROM events GROUP BY project, name'
```

## Wire contract

- `GET /healthz` checks the HTTP process. `GET /readyz` checks access to the expected tables. A failed readiness check returns 503.
- `POST /v1/events` accepts one JSON object, up to 64 KiB and 1–50 events. Send uncompressed JSON. The HTTP handler ignores query parameters.
- Send one `Authorization: Bearer <key>` header. The collector identifies the project by the key. Keep the SDK option `key` and all project identifiers out of the JSON batch. Older clients without an Authorization header can still supply a public write key in `project`. Requests with both fields are rejected. Public keys (`pk_…`) and server keys (`sk_…`) have separate request and event quotas.
- With a public key, supply an allowed `Origin` for the web channel. Any supplied origin must match the project. With a server key, omit `Origin`. Only a server key can submit events marked `serverOnly`. These events cannot include an installation ID or use the extension channel.
- Browsers are `chrome`, `firefox`, `edge`, `safari` and `other`. Send lower-case UUIDv4 identifiers. For extensions, supply a version with two to four numeric parts of up to five digits. Send an installation ID by default. To measure only the steps within an individual attempt, send `"unlinked": true` and omit the installation ID on every batch of that extension flow. These attempts appear in funnels and version reports and are excluded from retention. Web requests omit version. For web requests, supply `installation_id` only for projects with web retention enabled.
- Use positive sequence numbers unique within a flow. Send RFC 3339 timestamps within the 24-hour retry window with five minutes of clock tolerance. Delivery order is independent of sequence order. Preserve the original IDs, timestamps and dimensions on retries.
- Register allowed events, ordered steps and optional property values in [Manage projects](sdk.md). Unknown fields and unregistered values fail the whole batch.
- The service stores dimensions on the first arrival for each flow and rejects later mismatches. Reconstruct attempts using the actual start event and its timestamp. A flow row alone does not count as an attempt.

| HTTP status | Meaning | Client action |
|---|---|---|
| 200 | Committed. The response includes inserted and duplicate counts. | Remove the acknowledged events from the buffer. |
| 400 | Invalid JSON or contract | Correct the producer. Do not retry unchanged. |
| 401 | Missing, invalid or revoked key | Check the bearer header and update the key. |
| 403 | Disabled project, forbidden origin or event restricted to the server | Check project settings and which key the producer uses. |
| 409 | Changed flow dimensions, reused sequence or changed event under the same ID | Inspect producer ID handling. The batch rolled back. |
| 413 / 415 | Payload too large or unsupported representation | Split the batch or send plain JSON. |
| 429 | Rate limit reached | Retry with backoff and respect `Retry-After` when present. |
| 503 or lost response | Storage unavailable or outcome unknown | Retry the same payload with backoff while consent and the retry window remain valid. |

## Verify locally

Run `mise run test` with Docker for an isolated PostgreSQL 19 instance and Go tests with the race detector. To run directly against a dedicated local test database, use the following commands.

```sh
npm --prefix web run build
go vet ./...
go test ./...
createdb extworks_analytics_test
export TEST_DATABASE_URL='postgres:///extworks_analytics_test?host=/tmp&sslmode=disable'
go test -race -count=1 ./...
```

Database tests skip when `TEST_DATABASE_URL` is absent. Each creates and drops its own schema in the test database. Use a disposable database with schema creation privileges. Keep test credentials out of version control.

## Multiple funnels

Add funnels in project settings or supply a `funnels` array. Each entry has a local
`id`, a display `name` and ordered `steps` drawn from the project's events. Optional
fields are `error`, `stop`, `dimension`, `featureEvents`, `errorReasons` and `allTime`.
The same event can advance multiple funnels in one flow. The primary goal drives retention.

Send events once with the project key. Set `serverOnly: true` in an event rule to
require a server key and exclude installation IDs. Additional all-time funnels
require server-only web events. Keep their steps and features registered to preserve
them during cleanup. The primary funnel must be time-limited when adding other funnels.

The dashboard shows every funnel together. Report responses include a `funnels` array
with the additional funnel totals, stages and losses. Use `&funnel=welcome` for the
details of the funnel with ID `welcome`.

## Migration lifecycle

[db/migrations](../db/migrations) owns all schema changes. The embedded Goose provider applies numbered SQL in order under a PostgreSQL session lock. Versions 001, 002 and 003 create the event model, daily activity and standalone events. Version 004 optimizes report queries, 005 adds runtime project settings and web IDs, and 006 introduces owner sessions. Migration 007 replaces the owner session table for SCS. This signs out existing browsers once. Stop the old application before migrating because the session schemas are incompatible. River then runs its own versioned migrations through `rivermigrate`. Repeating `analytics migrate` is safe.

Run `analytics status` to list each application file and the River version count. It returns a nonzero exit code when migrations are pending. The server checks both before starting the worker. Add a new numbered `.sql` file with Goose Up and Down sections for the next change. Keep applied files immutable. Test on a disposable database, back up before deploying and use the [recovery runbook](production.md) for rollback.

## Maintenance

The migration command applies Goose and River migrations. Serving starts a single maintenance worker with an immediate catch-up job and an hourly refresh. The worker rebuilds up to 90 days of attempts and keeps 119 days of installation activity. Earlier activation dates remain available while the installation is active. The next observed goal after 119 days of inactivity can start a new cohort.

Raw cleanup defaults to off. Set `PRUNE_EVENTS=true` to remove up to 5,000 expired linked events, 5,000 expired anonymous events and 5,000 unused flow records per run after a successful refresh. Scheduled cleanup leaves flow events in `allTime` projects intact. Monitor backlog before increasing traffic. The worker does not recover activity that was never collected. Use synthetic data until disclosures and consent are ready.

## Public entry point

Open [the landing page](http://127.0.0.1:8080/) locally. With no host settings the service combines both surfaces on loopback. For deployment, set both `SITE_HOST=analytics.example.org` and `API_HOST=api.example.org` to distinct lowercase hostnames without schemes or paths. The proxy must preserve the Host header. The site serves public synthetic screenshots and the single-owner dashboard. The collector has no admin routes. Health probes use the API host.
