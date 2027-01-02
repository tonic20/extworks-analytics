// Keep identities local to one browser profile. Serialize first use across tabs when supported.
export interface LocalStorageArea {
  get(key: string): Promise<Record<string, unknown>>
  getKeys?(): Promise<string[]>
  set(values: Record<string, string>): Promise<void>
  remove(key: string): Promise<void>
}

const key = 'extworks.installation'
const legacyPrefix = 'analytics.installation.'
const uuid = /^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/i

// Coordinate separate SDK instances even in environments without Web Locks.
let pending = Promise.resolve()
function enqueue<T>(fn: () => Promise<T>) {
  const result = pending.then(async () =>
    globalThis.navigator?.locks ? await navigator.locks.request(key, fn) : await fn(),
  )
  pending = result.then(
    () => {},
    () => {},
  )
  return result
}

export function installationIdentity(writeKey: string, local: LocalStorageArea) {
  async function legacyKeys() {
    if (!local.getKeys) return [legacyPrefix + writeKey]
    return (await local.getKeys()).filter((name) => name.startsWith(legacyPrefix))
  }
  async function read(name: string) {
    const value = (await local.get(name))[name]
    return typeof value === 'string' && uuid.test(value) ? value.toLowerCase() : null
  }
  return {
    readOrCreate(allowed: () => boolean | Promise<boolean>) {
      return enqueue(async () => {
        if (!(await allowed())) return null
        const current = await read(key)
        if (current) return current
        // Never guess which product owns an ID when upgrading shared storage.
        const names = await legacyKeys()
        const ids = new Set((await Promise.all(names.map(read))).filter((id) => id !== null))
        if (ids.size > 1 || !(await allowed())) return null
        const id = ids.values().next().value ?? crypto.randomUUID()
        await local.set({ [key]: id })
        if ((await read(key)) !== id) return null
        // A failed cleanup must not prevent use of the verified ID. Withdrawal
        // retries cleanup before deleting the current value.
        for (const name of names) await local.remove(name).catch(() => {})
        return id
      }).catch(() => null)
    },
    // The adapter must also cancel delivery and purge its local event buffer.
    reset() {
      return enqueue(async () => {
        for (const name of await legacyKeys()) await local.remove(name)
        await local.remove(key)
      })
    },
  }
}
