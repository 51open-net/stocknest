<script setup lang="ts">
import { useRoute, useRouter } from 'vue-router'
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { ChevronLeft, ChevronRight, Download, History, RefreshCw, RotateCcw, Search, X } from '@lucide/vue'
import { getCollectionOverview, getTaskRun, listStockCollectionStatus, listTaskRuns } from '../api/monitor'
import DataTable from '../components/DataTable.vue'
import DateRangePicker from '../components/DateRangePicker.vue'
import AppMessage from '../components/AppMessage.vue'
import MinutePull from '../components/MinutePull.vue'
import { errorMessage, notify } from '../stores/messages'
import { labels, tasks } from '../constants/monitor'
import type { Stock, Run, Overview, Detail } from '../types/monitor'
import { activeSchedules, duration, stamp, taskTimelines } from '../utils/monitor'

defineProps<{ admin: boolean }>()
const emit = defineEmits<{ access: [admin: boolean] }>()
const route = useRoute()
const router = useRouter()
const section = route.path
const error = ref('')
const busy = ref(false)
const overview = ref<Overview>()
const stocks = ref<Stock[]>([])
const runs = ref<Run[]>([])
const detail = ref<Detail>()
const drawer = ref<HTMLDialogElement>()
const minutePull = ref<InstanceType<typeof MinutePull>>()
const keyword = ref('')
const filter = ref(route.query.filter === 'issues' ? 'issues' : '')
const task = ref('')
const status = ref('')
const symbol = ref(typeof route.query.symbol === 'string' ? route.query.symbol : '')
const start = ref('')
const end = ref('')
const page = ref(1)
const pageSize = ref(20)
const total = ref(0)
const datePresets = computed(() => {
  const end = new Date()
  const format = (date: Date) => date.getFullYear() + '-' + String(date.getMonth() + 1).padStart(2, '0') + '-' + String(date.getDate()).padStart(2, '0')
  return [
    ['最近一个月', 1],
    ['最近三个月', 3],
    ['最近半年', 6],
    ['最近一年', 12],
  ].map(([label, months]) => {
    const start = new Date(end)
    const day = start.getDate()
    start.setDate(1)
    start.setMonth(start.getMonth() - Number(months))
    start.setDate(Math.min(day, new Date(start.getFullYear(), start.getMonth() + 1, 0).getDate()))
    return { label: String(label), start: format(start), end: format(end) }
  })
})
const totalPages = computed(() => Math.ceil(total.value / pageSize.value))
const jumpPage = ref<number | ''>('')
const canJump = computed(() => typeof jumpPage.value === 'number' && Number.isInteger(jumpPage.value)
  && jumpPage.value >= 1 && jumpPage.value <= totalPages.value && jumpPage.value !== page.value)
const failures = ['failed','stale','delayed']
const abnormal = computed(() => stocks.value.filter(s => failures.includes(s.status)))
const visible = computed(() => stocks.value.filter(s =>
  (!filter.value || (filter.value === 'issues' ? failures.includes(s.status) : filter.value === s.status)) &&
  (s.symbol + s.name).toUpperCase().includes(keyword.value.toUpperCase())))
