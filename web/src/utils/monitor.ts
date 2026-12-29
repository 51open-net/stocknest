import type { Run, Schedule } from '../types/monitor'

export function activeSchedules(lines: Schedule[]) {
  // A disabled minute task stays "disabled" even after its instance stops.
  const inactive = new Set(lines.filter(l => l.status === 'stopped' || l.status === 'offline').map(l => l.instance))
  return lines.filter(l => !inactive.has(l.instance))
}

const priority = ['unknown', 'skipped', 'success', 'running', 'no_data', 'cancelled', 'partial', 'interrupted', 'timeout', 'failed']

export function taskTimelines(lines: Schedule[]) {
  return ['minutes', 'settlement'].flatMap(task => {
    const sources = lines.filter(l => l.task === task)
    if (!sources.length) return []
    // Each source has 60 rolling slots, oldest first, relative to the same server time.
    const timeline = sources[0].timeline.map((fallback, index) => {
      const entries = sources.map(l => l.timeline[index])
      const missed = entries.find(r => r.status === 'missed')
      const runs = entries.filter(r => r.id)
      runs.sort((a, b) => priority.indexOf(b.status) - priority.indexOf(a.status) ||
        Number(b.scheduled) - Number(a.scheduled))
      const run = runs[0] ?? missed ?? fallback
      return { run, missed: !!missed, count: runs.length }
    })
    return { task, timeline }
  })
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
