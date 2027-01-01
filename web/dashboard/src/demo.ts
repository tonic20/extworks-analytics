import { blank, type Project } from './projects.ts'
import { end, DAY, type Flow } from './data.ts'

export const steps = [
  ['task_opened', 'task_edited', 'task_saved'],
  ['document_opened', 'document_ready', 'edit_started', 'edit_saved'],
]
export function samples(): Project[] {
  return [
    {
      ...blank(),
      id: 'sample-board',
      name: 'Sample Board',
      channels: ['extension', 'web'],
      steps: steps[0],
      error: 'task_failed',
      stop: 'task_closed',
      events: { task_opened: {} },
      errorReasons: {
        permission: { label: 'Access denied' },
        unavailable: { label: 'Service unavailable' },
        engine: { label: 'Editor error' },
      },
    },
    {
      ...blank(),
      id: 'sample-editor',
      name: 'Sample Editor',
      channels: ['extension'],
      steps: steps[1],
      error: 'edit_failed',
      dimension: 'theme_selected',
      errorReasons: {
        engine: { label: 'Editor error' },
        capture: { label: 'Import failed' },
        decode: { label: 'File decoding failed' },
      },
      events: {
        document_opened: { key: 'input', values: ['tab', 'file', 'demo'] },
        theme_selected: { key: 'theme' },
        file_export_requested: { source: 'file' },
        file_export_completed: { source: 'file' },
        file_export_failed: { source: 'file' },
      },
    },
  ]
}
export const versions = [
  ['1.2.0', '1.3.0', '1.4.0'],
  ['0.9.0', '0.9.1', '0.9.2'],
]
export function generate(project: number) {
  let seed = 1107 + project
  function rand() {
    seed = (Math.imul(seed, 1664525) + 1013904223) >>> 0
    return seed / 4294967296
  }
  const list: Flow[] = []
  for (let day = -179; day <= 0; day++) {
    const scale = project ? 0.68 : 1
    const base =
      day >= -29
        ? [
            386, 428, 501, 455, 542, 396, 350, 479, 535, 519, 603, 630, 481, 458, 534, 625, 552, 597,
            723, 560, 524, 610, 645, 738, 673, 808, 692, 586, 765, 843,
          ][day + 29]
        : 415 + day * 0.98 + 62 * Math.sin(day * 0.9) + 42 * rand()
    const total = Math.round(scale * base * (project ? 0.76 + rand() * 0.45 : 1))
    for (let i = 0; i < total; i++) {
      const channel = project || rand() < 0.78 ? 'Extension' : 'Web'
      const b = rand()
      const browser = project
        ? b < 0.86
          ? 'Chrome'
          : 'Edge'
        : b < 0.62
          ? 'Chrome'
          : b < 0.88
            ? 'Firefox'
            : 'Edge'
      const build =
        day >= -12 && rand() < Math.min(0.84, (day + 13) * 0.11)
          ? 2
          : day >= -52 && rand() < 0.82
            ? 1
            : 0
      const version = channel === 'Web' ? 'Web' : versions[project][build]
      const input = project ? (rand() < 0.59 ? 'Tab' : rand() < 0.87 ? 'File' : 'Demo') : ''
      const events = [steps[project][0]]
      const failure = project
        ? input === 'Tab'
          ? 0.145
          : 0.055
        : 0.052 +
          (browser === 'Firefox' ? 0.052 : 0) +
          (version === '1.4.0' && browser === 'Firefox' ? 0.15 : 0)
      let stage = 1,
        reason = '',
        choice = ''
      if (rand() < failure) {
        reason =
          rand() < 0.13
            ? 'engine'
            : project
              ? input === 'Tab'
                ? 'capture'
                : 'decode'
              : rand() < 0.77
                ? 'permission'
                : 'unavailable'
        events.push(project ? 'edit_failed' : 'task_failed')
      } else if (rand() < 0.025) {
        reason = 'unknown'
      } else {
        stage = 2
        events.push(steps[project][1])
        if (project) {
          if (rand() < 0.93) {
            events.push('edit_started')
            stage = 3
            if (rand() < 0.69) {
              events.push('theme_selected')
              choice = ['Blue', 'Green', 'Red', 'Orange'][Math.floor(rand() * 4)]
              if (rand() < 0.24) events.push('theme_selected')
            }
            if (rand() < 0.34) events.push('changes_compared')
            if (rand() < (input === 'File' ? 0.84 : 0.74)) {
              events.push('edit_saved')
              stage = 4
            }
            if (input === 'File' && rand() < 0.51)
              events.push(
                'file_export_requested',
                rand() < 0.95 ? 'file_export_completed' : 'file_export_failed',
              )
          }
          if (stage < 4) reason = 'unknown'
        } else {
          const pro = rand() < 0.39
          if (pro) events.push('details_opened')
          if (pro && rand() < 0.44) events.push('reminder_enabled')
          if (rand() < 0.78 + 0.04 * Math.sin(day * 0.77) + (day >= -29 ? 0.024 : 0)) {
            events.push('task_saved')
            stage = 3
          } else if (rand() < 0.64) {
            events.push('task_closed')
            reason = 'short'
          } else reason = 'unknown'
          if (pro && stage === 3 && rand() < 0.39) events.push('list_exported')
        }
      }
      const time = end + day * DAY + Math.floor(rand() * (DAY - 3600000))
      const id = (Math.imul(list.length + 1, 0x9e3779b1) >>> 0).toString(16).padStart(8, '0')
      const status = !reason
        ? 'Reached goal'
        : reason === 'unknown'
          ? 'Unknown'
          : reason === 'short'
            ? 'Short'
            : 'Error'
      list.push({
        id,
        day,
        time,
        channel,
        browser,
        version,
        input,
        events,
        reason,
        status,
        stage,
        choice,
      })
    }
  }
  // Assign synthetic installations independently of the attempt generator.
  // A returning installation can upgrade but never changes browsers.
  const pools = new Map<string, Map<number, string[]>>()
  const latest = new Map<string, string>()
  const intervals = [0, 0, 0, 1, 1, 1, 2, 3, 5, 7, 7, 10, 14, 21, 28, 30, 45]
  for (const flow of list.sort((a, b) => a.time - b.time)) {
    if (flow.channel !== 'Extension') continue
    const days = pools.get(flow.browser) ?? new Map<number, string[]>()
    pools.set(flow.browser, days)
    if (rand() < 0.68) {
      const gap = intervals[Math.floor(rand() * intervals.length)]
      const previous = days.get(flow.day - gap) ?? []
      for (let tries = 0; tries < 5 && previous.length; tries++) {
        const id = previous[Math.floor(rand() * previous.length)]
        if (versions[project].indexOf(latest.get(id)!) <= versions[project].indexOf(flow.version)) {
          flow.installation = id
          break
        }
      }
    }
    flow.installation ??= 'demo-' + project + '-' + flow.id
    latest.set(flow.installation, flow.version)
    const today = days.get(flow.day) ?? []
    today.push(flow.installation)
    days.set(flow.day, today)
  }
  return list.reverse()
}
