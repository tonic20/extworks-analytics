# @extworks/analytics

A dependency-free ESM client for websites and extension background contexts. This repository mirrors SDK releases with their TypeScript sources, tests, compiled JavaScript and type declarations. Install a tagged release directly from GitHub.

```sh
npm install @extworks/analytics@https://codeload.github.com/tonic20/extworks-analytics-sdk/tar.gz/refs/tags/v0.6.0
```

Commit your package lock and bundle the SDK with the application. The installed client needs no GitHub credentials or runtime access to GitHub. The npm package is marked private to prevent accidental publication to the npm registry.

For local development, use Node.js 24 and run `npm ci`, `npm test` and `npm run build`.

Use **Manage projects** in the dashboard to create a project, register allowed origins and events, and copy the SDK configuration. Keep server secrets out of the browser.

Version 0.6.0 requires a collector that accepts bearer keys on `POST /v1/events`. Keep the public write key (`pk_…`) in the SDK's `project` setting. The SDK sends it in `Authorization: Bearer <key>` and omits `project` from the JSON body, including retries of previously queued events. Custom transports must forward the supplied headers. For backend integrations, use the same path directly with a server key (`sk_…`) and no Origin header.

## Websites

Use the dashboard JSON as `config` and provide your collector URL. The optional `consent` callback can add a product-specific permission check. The SDK always checks the exact origin, Do Not Track and Global Privacy Control.

```ts
import { createWebAnalytics } from '@extworks/analytics'

const analytics = createWebAnalytics({
  ...config,
  endpoint: 'https://collector.example.org/v1/events',
})
const attempt = analytics.begin()
await attempt.track('started')
await attempt.track('completed')
```

`events` accepts the dashboard rule map or a list of event names when no properties are needed. The SDK sends the browser family and keeps retries in memory. It retries eligible batches when the browser comes online. Call `analytics.dispose()` when unmounting a component to remove the listener.

Set `delivery: 'best-effort'` for a website where losing an event is preferable to buffering it. Each event gets one request with a two-second timeout. At most eight requests may run at once. Additional events are dropped while all slots are occupied. Tracking returns after dispatch, with no offline queue, retries or replay on reconnect. Delivery mode does not change the installation ID policy.

By default, web attempts are anonymous. Enable `webRetention` in the dashboard and refresh the configuration to persist a random project-scoped ID in local storage. Keep `projectId` stable when rotating the public key. If storage is unavailable, the SDK sends an unlinked attempt. Disposing a component preserves the ID.

## Extensions and custom clients

Use `createAnalytics(project, channel, options)` for background contexts or custom storage. Supply your own collection policy, browser context and private-window checks. Call `flush()` when connectivity returns. Call `withdraw()` to cancel delivery and clear the local queue and identity, then `renew()` to restart with fresh state if permitted. Resetting local state leaves previously accepted events on the server. Keep one writer per durable queue.
