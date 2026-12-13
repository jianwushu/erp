import { request } from '@/kernel/http'
import type { PageResult } from '@/kernel/composables/useTable'

export interface DemandView {
  id: string
  billNo: string
  demandType: string
  sourceType: string
  sourceBillNo: string
  itemId: string
  itemCode?: string
  itemName?: string
  spec?: string
  unitId: string
  unitName?: string
  supplyType?: string
  qty: string
  consumedQty: string
  netQty: string
  requiredDate: string
  planStrategy: string
  planTrackNo: string
  priority: number
  status: string
  remark: string
}

export interface PlanMrpRun {
  id: string
  runNo: string
  runMode: string
  scopeDesc: string
  status: string
  demandCount: number
  orderCount: number
  makeCount: number
  buyCount: number
  durationMs: number
  startedAt: string
  finishedAt?: string
}

export interface SourceDemandRef {
  demandId: string
  demandNo: string
  demandType: string
  sourceBillNo?: string
  qty: string
}

export interface MrpDetailView {
  id: string
  runId: string
  llc: number
  itemId: string
  itemCode?: string
  itemName?: string
  spec?: string
  unitName?: string
  planStrategy: string
  planTrackNo: string
  supplyType: string
  grossQty: string
  availStockQty: string
  expectedInQty: string
  safetyStockQty: string
  netQty: string
  plannedQty: string
  requiredDate: string
  sourceDemands?: SourceDemandRef[]
}

export interface PlanOrderView {
  id: string
  billNo: string
  mrpRunId?: string
  supplyType: string
  itemId: string
  itemCode?: string
  itemName?: string
  spec?: string
  unitId: string
  unitName?: string
  bomId?: string
  qty: string
  planStartDate: string
  planEndDate: string
  planStrategy: string
  planTrackNo: string
  priority: number
  status: string
  targetBillType: string
  targetBillId?: string
  targetBillNo: string
  sourceDemands?: SourceDemandRef[]
  remark: string
}

export interface MrpRunDetailResp {
  run: PlanMrpRun
  details: MrpDetailView[]
  orders: PlanOrderView[]
}

export interface SupplierPriceCandidate {
  supplierId: string
  supplierCode: string
  supplierName: string
  grade: string
  creditScore: string
  priceSource: string
  price?: string
  taxRate: string
  priceWithTax?: string
  amount?: string
  taxAmount?: string
  amountWithTax?: string
  leadTimeDays: number
  isLowest: boolean
  isRecommended: boolean
}

export interface ItemPriceCandidates {
  itemId: string
  itemCode: string
  itemName: string
  spec: string
  unitName: string
  qty: string
  refPurPrice?: string
  refAmount?: string
  refAmountWithTax?: string
  candidates: SupplierPriceCandidate[]
  lowestIdx: number
  recommendIdx: number
}

export interface CostPlanTotals {
  amount?: string
  taxAmount?: string
  amountWithTax?: string
  coveredLines: number
}

export interface CostAnalysisResp {
  totalItems: number
  lowestPlan: CostPlanTotals
  recommendedPlan: CostPlanTotals
  referencePlan: CostPlanTotals
  items: ItemPriceCandidates[]
}

export interface KittingShortageLine {
  childItemId: string
  itemCode: string
  itemName: string
  spec: string
  unitId: string
  unitName: string
  requiredQty: string
  availableQty: string
  expectedInQty: string
  shortageQty: string
  estPurExclTax?: string
  estPurInclTax?: string
  leadTimeDays: number
}

export interface KittingTargetResult {
  label: string
  itemId: string
  itemCode: string
  itemName: string
  planQty: string
  priority: number
  totalMaterialCount: number
  readyMaterialCount: number
  kittingRate: string
  maxBuildableQty: string
  shortages: KittingShortageLine[]
}

export interface KittingCheckResp {
  results: KittingTargetResult[]
  aggregatedShortages: KittingShortageLine[]
  totalShortageExclTax?: string
  totalShortageInclTax?: string
}

