import { request } from '@/kernel/http'
import type { PageResult } from '@/kernel/composables/useTable'

// ==================== 选项与枚举常量 ====================

export interface PurOrgUser {
  id: string
  deptId?: string | null
  deptName?: string
  username: string
  nickname: string
}

export interface PurOrgDept {
  id: string
  parentId?: string | null
  name: string
}

export interface PurOrgOptions {
  users: PurOrgUser[]
  depts: PurOrgDept[]
}

export const listPurOrgOptions = () =>
  request<PurOrgOptions>({ url: '/pur/org-options', method: 'GET' })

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

// 采购申请单的采购进度（面向用户的三态口径，区别于内部 execStatus）
export const REQUISITION_STAGE_OPTIONS: readonly OptionMeta[] = [
  { value: 'pending_order', label: '待下单', tagType: 'info' },
  { value: 'ordered', label: '已转订单', tagType: 'warning' },
  { value: 'received', label: '已到货', tagType: 'success' },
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
  { value: 'price_list', label: '供应商价目表', tagType: 'success' },
  { value: 'general_price_list', label: '通用价目表', tagType: 'primary' },
  { value: 'quote', label: '有效报价', tagType: 'primary' },
  { value: 'last_po', label: '历史订单价', tagType: 'warning' },
  { value: 'ref_price', label: '物料参考价', tagType: 'info' },
  { value: 'manual', label: '手工录入', tagType: 'info' },
]

export const PRICE_SCOPE_OPTIONS: readonly OptionMeta[] = [
  { value: 'supplier', label: '供应商价目表', tagType: 'primary' },
  { value: 'general', label: '通用价目表', tagType: 'success' },
]

export const PRICE_TYPE_OPTIONS: readonly OptionMeta[] = [
  { value: 'purchase', label: '采购', tagType: 'primary' },
  { value: 'outsource', label: '委外', tagType: 'warning' },
  { value: 'vmi', label: 'VMI', tagType: 'info' },
]

