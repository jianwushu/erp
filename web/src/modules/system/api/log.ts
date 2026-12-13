import { request } from '@/kernel/http'
import type { PageResult } from '@/kernel/composables/useTable'

export interface SysLoginLog {
  id: string
  username: string
  ip: string
  userAgent: string
  status: number
  msg: string
  loginAt: string
}

export interface SysOperLog {
  id: string
  title: string
  opType: string
  method: string
  path: string
  ip: string
  username: string
  reqBody: string
  status: number
  errMsg: string
  costMs: number
  createdAt: string
}

export const listLoginLogs = (params: Record<string, any>) =>
  request<PageResult<SysLoginLog>>({ url: '/system/logs/login', method: 'GET', params })
export const listOperLogs = (params: Record<string, any>) =>
  request<PageResult<SysOperLog>>({ url: '/system/logs/oper', method: 'GET', params })
