import { request } from '@/kernel/http'
import type { PageResult } from '@/kernel/composables/useTable'

export interface PurOrderChangeItem {
  id?: string
  lineNo?: number
  changeType: 'modify' | 'add' | string
  orderItemId?: string | null
  itemId: string
  itemCode?: string
  itemName?: string
  spec?: string
  unitId: string
  unitName?: string
  oldQty?: string | number
  newQty: string | number
  executedQty?: string | number
  oldPrice?: string | number | null
  newPrice?: string | number | null
  oldPriceWithTax?: string | number | null
  newPriceWithTax?: string | number | null
  oldTaxRate?: string | number
  newTaxRate?: string | number
  oldExpectedDate?: string | null
  newExpectedDate?: string | null
  oldClosed?: boolean
  newClosed?: boolean
  remark?: string
}

export interface PurOrderChange {
  id: string
  billNo: string
  billDate: string
  orderId: string
  orderBillNo: string
  supplierId: string
  supplierName?: string
  changeSeq: number
  changeReason: string
  docStatus: string
  wfInstanceId?: string | null
  status?: string
  statusLabel?: string
  statusTag?: string
  oldTotalQty: string | number
  newTotalQty: string | number
  oldAmountWithTax?: string | number | null
  newAmountWithTax?: string | number | null
  remark?: string
  approvedAt?: string | null
  createdAt?: string
  items?: PurOrderChangeItem[]
}

export const listOrderChanges = (params?: {
  orderId?: string
  orderBillNo?: string
  docStatus?: string
  status?: string
  page?: number
  pageSize?: number
}) => request<PageResult<PurOrderChange>>({ url: '/pur/order-changes', method: 'GET', params })

export const getOrderChange = (id: string) =>
  request<PurOrderChange>({ url: `/pur/order-changes/${id}`, method: 'GET' })

export const createOrderChange = (data: Record<string, any>) =>
  request<PurOrderChange>({ url: '/pur/order-changes', method: 'POST', data })

export const deleteOrderChange = (id: string) =>
  request<void>({ url: `/pur/order-changes/${id}`, method: 'DELETE' })

export const submitOrderChange = (id: string, comment?: string) =>
  request<PurOrderChange>({ url: `/pur/order-changes/${id}/submit`, method: 'POST', data: { comment } })
