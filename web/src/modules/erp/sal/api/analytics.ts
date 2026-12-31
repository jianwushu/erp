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

export interface SalCustomerOrderRow {
  id: string
  docType: 'order' | 'return'
  billNo: string
  billDate: string
  docStatus: string
  status: string
  statusLabel?: string
  statusTag?: string
  execStatus?: string
  closed?: boolean
  returnType?: string
  sourceBillNo?: string
  currencyCode: string
  exchangeRate: string
  totalQty: string
  signedQty: string
  totalAmount?: string | null
  totalAmountWithTax?: string | null
  baseAmount?: string | null
  baseAmountWithTax?: string | null
  signedBaseAmount?: string | null
  warehouseName?: string
  ownerName?: string
  remark?: string
  createdAt: string
}

export interface SalCustomerOrdersResp {
  customerId: string
  customerCode?: string
  customerName?: string
  taxIncluded: boolean
  orderCount: number
  returnCount: number
  orderQty: string
  returnQty: string
  netQty: string
  orderAmount?: string | null
  returnAmount?: string | null
  netAmount?: string | null
  rows: SalCustomerOrderRow[]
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

export const getSalCustomerOrders = (params: Record<string, any>) =>
  request<SalCustomerOrdersResp>({ url: '/sal/analytics/customer-orders', method: 'GET', params })
