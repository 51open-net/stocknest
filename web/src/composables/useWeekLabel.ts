import { onMounted, onUnmounted, ref } from 'vue'

function weekLabel(date: Date) {
  // ISO weeks belong to the year of their Thursday. Use UTC for calendar arithmetic.
  const thursday = new Date(Date.UTC(date.getFullYear(), date.getMonth(), date.getDate()))
  thursday.setUTCDate(thursday.getUTCDate() + 4 - (thursday.getUTCDay() || 7))
  const year = thursday.getUTCFullYear()
  const week = 1 + Math.floor((thursday.getTime() - Date.UTC(year, 0, 1)) / 604800000)
  return `${year} 年第 ${week} 周`
}

export function useWeekLabel() {
  const label = ref(weekLabel(new Date()))
  let timer: number

  function refresh() {
    const now = new Date()
    label.value = weekLabel(now)
    const nextMonday = new Date(now.getFullYear(), now.getMonth(), now.getDate() + 8 - (now.getDay() || 7))
    timer = window.setTimeout(refresh, nextMonday.getTime() - now.getTime())
  }

  onMounted(refresh)
  onUnmounted(() => window.clearTimeout(timer))
  return label
}
