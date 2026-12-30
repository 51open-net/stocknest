export type Stock = { symbol: string; name: string; currency: string; collectionEnabled?: boolean }

export type Session = { open: string; close: string }
export type Exchange = {
  code: string
  name: string
  timeZone: string
  sessions: Session[]
  primarySource: string
  backupSources: string[]
}

export type Quote = {
  symbol: string
  name: string
  currency: string
  price: string
  changePercent: string
  previousClose: string
  open: string
  high: string
  low: string
  volume?: string
  quotedAt: string
}

export type KLine = {
  openTime: string
  open: string
  high: string
  low: string
  close: string
  volume: number | string
  source?: string
  provisional?: boolean
}

export type MinuteResult = {
  symbol: string
  count?: number
  first?: string
  last?: string
  error?: string
  source: string
}
