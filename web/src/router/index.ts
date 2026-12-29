import { ChartCandlestick, Landmark, Plus } from '@lucide/vue'
import { createRouter, createWebHistory } from 'vue-router'
import Exchanges from '../views/Exchanges.vue'
import Monitor from '../views/Monitor.vue'
import Stocks from '../views/Stocks.vue'

export const pages = [
  {
    path: '/watchlist',
    name: 'watchlist',
    // 自选列表常驻布局，供侧栏操作和监控补拉复用。
    components: {},
    meta: { title: '自选行情', subtitle: '腾讯行情快照 · 交易所当地时间 · 报价可能延迟', icon: ChartCandlestick },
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

export const monitorPages = [
  { path: '/monitor/overview', title: '运行概览', admin: true },
  { path: '/monitor/runs', title: '执行记录', admin: true },
  { path: '/monitor/stocks', title: '股票采集状态', admin: false },
] as const

export function createAppRouter(history = createWebHistory()) {
  return createRouter({
    history,
    routes: [
      ...pages,
      { path: '/monitor', redirect: '/monitor/overview' },
      ...monitorPages.map(item => ({
        path: item.path,
        components: { monitor: Monitor },
        meta: { title: item.title, subtitle: '采集监控 · 北京时间', monitor: true, admin: item.admin },
      })),
      { path: '/', redirect: '/watchlist' },
      { path: '/:pathMatch(.*)*', redirect: '/watchlist' },
    ],
    scrollBehavior: (_to, _from, savedPosition) => savedPosition ?? { top: 0 },
  })
}
