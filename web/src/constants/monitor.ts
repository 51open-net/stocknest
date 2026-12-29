export const tasks: Record<string, string> = { minutes: '分钟线采集', settlement: 'K 线结算', quotes: '刷新行情', pull: '分钟线补拉' }
export const labels: Record<string, string> = {
  normal: '正常', success: '成功', fallback_success: '备用源成功', failed: '失败', partial: '部分成功',
  running: '执行中', timeout: '执行超时', interrupted: '已中断', cancelled: '已取消', missed: '漏执行',
  disabled: '已关闭', late: '调度延迟', stopped: '已停止', offline: '心跳异常', skipped: '跳过',
  no_data: '无数据', closed: '休市', stale: '滞后待确认', delayed: '延迟', pending: '待更新',
  unwatched: '未参与采集', unknown: '无记录', manual: '手动', timer: '定时', startup: '启动',
  eastmoney: '东方财富', tencent: '腾讯', local: '本地', duplicate: '重复调度',
}
