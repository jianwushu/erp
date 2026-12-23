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

export interface PurSupplierOption {
  id: string
  supplierCode: string
  supplierName: string
  shortName?: string
  currencyCode?: string
}

export interface PurTaxRateOption {
  id: string
  taxCode: string
  taxName: string
  rate: string | number
  isDefault: boolean
}

export interface PurCurrencyOption {
  id: string
  currencyCode: string
  currencyName: string
  symbol: string
  exchangeRate: string | number
  isBase: boolean
}

export interface PurItemOption {
  id: string
  itemCode: string
  itemName: string
  spec?: string
  model?: string
  itemType: string
  needStock?: boolean
  supplyType: string
  categoryId?: string | null
  baseUnitId: string
  trackMode: string
  needInspect?: boolean
  defaultWhId?: string | null
}

export interface PurWarehouseOption {
  id: string
  whCode: string
  whName: string
  whType: string
  managerId?: string | null
  allowNegative: boolean
  enableLocation: boolean
  status: string
}

export interface PurLocationOption {
  id: string
  warehouseId: string
  locCode: string
  locName: string
}

export interface PurOrgOptions {
  users: PurOrgUser[]
  depts: PurOrgDept[]
  suppliers: PurSupplierOption[]
  taxRates: PurTaxRateOption[]
  currencies: PurCurrencyOption[]
  items: PurItemOption[]
  warehouses: PurWarehouseOption[]
  locations: PurLocationOption[]
}

export const listPurOrgOptions = () =>
  request<PurOrgOptions>({ url: '/pur/org-options', method: 'GET' })

export type TagType = 'primary' | 'success' | 'warning' | 'danger' | 'info'

export interface OptionMeta {
  value: string
  label: string
  tagType?: TagType
}

export const PURCHASE_MODE_OPTIONS: OptionMeta[] = [
  { value: 'formal', label: '正式采购', tagType: 'primary' },
  { value: 'sporadic', label: '零散采购', tagType: 'warning' },
]

export const PLATFORM_TYPE_OPTIONS: OptionMeta[] = [
  { value: 'jd', label: '京东', tagType: 'danger' },
  { value: 'taobao', label: '淘宝/天猫', tagType: 'warning' },
  { value: '1688', label: '1688', tagType: 'primary' },
  { value: 'pdd', label: '拼多多', tagType: 'danger' },
  { value: 'offline_store', label: '线下实体店', tagType: 'success' },
  { value: 'other', label: '其他渠道', tagType: 'info' },
]

export const PAY_METHOD_OPTIONS: OptionMeta[] = [
  { value: 'company_card', label: '企业/公户支付', tagType: 'primary' },
  { value: 'personal_advance', label: '个人垫付', tagType: 'warning' },
  { value: 'petty_cash', label: '备用金', tagType: 'info' },
]

export function purchaseModeMeta(mode?: string): OptionMeta {
  return PURCHASE_MODE_OPTIONS.find((o) => o.value === mode) || PURCHASE_MODE_OPTIONS[0]
}

export function platformTypeLabel(code?: string): string {
  if (!code) return ''
  return PLATFORM_TYPE_OPTIONS.find((o) => o.value === code)?.label || code
}