export interface QuickPlanFromSalesResp {
  dryRun: boolean
  sourceType: string
  sourceId: string
  sourceBillNo: string
  planTrackNo: string
  mrpRunId?: string
  makePlanCount: number
  buyPlanCount: number
  estPurExclTax?: string
  estPurInclTax?: string
  generatedOrders?: Array<{
    billType: string
    billId: string
    billNo: string
    qty: string
    docStatus: string
  }>
}

// 需求池
export const listDemands = (params: Record<string, any>) =>
  request<PageResult<DemandView>>({ url: '/plan/demands', method: 'GET', params })

export const createDemand = (data: Record<string, any>) =>
  request<DemandView>({ url: '/plan/demands', method: 'POST', data })

export const updateDemand = (id: string, data: Record<string, any>) =>
  request<DemandView>({ url: `/plan/demands/${id}`, method: 'PUT', data })

export const deleteDemand = (id: string) =>
  request({ url: `/plan/demands/${id}`, method: 'DELETE' })

export const syncSalesDemands = (sourceType = '') =>
  request<{ syncedCount: number; consumedCount: number }>({ url: '/plan/demands/sync-sales', method: 'POST', data: { sourceType } })

export const releaseTrackNo = (planTrackNo: string) =>
  request<{ affected: number }>({ url: '/plan/track-release', method: 'POST', data: { planTrackNo } })

// MRP 运算
export const listMrpRuns = (params: Record<string, any>) =>
  request<PageResult<PlanMrpRun>>({ url: '/plan/mrp-runs', method: 'GET', params })

export const getMrpRun = (id: string) =>
  request<MrpRunDetailResp>({ url: `/plan/mrp-runs/${id}`, method: 'GET' })

export const runMrp = (data: Record<string, any>) =>
  request<MrpRunDetailResp>({ url: '/plan/mrp-runs', method: 'POST', data })

// 计划订单
export const listPlanOrders = (params: Record<string, any>) =>
  request<PageResult<PlanOrderView>>({ url: '/plan/orders', method: 'GET', params })

export const updatePlanOrder = (id: string, data: Record<string, any>) =>
  request<PlanOrderView>({ url: `/plan/orders/${id}`, method: 'PUT', data })

export const confirmPlanOrders = (ids: string[]) =>
  request<{ confirmed: number }>({ url: '/plan/orders/confirm', method: 'POST', data: { ids } })

export const cancelPlanOrders = (ids: string[]) =>
  request<{ cancelled: number }>({ url: '/plan/orders/cancel', method: 'POST', data: { ids } })

export const releasePlanOrders = (data: {
  orderIds: string[]
  buyTarget?: 'pr' | 'rfq'
  mergeBuy?: boolean
  supplierOverrides?: Record<string, string>
  autoAuditMo?: boolean
}) => request<any[]>({ url: '/plan/orders/release', method: 'POST', data })

// 采购成本分析与齐套分析
export const analyzePlanCost = (data: { mrpRunId?: string; planOrderIds?: string[] }) =>
  request<CostAnalysisResp>({ url: '/plan/cost-analysis', method: 'POST', data })

export const checkKitting = (data: {
  includeExpectedIn: boolean
  targets: Array<{ label?: string; itemId: string; planQty: string; priority: number }>
}) => request<KittingCheckResp>({ url: '/plan/kitting-check', method: 'POST', data })

export const kittingToPur = (data: {
  target: 'pr' | 'rfq'
  lines: Array<{ itemId: string; unitId: string; qty: string }>
  remark?: string
}) => request<{ billId: string; billNo: string; docStatus: string }>({ url: '/plan/kitting-to-pur', method: 'POST', data })

export const quickPlanFromSales = (data: {
  sourceType: string
  sourceId: string
  planStrategy?: string
  dryRun: boolean
  autoCreateShortPr?: boolean
  autoAuditMo?: boolean
}) => request<QuickPlanFromSalesResp>({ url: '/plan/quick-from-sales', method: 'POST', data })

// 辅助下拉：物料列表
export const searchItems = (keyword = '') =>
  request<PageResult<{ id: string; itemCode: string; itemName: string; spec: string; baseUnitId: string; baseUnitName: string }>>({
    url: '/mdm/items',
    method: 'GET',
    params: { keyword, page: 1, pageSize: 100 },
  })
