import type { ViewLoader } from '@/kernel/module'

export interface AppOverrides {
  title: string
  subtitle?: string
  layout?: ViewLoader
  loginView?: ViewLoader
  dashboardView?: ViewLoader
  /** 覆盖任意模块页面，key 为菜单 component 字段 */
  views?: Record<string, ViewLoader>
}

/**
 * 二开定制入口：
 * 修改站点名称、替换默认 Layout、首页、登录页或任意模块视图，只需修改本文件，无需修改 src/kernel 或 src/layout。
 */
export const overrides: AppOverrides = {
  title: 'ERP 供应链系统',
  subtitle: '前后端一体化智能供应链管理平台',
  layout: () => import('./ErpLayout.vue'),
  // 首页使用底座默认公共门户（欢迎/公告/待办），业务驾驶舱挂在工作台菜单下
}
