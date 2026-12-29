import { request } from '@/kernel/http'
import type { PageResult } from '@/kernel/composables/useTable'

export interface InvOtherOutLine {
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
  unitCost?: string | number | null
  amount?: string | number | null
  srcType?: string
  srcId?: string | null
  srcLineId?: string | null
  remark?: string
}

export interface InvOtherOutDoc {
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
  totalQty?: string | number
  totalAmount?: string | number | null
  remark?: string
  items?: InvOtherOutLine[]
  lines?: InvOtherOutLine[]
  createdAt?: string
  auditedAt?: string | null
}

export const listOtherOutDocs = (params?: {
  warehouseId?: string
  billNo?: string
  reasonCode?: string
  docStatus?: string
  page?: number
  pageSize?: number
}) => request<PageResult<InvOtherOutDoc>>({ url: '/inv/other-out', method: 'GET', params })

export const getOtherOutDoc = (id: string) =>
  request<InvOtherOutDoc>({ url: `/inv/other-out/${id}`, method: 'GET' })

export const createOtherOutDoc = (data: Record<string, any>) =>
  request<InvOtherOutDoc>({ url: '/inv/other-out', method: 'POST', data })

export const updateOtherOutDoc = (id: string, data: Record<string, any>) =>
  request<InvOtherOutDoc>({ url: `/inv/other-out/${id}`, method: 'PUT', data })

export const deleteOtherOutDoc = (id: string) =>
  request<void>({ url: `/inv/other-out/${id}`, method: 'DELETE' })

export const auditOtherOutDoc = (id: string) =>
  request<void>({ url: `/inv/other-out/${id}/audit`, method: 'POST' })

export const unauditOtherOutDoc = (id: string) =>
  request<void>({ url: `/inv/other-out/${id}/unaudit`, method: 'POST' })
