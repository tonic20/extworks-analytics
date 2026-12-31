// Keep identities local to one browser profile. Serialize first use across tabs when supported.
export interface LocalStorageArea {
  get(key: string): Promise<Record<string, unknown>>
  set(values: Record<string, string>): Promise<void>
  remove(key: string): Promise<void>
}
export function installationIdentity(project: string, local: LocalStorageArea) {
  const key = 'analytics.installation.' + project
  let pending = Promise.resolve()
  const enqueue = <T>(fn: () => Promise<T>) => {
    const result = pending.then(async () =>
      globalThis.navigator?.locks ? await navigator.locks.request(key, fn) : await fn(),
    )
    pending = result.then(
      () => {},
      () => {},
    )
    return result
  }
  return {
    readOrCreate(allowed: () => boolean | Promise<boolean>) {
      return enqueue(async () => {
        if (!(await allowed())) return null
        const value = (await local.get(key))[key]
        if (
          typeof value === 'string' &&
          /^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/i.test(value)
        )
          return value
        const id = crypto.randomUUID()
        await local.set({ [key]: id })
        return id
      }).catch(() => null)
    },
    // The adapter must also cancel delivery and purge its local event buffer.
    reset() {
      return enqueue(() => local.remove(key))
    },
  }
}
