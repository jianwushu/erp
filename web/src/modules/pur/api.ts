import { request } from '@/kernel/http'
import type { PageResult } from '@/kernel/composables/useTable'

// ==================== 选项与枚举常量 ====================

export type TagType = 'primary' | 'success' | 'warning' | 'danger' | 'info'

export interface OptionMeta {
  value: string
  label: string
  tagType?: TagType
}

export const DOC_STATUS_OPTIONS: readonly OptionMeta[] = [
  { value: 'draft', label: '草稿', tagType: 'info' },
  { value: 'pending', label: '审批中', tagType: 'warning' },
  { value: 'approved', label: '已审核', tagType: 'success' },
  { value: 'rejected', label: '已驳回', tagType: 'danger' },
  { value: 'voided', label: '已作废', tagType: 'info' },
]

export const EXEC_STATUS_OPTIONS: readonly OptionMeta[] = [
  { value: 'none', label: '未执行', tagType: 'info' },
  { value: 'partial', label: '部分执行', tagType: 'warning' },
  { value: 'done', label: '执行完毕', tagType: 'success' },
]

export const SOURCE_CHANNEL_OPTIONS: readonly OptionMeta[] = [
  { value: 'manual', label: '人工录入', tagType: 'info' },
  { value: 'push', label: '上游下推', tagType: 'primary' },
  { value: 'import', label: 'Excel 导入', tagType: 'warning' },
  { value: 'mcp', label: 'AI/MCP', tagType: 'success' },
  { value: 'system', label: '系统自动', tagType: 'primary' },
]

export const RFQ_STATUS_OPTIONS: readonly OptionMeta[] = [
  { value: 'draft', label: '草稿', tagType: 'info' },
  { value: 'sent', label: '询价中', tagType: 'primary' },
  { value: 'quoted', label: '已收报价', tagType: 'warning' },
  { value: 'compared', label: '已比价', tagType: 'success' },
  { value: 'awarded', label: '已定标', tagType: 'success' },
  { value: 'closed', label: '已截止', tagType: 'info' },
]

export const QUOTE_STATUS_OPTIONS: readonly OptionMeta[] = [
  { value: 'draft', label: '草稿', tagType: 'info' },
  { value: 'confirmed', label: '已确认', tagType: 'success' },
  { value: 'expired', label: '已失效', tagType: 'warning' },
  { value: 'voided', label: '已作废', tagType: 'info' },
]

export const PRICE_SOURCE_OPTIONS: readonly OptionMeta[] = [
  { value: 'price_list', label: '有效价目表', tagType: 'success' },
  { value: 'quote', label: '有效报价', tagType: 'primary' },
  { value: 'last_po', label: '历史订单价', tagType: 'warning' },
  { value: 'ref_price', label: '物料参考价', tagType: 'info' },
  { value: 'manual', label: '手工录入', tagType: 'info' },
]

export function metaOf(options: readonly OptionMeta[], value?: string): OptionMeta {
  if (!value) return { value: '', label: '-', tagType: 'info' }
  return options.find((o) => o.value === value) || { value, label: value, tagType: 'info' }
}

export function gradeTagType(grade?: string): TagType {
  switch ((grade || '').toUpperCase()) {
    case 'A':
      return 'success'
    case 'B':
      return 'primary'
    case 'C':
      return 'warning'
    case 'D':
      return 'danger'
    default:
      return 'info'
  }
}

export function formatQty(val?: string | number | null): string {
  if (val === null || val === undefined || val === '') return '0'
  const n = Number(val)
  if (Number.isNaN(n)) return String(val)
  return Number.isInteger(n) ? String(n) : n.toFixed(4).replace(/\.?0+$/, '')
}

export function formatPrice(val?: string | number | null): string {
  if (val === null || val === undefined || val === '') return '-'
  const n = Number(val)
  if (Number.isNaN(n)) return String(val)
  if (n === 0) return '0.00'
  const s = n.toFixed(6).replace(/0+$/, '')
  const parts = s.split('.')
  if (!parts[1] || parts[1].length < 2) {
    return n.toFixed(2)
  }
  return s
}

export function formatMoney(val?: string | number | null): string {
  if (val === null || val === undefined || val === '') return '-'
  const n = Number(val)
  if (Number.isNaN(n)) return String(val)
  return n.toLocaleString('zh-CN', { minimumFractionDigits: 2, maximumFractionDigits: 2 })
}

export function formatDate(val?: string | null): string {
  if (!val) return '-'
  return val.slice(0, 10)
}

export function formatDateTime(val?: string | null): string {
  if (!val) return '-'
  return val.replace('T', ' ').slice(0, 19)
}

export function toNumber(val?: string | number | null): number {
  if (val === null || val === undefined || val === '') return 0
  const n = Number(val)
  return Number.isNaN(n) ? 0 : n
}

