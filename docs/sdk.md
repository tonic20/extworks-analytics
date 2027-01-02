# Connect a project

Sign in as the owner. A new installation opens the **Projects** page automatically. To return later, select **Manage projects** in the dashboard. The catalog lives in PostgreSQL. No rebuild or restart is required.

1. Choose a stable lowercase project ID and a display name. Select website, extension or event-only delivery. Enable linked web attempts only if the product supports them.
2. Register exact browser origins, including the scheme and any non-default port. Use HTTPS for sites or HTTP on localhost for development. Do not include paths, wildcards or trailing slashes.
3. Enter 2 to 16 ordered funnel events, one per line. [Start with the user's action](product-analytics.md#when-an-attempt-starts) and finish with the confirmed outcome. Use separate events for intermediate milestones, errors, early stops and features. Each name must be unique.
4. Save, expand **SDK configuration** and copy the JSON into the client project. For websites, pass the JSON and collector URL to [`createWebAnalytics`](../sdk/README.md#websites). Refresh the configuration when origins, retention or event rules change. Install the [tagged SDK](https://github.com/tonic20/extworks-analytics-sdk) and bundle it with the client. Commit the npm lockfile.
5. In staging, test a success, an early cancellation and a failure before the first response. Check the receipts and select **Today** in the dashboard. Expect three attempts and one goal. Use separate projects for production and test traffic.

## Browser extension origins

For Chrome, register the exact store origin, such as `chrome-extension://abcdefghijklmnopabcdefghijklmnop`. Firefox assigns a random UUID to each installation. Projects with the extension channel can explicitly add `moz-extension://*` to accept those origins. This setting covers Firefox extension batches and versioned event-only batches. It does not grant access to web clients. The collector echoes the exact UUID origin for CORS and checks the project again on POST. Any Firefox add-on can have such an origin, so this is not proof of the sender's identity.

## Project icons

The dashboard uses the optional **Project website** setting or the first public HTTPS origin. For extensions, enter the public product website even if collection is paused. Website settings never change the list of allowed event origins.

The owner-only icon endpoint reads the site's HTML and follows a same-origin icon link, preferring SVG. It falls back to `/favicon.ico` and then the project initial. The dashboard contacts only the analytics host. The server requires outbound HTTPS on port 443 and a trusted CA bundle. Private network destinations and cross-origin redirects are blocked. Successful icons are cached privately in the browser for up to a day. Saving new settings refreshes the icon URL.

## Events and properties

All-time funnels can complete without a deadline. Use the same random flow ID and increasing sequence numbers across requests. Send each event when it occurs. The ingestion freshness limit still applies to every event.

Use up to 128 events per project. Names use lowercase letters, digits and underscores and start with a letter. Each event accepts at most one enumerated string property. This example requires a source on the first step, limits export reach to file attempts and allows a breakdown by format. Register `exported` as an additional event and select it as the breakdown event.

```json
{
  "started": {"key":"input","values":["file","tab"],"required":true},
  "exported": {"key":"format","values":["pdf","html"],"source":"file","required":true}
}
```

The SDK checks names and properties before queuing. The collector independently validates the [wire contract](backend.md#wire-contract) with the current settings. Register new event names before shipping the client. Reports use the current funnel. Changing the first step excludes older flows that lack that event. Use a separate project to preserve historical reports when changing the start or goal definition.

## Retention when upgrading

The SDK stores one installation UUID per product storage area under `extworks.installation`. On the first permitted linked event, it migrates the existing UUID from `analytics.installation.*` and verifies the write before removing the old entry. Reports keep the same installation history without a database change.

For multiple products on one origin, isolate their storage before upgrading. The SDK will not choose between conflicting previous IDs. See [retention and migration](../sdk/README.md#retention-and-migration) for adapter requirements.

## Access and keys

All producers send JSON to `POST /v1/events` with `Authorization: Bearer <key>`. The key selects the project. Omit `project` from the request body. Forward the Authorization header through any proxy and keep it out of logs.

Public write keys (`pk_…`) can be embedded in client code. They cannot read reports or authenticate a sender. The SDK reads the public key from its `key` setting and adds the header automatically. CORS preflights allow `Authorization` and `Content-Type` for registered origins. The collector checks the specific project's origins on POST. Web requests require an allowed origin. Extension and event-only clients may omit it.

For trusted producers, issue a server key (`sk_…`) and omit the Origin header. Only the digest is stored. Copy the secret once and keep it outside browser code, logs and Git. Mark events that require backend confirmation as `serverOnly`.

When upgrading, run the database migrations and coordinate the collector and producer updates. With SDK 0.8.0, remove `projectId` and use `key` for the public write key. Never substitute a project ID for the public key. Previously imported keys may lack a `pk_` prefix. Update custom transports to forward the SDK headers. For direct HTTP clients, move public keys into the bearer header, switch backend requests to the shared URL and remove `project` from every batch. Existing browser clients may still send the public key in `project` without an Authorization header. An invalid header never falls back to the body. Server keys require the header.

Rotation or revocation invalidates the previous key immediately. Update the caller with the new key. The installation UUID survives rotation. Pausing a project stops collection and keeps reports available. Concurrent edits use a revision check. Reload before retrying a stale edit.

Use the owner session on the dashboard origin to list or create projects with `GET` or `POST /v1/projects`. Edit with `PATCH /v1/projects/{id}` and include the current revision. Supply the entire value of each changed top-level field. Omitted fields keep their values. Use `POST /v1/projects/{id}/keys/{action}` with the current revision to rotate or revoke a public, server or report key. For example, `rotate-report` issues a backend-only key for aggregate reports. See the [API access table](backend.md#api-reference).
