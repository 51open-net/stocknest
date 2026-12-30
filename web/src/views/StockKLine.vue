<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { ArrowLeft, CalendarDays, RefreshCw } from '@lucide/vue'
import { useRoute, useRouter } from 'vue-router'
import { requestMinutes, requestQuotes } from '../api/market'
import AppMessage from '../components/AppMessage.vue'
import { errorMessage } from '../stores/messages'
import type { KLine, Quote } from '../types/market'

const route = useRoute()
const router = useRouter()
const symbol = computed(() => decodeURIComponent(String(route.params.symbol ?? '')).trim())
const selectedDate = ref(typeof route.query.date === 'string' ? route.query.date : '')
const lines = ref<KLine[]>([])
const quote = ref<Quote>()
const loading = ref(false)
const loaded = ref(false)
const error = ref('')
let generation = 0

const exchangeTimeZone = computed(() => {
  if (symbol.value.toUpperCase().startsWith('US.')) return 'America/New_York'
  if (symbol.value.toUpperCase().startsWith('HK.')) return 'Asia/Hong_Kong'
  return 'Asia/Shanghai'
})
const title = computed(() => quote.value?.name || symbol.value)
const currency = computed(() => quote.value?.currency || '')

function numeric(value: string | number | undefined) {
  const parsed = Number(value)
  return Number.isFinite(parsed) ? parsed : 0
}
function formatPrice(value: string | number | undefined) {
  const amount = numeric(value)
  return amount.toLocaleString('zh-CN', { minimumFractionDigits: currency.value === 'HKD' ? 3 : 2, maximumFractionDigits: 6 })
}
function formatTime(value: string) {
  return new Intl.DateTimeFormat('zh-CN', { timeZone: exchangeTimeZone.value, hour: '2-digit', minute: '2-digit', hour12: false }).format(new Date(value))
}
function formatDate(value: string) {
  return new Intl.DateTimeFormat('zh-CN', { timeZone: exchangeTimeZone.value, month: '2-digit', day: '2-digit' }).format(new Date(value))
}
function tooltip(row: KLine) {
  return `${formatDate(row.openTime)} ${formatTime(row.openTime)}  开 ${formatPrice(row.open)}  高 ${formatPrice(row.high)}  低 ${formatPrice(row.low)}  收 ${formatPrice(row.close)}`
}
function changePercent(row?: KLine) {
  if (!row) return ''
  const open = numeric(row.open)
  const close = numeric(row.close)
  return open ? ((close - open) / open * 100).toFixed(2) + '%' : ''
}

const chart = computed(() => {
  const rows = lines.value.map((row, index) => ({
    row,
    index,
    open: numeric(row.open),
    high: numeric(row.high),
    low: numeric(row.low),
    close: numeric(row.close),
    volume: Math.max(0, numeric(row.volume)),
  })).filter(row => row.high || row.low || row.open || row.close)
  if (!rows.length) return null

  const width = 960
  const height = 430
  const left = 58
  const right = 20
  const top = 24
  const bottom = 54
  const volumeHeight = 68
  const gap = 18
  const plotBottom = height - bottom - volumeHeight - gap
  const values = rows.flatMap(row => [row.open, row.high, row.low, row.close])
  const rawMin = Math.min(...values)
  const rawMax = Math.max(...values)
  const padding = (rawMax - rawMin || Math.abs(rawMax) * 0.02 || 1) * 0.08
  const min = rawMin - padding
  const max = rawMax + padding
  const range = max - min || 1
  const step = (width - left - right) / rows.length
  const candleWidth = Math.max(3, Math.min(18, step * 0.58))
  const y = (value: number) => plotBottom - ((value - min) / range) * (plotBottom - top)
  const maxVolume = Math.max(...rows.map(row => row.volume), 1)
  const volumeTop = plotBottom + gap
  const labels = rows.filter((_row, index) => index === 0 || index === rows.length - 1 || index % Math.max(1, Math.ceil(rows.length / 6)) === 0)
    .map(row => ({ x: left + step * (row.index + 0.5), label: formatTime(row.row.openTime) }))
  const candles = rows.map(row => {
    const x = left + step * (row.index + 0.5)
    const openY = y(row.open)
    const closeY = y(row.close)
    return {
      ...row,
      x,
      width: candleWidth,
      wickTop: y(row.high),
      wickBottom: y(row.low),
      bodyY: Math.min(openY, closeY),
      bodyHeight: Math.max(1.5, Math.abs(openY - closeY)),
      volumeY: volumeTop + volumeHeight - row.volume / maxVolume * volumeHeight,
      volumeHeight: Math.max(1, row.volume / maxVolume * volumeHeight),
      up: row.close >= row.open,
      provisional: !!row.row.provisional,
      hint: tooltip(row.row),
    }
  })
  const grid = [0, .5, 1].map(ratio => ({ y: top + ratio * (plotBottom - top), label: formatPrice(max - ratio * range) }))
  return { width, height, left, right, top, plotBottom, volumeTop, candles, labels, grid }
})

