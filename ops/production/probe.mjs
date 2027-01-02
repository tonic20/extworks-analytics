import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { request } from 'node:https'
import { createAnalytics } from '../../sdk/src/index.ts'

const ca = readFileSync(process.env.TEST_CA)
const call = (name, path, body, headers = {}) =>
  new Promise((resolve, reject) => {
    const req = request(
      {
        host: '127.0.0.1',
        port: process.env.EDGE_PORT,
        servername: name,
        ca,
        path,
        method: body ? 'POST' : 'GET',
        headers: {
          Host: name,
          ...(name === site ? { 'Sec-Fetch-Site': 'same-origin' } : {}),
          ...headers,
        },
        timeout: 10000,
      },
      (res) => {
        let text = ''
        res.setEncoding('utf8')
        res.on('data', (part) => {
          text += part
        })
        res.on('end', () => resolve({ status: res.statusCode, headers: res.headers, text }))
      },
    )
    req.on('timeout', () => req.destroy(new Error('Probe timeout')))
    req.on('error', reject)
    req.end(body)
  })
const site = process.env.SITE_HOST
const api = process.env.API_HOST
assert.equal((await call(site, '/')).status, 200)
assert.equal((await call(site, '/v1/reports/events')).status, 401)
assert.equal((await call(api, '/admin/login')).status, 404)
assert.equal((await call(api, '/')).status, 404)
assert.equal((await call(site, '/v1/events', '{}')).status, 404)
assert.equal((await call(site, '/v1/reports/activity')).status, 401)
assert.equal((await call(api, '/v1/reports/activity')).status, 401)
const login = await call(
  site,
  '/admin/login',
  new URLSearchParams({ key: process.env.OWNER_TOKEN }).toString(),
  {
    'Content-Type': 'application/x-www-form-urlencoded',
    Origin: 'https://' + site,
  },
)
assert.equal(login.status, 303)
const cookie = login.headers['set-cookie'][0]
assert.match(cookie, /Secure/)
assert.match(cookie, /HttpOnly/)
assert.doesNotMatch(cookie, /Domain=/i)
assert.equal((await call(site, '/admin/', null, { Cookie: cookie.split(';')[0] })).status, 200)

if (process.argv[2] === 'reports') {
  for (const project of ['sample-board', 'sample-editor']) {
    const report = await call(site, '/v1/reports/overview?project=' + project, null, {
      Cookie: cookie.split(';')[0],
    })
    assert.equal(report.status, 200)
    const { now, activity } = JSON.parse(report.text)
    assert.deepEqual(now.metrics, [1, 1, 100, 0])
    assert.deepEqual(activity.counts, [1, 1, 1])
  }
  console.log('Both reports matched attempts, goals, DAU, WAU and MAU')
  process.exit(0)
}

const storage = new Map()
const requests = []
const json = { 'Content-Type': 'application/json', Origin: 'https://client.test' }
const options = {
  consent: () => true,
  privateWindow: () => false,
  browser: 'chrome',
  version: '1.0',
  local: {
    async get(k) {
      return { [k]: storage.get(k) }
    },
    async set(v) {
      for (const [k, value] of Object.entries(v)) storage.set(k, value)
    },
    async remove(k) {
      storage.delete(k)
    },
  },
  async transport(_, init) {
    const headers = { ...json, ...init.headers }
    const res = await call(api, '/v1/events', init.body, headers)
    requests.push({ body: init.body, headers, status: res.status })
    return new Response(res.text, { status: res.status })
  },
}
const headers = {
  Cookie: cookie.split(';')[0],
  Origin: 'https://' + site,
  'Content-Type': 'application/json',
}
for (const [id, steps] of Object.entries({
  'sample-board': ['task_opened', 'task_edited', 'task_saved'],
  'sample-editor': ['document_opened', 'document_ready', 'edit_started', 'edit_saved'],
})) {
  const events = Object.fromEntries(steps.map((name) => [name, {}]))
  const result = await call(
    site,
    '/v1/projects',
    JSON.stringify({
      name: id,
      id,
      steps,
      events,
      channels: ['extension'],
      origins: [json.Origin],
      enabled: true,
    }),
    headers,
  )
  assert.equal(result.status, 200)
  const catalog = await call(site, '/v1/projects', null, headers)
  const { publicKey } = JSON.parse(catalog.text).find((p) => p.id === id)
  const client = createAnalytics(publicKey, 'extension', {
    ...options,
    events,
    endpoint: 'https://' + api + '/v1/events',
  })
  const path = '/v1/reports/overview?days=7&includeToday=1&project=' + id
  const empty = await call(site, path, null, headers)
  assert.equal(empty.status, 200)
  assert.equal(JSON.parse(empty.text).now.n, 0)
  const flow = client.begin()
  for (const step of steps) await flow.track(step)
  await client.flush()
  const fresh = await call(site, path, null, { ...headers, 'If-None-Match': empty.headers.etag })
  assert.equal(fresh.status, 200)
  assert.deepEqual(JSON.parse(fresh.text).now.metrics, [1, 1, 100, 0])
  const compressed = { ...headers, 'Accept-Encoding': 'gzip' }
  let response = await call(site, path, null, compressed)
  // The pending-attempt clock can roll over between requests.
  for (let i = 0; i < 2 && response.status === 200; i++) {
    response = await call(site, path, null, { ...compressed, 'If-None-Match': response.headers.etag })
  }
  assert.equal(response.status, 304)
}
assert.equal(requests.length, 7)
assert.ok(requests.every((r) => r.status === 200))
const start = performance.now()
for (let group = 0; group < 8; group++) {
  const replies = await Promise.all(requests.map((r) => call(api, '/v1/events', r.body, r.headers)))
  for (const res of replies) assert.deepEqual(JSON.parse(res.text), { duplicates: 1, inserted: 0 })
}
console.log(
  'Verified TLS, login, isolation, two SDK attempts and 56 duplicate requests in',
  Math.round(performance.now() - start),
  'ms',
)
