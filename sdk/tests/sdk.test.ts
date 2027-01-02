import test from 'node:test'
import assert from 'node:assert/strict'
import { createAnalytics, type Options } from '../src/client.ts'
import { memoryStorage } from '../src/index.ts'
const tracker = (options: Options) => {
  const client = createAnalytics('alpha', 'extension', options)
  return {
    ...client,
    start(mode: string) {
      const flow = client.begin()
      void flow.track('open', { mode })
      return flow
    },
  }
}

function setup() {
  const values: Record<string, string> = {}
  const bodies: string[] = []
  const flags = { allowed: true, private: false, fail: false, time: Date.now() }
  const options: Options = {
    endpoint: 'https://collector.test/v1/events',
    events: { open: { key: 'mode', values: ['simple', 'pro'] }, save: {} },
    consent: () => flags.allowed,
    privateWindow: () => flags.private,
    version: '1.2.3',
    browser: 'chrome',
    clock: () => flags.time,
    local: {
      async get(k) {
        return { [k]: values[k] }
      },
      async set(data) {
        Object.assign(values, data)
      },
      async remove(k) {
        delete values[k]
      },
    },
    async transport(url, init) {
      assert.equal(url, 'https://collector.test/v1/events')
      assert.equal(init?.credentials, 'omit')
      bodies.push(String(init?.body))
      if (flags.fail) throw Error('lost response')
      return Response.json({ inserted: JSON.parse(String(init?.body)).events.length, duplicates: 0 })
    },
  }
  return { values, bodies, flags, options }
}
test('Consent, private context, withdrawal and failed erasure block delivery', async () => {
  const { options, flags, values, bodies } = setup()
  const client = tracker(options)
  flags.allowed = false
  client.start('simple')
  await client.flush()
  flags.allowed = true
  flags.private = true
  client.start('pro')
  await client.flush()
  assert.deepEqual(values, {})
  assert.deepEqual(bodies, [])
  flags.private = false
  const attempt = client.start('pro')
  await client.flush()
  const previous = JSON.parse(bodies[0]).installation_id
  const remove = options.local.remove
  options.local.remove = async () => {
    throw Error('unavailable')
  }
  await assert.rejects(client.withdraw())
  client.start('simple')
  await client.flush()
  assert.equal(bodies.length, 1)
  options.local.remove = remove
  await client.renew()
  assert.deepEqual(values, {})
  void attempt.track('save')
  client.start('simple')
  await client.flush()
  assert.equal(bodies.length, 2)
  assert.notEqual(previous, JSON.parse(bodies[1]).installation_id)
})

test('Initial sends and retries use the bearer header and omit project from JSON', async () => {
  const { options, flags } = setup()
  const requests: Request[] = []
  options.transport = async (url, init) => {
    requests.push(new Request(url, init))
    if (requests.length === 1) throw Error('offline')
    return Response.json({ inserted: 1, duplicates: 0 })
  }
  const client = () => createAnalytics('pk_example', 'extension', options)
  await client().begin().track('save')
  flags.time += 6000
  await client().flush()
  assert.equal(requests.length, 2)
  for (const request of requests) {
    assert.equal(request.headers.get('authorization'), 'Bearer pk_example')
    const body = await request.text()
    assert.ok(!body.includes('pk_example'))
    assert.ok(!Object.hasOwn(JSON.parse(body), 'project'))
  }
})

test('Public key rotation preserves the project ID namespace', async () => {
  const { options, bodies } = setup()
  for (const [projectId, key] of [
    ['one', 'pk_old'],
    ['one', 'pk_new'],
    ['two', 'pk_other'],
  ]) {
    const client = createAnalytics(key, 'web', {
      ...options,
      projectId,
      identityStorage: options.local,
      local: memoryStorage(),
    })
    await client.begin().track('save')
  }
  const ids = bodies.map((body) => JSON.parse(body).installation_id)
  assert.ok(ids[0])
  assert.equal(ids[0], ids[1])
  assert.notEqual(ids[0], ids[2])
})

