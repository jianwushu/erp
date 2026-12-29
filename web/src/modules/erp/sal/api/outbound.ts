import { request } from '@/kernel/http'
import type { PageResult, SalAuditFields } from './common'
import type { SalReturn } from './return'

export interface SalOutboundItem {
  id?: string
  lineNo?: number
  soId?: string | null
  soItemId?: string | null
  itemId: string
  itemCode?: string
  itemName?: string
  unitId: string
  unitName?: string
  qty: string
  linkedQty?: string
  returnedQty?: string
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
  price?: string
  taxRate: string
  priceWithTax?: string
  amount?: string
  amountWithTax?: string
  costUnitPrice?: string
  costAmount?: string
  lineProfit?: string
  remark?: string
}

export interface SalOutbound extends SalAuditFields {
  id: string
  billNo: string
  billDate: string
  customerId: string
  customerName?: string
  warehouseId: string
  warehouseName?: string
  warehouseNames?: string[]
  orderId?: string | null
  orderBillNo?: string
  currencyCode: string
  exchangeRate: string
  taxIncluded: boolean
  sourceChannel?: string
  postSeq?: number
  docStatus: string
  execStatus: string
  status?: string
  statusLabel?: string
  statusTag?: string
  onTimeDelivery?: boolean | null
  wfInstanceId?: string
  totalQty: string
  totalAmount?: string
  totalAmountWithTax?: string
  totalCostAmount?: string
  actualProfit?: string
  actualMarginRate?: string
  remainQty?: string | number
  remark: string
  items?: SalOutboundItem[]
}

export const listOutbounds = (params?: Record<string, any>) =>
  request<PageResult<SalOutbound>>({ url: '/sal/outbounds', method: 'GET', params })

export const getOutbound = (id: string) =>
  request<SalOutbound>({ url: `/sal/outbounds/${id}`, method: 'GET' })

export const createOutbound = (data: Record<string, any>) =>
  request<SalOutbound>({ url: '/sal/outbounds', method: 'POST', data })

export const updateOutbound = (id: string, data: Record<string, any>) =>
  request<SalOutbound>({ url: `/sal/outbounds/${id}`, method: 'PUT', data })

export const deleteOutbound = (id: string) =>
  request<void>({ url: `/sal/outbounds/${id}`, method: 'DELETE' })

export const auditOutbound = (id: string) =>
  request<SalOutbound>({ url: `/sal/outbounds/${id}/audit`, method: 'POST' })

export const unauditOutbound = (id: string) =>
  request<SalOutbound>({ url: `/sal/outbounds/${id}/unaudit`, method: 'POST' })

export const pushOutboundToReturn = (id: string, data: { returnType?: string; warehouseId?: string } = {}) =>
  request<SalReturn>({ url: `/sal/outbounds/${id}/push-return`, method: 'POST', data })
