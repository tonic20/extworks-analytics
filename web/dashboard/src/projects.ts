export type Rule = { key?: string; values?: string[]; required?: boolean; source?: string }
export type Project = {
  id: string
  name: string
  website?: string
  enabled: boolean
  channels: string[]
  origins: string[]
  webRetention: boolean
  steps: string[]
  error: string
  stop: string
  dimension?: string
  featureEvents?: string[]
  events: Record<string, Rule>
  publicKey: string
  hasSecret: boolean
  revision: number
}
export function isAdditional(project: Pick<Project, 'steps' | 'error' | 'stop'>, key: string) {
  return !project.steps.includes(key) && project.error !== key && project.stop !== key
}
export function blank(): Project {
  return {
    id: '',
    name: '',
    enabled: true,
    channels: ['web'],
    origins: [],
    webRetention: false,
    steps: [],
    error: '',
    stop: '',
    events: {},
    publicKey: '',
    hasSecret: false,
    revision: 0,
  }
}

export const csrf =
  globalThis.document?.querySelector<HTMLMetaElement>('meta[name="csrf-token"]')?.content ?? ''

export async function api(path = '', data?: unknown) {
  const response = await fetch('/admin/api/projects' + path, {
    cache: 'no-store',
    ...(data
      ? {
          method: 'POST',
          headers: { 'Content-Type': 'application/json', 'X-CSRF-Token': csrf },
          body: JSON.stringify(data),
        }
      : {}),
  })
  if (response.status === 401) {
    location.replace('/admin/login')
    throw Error('Sign in again.')
  }
  if (!response.ok) throw Error(await response.text())
  return response.json()
}
export const title = (key: string) =>
  key?.replaceAll('_', ' ').replace(/^./, (s) => s.toUpperCase()) || ''
