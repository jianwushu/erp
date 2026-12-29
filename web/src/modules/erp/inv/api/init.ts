import { request } from '@/kernel/http'
import type { PageResult } from '@/kernel/composables/useTable'

export interface InvInitLine {
  id?: string
  itemId: string
  itemCode?: string
  itemName?: string
  spec?: string
  unitName?: string
  trackMode?: string
  locationId?: string | null
  locCode?: string
  locName?: string
  batchNo?: string
  serialNos?: string[]
  serialPoolId?: string | null
  serialCount?: number
  serialPreview?: string[]
  prodDate?: string | null
  expiryDate?: string | null
  qty: string | number
  unitCost: string | number
  unitCostWithTax?: string | number
  taxRate?: string | number
  amount?: string | number
  taxAmount?: string | number
  amountWithTax?: string | number
  remark?: string
}

export interface InvInitDoc {
  id: string
  billNo: string
  warehouseId: string
  whName?: string
  billDate?: string
  bizDate?: string
  docStatus: string
  taxIncluded?: boolean
  totalQty?: string | number
  totalAmount?: string | number | null
  totalTaxAmount?: string | number | null
  totalAmountWithTax?: string | number | null
  remark?: string
  items?: InvInitLine[]
  lines?: InvInitLine[]
  createdAt?: string
  auditedAt?: string | null
}

export const listInitDocs = (params?: {
  warehouseId?: string
  billNo?: string
  docStatus?: string
  page?: number
  pageSize?: number
}) => request<PageResult<InvInitDoc>>({ url: '/inv/init', method: 'GET', params })

export const getInitDoc = (id: string) =>
  request<InvInitDoc>({ url: `/inv/init/${id}`, method: 'GET' })

export const createInitDoc = (data: Record<string, any>) =>
  request<InvInitDoc>({ url: '/inv/init', method: 'POST', data })

export const updateInitDoc = (id: string, data: Record<string, any>) =>
  request<InvInitDoc>({ url: `/inv/init/${id}`, method: 'PUT', data })

export const deleteInitDoc = (id: string) =>
  request<void>({ url: `/inv/init/${id}`, method: 'DELETE' })

export const auditInitDoc = (id: string) =>
  request<void>({ url: `/inv/init/${id}/audit`, method: 'POST' })

export const unauditInitDoc = (id: string) =>
  request<void>({ url: `/inv/init/${id}/unaudit`, method: 'POST' })
