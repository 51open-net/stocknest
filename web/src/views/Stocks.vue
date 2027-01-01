<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { Check, ChevronRight, Database, Pause, Plus, Trash2 } from '@lucide/vue'
import { deleteStock, listExchanges, listStocks, setStockCollection } from '../api/market'
import AddStockDialog from '../components/AddStockDialog.vue'
import AppMessage from '../components/AppMessage.vue'
import DialogShell from '../components/DialogShell.vue'
import PageToolbar from '../components/PageToolbar.vue'
import { errorMessage, notify } from '../stores/messages'
import DataTable from '../components/DataTable.vue'
import type { Exchange, Stock } from '../types/market'

type StockSortKey = 'symbol' | 'market' | 'collection'
type SortDirection = 'asc' | 'desc'
const sourceLabels: Record<string, string> = {
  eastmoney: '东方财富',
  futu: '富途牛牛',
  yahoo: 'Yahoo Finance',
  tencent: '腾讯财经',
}

const stocks = ref<Stock[]>([])
const exchanges = ref(new Map<string, Exchange>())
const loadingExchanges = ref(false)
const exchangeError = ref(false)
const details = ref<InstanceType<typeof DialogShell>>()
const selectedCode = ref('')
const selected = computed(() => exchanges.value.get(selectedCode.value))
const sortKey = ref<StockSortKey>('collection')
const sortDirection = ref<SortDirection>('desc')
const sortableColumns = ['股票代码', '所属市场', '数据采集'] as const
const sortColumn = computed(() => ({ symbol: '股票代码', market: '所属市场', collection: '数据采集' })[sortKey.value])
// The backend sorts by a comma-separated field list, where "-" means descending.
const sortBy = computed(() => (sortDirection.value === 'desc' ? '-' : '') + sortKey.value)
// Rows keep the order returned by ListStocks, which sorts on the server.
const rows = computed(() => stocks.value.map(stock => {
  const code = stock.symbol.split('.')[0]
  return { stock, code, market: exchanges.value.get(code)?.name ?? code }
}))
const adding = ref(false)
const loading = ref(false)
const loaded = ref(false)

const updating = ref(new Set<string>())
const deleting = ref(new Set<string>())
const selectedSymbols = ref(new Set<string>())
const bulkBusy = ref(false)
const selectedStocks = computed(() => stocks.value.filter(stock => selectedSymbols.value.has(stock.symbol)))
const allSelected = computed(() => stocks.value.length > 0 && selectedStocks.value.length === stocks.value.length)
const someSelected = computed(() => selectedStocks.value.length > 0 && !allSelected.value)

function sourceLabel(value: string) {
  return sourceLabels[value] ?? value
}

function sortStocks(column: string) {
  const next: Record<string, StockSortKey> = {
    股票代码: 'symbol',
    所属市场: 'market',
    数据采集: 'collection',
  }
  const key = next[column]
  if (!key) return
  if (sortKey.value === key) sortDirection.value = sortDirection.value === 'asc' ? 'desc' : 'asc'
  else {
    sortKey.value = key
    sortDirection.value = key === 'collection' ? 'desc' : 'asc'
  }
  load()
}

function setSelected(symbol: string, checked: boolean) {
  const next = new Set(selectedSymbols.value)
  if (checked) next.add(symbol)
  else next.delete(symbol)
  selectedSymbols.value = next
}

function toggleAll(checked: boolean) {
  selectedSymbols.value = checked ? new Set(stocks.value.map(stock => stock.symbol)) : new Set()
}

function clearRemovedSelections() {
  const symbols = new Set(stocks.value.map(stock => stock.symbol))
  selectedSymbols.value = new Set([...selectedSymbols.value].filter(symbol => symbols.has(symbol)))
}