const schedules = computed(() => overview.value?.schedules ?? [])
const active = computed(() => activeSchedules(schedules.value))
const timelines = computed(() => taskTimelines(schedules.value))
const scheduler = computed(() => {
  const lines = (active.value.length ? active.value : schedules.value).filter(l => l.task === 'minutes')
  const live = lines.filter(l => l.next)
  return live.length > 1 ? 'duplicate' : live[0]?.status ?? lines[0]?.status ?? 'unknown'
})
const markets = computed(() => {
  const groups = new Map<string, Stock[]>()
  for (const stock of stocks.value) {
    if (stock.status === 'disabled') continue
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
function jump() {
  if (canJump.value && !busy.value) load(Number(jumpPage.value))
}
function resetFilters() {
  if (route.query.symbol !== undefined || route.query.filter !== undefined) {
    // Removing a preset remounts the monitor and loads the unfiltered list.
    return router.replace({ path: section, query: { ...route.query, symbol: undefined, filter: undefined } })
  }
  task.value = ''
  status.value = ''
  symbol.value = ''
  start.value = ''
  end.value = ''
  keyword.value = ''
  filter.value = ''
  return load(1)
}
async function load(target = page.value, size = pageSize.value) {
  const current = ++generation
  busy.value = true
  error.value = ''
  try {
    if (section === '/monitor/runs') {
      const result = await listTaskRuns({
        task: task.value, status: status.value, symbol: symbol.value.toUpperCase(), page: target, pageSize: size,
        start: start.value ? Date.parse(start.value + 'T00:00:00+08:00') : 0,
        end: end.value ? Date.parse(end.value + 'T00:00:00+08:00') + 86400000 : 0,
      })
      if (current !== generation) return
      const count = Number(result.total ?? 0)
      const last = Math.ceil(count / size)
      if (last > 0 && target > last) {
        await load(last, size)
        return
      }
      runs.value = result.runs ?? []
      total.value = count
      page.value = count ? target : 1
      pageSize.value = size
      jumpPage.value = ''
    } else {
      const data = await listStockCollectionStatus()
      if (current !== generation) return
      emit('access', !!data.admin)
      stocks.value = (data.stocks ?? []).sort((a,b) => Number(failures.includes(b.status)) - Number(failures.includes(a.status)) || a.symbol.localeCompare(b.symbol))
      if (section === '/monitor/overview' && data.admin) {
        const summary = await getCollectionOverview()
        if (current === generation) overview.value = summary
      }
    }
  } catch (e) {
    if (current === generation) error.value = errorMessage(e, '监控数据加载失败，请稍后重试')
  } finally {
    if (current === generation) busy.value = false
  }
}
async function open(run: Run) {
  if (!run.id) return
  try {
    detail.value = await getTaskRun(run.id)
    drawer.value?.showModal()
  } catch (e) { notify('error', errorMessage(e, '详情加载失败，请稍后重试')) }
}
function tooltip({ run: r, count, missed }: { run: Run; count: number; missed: boolean }) {
  const parts = [stamp(r.scheduled), labels[r.status]]
  if (r.id) {
    parts.push(r.instance, '成功 ' + (r.succeeded ?? 0) + '/' + (r.total ?? 0), duration(r))
    if (count > 1) parts.push('共 ' + count + ' 个批次')
    if (missed) parts.push('另有漏执行')
  }
  return parts.join(' · ')
}
onMounted(() => {
  load()
  timer = window.setInterval(() => {
    if (!document.hidden && !busy.value && !drawer.value?.open && section !== '/monitor/runs') load()
  }, 15000)
})
onUnmounted(() => { generation++; clearInterval(timer) })
</script>

<template>
  <section class="monitor" :aria-busy="busy">
    <Teleport v-if="section !== '/monitor/runs'" to="#monitor-actions">
      <div class="actions">
        <small>每 15 秒更新</small>
        <button class="secondary-button" :disabled="busy" @click="load()"><RefreshCw :size="14" />刷新</button>
      </div>
    </Teleport>
    <AppMessage v-if="error" type="error">{{ error }}</AppMessage>
    <AppMessage v-if="busy && !overview && !stocks.length && !runs.length" type="loading">正在加载采集状态…</AppMessage>
    <template v-if="section === '/monitor/overview' && overview">
      <AppMessage v-if="overview.incomplete" type="warning">近期监控写入异常，记录可能不完整。</AppMessage>
      <div class="metrics">
        <div>分钟线调度<strong :class="scheduler">{{ labels[scheduler] }}</strong><small>{{ stamp(overview.now, true) }} 更新</small></div>
        <div>今日检查<strong>{{ overview.today ?? 0 }}</strong><small :class="{ failed: overview.missed }">漏执行 {{ overview.missed ?? 0 }} 次</small></div>
        <div>近 24 小时成功率<strong>{{ overview.attempts ? ((overview.success ?? 0) * 100 / overview.attempts).toFixed(1) + '%' : '–' }}</strong><small>分钟线 · {{ overview.attempts ?? 0 }} 次尝试</small></div>
        <button @click="router.push({ path: '/monitor/stocks', query: { filter: 'issues' } })">异常股票<strong :class="{ failed: abnormal.length }">{{ abnormal.length }}</strong><small>连续失败或延迟 ›</small></button>
      </div>
      <h2>定时任务 <small>每分钟检查</small></h2>
      <DataTable v-if="active.length" :columns="['任务 / 实例', '调度', '心跳', '上次检查', '结果', '最近成功', '下次检查']">
        <tr v-for="line in active" :key="line.instance + line.task">
          <th scope="row">{{ tasks[line.task] }}<small>{{ line.instance }}</small></th><td :class="line.status">{{ labels[line.status] }}</td>
          <td>{{ stamp(line.heartbeat, true) }}</td><td>{{ stamp(line.last?.started, true) }}</td>
          <td><button v-if="line.last" :class="line.last.status" @click="open(line.last)">{{ labels[line.last.status] }}</button><span v-else>–</span></td>
          <td>{{ stamp(line.lastSuccess) }}</td><td>{{ stamp(line.next, true) }}</td>
        </tr>
      </DataTable>
      <AppMessage v-else-if="schedules.length">暂无活跃实例</AppMessage>
      <AppMessage v-else type="warning">尚未收到调度心跳，请检查服务和数据库迁移。</AppMessage>
      <template v-if="timelines.length">
        <h2>最近 60 分钟</h2>
        <div class="legend"><span v-for="s in ['success','partial','failed','no_data','running','skipped','missed','unknown']" :key="s"><i :class="s" />{{ labels[s] }}</span></div>
        <div v-for="line in timelines" :key="line.task" class="strip">
          <span>{{ tasks[line.task] }}</span>
          <div class="ticks">
            <button v-for="(slot, index) in line.timeline" :key="index" :class="[slot.run.status, { missed: slot.missed }]"
              :aria-label="tooltip(slot)" :title="tooltip(slot)" :aria-disabled="!slot.run.id" @click="open(slot.run)" />
          </div>
        </div>
      </template>
      <h2>市场采集情况</h2>
      <DataTable :columns="['市场', '交易状态', '采集股票', '待更新', '异常', '最新分钟']">
        <tr v-for="m in markets" :key="m.code">
          <th scope="row">{{ m.code }}</th><td>{{ m.closed ? '休市' : '交易时段' }}</td><td>{{ m.count }}</td><td>{{ m.pending }}</td><td :class="{ failed: m.problems }">{{ m.problems }}</td><td>{{ m.latest === '0' ? '–' : stamp(m.latest) }}</td>
        </tr>
      </DataTable>
      <AppMessage v-if="!markets.length">暂无开启采集的股票</AppMessage>
    </template>
    <template v-if="section === '/monitor/runs'">
      <form @submit.prevent="load(1)">
        <select v-model="task" aria-label="任务类型"><option value="">全部任务</option><option v-for="(name,key) in tasks" :key="key" :value="key">{{ name }}</option></select>
        <select v-model="status" aria-label="执行状态"><option value="">全部状态</option><option v-for="s in ['running','success','partial','failed','no_data','skipped','interrupted','cancelled']" :key="s" :value="s">{{ labels[s] }}</option></select>
        <input v-model.trim="symbol" placeholder="股票代码" aria-label="股票代码" maxlength="16" />
        <DateRangePicker v-model:start="start" v-model:end="end" :presets="datePresets" placeholder="选择日期范围" />
        <div class="actions">
          <button type="submit" class="secondary-button" :disabled="busy"><Search :size="14"/>查询</button>
          <button type="button" class="secondary-button" :disabled="busy" @click="resetFilters"><RotateCcw :size="14"/>重置</button>
        </div>
      </form>
      <DataTable :columns="['执行时间', '任务 / 实例', '触发方式', '状态', '应处理', '成功', '失败', '无数据', '耗时', '操作']">
        <tr v-for="r in runs" :key="r.id">
          <th scope="row">{{ stamp(r.started) }}</th><td>{{ tasks[r.task] }}<small>{{ r.instance }}</small></td><td>{{ labels[r.triggerType] }}</td><td :class="r.status">{{ labels[r.status] }}</td>
          <td>{{ r.total ?? 0 }}</td><td>{{ r.succeeded ?? 0 }}</td><td>{{ r.failed ?? 0 }}</td><td>{{ r.empty ?? 0 }}</td><td>{{ duration(r) }}</td><td><button @click="open(r)">详情</button></td>
        </tr>
      </DataTable>
      <AppMessage v-if="!error && !busy && !runs.length">未找到执行记录</AppMessage>
      <footer>
        <div class="page-summary">
          <span>共 {{ total }} 条</span>
          <select :value="pageSize" aria-label="每页条数" :disabled="busy" @change="load(1, Number(($event.target as HTMLSelectElement).value))">
            <option v-for="size in [10, 20, 50]" :key="size" :value="size">{{ size }} 条 / 页</option>
          </select>
        </div>
        <nav aria-label="执行记录分页">
          <button class="icon-button" :disabled="busy || page <= 1" aria-label="上一页" @click="load(page - 1)"><ChevronLeft :size="16"/></button>
          <span aria-live="polite"><template v-if="totalPages">第 <strong>{{ page }}</strong> 页 / </template>共 {{ totalPages }} 页</span>
          <button class="icon-button" :disabled="busy || page >= totalPages" aria-label="下一页" @click="load(page + 1)"><ChevronRight :size="16"/></button>
        </nav>
        <form @submit.prevent="jump">
          <label>到 <input v-model="jumpPage" type="number" inputmode="numeric" min="1" :max="totalPages" required
            aria-label="跳转页码" :disabled="busy || totalPages <= 1" /> 页</label>
          <button class="secondary-button" :disabled="busy || !canJump">跳转</button>
        </form>
      </footer>
    </template>
    <template v-if="section === '/monitor/stocks'">
      <form @submit.prevent="load()">
        <strong v-if="!admin">股票库</strong>
        <input v-model.trim="keyword" placeholder="股票代码或名称" aria-label="股票代码或名称" />
        <select v-model="filter" aria-label="采集状态">
          <option value="">全部状态</option><option value="issues">仅看异常</option>
          <option v-for="s in ['normal','pending','failed','delayed','stale','closed','disabled']" :key="s" :value="s">{{ labels[s] }}</option>
        </select>
        <div class="actions">
          <button type="submit" class="secondary-button" :disabled="busy"><Search :size="14"/>查询</button>
          <button type="button" class="secondary-button" :disabled="busy" @click="resetFilters"><RotateCcw :size="14"/>重置</button>
        </div>
        <small>共 {{ visible.length }} 只 · 最近 14 天定时采集</small>
      </form>
      <DataTable :columns="['股票', '采集状态', '最近尝试', '最近成功', '最新分钟', '连续失败', '操作']">
        <tr v-for="s in visible" :key="s.symbol">
          <th scope="row">{{ s.symbol }}<small>{{ s.name }}</small></th><td :class="s.status">{{ labels[s.status] }}</td>
          <td>{{ stamp(s.attempt) }}</td><td>{{ stamp(s.success) }}</td><td>{{ stamp(s.latest) }}</td><td>{{ s.failures ?? 0 }}</td>
          <td><button v-if="admin" @click="router.push({ path: '/monitor/runs', query: { symbol: s.symbol } })"><History :size="14"/>历史</button>
            <button v-if="s.status !== 'disabled'" @click="minutePull?.open(s.symbol)"><Download :size="14"/>补拉</button></td>
        </tr>
      </DataTable>
      <AppMessage v-if="!error && !busy && !visible.length">暂无符合条件的股票</AppMessage>
    </template>
    <dialog ref="drawer" aria-label="批次详情" @close="detail = undefined">
      <template v-if="detail">
        <header><h2>{{ tasks[detail.run.task] }} · {{ labels[detail.run.status] }}</h2><button class="icon-button" aria-label="关闭详情" @click="drawer?.close()"><X :size="18"/></button></header>
        <p>批次 #{{ detail.run.id }} · 实例 {{ detail.run.instance }} · {{ labels[detail.run.triggerType] }} {{ detail.run.userId ? '用户 #' + detail.run.userId : '' }}</p>
        <p>计划 {{ stamp(detail.run.scheduled) }}　开始 {{ stamp(detail.run.started) }}　结束 {{ stamp(detail.run.finished) }}</p>
        <AppMessage v-if="detail.run.message" type="warning">{{ detail.run.message }}</AppMessage>
        <DataTable v-if="detail.items?.length" :columns="['股票', '来源', '结果', '写入', '数据时间', '耗时', '原因']">
          <tr v-for="i in detail.items" :key="i.symbol">
            <th scope="row">{{ i.symbol }}<small>{{ stamp(i.attempt, true) }}</small></th><td>{{ labels[i.source] ?? '–' }}</td>
            <td :class="i.status">{{ labels[i.status] }}</td><td>{{ detail.run.task === 'settlement' ? '–' : i.rows ?? 0 }}</td>
            <td>{{ stamp(i.last) }}<small v-if="i.first && i.first !== i.last">起 {{ stamp(i.first) }}</small></td>
            <td>{{ i.duration ?? 0 }} ms</td><td>{{ i.message }}<small v-if="i.fallback">东方财富 · {{ i.fallback }}</small></td>
          </tr>
        </DataTable>
        <AppMessage v-else>{{ detail.run.status === 'running' ? '任务进行中，结束后生成明细' : '暂无明细，股票明细保留 14 天' }}</AppMessage>
      </template>
    </dialog>
    <MinutePull ref="minutePull" :stocks="stocks" />
  </section>
</template>

<style scoped>
.monitor { font-size: 13px; font-variant-numeric: tabular-nums; }
header, .actions, form, footer, .legend, .strip { display: flex; align-items: center; gap: 10px; flex-wrap: wrap; }
header { justify-content: space-between; margin-bottom: 18px; }
.actions { flex-wrap: nowrap; white-space: nowrap; }
.monitor > form:first-of-type { margin-top: 0; }
@media (max-width: 380px) {
  .actions small { display: none; }
}
td button, .metrics button { border: none; background: none; color: var(--positive); padding: 0; }
button:disabled { opacity: .4; cursor: default; }
td button { display: inline-flex; align-items: center; gap: 4px; margin-right: 9px; }
td button:hover { text-decoration: underline; }
.metrics { display: grid; grid-template-columns: repeat(4,1fr); border-block: 1px solid var(--line); background: var(--panel); }
.metrics > * { padding: 16px; color: #536962; text-align: left; }
.metrics button:hover { background: #e6ede7; }
.metrics strong { display: block; font-size: 21px; margin: 6px 0; color: var(--ink); }
.actions small, .metrics small, h2 small, form small, p, footer, .legend { color: #62746f; font-size: 12px; font-weight: 400; }
h2 { font-size: 15px; margin: 24px 0 12px; }
h2 small { margin-left: 8px; }
form, .app-message { margin: 16px 0; }
select, input { height: 34px; min-width: 0; max-width: 100%; color: var(--ink); background: var(--panel); border: 1px solid var(--line); padding: 0 8px; border-radius: 5px; }
footer { justify-content: flex-end; margin-top: 16px; gap: 12px 20px; }
footer nav, footer label, .page-summary { display: flex; align-items: center; gap: 8px; white-space: nowrap; }
.page-summary { margin-right: auto; gap: 12px; }
footer strong { color: var(--ink); }
footer .icon-button { background: var(--panel); border-color: var(--line); }
footer form { margin: 0; gap: 8px; }
footer input { width: 7em; text-align: center; }
@media (max-width: 600px) {
  footer { justify-content: space-between; gap: 10px; }
  .page-summary { width: 100%; justify-content: space-between; }
}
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
.monitor .missed { background: var(--tone, transparent); border-color: var(--negative); }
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
