import type { User } from '../types/auth'

const servicePath = '/stocknest.auth.v1.AuthService/'

async function call<T>(method: 'Login' | 'Logout' | 'CurrentSession', body: Record<string, unknown> = {}): Promise<T> {
  const response = await fetch(servicePath + method, {
    method: 'POST', headers: { 'Content-Type': 'application/json' }, credentials: 'same-origin', body: JSON.stringify(body),
  })
  const payload = await response.json().catch(() => ({})) as { message?: string }
  if (!response.ok) throw new Error(payload.message || '请求失败')
  return payload as T
}

export const currentSession = () => call<{ user: User }>('CurrentSession')
export const login = (username: string, password: string) => call<{ user: User }>('Login', { username, password })
export const logout = () => call<void>('Logout')
