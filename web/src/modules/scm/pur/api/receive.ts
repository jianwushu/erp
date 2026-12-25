import { request } from '@/kernel/http'
import type { PageResult } from '@/kernel/composables/useTable'
import type { ExtOrderCheckMatch } from './common'
import type { PurReceipt } from './receipt'

export interface PurReceiveItem {
  id?: string
  receiveId?: string
  lineNo?: number
  poId?: string | null
  poItemId?: string | null
  itemId: string
  itemCode?: string
  itemName?: string
  spec?: string
  unitId?: string
  unitName?: string
  needStock: boolean
  qty: string | number
  baseQty?: string | number
  linkedQty?: string | number
  stockedQty?: string | number
  remainStockQty?: string | number
  warehouseId?: string | null
  warehouseName?: string
  receiveDeptId?: string | null
  receiveDeptName?: string
  receiverId?: string | null
  receiverName?: string
  price?: string | number | null
  taxRate: string | number
  priceWithTax?: string | number | null
  amount?: string | number | null
  taxAmount?: string | number | null
  amountWithTax?: string | number | null
  baseAmount?: string | number | null
  baseAmountWithTax?: string | number | null
  onTime?: boolean | null
  productUrl?: string
  remark?: string
}

export interface PurReceive {
  id: string
  billNo: string
  billDate: string
  supplierId?: string | null
  supplierCode?: string
  supplierName?: string
  orderId?: string | null
  orderBillNo?: string
  warehouseId?: string | null
  warehouseName?: string
  receiveDeptId?: string | null
  receiveDeptName?: string
  receiverId?: string | null
  receiverName?: string
  purchaseMode?: 'formal' | 'sporadic' | string
  platformType?: string
  shopName?: string
  extOrderNo?: string
  trackingNo?: string
  buyerId?: string | null
  buyerName?: string
  currencyCode: string
  exchangeRate: string | number
  taxIncluded: boolean
  sourceChannel: string
  docStatus: string
  execStatus: string
  status?: string
  statusLabel?: string
  statusTag?: string
  totalQty: string | number
  stockQty: string | number
  nonStockQty: string | number
  remainStockQty?: string | number
  totalAmount?: string | number | null
  totalTaxAmount?: string | number | null
  totalAmountWithTax?: string | number | null
  baseAmount?: string | number | null
  baseAmountWithTax?: string | number | null
  onTimeDelivery?: boolean | null
  remark?: string
  items?: PurReceiveItem[]
  createdAt?: string
  approvedAt?: string | null
}

export const listReceives = (params?: {
  billNo?: string
  supplierId?: string
  orderId?: string
  purchaseMode?: string
  platformType?: string
  extOrderNo?: string
  shopName?: string
  needStock?: string
  docStatus?: string
  status?: string
  page?: number
  pageSize?: number
}) => request<PageResult<PurReceive>>({ url: '/pur/receives', method: 'GET', params })

export const checkReceiveExtOrderNo = (extOrderNo: string, excludeId?: string) =>
  request<{ exists: boolean; matches: ExtOrderCheckMatch[] }>({
    url: '/pur/receives/check-ext-order',
    method: 'GET',
    params: { extOrderNo, excludeId: excludeId || undefined },
  })

export const getReceive = (id: string) =>
  request<PurReceive>({ url: `/pur/receives/${id}`, method: 'GET' })

export const createReceive = (data: Record<string, any>) =>
  request<PurReceive>({ url: '/pur/receives', method: 'POST', data })

export const updateReceive = (id: string, data: Record<string, any>) =>
  request<PurReceive>({ url: `/pur/receives/${id}`, method: 'PUT', data })

export const deleteReceive = (id: string) =>
  request<void>({ url: `/pur/receives/${id}`, method: 'DELETE' })

export const auditReceive = (id: string) =>
  request<PurReceive>({ url: `/pur/receives/${id}/audit`, method: 'POST' })

export const unauditReceive = (id: string) =>
  request<PurReceive>({ url: `/pur/receives/${id}/unaudit`, method: 'POST' })

export const pushReceiveToReceipt = (id: string, data: Record<string, any> = {}) =>
  request<PurReceipt>({ url: `/pur/receives/${id}/push-receipt`, method: 'POST', data })

export const batchPushReceivesToReceipts = (data: Record<string, any>) =>
  request<{ bills: Array<{ id: string; billNo: string; docStatus: string; supplierId?: string; warehouseId?: string; lineCount: number; totalQty: string | number }> }>({
    url: '/pur/receives/batch-push-receipt',
    method: 'POST',
    data,
  })
