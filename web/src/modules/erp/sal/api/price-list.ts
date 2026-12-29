import { request } from '@/kernel/http'
import type { PageResult, SalAuditFields } from './common'

export interface SalPriceListItem {
  id?: string
  lineNo?: number
  itemId: string
  itemCode?: string
  itemName?: string
  spec?: string
  unitId: string
  unitName?: string
  minQty: string
  price?: string
  taxRate: string
  priceWithTax?: string
  floorPrice?: string
  floorPriceWithTax?: string
  closed?: boolean
  changeStatus?: string
  remark?: string
}

export interface SalPriceList extends SalAuditFields {
  id: string
  billNo: string
  name: string
  customerId?: string | null
  customerCode?: string
  customerName?: string
  priceLevel: string
  currencyCode: string
  taxIncluded: boolean
  effectiveFrom: string
  effectiveTo?: string | null
  docStatus: string
  closed?: boolean
  status?: string
  statusLabel?: string
  statusTag?: string
  closedBy?: string | null
  closedAt?: string | null
  closeReason?: string
  replacedFromId?: string | null
  changed?: boolean
  lastChangeBillNo?: string
  wfInstanceId?: string
  remark: string
  items?: SalPriceListItem[]
}

export interface SalPriceLookupResp {
  priceSource: string
  sourceBillNo?: string
  price?: string
  taxRate: string
  priceWithTax?: string
  floorPrice?: string
  floorPriceWithTax?: string
  currencyCode: string
}

export interface SalHistoryPriceItem {
  billNo: string
  billDate: string
  qty: string
  price?: string
  taxRate: string
  priceWithTax?: string
  amountWithTax?: string
  currencyCode: string
}

export const lookupSalesPrice = (data: { customerId: string; itemId: string; qty?: string; billDate?: string }) =>
  request<SalPriceLookupResp>({ url: '/sal/price-lookup', method: 'POST', data })

export const getHistoryPrices = (params: { customerId: string; itemId: string; limit?: number }) =>
  request<SalHistoryPriceItem[]>({ url: '/sal/history-prices', method: 'GET', params })

export const listPriceLists = (params?: Record<string, any>) =>
  request<PageResult<SalPriceList>>({ url: '/sal/price-lists', method: 'GET', params })

export const getPriceList = (id: string) =>
  request<SalPriceList>({ url: `/sal/price-lists/${id}`, method: 'GET' })

export const createPriceList = (data: Record<string, any>) =>
  request<SalPriceList>({ url: '/sal/price-lists', method: 'POST', data })

export const updatePriceList = (id: string, data: Record<string, any>) =>
  request<SalPriceList>({ url: `/sal/price-lists/${id}`, method: 'PUT', data })

export const deletePriceList = (id: string) =>
  request<void>({ url: `/sal/price-lists/${id}`, method: 'DELETE' })

export const submitPriceList = (id: string) =>
  request<SalPriceList>({ url: `/sal/price-lists/${id}/submit`, method: 'POST', data: {} })

export const closePriceList = (id: string, reason = '', effectiveTo?: string) =>
  request<SalPriceList>({
    url: `/sal/price-lists/${id}/close`,
    method: 'POST',
    data: effectiveTo ? { reason, effectiveTo } : { reason },
  })