const summary = computed(() => lines.value.at(-1))
const summaryChange = computed(() => changePercent(summary.value))

function localDate(daysAgo = 0) {
  const date = new Date()
  const parts = new Intl.DateTimeFormat('en-CA', {
    timeZone: exchangeTimeZone.value, year: 'numeric', month: '2-digit', day: '2-digit',
  }).formatToParts(date)
  const values = Object.fromEntries(parts.map(part => [part.type, part.value]))
  const local = new Date(`${values.year}-${values.month}-${values.day}T12:00:00Z`)
  local.setUTCDate(local.getUTCDate() - daysAgo)
  return local.toISOString().slice(0, 10)
}

async function load() {
  const current = ++generation
  if (!symbol.value) {
    error.value = '缺少股票代码'
    loaded.value = true
    return
  }
  loading.value = true
  loaded.value = false
  error.value = ''
  lines.value = []
  quote.value = undefined
  const date = selectedDate.value || localDate()
  const [minuteResult, quoteResult] = await Promise.all([
    requestMinutes(symbol.value, date).then(value => ({ status: 'fulfilled' as const, value })).catch(reason => ({ status: 'rejected' as const, reason })),
    requestQuotes().then(value => ({ status: 'fulfilled' as const, value })).catch(reason => ({ status: 'rejected' as const, reason })),
  ])
  if (current !== generation) return
  if (minuteResult.status === 'rejected') {
    error.value = errorMessage(minuteResult.reason, '无法加载分钟 K 线，请稍后重试')
  } else {
    lines.value = minuteResult.value.minutes ?? []
    loaded.value = true
  }
  if (quoteResult.status === 'fulfilled') quote.value = quoteResult.value.quotes?.find(row => row.symbol === symbol.value)
  loading.value = false
}

function back() {
  router.push('/quotes')
}
function resetDate() {
  selectedDate.value = ''
  void router.replace({ query: { ...route.query, date: undefined } })
}
function updateDate() {
  void router.replace({ query: { ...route.query, date: selectedDate.value || undefined } })
}
watch([symbol, selectedDate], load, { immediate: true })
</script>

<template>
  <section class="kline-page" :aria-busy="loading">
    <div class="detail-toolbar">
      <button class="back-button" @click="back"><ArrowLeft :size="16" />行情快照</button>
      <label class="date-picker"><CalendarDays :size="15" /><span>交易所日期</span>
        <input v-model="selectedDate" type="date" :max="localDate()" @change="updateDate" />
      </label>
      <button v-if="selectedDate" class="secondary-button today-button" @click="resetDate">今天</button>
      <button class="icon-button refresh-button" aria-label="刷新 K 线" title="刷新 K 线" :disabled="loading" @click="load"><RefreshCw :size="16" /></button>
    </div>
    <header class="stock-heading">
      <div><h2>{{ title }}</h2><small>{{ symbol }}<span v-if="currency"> · {{ currency }}</span></small></div>
      <div v-if="summary" class="day-summary">
        <strong>{{ formatPrice(summary.close) }}</strong>
        <span :class="{ 'positive-text': numeric(summary.close) >= numeric(summary.open), 'negative-text': numeric(summary.close) < numeric(summary.open) }">{{ summaryChange }}</span>
      </div>
    </header>
    <AppMessage v-if="error" type="error" :retry="load">{{ error }}</AppMessage>
    <div v-else-if="loading && !loaded" class="panel empty-chart"><AppMessage type="loading">正在加载 K 线…</AppMessage></div>
    <div v-else-if="loaded && !lines.length" class="panel empty-chart"><CalendarDays :size="30" /><h3>暂无分钟 K 线数据</h3><p>{{ selectedDate || localDate() }} 没有已保存的分钟行情</p></div>
    <div v-else-if="chart" class="chart-panel panel">
      <div class="chart-meta"><span>分钟 K 线</span><span>{{ selectedDate || localDate() }} · {{ lines.length }} 根</span></div>
      <svg class="kline-chart" :viewBox="`0 0 ${chart.width} ${chart.height}`" role="img" :aria-label="title + ' K 线图'">
        <g class="grid-lines">
          <line v-for="gridLine in chart.grid" :key="gridLine.y" :x1="chart.left" :x2="chart.width - chart.right" :y1="gridLine.y" :y2="gridLine.y" />
          <text v-for="gridLine in chart.grid" :key="'label-' + gridLine.y" :x="chart.left - 8" :y="gridLine.y + 4">{{ gridLine.label }}</text>
        </g>
        <g v-for="candle in chart.candles" :key="candle.row.openTime" :class="['candle', candle.up ? 'up' : 'down', { provisional: candle.provisional }]">
          <title>{{ candle.hint }}</title>
          <line :x1="candle.x" :x2="candle.x" :y1="candle.wickTop" :y2="candle.wickBottom" />
          <rect :x="candle.x - candle.width / 2" :y="candle.bodyY" :width="candle.width" :height="candle.bodyHeight" class="body" />
          <rect :x="candle.x - candle.width / 2" :y="candle.volumeY" :width="candle.width" :height="candle.volumeHeight" class="volume" />
        </g>
        <g class="time-labels"><text v-for="label in chart.labels" :key="label.x" :x="label.x" :y="chart.height - 20">{{ label.label }}</text></g>
      </svg>
      <div class="chart-legend"><span><i class="legend-up" />上涨</span><span><i class="legend-down" />下跌</span><span v-if="chart.candles.some(candle => candle.provisional)"><i class="legend-provisional" />临时聚合</span></div>
    </div>
  </section>
