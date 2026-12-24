import { request } from '@/kernel/http'
import type { PageResult } from '@/kernel/composables/useTable'

export interface PurQuoteItem {
  id?: string
  quoteId?: string
  rfqItemId?: string | null
  lineNo?: number
  itemId: string
  itemCode?: string
  itemName?: string
  spec?: string
  unitId?: string
  unitName?: string
  qty: string | number
  minQty: string | number
  price?: string | number | null
  taxRate: string | number
  priceWithTax?: string | number | null
  amount?: string | number | null
  taxAmount?: string | number | null
  amountWithTax?: string | number | null
  leadTimeDays: number
  isWinner?: boolean
  winQty?: string | number
  remark?: string
}

export interface PurQuote {
  id: string
  billNo: string
  rfqId?: string | null
  rfqBillNo?: string
  supplierId: string
  supplierCode?: string
  supplierName?: string
  quoteDate: string
  validFrom: string
  validTo?: string | null
  currencyCode: string
  exchangeRate: string | number
  taxIncluded: boolean
  docStatus: string
  quoteStatus: string
  /** 统一状态（只读投影） */
  status?: string
  statusLabel?: string
  statusTag?: string
  itemCount?: number
  totalAmount?: string | number | null
  totalTaxAmount?: string | number | null
  totalAmountWithTax?: string | number | null
  remark?: string
  approvedAt?: string | null
  createdAt?: string
  updatedAt?: string
  items?: PurQuoteItem[]
}

export const listQuotes = (params?: {
  billNo?: string
  rfqId?: string
  supplierId?: string
  quoteStatus?: string
  docStatus?: string
  status?: string
  page?: number
  pageSize?: number
}) => request<PageResult<PurQuote>>({ url: '/pur/quotes', method: 'GET', params })

export const getQuote = (id: string) => request<PurQuote>({ url: `/pur/quotes/${id}`, method: 'GET' })
export const createQuote = (data: Record<string, any>) => request<PurQuote>({ url: '/pur/quotes', method: 'POST', data })
export const updateQuote = (id: string, data: Record<string, any>) => request<PurQuote>({ url: `/pur/quotes/${id}`, method: 'PUT', data })
export const deleteQuote = (id: string) => request<void>({ url: `/pur/quotes/${id}`, method: 'DELETE' })
export const confirmQuote = (id: string) => request<PurQuote>({ url: `/pur/quotes/${id}/confirm`, method: 'POST' })
export const rejectQuote = (id: string, reason?: string) => request<PurQuote>({ url: `/pur/quotes/${id}/reject`, method: 'POST', data: { reason } })
