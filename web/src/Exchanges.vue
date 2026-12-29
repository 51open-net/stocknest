<script setup lang="ts">
import { nextTick, onMounted, ref } from 'vue'
import { Clock3, Plus, RefreshCw, Save, Trash2, X } from '@lucide/vue'

type Session = { open: string; close: string }
type Exchange = { code: string; name: string; timeZone: string; sessions: Session[] }
const exchanges = ref<Exchange[]>([])
const editor = ref<HTMLDialogElement>()
const draft = ref<Exchange>()
const creating = ref(false)
const loading = ref(false)
const saving = ref(false)
const error = ref('')
const status = ref('')
const loadFailed = ref(false)
const zones = ['Asia/Shanghai', 'Asia/Hong_Kong', 'America/New_York', 'Asia/Tokyo', 'Asia/Singapore', 'Europe/London', 'UTC']

async function request<T>(method: string, body: object = {}): Promise<T> {
  const response = await fetch('/stocknest.market.v1.MarketService/' + method, {
    method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body),
  })
  const data = await response.json()
  if (!response.ok) throw new Error(data.message || '请求失败，请重试')
  return data
}

async function load() {
  loading.value = true
  loadFailed.value = false
  try {
    const data = await request<{ exchanges?: Exchange[] }>('ListExchanges')
    exchanges.value = data.exchanges ?? []
  } catch {
    loadFailed.value = true
  } finally {
    loading.value = false
  }
}

async function edit(row?: Exchange) {
  error.value = status.value = ''
  creating.value = !row
  draft.value = row ? { ...row, sessions: row.sessions.map(s => ({ ...s })) }
    : { code: '', name: '', timeZone: 'Asia/Shanghai', sessions: [{ open: '09:30', close: '16:00' }] }
  await nextTick()
  editor.value?.showModal()
}

async function save() {
  if (!draft.value || saving.value) return
  const { code, sessions } = draft.value
  if (sessions.some((s, i) => s.open >= s.close || (i > 0 && s.open < sessions[i - 1].close))) {
    error.value = '开市时间须早于闭市时间，各时段须按顺序填写且不能重叠'
    return
  }
  saving.value = true
  error.value = ''
  try {
    const saved = creating.value
      ? await request<Exchange>('AddExchange', draft.value)
      : await request<Exchange>('SetTradingHours', { code, sessions })
    const index = exchanges.value.findIndex(e => e.code === saved.code)
    if (index < 0) exchanges.value.push(saved)
    else exchanges.value[index] = saved
    status.value = saved.name + '交易时段已保存'
    editor.value?.close()
  } catch (e) {
    error.value = e instanceof Error && !(e instanceof TypeError || e instanceof SyntaxError) ? e.message : '保存失败，请稍后重试'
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
    <p v-if="status" role="status" class="positive-text">{{ status }}</p>
    <div v-if="loadFailed" class="empty-table">
      <p role="alert">无法加载交易市场</p>
      <button class="secondary-button" @click="load"><RefreshCw :size="14" />重试</button>
    </div>
    <p v-else-if="!exchanges.length" class="empty-table">{{ loading ? '正在加载交易市场…' : '暂无交易市场' }}</p>
    <template v-else>
      <div class="row headings"><span>市场</span><span>时区</span><span>开市 / 闭市</span><span>行情源</span></div>
      <article v-for="row in exchanges" :key="row.code" class="row">
        <strong>{{ row.name }} <small>{{ row.code }}</small></strong>
        <span class="zone">{{ row.timeZone }}</span>
        <div class="hours"><span v-for="s in row.sessions" :key="s.open">{{ s.open }} – {{ s.close }}</span></div>
        <span v-if="['SH', 'SZ', 'HK', 'US'].includes(row.code)" class="positive-text">已接入</span>
        <span v-else class="muted">未接入行情</span>
        <button class="secondary-button" :aria-label="row.name + '设置时段'" @click="edit(row)"><Clock3 :size="14" />设置时段</button>
      </article>
    </template>

    <dialog ref="editor" class="panel" aria-labelledby="editor-title" @cancel="saving && $event.preventDefault()">
      <form v-if="draft" @submit.prevent="save">
        <div class="toolbar">
          <h2 id="editor-title">{{ creating ? '新增市场' : draft.name + ' · 设置时段' }}</h2>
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
          <div v-for="(s, i) in draft.sessions" :key="i" class="session">
            <label>开市时间<input v-model="s.open" required type="time" /></label>
            <label>闭市时间<input v-model="s.close" required type="time" /></label>
            <button v-if="draft.sessions.length > 1" class="icon-button" type="button" title="删除时段" :aria-label="'删除时段 ' + (i + 1)"
              @click="draft.sessions.splice(i, 1)"><Trash2 :size="16" /></button>
          </div>
          <button type="button" class="secondary-button" @click="draft.sessions.push({ open: '', close: '' })"><Plus :size="14" />添加时段</button>
        </fieldset>
        <p v-if="error" role="alert" class="negative-text">{{ error }}</p>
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
small, .muted, .zone, .headings { font-weight: 500; color: #60736c; font-size: 12px; }
small { margin-left: 5px; }
.row { display: grid; grid-template-columns: minmax(0, 1.2fr) 1fr 1fr 80px 102px; align-items: center; gap: 12px; padding: 14px 16px; }
article { background: var(--panel); border-bottom: 1px solid var(--line); }
.hours { font-variant-numeric: tabular-nums; display: grid; gap: 5px; white-space: nowrap; }
dialog { width: min(440px, calc(100% - 24px)); color: var(--ink); }
dialog::backdrop { background: rgba(20,39,35,.42); }
fieldset { display: grid; gap: 16px; border: none; padding: 0; margin: 0; min-width: 0; }
fieldset > button { justify-self: start; }
label { display: grid; gap: 7px; font-size: 12px; min-width: 0; }
input { width: 100%; min-width: 0; height: 38px; padding: 0 8px; color: var(--ink); border: 1px solid var(--line); border-radius: 6px; background: white; font-size: 14px; }
input:focus { outline: 2px solid var(--positive); }
.session { display: grid; grid-template-columns: minmax(0,1fr) minmax(0,1fr) auto; align-items: end; gap: 9px; }
.negative-text { margin-top: 14px; }
footer { justify-content: flex-end; margin: 22px 0 0; }
@media (max-width: 970px) {
  .headings { display: none; }
  article.row { grid-template-columns: 1fr auto; gap: 8px; }
  .zone, .hours { grid-column: 1; }
  article > span:last-of-type { grid-area: 1 / 2; justify-self: end; }
  article button { grid-area: 3 / 2; }
  .positive-text[role="status"] { margin-bottom: 12px; }
}
</style>
