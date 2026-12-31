<script setup lang="ts">
import { ref, computed, watch, onMounted, onUnmounted } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import {
  LayoutDashboard,
  Repeat2,
  Activity,
  ListFilter,
  Layers3,
  ChevronsUpDown,
  ChevronDown,
  ChevronRight,
  SlidersHorizontal,
  CalendarDays,
  Download,
  ArrowUpRight,
  BookOpen,
  Moon,
  Sun,
  Check,
  X,
  Menu,
  Search,
  ArrowRight,
  Route,
  ArrowLeft,
  Info,
  PanelLeftClose,
} from '@lucide/vue'
import {
  stamp,
  label,
  number,
  percent,
  versions,
  reasons,
  generate,
  select,
  summary,
  daily,
  group,
  events,
  type Flow,
  type Filters,
} from './data'
import { live, useReport } from './live'
import ProjectIcon from './ProjectIcon.vue'
import { Trend } from './chart'
import Stats from './Stats.vue'
import Retention from './Retention.vue'
import { retention } from './retention'
import LogoutForm from './LogoutForm.vue'
import { isAdditional, title, type Project } from './projects'
import { Settings2 } from '@lucide/vue'
const props = defineProps<{ catalog: Project[] }>()
const config = computed(() => props.catalog.find((p) => p.id === read('project')) ?? props.catalog[0])
const project = computed(() => props.catalog.indexOf(config.value))
const hasExtension = computed(() => config.value.channels.includes('extension'))
const canRetain = computed(() => hasExtension.value || config.value.webRetention)
const sourceRule = computed(() => config.value.events[config.value.steps[0]] ?? {})
const nav = computed(() =>
  [
    { id: 'overview', label: 'Overview', icon: LayoutDashboard },
    { id: 'events', label: 'Events', icon: Activity },
    { id: 'funnels', label: 'Funnels', icon: ListFilter },
    { id: 'retention', label: 'Retention', icon: Repeat2 },
    { id: 'versions', label: 'Versions', icon: Layers3 },
    { id: 'journeys', label: 'Journeys', icon: Route },
  ].filter(
    (n) => (n.id !== 'versions' || hasExtension.value) && (n.id !== 'retention' || canRetain.value),
  ),
)
const route = useRoute(),
  router = useRouter()
const read = (k: string) => (typeof route.query[k] === 'string' ? (route.query[k] as string) : '')
const current = computed(() => nav.value.find((n) => n.id === route.params.page) || nav.value[0])
const page = computed(() => current.value.id)
const goal = computed(() => title(config.value.steps.at(-1)!))
const projectName = computed(() => config.value.name)
const menu = ref(''),
  mobile = ref(false),
  dark = ref(false),
  guide = ref(false)
