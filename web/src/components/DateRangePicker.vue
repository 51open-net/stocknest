<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { CalendarDays, ChevronLeft, ChevronRight, X } from '@lucide/vue'

export type DatePreset = { label: string; start: string; end: string }

const props = withDefaults(defineProps<{
  start?: string
  end?: string
  range?: boolean
  showTime?: boolean
  min?: string
  max?: string
  presets?: DatePreset[]
  placeholder?: string
  disabled?: boolean
}>(), {
  start: '',
  end: '',
  range: true,
  showTime: false,
  min: '',
  max: '',
  presets: () => [],
  placeholder: '选择日期',
  disabled: false,
})

const emit = defineEmits<{
  'update:start': [value: string]
  'update:end': [value: string]
  change: []
}>()

const root = ref<HTMLElement>()
const open = ref(false)
const draftStart = ref('')
const draftEnd = ref('')
const selectingEnd = ref(false)
const dragging = ref(false)
const dragStart = ref('')
const dragEnd = ref('')
const dragMoved = ref(false)
const hoverDate = ref('')
const suppressClick = ref(false)
const initialMonth = monthStart(parseDate(props.start) ?? new Date())
const monthViews = ref([initialMonth, new Date(initialMonth.getFullYear(), initialMonth.getMonth() + 1, 1)])
const weekdays = ['日', '一', '二', '三', '四', '五', '六']
const monthNames = Array.from({ length: 12 }, (_, month) => (month + 1) + ' 月')
const startTime = computed({
  get: () => timeLabel(draftStart.value),
  set: (value: string) => { if (draftStart.value) draftStart.value = dateOnly(draftStart.value) + 'T' + value },
})
const endTime = computed({
  get: () => timeLabel(draftEnd.value),
  set: (value: string) => { if (draftEnd.value) draftEnd.value = dateOnly(draftEnd.value) + 'T' + value },
})

function parseDate(value: string) {
  const match = /^(\d{4})-(\d{2})-(\d{2})/.exec(value)
  if (!match) return undefined
  const date = new Date(Number(match[1]), Number(match[2]) - 1, Number(match[3]))
  return date.getFullYear() === Number(match[1]) && date.getMonth() === Number(match[2]) - 1 && date.getDate() === Number(match[3])
    ? date : undefined
}
function monthStart(date: Date) { return new Date(date.getFullYear(), date.getMonth(), 1) }
function dateValue(date: Date) {
  return date.getFullYear() + '-' + String(date.getMonth() + 1).padStart(2, '0') + '-' + String(date.getDate()).padStart(2, '0')
}
function dateLabel(value: string) {
  const date = parseDate(value)
  return date ? date.getFullYear() + '/' + String(date.getMonth() + 1).padStart(2, '0') + '/' + String(date.getDate()).padStart(2, '0') : ''
}
function timeLabel(value: string) { return /^\d{4}-\d{2}-\d{2}T(\d{2}:\d{2})/.exec(value)?.[1] ?? '' }
function dateOnly(value: string) { return value.slice(0, 10) }
function withDate(value: string, date: string) { return props.showTime ? date + 'T' + (timeLabel(value) || '00:00') : date }
function displayValue(value: string) {
  return props.showTime && timeLabel(value) ? dateLabel(value) + ' ' + timeLabel(value) : dateLabel(value)
}

const display = computed(() => {
  if (!draftStart.value) return props.placeholder
  if (!props.range || !draftEnd.value) return displayValue(draftStart.value)
  return displayValue(draftStart.value) + ' 至 ' + displayValue(draftEnd.value)
})

const months = computed(() => monthViews.value.map(first => {
  const gridStart = new Date(first)
  gridStart.setDate(1 - first.getDay())
  const committedStart = rangeStart.value
  const committedEnd = rangeEnd.value
  const previewFirst = previewStart.value
  const previewLast = previewEnd.value
  const committedRange = !!committedStart && !!committedEnd && committedStart !== committedEnd
  const previewRange = !!previewFirst && !!previewLast && previewFirst !== previewLast
  return {
    key: first.getFullYear() + '-' + first.getMonth(),
    year: first.getFullYear(),
    month: first.getMonth(),
    days: Array.from({ length: 42 }, (_, index) => {
      const date = new Date(gridStart)
      date.setDate(gridStart.getDate() + index)
      const value = dateValue(date)
      return {
        value, day: date.getDate(), outside: date.getMonth() !== first.getMonth(), disabled: isDisabled(value),
        selected: value === rangeStart.value || value === rangeEnd.value,
        inRange: !!rangeStart.value && !!rangeEnd.value && value >= rangeStart.value && value <= rangeEnd.value,
        preview: !!previewFirst && !!previewLast && value >= previewFirst && value <= previewLast,
        edgeStart: (committedRange && value === committedStart) || (previewRange && value === previewFirst),
        edgeEnd: (committedRange && value === committedEnd) || (previewRange && value === previewLast),
      }
    }),
  }
}))

