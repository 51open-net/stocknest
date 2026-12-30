<script setup lang="ts">
import { nextTick, onMounted, ref } from 'vue'
import { Clock3, Plus, Save, Trash2 } from '@lucide/vue'
import { addExchange, listExchanges, setTradingHours } from '../api/market'
import DataTable from '../components/DataTable.vue'
import AppMessage from '../components/AppMessage.vue'
import DialogShell from '../components/DialogShell.vue'
import PageToolbar from '../components/PageToolbar.vue'
import { errorMessage, notify } from '../stores/messages'
import type { Exchange } from '../types/market'

const exchanges = ref<Exchange[]>([])
const editor = ref<InstanceType<typeof DialogShell>>()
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

function backupOptions(index: number) {
  if (!draft.value) return sources
  const used = new Set(draft.value.backupSources.filter((_source, current) => current !== index))
  return sources.filter(source => source.value === draft.value?.backupSources[index]
    || (source.value !== draft.value?.primarySource && !used.has(source.value)))
}

function addBackupSource() {
  const current = draft.value
  if (!current) return
  const source = sources.find(item => item.value !== current.primarySource && !current.backupSources.includes(item.value))
  if (source) current.backupSources.push(source.value)
}

function removeBackupSource(index: number) {
  draft.value?.backupSources.splice(index, 1)
}

function changePrimarySource() {
  if (!draft.value) return
  draft.value.backupSources = draft.value.backupSources.filter(source => source !== draft.value?.primarySource)
}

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
    primarySource: 'eastmoney', backupSources: ['yahoo'],
  }
  await nextTick()
  editor.value?.open()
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
    <PageToolbar title="市场列表" :count="exchanges.length">
      <button class="primary-button" :disabled="loading || loadFailed" @click="edit()"><Plus :size="16" />新增市场</button>
    </PageToolbar>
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

    <DialogShell ref="editor" :title="creating ? '新增市场' : draft?.name + ' · 设置市场'" labelledby="editor-title" :close-disabled="saving">
      <form v-if="draft" @submit.prevent="save">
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
            <select v-model="draft.primarySource" @change="changePrimarySource">
              <option v-for="source in sources" :key="source.value" :value="source.value">{{ source.label }}</option>
            </select>
          </label>
          <fieldset class="backup-sources">
            <legend>备用行情源 <small>按列表顺序依次尝试</small></legend>
            <div v-for="(source, index) in draft.backupSources" :key="source" class="backup-source-row">
              <span class="backup-priority" :aria-label="'优先级 ' + (index + 1)">{{ index + 1 }}</span>
              <select v-model="draft.backupSources[index]" :aria-label="'第 ' + (index + 1) + ' 优先备用行情源'">
                <option v-for="option in backupOptions(index)" :key="option.value" :value="option.value">{{ option.label }}</option>
              </select>
              <button class="icon-button remove-source" type="button" title="删除备用行情源" :aria-label="'删除第 ' + (index + 1) + ' 个备用行情源'"
                @click="removeBackupSource(index)"><Trash2 :size="16" /></button>
            </div>
            <button type="button" class="secondary-button add-source" :disabled="draft.backupSources.length >= sources.length - 1" @click="addBackupSource">
              <Plus :size="14" />添加备用行情源
            </button>
            <small v-if="!draft.backupSources.length" class="backup-source-empty">尚未添加备用行情源</small>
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
    </DialogShell>
  </section>
</template>

<style scoped>
.exchanges { font-size: 13px; overflow-wrap: anywhere; }
.muted { font-weight: 500; color: #60736c; font-size: 12px; }
td div + div { margin-top: 5px; }
fieldset { display: grid; gap: 16px; border: none; padding: 0; margin: 0; min-width: 0; }
fieldset > button { justify-self: start; }
label { display: grid; gap: 7px; font-size: 12px; min-width: 0; }
input { width: 100%; min-width: 0; height: 38px; padding: 0 8px; color: var(--ink); border: 1px solid var(--line); border-radius: 6px; background: white; font-size: 14px; }
select { width: 100%; min-width: 0; height: 38px; padding: 0 8px; color: var(--ink); border: 1px solid var(--line); border-radius: 6px; background: white; font-size: 14px; }
input:focus { outline: 2px solid var(--positive); }
.backup-sources { display: grid; gap: 10px; border: none; padding: 0; margin: 0; }
.backup-sources legend { width: 100%; margin-bottom: 8px; font-size: 12px; }
.backup-sources legend small { margin-left: 6px; color: var(--muted); font-size: 11px; font-weight: 400; }
.backup-source-row { display: grid; grid-template-columns: 24px minmax(0, 1fr) auto auto; align-items: center; gap: 7px; }
.backup-priority { display: grid; place-items: center; width: 22px; height: 22px; border-radius: 50%; color: var(--positive); background: var(--row-hover); font-size: 11px; font-weight: 700; }
.backup-source-row select { min-width: 0; }
.backup-source-row .icon-button { width: 30px; height: 30px; }
.backup-source-row .remove-source { color: var(--negative); }
.add-source { justify-self: start; }
.backup-source-empty { color: var(--muted); font-size: 12px; }
.session { display: grid; grid-template-columns: minmax(0,1fr) minmax(0,1fr) auto; align-items: end; gap: 9px; }
form .app-message { margin-top: 14px; }
</style>
