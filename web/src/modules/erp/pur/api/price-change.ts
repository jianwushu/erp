import { request } from '@/kernel/http'
import type { PageResult } from '@/kernel/composables/useTable'

export interface PurPriceChangeItem {
  id?: string
  lineNo?: number
  changeType: 'modify' | 'add' | 'cancel' | string
  priceListItemId?: string | null
  itemId: string
  itemCode?: string
  itemName?: string
  spec?: string
  unitId?: string
  unitName?: string
  minQty: string | number
  oldPrice?: string | number | null
  newPrice?: string | number | null
  oldTaxRate?: string | number
  newTaxRate: string | number
  oldPriceWithTax?: string | number | null
  newPriceWithTax?: string | number | null
  oldLeadTimeDays?: number
  newLeadTimeDays: number
  oldClosed?: boolean
  newClosed?: boolean
  remark?: string
}

export interface PurPriceChange {
  id: string
  billNo: string
  billDate: string
  priceListId: string
  priceListBillNo: string
  priceListName?: string
  scope: 'supplier' | 'general' | string
  supplierId?: string | null
  supplierName?: string
  priceType: string
  currencyCode: string
  taxIncluded: boolean
  changeSeq: number
  changeReason: string
  docStatus: string
  wfInstanceId?: string | null
  status?: string
  statusLabel?: string
  statusTag?: string
  itemCount?: number
  remark?: string
  items?: PurPriceChangeItem[]
  createdAt?: string
  approvedAt?: string | null
}

export const listPriceChanges = (params?: {
  priceListId?: string
  priceListBillNo?: string
  scope?: string
  docStatus?: string
  status?: string
  page?: number
  pageSize?: number
}) => request<PageResult<PurPriceChange>>({ url: '/pur/price-changes', method: 'GET', params })

export const getPriceChange = (id: string) =>
  request<PurPriceChange>({ url: `/pur/price-changes/${id}`, method: 'GET' })

export const createPriceChange = (data: Record<string, any>) =>
  request<PurPriceChange>({ url: '/pur/price-changes', method: 'POST', data })

export const updatePriceChange = (id: string, data: Record<string, any>) =>
  request<PurPriceChange>({ url: `/pur/price-changes/${id}`, method: 'PUT', data })

export const deletePriceChange = (id: string) =>
  request<void>({ url: `/pur/price-changes/${id}`, method: 'DELETE' })

export const submitPriceChange = (id: string, comment?: string) =>
  request<PurPriceChange>({ url: `/pur/price-changes/${id}/submit`, method: 'POST', data: { comment } })
