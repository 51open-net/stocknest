<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { ChevronLeft, ChevronRight, Download, History, RefreshCw, Search, X } from '@lucide/vue'
import { getCollectionOverview, getTaskRun, listStockCollectionStatus, listTaskRuns } from '../api/monitor'
import { labels, tasks } from '../constants/monitor'
import type { Stock, Run, Overview, Detail } from '../types/monitor'
import { duration, stamp } from '../utils/monitor'

defineProps<{ watched: string[] }>()
defineEmits<{ pull: [symbol: string] }>()
const admin = ref(false)
const tab = ref('')
const error = ref('')
const busy = ref(false)
const overview = ref<Overview>()
const stocks = ref<Stock[]>([])
const runs = ref<Run[]>([])
const detail = ref<Detail>()
const drawer = ref<HTMLDialogElement>()
const keyword = ref('')
const filter = ref('')
const task = ref('')
const status = ref('')
const symbol = ref('')
const start = ref('')
const end = ref('')
const page = ref(1)
const tabs = ['运行概览', '执行记录', '股票采集状态']
const failures = ['failed','stale','delayed']
const abnormal = computed(() => stocks.value.filter(s => failures.includes(s.status)))
const visible = computed(() => stocks.value.filter(s =>
  (!filter.value || (filter.value === 'issues' ? failures.includes(s.status) : filter.value === s.status)) &&
  (s.symbol + s.name).toUpperCase().includes(keyword.value.toUpperCase())))
const schedules = computed(() => overview.value?.schedules ?? [])
const scheduler = computed(() => {
  const lines = schedules.value.filter(l => l.task === 'minutes')
  const live = lines.filter(l => l.next)
  return live.length > 1 ? 'duplicate' : live[0]?.status ?? lines[0]?.status ?? 'unknown'
})
const markets = computed(() => {
  const groups = new Map<string, Stock[]>()
  for (const stock of stocks.value) {
    if (stock.status === 'unwatched') continue
    const code = stock.symbol.split('.')[0]
    if (!groups.has(code)) groups.set(code, [])
    groups.get(code)!.push(stock)
  }
  return [...groups].map(([code, rows]) => ({
    code, count: rows.length, latest: String(Math.max(...rows.map(s => Number(s.latest ?? 0)))) ,
    closed: rows.every(s => s.status === 'closed'),
    problems: rows.filter(s => failures.includes(s.status)).length,
    pending: rows.filter(s => s.status === 'pending').length,
  }))
})
let timer: number
let generation = 0
async function load(target = tab.value) {
  const current = ++generation
  busy.value = true
  error.value = ''
  try {
    if (target === tabs[1]) {
      runs.value = []
      const result = await listTaskRuns({
        task: task.value, status: status.value, symbol: symbol.value.toUpperCase(), page: page.value,
        start: start.value ? Date.parse(start.value + 'T00:00:00+08:00') : 0,
        end: end.value ? Date.parse(end.value + 'T00:00:00+08:00') + 86400000 : 0,
      })
      if (current === generation) runs.value = result.runs ?? []
    } else {
      const data = await listStockCollectionStatus()
      if (current !== generation) return
      admin.value = !!data.admin
      stocks.value = (data.stocks ?? []).sort((a,b) => Number(failures.includes(b.status)) - Number(failures.includes(a.status)) || a.symbol.localeCompare(b.symbol))
      if (!admin.value) { target = tabs[2]; overview.value = undefined; runs.value = [] }
      if (!target) target = tabs[0]
      if (target === tabs[0]) {
        const summary = await getCollectionOverview()
        if (current === generation) overview.value = summary
      }
    }
  } catch (e) {
    if (current === generation) error.value = e instanceof Error ? e.message : '监控数据加载失败'
  } finally {
    if (current === generation) { tab.value = target; busy.value = false }
  }
}
function history(code = '') {
  symbol.value = code
  task.value = status.value = start.value = end.value = ''
  page.value = 1
  load(tabs[1])
}
async function open(run: Run) {
  if (!run.id) return
  try {
    detail.value = await getTaskRun(run.id)
    drawer.value?.showModal()
  } catch (e) { error.value = e instanceof Error ? e.message : '详情加载失败' }
}
function tooltip(r: Run) {
  return stamp(r.scheduled) + ' · ' + labels[r.status] + (r.id ? ' · 成功 ' + (r.succeeded ?? 0) + '/' + (r.total ?? 0) + ' · ' + duration(r) : '')
}
onMounted(() => {
  load()
  timer = window.setInterval(() => {
    if (!document.hidden && !busy.value && !drawer.value?.open && tab.value !== tabs[1]) load()
  }, 15000)
})
onUnmounted(() => { generation++; clearInterval(timer) })
</script>

