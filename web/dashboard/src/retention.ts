import { isGoal, select, type Flow, type Filters } from './data.ts'

export const offsets = [1, 3, 7, 14, 30]
export const windows = [1, 7, 30]
export const metrics = ['DAU', 'WAU', 'MAU']

// The input contains a single project's full history, including the lookback
// before the visible range. An activity day belongs to the attempt's UTC start.
export function retention(history: Flow[], filters: Filters, span: number) {
  const days = new Map<number, Set<string>>()
  const installs = new Map<string, { first: Flow; days: Set<number> }>()
  const goals = history.filter(
    (f) => f.channel === 'Extension' && f.installation && isGoal(f) && f.day <= 0,
  )
  for (const f of goals) {
    const id = f.installation!
    const entry = installs.get(id) ?? { first: f, days: new Set<number>() }
    if (f.time < entry.first.time) entry.first = f
    entry.days.add(f.day)
    installs.set(id, entry)
  }
  for (const f of select(goals, filters)) {
    if (f.day < 2 - span - 30) continue
    const bucket = days.get(f.day) ?? new Set<string>()
    bucket.add(f.installation!)
    days.set(f.day, bucket)
  }
  const trend = Array.from({ length: span }, (_, i) => {
    const day = i - span + 1
    const seen = new Set<string>()
    const counts: number[] = []
    for (let age = 0; age < 30; age++) {
      days.get(day - age)?.forEach((id) => seen.add(id))
      if (windows.includes(age + 1)) counts.push(seen.size)
    }
    return { day, counts }
  })
  const counts = trend[span - 1].counts
  const frequency = [0, 0, 0, 0]
  const totals = new Map<string, number>()
  for (let day = -29; day <= 0; day++)
    days.get(day)?.forEach((id) => totals.set(id, (totals.get(id) ?? 0) + 1))
  for (const n of totals.values()) frequency[n === 1 ? 0 : n <= 3 ? 1 : n <= 7 ? 2 : 3]++

  // Apply dimensions once, on first success. A return after an upgrade
  // or a switch from tab to file still counts for the original cohort.
  const firsts = select(
    Array.from(installs.values(), (i) => i.first).filter((f) => f.day > -span),
    filters,
  )
  function cohort(start: number, end: number) {
    const members = firsts.filter((f) => f.day >= start && f.day <= end)
    const cells = offsets.map((offset) => {
      let eligible = 0,
        returned = 0
      for (const f of members) {
        if (f.day + offset > 0) continue
        eligible++
        if (installs.get(f.installation!)!.days.has(f.day + offset)) returned++
      }
      return { offset, eligible, returned }
    })
    return { start, end, n: members.length, cells }
  }
  const rows = []
  for (let start = 1 - span; start <= 0; start += 7) rows.push(cohort(start, Math.min(0, start + 6)))
  return { counts, trend, frequency, rows, overall: cohort(1 - span, 0) }
}
export type RetentionReport = ReturnType<typeof retention>
