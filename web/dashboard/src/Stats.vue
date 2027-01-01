<script setup lang="ts">
import { computed } from 'vue'
import {
  MousePointerClick,
  Target,
  ChartNoAxesCombined,
  CircleAlert,
  TrendingUp,
  TrendingDown,
} from '@lucide/vue'
import { number, type daily, type summary } from './data'
const p = defineProps<{
  partial: boolean
  days: ReturnType<typeof daily>
  now: ReturnType<typeof summary>
  prev: ReturnType<typeof summary>
  goal: string
  pending?: number
}>()
const icons = [MousePointerClick, Target, ChartNoAxesCombined, CircleAlert]
const stats = computed(() =>
  ['Attempts', p.goal, 'Goal rate', 'Error rate'].map((name, i) => {
    if (i === 3 && p.pending !== undefined)
      return { name: 'Pending', value: number(p.pending), change: null }
    const n = p.now.metrics[i],
      base = p.prev.metrics[i]
    const change =
      n == null || base == null || !p.prev.n || (!base && i < 2)
        ? null
        : i < 2
          ? (100 * (n - base)) / base
          : n - base
    const values = p.days.map((d) => d.metrics[i])
    const vals = values.filter((v): v is number => v != null)
    const low = Math.min(...vals),
      high = Math.max(...vals)
    const points = values.map((v, j) =>
      v === null
        ? null
        : [
            (j * 100) / Math.max(values.length - 1, 1),
            high === low ? 19 : 35 - ((v - low) / (high - low)) * 31,
          ],
    )
    const full = points.every(Boolean)
    const path = points.map((v, j) => (v ? (points[j - 1] ? 'L' : 'M') + v.join(' ') : '')).join(' ')
    return {
      name,
      path,
      full,
      value: n === null ? '—' : i < 2 ? number(n) : n.toFixed(1) + '%',
      change,
      good: change != null && (i === 3 ? change < 0 : change > 0),
    }
  }),
)
</script>
<template>
  <section class="stats">
    <article v-for="(s, i) in stats" :key="i" class="card kpi" :class="'k' + i">
      <div class="row ktitle"><component :is="icons[i]" :size="16" />{{ s.name }}</div>
      <div class="big">{{ s.value }}</div>
      <div
        v-if="s.change !== null"
        class="delta"
        :class="{ good: s.good, bad: !s.good && s.change !== 0 }"
      >
        <component :is="s.change >= 0 ? TrendingUp : TrendingDown" :size="14" v-if="s.change !== 0" />{{
          Math.abs(s.change).toFixed(1)
        }}{{ i < 2 ? '%' : ' pp' }}
      </div>
      <span class="muted small" v-else-if="!partial">No baseline</span>
      <svg
        v-if="days.length > 1"
        class="spark"
        viewBox="0 0 100 44"
        preserveAspectRatio="none"
        aria-hidden="true"
      >
        <defs>
          <linearGradient :id="'tone' + i" x2="0%" y2="100%">
            <stop stop-color="currentColor" stop-opacity=".18" />
            <stop offset="100%" stop-color="currentColor" stop-opacity="0" />
          </linearGradient>
        </defs>
        <path v-if="s.full" :d="s.path + 'L100 44 L0 44Z'" :fill="'url(#tone' + i + ')'" />
        <path
          :d="s.path"
          stroke="currentColor"
          stroke-width="1.7"
          fill="none"
          stroke-linejoin="round"
          stroke-linecap="round"
          vector-effect="non-scaling-stroke"
        />
      </svg>
    </article>
  </section>
</template>
