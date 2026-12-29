import { request } from '@/kernel/http'
import type { PageResult, SalAuditFields } from './common'
import type { SalOrder } from './order'

export interface SalQuotationItem {
  id?: string
  lineNo?: number
  itemId: string
  itemCode?: string
  itemName?: string
  unitId: string
  unitName?: string
  qty: string
  linkedQty?: string
  executedQty?: string
  price?: string
  taxRate: string
  priceWithTax?: string
  discountRate: string
  amount?: string
  amountWithTax?: string
  priceSource?: string
  floorPrice?: string
  belowFloor?: boolean
  deliveryDate?: string | null
  remark?: string
}

export interface SalQuotation extends SalAuditFields {
  id: string
  billNo: string
  billDate: string
  customerId: string
  customerCode?: string
  customerName?: string
  ownerId?: string | null
  ownerName?: string
  ownerDeptName?: string
  deptId?: string | null
  paymentTermId?: string | null
  paymentTermCode?: string
  paymentTermName?: string
  sourceChannel?: string
  closeReason?: string
  wfInstanceId?: string
  quoteVersion: number
  validFrom: string
  validTo: string
  currencyCode: string
  exchangeRate: string
  taxIncluded: boolean
  belowFloorPrice: boolean
  lowMargin: boolean
  docStatus: string
  execStatus: string
  closed: boolean
  status?: string
  statusLabel?: string
  statusTag?: string
  totalQty: string
  totalAmount?: string
  totalAmountWithTax?: string
  estCost?: string
  estProfit?: string
  estMarginRate?: string
  remainQty?: string | number
  remark: string
  items?: SalQuotationItem[]
}

export const listQuotations = (params?: Record<string, any>) =>
  request<PageResult<SalQuotation>>({ url: '/sal/quotations', method: 'GET', params })

export const getQuotation = (id: string) =>
  request<SalQuotation>({ url: `/sal/quotations/${id}`, method: 'GET' })

export const createQuotation = (data: Record<string, any>) =>
  request<SalQuotation>({ url: '/sal/quotations', method: 'POST', data })

export const updateQuotation = (id: string, data: Record<string, any>) =>
  request<SalQuotation>({ url: `/sal/quotations/${id}`, method: 'PUT', data })

export const deleteQuotation = (id: string) =>
  request<void>({ url: `/sal/quotations/${id}`, method: 'DELETE' })

export const submitQuotation = (id: string) =>
  request<SalQuotation>({ url: `/sal/quotations/${id}/submit`, method: 'POST', data: {} })

export const unauditQuotation = (id: string) =>
  request<SalQuotation>({ url: `/sal/quotations/${id}/unaudit`, method: 'POST' })

export const closeQuotation = (id: string, reason = '') =>
  request<SalQuotation>({ url: `/sal/quotations/${id}/close`, method: 'POST', data: { reason } })

export const reopenQuotation = (id: string) =>
  request<SalQuotation>({ url: `/sal/quotations/${id}/reopen`, method: 'POST' })

export const pushQuotationToOrder = (id: string) =>
  request<SalOrder>({ url: `/sal/quotations/${id}/push-order`, method: 'POST' })
