<script setup lang="ts">
import { onMounted, onUnmounted, ref } from 'vue'
import { CircleAlert, CircleCheck, Info, LoaderCircle, RefreshCw, TriangleAlert, X } from '@lucide/vue'
import type { MessageType } from '../stores/messages'

const props = withDefaults(defineProps<{ type?: MessageType | 'loading'; floating?: boolean; retry?: () => void }>(), { type: 'info' })
const emit = defineEmits<{ close: [] }>()
const icons = { info: Info, success: CircleCheck, warning: TriangleAlert, error: CircleAlert, loading: LoaderCircle }
const box = ref<HTMLElement>()
let timer: number | undefined

function pause() {
  window.clearTimeout(timer)
}

function resume() {
  if (!props.floating || box.value?.matches(':hover, :focus-within')) return
  pause()
  timer = window.setTimeout(() => emit('close'), ['warning', 'error'].includes(props.type) ? 7000 : 3500)
}

onMounted(resume)
onUnmounted(pause)
</script>

<template>
  <div ref="box" class="app-message" :class="[type, { floating }]"
    @mouseenter="pause" @mouseleave="resume" @focusin="pause" @focusout="resume">
    <component :is="icons[type]" class="symbol" :size="17" aria-hidden="true" />
    <span :role="type === 'error' || type === 'warning' ? 'alert' : 'status'" aria-atomic="true"><slot /></span>
    <button v-if="retry" type="button" class="secondary-button" @click="retry()"><RefreshCw :size="14" />重试</button>
    <button v-if="floating" class="dismiss" type="button" aria-label="关闭提示" title="关闭提示" @click="emit('close')"><X :size="15" /></button>
  </div>
</template>

<style scoped>
.app-message {
  --tone: #44657a;
  --tint: #f1f6fa;
  display: flex;
  align-items: center;
  gap: 9px;
  min-width: 0;
  padding: 9px 12px;
  color: var(--tone);
  background: var(--tint);
  border: 1px solid color-mix(in srgb, var(--tone) 20%, white);
  border-radius: 7px;
  font-size: 13px;
  line-height: 1.55;
  text-align: left;
}
.success { --tone: #156b53; --tint: #edf8f2; }
.warning { --tone: #89500e; --tint: #fff7e7; }
.error { --tone: #aa343d; --tint: #fff2f1; }
.symbol { flex: none; }
span { flex: 1; min-width: 0; overflow-wrap: anywhere; }
.floating {
  pointer-events: auto;
  max-width: 100%;
  padding: 8px 8px 8px 14px;
  background: var(--panel);
  box-shadow: 0 4px 18px #18302d20, 0 1px 3px #18302d0c;
}
.floating span { color: var(--ink); font-weight: 500; }
button { flex: none; }
.dismiss { display: grid; place-items: center; width: 30px; height: 30px; border: 0; border-radius: 5px; color: var(--muted); background: transparent; }
.dismiss:hover { background: var(--tint); color: var(--tone); }
@media (prefers-reduced-motion: no-preference) {
  .loading .symbol { animation: spin 1s linear infinite; }
  .floating { animation: appear .16s ease-out; }
}
@keyframes spin { to { transform: rotate(1turn); } }
@keyframes appear { from { opacity: 0; transform: translateY(-6px); } }
</style>
