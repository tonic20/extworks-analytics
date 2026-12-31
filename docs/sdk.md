# Connect a project

Sign in as the owner. A new installation opens the **Projects** page automatically. To return later, select **Manage projects** in the dashboard. The catalog lives in PostgreSQL. No rebuild or restart is required.

1. Choose a stable lowercase project ID and a display name. Select website, extension or event-only delivery. Enable linked web attempts only if the product supports them.
2. Register exact browser origins, including the scheme and any non-default port. Use HTTPS for sites or HTTP on localhost for development. Do not include paths, wildcards or trailing slashes.
3. Enter 2 to 16 ordered funnel events, one per line. Optionally add an error event, an early stop event and feature events. Each name must be unique. For a minimal funnel use `started` and `completed`.
4. Save, expand **SDK configuration** and copy the JSON into the client project. For websites, pass the JSON and collector URL to [`createWebAnalytics`](../sdk/README.md#websites). Refresh the configuration when origins, retention or event rules change. Install the [tagged SDK](https://github.com/tonic20/extworks-analytics-sdk) and bundle it with the client. Commit the npm lockfile.
5. Send an attempt in staging and check the event receipt. Select **Today** in the dashboard to see new attempts as they arrive. Use separate projects for production and test traffic.

## Project icons

The dashboard uses the optional **Project website** setting or the first public HTTPS origin. For extensions, enter the public product website even if collection is paused. Website settings never change the list of allowed event origins.

The owner-only icon endpoint reads the site's HTML and follows a same-origin icon link, preferring SVG. It falls back to `/favicon.ico` and then the project initial. The dashboard contacts only the analytics host. The server requires outbound HTTPS on port 443 and a trusted CA bundle. Private network destinations and cross-origin redirects are blocked. Successful icons are cached privately in the browser for up to a day. Saving new settings refreshes the icon URL.

## Events and properties

Use up to 128 events per project. Names use lowercase letters, digits and underscores and start with a letter. Each event accepts at most one enumerated string property. This example requires a source on the first step, limits export reach to file attempts and allows a breakdown by format. Register `exported` as an additional event and select it as the breakdown event.

```json
{
  "started": {"key":"input","values":["file","tab"],"required":true},
  "exported": {"key":"format","values":["pdf","html"],"source":"file","required":true}
}
```

The SDK checks names and properties before queuing. The collector independently validates the [wire contract](backend.md#wire-contract) with the current settings. Update clients when adding new instrumentation. Existing reports use the current funnel, so create another project if a change would alter the meaning of historical goals.

## Access and keys

Public write keys can be embedded in client code. They cannot read reports or authenticate a sender. Echo handles CORS preflights for `POST /v1/events` using the union of enabled project origins. The POST handler checks the resolved project again. Web requests must provide an allowed origin. Requests with no Origin may come from extension and event-only clients. CORS is a browser policy and cannot stop a non-browser sender from forging an origin.

For trusted producers, issue a server key. POST JSON to `/v1/server/events` using the stable project ID and `Authorization: Bearer <secret>`. This endpoint rejects browser origins. Only the digest is stored. Copy the secret once and keep it outside browser code, logs and Git.

Rotation or revocation invalidates the previous key immediately. Update the caller with the new key and keep `projectId` stable for retention. Pausing a project stops collection and keeps reports available. Concurrent edits use a revision check. Reload before retrying a stale edit.

The owner session protects `GET /admin/api/projects`, `POST /admin/api/projects` and `POST /admin/api/projects/{id}/keys/{action}`. Use JSON with the current revision for edits and key changes. Supported actions are `rotate-public`, `revoke-public`, `rotate-server` and `revoke-server`.
