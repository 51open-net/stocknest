export type Run = {
  id?: string; instance: string; task: string; triggerType: string; scheduled: string; started?: string
  finished?: string; status: string; total?: number; succeeded?: number; failed?: number
  empty?: number; rows?: number; message?: string; userId?: string
}
export type Schedule = {
  instance: string; task: string; status: string; heartbeat: string; next?: string
  lastSuccess?: string; last?: Run; timeline: Run[]
}
export type Overview = {
  now: string; schedules?: Schedule[]; today?: number; missed?: number
  success?: number; attempts?: number; incomplete?: boolean
}
export type Stock = {
  symbol: string; name?: string; status: string; attempt?: string; success?: string; latest?: string; failures?: number
}
export type Detail = {
  run: Run; items?: { symbol: string; source: string; status: string; first?: string; last?: string
    duration?: string; rows?: number; message?: string; fallback?: string; attempt: string }[]
}

export const tasks: Record<string, string> = { minutes: '分钟线采集', settlement: 'K 线结算', quotes: '刷新行情', pull: '分钟线补拉' }
export const labels: Record<string, string> = {
  normal: '正常', success: '成功', fallback_success: '备用源成功', failed: '失败', partial: '部分成功',
  running: '执行中', timeout: '执行超时', interrupted: '已中断', cancelled: '已取消', missed: '漏执行',
  disabled: '已关闭', late: '调度延迟', stopped: '已停止', offline: '心跳异常', skipped: '跳过',
  no_data: '无数据', closed: '休市', stale: '滞后待确认', delayed: '延迟', pending: '待更新',
  unwatched: '未参与采集', unknown: '无记录', manual: '手动', timer: '定时', startup: '启动',
  eastmoney: '东方财富', tencent: '腾讯', local: '本地', duplicate: '重复调度',
}
export function stamp(value?: string, short = false) {
  if (!value) return '–'
  return new Date(Number(value) + 28800000).toISOString().slice(short ? 11 : 5, 19).replace('T', ' ')
}
export function duration(r: Run) {
  if (!r.finished || !r.started || r.status === 'interrupted') return '–'
  const ms = Number(r.finished) - Number(r.started)
  return ms < 1000 ? ms + ' ms' : (ms / 1000).toFixed(1) + ' s'
}
export async function query<T>(method: string, body: object = {}): Promise<T> {
  const response = await fetch('/stocknest.market.v1.MarketService/' + method, {
    method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body),
  })
  if (!response.headers.get('content-type')?.includes('application/json')) throw new Error('监控服务连接失败')
  const data = await response.json()
  if (!response.ok) throw new Error(data.message || '监控数据加载失败')
  return data
}
