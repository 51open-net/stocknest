<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { ChevronRight, Database, Plus, RefreshCw, X } from '@lucide/vue'
import { addStock, listExchanges, listStocks, setStockCollection } from '../api/market'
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
const input = ref<HTMLInputElement>()
const symbol = ref('')
const loading = ref(false)
const loaded = ref(false)
const saving = ref(false)
const error = ref('')
const status = ref('')

const updating = ref(new Set<string>())

async function toggleCollection(stock: Stock) {
  if (updating.value.has(stock.symbol)) return
  updating.value.add(stock.symbol)
  error.value = status.value = ''
  try {
    const updated = await setStockCollection(stock.symbol, !stock.collectionEnabled)
    stock.collectionEnabled = !!updated.collectionEnabled
    status.value = stock.name + (stock.collectionEnabled ? '已开启采集' : '已停用采集')
  } catch (e) {
    error.value = e instanceof Error ? e.message : '无法更新采集设置'
  } finally {
    updating.value.delete(stock.symbol)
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
  error.value = ''
  try {
    const data = await listStocks()
    stocks.value = data.stocks ?? []
    loaded.value = true
  } catch {
    error.value = '无法加载股票库，请重试'
  } finally {
    loading.value = false
  }
}

async function add() {
  if (!loaded.value || saving.value || !symbol.value) return
  input.value?.focus()
  input.value?.select()
  saving.value = true
  error.value = status.value = ''
  try {
    const stock = await addStock(symbol.value.toUpperCase())
    const exists = stocks.value.some(row => row.symbol === stock.symbol)
    if (!exists) stocks.value.unshift(stock)
    const label = `${stock.name}（${stock.symbol}）`
    status.value = exists ? label + '已在股票库中' : '已添加 ' + label
    symbol.value = ''
  } catch (e) {
    error.value = e instanceof Error && !(e instanceof TypeError) ? e.message : '无法连接股票库，请稍后重试'
  } finally {
    saving.value = false
  }
}

onMounted(() => {
  input.value?.focus()
  loadExchanges()
  load()
})
</script>

<template>
  <section class="stocks" aria-label="股票库" :aria-busy="loading || saving">
    <form @submit.prevent="add">
      <input ref="input" v-model.trim="symbol" aria-label="股票代码" placeholder="600519、00700 或 AAPL"
        maxlength="16" :readonly="saving" autocomplete="off" autocapitalize="characters" spellcheck="false" required />
      <button class="primary-button" :disabled="!loaded || saving || !symbol">
        <Plus :size="16" />{{ saving ? '添加中…' : '添加股票' }}
      </button>
    </form>
    <p v-if="error" class="negative-text" role="alert">{{ error }}</p>
    <p v-else-if="status" class="positive-text" role="status">{{ status }}</p>
    <h2>股票库 <small v-if="loaded">{{ stocks.length }} 只</small></h2>
    <div v-if="!loaded" class="empty-table">
      <span v-if="loading">正在加载股票库…</span>
      <button v-else class="secondary-button" @click="load"><RefreshCw :size="14" />重试</button>
    </div>
    <div v-else-if="!stocks.length" class="empty-table">
      <Database :size="30" /><p>股票库暂无股票</p>
    </div>
    <DataTable v-else :columns="['股票代码', '名称', '所属市场', '币种', '数据采集']">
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
      <p v-else-if="loadingExchanges" role="status">正在加载市场详情…</p>
      <div v-else>
        <p role="alert">{{ exchangeError ? '无法加载市场详情' : '暂无 ' + selectedCode + ' 市场资料' }}</p>
        <button class="secondary-button" @click="loadExchanges"><RefreshCw :size="14" />重试</button>
      </div>
    </dialog>
  </section>
</template>

<style scoped>
.stocks { font-size: 13px; }
form { display: flex; gap: 10px; max-width: 440px; }
input { flex: 1; min-width: 0; height: 38px; padding: 0 10px; color: var(--ink); border: 1px solid var(--line); border-radius: 6px; }
input:focus { outline: 2px solid var(--positive); }
button:disabled { cursor: default; opacity: .55; }
form + p { margin-top: 12px; }
h2 { font-size: 16px; }
.stocks > h2 { margin: 28px 0 12px; }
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
dialog { width: min(380px, calc(100% - 24px)); color: var(--ink); overflow-wrap: anywhere; }
dialog::backdrop { background: rgba(20,39,35,.42); }
header { display: flex; align-items: center; justify-content: space-between; margin-bottom: 14px; }
dl { display: grid; grid-template-columns: auto 1fr; gap: 12px; margin: 0; line-height: 1.7; }
dt { color: var(--muted); }
dd { margin: 0; font-variant-numeric: tabular-nums; }
.secondary-button { margin-top: 12px; }
@media (max-width: 560px) {
  .collection { flex-direction: column; gap: 2px; }
}
</style>
