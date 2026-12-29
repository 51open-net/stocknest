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
