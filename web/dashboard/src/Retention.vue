<script setup lang="ts">
import { computed, ref } from 'vue'
import { ArrowUpRight, CalendarDays, CalendarRange, CalendarCheck2, Repeat2 } from '@lucide/vue'
import { label, number, percent } from './data'
import { metrics, offsets, type RetentionReport } from './retention'
import { Trend } from './chart'
const p = defineProps<{ report: RetentionReport; dark: boolean; goal: string; compact?: boolean }>()
defineEmits<{ open: []; expand: []; day: [day: number] }>()
const icons = [CalendarCheck2, CalendarRange, CalendarDays, Repeat2]
const colors = ['#7054ed', '#0eaf97', '#4485ef']
const enabled = ref([true, true, true])
const lines = computed(() =>
  metrics
    .map((name, i) => ({ name, color: colors[i], values: p.report.trend.map((d) => d.counts[i]) }))
    .filter((_, i) => enabled.value[i]),
)
function toggle(i: number) {
  if (!enabled.value[i] || lines.value.length > 1) enabled.value[i] = !enabled.value[i]
}
function fill(returned: number, eligible: number) {
  return eligible
    ? {
        backgroundColor:
          'color-mix(in srgb, var(--brand) ' +
          Math.min(48, 4 + (150 * returned) / eligible) +
          '%, var(--paper))',
      }
    : {}
}
</script>
<template>
  <section class="card compact" v-if="compact">
    <button class="link" @click="$emit('open')">Active users <ArrowUpRight /></button>
    <div class="summary-metrics">
      <span v-for="(key, i) in metrics" :key="key"
        >{{ key }} <strong>{{ number(report.counts[i]) }}</strong></span
      >
    </div>
    <span class="muted small">{{ label(0) }} UTC</span>
  </section>
  <template v-else>
    <div class="activity-note">
      A browser profile is active when it reaches the goal ({{ goal }}). Counts end on
      {{ label(0) }} UTC.
    </div>
    <section class="stats">
      <article
        class="card kpi"
        :class="'k' + i"
        v-for="(key, i) in [...metrics, 'DAU / MAU']"
        :key="key"
      >
        <div class="row ktitle"><component :is="icons[i]" :size="16" />{{ key }}</div>
        <div class="big">
          {{ i === 3 ? percent(report.counts[0], report.counts[2]) : number(report.counts[i]) }}
        </div>
        <span class="muted small">{{
          ['Last day', 'Last 7 days', 'Last 30 days', 'Daily share of monthly'][i]
        }}</span>
      </article>
    </section>
    <section class="card chart">
      <div class="between wrap">
        <h2>Active users</h2>
        <div class="row legend">
          <button
            v-for="(key, i) in metrics"
            :key="key"
            class="series-switch"
            :aria-pressed="enabled[i]"
            @click="toggle(i)"
          >
            <i :style="{ background: colors[i] }" />{{ key }}
          </button>
        </div>
      </div>
      <Trend
        :series="lines"
        :days="report.trend.map((d) => d.day)"
        :dark="dark"
        @day="$emit('day', $event)"
      />
      <div class="muted small caption">
        Select a day to inspect its successful attempts. Each profile counts once per rolling window.
      </div>
    </section>
    <section class="card retention">
      <div class="between wrap">
        <h2>Retention by first goal</h2>
        <button class="link" v-if="report.trend.length <= 30" @click="$emit('expand')">
          View 90 days for D30 <ArrowUpRight />
        </button>
      </div>
      <p class="muted small">
        Filters apply to the first goal. A return on the exact day counts even after an update or a
        source change.
      </p>
      <div class="scroll" v-if="report.overall.n">
        <table class="heat">
          <thead>
            <tr>
              <th>First goal · UTC</th>
              <th>Installs</th>
              <th v-for="d in offsets" :key="d">D{{ d }}</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="(row, i) in [report.overall, ...report.rows]" :key="i">
              <td>
                {{
                  i === 0
                    ? 'All cohorts'
                    : label(row.start) + (row.end !== row.start ? ' – ' + label(row.end) : '')
                }}
              </td>
              <td>{{ number(row.n) }}</td>
              <td v-for="c in row.cells" :key="c.offset" :style="fill(c.returned, c.eligible)">
                <b>{{ percent(c.returned, c.eligible) }}</b>
                <small v-if="c.eligible">{{ number(c.returned) }} / {{ number(c.eligible) }}</small>
              </td>
            </tr>
          </tbody>
        </table>
      </div>
      <p v-else>No first goals in this segment during the selected period.</p>
      <div v-if="report.overall.n" class="small muted caption">
        Returned / eligible profiles. A dash means no profile has reached that day yet. Partial cohorts
        include only eligible profiles.
      </div>
    </section>
    <section class="card">
      <div class="between wrap">
        <h2>How often profiles return</h2>
        <span class="muted small">Last 30 days · {{ number(report.counts[2]) }} active</span>
      </div>
      <div class="frequency" v-for="(count, i) in report.frequency" :key="i">
        <span>{{ ['1 day', '2–3 days', '4–7 days', '8–30 days'][i] }}</span>
        <div class="track">
          <div
            :style="{ width: (count * 100) / (report.counts[2] || 1) + '%', background: colors[0] }"
          ></div>
        </div>
        <span>{{ number(count) }}</span><em>{{ percent(count, report.counts[2]) }}</em>
      </div>
    </section>
  </template>