export const PRICE_LIST_EFF_STATUS_OPTIONS: readonly OptionMeta[] = [
  { value: 'active', label: '生效中', tagType: 'success' },
  { value: 'pending_effective', label: '待生效', tagType: 'warning' },
  { value: 'expired', label: '已到期', tagType: 'info' },
  { value: 'closed', label: '已截止', tagType: 'danger' },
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
  lines?: PurPriceListItem[]
  createdAt?: string
  approvedAt?: string | null
  auditedAt?: string | null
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

// ==================== 1.1 采购价目变更单 ====================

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
  itemCount?: number
  remark?: string
  items?: PurPriceChangeItem[]
  createdAt?: string
  approvedAt?: string | null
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
  /** 变更状态：none 原始 / modify 变更 / cancel 取消（取最新已审核变更单） */
  changeStatus?: string
  changeBillNo?: string
  changeSeq?: number
  changeAt?: string | null
  changeCount?: number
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
  /** 采购进度：pending_order 待下单 / ordered 已转订单 / received 已到货 */
  execStage?: string
  /** 剩余可下推量 */
  remainQty?: string | number
  /** 已入库量 */
  receivedQty?: string | number
  closed: boolean
  closeReason?: string
  closedAt?: string | null
  totalQty?: string | number
  estAmount?: string | number | null
  estTaxAmount?: string | number | null
  estAmountWithTax?: string | number | null
  itemCount?: number
  /** 是否被已审核的采购订单变更单反写过 */
  changed?: boolean
  lastChangeBillNo?: string
  lastChangeType?: string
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

// 1. 采购价目表 & 最优取价（已移除反审核，新增手动截止）
export const listPriceLists = (params?: {
  scope?: string
  priceType?: string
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

export const submitPriceList = (id: string, comment?: string) =>
  request<PurPriceList>({ url: `/pur/price-lists/${id}/submit`, method: 'POST', data: { comment } })

export const auditPriceList = (id: string) =>
  request<PurPriceList>({ url: `/pur/price-lists/${id}/audit`, method: 'POST' })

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

// 1.1 采购价目变更单（审核即生效，不支持反审核）
export const listPriceChanges = (params?: {
  priceListId?: string
  priceListBillNo?: string
  scope?: string
  docStatus?: string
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

export const auditPriceChange = (id: string) =>
  request<PurPriceChange>({ url: `/pur/price-changes/${id}/audit`, method: 'POST' })

// 2. 采购申请单
export const listRequisitions = (params?: {
  billNo?: string
  deptId?: string
  applicantId?: string
  applicantKeyword?: string
  docStatus?: string
  execStatus?: string
  execStage?: string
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

export const submitRequisition = (id: string, comment?: string) =>
  request<PurRequisition>({ url: `/pur/requisitions/${id}/submit`, method: 'POST', data: { comment } })

export const auditRequisition = (id: string) =>
  request<void>({ url: `/pur/requisitions/${id}/audit`, method: 'POST' })

export const unauditRequisition = (id: string) =>
  request<void>({ url: `/pur/requisitions/${id}/unaudit`, method: 'POST' })

export const closeRequisition = (id: string, data?: { reason?: string }) =>
  request<void>({ url: `/pur/requisitions/${id}/close`, method: 'POST', data })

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
  srcType?: string
  srcId?: string | null
  srcLineId?: string | null
  closed?: boolean
  /** 变更状态：none 原始 / add 新增 / modify 变更 / cancel 取消（取最新已审核变更单） */
  changeStatus?: string
  changeBillNo?: string
  changeSeq?: number
  changeAt?: string | null
  changeCount?: number
  remark?: string
}

export interface PurOrder {
  id: string
  billNo: string
  billDate: string
  supplierId: string
  supplierCode?: string
  supplierName?: string
  buyerId?: string | null
  buyerName?: string
  deptId?: string | null
  deptName?: string
  requesterId?: string | null
  requesterName?: string
  requesterDeptId?: string | null
  requesterDeptName?: string
  warehouseId?: string | null
  warehouseName?: string
  currencyCode: string
  exchangeRate: string | number
  taxIncluded: boolean
  expectedDate?: string | null
  sourceCompareId?: string | null
  sourcePrId?: string | null
  sourcePrBillNo?: string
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
  /** 是否被已审核的变更单反写过 */
  changed?: boolean
  lastChangeBillNo?: string
  lastChangeType?: string
  remark?: string
  items?: PurOrderItem[]
  createdAt?: string
  approvedAt?: string | null
}

export const listOrders = (params?: {
  billNo?: string
  supplierId?: string
  requesterId?: string
  requesterDeptId?: string
  requesterKeyword?: string
  buyerId?: string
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

export const submitOrder = (id: string, comment?: string) =>
  request<PurOrder>({ url: `/pur/orders/${id}/submit`, method: 'POST', data: { comment } })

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

// ==================== 采购订单变更单 ====================

export interface PurOrderChangeItem {
  id?: string
  lineNo?: number
  changeType: 'modify' | 'add' | string
  orderItemId?: string | null
  itemId: string
  itemCode?: string
  itemName?: string
  spec?: string
  unitId: string
  unitName?: string
  oldQty?: string | number
  newQty: string | number
  executedQty?: string | number
  oldPrice?: string | number | null
  newPrice?: string | number | null
  oldPriceWithTax?: string | number | null
  newPriceWithTax?: string | number | null
  oldTaxRate?: string | number
  newTaxRate?: string | number
  oldExpectedDate?: string | null
  newExpectedDate?: string | null
  oldClosed?: boolean
  newClosed?: boolean
  remark?: string
}

export interface PurOrderChange {
  id: string
  billNo: string
  billDate: string
  orderId: string
  orderBillNo: string
  supplierId: string
  supplierName?: string
  changeSeq: number
  changeReason: string
  docStatus: string
  oldTotalQty: string | number
  newTotalQty: string | number
  oldAmountWithTax?: string | number | null
  newAmountWithTax?: string | number | null
  remark?: string
  approvedAt?: string | null
  createdAt?: string
  items?: PurOrderChangeItem[]
}

export const listOrderChanges = (params?: {
  orderId?: string
  orderBillNo?: string
  docStatus?: string
  page?: number
  pageSize?: number
}) => request<PageResult<PurOrderChange>>({ url: '/pur/order-changes', method: 'GET', params })

export const getOrderChange = (id: string) =>
  request<PurOrderChange>({ url: `/pur/order-changes/${id}`, method: 'GET' })

export const createOrderChange = (data: Record<string, any>) =>
  request<PurOrderChange>({ url: '/pur/order-changes', method: 'POST', data })

export const deleteOrderChange = (id: string) =>
  request<void>({ url: `/pur/order-changes/${id}`, method: 'DELETE' })

export const submitOrderChange = (id: string, comment?: string) =>
  request<PurOrderChange>({ url: `/pur/order-changes/${id}/submit`, method: 'POST', data: { comment } })

export const auditOrderChange = (id: string) =>
  request<PurOrderChange>({ url: `/pur/order-changes/${id}/audit`, method: 'POST' })

// ==================== 上游单据行变更明细（下钻） ====================

export interface PurLineChange {
  changeId: string
  changeBillNo: string
  changeSeq: number
  changeType: 'add' | 'modify' | 'cancel' | string
  changeReason?: string
  approvedAt?: string | null
  oldQty: string | number
  newQty: string | number
  executedQty: string | number
  oldPrice?: string | number | null
  newPrice?: string | number | null
  oldPriceWithTax?: string | number | null
  newPriceWithTax?: string | number | null
  oldTaxRate: string | number
  newTaxRate: string | number
  oldExpectedDate?: string
  newExpectedDate?: string
  oldClosed: boolean
  newClosed: boolean
  minQty?: string | number
  oldLeadTimeDays?: number
  newLeadTimeDays?: number
  remark?: string
}

/** 查询上游单据行（pur_order 采购订单行 / pur_requisition 采购申请行 / pur_price_list 采购价目表行）的变更明细 */
export const listLineChanges = (
  srcType: 'pur_order' | 'pur_requisition' | 'pur_price_list',
  srcLineId: string,
) =>
  srcType === 'pur_price_list'
    ? request<{ list: PurLineChange[]; total: number }>({
        url: '/pur/price-lists/line-changes',
        method: 'GET',
        params: { srcLineId },
      })
    : request<{ list: PurLineChange[]; total: number }>({
        url: '/pur/line-changes',
        method: 'GET',
        params: { srcType, srcLineId },
      })
