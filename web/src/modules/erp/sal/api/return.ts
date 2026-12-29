import { request } from '@/kernel/http'
import type { PageResult, SalAuditFields } from './common'

export interface SalReturnItem {
  id?: string
  lineNo?: number
  outboundId?: string | null
  outboundItemId?: string | null
  soId?: string | null
  soItemId?: string | null
  itemId: string
  itemCode?: string
  itemName?: string
  unitId: string
  unitName?: string
  qty: string
  warehouseId: string
  warehouseName?: string
  locationId?: string | null
  locationCode?: string
  locationName?: string
  batchNo?: string
  serialNos?: string
  serialPoolId?: string | null
  serialCount?: number
  serialPreview?: string[]
  outboundSerialNos?: string[]
  price?: string
  taxRate: string
  priceWithTax?: string
  amount?: string
  amountWithTax?: string
  costUnitPrice?: string
  costAmount?: string
  remark?: string
}

export interface SalReturn extends SalAuditFields {
  id: string
  billNo: string
  billDate: string
  customerId: string
  customerName?: string
  warehouseId: string
  warehouseName?: string
  warehouseNames?: string[]
  returnType: string
  outboundId?: string | null
  outboundBillNo?: string
  orderId?: string | null
  orderBillNo?: string
  currencyCode: string
  exchangeRate: string
  taxIncluded: boolean
  returnReason: string
  isQualityIssue: boolean
  sourceChannel?: string
  postSeq?: number
  wfInstanceId?: string
  docStatus: string
  status?: string
  statusLabel?: string
  statusTag?: string
  totalQty: string
  totalAmount?: string
  totalAmountWithTax?: string
  totalCostAmount?: string
  remark: string
  items?: SalReturnItem[]
}

export const listReturns = (params?: Record<string, any>) =>
  request<PageResult<SalReturn>>({ url: '/sal/returns', method: 'GET', params })

export const getReturn = (id: string) =>
  request<SalReturn>({ url: `/sal/returns/${id}`, method: 'GET' })

export const createReturn = (data: Record<string, any>) =>
  request<SalReturn>({ url: '/sal/returns', method: 'POST', data })

export const updateReturn = (id: string, data: Record<string, any>) =>
  request<SalReturn>({ url: `/sal/returns/${id}`, method: 'PUT', data })

export const deleteReturn = (id: string) =>
  request<void>({ url: `/sal/returns/${id}`, method: 'DELETE' })

export const auditReturn = (id: string) =>
  request<SalReturn>({ url: `/sal/returns/${id}/audit`, method: 'POST' })

export const unauditReturn = (id: string) =>
  request<SalReturn>({ url: `/sal/returns/${id}/unaudit`, method: 'POST' })