</template>
<style scoped>
.compact,
.summary-metrics,
.summary-metrics span {
  display: flex;
  align-items: center;
  gap: 12px;
  flex-wrap: wrap;
}
.compact {
  justify-content: space-between;
  padding: 15px 20px;
}
.summary-metrics {
  gap: clamp(12px, 3vw, 40px);
  font-size: 12px;
  color: var(--muted);
}
.summary-metrics span {
  gap: 6px;
}
.summary-metrics strong {
  font-size: 15px;
  color: var(--ink);
}
.activity-note {
  color: var(--fg);
  font-size: 13px;
  margin-top: -5px;
  line-height: 1.55;
}
.series-switch[aria-pressed='false'] {
  text-decoration: line-through;
  color: var(--muted);
}
.series-switch[aria-pressed='false'] i {
  opacity: 0.35;
}
.k3 {
  --tone: #9560ea;
}
.caption,
.retention p {
  line-height: 1.6;
}
.retention p {
  margin: 8px 0;
}
.caption {
  margin-top: 12px;
}
.heat {
  border-spacing: 4px;
  border-collapse: separate;
}
.heat td,
.heat th {
  border: none;
  border-radius: 6px;
  font-size: 12px;
  padding: 10px 8px;
}
.heat td:not(:first-child),
.heat th:not(:first-child) {
  text-align: center;
}
.heat td:nth-child(n + 3) {
  min-width: 85px;
  background: var(--hover);
}
.heat td small {
  display: block;
  color: var(--fg);
  font-size: 10px;
  margin-top: 3px;
}
.heat tr:first-child td {
  font-weight: 680;
}
.heat tr:first-child td b {
  font-size: 14px;
}
.heat td b {
  font-weight: 590;
}
.frequency {
  display: grid;
  grid-template-columns: 74px 1fr 60px 48px;
  align-items: center;
  gap: 8px;
  font-size: 13px;
  margin-top: 20px;
}
.frequency span:nth-child(3) {
  text-align: right;
}
.frequency em {
  width: auto;
}
@media (max-width: 600px) {
  .compact {
    padding: 14px;
  }
  .summary-metrics {
    gap: 14px;
  }
  .summary-metrics strong {
    font-size: 13px;
  }
  .heat td:first-child,
  .heat th:first-child {
    position: sticky;
    left: 0;
    background: var(--paper);
  }
}
</style>