export function todayStr(): string {
  return new Date().toISOString().slice(0, 10)
}

export function addDaysStr(days: number): string {
  const d = new Date()
  d.setDate(d.getDate() + days)
  return d.toISOString().slice(0, 10)
}

// ==================== 1. 采购价目表 ====================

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
  remark?: string
}

export interface PurPriceList {
  id: string
  billNo: string
  supplierId: string
  supplierCode?: string
  supplierName?: string
  currencyCode: string
  taxIncluded: boolean
  effectiveFrom: string
  effectiveTo?: string | null
  docStatus: string
  itemCount?: number
  remark?: string
  items?: PurPriceListItem[]
  lines?: PurPriceListItem[]
  createdAt?: string
  approvedAt?: string | null
  auditedAt?: string | null
}

// ==================== 2. 采购申请单 ====================

export interface PurRequisitionItem {
  id?: string
  requisitionId?: string
  lineNo?: number
  itemId: string
  itemCode?: string
  itemName?: string
  spec?: string
  unitId?: string
  unitName?: string
  qty: string | number
  executedQty?: string | number
  linkedQty?: string | number
  requiredDate?: string | null
  suggestedSupplierId?: string | null
  suggestSupplierId?: string | null
  suggestSupplierName?: string
  estPrice?: string | number | null
  taxRate: string | number
  estPriceWithTax?: string | number | null
  estAmount?: string | number | null
  estTaxAmount?: string | number | null
  estAmountWithTax?: string | number | null
  closed?: boolean
  remark?: string
}

export interface PurRequisition {
  id: string
  billNo: string
  billDate?: string
  bizDate?: string
  requiredDate?: string | null
  deptId?: string | null
  deptName?: string
  applicantId?: string | null
  applicantName?: string
  sourceChannel?: string
  docStatus: string
  execStatus: string
  closed: boolean
  closeReason?: string
  closedAt?: string | null
  totalQty?: string | number
  estAmount?: string | number | null
  estTaxAmount?: string | number | null
  estAmountWithTax?: string | number | null
  itemCount?: number
  remark?: string
  items?: PurRequisitionItem[]
  lines?: PurRequisitionItem[]
  createdAt?: string
  approvedAt?: string | null
  auditedAt?: string | null
}

// ==================== 3. 候选供应商价格聚合 ====================

export interface PriceCandidateLineReq {
  itemId: string
  qty: string | number
  billDate?: string
}

export interface PriceCandidatesReq {
  lines: PriceCandidateLineReq[]
}

export interface SupplierPriceCandidate {
  supplierId: string
  supplierCode: string
  supplierName: string
  grade: string
  creditScore: string | number
  priceSource: string
  sourceBillNo?: string
  price?: string | number | null
  taxRate: string | number
  priceWithTax?: string | number | null
  amount?: string | number | null
  taxAmount?: string | number | null
  amountWithTax?: string | number | null
  leadTimeDays: number
  currencyCode: string
  quoteDate?: string
  compositeScore: string | number
  isLowest: boolean
  isRecommended: boolean
}

export interface ItemPriceCandidates {
  itemId: string
  itemCode: string
  itemName: string
  spec: string
  unitName: string
  qty: string | number
  refPurPrice?: string | number | null
  refAmount?: string | number | null
  refAmountWithTax?: string | number | null
  candidates: SupplierPriceCandidate[]
  lowestIdx: number
  recommendIdx: number
}

export interface CostPlanTotals {
  amount?: string | number | null
  taxAmount?: string | number | null
  amountWithTax?: string | number | null
  coveredLines: number
}

export interface PriceCandidatesResp {
  items: ItemPriceCandidates[]
  lowestPlan: CostPlanTotals
  recommendedPlan: CostPlanTotals
  referenceAvgPlan: CostPlanTotals
}

// ==================== 4. 询价单 ====================

export interface PurRfqItem {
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
  srcLineId?: string | null
  remark?: string
}

export interface PurRfqSupplier {
  id?: string
  rfqId?: string
  supplierId: string
  supplierCode?: string
  supplierName?: string
  grade?: string
  creditScore?: string | number
  sentAt?: string | null
  quoted?: boolean
  quoteId?: string | null
  quoteBillNo?: string
  remark?: string
}

export interface PurRfq {
  id: string
  billNo: string
  title: string
  billDate?: string
  bizDate?: string
  deadline?: string | null
  deadlineDate?: string | null
  rfqStatus?: string
  status?: string
  sourceChannel?: string
  sourcePrId?: string | null
  srcBillId?: string | null
  srcBillNo?: string
  itemCount?: number
  supplierCount?: number
  quotedCount?: number
  confirmedQuoteCount?: number
  remark?: string
  items?: PurRfqItem[]
  lines?: PurRfqItem[]
  suppliers?: PurRfqSupplier[]
  supplierIds?: string[]
  createdAt?: string
  sentAt?: string | null
  closedAt?: string | null
}

