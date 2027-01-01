import type { Detail, Overview, Run, Stock } from '../types/monitor'
import { marketRequest } from './market'

function query<T>(method: string, body: object = {}) {
  return marketRequest<T>(method, body, '监控服务连接失败', '监控数据加载失败')
}

export function listTaskRuns(filters: { task: string; status: string; symbol: string; page: number; pageSize: number; start: number; end: number }) {
  return query<{ runs?: Run[]; total?: string }>('ListTaskRuns', { ...filters, count: true })
}

export function listStockCollectionStatus(sortBy = '') {
  return query<{ admin?: boolean; stocks?: Stock[] }>('ListStockCollectionStatus', { sortBy })
}

export function getCollectionOverview() {
  return query<Overview>('GetCollectionOverview')
}

export function getTaskRun(id: string) {
  return query<Detail>('GetTaskRun', { id })
}