export function payMethodLabel(code?: string): string {
  if (!code) return ''
  return PAY_METHOD_OPTIONS.find((o) => o.value === code)?.label || code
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

// 采购申请单的转单进度（聚焦 PR→PO 自身职责，与统一状态投影同源）
export const REQUISITION_STAGE_OPTIONS: readonly OptionMeta[] = [
  { value: 'pending_order', label: '待下单', tagType: 'info' },
  { value: 'partial_ordered', label: '部分转单', tagType: 'warning' },
  { value: 'ordered', label: '已转订单', tagType: 'success' },
]

export const SOURCE_CHANNEL_OPTIONS: readonly OptionMeta[] = [
  { value: 'manual', label: '人工录入', tagType: 'info' },
  { value: 'push', label: '上游下推', tagType: 'primary' },
  { value: 'import', label: 'Excel 导入', tagType: 'warning' },
  { value: 'mcp', label: 'AI/MCP', tagType: 'success' },
  { value: 'system', label: '系统自动', tagType: 'primary' },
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
  status?: string
  statusLabel?: string
  statusTag?: string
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
  createdAt?: string
  approvedAt?: string | null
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
  status?: string
  statusLabel?: string
  statusTag?: string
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
  /** 转单进度：pending_order 待下单 / partial_ordered 部分转单 / ordered 已转订单 */
  execStage?: string
  /** 统一状态（只读投影） */
  status?: string
  statusLabel?: string
  statusTag?: string
  /** 已转订单量（各行 linked_qty 之和） */
  linkedQty?: string | number
  /** 剩余可下推量 */
  remainQty?: string | number
  /** 已审核订单量（各行 executed_qty 之和） */
  orderedQty?: string | number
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
  createdAt?: string
  approvedAt?: string | null
}

// ==================== API 接口函数 ====================

// 1. 采购价目表 & 最优取价（已移除反审核，新增手动截止）
export const listPriceLists = (params?: {
  scope?: string
  priceType?: string
  supplierId?: string
  billNo?: string
  docStatus?: string
  status?: string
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

// 2. 采购申请单
export const listRequisitions = (params?: {
  billNo?: string
  deptId?: string
  applicantId?: string
  applicantKeyword?: string
  docStatus?: string
  execStatus?: string
  execStage?: string
  status?: string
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

export const unauditRequisition = (id: string) =>
  request<void>({ url: `/pur/requisitions/${id}/unaudit`, method: 'POST' })

export const closeRequisition = (id: string, data?: { reason?: string }) =>
  request<void>({ url: `/pur/requisitions/${id}/close`, method: 'POST', data })

export const reopenRequisition = (id: string) =>
  request<PurRequisition>({ url: `/pur/requisitions/${id}/reopen`, method: 'POST' })

export const pushRequisitionToOrder = (id: string, data: Record<string, any>) =>
  request<PurOrder>({ url: `/pur/requisitions/${id}/push-po`, method: 'POST', data })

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
  warehouseName?: string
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
  warehouseNames?: string[]
  currencyCode: string
  exchangeRate: string | number
  taxIncluded: boolean
  expectedDate?: string | null
  sourcePrId?: string | null
  sourcePrBillNo?: string
  sourceChannel: string
  docStatus: string
  execStatus: string
  closed: boolean
  /** 统一状态（只读投影） */
  status?: string
  statusLabel?: string
  statusTag?: string
  closeReason?: string
  totalQty: string | number
  totalAmount?: string | number | null
  totalTaxAmount?: string | number | null
  totalAmountWithTax?: string | number | null
  baseAmount?: string | number | null
  baseAmountWithTax?: string | number | null
  extraFee?: string | number | null
  estAmountWithTax?: string | number | null
  actualReceiptAmount?: string | number | null
  actualReceiptAmountWithTax?: string | number | null
  actualReturnAmount?: string | number | null
  actualReturnAmountWithTax?: string | number | null
  actualNetSpendWithTax?: string | number | null
  /** 是否被已审核的变更单反写过 */
  changed?: boolean
  lastChangeBillNo?: string
  lastChangeType?: string
  remainQty?: string | number
  remainStockQty?: string | number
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
  status?: string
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

export const unauditOrder = (id: string) =>
  request<PurOrder>({ url: `/pur/orders/${id}/unaudit`, method: 'POST' })

export const closeOrder = (id: string, data?: { reason?: string }) =>
  request<PurOrder>({ url: `/pur/orders/${id}/close`, method: 'POST', data })

export const reopenOrder = (id: string) =>
  request<PurOrder>({ url: `/pur/orders/${id}/reopen`, method: 'POST' })

export const pushOrderToReceive = (id: string, data: Record<string, any> = {}) =>
  request<PurReceive>({ url: `/pur/orders/${id}/push-receive`, method: 'POST', data })

export const pushOrderToReceipt = (id: string, data: Record<string, any>) =>
  request<PurReceipt>({ url: `/pur/orders/${id}/push-receipt`, method: 'POST', data })

// ==================== 8.5 采购收料单 ====================

export interface PurReceiveItem {
  id?: string
  receiveId?: string
  lineNo?: number
  poId?: string | null
  poItemId?: string | null
  itemId: string
  itemCode?: string
  itemName?: string
  spec?: string
  unitId?: string
  unitName?: string
  needStock: boolean
  qty: string | number
  baseQty?: string | number
  linkedQty?: string | number
  stockedQty?: string | number
  remainStockQty?: string | number
  warehouseId?: string | null
  warehouseName?: string
  receiveDeptId?: string | null
  receiveDeptName?: string
  receiverId?: string | null
  receiverName?: string
  price?: string | number | null
  taxRate: string | number
  priceWithTax?: string | number | null
  amount?: string | number | null
  taxAmount?: string | number | null
  amountWithTax?: string | number | null
  baseAmount?: string | number | null
  baseAmountWithTax?: string | number | null
  onTime?: boolean | null
  productUrl?: string
  remark?: string
}

export interface PurReceive {
  id: string
  billNo: string
  billDate: string
  supplierId?: string | null
  supplierCode?: string
  supplierName?: string
  orderId?: string | null
  orderBillNo?: string
  warehouseId?: string | null
  warehouseName?: string
  receiveDeptId?: string | null
  receiveDeptName?: string
  receiverId?: string | null
  receiverName?: string
  purchaseMode?: 'formal' | 'sporadic' | string
  platformType?: string
  shopName?: string
  extOrderNo?: string
  trackingNo?: string
  buyerId?: string | null
  buyerName?: string
  payerId?: string | null
  payerName?: string
  payMethod?: string
  reimburseNo?: string
  currencyCode: string
  exchangeRate: string | number
  taxIncluded: boolean
  sourceChannel: string
  docStatus: string
  execStatus: string
  status?: string
  statusLabel?: string
  statusTag?: string
  totalQty: string | number
  stockQty: string | number
  nonStockQty: string | number
  remainStockQty?: string | number
  totalAmount?: string | number | null
  totalTaxAmount?: string | number | null
  totalAmountWithTax?: string | number | null
  baseAmount?: string | number | null
  baseAmountWithTax?: string | number | null
  onTimeDelivery?: boolean | null
  remark?: string
  items?: PurReceiveItem[]
  createdAt?: string
  approvedAt?: string | null
}

export const listReceives = (params?: {
  billNo?: string
  supplierId?: string
  orderId?: string
  purchaseMode?: string
  platformType?: string
  extOrderNo?: string
  shopName?: string
  needStock?: string
  docStatus?: string
  status?: string
  page?: number
  pageSize?: number
}) => request<PageResult<PurReceive>>({ url: '/pur/receives', method: 'GET', params })

export const checkReceiveExtOrderNo = (extOrderNo: string, excludeId?: string) =>
  request<{ exists: boolean; matches: ExtOrderCheckMatch[] }>({
    url: '/pur/receives/check-ext-order',
    method: 'GET',
    params: { extOrderNo, excludeId: excludeId || undefined },
  })

export const getReceive = (id: string) =>
  request<PurReceive>({ url: `/pur/receives/${id}`, method: 'GET' })

export const createReceive = (data: Record<string, any>) =>
  request<PurReceive>({ url: '/pur/receives', method: 'POST', data })

export const updateReceive = (id: string, data: Record<string, any>) =>
  request<PurReceive>({ url: `/pur/receives/${id}`, method: 'PUT', data })

export const deleteReceive = (id: string) =>
  request<void>({ url: `/pur/receives/${id}`, method: 'DELETE' })

export const auditReceive = (id: string) =>
  request<PurReceive>({ url: `/pur/receives/${id}/audit`, method: 'POST' })

export const unauditReceive = (id: string) =>
  request<PurReceive>({ url: `/pur/receives/${id}/unaudit`, method: 'POST' })

export const pushReceiveToReceipt = (id: string, data: Record<string, any> = {}) =>
  request<PurReceipt>({ url: `/pur/receives/${id}/push-receipt`, method: 'POST', data })

// ==================== 9. 采购入库单 ====================

export interface PurReceiptItem {
  id?: string
  receiptId?: string
  lineNo?: number
  poId?: string | null
  poItemId?: string | null
  receiveId?: string | null
  receiveItemId?: string | null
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
  warehouseName?: string
  locationId?: string
  batchNo?: string
  prodDate?: string | null
  expiryDate?: string | null
  serialNos?: string[]
  serialPoolId?: string | null
  serialCount?: number
  serialPreview?: string[]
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
  productUrl?: string
  remark?: string
}

export interface PurReceipt {
  id: string
  billNo: string
  billDate: string
  supplierId?: string | null
  supplierCode?: string
  supplierName?: string
  warehouseId: string
  warehouseName?: string
  warehouseNames?: string[]
  orderId?: string | null
  orderBillNo?: string
  receiveId?: string | null
  receiveBillNo?: string
  purchaseMode?: 'formal' | 'sporadic' | string
  platformType?: string
  shopName?: string
  extOrderNo?: string
  trackingNo?: string
  buyerId?: string | null
  buyerName?: string
  payerId?: string | null
  payerName?: string
  payMethod?: string
  reimburseNo?: string
  currencyCode: string
  exchangeRate: string | number
  taxIncluded: boolean
  sourceChannel: string
  docStatus: string
  execStatus: string
  status?: string
  statusLabel?: string
  statusTag?: string
  postSeq: number
  totalQty: string | number
  totalAmount?: string | number | null
  totalTaxAmount?: string | number | null
  totalAmountWithTax?: string | number | null
  baseAmount?: string | number | null
  baseAmountWithTax?: string | number | null
  onTimeDelivery?: boolean | null
  remainQty?: string | number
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
  purchaseMode?: string
  platformType?: string
  extOrderNo?: string
  shopName?: string
  docStatus?: string
  status?: string
  page?: number
  pageSize?: number
}) => request<PageResult<PurReceipt>>({ url: '/pur/receipts', method: 'GET', params })

export interface ExtOrderCheckMatch {
  id: string
  billNo: string
  billDate: string
  docStatus: string
  shopName?: string
  extOrderNo: string
}

export const checkReceiptExtOrderNo = (extOrderNo: string, excludeId?: string) =>
  request<{ exists: boolean; matches: ExtOrderCheckMatch[] }>({
    url: '/pur/receipts/check-ext-order',
    method: 'GET',
    params: { extOrderNo, excludeId: excludeId || undefined },
  })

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
  warehouseName?: string
  locationId?: string
  batchNo?: string
  serialNos?: string[]
  serialPoolId?: string | null
  serialCount?: number
  serialPreview?: string[]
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
  warehouseNames?: string[]
  receiptId?: string | null
  receiptBillNo?: string
  orderId?: string | null
  orderBillNo?: string
  currencyCode: string
  exchangeRate: string | number
  taxIncluded: boolean
  returnReason?: string
  isQualityIssue: boolean
  sourceChannel: string
  docStatus: string
  status?: string
  statusLabel?: string
  statusTag?: string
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
  status?: string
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
  status?: string
  statusLabel?: string
  statusTag?: string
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
  status?: string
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

// ==================== 11. 采购询价单 & 比价定标 ====================

export const RFQ_STATUS_OPTIONS: readonly OptionMeta[] = [
  { value: 'draft', label: '草稿', tagType: 'info' },
  { value: 'inquiring', label: '询价中', tagType: 'primary' },
  { value: 'evaluating', label: '评标中', tagType: 'warning' },
  { value: 'awarded', label: '已定标', tagType: 'success' },
  { value: 'closed', label: '已关闭', tagType: 'danger' },
]

export const QUOTE_STATUS_OPTIONS: readonly OptionMeta[] = [
  { value: 'draft', label: '草稿', tagType: 'info' },
  { value: 'confirmed', label: '已确认', tagType: 'primary' },
  { value: 'awarded', label: '已中标', tagType: 'success' },
  { value: 'rejected', label: '已退回', tagType: 'danger' },
  { value: 'expired', label: '已过期', tagType: 'warning' },
]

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
export const pushRequisitionToRFQ = (id: string, data?: { title?: string; supplierIds?: string[] }) =>
  request<PurRFQ>({ url: `/pur/requisitions/${id}/push-rfq`, method: 'POST', data })

// ==================== 12. 供应商报价单 ====================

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
  qty: string | number
  minQty: string | number
  price?: string | number | null
  taxRate: string | number
  priceWithTax?: string | number | null
  amount?: string | number | null
  taxAmount?: string | number | null
  amountWithTax?: string | number | null
  leadTimeDays: number
  isWinner?: boolean
  winQty?: string | number
  remark?: string
}

export interface PurQuote {
  id: string
  billNo: string
  rfqId?: string | null
  rfqBillNo?: string
  supplierId: string
  supplierCode?: string
  supplierName?: string
  quoteDate: string
  validFrom: string
  validTo?: string | null
  currencyCode: string
  exchangeRate: string | number
  taxIncluded: boolean
  docStatus: string
  quoteStatus: string
  /** 统一状态（只读投影） */
  status?: string
  statusLabel?: string
  statusTag?: string
  itemCount?: number
  totalAmount?: string | number | null
  totalTaxAmount?: string | number | null
  totalAmountWithTax?: string | number | null
  remark?: string
  approvedAt?: string | null
  createdAt?: string
  updatedAt?: string
  items?: PurQuoteItem[]
}

export const listQuotes = (params?: {
  billNo?: string
  rfqId?: string
  supplierId?: string
  quoteStatus?: string
  docStatus?: string
  status?: string
  page?: number
  pageSize?: number
}) => request<PageResult<PurQuote>>({ url: '/pur/quotes', method: 'GET', params })

export const getQuote = (id: string) => request<PurQuote>({ url: `/pur/quotes/${id}`, method: 'GET' })
export const createQuote = (data: Record<string, any>) => request<PurQuote>({ url: '/pur/quotes', method: 'POST', data })
export const updateQuote = (id: string, data: Record<string, any>) => request<PurQuote>({ url: `/pur/quotes/${id}`, method: 'PUT', data })
export const deleteQuote = (id: string) => request<void>({ url: `/pur/quotes/${id}`, method: 'DELETE' })
export const confirmQuote = (id: string) => request<PurQuote>({ url: `/pur/quotes/${id}/confirm`, method: 'POST' })
export const rejectQuote = (id: string, reason?: string) => request<PurQuote>({ url: `/pur/quotes/${id}/reject`, method: 'POST', data: { reason } })

// ==================== 13. 价格趋势、历史采购价格对比与采购成本分析 ====================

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

// ==================== 采购发运管理 ====================

export interface PurShipment {
  id: string
  shipmentNo: string
  supplierId: string
  supplierName?: string
  warehouseId?: string | null
  orderIds: string[]
  orderNos: string
  receiptIds: string[]
  receiptNos: string
  carrier: string
  trackingNo: string
  shipStatus: 'pending' | 'shipped' | 'delivered' | 'cancelled' | string
  status?: string
  statusLabel?: string
  statusTag?: string
  shippedAt?: string | null
  expectedArrivalAt?: string | null
  deliveredAt?: string | null
  senderName: string
  senderPhone?: string | null
  shippingAddress: string
  freightAmount?: string | number | null
  freightPayer: 'supplier' | 'buyer' | string
  receiptNote: string
  remark: string
  createdAt?: string
}

export const listShipments = (params?: {
  keyword?: string
  supplierId?: string
  orderId?: string
  shipStatus?: string
  status?: string
  page?: number
  pageSize?: number
}) => request<PageResult<PurShipment>>({ url: '/pur/shipments', method: 'GET', params })

export const getShipment = (id: string) =>
  request<PurShipment>({ url: `/pur/shipments/${id}`, method: 'GET' })

export const createShipment = (data: Record<string, any>) =>
  request<PurShipment>({ url: '/pur/shipments', method: 'POST', data })

export const updateShipment = (id: string, data: Record<string, any>) =>
  request<PurShipment>({ url: `/pur/shipments/${id}`, method: 'PUT', data })

export const deleteShipment = (id: string) =>
  request<void>({ url: `/pur/shipments/${id}`, method: 'DELETE' })

export const dispatchShipment = (
  id: string,
  data?: { carrier?: string; trackingNo?: string; expectedArrivalAt?: string | null },
) => request<PurShipment>({ url: `/pur/shipments/${id}/dispatch`, method: 'POST', data: data || {} })

export const deliverShipment = (id: string, receiptNote = '') =>
  request<PurShipment>({ url: `/pur/shipments/${id}/deliver`, method: 'POST', data: { receiptNote } })
