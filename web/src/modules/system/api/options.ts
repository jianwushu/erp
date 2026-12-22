import { request } from '@/kernel/http'
import type { MenuNode } from '@/kernel/stores/auth'
import type { SysDept } from './dept'

export interface RoleOption {
  id: string
  name: string
  code: string
  sort: number
  status: number
  isBuiltin: boolean
}

export interface SystemOptions {
  depts: SysDept[]
  roles: RoleOption[]
  menus: MenuNode[]
}

export const getSystemOptions = () =>
  request<SystemOptions>({ url: '/system/options', method: 'GET' })
