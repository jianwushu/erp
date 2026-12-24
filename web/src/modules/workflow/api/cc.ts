import { request } from '@/kernel/http'
import type { PageResult } from '@/kernel/composables/useTable'

export interface WfCC {
  id: string
  instanceId: string
  nodeId: string
  nodeName: string
  userId: string
  userName: string
  isRead: boolean
  readAt?: string
  createdAt: string
  title?: string
  definitionName?: string
  initiatorName?: string
  instanceStatus?: string
}

export const listMyCC = (params: Record<string, any>) =>
  request<PageResult<WfCC>>({ url: '/workflow/cc', method: 'GET', params })

export const markCCRead = (id: string) =>
  request({ url: `/workflow/cc/${id}/read`, method: 'POST' })