// ==================== 5. 供应商报价单 ====================

export interface PurQuoteItem {
  id?: string
  quoteId?: string
  rfqItemId?: string | null
  lineNo?: number
  itemId: string
  itemCode?: string
  itemName?: string
  spec?: string
  unitId?: string
  unitName?: string
  rfqQty?: string | number
  qty: string | number
  price?: string | number | null
  taxRate: string | number
  priceWithTax?: string | number | null
  amount?: string | number | null
  taxAmount?: string | number | null
  amountWithTax?: string | number | null
  leadTimeDays: number
  remark?: string
}

export interface PurQuote {
  id: string
  billNo: string
  rfqId?: string | null
  rfqBillNo?: string
  rfqTitle?: string
  supplierId: string
  supplierCode?: string
  supplierName?: string
  supplierGrade?: string
  billDate?: string
  quoteDate?: string
  validFrom?: string | null
  validTo?: string | null
  validUntil?: string | null
  currencyCode: string
  exchangeRate?: string | number
  taxIncluded: boolean
  paymentTermId?: string | null
  paymentTermName?: string
  leadTimeDays?: number
  quoteStatus?: string
  status?: string
  totalAmount?: string | number | null
  totalTaxAmount?: string | number | null
  totalAmountWithTax?: string | number | null
  amount?: string | number | null
  taxAmount?: string | number | null
  amountWithTax?: string | number | null
  itemCount?: number
  remark?: string
  items?: PurQuoteItem[]
  lines?: PurQuoteItem[]
  createdAt?: string
  confirmedAt?: string | null
}

// ==================== 6. 比价定标与矩阵 ====================

export interface CompareMatrixSupplier {
  supplierId: string
  supplierCode: string
  supplierName: string
  grade: string
  creditScore?: string | number
  quoteId: string
  quoteBillNo: string
  quoteDate?: string
  validUntil?: string | null
  paymentTermName?: string
  currencyCode?: string
  leadTimeDays?: number
  totalAmount?: string | number | null
  totalAmountWithTax?: string | number | null
  avgCompositeScore?: string | number
}

export interface CompareMatrixCell {
  supplierId: string
  quoteId: string
  quoteItemId: string
  quoted?: boolean
  present?: boolean
  quoteQty?: string | number
  price?: string | number | null
  taxRate: string | number
  priceWithTax?: string | number | null
  amount?: string | number | null
  taxAmount?: string | number | null
  amountWithTax?: string | number | null
  leadTimeDays: number
  priceScore?: string | number
  leadTimeScore?: string | number
  creditScore?: string | number
  compositeScore?: string | number
  isLowestPrice: boolean
  isLowestPriceWithTax?: boolean
  isShortestLeadTime?: boolean
  isShortestLead?: boolean
  isRecommended: boolean
  remark?: string
}

export interface CompareMatrixRow {
  rfqItemId: string
  lineNo?: number
  itemId: string
  itemCode: string
  itemName: string
  spec: string
  unitId?: string
  unitName: string
  requiredQty: string | number
  refPurPrice?: string | number | null
  lastPurPrice?: string | number | null
  histAvgPrice?: string | number | null
  lowestPrice?: string | number | null
  lowestSupplierId?: string
  cells: Record<string, CompareMatrixCell> | CompareMatrixCell[]
}

export interface CompareMatrixResp {
  rfqId: string
  rfqBillNo: string
  rfqTitle?: string
  minQuotes?: number
  amountThreshold?: string | number
  suppliers: CompareMatrixSupplier[]
  rows: CompareMatrixRow[]
}

export interface PurCompareItem {
  id?: string
  compareId?: string
  rfqItemId?: string | null
  quoteId?: string | null
  quoteItemId?: string | null
  itemId: string
  itemCode?: string
  itemName?: string
  spec?: string
  unitId?: string
  unitName?: string
  awardSupplierId?: string
  supplierId: string
  supplierCode?: string
  supplierName?: string
  supplierGrade?: string
  demandQty?: string | number
  requiredQty?: string | number
  awardQty: string | number
  price?: string | number | null
  taxRate: string | number
  priceWithTax?: string | number | null
  amount?: string | number | null
  taxAmount?: string | number | null
  amountWithTax?: string | number | null
  leadTimeDays?: number
  isLowest?: boolean
  isLowestPrice?: boolean
  nonLowestReason?: string
  remark?: string
}

