<script setup lang="ts">
import { ref } from 'vue'
import { X } from '@lucide/vue'

withDefaults(defineProps<{
  title: string
  subtitle?: string
  labelledby?: string
  ariaLabel?: string
  size?: 'sm' | 'md' | 'lg' | 'drawer'
  closeDisabled?: boolean
}>(), {
  subtitle: '',
  labelledby: undefined,
  ariaLabel: undefined,
  size: 'md',
  closeDisabled: false,
})

const emit = defineEmits<{ close: []; cancel: [event: Event] }>()
const dialog = ref<HTMLDialogElement>()

function open() {
  if (!dialog.value?.open) dialog.value?.showModal()
}
function close() {
  dialog.value?.close()
}
function cancel(event: Event) {
  emit('cancel', event)
}

defineExpose({ open, close })
</script>

<template>
  <dialog ref="dialog" class="dialog-shell" :class="'dialog-' + size" :aria-labelledby="labelledby" :aria-label="ariaLabel"
    @close="emit('close')" @cancel="closeDisabled ? $event.preventDefault() : cancel($event)">
    <header class="dialog-header">
      <div>
        <h2 v-if="title" :id="labelledby">{{ title }}</h2>
        <span v-if="subtitle">{{ subtitle }}</span>
      </div>
      <button type="button" class="icon-button" aria-label="关闭" :disabled="closeDisabled" @click="close"><X :size="18" /></button>
    </header>
    <slot />
  </dialog>
</template>

<style scoped>
.dialog-shell {
  margin: auto;
  padding: 22px;
  max-height: 90dvh;
  border: 1px solid var(--line);
  border-radius: 8px;
  background: var(--panel);
  color: var(--ink);
  font-size: 13px;
  overflow-wrap: anywhere;
  box-shadow: 0 2px 8px rgba(39, 71, 62, .025);
}
.dialog-sm { width: min(380px, calc(100% - 24px)); }
.dialog-md { width: min(440px, calc(100% - 24px)); }
.dialog-lg { width: min(540px, calc(100vw - 28px)); }
.dialog-drawer {
  width: min(940px, 100%);
  max-width: 100%;
  height: 100dvh;
  max-height: none;
  margin: 0 0 0 auto;
  border: 0;
  border-radius: 0;
  background: var(--canvas);
  box-shadow: none;
}
dialog::backdrop { background: rgb(12 40 33 / 38%); }
.dialog-drawer::backdrop { background: #10221f55; }
.dialog-header {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 15px;
  margin-bottom: 16px;
}
.dialog-header h2 { margin: 0; color: var(--ink); font-size: 16px; font-weight: 680; }
.dialog-header span { display: block; margin-top: 5px; color: var(--muted); font-size: 11px; }
.dialog-header .icon-button { flex: none; }
.dialog-shell :deep(form) { margin: 0; }
.dialog-shell :deep(footer) { display: flex; justify-content: flex-end; align-items: center; gap: 8px; margin-top: 22px; }
.dialog-drawer :deep(p) { color: #62746f; font-size: 12px; }
</style>
