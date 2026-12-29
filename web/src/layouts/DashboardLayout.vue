<script setup lang="ts">
import { ref, watch } from 'vue'
import { RouterLink, RouterView, useRoute, useRouter } from 'vue-router'
import { Activity, ChevronDown, Download, LogOut, Menu, RefreshCw, X } from '@lucide/vue'
import { listStockCollectionStatus } from '../api/monitor'
import HeaderWeek from '../components/HeaderWeek.vue'
import { monitorPages, pages } from '../router'
import { logout } from '../stores/session'
import type { User } from '../types/auth'
import Watchlist from '../views/Watchlist.vue'

defineProps<{ user: User }>()

const sidebarOpen = ref(false)
const router = useRouter()
const route = useRoute()
const watchlist = ref<InstanceType<typeof Watchlist>>()

const expanded = ref(false)
const monitorAdmin = ref<boolean>()
const accessError = ref(false)

async function checkAccess() {
  accessError.value = false
  try {
    monitorAdmin.value = !!(await listStockCollectionStatus()).admin
  } catch {
    accessError.value = true
  }
}

watch(() => route.fullPath, () => {
  sidebarOpen.value = false
  if (route.meta.monitor) expanded.value = true
}, { immediate: true })

watch(expanded, open => {
  if (open && monitorAdmin.value === undefined) checkAccess()
}, { immediate: true })

watch([() => route.meta.admin, monitorAdmin], ([required, admin]) => {
  if (required && admin === false) router.replace('/monitor/stocks')
})

async function selectAction(action: 'refresh' | 'openMinutes') {
  sidebarOpen.value = false
  await router.push('/watchlist')
  watchlist.value?.[action]()
}

async function signOut() {
  await logout()
  await router.replace('/watchlist')
}
</script>

<template>
  <div class="app-shell" @keydown.esc="sidebarOpen = false">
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
        <RouterLink v-for="item in pages" :key="item.path" :to="item.path" class="nav-item"
          exact-active-class="active" @click="sidebarOpen = false">
          <component :is="item.meta.icon" :size="18" /><span>{{ item.meta.title }}</span>
        </RouterLink>
        <button class="nav-item monitor-toggle" :class="{ current: route.meta.monitor }"
          aria-controls="monitor-menu" :aria-expanded="expanded" @click="expanded = !expanded">
          <Activity :size="18" /><span>采集监控</span><ChevronDown class="chevron" :size="16" />
        </button>
        <div v-show="expanded" id="monitor-menu" class="submenu">
          <button v-if="accessError" class="nav-item" @click="checkAccess"><RefreshCw :size="14" />重新加载</button>
          <span v-else-if="monitorAdmin === undefined" role="status">加载中…</span>
          <template v-else>
            <RouterLink v-for="item in monitorPages.filter(p => !p.admin || monitorAdmin)" :key="item.path"
              :to="item.path" class="nav-item" exact-active-class="active" @click="sidebarOpen = false">
              <span>{{ item.title }}</span>
            </RouterLink>
          </template>
        </div>
        <div class="nav-label">数据采集</div>
        <button class="nav-item" :disabled="!watchlist || watchlist.actionsDisabled" @click="selectAction('refresh')">
          <RefreshCw :size="18" /><span>刷新行情</span>
        </button>
        <button class="nav-item" :disabled="!watchlist || watchlist.actionsDisabled" aria-haspopup="dialog" @click="selectAction('openMinutes')">
          <Download :size="18" /><span>拉取分钟线</span>
        </button>
      </nav>
      <button class="nav-item logout" @click="signOut"><LogOut :size="18" /><span>退出登录</span></button>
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
            <h1>{{ route.meta.title }}</h1>
            <p>{{ route.meta.subtitle }}</p>
          </div>
        </div>
        <RouterView />
        <button v-if="route.meta.monitor && accessError" class="secondary-button" @click="checkAccess">
          <RefreshCw :size="14" />重新加载采集监控
        </button>
        <RouterView v-else-if="route.meta.monitor && monitorAdmin !== undefined && (!route.meta.admin || monitorAdmin)"
          :key="route.fullPath" name="monitor" :admin="monitorAdmin" :watched="watchlist?.symbols ?? []"
          @access="monitorAdmin = $event" @pull="watchlist?.openMinutes($event)" />
        <Watchlist v-show="route.name === 'watchlist'" ref="watchlist" />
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
.nav-item { text-decoration: none; }
.nav-item:disabled { opacity: .55; cursor: default; background: transparent; }
.monitor-toggle.current { color: #f4faf6; }
.chevron { margin-left: auto; transform: rotate(-90deg); }
[aria-expanded=true] .chevron { transform: none; }
.submenu { display: grid; gap: 2px; margin-left: 20px; padding-left: 9px; border-left: 1px solid #42635b; }
.submenu .nav-item { min-height: 36px; }
.submenu [role=status] { padding: 8px 11px; font-size: 12px; color: var(--nav-muted); }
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
