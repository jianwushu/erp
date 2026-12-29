import type { ViewLoader } from '@/kernel/module'

export type SidebarTheme = 'dark' | 'obsidian' | 'light'
export type ColorMode = 'light' | 'dark' | 'system'

export interface AppOverrides {
  title: string
  subtitle?: string
  logo?: string
  primaryColor?: string
  sidebarTheme?: SidebarTheme
  colorMode?: ColorMode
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
  title: '供应链管理系统',
  subtitle: '供应链管理平台',
}
