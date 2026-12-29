export type Stock = { symbol: string; name: string; currency: string }

export type Session = { open: string; close: string }
export type Exchange = { code: string; name: string; timeZone: string; sessions: Session[] }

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
export type WatchlistMethod = 'ListWatchlist' | 'FollowStock' | 'UnfollowStock' | 'RefreshQuotes'

export type MinuteResult = { symbol: string; count?: number; first?: string; last?: string; error?: string; source: string }