async function toggleCollection(stock: Stock) {
  if (updating.value.has(stock.symbol)) return
  updating.value.add(stock.symbol)
  try {
    const updated = await setStockCollection(stock.symbol, !stock.collectionEnabled)
    stock.collectionEnabled = !!updated.collectionEnabled
    notify('success', stock.name + (stock.collectionEnabled ? '已开启采集' : '已停用采集'))
    // Reload so the row moves to its place in the server order.
    await load()
  } catch (e) {
    notify('error', errorMessage(e, '无法更新采集设置，请稍后重试'))
  } finally {
    updating.value.delete(stock.symbol)
  }
}

async function removeStock(stock: Stock) {
  if (deleting.value.has(stock.symbol) || !window.confirm(`确定删除 ${stock.name}（${stock.symbol}）吗？\n该股票的行情和采集记录也会被删除。`)) return
  deleting.value.add(stock.symbol)
  try {
    await deleteStock(stock.symbol)
    stocks.value = stocks.value.filter(row => row.symbol !== stock.symbol)
    clearRemovedSelections()
    notify('success', '已删除 ' + stock.name + '（' + stock.symbol + '）')
  } catch (e) {
    notify('error', errorMessage(e, '股票删除失败，请稍后重试'))
  } finally {
    deleting.value.delete(stock.symbol)
  }
}

async function setBulkCollection(enabled: boolean) {
  const targets = selectedStocks.value
  if (bulkBusy.value || !targets.length) return
  bulkBusy.value = true
  try {
    const results = await Promise.allSettled(targets.map(stock => setStockCollection(stock.symbol, enabled)))
    let succeeded = 0
    const failed = new Set<string>()
    results.forEach((result, index) => {
      const stock = targets[index]
      if (result.status === 'fulfilled') {
        stock.collectionEnabled = !!result.value.collectionEnabled
        succeeded++
      } else {
        failed.add(stock.symbol)
      }
    })
    selectedSymbols.value = failed
    if (failed.size) notify('error', `${succeeded} 只股票已${enabled ? '开启' : '关闭'}采集，${failed.size} 只操作失败`)
    else notify('success', `已为 ${succeeded} 只股票${enabled ? '开启' : '关闭'}采集`)
    await load()
  } finally {
    bulkBusy.value = false
  }
}

async function removeSelectedStocks() {
  const targets = selectedStocks.value
  if (bulkBusy.value || !targets.length || !window.confirm(`确定删除选中的 ${targets.length} 只股票吗？\n股票行情和采集记录也会被删除。`)) return
  bulkBusy.value = true
  try {
    const results = await Promise.allSettled(targets.map(stock => deleteStock(stock.symbol)))
    const failed = new Set<string>()
    let succeeded = 0
    results.forEach((result, index) => {
      const stock = targets[index]
      if (result.status === 'fulfilled') succeeded++
      else failed.add(stock.symbol)
    })
    const removed = new Set(targets.filter(stock => !failed.has(stock.symbol)).map(stock => stock.symbol))
    stocks.value = stocks.value.filter(stock => !removed.has(stock.symbol))
    selectedSymbols.value = failed
    if (failed.size) notify('error', `已删除 ${succeeded} 只股票，${failed.size} 只删除失败`)
    else notify('success', `已删除 ${succeeded} 只股票`)
  } finally {
    bulkBusy.value = false
  }
}

async function loadExchanges() {
  loadingExchanges.value = true
  exchangeError.value = false
  try {
    const data = await listExchanges()
    exchanges.value = new Map(data.exchanges?.map(e => [e.code, e]))
  } catch {
    exchangeError.value = true
  } finally {
    loadingExchanges.value = false
  }
}

function showExchange(code: string) {
  selectedCode.value = code
  details.value?.open()
}

let generation = 0
async function load() {
  const current = ++generation
  loading.value = true
  try {
    const data = await listStocks(sortBy.value)
    if (current !== generation) return
    stocks.value = data.stocks ?? []
    loaded.value = true
    clearRemovedSelections()
  } catch {
    if (current !== generation) return
    // Keep the visible rows when a later reload fails, such as while sorting.
    if (loaded.value) notify('error', '无法加载股票库')
    else loaded.value = false
  } finally {
    if (current === generation) loading.value = false
  }
}

