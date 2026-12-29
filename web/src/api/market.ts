import type { Exchange, MinuteResult, Quote, Stock } from '../types/market'

export async function marketRequest<T>(method: string, body: object = {}, connectionError?: string, fallback = '请求失败，请重试'): Promise<T> {
  const response = await fetch('/stocknest.market.v1.MarketService/' + method, {
    method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body),
  })
  if (connectionError && !response.headers.get('content-type')?.includes('application/json')) {
    throw new Error(connectionError)
  }
  const data = await response.json()
  if (!response.ok) throw new Error(data.message || fallback)
  return data
}

export function listStocks() {
  return marketRequest<{ stocks?: Stock[] }>('ListStocks', {}, '无法连接股票库')
}

export function addStock(symbol: string) {
  return marketRequest<Stock>('AddStock', { symbol }, '无法连接股票库')
}

export function listExchanges() {
  return marketRequest<{ exchanges?: Exchange[] }>('ListExchanges')
}

export function addExchange(exchange: Exchange) {
  return marketRequest<Exchange>('AddExchange', exchange)
}

export function setTradingHours({ code, sessions }: Exchange) {
  return marketRequest<Exchange>('SetTradingHours', { code, sessions })
}

export function setStockCollection(symbol: string, enabled: boolean) {
  return marketRequest<Stock>('SetStockCollection', { symbol, enabled }, '无法连接股票库', '无法更新采集设置')
}

export function requestQuotes(method: 'ListQuotes' | 'RefreshQuotes') {
  return marketRequest<{ quotes?: Quote[]; failedSymbols?: string[] }>(method, {})
}

export function pullMinutes(symbol: string, start: string, end: string) {
  return marketRequest<{ results?: MinuteResult[] }>('PullMinutes', {
    symbol, start: start + ':00+08:00', end: end + ':00+08:00',
  }, undefined, '拉取失败，请稍后重试')
}
