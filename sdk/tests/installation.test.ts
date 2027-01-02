import { test } from 'node:test'
import assert from 'node:assert/strict'
import { installationIdentity } from '../src/installation.ts'
import { memoryStorage } from '../src/web.ts'
test('One storage-scoped UUID survives concurrent reads and restarts, resets on withdrawal and fails closed', async () => {
  const state: Record<string, string> = {}
  const storage = {
    async get(k: string) {
      return { [k]: state[k] }
    },
    async set(v: Record<string, string>) {
      Object.assign(state, v)
    },
    async remove(k: string) {
      delete state[k]
    },
  }
  const id = installationIdentity('alpha', storage)
  assert.equal(await id.readOrCreate(() => false), null)
  assert.deepEqual(state, {})
  const ids = await Promise.all(Array.from({ length: 5 }, () => id.readOrCreate(() => true)))
  assert.equal(new Set(ids).size, 1)
  assert.ok(ids[0])
  assert.equal(await installationIdentity('alpha', storage).readOrCreate(() => true), ids[0])
  assert.equal(await installationIdentity('beta', storage).readOrCreate(() => true), ids[0])
  await id.reset()
  assert.equal(await id.readOrCreate(() => false), null)
  assert.notEqual(await id.readOrCreate(() => true), ids[0])
  const denied = installationIdentity('test', {
    ...memoryStorage(),
    async set() {
      throw Error('Storage unavailable')
    },
  })
  assert.equal(await denied.readOrCreate(() => true), null)
})

const current = 'extworks.installation'
const old = 'analytics.installation.sample-board'
const allow = () => true

test('migrates only after consent and keeps the same UUID across keys, retries and concurrent clients', async () => {
  const storage = memoryStorage()
  const id = crypto.randomUUID()
  await storage.set({ [old]: id, unrelated: 'keep' })
  const a = installationIdentity('pk_a', storage)
  const b = installationIdentity('pk_b', storage)
  assert.equal(await a.readOrCreate(() => false), null)
  assert.equal((await storage.get(old))[old], id)
  assert.deepEqual(await Promise.all([a.readOrCreate(allow), b.readOrCreate(allow)]), [id, id])
  assert.equal((await storage.get(current))[current], id)
  assert.equal((await storage.get(old))[old], undefined)
  await a.reset()
  assert.deepEqual(await storage.getKeys!(), ['unrelated'])
  assert.notEqual(await b.readOrCreate(allow), id)
})

test('leaves legacy IDs intact on failed writes, silent storage failures and ambiguous migrations', async () => {
  const storage = memoryStorage()
  const id = crypto.randomUUID()
  await storage.set({ [old]: id })
  for (const set of [
    async () => {},
    async () => {
      throw Error('quota')
    },
  ]) {
    assert.equal(await installationIdentity('pk_a', { ...storage, set }).readOrCreate(allow), null)
    assert.equal((await storage.get(old))[old], id)
  }
  const other = 'analytics.installation.second'
  await storage.set({ [other]: crypto.randomUUID() })
  const client = installationIdentity('pk_a', storage)
  assert.equal(await client.readOrCreate(allow), null)
  assert.deepEqual(await storage.getKeys!(), [old, other])
  await storage.set({ [other]: id })
  assert.equal(await client.readOrCreate(allow), id)
  assert.deepEqual(await storage.getKeys!(), [current])
})

test('an existing UUID wins and withdrawal clears stale copies even after interrupted cleanup', async () => {
  const storage = memoryStorage()
  const id = crypto.randomUUID()
  await storage.set({ [old]: id, [current]: 'invalid' })
  const first = installationIdentity('pk_a', {
    ...storage,
    async remove() {
      throw Error('locked')
    },
  })
  assert.equal(await first.readOrCreate(allow), id)
  const client = installationIdentity('pk_b', storage)
  await storage.set({ [old]: crypto.randomUUID() })
  assert.equal(await client.readOrCreate(allow), id)
  await client.reset()
  assert.deepEqual(await storage.getKeys!(), [])
})

test('adapters without key enumeration can migrate an ID stored under the public key', async () => {
  const storage = memoryStorage()
  const id = crypto.randomUUID()
  await storage.set({ [old]: id })
  const client = installationIdentity('sample-board', { ...storage, getKeys: undefined })
  assert.equal(await client.readOrCreate(allow), id)
  assert.deepEqual(await storage.getKeys!(), [current])
})
