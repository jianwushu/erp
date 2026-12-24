import { request } from '@/kernel/http'

export interface SalPriceTrendPoint {
  period: string
  avgPrice?: string | null
  minPrice?: string | null
  maxPrice?: string | null
  totalQty: string
  totalAmount?: string | null
  orderCount: number
}

export interface SalPriceTrendResp {
  itemId: string
  itemCode?: string
  itemName?: string
  taxIncluded: boolean
  granularity: string
  points: SalPriceTrendPoint[]
}

export interface SalPriceCompareRow {
  itemId: string
  itemCode?: string
  itemName?: string
  spec?: string
  customerId: string
  customerCode?: string
  customerName?: string
  orderCount: number
  totalQty: string
  totalAmount?: string | null
  avgPrice?: string | null
  minPrice?: string | null
  maxPrice?: string | null
  lastPrice?: string | null
  lastBillDate?: string
}

export interface SalMarginAnalysisRow {
  keyId: string
  keyCode?: string
  keyName?: string
  docCount: number
  totalQty: string
  revenue?: string | null
  cost?: string | null
  profit?: string | null
  marginRate?: string | null
  sharePct: string
}

export interface SalMarginAnalysisResp {
  basis: string
  groupBy: string
  taxIncluded: boolean
  totalRevenue?: string | null
  totalCost?: string | null
  totalProfit?: string | null
  marginRate?: string | null
  rows: SalMarginAnalysisRow[]
}

export const getSalPriceTrend = (params: Record<string, any>) =>
  request<SalPriceTrendResp>({ url: '/sal/analytics/price-trend', method: 'GET', params })

export const getSalPriceCompare = (params?: Record<string, any>) =>
  request<{ list: SalPriceCompareRow[]; total: number }>({
    url: '/sal/analytics/price-compare',
    method: 'GET',
    params,
  })

export const getSalMarginAnalysis = (params?: Record<string, any>) =>
  request<SalMarginAnalysisResp>({ url: '/sal/analytics/margin-analysis', method: 'GET', params })
