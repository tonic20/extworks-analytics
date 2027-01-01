<script setup lang="ts">
import { computed } from 'vue'
import { use } from 'echarts/core'
import { LineChart } from 'echarts/charts'
import { SVGRenderer } from 'echarts/renderers'
import { GridComponent, TooltipComponent, MarkLineComponent } from 'echarts/components'
import VChart from 'vue-echarts'
import { label, number } from './data'
use([LineChart, SVGRenderer, GridComponent, TooltipComponent, MarkLineComponent])
const p = defineProps<{
  days: number[]
  series: { name: string; values: (number | null)[]; color: string; previous?: boolean }[]
  rate?: boolean
  dark: boolean
  release?: string
}>()
const emit = defineEmits<{ day: [day: number] }>()
const config = computed(() => {
  const ink = p.dark ? '#b8c2d5' : '#68718a',
    border = p.dark ? '#34394b' : '#e6e9f2'
  const releaseIndex = p.days.indexOf(-12)
  const fmt = (n: number | null) => (n === null ? '—' : p.rate ? n.toFixed(1) + '%' : number(n))
  return {
    animation: false,
    textStyle: { fontFamily: 'Inter, sans-serif', color: ink, fontSize: 12 },
    tooltip: {
      trigger: 'axis',
      confine: true,
      backgroundColor: p.dark ? '#222637' : '#fff',
      borderColor: border,
      textStyle: { color: p.dark ? '#f0f3ff' : '#252839', fontSize: 12 },
      formatter: (
        rows: { dataIndex: number; marker: string; seriesName: string; value: number | null }[],
      ) => {
        const day = p.days[rows[0].dataIndex]
        return (
          '<b>' +
          label(day) +
          '</b> · UTC' +
          rows
            .map(
              (r) =>
                '<br>' +
                r.marker +
                ' ' +
                r.seriesName.replaceAll('&', '&amp;').replaceAll('<', '&lt;').replaceAll('>', '&gt;') +
                (p.series.find((s) => s.name === r.seriesName)?.previous
                  ? ' (' + label(day - p.days.length) + ')'
                  : '') +
                ' &nbsp; <b>' +
                fmt(r.value) +
                '</b>',
            )
            .join('')
        )
      },
    },
    grid: { left: p.rate ? 50 : 43, right: 24, top: 25, bottom: 33, outerBoundsMode: 'none' },
    xAxis: {
      type: 'category',
      data: p.days.map(label),
      boundaryGap: false,
      axisTick: { show: false },
      axisLine: { show: false },
      axisLabel: {
        color: ink,
        margin: 15,
        hideOverlap: true,
        showMinLabel: true,
        showMaxLabel: true,
        interval: Math.max(0, Math.ceil((p.days.length - 1) / 7) - 1),
      },
    },
    yAxis: {
      type: 'value',
      min: 0,
      minInterval: 1,
      splitNumber: 4,
      axisLabel: { color: ink, margin: 10, formatter: (n: number) => (p.rate ? n + '%' : number(n)) },
      splitLine: { lineStyle: { type: 'dashed', color: border } },
    },
    series: p.series.map((s, i) => ({
      type: 'line',
      name: s.name,
      data: s.values,
      smooth: 0.26,
      symbol: 'circle',
      symbolSize: 7,
      showSymbol: p.days.length === 1,
      color: s.color,
      emphasis: { focus: 'none' },
      lineStyle: { width: s.previous ? 1.8 : 2.7, type: s.previous ? 'dashed' : 'solid' },
      areaStyle:
        s.previous || i > 1
          ? undefined
          : {
              color: {
                type: 'linear',
                x: 0,
                y: 0,
                x2: 0,
                y2: 1,
                colorStops: [
                  { offset: 0, color: s.color + '38' },
                  { offset: 1, color: s.color + '02' },
                ],
              },
            },
      markLine:
        !i && p.release && releaseIndex >= 0
          ? {
              silent: true,
              symbol: 'none',
              label: {
                formatter: p.release,
                backgroundColor: p.dark ? '#35334c' : '#f1efff',
                borderRadius: 4,
                padding: [4, 7],
                color: p.dark ? '#cec6ff' : '#6354ce',
                fontSize: 11,
                fontWeight: 550,
              },
              lineStyle: { color: '#9b91dd', type: 'dashed' },
              data: [{ xAxis: releaseIndex }],
            }
          : undefined,
    })),
  }
})
function click(e: { target?: unknown; offsetX: number; offsetY: number }) {
  const w = (e as any).event?.target?.closest('.trend')?.clientWidth
  if (!w) return
  const x = p.rate ? 50 : 43
  if (e.offsetX >= x - 5 && e.offsetX <= w - 19) {
    const idx = Math.round(((e.offsetX - x) / (w - x - 24)) * (p.days.length - 1))
    if (p.days[idx] != null) emit('day', p.days[idx])
  }
}
</script>
<template>
  <VChart
    class="trend"
    :option="config"
    :init-options="{ renderer: 'svg' }"
    :update-options="{ notMerge: true }"
    autoresize
    @zr:click="click"
  />
</template>
