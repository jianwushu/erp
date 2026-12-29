import { request } from '@/kernel/http'
import type { PageResult } from '@/kernel/composables/useTable'
import type { PurReturn } from './return'

export interface PurReceiptItem {
  id?: string
  receiptId?: string
  lineNo?: number
  poId?: string | null
  poItemId?: string | null
  receiveId?: string | null
  receiveItemId?: string | null
  itemId: string
  itemCode?: string
  itemName?: string
  spec?: string
  unitId?: string
  unitName?: string
  qty: string | number
  baseQty?: string | number
  linkedQty?: string | number
  returnedQty?: string | number
  warehouseId?: string
  warehouseName?: string
  locationId?: string
  batchNo?: string
  prodDate?: string | null
  expiryDate?: string | null
  serialNos?: string[]
  serialPoolId?: string | null
  serialCount?: number
  serialPreview?: string[]
  price?: string | number | null
  taxRate: string | number
  priceWithTax?: string | number | null
  amount?: string | number | null
  taxAmount?: string | number | null
  amountWithTax?: string | number | null
  baseAmount?: string | number | null
  baseAmountWithTax?: string | number | null
  invUnitCost?: string | number | null
  invAmount?: string | number | null
  onTime?: boolean | null
  productUrl?: string
  remark?: string
}

export interface PurReceipt {
  id: string
  billNo: string
  billDate: string
  supplierId?: string | null
  supplierCode?: string
  supplierName?: string
  warehouseId: string
  warehouseName?: string
  warehouseNames?: string[]
  orderId?: string | null
  orderBillNo?: string
  receiveId?: string | null
  receiveBillNo?: string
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
  postSeq: number
  totalQty: string | number
  totalAmount?: string | number | null
  totalTaxAmount?: string | number | null
  totalAmountWithTax?: string | number | null
  baseAmount?: string | number | null
  baseAmountWithTax?: string | number | null
  onTimeDelivery?: boolean | null
  remainQty?: string | number
  remark?: string
  items?: PurReceiptItem[]
  createdAt?: string
  approvedAt?: string | null
}

export const listReceipts = (params?: {
  billNo?: string
  supplierId?: string
  warehouseId?: string
  orderId?: string
  purchaseMode?: string
  platformType?: string
  extOrderNo?: string
  shopName?: string
  docStatus?: string
  status?: string
  page?: number
  pageSize?: number
}) => request<PageResult<PurReceipt>>({ url: '/pur/receipts', method: 'GET', params })

export const getReceipt = (id: string) =>
  request<PurReceipt>({ url: `/pur/receipts/${id}`, method: 'GET' })

export const createReceipt = (data: Record<string, any>) =>
  request<PurReceipt>({ url: '/pur/receipts', method: 'POST', data })

export const updateReceipt = (id: string, data: Record<string, any>) =>
  request<PurReceipt>({ url: `/pur/receipts/${id}`, method: 'PUT', data })

export const deleteReceipt = (id: string) =>
  request<void>({ url: `/pur/receipts/${id}`, method: 'DELETE' })

export const auditReceipt = (id: string) =>
  request<PurReceipt>({ url: `/pur/receipts/${id}/audit`, method: 'POST' })

export const unauditReceipt = (id: string) =>
  request<PurReceipt>({ url: `/pur/receipts/${id}/unaudit`, method: 'POST' })

export const pushReceiptToReturn = (id: string, data: Record<string, any>) =>
  request<PurReturn>({ url: `/pur/receipts/${id}/push-return`, method: 'POST', data })
