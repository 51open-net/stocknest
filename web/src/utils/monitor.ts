import type { Run } from '../types/monitor'

export function stamp(value?: string, short = false) {
  if (!value) return '–'
  return new Date(Number(value) + 28800000).toISOString().slice(short ? 11 : 5, 19).replace('T', ' ')
}
export function duration(r: Run) {
  if (!r.finished || !r.started || r.status === 'interrupted') return '–'
  const ms = Number(r.finished) - Number(r.started)
  return ms < 1000 ? ms + ' ms' : (ms / 1000).toFixed(1) + ' s'
}