function onSaved(stock: Stock) {
  const exists = stocks.value.some(row => row.symbol === stock.symbol)
  const label = `${stock.name}（${stock.symbol}）`
  notify(exists ? 'info' : 'success', exists ? label + '已在股票库中' : '已添加 ' + label)
  load()
}

onMounted(() => {
  loadExchanges()
  load()
})
</script>

<template>
  <section class="stocks" aria-label="股票库" :aria-busy="loading">
    <PageToolbar title="股票列表" :count="loaded ? stocks.length + ' 只' : undefined">
      <div class="toolbar-actions">
        <template v-if="selectedStocks.length">
          <span class="selection-count">已选 {{ selectedStocks.length }} 只</span>
          <button class="secondary-button" :disabled="bulkBusy" @click="setBulkCollection(true)"><Check :size="15" />开启采集</button>
          <button class="secondary-button" :disabled="bulkBusy" @click="setBulkCollection(false)"><Pause :size="15" />关闭采集</button>
          <button class="bulk-delete-button" :disabled="bulkBusy" @click="removeSelectedStocks"><Trash2 :size="15" />批量删除</button>
        </template>
        <button class="primary-button" aria-haspopup="dialog" :disabled="!loaded || bulkBusy" @click="adding = true"><Plus :size="16" />添加股票</button>
      </div>
    </PageToolbar>
    <AddStockDialog v-if="adding" :exchanges="exchanges" @saved="onSaved" @close="adding = false" />
    <div v-if="!loaded" class="empty-table">
      <AppMessage v-if="loading" type="loading">正在加载股票库…</AppMessage>
      <AppMessage v-else type="error" :retry="load">无法加载股票库</AppMessage>
    </div>
    <div v-else-if="!stocks.length" class="empty-table">
      <Database :size="30" /><p>股票库暂无股票</p>
    </div>
    <DataTable v-else :columns="['选择', '股票代码', '名称', '所属市场', '币种', '数据采集', '操作']"
      :sortable-columns="sortableColumns" :sort-column="sortColumn" :sort-direction="sortDirection" @sort="sortStocks">
      <template #header="{ column }">
        <input v-if="column === '选择'" type="checkbox" :checked="allSelected" :indeterminate="someSelected" aria-label="选择全部股票"
          :disabled="bulkBusy" @change="toggleAll(($event.target as HTMLInputElement).checked)" />
        <template v-else>{{ column }}</template>
      </template>
      <tr v-for="{ stock, code, market } in rows" :key="stock.symbol">
        <td class="selection-cell">
          <input type="checkbox" :checked="selectedSymbols.has(stock.symbol)" :aria-label="'选择 ' + stock.symbol"
            :disabled="bulkBusy" @change="setSelected(stock.symbol, ($event.target as HTMLInputElement).checked)" />
        </td>
        <th scope="row">{{ stock.symbol }}</th>
        <td>{{ stock.name }}</td>
        <td>
          <button class="market-link" aria-haspopup="dialog" :aria-label="'查看' + market + '市场详情'" @click="showExchange(code)">
            {{ market }}<ChevronRight :size="14" />
          </button>
        </td>
        <td>{{ stock.currency }}</td>
        <td>
          <button class="collection" role="switch" :aria-label="stock.symbol + ' 数据采集'"
            :aria-checked="!!stock.collectionEnabled" :disabled="bulkBusy || updating.has(stock.symbol)"
            @click="toggleCollection(stock)">
            <span aria-hidden="true"></span>{{ stock.collectionEnabled ? '开启' : '关闭' }}
          </button>
        </td>
        <td>
          <button class="delete-button" :aria-label="'删除 ' + stock.symbol" title="删除股票"
            :disabled="bulkBusy || deleting.has(stock.symbol)" @click="removeStock(stock)"><Trash2 :size="16" /></button>
        </td>
      </tr>
    </DataTable>
    <DialogShell ref="details" title="市场详情" labelledby="market-title" size="sm">
      <dl v-if="selected">
        <dt>市场名称</dt><dd>{{ selected.name }}</dd>
        <dt>市场代码</dt><dd>{{ selected.code }}</dd>
        <dt>当地时区</dt><dd>{{ selected.timeZone }}</dd>
        <dt>交易时段（当地）</dt>
        <dd><div v-for="s in selected.sessions" :key="s.open">{{ s.open }} – {{ s.close }}</div></dd>
        <dt>主数据源</dt><dd>{{ sourceLabel(selected.primarySource || 'eastmoney') }}</dd>
        <dt>备用数据源</dt><dd>{{ selected.backupSources?.length ? selected.backupSources.map(sourceLabel).join('、') : '未设置' }}</dd>
      </dl>
      <AppMessage v-else-if="loadingExchanges" type="loading">正在加载市场详情…</AppMessage>
      <AppMessage v-else type="error" :retry="loadExchanges">{{ exchangeError ? '无法加载市场详情' : '暂无 ' + selectedCode + ' 市场资料' }}</AppMessage>
    </DialogShell>
  </section>
