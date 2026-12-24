import { request } from '@/kernel/http'
import type { PageResult } from '@/kernel/composables/useTable'

export interface PurRFQItem {
  id?: string
  rfqId?: string
  lineNo?: number
  itemId: string
  itemCode?: string
  itemName?: string
  spec?: string
  unitId?: string
  unitName?: string
  qty: string | number
  requiredDate?: string | null
  targetPrice?: string | number | null
  srcType?: string
  srcId?: string | null
  srcLineId?: string | null
  awardedQuoteItemId?: string | null
  awardedSupplierId?: string | null
  awardedSupplierName?: string
  awardedPrice?: string | number | null
  remark?: string
}

export interface PurRFQSupplier {
  id?: string
  rfqId?: string
  supplierId: string
  supplierCode?: string
  supplierName?: string
  inviteStatus?: string
  quoteId?: string | null
  quoteBillNo?: string
  quoteStatus?: string
  quoteAmountWithTax?: string | number | null
  quotedAt?: string | null
  contactName?: string
  contactPhone?: string
  remark?: string
}

export interface PurRFQ {
  id: string
  billNo: string
  title: string
  billDate: string
  deadlineAt?: string | null
  buyerId?: string | null
  deptId?: string | null
  currencyCode: string
  taxIncluded: boolean
  sourcePrId?: string | null
  sourcePrNo?: string
  docStatus: string
  rfqStatus: string
  awardStatus?: string
  awardWfInstanceId?: string | null
  /** 统一状态（只读投影） */
  status?: string
  statusLabel?: string
  statusTag?: string
  awardedAt?: string | null
  awardReason?: string
  closed: boolean
  closedAt?: string | null
  closeReason?: string
  itemCount?: number
  supplierCount?: number
  quotedCount?: number
  pushedOrderNos?: string[]
  remark?: string
  approvedAt?: string | null
  createdAt?: string
  updatedAt?: string
  items?: PurRFQItem[]
  suppliers?: PurRFQSupplier[]
}

export interface CompareMatrixQuoteCell {
  quoteId: string
  quoteBillNo: string
  quoteItemId: string
  supplierId: string
  supplierCode: string
  supplierName: string
  currencyCode: string
  minQty: string | number
  price?: string | number | null
  taxRate: string | number
  priceWithTax?: string | number | null
  amountWithTax?: string | number | null
  leadTimeDays: number
  meetsMoq?: boolean
  isMatchedTier?: boolean
  isLowest: boolean
  isWinner: boolean
  winQty: string | number
  diffFromLowest?: string | number | null
  diffFromLowestPct?: string
  diffFromRefPct?: string
  remark?: string
}

export interface CompareMatrixRow {
  rfqItemId: string
  lineNo: number
  itemId: string
  itemCode: string
  itemName: string
  spec: string
  unitName: string
  qty: string | number
  targetPrice?: string | number | null
  currentListPrice?: string | number | null
  lowestPriceWithTax?: string | number | null
  awardedQuoteItemId?: string | null
  awardedSupplierId?: string | null
  quotes: CompareMatrixQuoteCell[]
}

export interface RFQCompareMatrix {
  rfqId: string
  billNo: string
  title: string
  rfqStatus: string
  awardStatus?: string
  awardWfInstanceId?: string | null
  taxIncluded: boolean
  closed?: boolean
  awardedAt?: string | null
  awardReason: string
  supplierCount?: number
  quotedCount?: number
  pushedOrderNos?: string[]
  rows: CompareMatrixRow[]
}

export interface PushRFQResult {
  createdIds: string[]
  createdBillNos: string[]
  targetType: string
}

export const listRFQs = (params?: {
  billNo?: string
  title?: string
  docStatus?: string
  rfqStatus?: string
  status?: string
  buyerId?: string
  page?: number
  pageSize?: number
}) => request<PageResult<PurRFQ>>({ url: '/pur/rfqs', method: 'GET', params })

export const getRFQ = (id: string) => request<PurRFQ>({ url: `/pur/rfqs/${id}`, method: 'GET' })
export const createRFQ = (data: Record<string, any>) => request<PurRFQ>({ url: '/pur/rfqs', method: 'POST', data })
export const updateRFQ = (id: string, data: Record<string, any>) => request<PurRFQ>({ url: `/pur/rfqs/${id}`, method: 'PUT', data })
export const addRFQSuppliers = (
  id: string,
  suppliers: { supplierId: string; contactName?: string; contactPhone?: string; remark?: string }[],
) => request<PurRFQ>({ url: `/pur/rfqs/${id}/suppliers`, method: 'POST', data: { suppliers } })
export const removeRFQSupplier = (id: string, supplierId: string) =>
  request<PurRFQ>({ url: `/pur/rfqs/${id}/suppliers/${supplierId}`, method: 'DELETE' })
export const deleteRFQ = (id: string) => request<void>({ url: `/pur/rfqs/${id}`, method: 'DELETE' })
export const submitRFQ = (id: string, comment?: string) => request<PurRFQ>({ url: `/pur/rfqs/${id}/submit`, method: 'POST', data: { comment } })
export const closeRFQ = (id: string, reason?: string) => request<PurRFQ>({ url: `/pur/rfqs/${id}/close`, method: 'POST', data: { reason } })
export const reopenRFQ = (id: string) => request<PurRFQ>({ url: `/pur/rfqs/${id}/reopen`, method: 'POST' })
export const getRFQCompareMatrix = (id: string) => request<RFQCompareMatrix>({ url: `/pur/rfqs/${id}/compare`, method: 'GET' })
export const awardRFQ = (id: string, data: { awardReason?: string; lines: { rfqItemId: string; quoteItemId: string; winQty?: string | number }[] }) =>
  request<PurRFQ>({ url: `/pur/rfqs/${id}/award`, method: 'POST', data })
export const pushRFQToPriceList = (id: string, data?: { mode?: 'new' | 'change'; effectiveFrom?: string; effectiveTo?: string | null; remark?: string }) =>
  request<PushRFQResult>({ url: `/pur/rfqs/${id}/push-price-list`, method: 'POST', data })
export const pushRFQToOrder = (id: string, data?: { remark?: string }) =>
  request<PushRFQResult>({ url: `/pur/rfqs/${id}/push-po`, method: 'POST', data })
