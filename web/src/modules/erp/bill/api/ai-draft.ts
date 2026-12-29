import { request } from '@/kernel/http'
import type { PageResult } from '@/kernel/composables/useTable'

export interface BillAIDraft {
  id: string
  billType: string
  billId: string
  billNo: string
  title: string
  toolName: string
  tokenName: string
  promptSummary: string
  confirmUrl: string
  status: 'pending' | 'confirmed' | 'voided'
  confirmedBy?: string
  confirmedAt?: string
  voidedBy?: string
  voidedAt?: string
  remark: string
  createdAt: string
}

export const listAIDrafts = (params?: {
  status?: string
  billType?: string
  keyword?: string
  page?: number
  pageSize?: number
}) => request<PageResult<BillAIDraft>>({ url: '/bill/ai-drafts', method: 'GET', params })

export const confirmAIDraft = (id: string, remark = '') =>
  request<BillAIDraft>({ url: `/bill/ai-drafts/${id}/confirm`, method: 'POST', data: { remark } })

export const voidAIDraft = (id: string, remark = '') =>
  request<BillAIDraft>({ url: `/bill/ai-drafts/${id}/void`, method: 'POST', data: { remark } })
