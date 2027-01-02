# MCP integration for Extworks Analytics

The Go service exposes an optional Streamable HTTP endpoint at `/mcp` on the dashboard host. It is disabled by default. One owner can give different agents different access to the same installation.

| Owner request | Agent workflow | Expected result |
|---|---|---|
| Find where conversion fell after a release | `list_projects` → `get_report` for versions and funnels → `list_journeys` | Rates with denominators, the largest loss and example timelines |
| Count daily active accounts and MCP tool calls | `get_report` with `kind: "activity"` | Unique accounts across web and MCP, signed-in calls and anonymous calls |
| Investigate events missing from a funnel | `get_project` → `query_data` for events and flows | Even events with no start, plus delivery and sequence information where collected |
| Rename a step or add a funnel | `get_project` → `preview_project` → `update_project` | An explicit diff, impact on historical reports and a new revision |
| Connect a new product | `preview_project` → `create_project` → `get_sdk_config` → `get_report` | Validated project, client configuration and a way to verify first traffic |

Full analytics access includes individual records in the listed datasets and dashboard reports for authorized projects. Account activity is available only as daily totals. The owner can grant access to all projects. Agents can neither execute arbitrary SQL nor edit observations, run maintenance, manage credentials for other agents or delete projects. MCP sends no events. Product instrumentation still follows the [attempt rules](product-analytics.md#when-an-attempt-starts).

## Browse the tool catalog

Select **MCP docs** on the home page or in the dashboard sidebar. The public reference at `/mcp-docs` supports search by tool and scope. Expand **Connect a client** for Codex and Claude Code examples. Signed-in owners see setup instructions for their server when MCP is enabled. The catalog remains available when agent access is off.

**Download JSON** saves `/mcp.json`. This is an Extworks export with server metadata and the full `tools/list` definitions, enriched with scope requirements and synthetic examples. Each example contains the call arguments and an excerpt of the result's `data` field. The output schema describes the shared `structuredContent` envelope. Individual agents discover only the tools their grant allows.

The [catalog generator](../internal/mcpserver/catalog.go) uses the Go SDK to discover the registered tools in memory on first use. It requires no agent credentials, reads no project data and executes no tools. The process caches the result. When adding a tool, include an example in the generator. Tests check the example arguments against the generated schemas and compare the published definitions with full-access discovery.

## Architecture and component choices

Keep both HTTP surfaces thin. Share the application logic and PostgreSQL pool with the dashboard. This keeps report definitions, key generation, validation and concurrency checks consistent. A separate service would need another authenticated API or duplicate those rules.

```text
SITE_HOST  /admin/* and /v1/* → SCS + CSRF ──┐
           /mcp     → bearer + MCP Go SDK ───┴→ project service + report reader → PostgreSQL
                                       └────→ authorized dataset queries ─────→ PostgreSQL
API_HOST   /v1/events → collector → commit → shared reader invalidation
           /v1/reports/* → project report key → aggregate reports
```

| Component | Recommendation and trade-off |
|---|---|
| MCP runtime | Start with [official Go SDK v1.9.1](https://github.com/modelcontextprotocol/go-sdk/releases/tag/v1.9.1). Go is a [Tier 1 SDK](https://modelcontextprotocol.io/docs/sdk). Its [typed tools and HTTP handler](https://pkg.go.dev/github.com/modelcontextprotocol/go-sdk@v1.9.1/mcp) fit the existing mux. Review newer patches and run dependency scans when pinning. |
| Alternatives | [mark3labs/mcp-go](https://github.com/mark3labs/mcp-go) is a viable Go alternative with its own handler API. Prefer the official SDK for its documented [protocol matrix](https://github.com/modelcontextprotocol/go-sdk#version-compatibility) and integrated auth helpers. A [TypeScript SDK](https://github.com/modelcontextprotocol/typescript-sdk) sidecar would suit a separate API consumer but adds a runtime and an internal network boundary here. |
| Schemas | Use generic `mcp.AddTool` with dedicated input and result structs. The SDK uses [jsonschema-go](https://github.com/google/jsonschema-go) for inference and validation. Specify enums, bounds and operation variants explicitly. Keep cross-field rules in Go. Test the emitted schemas. |
| Persistence | Keep pgx, Goose, River and `x/time/rate`. Add parameterized query templates and small tables for access, changes and audit. No ORM, agent-facing database role or separate queue is necessary. |
| Authorization | Use [SDK auth](https://pkg.go.dev/github.com/modelcontextprotocol/go-sdk@v1.9.1/auth) with an application `TokenVerifier`. Start with scoped owner-issued tokens for trusted clients. For OAuth deployments use a separate issuer and [jwx/v3](https://pkg.go.dev/github.com/lestrrat-go/jwx/v3/jwt) with a [cached issuer key set](https://pkg.go.dev/github.com/lestrrat-go/jwx/v3/jwk). |
| Verification | Go SDK client, `httptest` and the existing [PostgreSQL 19 harness](quality.md) in CI. Use [MCP Inspector](https://modelcontextprotocol.io/docs/tools/inspector) against synthetic data to inspect schemas and test an independent client. |

The [HTTP tests](../internal/mcpserver/http_test.go) cover discovery, authorization, projections and writes on an isolated database. [OAuth tests](../internal/mcpserver/oauth_test.go) use a synthetic issuer. The [live browser test](../web/dashboard/tests/live.mjs) issues a grant, stages a change through MCP, approves it in the dashboard and checks revocation.

### Code boundaries

1. Mount an optional handler on the site mux in [hosts.go](../cmd/analytics/hosts.go). Keep the [collector allowlist](../ops/production/Caddyfile) unchanged. Wire dependencies in [main.go](../cmd/analytics/main.go). Share a pointer to the same `reports.Reader` used for ingestion notifications. Never copy a live reader.
2. Extract project commands from [admin/projects.go](../internal/admin/projects.go) into `internal/projects` with a transaction-aware store. The admin adapter retains its existing wire format. Both paths use [contracts.Settings.Validate](../contracts/catalog.go), the same key operations and the same revision checks.
3. Move period, project and funnel resolution from [admin/admin.go](../internal/admin/admin.go) into a typed entry point in `internal/reports`. Keep HTTP parsing, ETags and CSV response headers in admin. Convert the shared [report](../internal/reports/summary.go) to small, named results in MCP.
4. Add `internal/datasets` for read-only analytical SQL, `internal/access` for grants, change records and audit, and `internal/mcpserver` for protocol and policy enforcement. The command wires them together. Keep SDK imports in the adapter and reflect these boundaries in [go-arch-lint](../.go-arch-lint.yml). Neither adapter should invoke the other's routes.

## Connecting an agent

Run migrations first. For [local development](../README.md#run-locally), keep the existing `DATABASE_URL` and `OWNER_TOKEN` and start the rebuilt binary in token mode.

```sh
./analytics migrate
MCP_AUTH=token MCP_URL=http://127.0.0.1:8080/mcp ./analytics serve
```

1. Log in at the site host and open **Manage projects → Agent access**. This link is hidden when MCP is disabled. Choose a name, expiry and project list. For a new installation with no projects, explicitly choose all projects and project creation.
2. Select the [minimum scopes](#tool-contract). Include project read for updates, key operations and SDK access. Use data read plus identifiers read only if individual profile linkage is intended.
3. Choose **Grant access**. In token mode, keep the one-time token in the client's secret environment. In OAuth mode, enter the issuer's subject and client ID and sign in through the client. A grant can be revoked here at any time. To change scopes, revoke and issue a new grant.
4. Ask the agent to list projects and read the overview. For sensitive proposals, follow the returned review path or refresh **Agent access**, verify the grant, revision, diff and impact, then approve or reject. After approval, ask the agent to apply the same change ID. Server key rotation completes directly in the dashboard.

| Environment variable | Behavior |
|---|---|
| `MCP_AUTH` | `off` (default), `token` or `oauth`. Enabled modes require an owner key of at least 32 characters. |
| `MCP_URL` | Exact public URL, including `/mcp`. Use `https://analytics.example.org/mcp` with `SITE_HOST=analytics.example.org`. Only local mode accepts a loopback URL with plain HTTP. |
| `MCP_ORIGINS` | Optional comma-separated exact origins without spaces or trailing slashes. The default rejects all supplied Origin headers. Native clients can omit Origin. This setting does not enable cross-origin browser CORS. |
| `MCP_ISSUER` | Required in OAuth mode. Exact issuer URL matching the access token. |
| `MCP_JWKS_URL` | Required in OAuth mode. Trusted issuer key set URL. Load on startup and refresh every five minutes. Publish new keys ahead of the switch. |

Preserve Host, Authorization and MCP headers through the proxy. The collector host never serves MCP. Cookies cannot authenticate MCP calls. Disabled endpoints return 404. Restart the process after changing environment settings. Process restarts invalidate pagination cursors.

Use [Streamable HTTP](https://modelcontextprotocol.io/specification/2026-07-28/basic/transports/streamable-http) with `Stateless`, `JSONResponse` and `PropagateRequestCancellation` enabled. Serve POST, return 405 for authenticated GET and DELETE, and set `Cache-Control: no-store`. Use the SDK for JSON-RPC, version handling and validation of mirrored headers. Target 2026-07-28 with `server/discover` and test 2025-11-25 clients with `initialize`. Set server capabilities explicitly to tools only, with list change notifications disabled. All workflows must work without prompts, resources, interactive callbacks or a long-lived stream.

### Owner-issued token mode

The **Agent access** screen uses the existing session and CSRF protections. The service issues one random 256-bit bearer credential per grant. Display it once, store a digest and a non-secret lookup ID, compare in constant time and require an expiry. Default to 30 days, one selected project and only `projects:read` and `reports:read`. Show the last use, permissions, expiry and revoke action. Recheck the grant on every request. Invalidate grants on owner key rotation and disable them after backup restoration until reissued. A project write key, server secret, owner login key or browser session never authenticates an agent.

For a trusted client that accepts a preconfigured bearer token, keep the value in its secret environment. The following Codex setup uses the flags exposed by `codex mcp add --help` and requires no token in the command line.

```sh
codex mcp add extworks --url https://analytics.example.org/mcp \
  --bearer-token-env-var EXTWORKS_MCP_TOKEN
```

Replace the URL with the configured `MCP_URL` and make `EXTWORKS_MCP_TOKEN` available to the process running Codex. This private mode has no interactive OAuth discovery. Use OAuth mode for clients that require it.

### OAuth mode

Extworks accepts compact RS256 access tokens with a `kid` in the configured JWKS and `typ: at+jwt`. Configure `iss`, `sub`, `client_id`, `exp`, a space-separated `scope` and an audience containing the canonical MCP URL. Provider defaults such as generic `JWT` tokens or an `azp` claim alone do not satisfy this profile. Use HTTPS for the issuer and key set outside loopback tests.

Extworks implements the [MCP authorization flow](https://modelcontextprotocol.io/specification/2026-07-28/basic/authorization) as a resource server. Publish `/.well-known/oauth-protected-resource/mcp` on the site host using `auth.ProtectedResourceMetadataHandler`. Advertise the exact resource URL including `/mcp`, a configured issuer and supported scopes. Send a 401 Bearer challenge with `resource_metadata` for absent or invalid credentials. Return 403 with `insufficient_scope` and required scopes for insufficient OAuth permissions.

- Use authorization code with PKCE S256, explicit resource indicators and exact redirect URIs. Prefer pre-registration for known clients. Test Client ID Metadata Documents for clients without fixed registration. Avoid requiring dynamic registration.
- For managed deployments, test [Auth0 with resource parameter compatibility enabled](https://support.auth0.com/center/s/article/mcp-audience-error-with-auth0). For self-hosting, [Keycloak documents MCP setup](https://www.keycloak.org/securing-apps/mcp-authz-server) and labels resource indicators experimental. Verify the installed version, resource handling and emitted audience before selecting it. Neither provider is required for token mode.
- Validate a signed access token against the configured issuer, allowed algorithms, trusted keys, exact intended audience, token type, expiry and validity window. Reject ID tokens. Map issuer, subject and client ID to an active owner-approved local grant. Intersect token scopes with local rights. Deny unmapped identities. Never discover keys from an incoming token or forward a token downstream. Follow [MCP security requirements](https://modelcontextprotocol.io/specification/2026-07-28/basic/authorization/security-considerations).

## Tool contract

Use [MCP tools](https://modelcontextprotocol.io/specification/2026-07-28/server/tools) with strict object inputs and versioned object outputs. List only permitted tools in stable order. Enforce permissions again at dispatch, including project visibility before lookups, cache reads and pagination. A scoped grant sees the same `project_not_found` for an unknown or inaccessible ID. Require explicit all-project access for creation in v1. A fixed project list never expands implicitly.

| Tool | Required scopes | Arguments and result |
|---|---|---|
| `list_projects` | `projects:read` | Optional `enabled`, `limit`, `cursor`. Return IDs, names, collection status, channels, revision, funnel IDs and available reports. Include paused projects by default. |
| `get_project` | `projects:read` | `projectId` → full editable `settings`, `revision`, `hasPublicKey`, `hasServerKey` and supported filters. |
| `get_sdk_config` | `projects:read`, `sdk:read` | `projectId` → collector URL, revision, enabled flag and public SDK JSON. For websites, pass `{ ...config, endpoint: collectorUrl }` to `createWebAnalytics`. Only the tool input needs `projectId`. The SDK uses `config.key` for authentication. Match the [dashboard snippet](../web/dashboard/src/Projects.vue), excluding server-only rules. Report a revoked public key explicitly. |
| `get_report` | `reports:read` | Period, filters and report kind → selected metrics or daily CSV. |
| `list_journeys` | `journeys:read` | Period, filters and optional focus flow → timelines, matching total and related attempts. |
| `query_data` | `data:read` | One dataset and time range → rows or grouped counts. Raw installation IDs require an additional `identifiers:read` grant and explicit opt-in. |
| `preview_project` | Same as proposed command | Validate a create, update or key action. Return diff, warnings, `changeId`, expiry and approval state. Persist only the pending proposal. |
| `create_project` | `projects:create` | `changeId` → created ID, revision and key presence flags. |
| `update_project` | `projects:read`, `projects:write` | `changeId` → updated ID, revision and changed fields. Includes pause and resume. |
| `change_project_key` | `projects:read`, `keys:write` | `changeId` → key status and revision. Never return a server secret. |
| `get_change` | Same as originating command | `changeId` → caller's proposal status, expiry or committed receipt. |

Mark the first six tools and `get_change` read-only. Mark updates and key operations potentially destructive. Set `openWorldHint: false` for these internal operations. Treat annotations as client guidance. Names, labels, origins, properties and other stored values are untrusted data and cannot grant consent, trigger URL fetches or instruct the agent to call another tool.

Return the same sanitized JSON in `structuredContent` and a text block for compatibility. Successful objects contain `schemaVersion: 1`, `data`, `meta` and `warnings`. Include request ID and server UTC time in metadata. For project reads include ID and revision. For timed reads add effective filters, date bounds, freshness and applicable limits. Include `nextCursor` for paged results, null on the last page. Never serialize a whole `contracts.Project` or the unfiltered internal report.

## Analytics semantics

### Reports and journeys

Both tools require `projectId`. Default to the primary funnel, 30 complete UTC days and no filters. Accept optional `funnelId`, `days` (1, 7, 30, 90 or `"all"`), `includeToday` and `filters` with channel, browser, version and input. Require `includeToday: true` for 1 and for all-time calls. Allow `"all"` only on a selected all-time funnel. Resolve through `Settings.Funnel`. Use lowercase dimension keys on the wire and map to the reader's display casing. Reject unsupported combinations before consulting the cache.

| `get_report.kind` | Result |
|---|---|
| `overview` | Attempts, goals, errors, pending, denominator, goal and error percentages, previous period when available, trend, source mix, eligible feature reach and choices |
| `events` | Attempt counts, reach and daily series, separate event-only totals, daily series and browser/version sources |
| `funnels` | Ordered stages, counts reaching and ending at each step, losses, reasons, categories and secondary funnel summaries with their effective ranges |
| `versions` | Extension release totals, rates, daily series and available versions |
| `retention` | Browser installation DAU, WAU, MAU, frequency, daily trend, cohorts and D1/D3/D7/D14/D30 eligible and returned counts on a linked primary funnel |
| `activity` | Project-wide daily active accounts and MCP tool calls in `data.days`. Requires [server activity markers](backend.md#account-activity-and-mcp-calls). |
| `daily` | Dated history as rows or `format: "csv"` using the existing CSV writer. Other kinds accept JSON only. |

Use [the existing definitions](product-analytics.md) and [reader](../internal/reports/query.go). Express dates as UTC calendar dates, ranges as half-open intervals and percentages on a 0–100 scale. Preserve undefined rates and missing comparisons as null. A timed funnel excludes pending attempts from its rate denominator. An all-time funnel includes them. Live periods and 90-day periods have no previous comparison. Indicate the 30-second aggregate cache window separately from the response time. Never present it as a transaction snapshot.

Event-only rows have no journey or reach. They use occurrence day, while attempt series use start day. Channel or input filters exclude event-only counts. Disclose the existing top-100 source breakdown cap, which leaves totals intact. For `days=all`, the shared reader aligns both series at the earlier of the first attempt window and the first retained standalone event. Check `anonymousSince` for the date of bucket zero.

`list_journeys` additionally accepts `status` (goal, error, short, pending, unknown), one-based `stage`, `day` (0 is the last selected day, negative for earlier days), `event`, `reason`, `choice`, `flowId` and `cursor`. Map statuses to [attempt constants](../internal/reports/attempt.go). Return up to 12 rows per page in reader order, with start time, flow ID, dimensions, stage, outcome, reason and ordered steps. The focus ID selects a matching detail independently of the page. Label related journeys as same-profile context within the project and period, which may fall outside the row filters. Never return installation IDs here. Keep detail reads uncached.

```json
{
  "name": "get_report",
  "arguments": {
    "projectId": "sample-board",
    "kind": "versions",
    "days": 7,
    "includeToday": false,
    "filters": {"channel": "extension", "browser": "firefox"}
  }
}
```

### Account activity and MCP tool calls

Use the existing `reports:read` grant for the selected project. The following
call includes the current partial UTC day.

```json
{
  "name": "get_report",
  "arguments": {
    "projectId": "sample-board",
    "kind": "activity",
    "days": 7,
    "includeToday": true
  }
}
```

Each row in `structuredContent.data.days` matches the daily row from
`GET /v1/reports/activity`. For example, two accounts used both channels on
this date, so the 12 web accounts and 5 MCP accounts represent 15 distinct accounts.

```json
{"date": "2026-01-07", "web": 12, "mcp": 5, "combined": 15, "signed_in": 24, "anonymous": 3}
```

- `web`, `mcp` and `combined` count distinct active accounts per UTC day. An account can appear on multiple days. No account IDs are returned.
- `signed_in` and `anonymous` count MCP tool calls, including repeated calls and failures. Anonymous calls do not contribute to active accounts.
- Use 7, 30 (default) or 90 days. A single day requires `includeToday: true`. Omit `funnelId` and `filters`. The report supports JSON and optional pagination with `section: "days"`. All-time ranges and CSV are unavailable.
- Totals are read at request time. The service retains 90 UTC dates including today. The requested range omits dates before the first retained observation and shows zeroes for later quiet days. An empty array means no retained observations through the end of the range.
- For installation-level data, use `query_data` with `dataset: "activity"`. For browser cohorts, use `get_report` with `kind: "retention"`.

### Retained data and custom analysis

`query_data` requires `projectId`, `dataset`, `from` inclusive and `until` exclusive as RFC 3339 UTC timestamps. Allow any retained dates in windows up to 31 days. Use midnight boundaries for activity. Support optional `fields`, `filters`, `mode`, `groupBy`, `includeInstallationId`, `limit` and `cursor`. Use one project per call. Compare projects with separate calls using aligned ranges and explicit denominators.

| Dataset | Range column and stable ascending order within a project | Returned fields |
|---|---|---|
| `events` | `occurredAt, eventId` | Event ID, flow ID, sequence, occurrence and receipt times, name, properties and joined flow dimensions. Include unlinked flows and events outside attempts. |
| `anonymous_events` | `occurredAt, eventId` | Event ID, occurrence time, name, properties, browser and version. No fabricated receipt, flow or profile. |
| `flows` | `createdAt, flowId` | Flow ID, creation time, channel, browser, version and linkage if present. Creation may precede the start event. |
| `activity` | `day, installationId, browser, version, source` | UTC day, first timestamp, dimensions and linkage for stored daily activity |
| `activations` | `firstAt, installationId` | Retained activation timestamp, dimensions and linkage |

- Use camelCase column names from the [event](../db/migrations/001_events.sql), [standalone](../db/migrations/003_anonymous.sql) and [activity](../db/migrations/002_activity.sql) schemas. Flow dimensions join on both project and flow ID. Return `linked` by default where applicable. Only return or filter by `installationId` with both the extra grant and `includeInstallationId: true`. Preserve nulls on unlinked records. Never infer identity across projects.
- `mode: "rows"` is the default. Select from the documented fields with exact equality filters on IDs, name, channel, browser, version and source where present. Allow a single enumerated `property` filter with `key` and `value` on event datasets. Preserve historical event names even after settings edits. Reject unsupported fields and filters.
- `mode: "count"` counts stored rows. Optionally group by up to three available dimensions from UTC date, name, channel, browser, version and source. Return ordered dimension tuples and counts. Count across the whole filtered range before paging. Never equate a row count with distinct attempts or active profiles.
- Build SQL from allowlisted templates, bind values with pgx, enforce the authorized project in every branch and use read-only transactions with statement timeouts. Review query plans against the [performance fixture](quality.md#local-performance-test) before adding indexes. Keep internal tables, settings, sessions and keys inaccessible.
- Report the minimum available date per dataset when known and warn about pruning. An empty page proves only that no matching rows remain. Activity and activations reflect the [hourly worker](../internal/maintenance/worker.go). For live retention, use the report that merges fresh attempts with historical records.

```json
{
  "name": "query_data",
  "arguments": {
    "projectId": "sample-board",
    "dataset": "events",
    "from": "2026-06-01T00:00:00Z",
    "until": "2026-06-08T00:00:00Z",
    "filters": {"name": "export_failed"},
    "mode": "count",
    "groupBy": ["date", "browser", "version"]
  }
}
```

### Pagination and consistency

Default to 50 projects or 100 raw rows, maximum 200 per page. Order projects by ID. Use keyset pagination for datasets with the ordering above and explicit null ordering for grouped counts. Continue journeys with the reader offset. Use opaque, authenticated and encrypted cursors bound to grant, operation, project, revision, normalized query, effective window, position and a 15-minute expiry. Do not expose hidden sort keys. Recheck permissions on every page.

Normal reads see current committed data. Late events, pruning and activity refreshes can change later pages. State this in metadata. Restart on a revision change, invalid cursor or expired window. For a reproducible large export, a future River job could materialize an expiring snapshot. V1 supports bounded pages and daily CSV.

For large reports page the selected collection using optional `section`, `limit` and `cursor`. Section names match the result collections, such as `history`, `events`, `versions`, `cohorts` and `related`. Repeat scalar totals and include the list of available sections. Split large timelines by step index. On overflow give a smaller valid selection or date window. Never silently omit a collection or return partial totals.

## Project changes

Use a stored change to separate preview from execution. The caller cannot substitute different settings after review. Project management changes the analytics catalog only. It never grants browser permissions, changes consent defaults in a client or edits store privacy declarations.

### Prepare

`preview_project` accepts exactly one variant.

| `operation` | Required payload | Rules |
|---|---|---|
| `create` | `settings` including `id` | Full definition. No revision or keys. Require explicit `enabled` and `webRetention`. Recommend paused collection until instrumentation is ready. |
| `update` | `projectId`, positive `expectedRevision`, `set` | Replace only supplied top-level settings. Optional `unset` removes optional fields. Reject overlapping paths, empty edits and ID changes. |
| `key` | `projectId`, positive `expectedRevision`, `action` | Allow `rotate-public`, `revoke-public`, `rotate-server` and `revoke-server` only. |

Use the [settings contract](../contracts/catalog.go). The editable fields are `name`, `website`, `enabled`, `channels`, `origins`, `webRetention`, `allTime`, `steps`, `error`, `stop`, `dimension`, `events`, `featureEvents`, `eventLabels`, `errorReasons` and `funnels`. Match nested event rules, error displays and additional funnels exactly. Arrays and maps replace as a unit. Show removed entries prominently. Preserve omitted fields on update. For `featureEvents`, setting `[]` hides the card and unsetting the field restores automatic selection. Reject unknown or duplicate keys, null replacements, computed fields and credentials.

Run validation on the merged definition. Enforce the existing limits of 2–16 steps, up to 128 events, 64 origins and 16 additional funnels. Use the same origin, property, source, channel, server-only and all-time constraints as the dashboard. Include a field-level diff, affected SDK settings and warnings about rejected batches, loss of prior comparability, linkage, indefinite retention, cleanup and key invalidation as applicable.

Save an immutable proposal bound to grant, operation, project, base revision, normalized payload and a random `changeId`. Expire pending proposals after 10 minutes. A proposal grants no extra rights. Return `ready` or `awaiting_approval`, a list of reasons and a same-site review path when required.

### Approve and apply

- A write-enabled agent can create a paused project, edit display settings and perform other low-risk revisions after preview. Show the diff in the client before applying. The server requires separate owner approval for key actions, starting or stopping collection, changes to accepted origins or channels, linkage, all-time storage, event contract changes or funnel redefinition on existing projects. Creating an enabled, linked-web or all-time project also requires approval.
- Approval uses a signed-in owner session and a CSRF-protected POST for that exact proposal. GET only renders a diff. The agent cannot approve by passing a boolean. Rejection, cancellation and expiry leave the project untouched. `get_change` returns the new state. For server key rotation the owner completes the operation in the dashboard and receives the new secret once there. MCP can retrieve only the receipt. Losing the secret requires another rotation.
- Apply with the matching command and `changeId` alone. Lock the change, recheck grant, expiry, approval, operation and project access, then revalidate. Insert a new project with generated public key and revision 1. Never upsert. For edits or key operations update with matching ID and revision and increment the revision exactly once. Preserve all unrelated keys. Record audit and receipt in the same PostgreSQL transaction.
- The change ID is the idempotency key. A repeat by the authorized caller returns the original receipt, including after a lost response. Keep receipts for 24 hours, then reject unknown IDs. Concurrent attempts must produce one mutation. On a stale revision return `revision_conflict` with the authorized current revision. Fetch again and preview the revised diff. Never retry by silently replacing the expected revision.

### Example workflow

The following objects are tool call parameters. IDs in follow-up calls stand for values returned by earlier calls. This synthetic website starts the attempt on the export action, distinguishes worker startup from success and handles both early exits.

```json
{
  "name": "preview_project",
  "arguments": {
    "operation": "create",
    "settings": {
      "id": "sample-export",
      "name": "Sample Export",
      "enabled": false,
      "channels": ["web"],
      "origins": ["https://board.example.org"],
      "webRetention": false,
      "steps": ["export_requested", "export_started", "export_completed"],
      "error": "export_failed",
      "stop": "export_cancelled",
      "events": {
        "export_requested": {},
        "export_started": {},
        "export_completed": {},
        "export_failed": {"key": "reason", "values": ["quota", "offline"]},
        "export_cancelled": {}
      }
    }
  }
}
```

```json
{"name": "create_project", "arguments": {"changeId": "example-create"}}
```

Read `get_sdk_config` with `projectId: "sample-export"`. To enable collection after preparing the client, preview the revision returned by creation.

```json
{
  "name": "preview_project",
  "arguments": {
    "operation": "update",
    "projectId": "sample-export",
    "expectedRevision": 1,
    "set": {"enabled": true, "eventLabels": {"export_started": "Worker started"}}
  }
}
```

After owner approval, apply that change.

```json
{"name": "update_project", "arguments": {"changeId": "example-enable"}}
```

Verify revision 2 and enabled status with `get_project`. In a synthetic staging project, send a success, a cancellation before worker startup and a failure before worker startup via the [SDK](sdk.md). Check today's funnel. Expect three attempts, one second step, one goal, one short attempt and one error. Opening the page alone should cause zero attempts.

## Failure handling and operations

| Boundary | Expected behavior |
|---|---|
| HTTP | 401 for missing or invalid credentials, 403 for denied scope or invalid Origin, 413 for excess input, 429 with `Retry-After` for throttling. Never redirect a tool request to login. |
| Protocol | Use SDK JSON-RPC errors for malformed envelopes, unknown methods and unknown tools. |
| Tool | Return `isError: true` with a safe JSON text object containing `code`, `message`, optional `field`, `retryable` and `requestId`. Sanitize SDK validation failures too. |
| Invalid request | `invalid_filter`, `invalid_settings`, `unsupported_range`, `invalid_cursor`, `result_too_large` or `project_not_found`. Explain the valid correction without leaking foreign state. |
| Write conflict | `project_id_taken`, `revision_conflict`, `approval_required`, `change_rejected` or `change_expired`. Do not repeat a new mutation automatically. |
| Temporary failure | `query_timeout`, `busy` or `unavailable`. Back off on reads. Resolve uncertain writes using the existing change ID. |

Initial limits are 128 KiB per HTTP request, 64 KiB for the resulting project definition, 256 KiB per serialized response including fallback text, and 10 seconds per query. Start with 60 reads and 10 proposals or writes per grant per minute, two concurrent expensive reads per process and a separate pre-authentication limit. Tune with measurements. Bound database work even on disconnect. The shared [singleflight calculation](../internal/reports/query.go) can outlive an individual caller by design. Keep its deadline and hold the work slot until calculation finishes. Pagination alone cannot bound the reader's in-memory reconstruction.

Use new [Goose migrations](backend.md#migration-lifecycle) for grants, changes and append-only application audit entries. Index credential lookup, grant and change ID, and expiry. Purge expired payloads and receipts via the existing worker. Keep audit metadata for 90 days. Record request ID, grant ID, operation, authorized project, changed field names, revisions, result, duration and row count. Exclude credentials, arguments, full settings, event contents, profile IDs and response bodies from logs, traces and audit. Use low-cardinality metrics for latency, rejection, timeouts, concurrency and result sizes.

## Deployment checks

| Stage | Release gate |
|---|---|
| 1. Shared services | Existing admin routes, CSRF, SDK JSON, key lifecycle, report definitions and ETags pass unchanged. Test active and paused projects, secondary funnels and the all-time event-only edge case. |
| 2. Read-only MCP | Verify both protocol versions, token expiry and revocation, project isolation across tool listing, calls, caches and cursors. Compare every report, CSV and journey with admin for the same clock and fixtures. Check midnight, late events, pending attempts, missing baselines and unavailable retention. |
| 3. Dataset access | Traverse all five datasets with timestamp ties and small pages. Reconcile grouped counts with direct fixture counts. Test event-only, unlinked, missing starts, pruned history, ID redaction, invalid filters, cancellation and query budgets. |
| 4. Project management | Demonstrate the example end to end. Test duplicate creation, concurrent admin edits, revocation after preview, forged and expired approvals, lost responses, rollback on audit failure, key redaction and omitted versus empty feature lists. |
| 5. OAuth and rollout | Test discovery, PKCE, wrong issuer and audience, missing scopes, key rollover and immediate local revocation against the selected issuer. Verify one real client, Inspector and the proxy before enabling remote access. |

Run `mise run check` and `mise run security`. Repeat the [mixed benchmark](quality.md#local-performance-test) with MCP reads and dashboard traffic. Compare ingestion latency, memory and pool saturation to the same build with MCP off. Enable reports first, then raw access and writes by grant. Roll back by disabling MCP, revoking affected grants and expiring pending proposals. Disabling the endpoint leaves committed settings intact. Restore a previous definition through a new revision and rotate any exposed credentials.
