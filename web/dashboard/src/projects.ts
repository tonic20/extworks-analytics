export type Rule = {
  serverOnly?: boolean
  key?: string
  values?: string[]
  required?: boolean
  source?: string
}
export type ErrorDisplay = { label?: string; category?: string }
export type Project = {
  id: string
  name: string
  website?: string
  enabled: boolean
  channels: string[]
  origins: string[]
  webRetention: boolean
  allTime?: boolean
  steps: string[]
  error: string
  stop: string
  dimension?: string
  featureEvents?: string[]
  eventLabels?: Record<string, string>
  errorReasons?: Record<string, ErrorDisplay>
  events: Record<string, Rule>
  publicKey: string
  hasSecret: boolean
  hasReportKey?: boolean
  revision: number
  funnels?: Funnel[]
}
export type Funnel = Pick<
  Project,
  'id' | 'name' | 'steps' | 'allTime' | 'featureEvents' | 'dimension' | 'errorReasons'
> & { error?: string; stop?: string }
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

export let agentsEnabled = false
export async function api(path = '', data?: unknown, endpoint = 'projects', method = 'POST') {
  const response = await fetch('/v1/' + endpoint + path, {
    cache: 'no-store',
    ...(data
      ? {
          method,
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
  if (endpoint === 'projects' && !path && !data)
    agentsEnabled = response.headers.get('X-Agent-Access') === 'enabled'
  return response.json()
}
export const title = (key: string) =>
  key?.replaceAll('_', ' ').replace(/^./, (s) => s.toUpperCase()) || ''

export function eventLabel(p: Project, key: string) {
  return p.eventLabels && Object.hasOwn(p.eventLabels, key) ? p.eventLabels[key] : title(key)
}

export function reasonLabel(p: Project, key: string, failure = true) {
  if (!failure && key === 'short') return 'Ended before goal'
  if (!failure && key === 'unknown') return 'No further event'
  return p.errorReasons?.[key]?.label || title(key)
}

export function reasonKeys(rule: Rule | undefined) {
  return [...new Set([...(rule?.values ?? []), ...(rule?.required ? [] : ['other'])])]
}