test('upgrade replays only the matching legacy queue without any credentials in the body', async () => {
  const { options, values, flags, bodies } = setup()
  const queue = 'analytics.queue.alpha.extension'
  flags.fail = true
  await createAnalytics('alpha', 'extension', options).begin().track('save')
  const state = JSON.parse(values[queue])
  const [batch] = state.batches
  assert.ok(!('project' in batch) && !('key' in batch))
  state.batches = [
    { ...batch, project: 'beta' },
    { ...batch, project: 'alpha' },
  ]
  values[queue] = JSON.stringify(state)
  flags.fail = false
  flags.time += 6000
  await createAnalytics('alpha', 'extension', options).flush()
  assert.equal(bodies.length, 2)
  assert.equal(bodies[1], bodies[0])
  assert.ok(!(queue in values))
  assert.throws(() => createAnalytics('sk_secret', 'extension', options), /public write key/)
})

test('Web identity persists per project across page reloads, resets and stays out of event-only mode', async () => {
  const { options, bodies, values } = setup()
  const fresh = (project = 'alpha', channel: 'web' | 'event' = 'web') =>
    createAnalytics(project, channel, {
      ...options,
      local: memoryStorage(),
      identityStorage: options.local,
    })
  const a = fresh()
  await a.begin().track('open')
  await fresh().begin().track('open')
  await fresh('beta').begin().track('save')
  await fresh('alpha', 'event').begin().track('save')
  const [one, two, other, anon] = bodies.map((body) => JSON.parse(body))
  assert.ok(one.installation_id)
  assert.equal(one.installation_id, two.installation_id)
  assert.notEqual(one.events[0].flow_id, two.events[0].flow_id)
  assert.notEqual(other.installation_id, one.installation_id)
  assert.equal(anon.installation_id, undefined)
  assert.equal(anon.events[0].flow_id, undefined)
  assert.deepEqual(Object.keys(values).sort(), [
    'analytics.installation.alpha',
    'analytics.installation.beta',
  ])
  await a.withdraw()
  await fresh().begin().track('save')
  assert.notEqual(JSON.parse(bodies[4]).installation_id, one.installation_id)
  await createAnalytics('alpha', 'web', options).begin().track('open')
  assert.equal(JSON.parse(bodies[5]).installation_id, undefined)
})
test('Lost acknowledgements survive worker restart and expire after one day', async () => {
  const { flags, bodies, options } = setup()
  flags.fail = true
  const client = tracker(options)
  client.start('pro')
  await client.flush()
  flags.fail = false
  flags.time += 6000
  await tracker({ ...options, version: '2.0' }).flush()
  assert.equal(bodies.length, 2)
  assert.equal(bodies[0], bodies[1])
  flags.fail = true
  for (let i = 0; i < 55; i++) client.start('simple')
  await client.flush()
  flags.time += 6000
  await client.flush()
  assert.equal(JSON.parse(bodies.at(-1)!).events.length, 50)
  const count = bodies.length
  flags.time += 86400000
  await client.flush()
  assert.equal(bodies.length, count)
})
test('Withdrawal aborts in-flight transport and clears all pending data', async () => {
  const { options, values } = setup()
  let notify!: () => void
  const started = new Promise<void>((resolve) => {
    notify = resolve
  })
  options.transport = (_, init) =>
    new Promise((_, reject) => {
      init?.signal?.addEventListener('abort', () => reject(Error('withdrawn')))
      notify()
    })
  const client = tracker(options)
  client.start('pro')
  await started
  await client.withdraw()
  assert.deepEqual(values, {})
})
test('Reject unapproved fields before storage or network access', async () => {
  const { options, values, bodies } = setup()
  const run = createAnalytics('alpha', 'extension', options).begin()
  await run.track('open', { url: 'private' })
  await run.track('open', { mode: 'private' })
  await run.track('unknown')
  assert.deepEqual(values, {})
  assert.deepEqual(bodies, [])
})
test('Keep the original event until the receiver confirms its batch', async () => {
  const { options, flags } = setup()
  const requests: string[] = []
  options.transport = async (_, init) => {
    requests.push(String(init?.body))
    return requests.length === 1
      ? Response.json({ inserted: -1, duplicates: 2 })
      : Response.json({ inserted: 0, duplicates: 1 })
  }
  const client = tracker(options)
  client.start('simple')
  await client.flush()
  flags.time += 6000
  await client.flush()
  assert.equal(requests.length, 2)
  assert.equal(requests[0], requests[1])
})