const rangeStart = computed(() => {
  if (!dragging.value || !dragStart.value || !dragEnd.value) return dateOnly(draftStart.value)
  return dragStart.value < dragEnd.value ? dragStart.value : dragEnd.value
})
const rangeEnd = computed(() => {
  if (!dragging.value || !dragStart.value || !dragEnd.value) return dateOnly(draftEnd.value)
  return dragStart.value < dragEnd.value ? dragEnd.value : dragStart.value
})
const previewStart = computed(() => {
  if (dragging.value && rangeStart.value && rangeEnd.value) return rangeStart.value
  if (!selectingEnd.value || !draftStart.value || !hoverDate.value) return ''
  return hoverDate.value < dateOnly(draftStart.value) ? hoverDate.value : dateOnly(draftStart.value)
})
const previewEnd = computed(() => {
  if (dragging.value && rangeStart.value && rangeEnd.value) return rangeEnd.value
  if (!selectingEnd.value || !draftStart.value || !hoverDate.value) return ''
  return hoverDate.value < dateOnly(draftStart.value) ? dateOnly(draftStart.value) : hoverDate.value
})

function isDisabled(value: string) {
  return (!!props.min && value < dateOnly(props.min)) || (!!props.max && value > dateOnly(props.max))
}
function syncDraft() {
  draftStart.value = props.start
  draftEnd.value = props.range ? props.end : ''
  hoverDate.value = ''
}
function openPicker() {
  if (props.disabled) return
  suppressClick.value = false
  syncDraft()
  const first = monthStart(parseDate(draftStart.value) ?? parseDate(draftEnd.value) ?? new Date())
  monthViews.value = [first, new Date(first.getFullYear(), first.getMonth() + 1, 1)]
  selectingEnd.value = props.range && !!draftStart.value && !draftEnd.value
  open.value = true
}
function closePicker() { open.value = false }
function commit() {
  emit('update:start', draftStart.value)
  emit('update:end', props.range ? draftEnd.value : '')
  emit('change')
}
function selectDate(value: string) {
  if (isDisabled(value)) return
  if (!props.range) {
    draftStart.value = withDate(draftStart.value, value)
    hoverDate.value = ''
    closePicker()
    commit()
    return
  }
  if (!draftStart.value || draftEnd.value || value < dateOnly(draftStart.value)) {
    draftStart.value = withDate('', value)
    draftEnd.value = ''
    selectingEnd.value = true
    hoverDate.value = ''
    return
  }
  draftEnd.value = withDate(draftEnd.value || draftStart.value, value)
  selectingEnd.value = false
  hoverDate.value = ''
  closePicker()
  commit()
}
function clickDate(value: string) {
  if (suppressClick.value) {
    suppressClick.value = false
    return
  }
  selectDate(value)
}
function startDrag(value: string, event: PointerEvent) {
  if (!props.range || isDisabled(value)) return
  dragStart.value = !draftStart.value || draftEnd.value || value < dateOnly(draftStart.value)
    ? value : dateOnly(draftStart.value)
  dragEnd.value = value
  dragMoved.value = false
  dragging.value = true
  event.preventDefault()
}
function previewDrag(value: string) {
  if (!dragging.value || isDisabled(value)) return
  dragEnd.value = value
  dragMoved.value = value !== dragStart.value
}
function previewDate(value: string) {
  if (isDisabled(value)) return
  if (dragging.value) {
    previewDrag(value)
    return
  }
  if (props.range && selectingEnd.value) hoverDate.value = value
}
function clearHover() {
  if (!dragging.value) hoverDate.value = ''
}
function finishDrag() {
  if (!dragging.value) return
  const moved = dragMoved.value
  const start = dragStart.value
  const end = dragEnd.value
  dragging.value = false
  hoverDate.value = ''
  dragStart.value = ''
  dragEnd.value = ''
  dragMoved.value = false
  if (!moved || !start || !end) return
  const first = start < end ? start : end
  const last = start < end ? end : start
  draftStart.value = withDate('', first)
  draftEnd.value = withDate('', last)
  selectingEnd.value = false
  suppressClick.value = true
  closePicker()
  commit()
}
function choosePreset(preset: DatePreset) {
  draftStart.value = preset.start
  draftEnd.value = props.range ? preset.end : ''
  selectingEnd.value = false
  const first = monthStart(parseDate(preset.start) ?? new Date())
  monthViews.value = [first, new Date(first.getFullYear(), first.getMonth() + 1, 1)]
  closePicker()
  commit()
}
function clear() {
  draftStart.value = ''
  draftEnd.value = ''
  selectingEnd.value = false
  hoverDate.value = ''
  commit()
}
function shiftMonth(index: number, amount: number) {
  const current = monthViews.value[index]
  monthViews.value[index] = new Date(current.getFullYear(), current.getMonth() + amount, 1)
}
function outside(event: MouseEvent) {
  if (open.value && root.value && !root.value.contains(event.target as Node)) closePicker()
}
function onKeydown(event: KeyboardEvent) { if (event.key === 'Escape') closePicker() }
watch(() => [props.start, props.end], () => {
  syncDraft()
  if (!props.start && !props.end) open.value = false
}, { immediate: true })
onMounted(() => {
  document.addEventListener('mousedown', outside)
  document.addEventListener('keydown', onKeydown)
  document.addEventListener('pointerup', finishDrag)
})
onBeforeUnmount(() => {
  document.removeEventListener('mousedown', outside)
  document.removeEventListener('keydown', onKeydown)
  document.removeEventListener('pointerup', finishDrag)
})
</script>

