import { installationIdentity, type LocalStorageArea } from './installation.ts'

type Rule = { key?: string; required?: boolean; values?: string[] }

function approved(rules: Record<string, Rule>, name: string, props?: Record<string, string>) {
  if (!Object.hasOwn(rules, name)) return false
  const rule = rules[name]
  const entries = Object.entries(props ?? {})
  if (!entries.length) return !rule.required
  const [[key, value]] = entries
  return entries.length === 1 && rule.key === key && rule.values?.includes(value)
}
type Channel = 'web' | 'extension' | 'event'
export type Options = {
  local: LocalStorageArea
  events: Record<string, Rule>
  projectId?: string
  identityStorage?: LocalStorageArea
  consent: () => boolean | Promise<boolean>
  privateWindow: () => boolean
  browser: 'chrome' | 'edge' | 'firefox' | 'safari' | 'other'
  version?: string
  delivery?: 'retry' | 'best-effort'
  transport?: typeof fetch
  endpoint: string
  clock?: () => number
}
type Fact = {
  event_id: string
  occurred_at: string
  flow_id?: string
  seq?: number
  name: string
  props?: Record<string, string>
}
type Batch = {
  channel: Channel
  browser: string
  version?: string
  installation_id?: string
  events: Fact[]
}
type BufferState = { batches: Batch[]; retryAt: number; failures: number }
const empty = (): BufferState => ({ batches: [], retryAt: 0, failures: 0 })
const ttl = 86400000

