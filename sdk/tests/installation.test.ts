import { test } from 'node:test'
import assert from 'node:assert/strict'
import { installationIdentity } from '../src/installation.ts'
test('One project-scoped UUID survives concurrent reads and restarts, resets on withdrawal and fails closed', async () => {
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
  assert.notEqual(await installationIdentity('beta', storage).readOrCreate(() => true), ids[0])
  await id.reset()
  assert.equal(await id.readOrCreate(() => false), null)
  assert.notEqual(await id.readOrCreate(() => true), ids[0])
  const denied = installationIdentity('test', {
    ...storage,
    async set() {
      throw Error('Storage unavailable')
    },
  })
  assert.equal(await denied.readOrCreate(() => true), null)
})