<template>
  <div ref="root" class="date-picker" :class="{ open, disabled, dragging }">
    <button type="button" class="date-trigger" :disabled="disabled" :aria-expanded="open" aria-haspopup="dialog" @click="openPicker">
      <CalendarDays :size="17" aria-hidden="true" />
      <span :class="{ placeholder: !draftStart }">{{ display }}</span>
    </button>
    <button v-if="draftStart && !disabled" type="button" class="clear" aria-label="清空日期" title="清空日期" @click="clear"><X :size="15" /></button>
    <div v-if="open" class="calendar-popover" role="dialog" aria-label="选择日期">
      <aside v-if="presets.length">
        <button v-for="preset in presets" :key="preset.label" type="button" @click="choosePreset(preset)">{{ preset.label }}</button>
      </aside>
      <div class="calendar-body">
        <div class="months">
          <section v-for="(month, index) in months" :key="month.key" class="month" :aria-label="month.year + '年' + (month.month + 1) + '月'">
            <div class="month-toolbar">
              <button type="button" aria-label="上个月" title="上个月" @click="shiftMonth(index, -1)"><ChevronLeft :size="17" /></button>
              <h3>{{ month.year }} 年 {{ monthNames[month.month] }}</h3>
              <button type="button" aria-label="下个月" title="下个月" @click="shiftMonth(index, 1)"><ChevronRight :size="17" /></button>
            </div>
            <div class="weekdays"><span v-for="weekday in weekdays" :key="weekday">{{ weekday }}</span></div>
            <div class="days" @pointerleave="clearHover">
              <button v-for="day in month.days" :key="day.value" type="button"
                :class="{ outside: day.outside, selected: day.selected, range: day.inRange, preview: day.preview, 'range-start': day.edgeStart, 'range-end': day.edgeEnd, today: day.value === dateValue(new Date()) }"
                :disabled="day.disabled" :aria-label="day.value" @pointerdown="startDrag(day.value, $event)"
                @pointerenter="previewDate(day.value)" @pointermove="previewDate(day.value)" @click="clickDate(day.value)">{{ day.day }}</button>
            </div>
          </section>
        </div>
        <div v-if="showTime" class="time-fields">
          <label>开始时间<input v-model="startTime" type="time" @change="commit" /></label>
          <label v-if="range">结束时间<input v-model="endTime" type="time" @change="commit" /></label>
        </div>
        <p v-if="range && selectingEnd" class="hint" role="status">请选择结束日期</p>
      </div>
    </div>
  </div>
</template>