export interface PurCompare {
  id: string
  billNo: string
  rfqId: string
  rfqBillNo?: string
  rfqTitle?: string
  billDate?: string
  bizDate?: string
  docStatus: string
  execStatus?: string
  hasNonLowest: boolean
  overrideReason?: string
  nonLowestReason?: string
  syncToPriceList?: boolean
  syncPriceList?: boolean
  totalAmount?: string | number | null
  totalTaxAmount?: string | number | null
  totalAmountWithTax?: string | number | null
  amount?: string | number | null
  taxAmount?: string | number | null
  amountWithTax?: string | number | null
  awardedSuppliers?: string[]
  itemCount?: number
  remark?: string
  items?: PurCompareItem[]
  lines?: PurCompareItem[]
  createdAt?: string
  approvedAt?: string | null
  auditedAt?: string | null
  /** 已下推生成的采购订单数量（未作废），0 表示尚未下推 */
  pushedOrderCount?: number
  /** 已下推生成的采购订单号列表 */
  pushedOrderBillNos?: string[]
}

// ==================== API 接口函数 ====================

// 1. 采购价目表
export const listPriceLists = (params?: {
  supplierId?: string
  billNo?: string
  docStatus?: string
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

export const auditPriceList = (id: string) =>
  request<void>({ url: `/pur/price-lists/${id}/audit`, method: 'POST' })

export const unauditPriceList = (id: string) =>
  request<void>({ url: `/pur/price-lists/${id}/unaudit`, method: 'POST' })

// 2. 采购申请单
export const listRequisitions = (params?: {
  billNo?: string
  docStatus?: string
  execStatus?: string
  closed?: boolean | ''
  page?: number
  pageSize?: number
}) => request<PageResult<PurRequisition>>({ url: '/pur/requisitions', method: 'GET', params })

export const getRequisition = (id: string) =>
  request<PurRequisition>({ url: `/pur/requisitions/${id}`, method: 'GET' })

export const createRequisition = (data: Record<string, any>) =>
  request<PurRequisition>({ url: '/pur/requisitions', method: 'POST', data })

export const updateRequisition = (id: string, data: Record<string, any>) =>
  request<PurRequisition>({ url: `/pur/requisitions/${id}`, method: 'PUT', data })

export const deleteRequisition = (id: string) =>
  request<void>({ url: `/pur/requisitions/${id}`, method: 'DELETE' })

export const auditRequisition = (id: string) =>
  request<void>({ url: `/pur/requisitions/${id}/audit`, method: 'POST' })

export const unauditRequisition = (id: string) =>
  request<void>({ url: `/pur/requisitions/${id}/unaudit`, method: 'POST' })

export const closeRequisition = (id: string, data?: { reason?: string }) =>
  request<void>({ url: `/pur/requisitions/${id}/close`, method: 'POST', data })

export const pushRequisitionToRfq = (
  id: string,
  data: {
    title?: string
    deadline?: string | null
    deadlineDate?: string | null
    supplierIds?: string[]
    remark?: string
  },
) => request<PurRfq>({ url: `/pur/requisitions/${id}/push-rfq`, method: 'POST', data })

// 3. 候选供应商价格聚合
export const queryPriceCandidates = (data: PriceCandidatesReq) =>
  request<PriceCandidatesResp>({ url: '/pur/price-candidates', method: 'POST', data })

// 4. 询价单
export const listRfqs = (params?: {
  billNo?: string
  keyword?: string
  status?: string
  page?: number
  pageSize?: number
}) => request<PageResult<PurRfq>>({ url: '/pur/rfqs', method: 'GET', params })

export const getRfq = (id: string) =>
  request<PurRfq>({ url: `/pur/rfqs/${id}`, method: 'GET' })

export const createRfq = (data: Record<string, any>) =>
  request<PurRfq>({ url: '/pur/rfqs', method: 'POST', data })

export const updateRfq = (id: string, data: Record<string, any>) =>
  request<PurRfq>({ url: `/pur/rfqs/${id}`, method: 'PUT', data })

export const deleteRfq = (id: string) =>
  request<void>({ url: `/pur/rfqs/${id}`, method: 'DELETE' })

export const sendRfq = (id: string) =>
  request<void>({ url: `/pur/rfqs/${id}/send`, method: 'POST' })

export const closeRfq = (id: string) =>
  request<void>({ url: `/pur/rfqs/${id}/close`, method: 'POST' })

// 5. 供应商报价单
export const listQuotes = (params?: {
  rfqId?: string
  supplierId?: string
  billNo?: string
  status?: string
  page?: number
  pageSize?: number
}) => request<PageResult<PurQuote>>({ url: '/pur/quotes', method: 'GET', params })

export const getQuote = (id: string) =>
  request<PurQuote>({ url: `/pur/quotes/${id}`, method: 'GET' })

export const createQuote = (data: Record<string, any>) =>
  request<PurQuote>({ url: '/pur/quotes', method: 'POST', data })

export const updateQuote = (id: string, data: Record<string, any>) =>
  request<PurQuote>({ url: `/pur/quotes/${id}`, method: 'PUT', data })

export const deleteQuote = (id: string) =>
  request<void>({ url: `/pur/quotes/${id}`, method: 'DELETE' })

export const confirmQuote = (id: string) =>
  request<void>({ url: `/pur/quotes/${id}/confirm`, method: 'POST' })

// 6. 比价定标与矩阵
export const getCompareMatrix = (rfqId: string) =>
  request<CompareMatrixResp>({
    url: '/pur/compares/matrix',
    method: 'GET',
    params: { rfqId },
  })

export const listCompares = (params?: {
  rfqId?: string
  billNo?: string
  docStatus?: string
  page?: number
  pageSize?: number
}) => request<PageResult<PurCompare>>({ url: '/pur/compares', method: 'GET', params })

export const getCompare = (id: string) =>
  request<PurCompare>({ url: `/pur/compares/${id}`, method: 'GET' })

export const createCompare = (data: Record<string, any>) =>
  request<PurCompare>({ url: '/pur/compares', method: 'POST', data })

export const updateCompare = (id: string, data: Record<string, any>) =>
  request<PurCompare>({ url: `/pur/compares/${id}`, method: 'PUT', data })

export const deleteCompare = (id: string) =>
  request<void>({ url: `/pur/compares/${id}`, method: 'DELETE' })

export const auditCompare = (id: string) =>
  request<void>({ url: `/pur/compares/${id}/audit`, method: 'POST' })

export const unauditCompare = (id: string) =>
  request<void>({ url: `/pur/compares/${id}/unaudit`, method: 'POST' })

export const pushCompareToOrders = (id: string) =>
  request<PurOrder[]>({ url: `/pur/compares/${id}/push-po`, method: 'POST' })

export const pushRequisitionToOrder = (id: string, data: Record<string, any>) =>
  request<PurOrder>({ url: `/pur/requisitions/${id}/push-po`, method: 'POST', data })

// ==================== 7. 采购任务动态预览 ====================

export interface PurPreviewLineReq {
  itemId: string
  unitId?: string
  qty: string | number
  price?: string | number
  taxRate?: string | number
  priceWithTax?: string | number
  discountRate?: string | number
  priceSource?: string
  warehouseId?: string
}

export interface PurPreviewReq {
  supplierId?: string
  warehouseId?: string
  billDate?: string
  currencyCode?: string
  exchangeRate?: string | number
  taxIncluded: boolean
  extraFee?: string | number
  hasCompare?: boolean
  lines: PurPreviewLineReq[]
}

export interface PurPreviewAlert {
  level: 'info' | 'warning' | 'error'
  message: string
}

export interface PurPaymentScheduleItem {
  stage: string
  dueDate: string
  ratio: string | number
  amount?: string | null
}

export interface PurPreviewLineResp {
  lineNo: number
  itemId: string
  itemCode?: string
  itemName?: string
  spec?: string
  unitName?: string
  qty: string
  baseQty: string
  price?: string | null
  taxRate: string
  priceWithTax?: string | null
  amount?: string | null
  taxAmount?: string | null
  amountWithTax?: string | null
  baseAmount?: string | null
  baseAmountWithTax?: string | null
  priceSource: string
  avgPrice90d?: string | null
  lowestQuotePrice?: string | null
  priceDiffPct?: string | null
  currentAvailable: string
  inTransitQty: string
  projectedStock: string
  maxStock: string
  overStock: boolean
}

export interface PurPreviewResp {
  totalAmount?: string | null
  totalTax?: string | null
  totalWithTax?: string | null
  extraFee?: string | null
  savingVsAvg?: string | null
  gapVsLowest?: string | null
  lines: PurPreviewLineResp[]
  paymentSchedule?: PurPaymentScheduleItem[]
  alerts?: PurPreviewAlert[]
}

export const previewPurchaseTask = (data: PurPreviewReq) =>
  request<PurPreviewResp>({ url: '/pur/preview', method: 'POST', data })

// ==================== 8. 采购订单 ====================

export interface PurOrderItem {
  id?: string
  orderId?: string
  lineNo?: number
  itemId: string
  itemCode?: string
  itemName?: string
  spec?: string
  unitId?: string
  unitName?: string
  qty: string | number
  baseQty?: string | number
  linkedQty?: string | number
  executedQty?: string | number
  returnedQty?: string | number
  price?: string | number | null
  taxRate: string | number
  priceWithTax?: string | number | null
  discountRate?: string | number
  amount?: string | number | null
  taxAmount?: string | number | null
  amountWithTax?: string | number | null
  baseAmount?: string | number | null
  baseAmountWithTax?: string | number | null
  priceSource?: string
  expectedDate?: string | null
  warehouseId?: string | null
  closed?: boolean
  remark?: string
}

export interface PurOrder {
  id: string
  billNo: string
  billDate: string
  supplierId: string
  supplierCode?: string
  supplierName?: string
  warehouseId?: string | null
  warehouseName?: string
  currencyCode: string
  exchangeRate: string | number
  taxIncluded: boolean
  expectedDate?: string | null
  sourceCompareId?: string | null
  sourcePrId?: string | null
  hasCompare: boolean
  sourceChannel: string
  docStatus: string
  execStatus: string
  closed: boolean
  closeReason?: string
  totalQty: string | number
  totalAmount?: string | number | null
  totalTaxAmount?: string | number | null
  totalAmountWithTax?: string | number | null
  baseAmount?: string | number | null
  baseAmountWithTax?: string | number | null
  extraFee?: string | number | null
  estAmountWithTax?: string | number | null
  estSaving?: string | number | null
  actualReceiptAmount?: string | number | null
  actualReceiptAmountWithTax?: string | number | null
  actualReturnAmount?: string | number | null
  actualReturnAmountWithTax?: string | number | null
  actualNetSpendWithTax?: string | number | null
  remark?: string
  items?: PurOrderItem[]
  createdAt?: string
  approvedAt?: string | null
}

export const listOrders = (params?: {
  billNo?: string
  supplierId?: string
  docStatus?: string
  execStatus?: string
  closed?: boolean | ''
  page?: number
  pageSize?: number
}) => request<PageResult<PurOrder>>({ url: '/pur/orders', method: 'GET', params })

export const getOrder = (id: string) =>
  request<PurOrder>({ url: `/pur/orders/${id}`, method: 'GET' })

export const createOrder = (data: Record<string, any>) =>
  request<PurOrder>({ url: '/pur/orders', method: 'POST', data })

export const updateOrder = (id: string, data: Record<string, any>) =>
  request<PurOrder>({ url: `/pur/orders/${id}`, method: 'PUT', data })

export const deleteOrder = (id: string) =>
  request<void>({ url: `/pur/orders/${id}`, method: 'DELETE' })

export const auditOrder = (id: string) =>
  request<PurOrder>({ url: `/pur/orders/${id}/audit`, method: 'POST' })

export const unauditOrder = (id: string) =>
  request<PurOrder>({ url: `/pur/orders/${id}/unaudit`, method: 'POST' })

export const closeOrder = (id: string, data?: { reason?: string }) =>
  request<PurOrder>({ url: `/pur/orders/${id}/close`, method: 'POST', data })

export const reopenOrder = (id: string) =>
  request<PurOrder>({ url: `/pur/orders/${id}/reopen`, method: 'POST' })

export const pushOrderToReceipt = (id: string, data: Record<string, any>) =>
  request<PurReceipt>({ url: `/pur/orders/${id}/push-receipt`, method: 'POST', data })

// ==================== 9. 采购入库单 ====================

export interface PurReceiptItem {
  id?: string
  receiptId?: string
  lineNo?: number
  poId?: string | null
  poItemId?: string | null
  itemId: string
  itemCode?: string
  itemName?: string
  spec?: string
  unitId?: string
  unitName?: string
  qty: string | number
  baseQty?: string | number
  linkedQty?: string | number
  returnedQty?: string | number
  warehouseId?: string
  locationId?: string
  batchNo?: string
  prodDate?: string | null
  expiryDate?: string | null
  serialNos?: string[]
  price?: string | number | null
  taxRate: string | number
  priceWithTax?: string | number | null
  amount?: string | number | null
  taxAmount?: string | number | null
  amountWithTax?: string | number | null
  baseAmount?: string | number | null
  baseAmountWithTax?: string | number | null
  invUnitCost?: string | number | null
  invAmount?: string | number | null
  onTime?: boolean | null
  remark?: string
}

export interface PurReceipt {
  id: string
  billNo: string
  billDate: string
  supplierId: string
  supplierCode?: string
  supplierName?: string
  warehouseId: string
  warehouseName?: string
  orderId?: string | null
  currencyCode: string
  exchangeRate: string | number
  taxIncluded: boolean
  sourceChannel: string
  docStatus: string
  execStatus: string
  postSeq: number
  totalQty: string | number
  totalAmount?: string | number | null
  totalTaxAmount?: string | number | null
  totalAmountWithTax?: string | number | null
  baseAmount?: string | number | null
  baseAmountWithTax?: string | number | null
  onTimeDelivery?: boolean | null
  remark?: string
  items?: PurReceiptItem[]
  createdAt?: string
  approvedAt?: string | null
}

export const listReceipts = (params?: {
  billNo?: string
  supplierId?: string
  warehouseId?: string
  orderId?: string
  docStatus?: string
  page?: number
  pageSize?: number
}) => request<PageResult<PurReceipt>>({ url: '/pur/receipts', method: 'GET', params })

export const getReceipt = (id: string) =>
  request<PurReceipt>({ url: `/pur/receipts/${id}`, method: 'GET' })

export const createReceipt = (data: Record<string, any>) =>
  request<PurReceipt>({ url: '/pur/receipts', method: 'POST', data })

export const updateReceipt = (id: string, data: Record<string, any>) =>
  request<PurReceipt>({ url: `/pur/receipts/${id}`, method: 'PUT', data })

export const deleteReceipt = (id: string) =>
  request<void>({ url: `/pur/receipts/${id}`, method: 'DELETE' })

export const auditReceipt = (id: string) =>
  request<PurReceipt>({ url: `/pur/receipts/${id}/audit`, method: 'POST' })

export const unauditReceipt = (id: string) =>
  request<PurReceipt>({ url: `/pur/receipts/${id}/unaudit`, method: 'POST' })

export const pushReceiptToReturn = (id: string, data: Record<string, any>) =>
  request<PurReturn>({ url: `/pur/receipts/${id}/push-return`, method: 'POST', data })

// ==================== 10. 采购退料单 ====================

export interface PurReturnItem {
  id?: string
  returnId?: string
  lineNo?: number
  receiptId?: string | null
  receiptItemId?: string | null
  poId?: string | null
  poItemId?: string | null
  itemId: string
  itemCode?: string
  itemName?: string
  spec?: string
  unitId?: string
  unitName?: string
  qty: string | number
  baseQty?: string | number
  warehouseId?: string
  locationId?: string
  batchNo?: string
  serialNos?: string[]
  price?: string | number | null
  taxRate: string | number
  priceWithTax?: string | number | null
  amount?: string | number | null
  taxAmount?: string | number | null
  amountWithTax?: string | number | null
  baseAmount?: string | number | null
  baseAmountWithTax?: string | number | null
  invUnitCost?: string | number | null
  invAmount?: string | number | null
  remark?: string
}

export interface PurReturn {
  id: string
  billNo: string
  billDate: string
  supplierId: string
  supplierCode?: string
  supplierName?: string
  warehouseId: string
  warehouseName?: string
  receiptId?: string | null
  orderId?: string | null
  currencyCode: string
  exchangeRate: string | number
  taxIncluded: boolean
  returnReason?: string
  isQualityIssue: boolean
  sourceChannel: string
  docStatus: string
  postSeq: number
  totalQty: string | number
  totalAmount?: string | number | null
  totalTaxAmount?: string | number | null
  totalAmountWithTax?: string | number | null
  baseAmount?: string | number | null
  baseAmountWithTax?: string | number | null
  remark?: string
  items?: PurReturnItem[]
  createdAt?: string
  approvedAt?: string | null
}

export const listReturns = (params?: {
  billNo?: string
  supplierId?: string
  warehouseId?: string
  receiptId?: string
  docStatus?: string
  page?: number
  pageSize?: number
}) => request<PageResult<PurReturn>>({ url: '/pur/returns', method: 'GET', params })

export const getReturn = (id: string) =>
  request<PurReturn>({ url: `/pur/returns/${id}`, method: 'GET' })

export const createReturn = (data: Record<string, any>) =>
  request<PurReturn>({ url: '/pur/returns', method: 'POST', data })

export const updateReturn = (id: string, data: Record<string, any>) =>
  request<PurReturn>({ url: `/pur/returns/${id}`, method: 'PUT', data })

export const deleteReturn = (id: string) =>
  request<void>({ url: `/pur/returns/${id}`, method: 'DELETE' })

export const auditReturn = (id: string) =>
  request<PurReturn>({ url: `/pur/returns/${id}/audit`, method: 'POST' })

export const unauditReturn = (id: string) =>
  request<PurReturn>({ url: `/pur/returns/${id}/unaudit`, method: 'POST' })

// ==================== 11. WP-18 供应商 360（历史报价/信誉度/考评/异常） ====================

export interface SupplierPriceHistoryItem {
  date: string
  sourceType: 'pur_quote' | 'pur_price_list' | 'pur_order' | string
  billId: string
  billNo: string
  supplierId: string
  supplierCode?: string
  supplierName?: string
  itemId: string
  itemCode: string
  itemName: string
  spec: string
  qty: string
  unitName: string
  currencyCode: string
  price?: string | null
  taxRate?: string | null
  priceWithTax?: string | null
  leadTimeDays: number
  paymentTerm?: string
  isWinner: boolean
  changePct?: string | null
}

export interface PriceHistoryStats {
  minPrice?: string | null
  maxPrice?: string | null
  avg90dPrice?: string | null
  minPriceWithTax?: string | null
  maxPriceWithTax?: string | null
  avg90dWithTax?: string | null
  recordCount: number
}

export interface SupplierPriceHistoryResp {
  items: SupplierPriceHistoryItem[]
  stats: PriceHistoryStats
}

export interface SupplierScoreSnapshot {
  id: string
  supplierId: string
  periodMonth: string
  onTimeRate: string
  onTimeScore: string
  qualityRate: string
  qualityScore: string
  priceWinRate: string
  priceScore: string
  evalScore: string
  evalRawAvg: string
  incidentDeduct: string
  totalScore: string
  grade: string
  receiptLines: number
  onTimeLines: number
  receiptQty: string
  qualityReturnQty: string
  quoteCount: number
  winCount: number
  evalCount: number
  incidentCount: number
  calculatedAt: string
}

export interface SupplierScoreResp {
  latest: SupplierScoreSnapshot | null
  history: SupplierScoreSnapshot[]
}

export interface Supplier360Summary {
  supplierId: string
  score: SupplierScoreSnapshot | null
  orderCount: number
  openOrderCount: number
  totalOrderAmount?: string | null
  receiptCount: number
  totalReceiptAmount?: string | null
  returnCount: number
  totalReturnAmount?: string | null
  activePriceListCount: number
  recentEvalCount: number
  openIncidentCount: number
}

export interface SupplierEvalRecord {
  id: string
  billNo: string
  billDate: string
  supplierId: string
  supplierCode?: string
  supplierName?: string
  evalMode: 'order' | 'periodic' | string
  evalPeriod?: string
  sourceBillType?: string
  sourceBillNo?: string
  starRating: number
  responseScore: string
  cooperationScore: string
  serviceScore: string
  paymentTermScore: string
  totalScore: string
  tags?: string
  comment?: string
  docStatus: string
  approvedAt?: string | null
}

export interface SupplierIncidentRecord {
  id: string
  supplierId: string
  incidentDate: string
  incidentType: 'delay' | 'quality' | 'breach' | 'other' | string
  severity: 'low' | 'medium' | 'high' | 'critical' | string
  title: string
  description?: string
  deductScore: string
  sourceBillType?: string
  sourceBillNo?: string
  attachmentIds?: string
  status: 'open' | 'resolved' | 'closed' | string
  resolutionNote?: string
}

export const getSupplierPriceHistory = (
  supplierId: string,
  params?: { itemId?: string; from?: string; to?: string },
) =>
  request<SupplierPriceHistoryResp>({
    url: `/pur/suppliers/${supplierId}/price-history`,
    method: 'GET',
    params,
  })

export const getItemSupplierPriceHistory = (itemId: string, params?: { months?: number }) =>
  request<SupplierPriceHistoryResp>({
    url: `/pur/items/${itemId}/price-history`,
    method: 'GET',
    params,
  })

export const getSupplierScore = (supplierId: string) =>
  request<SupplierScoreResp>({ url: `/pur/suppliers/${supplierId}/score`, method: 'GET' })

export const recalcSupplierScore = (supplierId: string, periodMonth?: string) =>
  request<SupplierScoreSnapshot>({
    url: `/pur/suppliers/${supplierId}/score/recalc`,
    method: 'POST',
    params: periodMonth ? { periodMonth } : undefined,
  })

export const getSupplier360 = (supplierId: string) =>
  request<Supplier360Summary>({ url: `/pur/suppliers/${supplierId}/360`, method: 'GET' })

export const listSupplierEvals = (params?: {
  supplierId?: string
  evalMode?: string
  docStatus?: string
  page?: number
  pageSize?: number
}) => request<PageResult<SupplierEvalRecord>>({ url: '/pur/supplier-evals', method: 'GET', params })

export const createSupplierEval = (data: Record<string, any>) =>
  request<SupplierEvalRecord>({ url: '/pur/supplier-evals', method: 'POST', data })

export const auditSupplierEval = (id: string) =>
  request<SupplierEvalRecord>({ url: `/pur/supplier-evals/${id}/audit`, method: 'POST' })

export const deleteSupplierEval = (id: string) =>
  request<void>({ url: `/pur/supplier-evals/${id}`, method: 'DELETE' })

export const listSupplierIncidents = (params?: {
  supplierId?: string
  incidentType?: string
  status?: string
  page?: number
  pageSize?: number
}) =>
  request<PageResult<SupplierIncidentRecord>>({
    url: '/pur/supplier-incidents',
    method: 'GET',
    params,
  })

export const createSupplierIncident = (data: Record<string, any>) =>
  request<SupplierIncidentRecord>({ url: '/pur/supplier-incidents', method: 'POST', data })

export const updateSupplierIncident = (id: string, data: Record<string, any>) =>
  request<SupplierIncidentRecord>({ url: `/pur/supplier-incidents/${id}`, method: 'PUT', data })

export const deleteSupplierIncident = (id: string) =>
  request<void>({ url: `/pur/supplier-incidents/${id}`, method: 'DELETE' })
