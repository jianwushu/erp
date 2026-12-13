import { request } from '@/kernel/http'
import type { MenuNode } from '@/kernel/stores/auth'

export const listMenus = () =>
  request<MenuNode[]>({ url: '/system/menus', method: 'GET' })
export const createMenu = (data: Record<string, any>) =>
  request({ url: '/system/menus', method: 'POST', data })
export const updateMenu = (id: string, data: Record<string, any>) =>
  request({ url: `/system/menus/${id}`, method: 'PUT', data })
export const deleteMenu = (id: string) =>
  request({ url: `/system/menus/${id}`, method: 'DELETE' })
