<script setup lang="ts">
import { nextTick, onMounted, ref } from 'vue'
import { Clock3, Plus, Save, Trash2, X } from '@lucide/vue'
import { addExchange, listExchanges, setTradingHours } from '../api/market'
import DataTable from '../components/DataTable.vue'
import AppMessage from '../components/AppMessage.vue'
import { errorMessage, notify } from '../stores/messages'
import type { Exchange } from '../types/market'

const exchanges = ref<Exchange[]>([])
const editor = ref<HTMLDialogElement>()
const draft = ref<Exchange>()
const creating = ref(false)
const loading = ref(false)
const saving = ref(false)
const error = ref('')
const loadFailed = ref(false)
const zones = ['Asia/Shanghai', 'Asia/Hong_Kong', 'America/New_York', 'Asia/Tokyo', 'Asia/Singapore', 'Europe/London', 'UTC']
const sources = [
  { value: 'eastmoney', label: '东方财富' },
  { value: 'futu', label: '富途牛牛' },
  { value: 'yahoo', label: 'Yahoo Finance' },
  { value: 'tencent', label: '腾讯财经' },
]
const sourceLabel = (value: string) => sources.find(source => source.value === value)?.label ?? value

async function load() {
  loading.value = true
  loadFailed.value = false
  try {
    const data = await listExchanges()
    exchanges.value = data.exchanges ?? []
  } catch {
    loadFailed.value = true
  } finally {
    loading.value = false
  }
}

async function edit(row?: Exchange) {
  error.value = ''
  creating.value = !row
  draft.value = row ? {
    ...row,
    sessions: row.sessions.map(s => ({ ...s })),
    primarySource: row.primarySource || 'eastmoney',
    backupSources: [...(row.backupSources ?? [])],
  } : {
    code: '', name: '', timeZone: 'Asia/Shanghai', sessions: [{ open: '09:30', close: '16:00' }],
    primarySource: 'eastmoney', backupSources: ['yahoo', 'tencent'],
  }
  await nextTick()
  editor.value?.showModal()
}

async function save() {
  if (!draft.value || saving.value) return
  const { sessions } = draft.value
  if (sessions.some((s, i) => s.open >= s.close || (i > 0 && s.open < sessions[i - 1].close))) {
    error.value = '开市时间须早于闭市时间，各时段须按顺序填写且不能重叠'
    return
  }
  draft.value.backupSources = draft.value.backupSources.filter(source => source !== draft.value?.primarySource)
  saving.value = true
  error.value = ''
  try {
    const saved = creating.value
      ? await addExchange(draft.value)
      : await setTradingHours(draft.value)
    const index = exchanges.value.findIndex(e => e.code === saved.code)
    if (index < 0) exchanges.value.push(saved)
    else exchanges.value[index] = saved
    editor.value?.close()
    notify('success', creating.value ? '已添加市场 ' + saved.name : saved.name + '市场设置已保存')
  } catch (e) {
    error.value = errorMessage(e, '保存失败，请稍后重试')
  } finally {
    saving.value = false
  }
}
onMounted(load)
</script>

