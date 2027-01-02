import test from 'node:test'
import assert from 'node:assert/strict'
import { createWebAnalytics, memoryStorage, type WebOptions } from '../src/index.ts'

const config = {
  key: 'public-key',
  events: ['started'],
  endpoint: 'https://collector.example/v1/events',
  origins: ['https://store.example'],
  webRetention: true,
}

test('web analytics can be created during server rendering', async () => {
  const client = createWebAnalytics(config)
  await client.begin().track('started')
  client.dispose()
})

test('the public key authenticates requests and never names the stored installation', async (t) => {
  const { options, stored } = fixture(t)
  const requests: Request[] = []
  const client = createWebAnalytics({
    ...options,
    async transport(url, init) {
      requests.push(new Request(url, init))
      return Response.json({ inserted: 1, duplicates: 0 })
    },
  })
  await client.begin().track('started')
  client.dispose()
  assert.equal(requests.length, 1)
  assert.equal(requests[0].headers.get('Authorization'), 'Bearer public-key')
  assert.deepEqual(Object.keys(await requests[0].json()).sort(), [
    'browser',
    'channel',
    'events',
    'installation_id',
  ])
  assert.deepEqual([...stored.keys()], ['extworks.installation'])
})

test('missing, malformed and server credentials fail before accessing browser storage', async (t) => {
  const { options, localStorage, sent } = fixture(t)
  for (const key of ['', 'a b', 'a,b', 'key\r\n', 'x'.repeat(101), 'sk_example']) {
    assert.throws(() => createWebAnalytics({ ...options, key }), /public write key/)
  }
  const { key, ...rest } = options
  // @ts-expect-error Old JavaScript clients must also see a clear migration error.
  assert.throws(() => createWebAnalytics({ ...rest, project: key }), /public write key/)
  assert.equal(localStorage.getItem.mock.callCount(), 0)
  assert.equal(sent.length, 0)
})

test('best-effort drops failures and never queues events behind a slow request', async (t) => {
  const { window, stored, options } = fixture(t)
  const sent: { events: { seq: number }[] }[] = []
  let now = Date.now()
  let fail!: (error: Error) => void
  const pending = new Promise<Response>((_, reject) => {
    fail = reject
  })
  const client = createWebAnalytics({
    ...options,
    delivery: 'best-effort',
    clock: () => now,
    async transport(_, init) {
      sent.push(JSON.parse(String(init?.body)))
      if (sent.length === 1) return pending
      if (sent.length === 2) throw new TypeError('offline')
      if (sent.length === 3) return new Response(null, { status: 503 })
      return Response.json({ inserted: 1, duplicates: 0 })
    },
  })
  const flow = client.begin()
  for (let i = 0; i < 3; i++) await flow.track('started')
  assert.equal(sent.length, 3)
  fail(new Error('timeout'))
  await new Promise((resolve) => setImmediate(resolve))
  now += 60000
  window.dispatchEvent(new Event('online'))
  await flow.track('started')
  assert.deepEqual(
    sent.map((batch) => batch.events.map((event) => event.seq)),
    [[1], [2], [3], [4]],
  )
  assert.deepEqual([...stored.keys()], ['extworks.installation'])
  client.dispose()
})

function fixture(t: test.TestContext) {
  const window = Object.assign(new EventTarget(), { location: { origin: config.origins[0] } })
  const navigator = { userAgent: 'Chrome/100 Edg/100', doNotTrack: '0', globalPrivacyControl: false }
  const stored = new Map<string, string>()
  const localStorage = {
    getItem: t.mock.fn((key: string) => stored.get(key)),
    setItem: (key: string, value: string) => stored.set(key, value),
    removeItem: (key: string) => stored.delete(key),
  }
  for (const [key, value] of Object.entries({ window, navigator, localStorage })) {
    const original = Object.getOwnPropertyDescriptor(globalThis, key)
    Object.defineProperty(globalThis, key, { value, configurable: true })
    t.after(() => {
      if (original) Object.defineProperty(globalThis, key, original)
      else Reflect.deleteProperty(globalThis, key)
    })
  }
  const sent: { browser: string; installation_id?: string; events: { name: string }[] }[] = []
  const options: WebOptions = {
    ...config,
    async transport(_, init) {
      sent.push(JSON.parse(String(init?.body)))
      return Response.json({ inserted: 1, duplicates: 0 })
    },
  }
  return { window, navigator, stored, localStorage, sent, options }
}

test('origin, privacy signals and optional consent guard storage and delivery', async (t) => {
  const { window, navigator, stored, sent, localStorage, options } = fixture(t)
  let grant = true
  const client = createWebAnalytics({ ...options, consent: () => grant })
  const start = () => client.begin().track('started')
  window.location.origin = 'https://store.example.invalid'
  await start()
  window.location.origin = config.origins[0]
  navigator.doNotTrack = '1'
  await start()
  navigator.doNotTrack = '0'
  navigator.globalPrivacyControl = true
  await start()
  navigator.globalPrivacyControl = false
  grant = false
  await start()
  grant = true
  await client.begin().track('unregistered')
  assert.equal(sent.length, 0)
  assert.equal(localStorage.getItem.mock.callCount(), 0)
  const flow = client.begin()
  await flow.track('started')
  assert.equal(sent[0].browser, 'edge')
  assert.deepEqual([...stored.keys()], ['extworks.installation'])
  assert.equal(sent[0].installation_id, stored.get('extworks.installation'))
  navigator.globalPrivacyControl = true
  await flow.track('started')
  navigator.globalPrivacyControl = false
  await flow.track('started')
  await start()
  assert.equal(sent.length, 2)
  assert.notEqual(sent[0].installation_id, sent[1].installation_id)
  client.dispose()
})

test('anonymous clients never migrate and isolated storage keeps two products separate', async (t) => {
  const { options, sent, localStorage } = fixture(t)
  const old = 'analytics.installation.sample-store'
  const id = crypto.randomUUID()
  const store = memoryStorage()
  await store.set({ [old]: id })
  const client = (identityStorage: WebOptions['identityStorage'], webRetention = true) =>
    createWebAnalytics({ ...options, identityStorage, webRetention })
  await client(store, false).begin().track('started')
  assert.equal(sent[0].installation_id, undefined)
  assert.equal((await store.get(old))[old], id)
  await client(store).begin().track('started')
  await client(memoryStorage()).begin().track('started')
  assert.equal(sent[1].installation_id, id)
  assert.notEqual(sent[2].installation_id, id)
  assert.equal(localStorage.getItem.mock.callCount(), 0)
})

test('online retries use memory and dispose detaches the listener without erasing identity', async (t) => {
  const { window, stored, options } = fixture(t)
  let now = Date.now()
  const transport = t.mock.fn(async () => Response.error())
  const client = createWebAnalytics({ ...options, clock: () => now, transport })
  await client.begin().track('started')
  assert.equal(transport.mock.callCount(), 1)
  assert.deepEqual([...stored.keys()], ['extworks.installation'])
  now += 6000
  window.dispatchEvent(new Event('online'))
  await new Promise((resolve) => setImmediate(resolve))
  assert.equal(transport.mock.callCount(), 2)
  client.dispose()
  now += 20000
  window.dispatchEvent(new Event('online'))
  await new Promise((resolve) => setImmediate(resolve))
  assert.equal(transport.mock.callCount(), 2)
  assert.equal(stored.size, 1)
})
