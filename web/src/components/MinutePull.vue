<script setup lang="ts">
import { ref, watch } from 'vue'
import { Download, X } from '@lucide/vue'
import { pullMinutes } from '../api/market'
import DataTable from './DataTable.vue'
import { errorMessage } from '../stores/messages'
import type { MinuteResult } from '../types/market'

type StockOption = { symbol: string; name?: string; status: string }
const props = defineProps<{ stocks: StockOption[] }>()

const dialog = ref<HTMLDialogElement>()
const selectedSymbols = ref<string[]>(['*'])
const start = ref('')
const end = ref('')
const activePreset = ref<number | null>(null)
const busy = ref(false)
const error = ref('')
const results = ref<MinuteResult[]>([])
const enabledStocks = () => props.stocks.filter(stock => stock.status !== 'disabled')

watch([selectedSymbols, start, end], clearResults)

function beijing(ms: number) {
  return new Date(ms + 8 * 3600_000).toISOString().slice(0, 16)
}
function preset(days: number) {
  activePreset.value = days
  const now = Date.now()
  end.value = beijing(now)
  start.value = days ? beijing(now - days * 86400_000) : end.value.slice(0, 10) + 'T00:00'
  clearResults()
}
function editTime() {
  activePreset.value = null
}
function clearResults() {
  error.value = ''
  results.value = []
}
function open(code = '') {
  if (busy.value) return
  selectedSymbols.value = code ? [code] : ['*']
  preset(1)
  if (!enabledStocks().length) error.value = '暂无开启采集的股票'
  dialog.value?.showModal()
}
defineExpose({ open })
function selectAll(checked: boolean) {
  selectedSymbols.value = checked ? ['*'] : []
}
function selectStock(symbol: string, checked: boolean) {
  if (selectedSymbols.value.includes('*')) {
    if (checked) return
    selectedSymbols.value = enabledStocks().map(stock => stock.symbol).filter(value => value !== symbol)
    return
  }
  const values = selectedSymbols.value.filter(value => value !== '*')
  if (checked) values.push(symbol)
  else values.splice(values.indexOf(symbol), 1)
  selectedSymbols.value = values
}
function isSelected(symbol: string) {
  return selectedSymbols.value.includes('*') || selectedSymbols.value.includes(symbol)
}
function time(value?: string) {
  return value?.slice(0, 16).replace('T', ' ')
}

