import { request } from '@/kernel/http'
import type { PageResult } from '@/kernel/composables/useTable'

export interface WfDelegate {
  id: string
  delegatorId: string
  delegatorName: string
  delegateeId: string
  delegateeName: string
  bizType: string
  startAt: string
  endAt: string
  status: number
  remark: string
  createdAt: string
}

export const listDelegates = (params: Record<string, any>) =>
  request<PageResult<WfDelegate>>({ url: '/workflow/delegates', method: 'GET', params })

export const createDelegate = (data: Record<string, any>) =>
  request<WfDelegate>({ url: '/workflow/delegates', method: 'POST', data })

export const updateDelegate = (id: string, data: Record<string, any>) =>
  request<WfDelegate>({ url: `/workflow/delegates/${id}`, method: 'PUT', data })

export const deleteDelegate = (id: string) =>
  request({ url: `/workflow/delegates/${id}`, method: 'DELETE' })
