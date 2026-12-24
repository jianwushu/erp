import { request } from '@/kernel/http'
import type { PageResult } from '@/kernel/composables/useTable'
import type { LedgerView } from './ledger'

export interface StockView {
  id: string
  warehouseId: string
  whCode?: string
  whName?: string
  locationId?: string
  locCode?: string
  locName?: string
  itemId: string
  itemCode?: string
  itemName?: string
  spec?: string
  unitName?: string
  batchId?: string
  batchNo?: string
  stockStatus: string
  onHandQty: string | number
  reservedQty: string | number
  availableQty: string | number
  inTransitQty: string | number
  expectedInQty?: string | number
  expectedOutQty?: string | number
  projectedAvailableQty?: string | number
  avgCost?: string | number | null
  stockAmount?: string | number | null
  avgCostWithTax?: string | number | null
  stockTaxAmount?: string | number | null
  stockAmountWithTax?: string | number | null
  updatedAt?: string
}

export interface SupplyDemandItem {
  billType: string
  billId?: string
  billNo: string
  billLineId?: string
  direction: 'in' | 'out' | string
  stage: string
  expectedDate: string
  qty: string | number
  unreservedQty?: string | number
  warehouseId?: string
  whName?: string
  itemId?: string
  itemCode?: string
  itemName?: string
  ownerId?: string
  planTrackNo?: string
  operatorName?: string
  remark?: string
}

export interface ProjectionDay {
  date: string
  openingQty: string | number
  expectedInQty: string | number
  expectedOutQty: string | number
  endingQty: string | number
  belowZero: boolean
  belowSafety: boolean
  details?: SupplyDemandItem[]
}

export interface ProjectionResp {
  itemId?: string
  itemCode?: string
  itemName?: string
  warehouseId?: string
  whName?: string
  days: number
  includeDraft?: boolean
  openingOnHandQty: string | number
  openingReservedQty: string | number
  openingAvailableQty: string | number
  safetyStock: string | number
  firstBelowZeroDate?: string
  firstBelowSafetyDate?: string
  timeline: ProjectionDay[]
}

export interface InvAlertRule {
  id: string
  ruleName?: string
  alertType: string
  warehouseId?: string | null
  whName?: string
  itemId?: string | null
  itemCode?: string
  itemName?: string
  includeInTransit?: boolean
  advanceDays?: number
  slowMovingDays?: number
  thresholdQty?: string | number | null
  enabled: boolean
  remark?: string
  updatedAt?: string
}

export interface InvAlertLog {
  id: string
  alertType: string
  warehouseId?: string
  whName?: string
  itemId?: string
  itemCode?: string
  itemName?: string
  batchNo?: string
  currentQty?: string | number
  thresholdVal?: string | number
  suggestQty?: string | number | null
  message: string
  status: string
  triggeredAt: string
  resolvedAt?: string | null
}

export interface StockDetailResp {
  itemId: string
  itemCode?: string
  itemName?: string
  spec?: string
  unitName?: string
  warehouseId?: string
  totalOnHand: string | number
  totalReserved: string | number
  totalAvailable: string | number
  totalInTransit: string | number
  stocks: StockView[]
  reserves: Array<{
    id: string
    reserveType: string
    billType: string
    billId: string
    billNo: string
    qty: string | number
    consumedQty: string | number
    releasedQty: string | number
    status: string
  }>
  ledgers: LedgerView[]
}

export const getStockDetail = (params: {
  itemId: string
  warehouseId?: string
  ledgerLimit?: number
}) => request<StockDetailResp>({ url: '/inv/stocks/detail', method: 'GET', params })

export const listStocks = (params?: {
  warehouseId?: string
  itemId?: string
  locationId?: string
  batchId?: string
  stockStatus?: string
  onlyNonZero?: boolean
  keyword?: string
  page?: number
  pageSize?: number
}) => request<PageResult<StockView>>({ url: '/inv/stocks', method: 'GET', params })
