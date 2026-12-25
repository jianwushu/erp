import { request } from '@/kernel/http'
import type { PageResult, SalAuditFields } from './common'

export interface SalPriceChangeItem {
  id?: string
  lineNo?: number
  changeType: 'modify' | 'add' | 'cancel' | string
  priceListItemId?: string | null
  itemId: string
  itemCode?: string
  itemName?: string
  spec?: string
  unitId: string
  unitName?: string
  minQty: string | number
  oldPrice?: string | number | null
  newPrice?: string | number | null
  oldTaxRate?: string | number
  newTaxRate?: string | number
  oldPriceWithTax?: string | number | null
  newPriceWithTax?: string | number | null
  oldFloorPrice?: string | number | null
  newFloorPrice?: string | number | null
  oldFloorPriceWithTax?: string | number | null
  newFloorPriceWithTax?: string | number | null
  oldClosed?: boolean
  newClosed?: boolean
  remark?: string
}

export interface SalPriceChange extends SalAuditFields {
  id: string
  billNo: string
  billDate: string
  priceListId: string
  priceListBillNo: string
  customerId?: string | null
  customerName?: string
  priceLevel: string
  currencyCode: string
  taxIncluded: boolean
  changeSeq: number
  changeReason: string
  docStatus: string
  wfInstanceId?: string | null
  status?: string
  statusLabel?: string
  statusTag?: string
  remark?: string
  items?: SalPriceChangeItem[]
}

export const listPriceChanges = (params?: Record<string, any>) =>
  request<PageResult<SalPriceChange>>({ url: '/sal/price-changes', method: 'GET', params })

export const getPriceChange = (id: string) =>
  request<SalPriceChange>({ url: `/sal/price-changes/${id}`, method: 'GET' })

export const createPriceChange = (data: Record<string, any>) =>
  request<SalPriceChange>({ url: '/sal/price-changes', method: 'POST', data })

export const updatePriceChange = (id: string, data: Record<string, any>) =>
  request<SalPriceChange>({ url: `/sal/price-changes/${id}`, method: 'PUT', data })

export const deletePriceChange = (id: string) =>
  request<void>({ url: `/sal/price-changes/${id}`, method: 'DELETE' })

export const submitPriceChange = (id: string) =>
  request<SalPriceChange>({ url: `/sal/price-changes/${id}/submit`, method: 'POST', data: {} })
