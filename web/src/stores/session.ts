import { shallowRef } from 'vue'
import * as auth from '../api/auth'
import type { User } from '../types/auth'

export const user = shallowRef<User | null>(null)
export const sessionReady = shallowRef(false)

export async function restoreSession() {
  try {
    const session = await auth.currentSession()
    user.value = session.user
  } catch {
    user.value = null
  } finally {
    sessionReady.value = true
  }
}

export async function login(username: string, password: string) {
  const session = await auth.login(username, password)
  user.value = session.user
}

export async function logout() {
  await auth.logout()
  user.value = null
}