// One producer per local queue. A service worker alarm or an online event can wake flush.
export function createAnalytics(key: string, channel: Channel, options: Options) {
  validatePublicKey(key)
  const { local } = options
  const identity = installationIdentity(options.projectId ?? key, options.identityStorage ?? local)
  const linked = channel === 'extension' || (channel === 'web' && !!options.identityStorage)
  const queueKey = 'analytics.queue.' + key + '.' + channel
  const now = options.clock ?? Date.now
  let work = Promise.resolve()
  const bestEffort = options.delivery === 'best-effort'
  const active = new Set<AbortController>()
  let generation = 0
  let blocked = false
  const schedule = (fn: () => Promise<void>) => {
    const task = work.then(fn)
    work = task.catch(() => {})
    return work
  }
  const allowed = async (epoch: number) =>
    !blocked &&
    epoch === generation &&
    !options.privateWindow() &&
    (await options.consent()) &&
    !blocked &&
    epoch === generation &&
    !options.privateWindow()
  async function read() {
    const raw = (await local.get(queueKey))[queueKey]
    const state: BufferState = typeof raw === 'string' ? JSON.parse(raw) : empty()
    // Older SDKs stored the public key in each queued batch. Never replay a
    // batch from a different key or copy authentication fields to the wire.
    state.batches = state.batches.filter((batch) => {
      if ('project' in batch && batch.project !== key) return false
      if ('key' in batch || batch.channel !== channel || (batch.installation_id && !linked)) return false
      if ('project' in batch) delete batch.project
      batch.events = batch.events.filter(
        (e) => approved(options.events, e.name, e.props) && Date.parse(e.occurred_at) > now() - ttl,
      )
      return batch.events.length > 0
    })
    return state.batches.length ? state : empty()
  }
  async function save(state: BufferState) {
    if (!state.batches.length) return local.remove(queueKey)
    await local.set({ [queueKey]: JSON.stringify(state) })
  }
  async function send(batch: Batch) {
    const controller = new AbortController()
    const timeout = setTimeout(() => controller.abort(), bestEffort ? 2000 : 8000)
    active.add(controller)
    try {
      const response = await (options.transport ?? fetch)(options.endpoint, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json', Authorization: 'Bearer ' + key },
        body: JSON.stringify(batch),
        credentials: 'omit',
        referrerPolicy: 'no-referrer',
        redirect: 'error',
        signal: controller.signal,
      })
      if (response.ok) {
        const ack = await response.json()
        if (
          !Number.isInteger(ack.inserted) ||
          ack.inserted < 0 ||
          !Number.isInteger(ack.duplicates) ||
          ack.duplicates < 0 ||
          ack.inserted + ack.duplicates !== batch.events.length
        )
          throw Error('Invalid acknowledgement')
      } else if (![400, 409, 413, 415].includes(response.status)) throw Error('Delivery unavailable')
    } finally {
      clearTimeout(timeout)
      active.delete(controller)
    }
  }
  async function deliver(state: BufferState, epoch: number) {
    await save(state)
    while (state.batches.length && state.retryAt <= now() && (await allowed(epoch))) {
      const batch = state.batches[0]
      try {
        await send(batch)
        state.batches.shift()
        state.failures = state.retryAt = 0
      } catch {
        state.failures = Math.min(10, state.failures + 1)
        state.retryAt = now() + Math.min(3600000, 5000 * 2 ** (state.failures - 1))
      }
      await save(state)
    }
  }
  function begin() {
    const epoch = generation
    let flow: string | undefined
    let seq = 0
    function track(name: string, props?: Record<string, string>) {
      const properties = props ? { ...props } : undefined
      if (
        blocked ||
        !approved(options.events, name, properties) ||
        !['chrome', 'firefox', 'edge', 'safari', 'other'].includes(options.browser)
      )
        return Promise.resolve()
      if (channel !== 'web' && options.version && !/^\d{1,5}(\.\d{1,5}){1,3}$/.test(options.version))
        return Promise.resolve()
      const eligible = allowed(epoch).catch(() => false)
      const time = now()
      return schedule(async () => {
        if (!(await eligible) || !(await allowed(epoch))) return
        let installation_id: string | undefined
        if (linked) {
          if (channel === 'extension' && !options.version) return
          installation_id = (await identity.readOrCreate(() => allowed(epoch))) ?? undefined
          if (!installation_id && channel === 'extension') return
        }
        const state = bestEffort ? empty() : await read()
        if (!(await allowed(epoch))) return
        const version = channel === 'web' ? undefined : options.version
        let batch = state.batches.at(-1)
        if (
          !batch ||
          batch.version !== version ||
          batch.installation_id !== installation_id ||
          batch.browser !== options.browser
        ) {
          batch = { channel, version, browser: options.browser, installation_id, events: [] }
          state.batches.push(batch)
        }
        const fact: Fact = {
          event_id: crypto.randomUUID(),
          occurred_at: new Date(time).toISOString(),
          name,
          props: properties,
        }
        if (channel !== 'event') {
          flow ??= crypto.randomUUID()
          fact.flow_id = flow
          fact.seq = ++seq
        }
        batch.events.push(fact)
        if (bestEffort) {
          // A slow collector must never stall subsequent events or grow an offline queue.
          if (active.size < 8) void send(batch).catch(() => {})
          return
        }
        if (state.batches.reduce((n, b) => n + b.events.length, 0) > 50) {
          state.batches[0].events.shift()
          if (!state.batches[0].events.length) state.batches.shift()
        }
        await deliver(state, epoch)
      })
    }
    return { track }
  }
  return {
    begin,
    flush() {
      if (bestEffort) return Promise.resolve()
      const epoch = generation
      return schedule(async () => {
        if (await allowed(epoch)) await deliver(await read(), epoch)
      })
    },
    withdraw() {
      generation++
      blocked = true
      for (const controller of active) controller.abort()
      const task = work.then(async () => {
        await local.remove(queueKey)
        if (linked) await identity.reset()
      })
      work = task.catch(() => {})
      return task
    },
    async renew() {
      // Retry a failed purge before accepting a new permission grant.
      const purge = this.withdraw()
      const epoch = generation
      await purge
      if (generation === epoch) blocked = false
    },
  }
}

// Imported public keys can predate the pk_ prefix.
export function validatePublicKey(key: string) {
  if (
    typeof key !== 'string' ||
    !/^[!-~]{1,100}$/.test(key) ||
    key.includes(',') ||
    key.startsWith('sk_')
  ) {
    throw new TypeError('Expected a public write key')
  }
}
