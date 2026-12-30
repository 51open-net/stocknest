import { ref } from 'vue'

export type MessageType = 'info' | 'success' | 'warning' | 'error'
type Notice = { id: number; type: MessageType; text: string }

export const notices = ref<Notice[]>([])
let sequence = 0

export function notify(type: MessageType, text: string) {
  const others = notices.value.filter(item => item.type !== type || item.text !== text)
  notices.value = [{ id: ++sequence, type, text }, ...others.slice(0, 2)]
}

export function dismiss(id: number) {
  notices.value = notices.value.filter(item => item.id !== id)
}

export function errorMessage(error: unknown, fallback: string) {
  return error instanceof Error && !(error instanceof TypeError || error instanceof SyntaxError) && error.message
    ? error.message : fallback
}
