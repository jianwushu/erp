import { request } from '@/kernel/http'
import type { PageResult } from '@/kernel/composables/useTable'

export interface NoticeItem {
  id: string
  title: string
  type: string
  content: string
  status: number
  version: number
  createdBy?: string
  createdByName?: string
  createdAt?: string
  updatedBy?: string
  updatedByName?: string
  updatedAt?: string
}

export const listNotices = (params: Record<string, any>) =>
  request<PageResult<NoticeItem>>({ url: '/notice', method: 'GET', params })

export const latestNotices = (limit = 5) =>
  request<NoticeItem[]>({ url: '/notice/latest', method: 'GET', params: { limit } })

export const createNotice = (data: Record<string, any>) =>
  request<NoticeItem>({ url: '/notice', method: 'POST', data })

export const updateNotice = (id: string, data: Record<string, any>) =>
  request({ url: `/notice/${id}`, method: 'PUT', data })

export const deleteNotice = (id: string) =>
  request({ url: `/notice/${id}`, method: 'DELETE' })
