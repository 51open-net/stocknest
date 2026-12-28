<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { ArrowUpRight, ChartCandlestick, Download, LogOut, Menu, RefreshCw, X } from '@lucide/vue'
import HeaderWeek from './HeaderWeek.vue'
import Watchlist from './Watchlist.vue'

type User = { username: string }

const servicePath = '/stocknest.auth.v1.AuthService/'
const username = ref('')
const password = ref('')
const user = ref<User | null>(null)
const loginError = ref('')
const loading = ref(false)
const sidebarOpen = ref(false)
const watchlist = ref<InstanceType<typeof Watchlist>>()

function selectAction(action: 'watchlist' | 'refresh' | 'openMinutes') {
  sidebarOpen.value = false
  if (action === 'watchlist') window.scrollTo({ top: 0 })
  else watchlist.value?.[action]()
}

async function call<T>(method: string, body: Record<string, unknown> = {}): Promise<T> {
  const response = await fetch(servicePath + method, { method: 'POST', headers: { 'Content-Type': 'application/json' }, credentials: 'same-origin', body: JSON.stringify(body) })
  const payload = await response.json().catch(() => ({})) as { message?: string }
  if (!response.ok) throw new Error(payload.message || '请求失败')
  return payload as T
}
async function login() {
  if (!username.value.trim() || !password.value) { loginError.value = '请输入用户名和密码'; return }
  loading.value = true
  loginError.value = ''
  try { const response = await call<{ user: User }>('Login', { username: username.value.trim(), password: password.value }); user.value = response.user; password.value = '' } catch (error) { loginError.value = error instanceof Error ? error.message : '登录失败' } finally { loading.value = false }
}

async function logout() {
  await call('Logout')
  sidebarOpen.value = false
  user.value = null
  password.value = ''
}

onMounted(async () => { try { const response = await call<{ user: User }>('CurrentSession'); user.value = response.user } catch { /* unauthenticated is the expected initial state */ } })
</script>

<template>
  <main v-if="!user" class="login-shell">
    <section class="login-card">
      <div class="brand-mark">SN</div>
      <h1>StockNest</h1>
      <p>股票行情数据服务</p>
      <form @submit.prevent="login">
        <label for="username">用户名<input id="username" v-model="username" autocomplete="username" required placeholder="输入用户名" /></label>
        <label for="password">密码<input id="password" v-model="password" type="password" autocomplete="current-password" required placeholder="输入密码" /></label>
        <div v-if="loginError" class="login-error" role="alert">{{ loginError }}</div>
        <button class="primary-button login-button" :disabled="loading">
          {{ loading ? '登录中...' : '登录行情后台' }} <ArrowUpRight :size="16" />
        </button>
      </form>
    </section>
  </main>
  <div v-else class="app-shell" @keydown.esc="sidebarOpen = false">
    <div v-if="sidebarOpen" class="mobile-scrim" @click="sidebarOpen = false" />
    <aside id="sidebar" class="sidebar" :class="{ 'sidebar-open': sidebarOpen }">
      <div class="brand-row">
        <div class="brand-mark">SN</div>
        <div>
          <strong class="brand-name">StockNest</strong>
          <div class="brand-caption">股票行情数据服务</div>
        </div>
        <button class="icon-button sidebar-close" aria-label="关闭导航" @click="sidebarOpen = false"><X :size="18" /></button>
      </div>
      <nav class="main-nav" aria-label="主导航">
        <button class="nav-item active" aria-current="page" @click="selectAction('watchlist')">
          <ChartCandlestick :size="18" /><span>自选行情</span>
        </button>
        <div class="nav-label">数据采集</div>
        <button class="nav-item" :disabled="!watchlist || watchlist.actionsDisabled" @click="selectAction('refresh')">
          <RefreshCw :size="18" /><span>刷新行情</span>
        </button>
        <button class="nav-item" :disabled="!watchlist || watchlist.actionsDisabled" aria-haspopup="dialog" @click="selectAction('openMinutes')">
          <Download :size="18" /><span>拉取分钟线</span>
        </button>
      </nav>
      <button class="nav-item logout" @click="logout"><LogOut :size="18" /><span>退出登录</span></button>
    </aside>
    <div class="main-content">
      <header class="topbar">
        <div class="topbar-left">
          <button class="icon-button mobile-menu" aria-label="打开导航" aria-controls="sidebar"
            :aria-expanded="sidebarOpen" @click="sidebarOpen = true"><Menu :size="20" /></button>
          <strong>StockNest</strong>
        </div>
        <div class="topbar-actions">
          <span class="username">{{ user.username }}</span>
          <div class="topbar-avatar">{{ user.username.slice(0, 1).toUpperCase() }}</div>
        </div>
      </header>
      <main class="page-wrap">
        <div class="page-heading">
          <div>
            <HeaderWeek />
            <h1>自选行情</h1>
            <p>腾讯行情快照 · 交易所当地时间 · 报价可能延迟</p>
          </div>
        </div>
        <Watchlist ref="watchlist" />
      </main>
    </div>
  </div>
</template>

<style scoped>
.topbar-left { gap: 10px; }
.topbar-actions { min-width: 0; margin-left: 12px; }
.username { overflow: hidden; white-space: nowrap; text-overflow: ellipsis; font-size: 13px; }
.icon-button, .topbar-avatar { flex-shrink: 0; }
.sidebar { height: 100dvh; min-height: 0; overflow-y: auto; }
.nav-item:disabled { opacity: .55; cursor: default; background: transparent; }
.logout { margin-top: auto; }
h1, .brand-name, .brand-mark, .nav-label { letter-spacing: 0; }
@media (min-width: 821px) {
  .sidebar { position: sticky; top: 0; }
  .mobile-scrim { display: none; }
}
@media (max-width: 820px) {
  .sidebar:not(.sidebar-open) { visibility: hidden; }
}
</style>