</template>

<style scoped>
.stocks { font-size: 13px; }
.toolbar-actions { display: flex; align-items: center; justify-content: flex-end; flex-wrap: wrap; gap: 7px; }
.selection-count { color: var(--muted); font-size: 12px; white-space: nowrap; }
button:disabled { cursor: default; opacity: .55; }
input[type="checkbox"] { width: 16px; height: 16px; margin: 0; accent-color: var(--positive); vertical-align: middle; }
.selection-cell { width: 38px; text-align: center; }
.bulk-delete-button { display: inline-flex; align-items: center; justify-content: center; gap: 7px; min-height: 34px; padding: 0 12px; border: 1px solid color-mix(in srgb, var(--negative) 36%, var(--line)); border-radius: 7px; color: var(--negative); background: #fffefa; font-size: 12px; font-weight: 600; }
.bulk-delete-button:hover { background: color-mix(in srgb, var(--negative) 8%, #fffefa); }
.collection { display: inline-flex; align-items: center; gap: 6px; min-height: 32px; margin: -7px 0; padding: 0; border: 0; background: transparent; font-size: 12px; color: var(--muted); }
.collection span { width: 30px; padding: 3px; border-radius: 10px; background: var(--muted); }
.collection span::before { content: ''; display: block; width: 12px; height: 12px; border-radius: 50%; background: white; }
.collection[aria-checked="true"] { color: var(--positive); }
.collection[aria-checked="true"] span { background: currentColor; }
.collection[aria-checked="true"] span::before { transform: translateX(12px); }
.market-link { display: inline-flex; align-items: center; gap: 3px; min-height: 32px; margin: -7px 0; padding: 0; border: 0; color: var(--positive); background: transparent; text-align: left; }
.market-link svg { flex: none; }
.market-link:hover { text-decoration: underline; }
.delete-button { display: inline-grid; place-items: center; width: 32px; height: 32px; margin: -7px 0; padding: 0; border: 0; color: var(--negative); background: transparent; }
.delete-button:hover { background: color-mix(in srgb, var(--negative) 10%, transparent); }
dl { display: grid; grid-template-columns: auto 1fr; gap: 12px; margin: 0; line-height: 1.7; }
dt { color: var(--muted); }
dd { margin: 0; font-variant-numeric: tabular-nums; }
@media (max-width: 560px) {
  .toolbar-actions { justify-content: flex-start; }
  .toolbar-actions { width: 100%; justify-content: flex-start; }
  .collection { flex-direction: column; gap: 2px; }
}
</style>