<template>
  <section class="monitor" :aria-busy="busy">
    <header>
      <nav v-if="admin">
        <button v-for="name in tabs" :key="name" :aria-pressed="name === tab" @click="name === tabs[1] ? history() : load(name)">{{ name }}</button>
      </nav>
      <strong v-else-if="tab">我的自选股</strong>
      <div class="actions">
        <small v-if="tab !== tabs[1]">每 15 秒更新</small>
        <button class="secondary-button" :disabled="busy" @click="load()"><RefreshCw :size="14" />刷新</button>
      </div>
    </header>
    <p v-if="error" role="alert" class="negative-text">{{ error }}</p>
    <p v-if="!tab && busy">正在加载采集状态…</p>
    <template v-if="tab === tabs[0] && overview">
      <p v-if="overview.incomplete" class="negative-text" role="alert">近期监控写入异常，记录可能不完整。</p>
      <div class="metrics">
        <div>分钟线调度<strong :class="scheduler">{{ labels[scheduler] }}</strong><small>{{ stamp(overview.now, true) }} 更新</small></div>
        <div>今日检查<strong>{{ overview.today ?? 0 }}</strong><small :class="{ failed: overview.missed }">漏执行 {{ overview.missed ?? 0 }} 次</small></div>
        <div>近 24 小时成功率<strong>{{ overview.attempts ? ((overview.success ?? 0) * 100 / overview.attempts).toFixed(1) + '%' : '–' }}</strong><small>分钟线 · {{ overview.attempts ?? 0 }} 次尝试</small></div>
        <button @click="filter = 'issues'; keyword = ''; load(tabs[2])">异常股票<strong :class="{ failed: abnormal.length }">{{ abnormal.length }}</strong><small>连续失败或延迟 ›</small></button>
      </div>
      <h2>定时任务 <small>每分钟检查</small></h2>
      <div class="scroll"><table>
        <thead><tr><th>任务 / 实例</th><th>调度</th><th>心跳</th><th>上次检查</th><th>结果</th><th>最近成功</th><th>下次检查</th></tr></thead>
        <tbody><tr v-for="line in schedules" :key="line.instance + line.task">
          <td>{{ tasks[line.task] }}<small>{{ line.instance }}</small></td><td :class="line.status">{{ labels[line.status] }}</td>
          <td>{{ stamp(line.heartbeat, true) }}</td><td>{{ stamp(line.last?.started, true) }}</td>
          <td><button v-if="line.last" :class="line.last.status" @click="open(line.last)">{{ labels[line.last.status] }}</button><span v-else>–</span></td>
          <td>{{ stamp(line.lastSuccess) }}</td><td>{{ stamp(line.next, true) }}</td>
        </tr></tbody>
      </table></div>
      <p v-if="!schedules.length">尚未收到调度心跳，请检查服务和数据库迁移。</p>
      <template v-else>
        <h2>最近 60 分钟</h2>
        <div class="legend"><span v-for="s in ['success','partial','failed','no_data','running','skipped','missed','unknown']" :key="s"><i :class="s" />{{ labels[s] }}</span></div>
        <div v-for="line in schedules" :key="line.instance + line.task" class="strip">
          <span>{{ tasks[line.task] }}<small v-if="schedules.length > 2">{{ line.instance }}</small></span>
          <div class="ticks">
            <button v-for="r in line.timeline" :key="r.scheduled" :class="r.status" :aria-label="tooltip(r)" :title="tooltip(r)" :aria-disabled="!r.id" @click="open(r)" />
          </div>
        </div>
      </template>
      <h2>市场采集情况</h2>
      <div class="scroll"><table>
        <thead><tr><th>市场</th><th>交易状态</th><th>关注股票</th><th>待更新</th><th>异常</th><th>最新分钟</th></tr></thead>
        <tbody><tr v-for="m in markets" :key="m.code">
          <td>{{ m.code }}</td><td>{{ m.closed ? '休市' : '交易时段' }}</td><td>{{ m.count }}</td><td>{{ m.pending }}</td><td :class="{ failed: m.problems }">{{ m.problems }}</td><td>{{ m.latest === '0' ? '–' : stamp(m.latest) }}</td>
        </tr></tbody>
      </table></div>
      <p v-if="!markets.length">暂无参与采集的自选股</p>
    </template>
    <template v-if="tab === tabs[1]">
      <form @submit.prevent="page = 1; load()">
        <select v-model="task" aria-label="任务类型"><option value="">全部任务</option><option v-for="(name,key) in tasks" :key="key" :value="key">{{ name }}</option></select>
        <select v-model="status" aria-label="执行状态"><option value="">全部状态</option><option v-for="s in ['running','success','partial','failed','no_data','skipped','interrupted','cancelled']" :key="s" :value="s">{{ labels[s] }}</option></select>
        <input v-model.trim="symbol" placeholder="股票代码" aria-label="股票代码" maxlength="16" />
        <input v-model="start" type="date" aria-label="开始日期" />至<input v-model="end" type="date" aria-label="结束日期" />
        <button class="secondary-button"><Search :size="14"/>查询</button>
      </form>
      <div class="scroll"><table>
        <thead><tr><th>执行时间</th><th>任务</th><th>触发方式</th><th>状态</th><th>应处理</th><th>成功</th><th>失败</th><th>无数据</th><th>耗时</th><th>操作</th></tr></thead>
        <tbody><tr v-for="r in runs" :key="r.id">
          <td>{{ stamp(r.started) }}</td><td>{{ tasks[r.task] }}</td><td>{{ labels[r.triggerType] }}</td><td :class="r.status">{{ labels[r.status] }}</td>
          <td>{{ r.total ?? 0 }}</td><td>{{ r.succeeded ?? 0 }}</td><td>{{ r.failed ?? 0 }}</td><td>{{ r.empty ?? 0 }}</td><td>{{ duration(r) }}</td><td><button @click="open(r)">详情</button></td>
        </tr></tbody>
      </table></div>
      <p v-if="!busy && !runs.length">未找到执行记录</p>
      <footer><button class="icon-button" :disabled="busy || page <= 1" aria-label="上一页" @click="page--; load()"><ChevronLeft :size="16"/></button>
        第 {{ page }} 页<button class="icon-button" :disabled="busy || runs.length < 25" aria-label="下一页" @click="page++; load()"><ChevronRight :size="16"/></button></footer>
    </template>
    <template v-if="tab === tabs[2]">
      <form @submit.prevent>
        <input v-model.trim="keyword" placeholder="股票代码或名称" aria-label="股票代码或名称" />
        <select v-model="filter" aria-label="采集状态">
          <option value="">全部状态</option><option value="issues">仅看异常</option>
          <option v-for="s in ['normal','pending','failed','delayed','stale','closed','unwatched']" :key="s" :value="s">{{ labels[s] }}</option>
        </select>
        <small>共 {{ visible.length }} 只 · 最近 14 天定时采集</small>
      </form>
      <div class="scroll"><table>
        <thead><tr><th>股票</th><th>采集状态</th><th>最近尝试</th><th>最近成功</th><th>最新分钟</th><th>连续失败</th><th>操作</th></tr></thead>
        <tbody><tr v-for="s in visible" :key="s.symbol">
          <td>{{ s.symbol }}<small>{{ s.name }}</small></td><td :class="s.status">{{ labels[s.status] }}</td>
          <td>{{ stamp(s.attempt) }}</td><td>{{ stamp(s.success) }}</td><td>{{ stamp(s.latest) }}</td><td>{{ s.failures ?? 0 }}</td>
          <td><button v-if="admin" @click="history(s.symbol)"><History :size="14"/>历史</button>
            <button v-if="watched.includes(s.symbol)" @click="$emit('pull',s.symbol)"><Download :size="14"/>补拉</button></td>
        </tr></tbody>
      </table></div>
      <p v-if="!visible.length">暂无符合条件的股票</p>
    </template>
    <dialog ref="drawer" aria-label="批次详情" @close="detail = undefined">
      <template v-if="detail">
        <header><h2>{{ tasks[detail.run.task] }} · {{ labels[detail.run.status] }}</h2><button class="icon-button" aria-label="关闭详情" @click="drawer?.close()"><X :size="18"/></button></header>
        <p>批次 #{{ detail.run.id }} · 实例 {{ detail.run.instance }} · {{ labels[detail.run.triggerType] }} {{ detail.run.userId ? '用户 #' + detail.run.userId : '' }}</p>
        <p>计划 {{ stamp(detail.run.scheduled) }}　开始 {{ stamp(detail.run.started) }}　结束 {{ stamp(detail.run.finished) }}</p>
        <p v-if="detail.run.message" class="negative-text">{{ detail.run.message }}</p>
        <div v-if="detail.items?.length" class="scroll"><table>
          <thead><tr><th>股票</th><th>来源</th><th>结果</th><th>写入</th><th>数据时间</th><th>耗时</th><th>原因</th></tr></thead>
          <tbody><tr v-for="i in detail.items" :key="i.symbol">
            <td>{{ i.symbol }}<small>{{ stamp(i.attempt, true) }}</small></td><td>{{ labels[i.source] ?? '–' }}</td>
            <td :class="i.status">{{ labels[i.status] }}</td><td>{{ detail.run.task === 'settlement' ? '–' : i.rows ?? 0 }}</td>
            <td>{{ stamp(i.last) }}<small v-if="i.first && i.first !== i.last">起 {{ stamp(i.first) }}</small></td>
            <td>{{ i.duration ?? 0 }} ms</td><td>{{ i.message }}<small v-if="i.fallback">东方财富 · {{ i.fallback }}</small></td>
          </tr></tbody>
        </table></div>
        <p v-else>{{ detail.run.status === 'running' ? '任务进行中，结束后生成明细' : '暂无明细，股票明细保留 14 天' }}</p>
      </template>
    </dialog>
  </section>
