<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { Database, Plus, RefreshCw } from '@lucide/vue'

type Stock = { symbol: string; name: string; currency: string }
const stocks = ref<Stock[]>([])
const input = ref<HTMLInputElement>()
const symbol = ref('')
const loading = ref(false)
const loaded = ref(false)
const saving = ref(false)
const error = ref('')
const status = ref('')

async function request<T>(method: 'ListStocks' | 'AddStock', body: { symbol?: string } = {}): Promise<T> {
  const response = await fetch('/stocknest.market.v1.MarketService/' + method, {
    method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body),
  })
  if (!response.headers.get('content-type')?.includes('application/json')) throw new Error('无法连接股票库')
  const data = await response.json()
  if (!response.ok) throw new Error(data.message || '请求失败，请重试')
  return data
}

async function load() {
  loading.value = true
  error.value = ''
  try {
    const data = await request<{ stocks?: Stock[] }>('ListStocks')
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
    const stock = await request<Stock>('AddStock', { symbol: symbol.value.toUpperCase() })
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
    <table v-else>
      <thead><tr><th>股票代码</th><th>名称</th><th>币种</th></tr></thead>
      <tbody>
        <tr v-for="stock in stocks" :key="stock.symbol">
          <th scope="row">{{ stock.symbol }}</th><td>{{ stock.name }}</td><td>{{ stock.currency }}</td>
        </tr>
      </tbody>
    </table>
  </section>
</template>

<style scoped>
.stocks { font-size: 13px; }
form { display: flex; gap: 10px; max-width: 440px; }
input { flex: 1; min-width: 0; height: 38px; padding: 0 10px; color: var(--ink); border: 1px solid var(--line); border-radius: 6px; }
input:focus { outline: 2px solid var(--positive); }
button:disabled { cursor: default; opacity: .55; }
form + p { margin-top: 12px; }
h2 { margin: 28px 0 12px; font-size: 16px; }
small, thead th { color: var(--muted); font-weight: 500; font-size: 12px; }
small { margin-left: 6px; }
table { width: 100%; border-collapse: collapse; text-align: left; background: var(--panel); }
th, td { padding: 13px 12px; border-bottom: 1px solid var(--line); }
th, td:last-child { white-space: nowrap; }
td { overflow-wrap: anywhere; }
</style>
