import { request } from '@/kernel/http'
import type { PageResult } from '@/kernel/composables/useTable'

export interface PurPriceListItem {
  id?: string
  priceListId?: string
  lineNo?: number
  itemId: string
  itemCode?: string
  itemName?: string
  spec?: string
  unitId?: string
  unitName?: string
  minQty: string | number
  price?: string | number | null
  taxRate: string | number
  priceWithTax?: string | number | null
  leadTimeDays: number
  closed?: boolean
  changeStatus?: string
  changeBillNo?: string
  changeSeq?: number
  changeAt?: string | null
  changeCount?: number
  remark?: string
}

export interface PurPriceList {
  id: string
  billNo: string
  name?: string
  scope: 'supplier' | 'general' | string
  supplierId?: string | null
  supplierCode?: string
  supplierName?: string
  priceType: 'purchase' | 'outsource' | 'vmi' | string
  isDefault: boolean
  currencyCode: string
  taxIncluded: boolean
  effectiveFrom: string
  effectiveTo?: string | null
  docStatus: string
  wfInstanceId?: string | null
  status?: string
  statusLabel?: string
  statusTag?: string
  closed: boolean
  closedAt?: string | null
  closeReason?: string
  replacedFromId?: string | null
  replacedFromBillNo?: string
  effectiveStatus?: string
  changed?: boolean
  lastChangeBillNo?: string
  lastChangeType?: string
  itemCount?: number
  remark?: string
  items?: PurPriceListItem[]
  createdAt?: string
  approvedAt?: string | null
}

export interface BestPriceResp {
  matched: boolean
  priceSource: string
  priceScope?: string
  priceType?: string
  sourceBillNo?: string
  price?: string | number | null
  taxRate: string | number
  priceWithTax?: string | number | null
  leadTimeDays: number
  currencyCode: string
  refPurPrice?: string | number | null
}

export const listPriceLists = (params?: {
  scope?: string
  priceType?: string
  supplierId?: string
  billNo?: string
  docStatus?: string
  status?: string
  effectiveDate?: string
  onlyEffective?: boolean
  page?: number
  pageSize?: number
}) => request<PageResult<PurPriceList>>({ url: '/pur/price-lists', method: 'GET', params })

export const getPriceList = (id: string) =>
  request<PurPriceList>({ url: `/pur/price-lists/${id}`, method: 'GET' })

export const createPriceList = (data: Record<string, any>) =>
  request<PurPriceList>({ url: '/pur/price-lists', method: 'POST', data })

export const updatePriceList = (id: string, data: Record<string, any>) =>
  request<PurPriceList>({ url: `/pur/price-lists/${id}`, method: 'PUT', data })

export const deletePriceList = (id: string) =>
  request<void>({ url: `/pur/price-lists/${id}`, method: 'DELETE' })

export const submitPriceList = (id: string, comment?: string) =>
  request<PurPriceList>({ url: `/pur/price-lists/${id}/submit`, method: 'POST', data: { comment } })

export const closePriceList = (
  id: string,
  data?: { effectiveTo?: string | null; immediate?: boolean; reason?: string },
) => request<PurPriceList>({ url: `/pur/price-lists/${id}/close`, method: 'POST', data })

export const lookupBestPrice = (params: {
  supplierId?: string
  itemId: string
  qty?: string | number
  billDate?: string
  priceType?: string
}) => request<BestPriceResp>({ url: '/pur/best-price', method: 'GET', params })
