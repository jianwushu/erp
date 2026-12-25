import { request } from '@/kernel/http'

export interface SysConfig {
  id: string
  name: string
  key: string
  value: string
  isBuiltin: boolean
  remark: string
  createdBy?: string
  createdByName?: string
  createdAt?: string
  updatedBy?: string
  updatedByName?: string
  updatedAt?: string
}

export const listConfigs = (params?: Record<string, any>) =>
  request<SysConfig[]>({ url: '/system/configs', method: 'GET', params })
export const createConfig = (data: Record<string, any>) =>
  request<SysConfig>({ url: '/system/configs', method: 'POST', data })
export const updateConfig = (id: string, data: Record<string, any>) =>
  request({ url: `/system/configs/${id}`, method: 'PUT', data })
export const deleteConfig = (id: string) =>
  request({ url: `/system/configs/${id}`, method: 'DELETE' })
