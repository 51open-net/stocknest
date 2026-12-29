<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { ChartCandlestick, RefreshCw } from '@lucide/vue'
import { requestQuotes } from '../api/market'
import DataTable from '../components/DataTable.vue'
import MinutePull from '../components/MinutePull.vue'
import type { Quote } from '../types/market'

const quotes = ref<Quote[]>([])
const pending = ref<'ListQuotes' | 'RefreshQuotes'>()
const loaded = ref(false)
const error = ref('')
const status = ref('')
const failed = ref<string[]>([])
const minutePull = ref<InstanceType<typeof MinutePull>>()
const actionsDisabled = computed(() => !!pending.value)
defineExpose({
  actionsDisabled,
  refresh: () => request('RefreshQuotes'),
  openMinutes: (symbol?: string) => minutePull.value?.open(symbol),
})

async function request(method: 'ListQuotes' | 'RefreshQuotes') {
  if (pending.value) return
  pending.value = method
  error.value = status.value = ''
  try {
    const data = await requestQuotes(method)
    loaded.value = true
    quotes.value = data.quotes ?? []
    failed.value = data.failedSymbols ?? []
    if (method === 'RefreshQuotes') {
      if (failed.value.length) error.value = failed.value.join('、') + ' 未能刷新，已保留上次报价'
      else status.value = '已刷新开启采集的股票'
    }
  } catch (e) {
    error.value = e instanceof TypeError ? '无法连接行情服务，请稍后重试' : e instanceof Error ? e.message : '请求失败'
  } finally {
    pending.value = undefined
  }
}

function price(value: string, currency: string) {
  return Number(value).toLocaleString('zh-CN', { minimumFractionDigits: currency === 'HKD' ? 3 : 2, maximumFractionDigits: 6 })
}
function change(value: string) {
  return (Number(value) > 0 ? '+' : '') + Number(value).toFixed(2) + '%'
}
onMounted(() => request('ListQuotes'))
</script>

<template>
  <section class="quotes" aria-label="行情快照" :aria-busy="!!pending">
    <div class="tools">
      <MinutePull ref="minutePull" :disabled="actionsDisabled" />
      <button v-if="loaded" class="secondary-button" :disabled="actionsDisabled" @click="request('RefreshQuotes')">
        <RefreshCw :size="14" />{{ pending === 'RefreshQuotes' ? '刷新中…' : '刷新行情' }}
      </button>
    </div>
    <p v-if="error" class="message negative-text" role="alert">{{ error }}</p>
    <p v-else-if="status" class="message positive-text" role="status">{{ status }}</p>
    <div v-if="!loaded" class="panel empty-table">
      <span v-if="pending">正在加载行情…</span>
      <button v-else class="secondary-button" @click="request('ListQuotes')"><RefreshCw :size="14" />重试</button>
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
        <td><time :datetime="q.quotedAt">{{ q.quotedAt.slice(11, 19) }}<small>{{ q.quotedAt.slice(0, 10) }}</small></time>
          <small v-if="failed.includes(q.symbol)" class="negative-text">刷新失败</small>
        </td>
      </tr>
    </DataTable>
  </section>
</template>

<style scoped>
.quotes { display: grid; gap: 10px; min-width: 0; font-size: 13px; }
.tools { display: flex; align-items: center; gap: 10px; flex-wrap: wrap; justify-content: flex-end; }
button:disabled { opacity: .55; cursor: default; }
.message { overflow-wrap: anywhere; }
small.negative-text { color: var(--negative); }
</style>
