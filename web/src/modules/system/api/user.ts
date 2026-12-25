import { request } from '@/kernel/http'
import type { PageResult } from '@/kernel/composables/useTable'

export interface SysUser {
  id: string
  deptId?: string | null
  deptName?: string
  username: string
  nickname: string
  email: string
  phone: string
  gender: string
  status: number
  remark: string
  roleIds?: string[]
  ext?: Record<string, any>
  createdBy?: string
  createdByName?: string
  createdAt?: string
  updatedBy?: string
  updatedByName?: string
  updatedAt?: string
}

export const listUsers = (params: Record<string, any>) =>
  request<PageResult<SysUser>>({ url: '/system/users', method: 'GET', params })
export const createUser = (data: Record<string, any>) =>
  request<SysUser>({ url: '/system/users', method: 'POST', data })
export const updateUser = (id: string, data: Record<string, any>) =>
  request({ url: `/system/users/${id}`, method: 'PUT', data })
export const deleteUser = (id: string) =>
  request({ url: `/system/users/${id}`, method: 'DELETE' })
export const resetUserPwd = (id: string, password = '') =>
  request({ url: `/system/users/${id}/reset-password`, method: 'PUT', data: { password } })
