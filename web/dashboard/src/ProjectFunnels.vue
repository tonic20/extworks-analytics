<script setup lang="ts">
import { computed } from 'vue'
import { ArrowUpRight, ChevronRight } from '@lucide/vue'
import { eventLabel, reasonLabel, type Project } from './projects'
import type { FunnelStats } from './live'
import { number, percent } from './data'
const props = defineProps<{
  project: Project
  summaries: FunnelStats[]
  main: FunnelStats
  compact: boolean
}>()
defineEmits<{ open: [id: string, target: string, patch?: Record<string, string | number>] }>()
const cards = computed(() =>
  [props.main, ...props.summaries].map((stats) => {
    const p = props.project
    const f = p.funnels?.find((item) => item.id === stats.id)
    const rate = stats.now.metrics[2]
    return {
      ...stats,
      name: f?.name ?? eventLabel(p, p.steps.at(-1)!),
      steps: f?.steps ?? p.steps,
      config: f ? { ...p, errorReasons: f.errorReasons } : p,
      allTime: !!f?.allTime,
      rate: rate == null ? '—' : rate.toFixed(1) + '%',
    }
  }),
)
</script>
<template>
  <section v-if="compact" class="card">
    <div class="between">
      <h2>Funnels</h2>
      <button class="link" @click="$emit('open', '', 'funnels')">View all <ArrowUpRight /></button>
    </div>
    <button
      class="listrow"
      v-for="card in cards"
      :key="card.id"
      @click="$emit('open', card.id, card.id ? 'overview' : 'funnels')"
    >
      <span>{{ card.name }}<small v-if="card.allTime"> · All time</small></span>
      <strong>{{ number(card.now.g) }} / {{ number(card.now.n) }}</strong>
      <em>{{ card.rate }}</em><ChevronRight />
    </button>
  </section>
  <div v-else class="funnel-list">
    <section v-for="card in cards" :key="card.id" class="card funnel" :aria-label="card.name">
      <div class="between wrap">
        <h2>{{ card.name }}</h2>
        <strong>{{ card.rate }}</strong>
      </div>
      <p class="muted small">
        {{ card.allTime ? 'All time · No deadline' : '30 min window' }} ·
        {{ number(card.now.pending) }} pending
      </p>
      <div class="fsteps">
        <button
          v-for="(s, i) in card.stages"
          :key="card.steps[i]"
          @click="$emit('open', card.id, 'journeys', { stage: i + 1 })"
        >
          <div class="between">
            <span class="row"
              ><b>{{ i + 1 }}</b
              >{{ eventLabel(project, card.steps[i]) }}</span
            >
            <span class="numbers"
              >{{ number(s.n) }} <em>{{ percent(s.n, card.now.n) }}</em></span
            >
          </div>
          <div class="track">
            <div
              :style="{ width: (100 * s.n) / Math.max(1, card.now.n) + '%', background: '#7154ed' }"
            ></div>
          </div>
          <div class="between muted small">
            <span>{{
              i ? percent(s.n, card.stages[i - 1].n) + ' of previous step' : 'All attempts'
            }}</span>
            <span
              >{{ number(s.last) }}
              {{ i === card.stages.length - 1 ? 'reached goal' : 'at this step' }}</span
            >
          </div>
        </button>
      </div>
      <button
        v-for="loss in card.losses"
        :key="loss.name"
        class="listrow"
        @click="$emit('open', card.id, 'journeys', { reason: loss.name })"
      >
        <span>{{ reasonLabel(card.config, loss.name, !!loss.e) }}</span><strong>{{
          number(loss.n)
        }}</strong
        ><ChevronRight />
      </button>
      <div class="between wrap">
        <button class="link" @click="$emit('open', card.id, 'overview')">
          Overview <ArrowUpRight />
        </button>
        <button class="link" @click="$emit('open', card.id, 'events')">Events <ArrowUpRight /></button>
        <button class="link" @click="$emit('open', card.id, 'journeys')">
          Journeys <ArrowUpRight />
        </button>
      </div>
    </section>
  </div>
</template>
<style scoped>
.funnel-list {
  display: grid;
  gap: 16px;
  grid-template-columns: repeat(auto-fit, minmax(min(345px, 100%), 1fr));
  align-items: start;
}
.fsteps {
  margin-bottom: 16px;
}
.fsteps .row {
  overflow-wrap: anywhere;
  min-width: 0;
}
.numbers {
  white-space: nowrap;
}
</style>
