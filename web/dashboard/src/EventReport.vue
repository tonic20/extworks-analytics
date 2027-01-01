<script setup lang="ts">
import { computed, ref } from 'vue'
import { ChevronRight, Search, X } from '@lucide/vue'
import { Trend } from './chart'
import { number, percent, type events } from './data'
import type { EventOnly } from './live'
import { eventLabel, title, type Project } from './projects'

const p = defineProps<{
  events: ReturnType<typeof events>
  anonymous: EventOnly[]
  days: number[]
  focus: string
  colors: string[]
  dark: boolean
  config: Project
  eligible: (key: string) => number
  choices: { name: string; n: number }[]
}>()
const emit = defineEmits<{
  focus: [ids: string]
  drill: [filters: Record<string, string | number>]
}>()

// A name can be registered for both attempts and standalone delivery.
const rows = computed(() =>
  [
    ...p.events.map((e) => ({ ...e, id: e.key, name: eventLabel(p.config, e.key), breakdown: null })),
    ...p.anonymous.map((e) => ({
      id: 'only:' + e.name,
      key: e.name,
      name: eventLabel(p.config, e.name) + ' · Event-only',
      daily: p.days.map((_, i) => e.daily[i] ?? 0),
      count: e.count,
      reach: null,
      breakdown: e.breakdown,
    })),
  ].sort((a, b) => b.count - a.count),
)
const search = ref('')
const visible = computed(() =>
  rows.value.filter((e) =>
    (e.name + ' ' + e.key).toLowerCase().includes(search.value.trim().toLowerCase()),
  ),
)
const selected = computed(() => {
  const available = new Map(rows.value.map((e) => [e.id, e]))
  const matches = [...new Set(p.focus.split(','))].flatMap((id) => available.get(id) ?? [])
  return matches.length ? matches : rows.value.slice(0, 1)
})
const series = computed(() =>
  selected.value.map((e, i) => ({
    name: e.name,
    values: e.daily,
    color: p.colors[i] ?? `hsl(${(i * 137.5) % 360}, 65%, 51%)`,
  })),
)
const dimension = computed(() => selected.value.find((e) => e.id === p.config.dimension))
function toggle(id: string) {
  const ids = new Set(selected.value.map((e) => e.id))
  if (!ids.delete(id)) ids.add(id)
  if (ids.size) emit('focus', [...ids].join(','))
}
function addEvent(event: Event) {
  const select = event.target as HTMLSelectElement
  toggle(select.value)
  select.value = ''
}
function dayDetail(day: number) {
  const [event] = selected.value
  if (selected.value.length === 1 && event.reach !== null) emit('drill', { day, event: event.key })
}
</script>

<template>
  <section class="card chart">
    <div class="between wrap">
      <h2>Daily event count</h2>
      <select aria-label="Add event" @change="addEvent">
        <option value="" selected disabled>Add event…</option>
        <option v-for="e in rows" :key="e.id" :value="e.id" :disabled="selected.includes(e)">
          {{ e.name }}
        </option>
      </select>
    </div>
    <div class="row wrap legend" aria-label="Selected events">
      <span v-for="(e, i) in selected" :key="e.id">
        <i :style="{ background: series[i].color }"></i>{{ e.name }}
        <strong>{{ number(e.count) }}</strong>
        <button v-if="selected.length > 1" :aria-label="'Remove ' + e.name" @click="toggle(e.id)">
          <X :size="14" />
        </button>
      </span>
    </div>
    <Trend :days="days" :series="series" :dark="dark" @day="dayDetail" />
  </section>
  <section v-if="dimension" class="card">
    <div class="between wrap">
      <h2>Property values</h2>
      <span class="muted small">{{ dimension.name }} · Attempts with a value</span>
    </div>
    <button
      class="listrow"
      v-for="s in choices"
      :key="s.name"
      @click="emit('drill', { choice: s.name })"
    >
      <span>{{ s.name }}</span><strong>{{ number(s.n) }}</strong>
      <em>{{ percent(s.n, dimension.reach ?? 0) }}</em><ChevronRight />
    </button>
  </section>
  <section class="card">
    <div class="between wrap">
      <h2>Events</h2>
      <label class="find"
        ><Search :size="15" /><input type="search" placeholder="Find event" v-model="search"
      /></label>
    </div>
    <p class="muted small">Check events to compare them. Click a name to show it alone.</p>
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
          <tr v-for="e in visible" :key="e.id" :class="{ focused: selected.includes(e) }">
            <td>
              <div class="row">
                <input
                  type="checkbox"
                  :aria-label="'Compare ' + e.name"
                  :checked="selected.includes(e)"
                  :disabled="selected.length === 1 && selected[0] === e"
                  @change="toggle(e.id)"
                />
                <div>
                  <button class="link textleft" @click="emit('focus', e.id)">{{ e.name }}</button>
                  <code>{{ e.key }}</code>
                </div>
              </div>
            </td>
            <td>{{ number(e.count) }}</td>
            <template v-if="e.reach !== null">
              <td>{{ number(e.reach) }}</td>
              <td>
                {{ percent(e.reach, eligible(e.key))
                }}{{ config.events[e.key]?.source ? ' of ' + config.events[e.key].source : '' }}
              </td>
              <td>
                <button class="link" @click="emit('drill', { event: e.key })">
                  Journeys<ChevronRight />
                </button>
              </td>
            </template>
            <template v-else>
              <td>—</td>
              <td>—</td>
              <td>
                <details v-if="e.breakdown.length">
                  <summary class="link">Sources</summary>
                  <div v-for="b in e.breakdown" :key="b.browser + '/' + b.version">
                    {{ title(b.browser) }} {{ b.version }} · {{ number(b.count) }}
                  </div>
                </details>
              </td>
            </template>
          </tr>
        </tbody>
      </table>
    </div>
    <p v-if="!visible.length" class="muted">No matching events.</p>
    <p v-if="anonymous.length" class="muted small">
      Event-only counts use the UTC day of each event. Attempt events use the day the attempt started.
      Sources show the 100 most frequent event, browser and version combinations.
    </p>
  </section>
</template>

<style scoped>
select {
  max-width: 100%;
}
.legend span {
  overflow-wrap: anywhere;
}
.legend i {
  flex-shrink: 0;
}
input[type='checkbox'] {
  accent-color: var(--brand);
  width: 16px;
  height: 16px;
  cursor: pointer;
}
summary {
  cursor: pointer;
}
details div {
  margin-top: 6px;
}
</style>
