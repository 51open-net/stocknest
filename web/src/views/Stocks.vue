<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { ChevronRight, Database, Plus, Trash2, X } from '@lucide/vue'
import { deleteStock, listExchanges, listStocks, setStockCollection } from '../api/market'
import AddStockDialog from '../components/AddStockDialog.vue'
import AppMessage from '../components/AppMessage.vue'
import { errorMessage, notify } from '../stores/messages'
import DataTable from '../components/DataTable.vue'
import type { Exchange, Stock } from '../types/market'

const stocks = ref<Stock[]>([])
const exchanges = ref(new Map<string, Exchange>())
const loadingExchanges = ref(false)
const exchangeError = ref(false)
const details = ref<HTMLDialogElement>()
const selectedCode = ref('')
const selected = computed(() => exchanges.value.get(selectedCode.value))
const rows = computed(() => stocks.value.map(stock => {
  const code = stock.symbol.split('.')[0]
  return { stock, code, market: exchanges.value.get(code)?.name ?? code }
}))
const adding = ref(false)
const loading = ref(false)
const loaded = ref(false)

const updating = ref(new Set<string>())
const deleting = ref(new Set<string>())

async function toggleCollection(stock: Stock) {
  if (updating.value.has(stock.symbol)) return
  updating.value.add(stock.symbol)
  try {
    const updated = await setStockCollection(stock.symbol, !stock.collectionEnabled)
    stock.collectionEnabled = !!updated.collectionEnabled
    notify('success', stock.name + (stock.collectionEnabled ? '已开启采集' : '已停用采集'))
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
    notify('success', '已删除 ' + stock.name + '（' + stock.symbol + '）')
  } catch (e) {
    notify('error', errorMessage(e, '股票删除失败，请稍后重试'))
  } finally {
    deleting.value.delete(stock.symbol)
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
  details.value?.showModal()
}

async function load() {
  loading.value = true
  try {
    const data = await listStocks()
    stocks.value = data.stocks ?? []
    loaded.value = true
  } catch {
    loaded.value = false
  } finally {
    loading.value = false
  }
}

function onSaved(stock: Stock) {
  const exists = stocks.value.some(row => row.symbol === stock.symbol)
  if (!exists) stocks.value.unshift(stock)
  const label = `${stock.name}（${stock.symbol}）`
  notify(exists ? 'info' : 'success', exists ? label + '已在股票库中' : '已添加 ' + label)
}

onMounted(() => {
  loadExchanges()
  load()
})
</script>

<template>
  <section class="stocks" aria-label="股票库" :aria-busy="loading">
    <div class="toolbar">
      <h2>股票列表 <small v-if="loaded">{{ stocks.length }} 只</small></h2>
      <button class="primary-button" aria-haspopup="dialog" :disabled="!loaded" @click="adding = true"><Plus :size="16" />添加股票</button>
    </div>
    <AddStockDialog v-if="adding" :exchanges="exchanges" @saved="onSaved" @close="adding = false" />
    <div v-if="!loaded" class="empty-table">
      <AppMessage v-if="loading" type="loading">正在加载股票库…</AppMessage>
      <AppMessage v-else type="error" :retry="load">无法加载股票库</AppMessage>
    </div>
    <div v-else-if="!stocks.length" class="empty-table">
      <Database :size="30" /><p>股票库暂无股票</p>
    </div>
    <DataTable v-else :columns="['股票代码', '名称', '所属市场', '币种', '数据采集', '操作']">
      <tr v-for="{ stock, code, market } in rows" :key="stock.symbol">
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
            :aria-checked="!!stock.collectionEnabled" :disabled="updating.has(stock.symbol)"
            @click="toggleCollection(stock)">
            <span aria-hidden="true"></span>{{ stock.collectionEnabled ? '开启' : '关闭' }}
          </button>
        </td>
        <td>
          <button class="delete-button" :aria-label="'删除 ' + stock.symbol" title="删除股票"
            :disabled="deleting.has(stock.symbol)" @click="removeStock(stock)"><Trash2 :size="16" /></button>
        </td>
      </tr>
    </DataTable>
    <dialog ref="details" class="panel" aria-labelledby="market-title">
      <header>
        <h2 id="market-title">市场详情</h2>
        <button class="icon-button" aria-label="关闭" @click="details?.close()"><X :size="18" /></button>
      </header>
      <dl v-if="selected">
        <dt>市场名称</dt><dd>{{ selected.name }}</dd>
        <dt>市场代码</dt><dd>{{ selected.code }}</dd>
        <dt>当地时区</dt><dd>{{ selected.timeZone }}</dd>
        <dt>交易时段（当地）</dt>
        <dd><div v-for="s in selected.sessions" :key="s.open">{{ s.open }} – {{ s.close }}</div></dd>
      </dl>
      <AppMessage v-else-if="loadingExchanges" type="loading">正在加载市场详情…</AppMessage>
      <AppMessage v-else type="error" :retry="loadExchanges">{{ exchangeError ? '无法加载市场详情' : '暂无 ' + selectedCode + ' 市场资料' }}</AppMessage>
    </dialog>
  </section>
</template>

<style scoped>
.stocks { font-size: 13px; }
.toolbar { display: flex; justify-content: space-between; align-items: center; gap: 10px; margin-bottom: 16px; }
button:disabled { cursor: default; opacity: .55; }
h2 { font-size: 16px; }
small { margin-left: 6px; color: var(--muted); font-weight: 500; font-size: 12px; }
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
dialog { width: min(380px, calc(100% - 24px)); color: var(--ink); overflow-wrap: anywhere; }
dialog::backdrop { background: rgba(20,39,35,.42); }
header { display: flex; align-items: center; justify-content: space-between; margin-bottom: 14px; }
dl { display: grid; grid-template-columns: auto 1fr; gap: 12px; margin: 0; line-height: 1.7; }
dt { color: var(--muted); }
dd { margin: 0; font-variant-numeric: tabular-nums; }
@media (max-width: 560px) {
  .collection { flex-direction: column; gap: 2px; }
}
</style>
