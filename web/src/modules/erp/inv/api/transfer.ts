import { request } from '@/kernel/http'
import type { PageResult } from '@/kernel/composables/useTable'

export interface InvTransferLine {
  id?: string
  itemId: string
  itemCode?: string
  itemName?: string
  spec?: string
  unitName?: string
  trackMode?: string
  fromLocationId?: string | null
  fromLocCode?: string
  fromLocName?: string
  toLocationId?: string | null
  toLocCode?: string
  toLocName?: string
  batchNo?: string
  serialNos?: string[]
  serialPoolId?: string | null
  serialCount?: number
  serialPreview?: string[]
  qty: string | number
  unitCost?: string | number | null
  amount?: string | number | null
  remark?: string
}

export interface InvTransferDoc {
  id: string
  billNo: string
  transferMode: 'one_step' | 'two_step' | string
  fromWhId?: string
  fromWarehouseId?: string
  fromWhName?: string
  toWhId?: string
  toWarehouseId?: string
  toWhName?: string
  billDate?: string
  bizDate?: string
  docStatus: string
  inStatus?: string
  execStatus?: string
  totalQty?: string | number
  totalAmount?: string | number | null
  remark?: string
  items?: InvTransferLine[]
  lines?: InvTransferLine[]
  createdAt?: string
  auditedAt?: string | null
  receivedAt?: string | null
}

export const listTransfers = (params?: {
  fromWarehouseId?: string
  toWarehouseId?: string
  transferMode?: string
  billNo?: string
  docStatus?: string
  page?: number
  pageSize?: number
}) => request<PageResult<InvTransferDoc>>({ url: '/inv/transfers', method: 'GET', params })

export const getTransfer = (id: string) =>
  request<InvTransferDoc>({ url: `/inv/transfers/${id}`, method: 'GET' })

export const createTransfer = (data: Record<string, any>) =>
  request<InvTransferDoc>({ url: '/inv/transfers', method: 'POST', data })

export const updateTransfer = (id: string, data: Record<string, any>) =>
  request<InvTransferDoc>({ url: `/inv/transfers/${id}`, method: 'PUT', data })

export const deleteTransfer = (id: string) =>
  request<void>({ url: `/inv/transfers/${id}`, method: 'DELETE' })

export const auditTransfer = (id: string) =>
  request<void>({ url: `/inv/transfers/${id}/audit`, method: 'POST' })

export const receiveTransfer = (id: string) =>
  request<void>({ url: `/inv/transfers/${id}/receive`, method: 'POST' })

export const unauditTransfer = (id: string) =>
  request<void>({ url: `/inv/transfers/${id}/unaudit`, method: 'POST' })
