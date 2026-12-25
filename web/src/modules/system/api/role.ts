import { request } from '@/kernel/http'

export interface SysRole {
  id: string
  name: string
  code: string
  sort: number
  dataScope: number
  status: number
  isBuiltin: boolean
  remark: string
  menuIds?: string[]
  deptIds?: string[]
  createdBy?: string
  createdByName?: string
  createdAt?: string
  updatedBy?: string
  updatedByName?: string
  updatedAt?: string
}

export const listRoles = (params?: Record<string, any>) =>
  request<SysRole[]>({ url: '/system/roles', method: 'GET', params })
export const createRole = (data: Record<string, any>) =>
  request<SysRole>({ url: '/system/roles', method: 'POST', data })
export const updateRole = (id: string, data: Record<string, any>) =>
  request({ url: `/system/roles/${id}`, method: 'PUT', data })
export const deleteRole = (id: string) =>
  request({ url: `/system/roles/${id}`, method: 'DELETE' })