<style scoped>
.date-picker { position: relative; min-width: 0; }
.date-trigger { min-width: 224px; min-height: 32px; display: inline-flex; align-items: center; gap: 7px; padding: 0 34px 0 8px; border: 1px solid var(--line); border-radius: 6px; color: var(--ink); background: var(--panel); text-align: left; font-size: 12px; }
.date-trigger:hover, .open .date-trigger { border-color: #91aa9e; }
.date-trigger span { flex: 1; white-space: nowrap; }
.date-trigger .placeholder { color: var(--muted); }
.clear { position: absolute; top: 6px; right: 6px; display: grid; place-items: center; width: 20px; height: 20px; padding: 0; border: 0; color: var(--muted); background: transparent; border-radius: 50%; }
.clear:hover { color: var(--ink); background: var(--line); }
.disabled { opacity: .55; }
.calendar-popover { position: absolute; z-index: 30; top: calc(100% + 5px); left: 0; display: flex; width: min(700px, calc(100vw - 28px)); border: 1px solid var(--line); border-radius: 8px; background: var(--panel); box-shadow: 0 12px 35px #18302d24; }
aside { width: 132px; flex: none; padding: 8px 0; border-right: 1px solid var(--line); }
aside button { display: block; width: 100%; padding: 8px 14px; border: 0; color: var(--muted); background: transparent; text-align: left; font-size: 12px; }
aside button:hover { color: var(--ink); background: #fff3df; }
.calendar-body { min-width: 0; flex: 1; padding: 10px 12px 12px; }
.months { display: grid; grid-template-columns: repeat(2, minmax(210px, 1fr)); gap: 18px; }
.month-toolbar { display: grid; grid-template-columns: 28px 1fr 28px; align-items: center; gap: 2px; margin: 2px 0 5px; }
.month-toolbar button { display: grid; place-items: center; width: 28px; height: 28px; padding: 0; border: 0; color: var(--muted); background: transparent; border-radius: 5px; }
.month-toolbar button:hover { color: var(--ink); background: #edf2ef; }
.month h3 { margin: 0; color: #4b625b; font-size: 13px; font-weight: 650; text-align: center; }
.weekdays, .days { display: grid; grid-template-columns: repeat(7, 1fr); }
.weekdays { padding-bottom: 5px; border-bottom: 1px solid var(--line); color: var(--muted); font-size: 11px; text-align: center; }
.days { row-gap: 4px; padding-top: 8px; touch-action: none; }
.days button { position: relative; width: 100%; height: 32px; min-width: 0; padding: 0; border: 0; color: var(--ink); background: transparent; font-size: 12px; font-variant-numeric: tabular-nums; transition: background .12s, color .12s, transform .12s; }
.days button:hover:not(:disabled) { background: #fff3df; }
.days button:hover:not(:disabled), .dragging .days button:not(:disabled) { cursor: grab; }
.dragging .days button:active { cursor: grabbing; }
.days button.outside { color: #a2afaa; }
.days button:disabled { color: #ccd4d0; cursor: default; }
.days button.range { background: #fff3df; }
.days button.preview { background: #f8e5d9; }
.days button.range-start { border-radius: 999px 0 0 999px; }
.days button.range-end { border-radius: 0 999px 999px 0; }
.days button.selected { z-index: 1; color: white; background: radial-gradient(circle closest-side at center, var(--accent) 99%, transparent 100%); }
.days button.range.selected { background: radial-gradient(circle closest-side at center, var(--accent) 99%, transparent 100%), #fff3df; }
.days button.preview.selected { background: radial-gradient(circle closest-side at center, var(--accent) 99%, transparent 100%), #f8e5d9; }
.days button.today:not(.selected) { color: var(--accent); font-weight: 750; }
.time-fields { display: flex; gap: 12px; margin-top: 14px; padding-top: 13px; border-top: 1px solid var(--line); }
.time-fields label { display: grid; gap: 5px; color: var(--muted); font-size: 12px; }
.time-fields input { height: 32px; padding: 0 7px; border: 1px solid var(--line); border-radius: 5px; color: var(--ink); background: white; }
.hint { margin: 10px 0 0; color: var(--positive); font-size: 12px; }
@media (max-width: 720px) {
  .calendar-popover { width: min(500px, calc(100vw - 24px)); }
  aside { width: 132px; }
  .months { grid-template-columns: 1fr; }
  .month + .month { border-top: 1px solid var(--line); padding-top: 12px; }
}
@media (max-width: 480px) {
  .calendar-popover { left: 50%; transform: translateX(-50%); }
  .calendar-body { padding-inline: 10px; }
  aside { width: 112px; }
  aside button { padding-inline: 12px; font-size: 12px; }
}
</style>
