<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { RouterLink, RouterView, useRoute, useRouter } from 'vue-router'
import { Download, LogOut, Menu, RefreshCw, X } from '@lucide/vue'
import { listStockCollectionStatus } from '../api/monitor'
import { pages } from '../router'
import { logout } from '../stores/session'
import type { User } from '../types/auth'
import Quotes from '../views/Quotes.vue'

defineProps<{ user: User }>()

const sidebarOpen = ref(false)
const router = useRouter()
const route = useRoute()
const page = ref<HTMLElement>()
const quotes = ref<InstanceType<typeof Quotes>>()

const monitorAdmin = ref<boolean>()
const accessError = ref(false)
const visiblePages = computed(() => pages.filter(({ meta }) =>
  !('admin' in meta && meta.admin) || monitorAdmin.value
))

async function checkAccess() {
  accessError.value = false
  try {
    monitorAdmin.value = !!(await listStockCollectionStatus()).admin
  } catch {
    accessError.value = true
  }
}

onMounted(checkAccess)

watch(() => route.fullPath, () => {
  sidebarOpen.value = false
  page.value?.scrollTo(0, 0)
})

watch([() => route.meta.admin, monitorAdmin], ([required, admin]) => {
  if (required && admin === false) router.replace('/monitor/stocks')
})

async function selectAction(action: 'refresh' | 'openMinutes') {
  sidebarOpen.value = false
  await router.push('/quotes')
  quotes.value?.[action]()
}

async function signOut() {
  await logout()
  await router.replace('/quotes')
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
      <nav v-if="monitorAdmin !== undefined || accessError" class="main-nav" aria-label="主导航">
        <RouterLink v-for="item in visiblePages" :key="item.path" :to="item.path" class="nav-item"
          exact-active-class="active" @click="sidebarOpen = false">
          <component :is="item.meta.icon" :size="18" /><span>{{ item.meta.title }}</span>
        </RouterLink>
        <button v-if="accessError" class="nav-item" @click="checkAccess">
          <RefreshCw :size="18" /><span>重新加载采集监控</span>
        </button>
        <div class="nav-label">数据采集</div>
        <button class="nav-item" :disabled="!quotes || quotes.actionsDisabled" @click="selectAction('refresh')">
          <RefreshCw :size="18" /><span>刷新行情</span>
        </button>
        <button class="nav-item" :disabled="!quotes || quotes.actionsDisabled" aria-haspopup="dialog" @click="selectAction('openMinutes')">
          <Download :size="18" /><span>拉取分钟线</span>
        </button>
      </nav>
      <button class="nav-item logout" @click="signOut"><LogOut :size="18" /><span>退出登录</span></button>
    </aside>
    <div class="main-content">
      <header class="topbar">
        <div class="topbar-inner">
          <button class="icon-button mobile-menu" aria-label="打开导航" aria-controls="sidebar"
            :aria-expanded="sidebarOpen" @click="sidebarOpen = true"><Menu :size="20" /></button>
          <div class="page-heading">
            <h1>{{ route.meta.title }}</h1>
            <p>{{ route.meta.subtitle }}</p>
          </div>
          <div id="monitor-actions"></div>
          <div class="topbar-account" :title="user.username">
            <span class="username">{{ user.username }}</span>
            <div class="topbar-avatar">{{ user.username.slice(0, 1).toUpperCase() }}</div>
          </div>
        </div>
      </header>
      <main ref="page" class="page-wrap">
        <RouterView />
        <button v-if="route.meta.monitor && accessError" class="secondary-button" @click="checkAccess">
          <RefreshCw :size="14" />重新加载采集监控
        </button>
        <RouterView v-else-if="route.meta.monitor && monitorAdmin !== undefined && (!route.meta.admin || monitorAdmin)"
          :key="route.fullPath" name="monitor" :admin="monitorAdmin"
          @access="monitorAdmin = $event" @pull="quotes?.openMinutes($event)" />
        <Quotes v-show="route.name === 'quotes'" ref="quotes" />
      </main>
    </div>
  </div>
</template>

<style scoped>
.username { overflow: hidden; white-space: nowrap; text-overflow: ellipsis; font-size: 13px; }
.icon-button, .topbar-avatar { flex-shrink: 0; }
.sidebar { height: 100dvh; min-height: 0; overflow-y: auto; }
.nav-item { text-decoration: none; }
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
@media (max-width: 560px) {
  .username { display: none; }
}
</style>