async function pull() {
  if (busy.value || !enabledStocks().length) return
  clearResults()
  if (start.value > end.value || end.value > beijing(Date.now())) {
    error.value = '请检查起止时间，结束时间不能晚于当前时间'
    return
  }
  busy.value = true
  try {
    if (!selectedSymbols.value.length) {
      error.value = '请至少选择一只股票'
      return
    }
    const symbols = selectedSymbols.value.includes('*') ? [] : selectedSymbols.value
    const data = await pullMinutes(symbols, start.value, end.value)
    if (!data.results?.length) error.value = '暂无开启采集的股票'
    else results.value = data.results
  } catch (e) {
    error.value = errorMessage(e, '无法连接行情服务，请稍后重试')
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <Teleport to="#app">
    <dialog ref="dialog" aria-labelledby="pull-title" @cancel="busy && $event.preventDefault()">
      <header class="panel-heading">
        <div><h2 id="pull-title">补充历史分钟线</h2><span>最近 5 个交易日内 · 北京时间</span></div>
        <button class="icon-button" aria-label="关闭" :disabled="busy" @click="dialog?.close()"><X :size="17" /></button>
      </header>
      <form @submit.prevent="pull">
        <fieldset :disabled="busy || !enabledStocks().length">
          <fieldset class="stock-picker">
            <legend>股票</legend>
            <label class="stock-option">
              <input type="checkbox" :checked="selectedSymbols.includes('*')" @change="selectAll(($event.target as HTMLInputElement).checked)" />
              <span>全部已开启采集的股票（{{ enabledStocks().length }}）</span>
            </label>
            <div class="stock-list">
              <label v-for="stock in enabledStocks()" :key="stock.symbol" class="stock-option">
                <input type="checkbox" :checked="isSelected(stock.symbol)" @change="selectStock(stock.symbol, ($event.target as HTMLInputElement).checked)" />
                <span>{{ stock.name || stock.symbol }} · {{ stock.symbol }}</span>
              </label>
            </div>
          </fieldset>
          <div class="presets">
            <button v-for="p in [{ d: 0, label: '今日' }, { d: 1, label: '近 24 小时' }, { d: 5, label: '近 5 天' }]"
              :key="p.d" type="button" class="secondary-button" :class="{ selected: activePreset === p.d }"
              :aria-pressed="activePreset === p.d" @click="preset(p.d)">{{ p.label }}</button>
          </div>
          <div class="times">
            <label>开始时间<input v-model="start" type="datetime-local" required @input="editTime" /></label>
            <label>结束时间<input v-model="end" type="datetime-local" :min="start" required @input="editTime" /></label>
          </div>
        </fieldset>
        <p v-if="error" role="alert" class="negative-text">{{ error }}</p>
        <DataTable v-if="results.length" class="results" role="status" :columns="['股票', '拉取结果']">
          <tr v-for="row in results" :key="row.symbol">
            <th scope="row">{{ row.symbol }}<small v-if="!row.error">{{ row.source === 'tencent' ? (row.symbol.startsWith('US.') ? '腾讯分时 · 最近 1 个交易日' : '腾讯分时') : row.source === 'yahoo' ? '雅虎分时' : row.source === 'futu' ? '富途分时' : '东方财富' }}</small></th>
            <td v-if="row.error" class="negative-text">{{ row.error }}</td>
            <td v-else-if="row.count">已同步 {{ row.count }} 条<small>{{ time(row.first) }} 至 {{ time(row.last) }}</small></td>
            <td v-else>区间内无可用数据</td>
          </tr>
        </DataTable>
        <footer>
          <button type="button" class="secondary-button" :disabled="busy" @click="dialog?.close()">关闭</button>
          <button class="primary-button" :disabled="busy || !enabledStocks().length"><Download :size="15" />{{ busy ? '拉取中…' : '开始拉取' }}</button>
        </footer>
      </form>
    </dialog>
  </Teleport>
</template>

<style scoped>
dialog { margin: auto; padding: 22px; width: min(540px, calc(100vw - 28px)); max-height: 90dvh; border: 1px solid var(--line); border-radius: 8px; background: var(--panel); color: var(--ink); font-size: 13px; }
dialog::backdrop { background: rgb(12 40 33 / 38%); }
fieldset { min-width: 0; margin: 20px 0; border: 0; padding: 0; }
label { display: grid; min-width: 0; gap: 7px; color: var(--muted); font-size: 12px; }
input { width: 100%; min-width: 0; height: 38px; border: 1px solid var(--line); border-radius: 6px; background: white; color: var(--ink); padding: 0 8px; }
input[type="checkbox"] { width: 16px; height: 16px; margin: 0; accent-color: var(--positive); }
.stock-picker { min-width: 0; margin: 20px 0 0; border: 0; padding: 0; }
.stock-picker legend { margin-bottom: 7px; color: var(--muted); font-size: 12px; }
.stock-list { max-height: 220px; overflow-y: auto; border: 1px solid var(--line); border-radius: 6px; background: white; padding: 4px 8px; }
.stock-option { display: flex; grid-template-columns: none; align-items: center; gap: 8px; min-height: 32px; color: var(--ink); font-size: 13px; }
.stock-option span { min-width: 0; overflow-wrap: anywhere; }
.times { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(100%, 216px), 1fr)); gap: 12px; }
.presets, footer { display: flex; flex-wrap: wrap; align-items: center; gap: 8px; }
.presets { margin: 16px 0 12px; }
.presets .selected { border-color: var(--positive); color: #fff; background: var(--positive); }
.presets .selected:hover { border-color: #176b57; color: #fff; background: #176b57; }
footer { justify-content: flex-end; margin-top: 20px; }
.results { max-height: 28dvh; overflow-y: auto; }
.results :deep(td) { white-space: normal; overflow-wrap: anywhere; }
button:disabled { opacity: .6; cursor: default; }
</style>
