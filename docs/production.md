# Production runbook

## Scope and evidence

[The rehearsal](../scripts/rehearse.sh) uses an isolated Compose project, a local certificate authority and loopback ports. With Docker Desktop or a local Docker Engine and the pinned tools, run `mise exec -- bash scripts/rehearse.sh` from a committed checkout. It builds HEAD, generates disposable credentials, starts PostgreSQL 19, runs both migration systems and removes its own volumes on exit.

The probe checks the HTTP redirect, certificate chain, host-only owner cookie and both host boundaries. It creates two synthetic projects in the owner API and submits a complete attempt through the SDK for each. Eight waves of seven parallel retries must leave seven events. It shifts the fixtures into the last complete UTC day, checks one goal and one active installation per product, restores a custom-format dump to a second database, tests cleanup on restart, switches to the restored database and checks the reports again. This is a smoke test with small fixtures. It does not establish capacity or verify public DNS.

## Deployment

The [Compose stack](../ops/production/compose.yaml) runs PostgreSQL 19, a one-shot migration service, the application and Caddy. Use a dedicated host with Docker Compose. Point two distinct DNS names at the server. Only the proxy publishes ports.

When enabling [account activity](backend.md#account-activity-and-mcp-calls), update the edge configuration as well as the application and migrations. An unauthenticated GET to `/v1/reports/activity` should return 401 on both hosts. Verify that the collector returns 404 for `/v1/projects` and `/v1/reports/journeys`.

Build the application from a clean Git checkout. Run these commands from the repository root.

```sh
revision=$(git rev-parse HEAD)
export ANALYTICS_IMAGE="extworks-analytics:$revision"
git archive "$revision" | docker build --build-arg "REVISION=$revision" -t "$ANALYTICS_IMAGE" -
```

Set the following environment variables in the deployment shell. Store the generated values in a secret manager outside the checkout and reuse them across upgrades.

| Variable | Value |
| --- | --- |
| `SITE_HOST` | Dashboard hostname, for example `analytics.example.org` |
| `API_HOST` | Collector hostname, for example `collect.example.org` |
| `POSTGRES_PASSWORD` | Database administrator password |
| `APP_PASSWORD` | Application role password in hexadecimal |
| `OWNER_TOKEN` | Owner login key of at least 32 characters |
| `GA4_MEASUREMENT_ID` | Optional Google Analytics 4 web stream ID, for example `G-0123456789`. Leave empty to disable tracking. Only `/`, `/api-docs` and `/mcp-docs` load the tag. |
| `MCP_AUTH`, `MCP_URL`, `MCP_ORIGINS`, `MCP_ISSUER`, `MCP_JWKS_URL` | Optional [agent access](mcp.md#connecting-an-agent) on the site host. Leave disabled until grants and client authentication are ready. |
| `PRUNE_EVENTS` | Set to `true` for [scheduled cleanup](backend.md#maintenance) |

Run `openssl rand -hex 32` separately for each password and the owner key. The database initialization script only sets the application password on a new volume. Keep the owner key stable across deployments to preserve sessions.

The default proxy uses loopback ports and local certificates. For public HTTPS on a dedicated host, allow inbound ports 80 and 443 and use the following settings. An empty `TLS_OPTION` enables public certificate issuance.

```sh
export HTTP_BIND=0.0.0.0:80 HTTPS_BIND=0.0.0.0:443 TLS_OPTION=''
docker compose -p analytics -f ops/production/compose.yaml up -d
docker compose -p analytics -f ops/production/compose.yaml ps -a
curl --retry 10 --retry-delay 3 --retry-all-errors -fsS "https://$API_HOST/readyz"
```

Wait for the migration service to exit successfully and the proxy to obtain certificates. Open the dashboard at the site hostname and verify that the API host returns HTTP 404 for `/admin/login`. Keep the same Compose project name so upgrades reuse the data volume. Back up the database before deploying a new revision. Repeat the build and startup commands with the new image tag.

Monitor raw event age, stale flows, activity refresh time, queue failures, database growth, report latency and HTTP 429 and 5xx rates. Each hourly cleanup removes up to 5,000 rows per raw table. Check the cleanup backlog before traffic reaches 120,000 expired rows per table per day. Verify HTTPS redirects, certificate renewal and log redaction on the proxy.

## Optional deployment notifications

To send a push when a production release finishes, set `NTFY_TOPIC` to an HTTPS topic URL on the deployment machine. You can also store the URL in `~/.config/deploy-notifications/topic` with mode `0600`. Keep it out of Git and the application containers. Set `NTFY_TOPIC=` to silence one run.

In a production deployment script running from the repository root, install this exit trap before building the image. Include readiness checks in the script so a failed check reports a failed release.

```sh
set -eu
trap 'sh ops/production/notify-deploy.sh "Extworks Analytics" "$?" "${revision:-}" || true' EXIT
```

The [notification script](../ops/production/notify-deploy.sh) preserves the deployment result if ntfy is unavailable. Check the live version before retrying a failed deployment.

## Backup and rollback

Manage PostgreSQL backups separately from application deployments. Verify the latest backup and test restores regularly. Preserve the original Compose files, volume and bind-mounted initialization file for the existing database.

Restore into an isolated PostgreSQL 19 database with a matching owner role. Run `pg_restore --exit-on-error` and reconcile project counts, schema versions and report totals. For application rollback, pause ingress, stop the worker and switch to the prior image and configuration if the schema is compatible. For incompatible schemas, preserve the current database, reconcile writes since the backup and switch to the verified restore during a maintenance window. Clear restored owner sessions, revoke restored agent grants and remove pending changes before reopening access. After migration 009, run these statements on the restored database while the app is stopped. Reissue grants after verifying the restore.

```sql
BEGIN;
DELETE FROM owner_sessions;
DELETE FROM agent_changes;
UPDATE agent_grants SET revoked_at = now() WHERE revoked_at IS NULL;
COMMIT;
```

Recheck readiness, synthetic replay and login before reopening ingestion. Never drop the old database during verification.

## Release gates

- Create each project in the dashboard. Back up the project settings along with the event data. Keep exports and credentials outside the checkout.
- Update product notices, store disclosures, manifest permissions and first-run and upgrade screens together. Review [Chrome disclosure requirements](https://developer.chrome.com/docs/webstore/program-policies/disclosure-requirements/) and [Limited Use](https://developer.chrome.com/docs/webstore/program-policies/limited-use). Document the feature improvement purpose and remove any unrelated events.
- Review [Firefox built-in consent](https://extensionworkshop.com/documentation/develop/firefox-builtin-data-consent/) and [add-on policies](https://extensionworkshop.com/documentation/publish/add-on-policies/). Classify the persistent identifier separately from interaction data. Respect each applicable choice and keep linked reporting off without all necessary permissions. Do not rely on implicit consent.
- Describe the installation ID, event names and properties, browser, release, timestamps, retention and backup expiration, operator contact, withdrawal and existing records. Offer an equally accessible decline option and keep the product fully usable. Require fresh opt-in for existing installations. Check private windows, offline mode, upgrades, withdrawal, re-enrollment and popup closure in the actual extension builds.
- Verify starts, failures, duplicate delivery, UTC boundaries and eligible cohorts using synthetic clients before enabling production traffic.
