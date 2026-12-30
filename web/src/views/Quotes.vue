<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { ChartCandlestick } from '@lucide/vue'
import { useRouter } from 'vue-router'
import { requestQuotes } from '../api/market'
import DataTable from '../components/DataTable.vue'
import AppMessage from '../components/AppMessage.vue'
import { errorMessage } from '../stores/messages'
import type { Quote } from '../types/market'

const quotes = ref<Quote[]>([])
const pending = ref(false)
const loaded = ref(false)
const error = ref('')
const router = useRouter()

async function request() {
  if (pending.value) return
  pending.value = true
  error.value = ''
  try {
    const data = await requestQuotes()
    loaded.value = true
    quotes.value = data.quotes ?? []
  } catch (e) {
    error.value = errorMessage(e, '无法连接行情服务，请稍后重试')
  } finally {
    pending.value = false
  }
}

function price(value: string, currency: string) {
  return Number(value).toLocaleString('zh-CN', { minimumFractionDigits: currency === 'HKD' ? 3 : 2, maximumFractionDigits: 6 })
}
function change(value: string) {
  return (Number(value) > 0 ? '+' : '') + Number(value).toFixed(2) + '%'
}
function openQuote(symbol: string) {
  router.push({ name: 'quote-detail', params: { symbol } })
}
onMounted(request)
</script>

<template>
  <section class="quotes" aria-label="行情快照" :aria-busy="!!pending">
    <div v-if="!loaded" class="panel empty-table">
      <AppMessage v-if="pending" type="loading">正在加载行情…</AppMessage>
      <AppMessage v-else type="error" :retry="request">{{ error }}</AppMessage>
    </div>
    <div v-else-if="!quotes.length" class="panel empty-table">
      <ChartCandlestick :size="32" /><h2>暂无行情快照</h2>
      <p>仅显示已保存的报价</p>
    </div>
    <DataTable v-else align="right" :columns="['股票', '最新价', '涨跌幅', '昨收', '今开', '最高', '最低', '成交量', '报价时间']">
      <tr v-for="q in quotes" :key="q.symbol">
        <th scope="row"><button class="stock-link" :aria-label="'查看 ' + q.name + ' K 线'" @click="openQuote(q.symbol)">{{ q.name }}<small>{{ q.symbol }}</small></button></th>
        <td><strong>{{ price(q.price, q.currency) }}</strong><small>{{ q.currency }}</small></td>
        <td :class="{ 'positive-text': +q.changePercent > 0, 'negative-text': +q.changePercent < 0 }">{{ change(q.changePercent) }}</td>
        <td v-for="key in (['previousClose', 'open', 'high', 'low'] as const)" :key="key">{{ price(q[key], q.currency) }}</td>
        <td>{{ Number(q.volume ?? 0).toLocaleString('zh-CN') }} {{ q.currency === 'CNY' ? '手' : '股' }}</td>
        <td><time :datetime="q.quotedAt">{{ q.quotedAt.slice(11, 19) }}<small>{{ q.quotedAt.slice(0, 10) }}</small></time></td>
      </tr>
    </DataTable>
  </section>
</template>

<style scoped>
.quotes { display: grid; gap: 10px; min-width: 0; font-size: 13px; }
button:disabled { opacity: .55; cursor: default; }
.stock-link { display: block; width: 100%; margin: -13px -10px; padding: 13px 10px; border: 0; color: inherit; background: transparent; text-align: left; font-weight: 650; }
.stock-link:hover { color: var(--positive); text-decoration: underline; }
.stock-link:focus-visible { outline: 2px solid var(--accent); outline-offset: -2px; }
@media (max-width: 560px) { .stock-link { margin-inline: -6px; padding-inline: 6px; } }
</style>
