import type { Project } from './projects.ts'
// Fixed UTC calendar makes the preview reproducible offline.
export const DAY = 86400000
export function setEnd(value: number) {
  end = value
}
export let end = Date.UTC(2026, 11, 30)
export const date = (day: number) => new Date(end + day * DAY)
export const stamp = (day: number) => date(day).toISOString().slice(0, 10)
const dayFormat = new Intl.DateTimeFormat('en-US', { month: 'short', day: 'numeric', timeZone: 'UTC' })
const countFormat = new Intl.NumberFormat('en-US')
export const label = (day: number) => dayFormat.format(date(day))
export const number = (n: number) => countFormat.format(n)
export const percent = (n: number, d: number) => (d ? ((n * 100) / d).toFixed(1) + '%' : '—')
export function errorBreakdown(
  reasons: Project['errorReasons'],
  losses: { name: string; e: number }[],
  stats: { n: number; pending?: number },
  includePending = false,
) {
  const groups = new Map<string, typeof losses>()
  for (const { category } of Object.values(reasons ?? {})) {
    if (category) groups.set(category, [])
  }
  if (!groups.size) return []
  for (const row of losses) {
    if (!row.e) continue
    const category = reasons?.[row.name]?.category || 'Uncategorized'
    if (!groups.has(category)) groups.set(category, [])
    groups.get(category)!.push(row)
  }
  const denominator = includePending ? stats.n : stats.n - (stats.pending ?? 0)
  return Array.from(groups, ([label, rows]) => {
    const count = rows.reduce((sum, row) => sum + row.e, 0)
    return { label, count, rate: percent(count, denominator), rows }
  })
}
export type Flow = {
  id: string
  installation?: string
  day: number
  time: number
  channel: string
  browser: string
  version: string
  input: string
  stage: number
  reason: string
  status: string
  events: string[]
  choice: string
  timeline?: { key: string; sec: number; prop: string }[]
}
export const isGoal = (f: Flow) => f.status === 'Reached goal'
export const isError = (f: Flow) => f.status === 'Error'
export type Filters = Partial<Record<'channel' | 'browser' | 'version' | 'input', string>>
export function select(list: Flow[], filters: Filters) {
  return list.filter(
    (f) =>
      (!filters.channel || f.channel === filters.channel) &&
      (!filters.browser || f.browser === filters.browser) &&
      (!filters.version || f.version === filters.version) &&
      (!filters.input || f.input === filters.input),
  )
}
export function summary(data: Flow[]) {
  const n = data.length,
    g = data.filter(isGoal).length,
    e = data.filter(isError).length
  return { n, g, e, metrics: [n, g, n ? (100 * g) / n : null, n ? (100 * e) / n : null] }
}
export function daily(data: Flow[], start: number, n: number) {
  const buckets = Array.from({ length: n }, () => [] as Flow[])
  for (const f of data) buckets[f.day - start]?.push(f)
  return buckets.map((bucket, i) => ({ day: i + start, ...summary(bucket) }))
}
export function group(data: Flow[], key: keyof Filters | 'reason' | 'choice') {
  const map = new Map<string, Flow[]>()
  for (const f of data) {
    if (!map.has(f[key])) map.set(f[key], [])
    map.get(f[key])!.push(f)
  }
  return [...map].map(([name, flows]) => ({ name, ...summary(flows) })).sort((a, b) => b.n - a.n)
}
export function events(data: Flow[], span: number) {
  const map = new Map<string, { key: string; count: number; reach: number; daily: number[] }>()
  for (const f of data) {
    if (f.day <= -span || f.day > 0) continue
    f.events.forEach((key, i) => {
      if (!map.has(key)) map.set(key, { key, count: 0, reach: 0, daily: Array(span).fill(0) })
      const v = map.get(key)!
      v.count++
      v.daily[f.day + span - 1]++
      if (f.events.indexOf(key) === i) v.reach++
    })
  }
  return [...map.values()].sort((a, b) => b.count - a.count)
}
