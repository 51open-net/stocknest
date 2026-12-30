<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { ChartCandlestick } from '@lucide/vue'
import { requestQuotes } from '../api/market'
import DataTable from '../components/DataTable.vue'
import AppMessage from '../components/AppMessage.vue'
import { errorMessage } from '../stores/messages'
import type { Quote } from '../types/market'

const quotes = ref<Quote[]>([])
const pending = ref(false)
const loaded = ref(false)
const error = ref('')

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
        <th scope="row">{{ q.name }}<small>{{ q.symbol }}</small></th>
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
</style>
