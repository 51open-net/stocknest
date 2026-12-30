<script setup lang="ts">
import { computed, nextTick, onMounted, ref, watch } from 'vue'
import { ChevronDown, Save, X } from '@lucide/vue'
import { addStock, previewStock, searchStocks } from '../api/market'
import { errorMessage } from '../stores/messages'
import AppMessage from './AppMessage.vue'
import type { Exchange, Stock } from '../types/market'

const props = defineProps<{ exchanges: Map<string, Exchange> }>()
const emit = defineEmits<{ close: []; saved: [stock: Stock] }>()
const dialog = ref<HTMLDialogElement>()
type Match = Pick<Stock, 'symbol' | 'name'>
const input = ref<HTMLInputElement>()
const options = ref<HTMLUListElement>()
const name = ref('')
const matches = ref<Match[]>([])
const selected = ref<Match>()
const expanded = ref(false)
const active = ref(-1)
const searching = ref(false)
const preview = ref<Awaited<ReturnType<typeof previewStock>>>()
const searchRetry = ref(0)
const previewRetry = ref(0)
const saving = ref(false)
const error = ref('')
const canSave = computed(() => preview.value && !preview.value.exists && !saving.value && !expanded.value)

function market(symbol: string) {
  const code = symbol.split('.')[0]
  return props.exchanges.get(code)?.name ?? code
}

watch([name, searchRetry], ([query], _, onCleanup) => {
  selected.value = undefined
  matches.value = []
  expanded.value = false
  active.value = -1
  error.value = ''
  searching.value = !!query
  if (!query) return
  const controller = new AbortController()
  const timer = window.setTimeout(async () => {
    try {
      const result = await searchStocks(query, controller.signal)
      if (controller.signal.aborted) return
      matches.value = result.matches ?? []
      if (matches.value.length === 1) selected.value = matches.value[0]
      else expanded.value = matches.value.length > 1
    } catch (e) {
      if (!controller.signal.aborted) error.value = errorMessage(e, '无法搜索股票，请稍后重试')
    } finally {
      if (!controller.signal.aborted) searching.value = false
    }
  }, 350)
  onCleanup(() => {
    window.clearTimeout(timer)
    controller.abort()
  })
}, { flush: 'sync' })

watch([selected, previewRetry], async ([match], _, onCleanup) => {
  preview.value = undefined
  error.value = ''
  if (!match) return
  const controller = new AbortController()
  onCleanup(() => controller.abort())
  try {
    const result = await previewStock(match.symbol, controller.signal)
    if (!controller.signal.aborted) preview.value = result
  } catch (e) {
    if (!controller.signal.aborted) error.value = errorMessage(e, '无法获取股票信息，请稍后重试')
  }
}, { flush: 'sync' })

function choose(match: Match) {
  selected.value = match
  active.value = matches.value.indexOf(match)
  expanded.value = false
}

function retry() {
  input.value?.focus()
  if (selected.value) previewRetry.value++
  else searchRetry.value++
}

function navigate(event: KeyboardEvent) {
  const count = matches.value.length
  if (event.isComposing || saving.value || count < 2) return
  if (event.key === 'Escape' && expanded.value) {
    expanded.value = false
  } else if (event.key === 'Enter' && expanded.value && active.value >= 0) {
    choose(matches.value[active.value])
  } else if (event.key === 'ArrowDown' || event.key === 'ArrowUp') {
    expanded.value = true
    const step = event.key === 'ArrowDown' ? 1 : -1
    active.value = active.value < 0 ? (step === 1 ? 0 : count - 1) : (active.value + step + count) % count
    nextTick(() => options.value?.children[active.value]?.scrollIntoView({ block: 'nearest' }))
  } else return
  event.preventDefault()
}

async function save() {
  if (!preview.value || !canSave.value) return
  saving.value = true
  error.value = ''
  try {
    const stock = await addStock(preview.value.stock.symbol)
    emit('saved', stock)
    dialog.value?.close()
  } catch (e) {
    error.value = errorMessage(e, '股票保存失败，请稍后重试')
  } finally {
    saving.value = false
  }
}

onMounted(() => dialog.value?.showModal())
</script>