const toggle = (v: string) => (menu.value = menu.value === v ? '' : v)
function close() {
  mobile.value = false
  menu.value = ''
  guide.value = false
}
function closePanel() {
  if (active.value) {
    if (window.history.state?.back?.startsWith('/journeys')) router.back()
    else move({ flow: '' }, 'journeys', true)
  } else close()
}
function escape(e: KeyboardEvent) {
  if (e.key === 'Escape') closePanel()
}
function outside(e: MouseEvent) {
  if (!(e.target as Element).closest('.popup')) menu.value = ''
}
onMounted(() => {
  window.addEventListener('keydown', escape)
  window.addEventListener('click', outside)
})
onUnmounted(() => {
  window.removeEventListener('keydown', escape)
  window.removeEventListener('click', outside)
})
function move(patch: Record<string, string | number> = {}, target = page.value, replace = false) {
  const query: Record<string, string> = {}
  const next = {
    ...route.query,
    ...(page.value !== target
      ? { flow: '', status: '', event: '', reason: '', stage: '', day: '', offset: '' }
      : {}),
    ...patch,
  }
  for (const [k, v] of Object.entries(next)) if (v !== '' && v != null) query[k] = String(v)
  close()
  router[replace ? 'replace' : 'push']({ path: '/' + target, query })
}
const clearDetails = {
  flow: '',
  status: '',
  event: '',
  reason: '',
  stage: '',
  day: '',
  offset: '',
  choice: '',
}
function drill(patch: Record<string, string | number>) {
  move({ ...clearDetails, ...patch }, 'journeys')
}
function choose(i: number) {
  close()
  router.push({
    path: '/overview',
    query: {
      project: props.catalog[i].id,
      days: read('days') || undefined,
      complete: read('complete') || undefined,
    },
  })
}
const search = ref('')
watch(
  () => route.fullPath,
  (_next, old) => {
    if (!read('flow') && !old.includes('flow=')) window.scrollTo(0, 0)
  },
)
watch(
  [project, page],
  () => {
    search.value = ''
    document.title = current.value.label + ' · ' + projectName.value + ' · Extworks'
  },
  { immediate: true },
)
const span = computed(() =>
  (live && read('days') === '1') || [7, 30, 90].includes(+read('days')) ? +read('days') : 30,
)
const { report, failure, retry, endpoint, includeToday } = useReport(
  page,
  computed(() => config.value.id),
  span,
)
const range = computed(() =>
  live && !report.value
    ? 'UTC'
    : span.value === 1
      ? 'Today · ' + label(0)
      : label(1 - span.value) + ' – ' + label(0) + ', ' + stamp(0).slice(0, 4),
)
const sources = computed(() => (live ? [] : generate(project.value)))
const fields = computed((): Record<keyof Filters, string[]> => ({
  channel: config.value.channels.filter((c) => c !== 'event').map(title),
  browser: live
    ? ['Chrome', 'Firefox', 'Edge', 'Safari', 'Other']
    : project.value
      ? ['Chrome', 'Edge']
      : ['Chrome', 'Firefox', 'Edge'],
  version: live
    ? [...new Set([...(report.value?.available || []), read('version')].filter(Boolean))]
    : [...versions[project.value]].reverse(),
  input: (sourceRule.value.values || []).map((v) => v.charAt(0).toUpperCase() + v.slice(1)),
}))
const titles = { channel: 'Channel', browser: 'Browser', version: 'Version', input: 'Source' }
const filters = computed(() => {
  const f: Filters = {}
  for (const key of Object.keys(fields.value) as (keyof Filters)[])
    if (fields.value[key].includes(read(key))) f[key] = read(key)
  return f
})
const draft = ref<Filters>({})
function openFilters() {
  draft.value = { ...filters.value }
  toggle('filters')
}
const reset = { channel: '', browser: '', version: '', input: '' }
function changeFilters(f: Filters) {
  move({ flow: '', offset: '', ...reset, ...f })
}
const selected = computed(() => select(sources.value, filters.value))
const activity = computed(
  () => report.value?.activity ?? retention(sources.value, filters.value, span.value),
)
const retentionScope = computed(
  () => config.value.webRetention || (hasExtension.value && filters.value.channel !== 'Web'),
)
const data = computed(() => selected.value.filter((f) => f.day > -span.value))
const prior = computed(() =>
  selected.value.filter((f) => f.day <= -span.value && f.day > -span.value * 2),
)
const now = computed(() => report.value?.now ?? summary(data.value)),
  prev = computed(() => report.value?.prev ?? summary(prior.value))