</template>

<style scoped>
.kline-page { display: grid; gap: 12px; min-width: 0; }
.detail-toolbar { display: flex; align-items: center; flex-wrap: wrap; gap: 8px; }
.back-button { display: inline-flex; align-items: center; gap: 6px; min-height: 34px; padding: 0 9px 0 3px; border: 0; color: var(--muted); background: transparent; font-size: 12px; }
.back-button:hover { color: var(--ink); }
.date-picker { display: inline-flex; align-items: center; gap: 7px; margin-left: auto; color: var(--muted); font-size: 12px; }
.date-picker input { width: 145px; height: 34px; padding: 0 7px; border: 1px solid var(--line); border-radius: 6px; color: var(--ink); background: var(--panel); font-size: 12px; }
.today-button { min-height: 34px; }
.refresh-button { border-color: var(--line); background: var(--panel); }
.refresh-button:disabled { opacity: .55; cursor: default; }
.stock-heading { display: flex; align-items: end; justify-content: space-between; gap: 16px; padding: 4px 2px 2px; }
.stock-heading h2 { font-size: 20px; font-weight: 700; }
.stock-heading small { display: block; margin-top: 5px; color: var(--muted); font-size: 12px; }
.day-summary { display: flex; align-items: baseline; gap: 12px; font-variant-numeric: tabular-nums; }
.day-summary strong { font-size: 20px; }
.day-summary span { font-size: 13px; font-weight: 650; }
.chart-panel { min-width: 0; padding: 16px 14px 12px; }
.chart-meta { display: flex; justify-content: space-between; gap: 10px; margin: 0 4px 8px; color: var(--muted); font-size: 12px; }
.kline-chart { display: block; width: 100%; height: min(62dvh, 460px); min-height: 290px; overflow: visible; }
.grid-lines line { stroke: var(--line); stroke-width: 1; stroke-dasharray: 3 5; }
.grid-lines text, .time-labels text { fill: var(--muted); font-size: 11px; text-anchor: end; }
.time-labels text { text-anchor: middle; }
.candle line { stroke-width: 1.4; }
.candle .body { stroke-width: 1; }
.candle.up line, .candle.up .body { stroke: var(--positive); fill: color-mix(in srgb, var(--positive) 22%, transparent); }
.candle.down line, .candle.down .body { stroke: var(--negative); fill: color-mix(in srgb, var(--negative) 22%, transparent); }
.candle .volume { opacity: .24; }
.candle.provisional { stroke-dasharray: 3 2; }
.candle.provisional .body { stroke-dasharray: 3 2; }
.chart-legend { display: flex; flex-wrap: wrap; gap: 14px; margin: 2px 4px 0; color: var(--muted); font-size: 11px; }
.chart-legend span { display: inline-flex; align-items: center; gap: 5px; }
.chart-legend i { width: 9px; height: 9px; display: inline-block; border: 1px solid currentColor; }
.legend-up { color: var(--positive); background: color-mix(in srgb, var(--positive) 22%, transparent); }
.legend-down { color: var(--negative); background: color-mix(in srgb, var(--negative) 22%, transparent); }
.legend-provisional { color: var(--muted); border-style: dashed !important; }
.empty-chart { display: grid; justify-items: center; gap: 9px; padding: 48px 20px; color: var(--muted); text-align: center; }
.empty-chart h3 { margin: 0; color: var(--ink); font-size: 15px; }
.empty-chart p { font-size: 12px; }
@media (max-width: 560px) {
  .date-picker { margin-left: 0; }
  .date-picker span { display: none; }
  .stock-heading { align-items: start; }
  .day-summary { display: grid; justify-items: end; gap: 3px; }
  .chart-panel { padding-inline: 8px; }
  .kline-chart { min-height: 250px; }
}
</style>
