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
  FileCode2,
  Cable,
  Moon,
  Sun,
  Check,
  X,
  Menu,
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
  errorBreakdown,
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
import ProjectFunnels from './ProjectFunnels.vue'
import EventReport from './EventReport.vue'
import Retention from './Retention.vue'
import { retention } from './retention'
import LogoutForm from './LogoutForm.vue'
import { generate, versions } from './demo'
import { eventLabel, reasonLabel, isAdditional, title, type Project } from './projects'
import { Settings2 } from '@lucide/vue'
const props = defineProps<{ catalog: Project[] }>()
const primary = computed(() => props.catalog.find((p) => p.id === read('project')) ?? props.catalog[0])
const project = computed(() => props.catalog.indexOf(primary.value))
const funnel = computed(() => primary.value.funnels?.find((f) => f.id === read('funnel')))
const config = computed<Project>(() => {
  const p = primary.value
  if (!funnel.value) return p
  const f = funnel.value
  return {
    ...p,
    steps: f.steps,
    allTime: f.allTime,
    error: f.error ?? '',
    stop: f.stop ?? '',
    channels: f.allTime ? ['web'] : p.channels,
    webRetention: false,
    dimension: f.dimension,
    featureEvents: f.featureEvents,
    errorReasons: f.errorReasons,
  }
})
const hasExtension = computed(() => config.value.channels.includes('extension'))
const canRetain = computed(() => !funnel.value && (hasExtension.value || config.value.webRetention))
const sourceRule = computed(() => {
  const rule = config.value.events[config.value.steps[0]] ?? {}
  if (funnel.value && !rule.key && rule.source) return { key: 'source', values: [rule.source] }
  return rule
})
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
const eventName = (key: string) => eventLabel(config.value, key)
const errorName = (key: string, failure = true) => reasonLabel(config.value, key, failure)
const goal = computed(() => eventName(config.value.steps.at(-1)!))
const allTime = computed(() => !!config.value.allTime)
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
function openFunnel(id: string, target: string, patch: Record<string, string | number> = {}) {
  move(
    {
      ...clearDetails,
      ...(id !== read('funnel') ? { input: '' } : {}),
      focus: '',
      funnel: id,
      ...patch,
    },
    target,
  )
}
watch(
  () => route.fullPath,
  (_next, old) => {
    if (page.value === 'events' && old.startsWith('/events')) return
    if (!read('flow') && !old.includes('flow=')) window.scrollTo(0, 0)
  },
)
watch(
  [project, page],
  () => {
    document.title = current.value.label + ' · ' + projectName.value + ' · Extworks'
  },
  { immediate: true },
)
const span = computed(() =>
  allTime.value
    ? 0
    : (live && read('days') === '1') || [7, 30, 90].includes(+read('days'))
      ? +read('days')
      : 30,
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
    ? [
        ...new Set(
          [
            ...(report.value?.available || []),
            ...(report.value?.anonymous ?? []).flatMap((e) => e.breakdown.map((b) => b.version)),
            read('version'),
          ].filter(Boolean),
        ),
      ]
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
    return { name: eventName(key), n, last }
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
const errorGroups = computed(() =>
  errorBreakdown(config.value.errorReasons, losses.value, report.value?.now ?? now.value, allTime.value),
)
const allEvents = computed(() => report.value?.events ?? events(data.value, span.value))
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
  event: eventName(read('event')),
  reason: errorName(
    read('reason'),
    read('status') === 'Error' || !!losses.value.find((s) => s.name === read('reason'))?.e,
  ),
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
          : key === config.value.error
            ? f.reason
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
          @click="
            n.id === 'funnels' && funnel
              ? openFunnel('', 'funnels')
              : move({ ...clearDetails, focus: '' }, n.id)
          "
        >
          <component :is="n.icon" />{{ n.label }}
        </button>
      </nav>
      <div class="navbottom">
        <button v-if="live" @click="router.push({ path: '/projects', query: { project: config.id } })">
          <Settings2 />Manage projects
        </button>
        <button @click="guide = true"><BookOpen />Metric guide</button>
        <a v-if="live" href="/admin/docs" target="_blank" rel="noopener"><FileCode2 />API docs</a>
        <a v-if="live" href="/admin/docs/mcp" target="_blank" rel="noopener"><Cable />MCP docs</a>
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
            <div v-if="!allTime" class="popup">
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
        <div v-if="funnel" class="row wrap">
          <button class="link" @click="openFunnel('', 'funnels')"><ArrowLeft /> All funnels</button>
          <strong>{{ funnel.name }}</strong>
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
          <strong v-if="allTime">{{ failure || 'All time' }}</strong>
          <strong v-else-if="includeToday">{{ failure || 'Live · Today so far' }}</strong>
          <strong v-else>Complete days</strong> · UTC ·
          {{ report.since ? 'First attempt event ' + report.since : 'No attempt events received' }}
          · {{ report.now.pending }} pending
          <span v-if="allTime"> · Rates include all starts</span>
          <span v-else-if="report.since && report.since > stamp(1 - span)"> · Partial period</span>
          <span v-if="!includeToday && !report.previous"> · No baseline</span>
          <template v-if="span > 1">
            ·
            <button class="link" @click="move({ ...clearDetails, complete: includeToday ? '1' : '' })">
              {{ includeToday ? 'Use complete days' : 'Include today' }}
            </button>
          </template>
        </p>
        <ProjectFunnels
          v-if="report?.funnels?.length && (page === 'funnels' || page === 'overview')"
          :project="primary"
          :summaries="report.funnels"
          :main="{ id: '', now: report.now, stages: report.stages, losses: report.losses }"
          :compact="page === 'overview'"
          @open="openFunnel"
        />
        <section v-if="live && !report" class="card empty" role="status">
          {{ failure || 'Loading report…' }}
          <button v-if="failure" class="link" @click="retry++">Retry</button>
        </section>
        <template v-else-if="page === 'funnels' && report?.funnels?.length">
          <!-- The project grid above already contains every funnel, including those with no starts. -->
        </template>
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
        <EventReport
          v-else-if="page === 'events' && (allEvents.length || report?.anonymous?.length)"
          :events="allEvents"
          :anonymous="report?.anonymous ?? []"
          :days="history.map((d) => d.day)"
          :focus="read('focus')"
          :dark="dark"
          :colors="colors"
          :config="config"
          :choices="choices"
          :eligible="eligible"
          @focus="move({ focus: $event })"
          @drill="drill"
        />
        <section v-else-if="page === 'events'" class="card empty">
          No events match these filters.<button class="link" @click="changeFilters({})">
            Reset filters
          </button>
        </section>
        <section v-else-if="!now.n" class="card empty">
          No attempts match these filters.<button class="link" @click="changeFilters({})">
            Reset filters
          </button>
        </section>
        <template v-else>
          <template v-if="page === 'overview'">
            <h2 v-if="report?.funnels?.length">{{ goal }}</h2>
            <Stats
              :partial="includeToday"
              :now="now"
              :prev="prev"
              :goal="goal"
              :days="allTime ? [] : history"
              :pending="allTime && !config.error ? report?.now.pending : undefined"
            />
            <section v-if="errorGroups.length" class="card error-breakdown" aria-label="Error breakdown">
              <details v-for="group in errorGroups" :key="group.label">
                <summary>
                  {{ group.label }} <strong>{{ group.rate }}</strong>
                  <span class="muted">({{ number(group.count) }})</span>
                </summary>
                <p v-if="!group.count" class="muted small">No matching errors.</p>
                <button
                  v-for="row in group.rows"
                  :key="row.name"
                  class="listrow"
                  @click="drill({ status: 'Error', reason: row.name })"
                >
                  <span>{{ errorName(row.name) }}</span>
                  <strong>{{ number(row.e) }}</strong>
                  <ChevronRight :size="14" />
                </button>
              </details>
            </section>
            <Retention
              v-if="retentionScope"
              compact
              :report="activity"
              :goal="goal"
              :dark="dark"
              @open="move({}, 'retention')"
            />
            <section v-if="!allTime" class="card chart">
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
                ><span v-else-if="!allTime" class="small muted">30 min window</span>
              </div>
              <div class="fsteps">
                <button
                  v-for="(s, i) in stages"
                  :key="config.steps[i]"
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
                      >{{ number(s.last) }}
                      {{
                        i === stages.length - 1
                          ? 'reached goal'
                          : allTime
                            ? 'at this step'
                            : 'ended here'
                      }}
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
                <span>{{ errorName(s.name, !!s.e) }}</span><strong>{{ number(s.n) }}</strong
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
                >{{ eventName(e.key)
                }}{{
                  config.events[e.key]?.source ? ' · ' + config.events[e.key].source + ' only' : ''
                }}</span
              ><strong>{{ number(e.reach) }}</strong
              ><em>{{ percent(e.reach, eligible(e.key)) }}</em
              ><ChevronRight />
            </button>
            <p v-if="!usage.length" class="muted">No feature events match this period and filters.</p>
          </section>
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
            {{ active.reason ? ' · ' + errorName(active.reason, active.status === 'Error') : '' }}
          </p>
          <hr />
          <div class="timeline" v-for="(step, i) in timeline(active)" :key="i">
            <small>{{ allTime ? '' : '+' + step.sec + 's' }}</small><i></i>
            <div>
              <b>{{ eventName(step.key) }}</b><code>{{ step.key }}</code
              ><span>{{ step.key === config.error ? errorName(step.prop || 'other') : step.prop }}</span>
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
            <span v-if="!live">Demo data ends on December 30, 2026.</span> All dates are UTC. Attempt
            events use the day the attempt started. Event-only counts use the day each event occurred.
            <template v-if="live"
              >Live reports include today and check for updates every five seconds while
              visible.</template
            >
          </p>
          <h3>Attempts</h3>
          <p>
            Each attempt starts with {{ eventName(config.steps[0]) }}. One browser can start multiple
            attempts.
          </p>
          <h3>Goal rate</h3>
          <p v-if="allTime">
            Share of all starts that reached {{ goal }}. Pending attempts can still complete at any time.
          </p>
          <p v-else>
            Share of non-pending attempts completing the funnel through {{ goal }} within 30 minutes.
          </p>
          <template v-if="config.error">
            <h3>Error rate</h3>
            <p>
              Share of {{ allTime ? 'all' : 'non-pending' }} attempts with an explicit failure before the
              goal.
              <template v-if="!allTime"
                >Missing steps are marked unknown once the window closes.</template
              >
              <template v-if="errorGroups.length">
                Categories are defined in project settings. Each category uses the same denominator as
                the overall error rate.
              </template>
            </p>
          </template>
          <template v-if="!allTime">
            <h3>Changes</h3>
            <p>
              Totals show relative change from the previous {{ span }} days. Rates show percentage point
              changes (pp).
            </p>
          </template>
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