const history = computed(() => report.value?.history ?? daily(data.value, 1 - span.value, span.value))
const prevHistory = computed(
  () => report.value?.previous ?? daily(prior.value, 1 - 2 * span.value, span.value),
)
const compare = computed(() => (!live || !!report.value?.previous) && read('compare') === '1')
const colors = ['#7054ed', '#12b59c', '#f5a43a', '#4585ed', '#e4648c']
const series = computed(() => {
  const items = [
    { name: 'Attempts', color: colors[0], values: history.value.map((d) => d.n), previous: false },
    { name: goal.value, color: colors[1], values: history.value.map((d) => d.g), previous: false },
  ]
  if (compare.value)
    items.push({
      name: 'Prior attempts',
      color: '#9b9fb7',
      previous: true,
      values: prevHistory.value.map((d) => d.n),
    })
  return items
})
const breakdown = computed(() => (sourceRule.value.key ? 'input' : 'browser'))
const mix = computed(() => report.value?.mix ?? group(data.value, breakdown.value))
const donut = computed(() => {
  let sum = 0
  return (
    'conic-gradient(' +
    mix.value
      .map((s, i) => {
        const a = sum
        sum += (s.n * 100) / now.value.n
        return colors[i % colors.length] + ' ' + a + '% ' + sum + '%'
      })
      .join(',') +
    ')'
  )
})
const stages = computed(() =>
  config.value.steps.map((key, i) => {
    const n = report.value?.stages[i]?.n ?? data.value.filter((f) => f.stage > i).length
    const last = report.value?.stages[i]?.last ?? data.value.filter((f) => f.stage === i + 1).length
    return { name: title(key), n, last }
  }),
)
const losses = computed(
  () =>
    report.value?.losses ??
    group(
      data.value.filter((f) => f.reason),
      'reason',
    ),
)
const allEvents = computed(() => report.value?.events ?? events(data.value))
const eventRows = computed(() =>
  allEvents.value.filter((e) =>
    (title(e.key) + e.key).toLowerCase().includes(search.value.trim().toLowerCase()),
  ),
)
const usage = computed(() =>
  allEvents.value.filter(
    (e) => config.value.featureEvents?.includes(e.key) ?? isAdditional(config.value, e.key),
  ),
)
function eligible(key: string) {
  const source = config.value.events[key]?.source
  return source
    ? (report.value?.eligible?.[source.charAt(0).toUpperCase() + source.slice(1)] ??
        data.value.filter((f) => f.input === title(source)).length)
    : now.value.n
}
const eventKey = computed(
  () => allEvents.value.find((e) => e.key === read('focus'))?.key || allEvents.value[0]?.key || '',
)
const eventTrend = computed(() => {
  const k = eventKey.value
  const counts = report.value?.events.find((row) => row.key === k)?.daily ?? Array(span.value).fill(0)
  for (const f of data.value) for (const e of f.events) if (e === k) counts[f.day + span.value - 1]++
  return [{ name: title(k), color: colors[0], values: counts }]
})
const releases = computed(
  () =>
    report.value?.releases ??
    group(
      data.value.filter((f) => f.channel === 'Extension'),
      'version',
    ).sort((a, b) => b.name.localeCompare(a.name)),
)
const verPlots = computed(() =>
  releases.value.map((r, i) => ({
    name: 'v' + r.name,
    color: colors[i % colors.length],
    values: (
      report.value?.versions[r.name] ??
      daily(
        data.value.filter((f) => f.version === r.name),
        1 - span.value,
        span.value,
      )
    ).map((d) => d.metrics[2]),
  })),
)
const verLabel = computed(() =>
  !live && data.value.some((f) => f.version === versions[project.value][2])
    ? 'v' + versions[project.value][2]
    : undefined,
)
const choices = computed(
  () =>
    report.value?.choices ??
    group(
      data.value.filter((f) => f.choice),
      'choice',
    ),
)
const detailLabels = computed(() => ({
  day: read('day') ? label(+read('day')) : '',
  stage: read('stage') ? 'Last step: ' + (stages.value[+read('stage') - 1]?.name || '') : '',
  event: title(read('event')),
  reason: reasons[read('reason')] || title(read('reason')),
  choice: read('choice'),
}))
const journeys = computed(
  () =>
    report.value?.rows ??
    data.value.filter(
      (f) =>
        (!read('choice') || f.choice === read('choice')) &&
        (!read('event') || f.events.includes(read('event'))) &&
        (!read('reason') || f.reason === read('reason')) &&
        (!read('status') || f.status === read('status')) &&
        (!read('day') || f.day === +read('day')) &&
        (!read('stage') || f.stage === +read('stage')),
    ),
)
const total = computed(() => report.value?.total ?? journeys.value.length)
const active = computed(
  () =>
    report.value?.active ?? (read('flow') ? journeys.value.find((f) => f.id === read('flow')) : null),
)
const related = computed(() => {
  if (report.value) return report.value.related
  const installation = active.value?.installation
  return installation
    ? sources.value.filter((f) => f.installation === installation && f.day > -span.value)
    : []
})
const activeDays = computed(
  () => new Set(related.value.filter((f) => f.status === 'Reached goal').map((f) => f.day)).size,
)
function inspectRelated(flow: Flow) {
  move({ ...reset, ...clearDetails, flow: flow.id }, 'journeys', true)
}
const offset = computed(() =>
  live
    ? Math.max(0, Number(read('offset')) || 0)
    : Math.max(0, Math.min(+read('offset') || 0, Math.floor((journeys.value.length - 1) / 12) * 12)),
)
function timeline(f: Flow) {
  if (f.timeline) return f.timeline
  let sec = 0
  return f.events.map((key, i) => {
    if (i) sec++
    return {
      key,
      sec,
      prop:
        key === config.value.dimension
          ? f.choice
          : key.endsWith('_failed')
            ? reasons[f.reason] || ''
            : !i
              ? f.input
              : '',
    }
  })
}
function filterRelease(v: string) {
  move({ ...clearDetails, version: v, channel: 'Extension' }, 'overview')
}
function dayDetail(i: number) {
  drill({
    day: i,
    ...(page.value === 'events' ? { event: eventKey.value } : {}),
    ...(page.value === 'versions' ? { channel: 'Extension' } : {}),
  })
}
function download() {
  if (live) {
    location.assign(endpoint('daily.csv'))
    return
  }
  const cols = ['Date (UTC)', 'Attempts', 'Reached goal', 'Errors', 'Goal rate', 'Error rate']
  const lines = history.value.map((d) => [
    stamp(d.day),
    d.n,
    d.g,
    d.e,
    percent(d.g, d.n),
    percent(d.e, d.n),
  ])
  const blob = new Blob([[cols, ...lines].map((row) => row.join(',')).join('\r\n')], {
    type: 'text/csv',
  })
  const a = document.createElement('a')
  a.href = URL.createObjectURL(blob)
  a.download = projectName.value + '-' + span.value + 'd.csv'
  a.click()
  setTimeout(() => URL.revokeObjectURL(a.href), 1000)
}
</script>
<template>
  <div class="shell" :class="{ dark }">
    <div v-if="mobile" class="shade menuShade" @click="close"></div>
    <aside :class="{ mobile }">
      <div class="brand">
        <svg width="32" height="32" viewBox="0 0 32 32" fill="none" aria-hidden="true">
          <rect width="32" height="32" rx="9" fill="#7054ed" />
          <path
            d="M8 21V15M13.3 23V9M18.7 18V12M24 20V7"
            stroke="white"
            stroke-width="3"
            stroke-linecap="round"
          /></svg
        >Extworks<button class="icon mobileOnly" aria-label="Close menu" @click="close">
          <PanelLeftClose />
        </button>
      </div>
      <div class="popup">
        <button class="project" @click="toggle('project')">
          <ProjectIcon :project="config" />{{ projectName }}<ChevronsUpDown :size="15" class="muted" />
        </button>
        <div v-if="menu === 'project'" class="pop list">
          <button v-for="(n, i) in catalog" :key="n.id" @click="choose(i)">
            <ProjectIcon :project="n" />{{ n.name }} <Check v-if="i === project" :size="15" />
          </button>
        </div>
      </div>
      <div class="sectionLabel">Analytics</div>
      <nav>
        <button
          v-for="n in nav"
          :key="n.id"
          :class="{ selected: page === n.id }"
          @click="move({ ...clearDetails, focus: '' }, n.id)"
        >
          <component :is="n.icon" />{{ n.label }}
        </button>
      </nav>
      <div class="navbottom">
        <button v-if="live" @click="router.push({ path: '/projects', query: { project: config.id } })">
          <Settings2 />Manage projects
        </button>
        <button @click="guide = true"><BookOpen />Metric guide</button>
        <button @click="dark = !dark">
          <component :is="dark ? Sun : Moon" />{{ dark ? 'Light mode' : 'Dark mode' }}
        </button>
        <LogoutForm v-if="live" />
        <div v-else class="demo">
          <div class="row"><i></i>Demo workspace</div>
          <small>Synthetic data · UTC</small>
        </div>
      </div>
    </aside>
    <main>
      <div class="content">
        <header>
          <div class="row">
            <button class="icon mobileOnly" aria-label="Open menu" @click="mobile = true">
              <Menu />
            </button>
            <h1>{{ current.label }}</h1>
          </div>
          <div class="tools row">
            <div class="popup">
              <button class="btn" @click="toggle('range')">
                <CalendarDays />{{ range }}<ChevronDown :size="14" />
              </button>
              <div class="pop dates list" v-if="menu === 'range'">
                <button v-if="live" @click="move({ ...clearDetails, days: 1, complete: '' })">
                  Today<Check v-if="span === 1" :size="15" />
                </button>
                <button v-for="d in [7, 30, 90]" :key="d" @click="move({ ...clearDetails, days: d })">
                  Last {{ d }} days<Check v-if="span === d" :size="15" />
                </button>
              </div>
            </div>
            <div class="popup">
              <button class="btn" @click="openFilters">
                <SlidersHorizontal />Filters
                <b v-if="Object.keys(filters).length">{{ Object.keys(filters).length }}</b>
              </button>
              <div class="pop filters" v-if="menu === 'filters'">
                <h3>Filter report</h3>
                <template v-for="(opts, k) in fields" :key="k">
                  <label v-if="opts.length > 1"
                    >{{ titles[k] }}
                    <select v-model="draft[k]">
                      <option :value="undefined">All</option>
                      <option v-for="o in opts" :key="o">{{ o }}</option>
                    </select>
                  </label>
                </template>
                <div class="between">
                  <button class="link" @click="changeFilters({})">Reset</button
                  ><button class="btn primary" @click="changeFilters(draft)">Apply filters</button>
                </div>
              </div>
            </div>
            <button
              v-if="page === 'overview'"
              class="btn icon"
              title="Export daily totals as CSV"
              aria-label="Export daily totals as CSV"
              @click="download"
            >
              <Download />
            </button>
          </div>
        </header>
        <div class="mobileProject mobileOnly">
          <ProjectIcon :project="config" />{{ projectName }} ·
          {{ live ? 'Reported activity' : 'Demo data' }}
        </div>
        <div v-if="Object.keys(filters).length" class="row wrap">
          <button
            class="chip"
            v-for="(v, k) in filters"
            :key="k"
            @click="move({ [k]: '', flow: '', offset: '' })"
          >
            {{ titles[k] }} · {{ v }}<X :size="13" />
          </button>
          <button class="link" @click="changeFilters({})">Clear all</button>
        </div>
        <p v-if="live && report" class="muted small">
          <strong v-if="includeToday">{{ failure || 'Live · Today so far' }}</strong>
          <strong v-else>Complete days</strong> · UTC ·
          {{ report.since ? 'First available event ' + report.since : 'No attempt events received' }} ·
          {{ report.now.pending }} pending
          <span v-if="report.since && report.since > stamp(1 - span)"> · Partial period</span>
          <span v-if="!includeToday && !report.previous"> · No baseline</span>
          <template v-if="span > 1">
            ·
            <button class="link" @click="move({ ...clearDetails, complete: includeToday ? '1' : '' })">
              {{ includeToday ? 'Use complete days' : 'Include today' }}
            </button>
          </template>
        </p>
        <section v-if="report?.anonymous?.length" class="card">
          <h2>Event-only sources</h2>
          <p class="muted small">Top 100 groups by volume. Excluded from attempts and retention.</p>
          <div class="scroll">
            <table>
              <thead>
                <tr>
                  <th>Event</th>
                  <th>Browser</th>
                  <th>Version</th>
                  <th>Count</th>
                </tr>
              </thead>
              <tbody>
                <tr
                  v-for="row in report.anonymous"
                  :key="[row.name, row.browser, row.version].join('/')"
                >
                  <td>{{ row.name }}</td>
                  <td>{{ row.browser }}</td>
                  <td>{{ row.version || '—' }}</td>
                  <td>{{ number(row.count) }}</td>
                </tr>
              </tbody>
            </table>
          </div>
        </section>
        <section v-if="live && !report" class="card empty" role="status">
          {{ failure || 'Loading report…' }}
          <button v-if="failure" class="link" @click="retry++">Retry</button>
        </section>
        <template v-else-if="page === 'retention'">
          <section v-if="!retentionScope" class="card empty">
            Web attempts have no installation ID.
            <button class="link" @click="move({ channel: 'Extension' })">Show extension</button>
          </section>
          <Retention
            v-else
            :report="activity"
            :goal="goal"
            :dark="dark"
            @expand="move({ days: 90 })"
            @day="
              drill({
                channel: config.webRetention ? read('channel') : 'Extension',
                status: 'Reached goal',
                day: $event,
              })
            "
          />
        </template>
        <section v-else-if="!now.n" class="card empty">
          No attempts match these filters.<button class="link" @click="changeFilters({})">
            Reset filters
          </button>
        </section>
        <template v-else>
          <template v-if="page === 'overview'">
            <Stats :partial="includeToday" :now="now" :prev="prev" :goal="goal" :days="history" />
            <Retention
              v-if="retentionScope"
              compact
              :report="activity"
              :goal="goal"
              :dark="dark"
              @open="move({}, 'retention')"
            />
            <section class="card chart">
              <div class="between wrap">
                <h2>Activity over time</h2>
                <div class="row legend wrap">
                  <span v-for="s in series" :key="s.name"
                    ><i :style="{ background: s.color }" />{{ s.name }}</span
                  >
                  <button
                    class="compare"
                    v-if="!live || report?.previous"
                    :aria-pressed="compare"
                    @click="move({ compare: compare ? '' : 1 })"
                  >
                    <i></i>Compare
                  </button>
                </div>
              </div>
              <Trend
                :days="history.map((d) => d.day)"
                :release="verLabel"
                :series="series"
                :dark="dark"
                @day="dayDetail"
              />
            </section>
          </template>
          <div
            v-if="page === 'overview' || page === 'funnels'"
            class="grid"
            :class="{ single: page === 'funnels' }"
          >
            <section class="card funnel">
              <div class="between">
                <h2>Conversion funnel</h2>
                <button v-if="page === 'overview'" class="link" @click="move({}, 'funnels')">
                  View funnel<ArrowUpRight /></button
                ><span v-else class="small muted">30 min window</span>
              </div>
              <div class="fsteps">
                <button
                  v-for="(s, i) in stages"
                  :key="s.name"
                  @click="page === 'overview' ? move({}, 'funnels') : drill({ stage: i + 1 })"
                >
                  <div class="between">
                    <span class="row"
                      ><b>{{ i + 1 }}</b
                      >{{ s.name }}</span
                    ><span class="numbers"
                      >{{ number(s.n) }} <em>{{ percent(s.n, now.n) }}</em></span
                    >
                  </div>
                  <div class="track">
                    <div
                      :style="{
                        width: (100 * s.n) / now.n + '%',
                        background: ['#a697fb', '#8b74f6', '#7154ed', '#5035cb'][Math.min(i, 3)],
                      }"
                    ></div>
                  </div>
                  <div v-if="page === 'funnels'" class="between muted small">
                    <span>{{
                      i ? percent(s.n, stages[i - 1].n) + ' of previous step' : 'All attempts'
                    }}</span>
                    <span class="link"
                      >{{ number(s.last) }} {{ i === stages.length - 1 ? 'reached goal' : 'ended here' }}
                      <ChevronRight
                    /></span>
                  </div>
                </button>
              </div>
            </section>
            <section v-if="page === 'overview'" class="card">
              <div class="between">
                <h2>{{ sourceRule.key ? 'Source' : 'Browser' }} breakdown</h2>
                <span class="muted small">Attempts</span>
              </div>
              <div class="mix">
                <div class="ring" :style="{ background: donut }">
                  <div>
                    <strong>{{ number(now.n) }}</strong><span>Attempts</span>
                  </div>
                </div>
                <div class="parts">
                  <button v-for="(s, i) in mix" :key="s.name" @click="move({ [breakdown]: s.name })">
                    <i :style="{ background: colors[i % colors.length] }"></i>{{ s.name
                    }}<span>{{ percent(s.n, now.n) }}</span>
                  </button>
                </div>
              </div>
            </section>
            <section v-else class="card">
              <div class="between wrap">
                <h2>Why attempts ended early</h2>
                <span class="muted small">{{ number(now.n - now.g) }} without a goal</span>
              </div>
              <div v-if="!losses.length" class="empty">
                {{
                  report?.now.pending
                    ? 'Waiting for pending attempts.'
                    : 'All attempts reached the goal.'
                }}
              </div>
              <button
                class="listrow"
                v-for="s in losses"
                :key="s.name"
                @click="drill({ reason: s.name })"
              >
                <span>{{ reasons[s.name] || title(s.name) }}</span><strong>{{ number(s.n) }}</strong
                ><em>{{ percent(s.n, now.n - now.g) }}</em
                ><ChevronRight />
              </button>
            </section>
          </div>
          <section v-if="page === 'overview' && config.featureEvents?.length !== 0" class="card">
            <div class="between">
              <h2>Feature usage</h2>
              <button class="link" @click="move({}, 'events')">All events <ArrowUpRight /></button>
            </div>
            <button
              class="listrow"
              v-for="e in usage"
              :key="e.key"
              @click="move({ focus: e.key }, 'events')"
            >
              <span
                >{{ title(e.key)
                }}{{
                  config.events[e.key]?.source ? ' · ' + config.events[e.key].source + ' only' : ''
                }}</span
              ><strong>{{ number(e.reach) }}</strong
              ><em>{{ percent(e.reach, eligible(e.key)) }}</em
              ><ChevronRight />
            </button>
            <p v-if="!usage.length" class="muted">No feature events match this period and filters.</p>
          </section>
          <template v-if="page === 'events'">
            <section class="card chart">
              <div class="between wrap">
                <h2>Daily event count</h2>
                <select
                  aria-label="Event"
                  :value="eventKey"
                  @change="move({ focus: ($event.target as HTMLSelectElement).value })"
                >
                  <option v-for="e in allEvents" :key="e.key" :value="e.key">{{ title(e.key) }}</option>
                </select>
              </div>
              <Trend
                :days="history.map((d) => d.day)"
                :series="eventTrend"
                :dark="dark"
                @day="dayDetail"
              />
            </section>
            <section v-if="eventKey === config.dimension" class="card">
              <div class="between wrap">
                <h2>Property values</h2>
                <span class="muted small">Attempts with a value</span>
              </div>
              <button
                class="listrow"
                v-for="s in choices"
                :key="s.name"
                @click="drill({ choice: s.name })"
              >
                <span>{{ s.name }}</span><strong>{{ number(s.n) }}</strong
                ><em>{{
                  percent(s.n, allEvents.find((e) => e.key === config.dimension)?.reach || 0)
                }}</em
                ><ChevronRight />
              </button>
            </section>
            <section class="card">
              <div class="between wrap">
                <h2>Events</h2>
                <label class="find"
                  ><Search :size="15" /><input type="search" placeholder="Find event" v-model="search"
                /></label>
              </div>
              <div class="scroll">
                <table>
                  <thead>
                    <tr>
                      <th>Event</th>
                      <th>Count</th>
                      <th>Attempts</th>
                      <th>Reach</th>
                      <th></th>
                    </tr>
                  </thead>
                  <tbody>
                    <tr v-for="e in eventRows" :key="e.key" :class="{ focused: e.key === eventKey }">
                      <td>
                        <button class="link textleft" @click="move({ focus: e.key })">
                          {{ title(e.key) }}</button><code>{{ e.key }}</code>
                      </td>
                      <td>{{ number(e.count) }}</td>
                      <td>{{ number(e.reach) }}</td>
                      <td>
                        {{ percent(e.reach, eligible(e.key))
                        }}{{ config.events[e.key]?.source ? ' of ' + config.events[e.key].source : '' }}
                      </td>
                      <td>
                        <button class="link" @click="drill({ event: e.key })">
                          Journeys<ChevronRight />
                        </button>
                      </td>
                    </tr>
                  </tbody>
                </table>
              </div>
              <p v-if="!eventRows.length" class="muted">No matching events.</p>
            </section>
          </template>
          <template v-if="page === 'versions'">
            <section class="card chart" v-if="releases.length">
              <div class="between wrap">
                <h2>Goal rate by version</h2>
                <div class="row legend">
                  <span v-for="s in verPlots" :key="s.name"
                    ><i :style="{ background: s.color }"></i>{{ s.name }}</span
                  >
                </div>
              </div>
              <Trend
                :days="history.map((d) => d.day)"
                :series="verPlots"
                rate
                :dark="dark"
                @day="dayDetail"
              />
            </section>
            <section class="card">
              <div class="between wrap">
                <h2>Extension versions</h2>
                <span class="muted small">Web attempts excluded</span>
              </div>
              <div class="scroll" v-if="releases.length">
                <table>
                  <thead>
                    <tr>
                      <th>Release</th>
                      <th>Attempts</th>
                      <th>Goal rate</th>
                      <th>Errors</th>
                      <th>Error rate</th>
                      <th></th>
                    </tr>
                  </thead>
                  <tbody>
                    <tr v-for="v in releases" :key="v.name">
                      <td>
                        <button class="link" @click="filterRelease(v.name)">v{{ v.name }}</button>
                      </td>
                      <td>{{ number(v.n) }}</td>
                      <td>{{ v.metrics[2] === null ? '—' : v.metrics[2].toFixed(1) + '%' }}</td>
                      <td>{{ number(v.e) }}</td>
                      <td>{{ v.metrics[3] === null ? '—' : v.metrics[3].toFixed(1) + '%' }}</td>
                      <td>
                        <button class="link" @click="drill({ version: v.name, status: 'Error' })">
                          Inspect errors<ArrowUpRight />
                        </button>
                      </td>
                    </tr>
                  </tbody>
                </table>
              </div>
              <p v-else>
                No extension attempts.
                <button class="link" @click="changeFilters({})">Clear filters</button>
              </p>
            </section>
          </template>
          <section class="card" v-if="page === 'journeys'">
            <div class="between wrap">
              <h2>
                Attempt log <span class="muted">{{ number(total) }}</span>
              </h2>
              <select
                aria-label="Outcome"
                :value="read('status')"
                @change="move({ status: ($event.target as HTMLSelectElement).value, offset: '' })"
              >
                <option value="">All outcomes</option>
                <option>Reached goal</option>
                <option>Error</option>
                <option v-if="config.stop">Short</option>
                <option>Unknown</option>
                <option v-if="live">Pending</option>
              </select>
            </div>
            <div class="row wrap" v-if="Object.values(detailLabels).some(Boolean)">
              <template v-for="(v, k) in detailLabels" :key="k"
                ><button class="chip" v-if="v" @click="move({ [k]: '', offset: '' })">
                  {{ v }}<X :size="13" /></button
              ></template>
            </div>
            <div class="scroll">
              <table>
                <thead>
                  <tr>
                    <th>Start · UTC</th>
                    <th>{{ sourceRule.key ? 'Source' : 'Channel' }}</th>
                    <th>Browser</th>
                    <th>Version</th>
                    <th>Outcome</th>
                    <th>Steps</th>
                    <th></th>
                  </tr>
                </thead>
                <tbody>
                  <tr
                    v-for="f in live ? journeys : journeys.slice(offset, offset + 12)"
                    :key="f.id"
                    @click="move({ flow: f.id })"
                    class="clickable"
                  >
                    <td>
                      <button class="link">
                        {{ label(f.day) }} · {{ new Date(f.time).toISOString().slice(11, 19) }}
                      </button>
                    </td>
                    <td>{{ f.input || f.channel }}</td>
                    <td>{{ f.browser }}</td>
                    <td>{{ !f.version || f.version === 'Web' ? '—' : f.version }}</td>
                    <td>
                      <span
                        class="pill"
                        :class="{ bad: f.status === 'Error', good: f.status === 'Reached goal' }"
                        >{{ f.status }}</span
                      >
                    </td>
                    <td>{{ f.timeline?.length ?? f.events.length }}</td>
                    <td><ChevronRight :size="15" /></td>
                  </tr>
                </tbody>
              </table>
            </div>
            <div v-if="total" class="between">
              <span class="muted small"
                >{{ number(offset + 1) }}–{{ number(Math.min(offset + 12, total)) }} of
                {{ number(total) }}</span
              >
              <div class="row">
                <button
                  class="btn icon"
                  aria-label="Previous attempts"
                  :disabled="!offset"
                  @click="move({ offset: offset - 12 })"
                >
                  <ArrowLeft /></button
                ><button
                  class="btn icon"
                  aria-label="Next attempts"
                  :disabled="offset + 12 >= total"
                  @click="move({ offset: offset + 12 })"
                >
                  <ArrowRight />
                </button>
              </div>
            </div>
            <p v-else class="empty">
              No attempts match this selection.
              <button class="link" @click="move(clearDetails)">Clear selection</button>
            </p>
          </section>
        </template>
        <footer>
          <span>{{ projectName }} · UTC<span v-if="!live"> · Synthetic data</span></span
          ><button class="link" @click="guide = true"><Info />How metrics are calculated</button>
        </footer>
      </div>
    </main>
    <div class="shade" v-if="active || guide" @click.self="closePanel">
      <section
        class="drawer"
        role="dialog"
        aria-modal="true"
        :aria-label="active ? 'Attempt details' : 'Metric guide'"
      >
        <div class="between">
          <h2>{{ active ? 'Attempt details' : 'Metric guide' }}</h2>
          <button class="icon" aria-label="Close" @click="closePanel"><X /></button>
        </div>
        <template v-if="active">
          <p class="muted">
            #{{ active.id }} ·
            {{ new Date(active.time).toISOString().slice(0, 19).replace('T', ' ') }} UTC
          </p>
          <h3>{{ projectName }}</h3>
          <p>
            {{ active.browser }} · {{ active.channel }}
            {{ !active.version || active.version === 'Web' ? '' : 'v' + active.version }}
          </p>
          <p>
            {{ active.status }}
            {{ active.reason ? ' · ' + (reasons[active.reason] || title(active.reason)) : '' }}
          </p>
          <hr />
          <div class="timeline" v-for="(step, i) in timeline(active)" :key="i">
            <small>+{{ step.sec }}s</small><i></i>
            <div>
              <b>{{ title(step.key) }}</b><code>{{ step.key }}</code
              ><span>{{ step.prop }}</span>
            </div>
          </div>
          <template v-if="active.installation || related.length">
            <hr />
            <h3>Browser history</h3>
            <p class="muted small">
              {{ span === 1 ? 'Today' : 'Last ' + span + ' days' }} · {{ activeDays }} active days ·
              {{ related.length }} attempts across all releases and sources
            </p>
            <button
              v-for="f in related"
              :key="f.id"
              class="listrow"
              :disabled="active.id === f.id"
              @click="inspectRelated(f)"
            >
              <span
                >{{ label(f.day) }} · {{ new Date(f.time).toISOString().slice(11, 16)
                }}<code>{{ f.version ? 'v' + f.version : f.channel }} {{ f.input }}</code></span
              >
              <span>{{ f.status }}</span>
              <ChevronRight :size="14" />
            </button>
          </template>
        </template>
        <template v-else>
          <p>
            <span v-if="!live">Demo data ends on December 30, 2026.</span> All dates are UTC. Each report
            groups events by the day the attempt started.
            <template v-if="live"
              >Live reports include today and check for updates every five seconds while visible. Use
              complete days to compare periods.</template
            >
          </p>
          <h3>Attempts</h3>
          <p>
            Each attempt starts with {{ title(config.steps[0]) }}. One browser can start multiple
            attempts.
          </p>
          <h3>Goal rate</h3>
          <p>Share of attempts completing the funnel through {{ goal }} within 30 minutes.</p>
          <h3>Error rate</h3>
          <p>
            Share of attempts with an explicit failure before the goal. Missing steps are marked unknown
            once the window closes.
          </p>
          <h3>Changes</h3>
          <p>
            Totals show relative change from the previous {{ span }} days. Rates show percentage point
            changes (pp).
          </p>
          <h3>Reach</h3>
          <p>Share of eligible attempts that contained the event at least once.</p>
          <template v-if="canRetain"
            ><h3>Active users</h3>
            <p>
              DAU, WAU and MAU count distinct IDs that reached a goal in the last 1, 7 and 30 UTC days. A
              person can have multiple browser profiles. Anonymous attempts are excluded.
            </p>
            <h3>Retention</h3>
            <p>
              D7 means another goal exactly seven UTC dates after the first observed goal. Only profiles
              whose return day has ended count.
            </p></template
          >
        </template>
      </section>
    </div>
  </div>
</template>
