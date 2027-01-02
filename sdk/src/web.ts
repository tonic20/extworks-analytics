import { createAnalytics, validatePublicKey, type Options } from './client.ts'
import type { LocalStorageArea } from './installation.ts'

// Keep access lazy so denied clients do not even read the browser's storage object.
export function webStorage(): LocalStorageArea {
  return {
    async getKeys() {
      return Object.keys(globalThis.localStorage)
    },
    async get(key) {
      return { [key]: globalThis.localStorage.getItem(key) }
    },
    async set(values) {
      for (const [key, value] of Object.entries(values)) globalThis.localStorage.setItem(key, value)
    },
    async remove(key) {
      globalThis.localStorage.removeItem(key)
    },
  }
}

// Keep delivery state ephemeral even when the identity is stored across visits.
export function memoryStorage(): LocalStorageArea {
  const values: Record<string, string> = {}
  return {
    async getKeys() {
      return Object.keys(values)
    },
    async get(key) {
      return { [key]: values[key] }
    },
    async set(items) {
      Object.assign(values, items)
    },
    async remove(key) {
      delete values[key]
    },
  }
}

export type WebOptions = Pick<
  Options,
  'endpoint' | 'identityStorage' | 'clock' | 'transport' | 'delivery'
> & {
  key: string
  origins: readonly string[]
  events: Options['events'] | readonly string[]
  webRetention?: boolean
  consent?: Options['consent']
}

function browserFamily(ua: string): Options['browser'] {
  if (/Edg(?:e|A|iOS)?\//.test(ua)) return 'edge'
  if (/Firefox|FxiOS/.test(ua)) return 'firefox'
  if (/Chrome|CriOS/.test(ua)) return 'chrome'
  if (/Safari/.test(ua)) return 'safari'
  return 'other'
}

export function createWebAnalytics(config: WebOptions) {
  validatePublicKey(config.key)
  const events = Array.isArray(config.events)
    ? Object.fromEntries(config.events.map((name) => [name, {}]))
    : config.events
  const restricted = () =>
    typeof window === 'undefined' ||
    !config.origins.includes(window.location.origin) ||
    navigator.doNotTrack === '1' ||
    ('globalPrivacyControl' in navigator && navigator.globalPrivacyControl === true)

  let client: ReturnType<typeof createAnalytics> | undefined
  let purge: Promise<void> | undefined
  function permitted() {
    if (!restricted()) return true
    if (client) {
      purge = client.withdraw()
      void purge.catch(() => {})
      client = undefined
    }
    return false
  }
  function flush() {
    if (permitted()) void client?.flush()
  }
  function begin() {
    if (!permitted()) return { track: async () => {} }
    if (!client) {
      client = createAnalytics(config.key, 'web', {
        ...config,
        events,
        local: memoryStorage(),
        identityStorage: config.webRetention ? (config.identityStorage ?? webStorage()) : undefined,
        browser: browserFamily(navigator.userAgent),
        privateWindow: () => !permitted(),
        async consent() {
          // A quick privacy toggle must not reuse an ID pending removal.
          await purge
          return config.consent ? config.consent() : true
        },
      })
      if (config.delivery !== 'best-effort') window.addEventListener('online', flush)
    }
    return client.begin()
  }
  function dispose() {
    globalThis.window?.removeEventListener('online', flush)
  }
  return { begin, dispose }
}
