import { Activity, ChartCandlestick, History, Landmark, ListChecks, Plus, type LucideIcon } from '@lucide/vue'
import { createRouter, createWebHistory } from 'vue-router'
import Exchanges from '../views/Exchanges.vue'
import Monitor from '../views/Monitor.vue'
import Stocks from '../views/Stocks.vue'
import StockKLine from '../views/StockKLine.vue'

function monitorPage(path: string, title: string, icon: LucideIcon, admin: boolean) {
  return {
    path,
    components: { monitor: Monitor },
    meta: { title, subtitle: '北京时间', icon, monitor: true, admin },
  }
}

const quoteDetailRoute = {
  path: '/quotes/:symbol',
  name: 'quote-detail',
  components: { default: StockKLine },
  meta: { title: '股票 K 线', subtitle: '小时线 · 交易所当地日期', icon: ChartCandlestick },
} as const

export const pages = [
  monitorPage('/monitor/overview', '运行概览', Activity, true),
  monitorPage('/monitor/runs', '执行记录', History, true),
  monitorPage('/monitor/stocks', '股票采集状态', ListChecks, false),
  {
    path: '/quotes',
    name: 'quotes',
    // 行情页常驻布局，避免切换监控页面时重复加载。
    components: {},
    meta: { title: '行情快照', subtitle: '腾讯行情 · 交易所当地时间 · 报价可能延迟', icon: ChartCandlestick },
  },
  {
    path: '/stocks',
    components: { default: Stocks },
    meta: { title: '添加股票', subtitle: '共享股票库 · 沪深 A 股、港股、美股', icon: Plus },
  },
  {
    path: '/exchanges',
    components: { default: Exchanges },
    meta: { title: '交易市场', subtitle: '交易所当地时间 · 周一至周五 · 所有账号共享', icon: Landmark },
  },
] as const

export function createAppRouter(history = createWebHistory()) {
  return createRouter({
    history,
    routes: [
      ...pages,
      quoteDetailRoute,
      { path: '/', redirect: '/quotes' },
      { path: '/:pathMatch(.*)*', redirect: '/quotes' },
    ],
    scrollBehavior: (_to, _from, savedPosition) => savedPosition ?? { top: 0 },
  })
}
