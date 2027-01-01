import { computed, ref, shallowRef, watch, type Ref } from 'vue'
import { useRoute } from 'vue-router'
import { setEnd, type Flow, type summary, type daily, type group, type events } from './data'
import type { RetentionReport } from './retention'

export const live = import.meta.env.MODE === 'production'
export type EventOnly = {
  name: string
  count: number
  daily: Record<number, number>
  breakdown: { browser: string; version: string; count: number }[]
}
export type FunnelStats = {
  id: string
  now: ReturnType<typeof summary> & { pending: number }
  stages: { n: number; last: number }[]
  losses: ReturnType<typeof group>
}
type Report = {
  funnels?: FunnelStats[]
  anonymous?: EventOnly[]
  end: number
  available: string[] | null
  since: string
  now: ReturnType<typeof summary> & { pending: number }
  prev: ReturnType<typeof summary>
  history: ReturnType<typeof daily>
  previous: ReturnType<typeof daily> | null
  mix: ReturnType<typeof group>
  releases: ReturnType<typeof group>
  versions: Record<string, ReturnType<typeof daily>>
  losses: ReturnType<typeof group>
  choices: ReturnType<typeof group>
  stages: { n: number; last: number }[]
  events: ReturnType<typeof events>
  eligible: Record<string, number>
  total: number
  rows: Flow[]
  active: Flow | null
  related: Flow[]
  activity?: RetentionReport
}
export function useReport(page: Ref<string>, project: Ref<string>, span: Ref<number>) {
  const route = useRoute(),
    includeToday = computed(() => live && (span.value <= 1 || route.query.complete !== '1')),
    report = shallowRef<Report>(),
    failure = ref(''),
    retry = ref(0)
  function endpoint(name: string) {
    const params = new URLSearchParams({
      project: project.value,
      days: span.value === 0 ? 'all' : String(span.value),
    })
    if (includeToday.value) params.set('includeToday', '1')
    for (const key of [
      'funnel',
      'browser',
      'input',
      'version',
      'channel',
      'day',
      'status',
      'event',
      'stage',
      'reason',
      'choice',
      'offset',
      'flow',
    ]) {
      const value = route.query[key]
      if (typeof value === 'string' && value) params.set(key, value)
    }
    return '/admin/api/reports/' + name + '?' + params
  }
  if (live)
    watch(
      [() => endpoint(page.value), retry],
      ([path], _, cleanup) => {
        const controller = new AbortController()
        const { signal } = controller
        const refresh = includeToday.value
        let tag = ''
        let timer: number | undefined
        let loading = false
        report.value = undefined
        failure.value = ''

        async function load() {
          if (loading || signal.aborted) return
          loading = true
          try {
            const response = await fetch(path, {
              signal,
              cache: 'no-store',
              headers: tag ? { 'If-None-Match': tag } : {},
            })
            if (signal.aborted) return
            if (response.status === 401) {
              location.replace('/admin/login')
              return
            }
            if (response.status === 304) {
              failure.value = ''
              return
            }
            if (!response.ok) throw Error()
            const payload: Report = await response.json()
            if (signal.aborted) return
            tag = response.headers.get('ETag') || ''
            setEnd(payload.end)
            report.value = payload
            failure.value = ''
          } catch {
            if (!signal.aborted)
              failure.value = report.value
                ? 'Update failed · retrying'
                : 'Report unavailable. Check the connection and try again.'
          } finally {
            loading = false
            if (refresh && !signal.aborted && !document.hidden)
              timer = window.setTimeout(load, failure.value ? 15000 : 5000)
          }
        }
        function visibilityChanged() {
          clearTimeout(timer)
          if (!document.hidden) void load()
        }
        if (refresh) document.addEventListener('visibilitychange', visibilityChanged)
        cleanup(() => {
          controller.abort()
          clearTimeout(timer)
          document.removeEventListener('visibilitychange', visibilityChanged)
        })
        void load()
      },
      { immediate: true, flush: 'sync' },
    )
  return { report, failure, retry, endpoint, includeToday }
}
