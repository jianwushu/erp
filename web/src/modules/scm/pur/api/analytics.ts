import { request } from '@/kernel/http'

export interface PriceTrendPoint {
  date: string
  price?: string | number | null
  billNo?: string
  billType?: string
  billId?: string
}

export interface PriceTrendSeries {
  key: string
  supplierId: string
  supplierName: string
  source: string
  sourceLabel: string
  points: PriceTrendPoint[]
}

export interface PriceTrendRecord {
  date: string
  supplierId: string
  supplierName: string
  source: string
  sourceLabel: string
  billNo: string
  billType: string
  billId: string
  price?: string | number | null
  momPct?: string
}

export interface PriceTrendResp {
  itemId: string
  itemCode: string
  itemName: string
  spec: string
  unitName: string
  dates: string[]
  summary: {
    latestPrice?: string | number | null
    avgPrice?: string | number | null
    minPrice?: string | number | null
    maxPrice?: string | number | null
    changePct: string
    sampleCount: number
  }
  series: PriceTrendSeries[]
  records: PriceTrendRecord[]
}

export interface PriceCompareRow {
  itemId: string
  itemCode: string
  itemName: string
  spec: string
  unitName: string
  supplierId: string
  supplierCode: string
  supplierName: string
  currentListPrice?: string | number | null
  lastPoPrice?: string | number | null
  lastPoDate?: string
  lastPoBillNo?: string
  weightedAvgPrice?: string | number | null
  minPoPrice?: string | number | null
  maxPoPrice?: string | number | null
  latestQuotePrice?: string | number | null
  poCount: number
  totalQty: string | number
  benchmarkLowestPrice?: string | number | null
  diffAmount?: string | number | null
  diffPct?: string
  isHighWarning: boolean
}

export interface CostAnalysisResp {
  basis: string
  groupBy: string
  taxIncluded: boolean
  dateFrom: string
  dateTo: string
  kpi: {
    totalCost?: string | number | null
    grossAmount?: string | number | null
    returnAmount?: string | number | null
    prevTotalCost?: string | number | null
    momPct: string
    yoyTotalCost?: string | number | null
    yoyPct: string
    totalPpv?: string | number | null
    docCount: number
  }
  monthlyTrend: {
    month: string
    grossAmount?: string | number | null
    returnAmount?: string | number | null
    netAmount?: string | number | null
    momPct?: string
  }[]
  breakdown: {
    id: string
    code: string
    name: string
    amount?: string | number | null
    sharePct: string
    cumSharePct: string
    abcClass: string
  }[]
  ppvItems: {
    itemId: string
    itemCode: string
    itemName: string
    spec: string
    unitName: string
    qty: string | number
    currentAvgPrice?: string | number | null
    baselinePrice?: string | number | null
    baselineSource: string
    priceDiff?: string | number | null
    costImpact?: string | number | null
  }[]
}

export const getPriceTrend = (params: {
  itemId: string
  supplierIds?: string
  dateFrom?: string
  dateTo?: string
  granularity?: 'day' | 'week' | 'month'
  taxIncluded?: boolean
  sources?: string
}) => request<PriceTrendResp>({ url: '/pur/analytics/price-trend', method: 'GET', params })

export const getPriceCompare = (params?: {
  itemId?: string
  supplierId?: string
  dateFrom?: string
  dateTo?: string
  taxIncluded?: boolean
}) => request<{ list: PriceCompareRow[]; total: number }>({ url: '/pur/analytics/price-compare', method: 'GET', params })

export const getCostAnalysis = (params?: {
  dateFrom?: string
  dateTo?: string
  basis?: 'receipt_net' | 'order'
  groupBy?: 'supplier' | 'item'
  taxIncluded?: boolean
}) => request<CostAnalysisResp>({ url: '/pur/analytics/cost-analysis', method: 'GET', params })
