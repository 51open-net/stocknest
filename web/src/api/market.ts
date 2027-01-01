import type { Exchange, KLine, MinuteResult, Quote, Stock } from '../types/market'

export async function marketRequest<T>(method: string, body: object = {}, connectionError?: string, fallback = '请求失败，请重试', signal?: AbortSignal): Promise<T> {
  const response = await fetch('/stocknest.market.v1.MarketService/' + method, {
    method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body), signal,
  })
  if (connectionError && !response.headers.get('content-type')?.includes('application/json')) {
    throw new Error(connectionError)
  }
  const data = await response.json()
  if (!response.ok) throw new Error(data.message || fallback)
  return data
}

export function listStocks(sortBy = '') {
  return marketRequest<{ stocks?: Stock[] }>('ListStocks', { sortBy }, '无法连接股票库')
}

export function searchStocks(name: string, signal: AbortSignal) {
  return marketRequest<{ matches?: Pick<Stock, 'symbol' | 'name'>[] }>('SearchStocks', { name }, '无法连接股票库', '搜索股票失败', signal)
}

export function previewStock(symbol: string, signal: AbortSignal) {
  return marketRequest<{ stock: Stock; exists?: boolean }>('PreviewStock', { symbol }, '无法连接股票库', '无法获取股票信息', signal)
}

export function addStock(symbol: string) {
  return marketRequest<Stock>('AddStock', { symbol }, '无法连接股票库')
}

export function deleteStock(symbol: string) {
  return marketRequest<Record<string, never>>('DeleteStock', { symbol }, '无法连接股票库', '股票删除失败，请稍后重试')
}

export function listExchanges() {
  return marketRequest<{ exchanges?: Exchange[] }>('ListExchanges')
}

export function addExchange(exchange: Exchange) {
  return marketRequest<Exchange>('AddExchange', exchange)
}

export function setTradingHours({ code, sessions, primarySource, backupSources }: Exchange) {
  return marketRequest<Exchange>('SetTradingHours', { code, sessions, primarySource, backupSources })
}

export function setStockCollection(symbol: string, enabled: boolean) {
  return marketRequest<Stock>('SetStockCollection', { symbol, enabled }, '无法连接股票库', '无法更新采集设置')
}

export function requestQuotes() {
  return marketRequest<{ quotes?: Quote[] }>('ListQuotes', {})
}

export function requestMinutes(symbol: string, date = '') {
  return marketRequest<{ minutes?: KLine[] }>('GetMinutes', date ? { symbol, date } : { symbol }, '无法连接行情服务', '无法加载分钟 K 线')
}

export function pullMinutes(symbols: string[], start: string, end: string) {
  return marketRequest<{ results?: MinuteResult[] }>('PullMinutes', {
    symbols, start: start + ':00+08:00', end: end + ':00+08:00',
  }, undefined, '拉取失败，请稍后重试')
}
