import { request } from '@/kernel/http'
import type { PageResult } from '@/kernel/composables/useTable'

export interface InvOtherInLine {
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
  qty: string | number
  unitCost: string | number
  unitCostWithTax?: string | number
  taxRate?: string | number
  amount?: string | number
  taxAmount?: string | number
  amountWithTax?: string | number
  remark?: string
}

export interface InvOtherInDoc {
  id: string
  billNo: string
  warehouseId: string
  whName?: string
  billDate?: string
  bizDate?: string
  reasonCode: string
  deptId?: string | null
  deptName?: string
  handlerId?: string | null
  handlerName?: string
  docStatus: string
  taxIncluded?: boolean
  totalQty?: string | number
  totalAmount?: string | number | null
  totalTaxAmount?: string | number | null
  totalAmountWithTax?: string | number | null
  remark?: string
  items?: InvOtherInLine[]
  lines?: InvOtherInLine[]
  createdAt?: string
  auditedAt?: string | null
}

export const listOtherInDocs = (params?: {
  warehouseId?: string
  billNo?: string
  reasonCode?: string
  docStatus?: string
  page?: number
  pageSize?: number
}) => request<PageResult<InvOtherInDoc>>({ url: '/inv/other-in', method: 'GET', params })

export const getOtherInDoc = (id: string) =>
  request<InvOtherInDoc>({ url: `/inv/other-in/${id}`, method: 'GET' })

export const createOtherInDoc = (data: Record<string, any>) =>
  request<InvOtherInDoc>({ url: '/inv/other-in', method: 'POST', data })

export const updateOtherInDoc = (id: string, data: Record<string, any>) =>
  request<InvOtherInDoc>({ url: `/inv/other-in/${id}`, method: 'PUT', data })

export const deleteOtherInDoc = (id: string) =>
  request<void>({ url: `/inv/other-in/${id}`, method: 'DELETE' })

export const auditOtherInDoc = (id: string) =>
  request<void>({ url: `/inv/other-in/${id}/audit`, method: 'POST' })

export const unauditOtherInDoc = (id: string) =>
  request<void>({ url: `/inv/other-in/${id}/unaudit`, method: 'POST' })