<template>
  <dialog ref="dialog" class="panel" aria-labelledby="add-stock-title" @close="emit('close')" @cancel="saving && $event.preventDefault()">
    <header>
      <h2 id="add-stock-title">添加股票</h2>
      <button class="icon-button" aria-label="关闭" :disabled="saving" @click="dialog?.close()"><X :size="18" /></button>
    </header>
    <div class="search">
      <label for="stock-name">股票名称</label>
      <input id="stock-name" ref="input" v-model.trim="name" placeholder="例如 中国银行、腾讯控股、苹果" autofocus maxlength="64"
        role="combobox" aria-autocomplete="list" aria-controls="stock-options" :aria-expanded="expanded"
        :aria-activedescendant="expanded && active >= 0 ? 'stock-option-' + active : undefined"
        :readonly="saving" autocomplete="off" spellcheck="false" @keydown="navigate"
        @click="expanded = !saving && matches.length > 1" @blur="expanded = false" />
      <ChevronDown v-if="matches.length > 1" :size="16" />
      <ul v-show="expanded" id="stock-options" ref="options" role="listbox" aria-label="匹配的股票" @mousedown.prevent>
        <li v-for="(match, i) in matches" :id="'stock-option-' + i" :key="match.symbol" role="option"
          :aria-selected="selected?.symbol === match.symbol" :class="{ active: i === active }"
          @mousemove="active = i" @click="choose(match)">
          <span>{{ match.name }}</span><small>{{ market(match.symbol) }}</small><strong>{{ match.symbol }}</strong>
        </li>
      </ul>
    </div>
    <dl aria-live="polite">
      <dt>标准代码</dt><dd>{{ preview?.stock.symbol ?? '—' }}</dd>
      <dt>股票名称</dt><dd>{{ preview?.stock.name ?? '—' }}</dd>
      <dt>所属市场</dt><dd>{{ preview ? market(preview.stock.symbol) : '—' }}</dd>
      <dt>币种</dt><dd>{{ preview?.stock.currency ?? '—' }}</dd>
    </dl>
    <AppMessage v-if="error" type="error" :retry="preview ? undefined : retry">{{ error }}</AppMessage>
    <AppMessage v-else-if="preview?.exists" type="warning">该股票已在股票库中</AppMessage>
    <AppMessage v-else-if="searching" type="loading">正在搜索股票…</AppMessage>
    <AppMessage v-else-if="selected && !preview" type="loading">正在获取股票信息…</AppMessage>
    <AppMessage v-else-if="name && !matches.length">未找到匹配的股票</AppMessage>
    <AppMessage v-else-if="matches.length > 1 && !selected && !expanded">找到 {{ matches.length }} 条匹配结果，请选择股票</AppMessage>
    <footer>
      <button class="secondary-button" :disabled="saving" @click="dialog?.close()">取消</button>
      <button class="primary-button" :disabled="!canSave" @click="save">
        <Save :size="14" />{{ saving ? '保存中…' : '保存' }}
      </button>
    </footer>
  </dialog>
</template>

<style scoped>
dialog { width: min(440px, calc(100% - 24px)); color: var(--ink); overflow-wrap: anywhere; }
dialog::backdrop { background: rgba(20,39,35,.42); }
header, footer { display: flex; justify-content: space-between; align-items: center; gap: 10px; }
header { margin-bottom: 16px; }
h2 { font-size: 16px; }
.search { position: relative; display: grid; gap: 7px; }
label { font-size: 12px; }
input { width: 100%; min-width: 0; height: 38px; padding: 0 32px 0 8px; color: var(--ink); border: 1px solid var(--line); border-radius: 6px; background: white; font-size: 14px; }
input:focus { outline: 2px solid var(--positive); }
.search > svg { position: absolute; bottom: 11px; right: 10px; pointer-events: none; }
ul { position: absolute; top: calc(100% + 5px); width: 100%; max-height: 168px; overflow-y: auto; list-style: none; padding: 0; margin: 0; border: 1px solid var(--line); border-radius: 6px; background: white; box-shadow: 0 6px 18px #18302d1a; }
li { display: grid; grid-template-columns: 1fr minmax(0, 30%) auto; align-items: center; gap: 8px; min-height: 41px; padding: 6px 10px; cursor: pointer; }
li.active { background: var(--row-hover); }
li[aria-selected="true"] { color: var(--positive); }
small { color: var(--muted); text-align: right; }
strong { font-size: 12px; font-variant-numeric: tabular-nums; }
dl { display: grid; grid-template-columns: auto 1fr; gap: 12px 20px; margin: 18px 0 0; line-height: 1.6; }
dt { color: var(--muted); }
dd { margin: 0; }
.app-message { margin-top: 14px; }
button:disabled { cursor: default; opacity: .55; }
footer { justify-content: flex-end; margin-top: 22px; }
</style>