</template>

<style scoped>
.monitor { font-size: 13px; font-variant-numeric: tabular-nums; }
header, nav, .actions, form, footer, .legend, .strip { display: flex; align-items: center; gap: 10px; flex-wrap: wrap; }
header { justify-content: space-between; margin-bottom: 18px; }
nav { gap: 16px; }
nav button, td button, .metrics button { border: none; background: none; color: var(--positive); padding: 0; }
nav button { color: var(--muted); padding: 9px 0; border-bottom: 2px solid transparent; }
nav [aria-pressed=true] { font-weight: 650; color: var(--ink); border-color: var(--positive); }
button:disabled { opacity: .4; cursor: default; }
td button { display: inline-flex; align-items: center; gap: 4px; margin-right: 9px; }
td button:hover { text-decoration: underline; }
.metrics { display: grid; grid-template-columns: repeat(4,1fr); border-block: 1px solid var(--line); background: var(--panel); }
.metrics > * { padding: 16px; color: #536962; text-align: left; }
.metrics button:hover { background: #e6ede7; }
.metrics strong { display: block; font-size: 21px; margin: 6px 0; color: var(--ink); }
small, p, th, footer, .legend { color: #62746f; font-size: 12px; font-weight: 400; }
td small, .strip small { display: block; margin-top: 4px; }
h2 { font-size: 15px; margin: 24px 0 12px; }
h2 small { margin-left: 8px; }
form, p { margin: 16px 0; }
select, input { height: 34px; min-width: 0; max-width: 100%; color: var(--ink); background: var(--panel); border: 1px solid var(--line); padding: 0 8px; border-radius: 5px; }
.scroll { overflow-x: auto; }
table { width: 100%; text-align: left; background: var(--panel); border-collapse: collapse; white-space: nowrap; }
th, td { border-bottom: 1px solid var(--line); padding: 12px 14px; }
footer { justify-content: flex-end; margin-top: 10px; }
.legend i, .ticks button { border: 1px solid transparent; background: var(--tone,#a7b4b0); border-radius: 2px; }
.legend i { display: inline-block; width: 10px; height: 10px; margin-right: 4px; }
.strip { margin-top: 12px; }
.strip span { width: 108px; }
.ticks { flex: 1; display: grid; grid-template-columns: repeat(60,1fr); gap: 3px; }
.ticks button { height: 26px; min-width: 0; padding: 0; }
.ticks button:hover { outline: 1px solid var(--ink); }
.ticks [aria-disabled=true] { cursor: default; }
.monitor :is(.failed,.stale,.interrupted,.offline,.timeout,.duplicate,.negative-text) { --tone: #c6535a; color: #b33640; }
.monitor :is(.normal,.success,.fallback_success) { --tone: #238467; color: var(--positive); }
.monitor :is(.partial,.late,.delayed) { --tone: #dea331; color: #945511; }
.monitor .running { --tone: #4785c5; color: #246091; }
.monitor .no_data { --tone: #9471b2; color: #704890; }
.monitor .unknown { --tone: #dfe5e2; }
.monitor .missed { background: transparent; border-color: var(--negative); }
dialog { width: min(940px,100%); max-width: 100%; height: 100dvh; max-height: none; margin: 0 0 0 auto; border: 0; padding: 22px; background: var(--canvas); color: var(--ink); }
dialog::backdrop { background: #10221f55; }
dialog h2 { margin: 0; }
@media (max-width: 820px) {
  .metrics { grid-template-columns: repeat(2,1fr); }
  .metrics > * { padding: 12px; }
  .strip span { width: 100%; }
  .ticks { grid-template-columns: repeat(30,1fr); }
}
</style>