<template>
  <section class="exchanges" aria-label="交易市场" :aria-busy="loading">
    <div class="toolbar">
      <h2>市场列表 <small>{{ exchanges.length }}</small></h2>
      <button class="primary-button" :disabled="loading || loadFailed" @click="edit()"><Plus :size="16" />新增市场</button>
    </div>
    <div v-if="!exchanges.length" class="empty-table">
      <AppMessage v-if="loadFailed" type="error" :retry="load">无法加载交易市场</AppMessage>
      <AppMessage v-else-if="loading" type="loading">正在加载交易市场…</AppMessage>
      <AppMessage v-else>暂无交易市场</AppMessage>
    </div>
    <DataTable v-else :columns="['市场', '时区', '开市 / 闭市', '行情源', '操作']">
      <tr v-for="row in exchanges" :key="row.code">
        <th scope="row">{{ row.name }}<small>{{ row.code }}</small></th>
        <td>{{ row.timeZone }}</td>
        <td><div v-for="s in row.sessions" :key="s.open">{{ s.open }} – {{ s.close }}</div></td>
        <td><strong>{{ sourceLabel(row.primarySource || 'eastmoney') }}</strong><small v-if="row.backupSources?.length">备用：{{ row.backupSources.map(sourceLabel).join('、') }}</small></td>
        <td>
          <button class="secondary-button" :aria-label="row.name + '设置市场'" @click="edit(row)"><Clock3 :size="14" />设置市场</button>
        </td>
      </tr>
    </DataTable>

    <dialog ref="editor" class="panel" aria-labelledby="editor-title" @cancel="saving && $event.preventDefault()">
      <form v-if="draft" @submit.prevent="save">
        <div class="toolbar">
          <h2 id="editor-title">{{ creating ? '新增市场' : draft.name + ' · 设置市场' }}</h2>
          <button type="button" class="icon-button" aria-label="关闭" :disabled="saving" @click="editor?.close()"><X :size="18" /></button>
        </div>
        <fieldset :disabled="saving">
          <template v-if="creating">
            <label>市场代码<input v-model.trim="draft.code" required pattern="[A-Za-z][A-Za-z0-9]{1,11}" maxlength="12"
              placeholder="2 至 12 位字母或数字，字母开头" autocapitalize="characters" /></label>
            <label>市场名称<input v-model.trim="draft.name" required maxlength="64" placeholder="例如 东京证券交易所" /></label>
            <label>当地时区<input v-model.trim="draft.timeZone" required maxlength="64" list="zones" /></label>
            <datalist id="zones"><option v-for="zone in zones" :key="zone" :value="zone" /></datalist>
          </template>
          <p v-else class="muted">{{ draft.code }} · {{ draft.timeZone }}</p>
          <label>主行情源
            <select v-model="draft.primarySource" @change="draft.backupSources = draft.backupSources.filter(source => source !== draft?.primarySource)">
              <option v-for="source in sources" :key="source.value" :value="source.value">{{ source.label }}</option>
            </select>
          </label>
          <fieldset class="backup-sources">
            <legend>备用行情源</legend>
            <label v-for="source in sources" :key="source.value" class="checkbox-label">
              <input v-model="draft.backupSources" type="checkbox" :value="source.value" :disabled="source.value === draft.primarySource" />
              {{ source.label }}
            </label>
          </fieldset>
          <div v-for="(s, i) in draft.sessions" :key="i" class="session">
            <label>开市时间<input v-model="s.open" required type="time" /></label>
            <label>闭市时间<input v-model="s.close" required type="time" /></label>
            <button v-if="draft.sessions.length > 1" class="icon-button" type="button" title="删除时段" :aria-label="'删除时段 ' + (i + 1)"
              @click="draft.sessions.splice(i, 1)"><Trash2 :size="16" /></button>
          </div>
          <button type="button" class="secondary-button" @click="draft.sessions.push({ open: '', close: '' })"><Plus :size="14" />添加时段</button>
        </fieldset>
        <AppMessage v-if="error" type="error">{{ error }}</AppMessage>
        <footer>
          <button type="button" class="secondary-button" :disabled="saving" @click="editor?.close()">取消</button>
          <button class="primary-button" :disabled="saving"><Save :size="14" />{{ saving ? '保存中…' : '保存' }}</button>
        </footer>
      </form>
    </dialog>
  </section>
</template>

<style scoped>
.exchanges { font-size: 13px; overflow-wrap: anywhere; }
.toolbar, footer { display: flex; justify-content: space-between; align-items: center; gap: 10px; margin-bottom: 16px; }
h2 { font-size: 16px; }
h2 small, .muted { font-weight: 500; color: #60736c; font-size: 12px; }
h2 small { margin-left: 5px; }
td div + div { margin-top: 5px; }
dialog { width: min(440px, calc(100% - 24px)); color: var(--ink); }
dialog::backdrop { background: rgba(20,39,35,.42); }
fieldset { display: grid; gap: 16px; border: none; padding: 0; margin: 0; min-width: 0; }
fieldset > button { justify-self: start; }
label { display: grid; gap: 7px; font-size: 12px; min-width: 0; }
input { width: 100%; min-width: 0; height: 38px; padding: 0 8px; color: var(--ink); border: 1px solid var(--line); border-radius: 6px; background: white; font-size: 14px; }
select { width: 100%; min-width: 0; height: 38px; padding: 0 8px; color: var(--ink); border: 1px solid var(--line); border-radius: 6px; background: white; font-size: 14px; }
input:focus { outline: 2px solid var(--positive); }
.backup-sources { display: flex; flex-wrap: wrap; gap: 10px 16px; border: none; padding: 0; margin: 0; }
.backup-sources legend { width: 100%; font-size: 12px; }
.checkbox-label { display: flex; align-items: center; gap: 7px; }
.checkbox-label input { width: 16px; height: 16px; }
.session { display: grid; grid-template-columns: minmax(0,1fr) minmax(0,1fr) auto; align-items: end; gap: 9px; }
form .app-message { margin-top: 14px; }
footer { justify-content: flex-end; margin: 22px 0 0; }
</style>
