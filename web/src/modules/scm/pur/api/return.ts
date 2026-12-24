import { request } from '@/kernel/http'
import type { PageResult } from '@/kernel/composables/useTable'

export interface PurReturnItem {
  id?: string
  returnId?: string
  lineNo?: number
  receiptId?: string | null
  receiptItemId?: string | null
  poId?: string | null
  poItemId?: string | null
  itemId: string
  itemCode?: string
  itemName?: string
  spec?: string
  unitId?: string
  unitName?: string
  qty: string | number
  baseQty?: string | number
  warehouseId?: string
  warehouseName?: string
  locationId?: string
  batchNo?: string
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
  remark?: string
}

export interface PurReturn {
  id: string
  billNo: string
  billDate: string
  supplierId: string
  supplierCode?: string
  supplierName?: string
  warehouseId: string
  warehouseName?: string
  warehouseNames?: string[]
  receiptId?: string | null
  receiptBillNo?: string
  orderId?: string | null
  orderBillNo?: string
  currencyCode: string
  exchangeRate: string | number
  taxIncluded: boolean
  returnReason?: string
  isQualityIssue: boolean
  sourceChannel: string
  docStatus: string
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
  remark?: string
  items?: PurReturnItem[]
  createdAt?: string
  approvedAt?: string | null
}

export const listReturns = (params?: {
  billNo?: string
  supplierId?: string
  warehouseId?: string
  receiptId?: string
  docStatus?: string
  status?: string
  page?: number
  pageSize?: number
}) => request<PageResult<PurReturn>>({ url: '/pur/returns', method: 'GET', params })

export const getReturn = (id: string) =>
  request<PurReturn>({ url: `/pur/returns/${id}`, method: 'GET' })

export const createReturn = (data: Record<string, any>) =>
  request<PurReturn>({ url: '/pur/returns', method: 'POST', data })

export const updateReturn = (id: string, data: Record<string, any>) =>
  request<PurReturn>({ url: `/pur/returns/${id}`, method: 'PUT', data })

export const deleteReturn = (id: string) =>
  request<void>({ url: `/pur/returns/${id}`, method: 'DELETE' })

export const auditReturn = (id: string) =>
  request<PurReturn>({ url: `/pur/returns/${id}/audit`, method: 'POST' })

export const unauditReturn = (id: string) =>
  request<PurReturn>({ url: `/pur/returns/${id}/unaudit`, method: 'POST' })
