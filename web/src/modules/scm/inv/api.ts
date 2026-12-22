import { request } from '@/kernel/http'
import type { PageResult } from '@/kernel/composables/useTable'

// ==================== 业务下拉精简聚合选项 ====================

export interface InvItemOption {
  id: string
  itemCode: string
  itemName: string
  spec?: string
  model?: string
  itemType: string
  supplyType: string
  categoryId?: string
  baseUnitId: string
  trackMode: string
  defaultWhId?: string
}

export interface InvWarehouseOption {
  id: string
  whCode: string
  whName: string
  whType: string
  allowNegative: boolean
  enableLocation: boolean
  status: string
}

export interface InvCategoryOption {
  id: string
  parentId?: string
  catCode: string
  catName: string
}

export interface InvLocationOption {
  id: string
  warehouseId: string
  locCode: string
  locName: string
}

export interface InvOptionsResp {
  items: InvItemOption[]
  warehouses: InvWarehouseOption[]
  categories: InvCategoryOption[]
  locations: InvLocationOption[]
}

export const getInvOptions = (params?: { warehouseId?: string; keyword?: string }) =>
  request<InvOptionsResp>({ url: '/inv/options', method: 'GET', params })

// ==================== 选项与枚举常量 ====================

export type TagType = 'primary' | 'success' | 'warning' | 'danger' | 'info'

export interface OptionMeta {
  value: string
  label: string
  tagType?: TagType
}

export const STOCK_STATUS_OPTIONS: readonly OptionMeta[] = [
  { value: 'normal', label: '合格可用', tagType: 'success' },
  { value: 'inspect', label: '待检', tagType: 'warning' },
  { value: 'frozen', label: '冻结', tagType: 'danger' },
]

export const DIRECTION_OPTIONS: readonly OptionMeta[] = [
  { value: 'in', label: '入库', tagType: 'success' },
  { value: 'out', label: '出库', tagType: 'warning' },
]

export const DOC_STATUS_OPTIONS: readonly OptionMeta[] = [
  { value: 'draft', label: '草稿', tagType: 'info' },
  { value: 'pending', label: '审批中', tagType: 'warning' },
  { value: 'approved', label: '已审核', tagType: 'success' },
  { value: 'rejected', label: '已驳回', tagType: 'danger' },
  { value: 'voided', label: '已作废', tagType: 'info' },
]

export const SUPPLY_STAGE_OPTIONS: readonly OptionMeta[] = [
  { value: 'pending_audit', label: '审批中', tagType: 'warning' },
  { value: 'open_order', label: '在途', tagType: 'primary' },
  { value: 'in_transit', label: '调拨在途', tagType: 'primary' },
  { value: 'draft', label: '草稿', tagType: 'info' },
]

export const BILL_TYPE_OPTIONS: readonly OptionMeta[] = [
  { value: 'inv_init', label: '期初库存单' },
  { value: 'inv_other_in', label: '其他入库单' },
  { value: 'inv_other_out', label: '其他出库单' },
  { value: 'inv_transfer', label: '库存调拨单' },
  { value: 'inv_count_diff', label: '盘盈盘亏单' },
  { value: 'pur_order', label: '采购订单' },
  { value: 'pur_receipt', label: '采购入库单' },
  { value: 'pur_return', label: '采购退料单' },
  { value: 'sal_order', label: '销售订单' },
  { value: 'sal_outbound', label: '销售出库单' },
  { value: 'sal_return', label: '销售退货单' },
  { value: 'mfg_order', label: '生产订单' },
  { value: 'mfg_pick', label: '生产领料单' },
  { value: 'mfg_return', label: '生产退料单' },
  { value: 'mfg_receipt', label: '生产入库单' },
]

export const OTHER_IN_REASON_OPTIONS: readonly OptionMeta[] = [
  { value: 'sample', label: '样品入库' },
  { value: 'gift', label: '赠品入库' },
  { value: 'assembly', label: '组装零星入库' },
  { value: 'return', label: '退回入库' },
  { value: 'other', label: '其他入库' },
]

export const OTHER_OUT_REASON_OPTIONS: readonly OptionMeta[] = [
  { value: 'internal_use', label: '内部领用' },
  { value: 'rd_sample', label: '研发样品' },
  { value: 'scrap', label: '报废出库' },
  { value: 'loss', label: '损耗出库' },
  { value: 'other', label: '其他出库' },
]

export const TRANSFER_MODE_OPTIONS: readonly OptionMeta[] = [
  { value: 'one_step', label: '一步调拨', tagType: 'success' },
  { value: 'two_step', label: '两步在途调拨', tagType: 'warning' },
]

export const TRANSFER_EXEC_OPTIONS: readonly OptionMeta[] = [
  { value: 'none', label: '待发出', tagType: 'info' },
  { value: 'in_transit', label: '在途中', tagType: 'warning' },
  { value: 'received', label: '已调入', tagType: 'success' },
  { value: 'done', label: '已调入', tagType: 'success' },
]

export const COUNT_TYPE_OPTIONS: readonly OptionMeta[] = [
  { value: 'full', label: '全盘' },
  { value: 'cycle', label: '循环盘（ABC）' },
  { value: 'spot', label: '抽盘' },
  { value: 'moved', label: '动碰盘' },
  { value: 'location', label: '按库位盘' },
  { value: 'category', label: '按分类盘' },
]

export const COUNT_PLAN_STATUS_OPTIONS: readonly OptionMeta[] = [
  { value: 'draft', label: '未启动', tagType: 'info' },
  { value: 'running', label: '盘点中', tagType: 'warning' },
  { value: 'completed', label: '已完成', tagType: 'success' },
  { value: 'closed', label: '已关闭', tagType: 'info' },
]

export const COUNT_STATUS_OPTIONS: readonly OptionMeta[] = [
  { value: 'counting', label: '盘点录入中', tagType: 'warning' },
  { value: 'diff_generated', label: '已生成盈亏单', tagType: 'primary' },
  { value: 'completed', label: '已完成', tagType: 'success' },
]

export const ALERT_TYPE_OPTIONS: readonly OptionMeta[] = [
  { value: 'below_safety', label: '低库存预警', tagType: 'danger' },
  { value: 'below_rop', label: '再订货点预警', tagType: 'warning' },
  { value: 'above_max', label: '超储预警', tagType: 'primary' },
  { value: 'near_expiry', label: '近效期预警', tagType: 'warning' },
  { value: 'expired', label: '已过期预警', tagType: 'danger' },
  { value: 'slow_moving', label: '呆滞预警', tagType: 'info' },
]

export const ALERT_STATUS_OPTIONS: readonly OptionMeta[] = [
  { value: 'open', label: '未解除', tagType: 'danger' },
  { value: 'resolved', label: '已解除', tagType: 'success' },
]

export const BATCH_STATUS_OPTIONS: readonly OptionMeta[] = [
  { value: 'normal', label: '正常', tagType: 'success' },
  { value: 'frozen', label: '冻结', tagType: 'danger' },
  { value: 'expired', label: '已过期', tagType: 'warning' },
]

export const SERIAL_STATUS_OPTIONS: readonly OptionMeta[] = [
  { value: 'in_stock', label: '在库', tagType: 'success' },
  { value: 'in_transit', label: '在途', tagType: 'warning' },
  { value: 'out_stock', label: '已出库', tagType: 'info' },
  { value: 'scrapped', label: '已报废', tagType: 'danger' },
]

export const SERIAL_ACTION_OPTIONS: readonly OptionMeta[] = [
  { value: 'in', label: '入库', tagType: 'success' },
  { value: 'out', label: '出库', tagType: 'primary' },
  { value: 'reverse_in', label: '入库反审核冲销', tagType: 'warning' },
  { value: 'reverse_out', label: '出库反审核冲销', tagType: 'warning' },
]

export function metaOf(options: readonly OptionMeta[], value?: string): OptionMeta {
  if (!value) return { value: '', label: '-', tagType: 'info' }
  return options.find((o) => o.value === value) || { value, label: value, tagType: 'info' }
}

export function formatQty(val?: string | number | null): string {
  if (val === null || val === undefined || val === '') return '0'
  const n = Number(val)
  if (Number.isNaN(n)) return String(val)
  return Number.isInteger(n) ? String(n) : n.toFixed(4).replace(/\.?0+$/, '')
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

// ==================== 类型定义 ====================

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

export interface LedgerView {
  id: string
  ledgerNo: string
  warehouseId: string
  whName?: string
  locationId?: string
  locCode?: string
  locName?: string
  itemId: string
  itemCode?: string
  itemName?: string
  batchId?: string
  batchNo?: string
  stockStatus: string
  billType: string
  billId: string
  billNo: string
  billLineId: string
  postSeq: number
  direction: string
  qty: string | number
  beforeQty: string | number
  afterQty: string | number
  unitCost?: string | number | null
  amount?: string | number | null
  taxRate?: string | number | null
  unitCostWithTax?: string | number | null
  taxAmount?: string | number | null
  amountWithTax?: string | number | null
  costMethod?: string
  reversalOf?: string | null
  remark?: string
  postedAt: string
  postedBy?: string | null
  postedByName?: string
}

export interface InvBatch {
  id: string
  itemId: string
  itemCode?: string
  itemName?: string
  batchNo: string
  prodDate?: string | null
  expiryDate?: string | null
  supplierId?: string | null
  supplierName?: string
  status: string
  remark?: string
  createdAt?: string
}

export interface InvSerial {
  id: string
  serialNo: string
  itemId: string
  itemCode?: string
  itemName?: string
  batchId?: string
  batchNo?: string
  warehouseId?: string
  whName?: string
  locationId?: string
  status: string
  lastBillType?: string
  lastBillId?: string | null
  lastBillNo?: string
  createdAt?: string
  updatedAt?: string
}

export interface InvSerialTrace {
  id: string
  serialId: string
  serialNo: string
  itemId: string
  warehouseId?: string
  whName?: string
  locationId?: string
  billType: string
  billId: string
  billNo: string
  action: string
  occurredAt: string
  operatorId?: string | null
  operatorName?: string
}

export interface SerialTraceResp {
  serial: InvSerial
  traces: InvSerialTrace[]
}

// --- 期初库存单 ---
export interface InvInitLine {
  id?: string
  itemId: string
  itemCode?: string
  itemName?: string
  locationId?: string | null
  batchNo?: string
  serialNos?: string[]
  serialPoolId?: string | null
  serialCount?: number
  serialPreview?: string[]
  prodDate?: string | null
  expiryDate?: string | null
  qty: string | number
  unitCost: string | number
  unitCostWithTax?: string | number
  taxRate?: string | number
  amount?: string | number
  taxAmount?: string | number
  amountWithTax?: string | number
  remark?: string
}

export interface InvInitDoc {
  id: string
  billNo: string
  warehouseId: string
  whName?: string
  billDate?: string
  bizDate?: string
  docStatus: string
  taxIncluded?: boolean
  totalQty?: string | number
  totalAmount?: string | number | null
  totalTaxAmount?: string | number | null
  totalAmountWithTax?: string | number | null
  remark?: string
  items?: InvInitLine[]
  lines?: InvInitLine[]
  createdAt?: string
  auditedAt?: string | null
}

// --- 其他入库单 ---
export interface InvOtherInLine {
  id?: string
  itemId: string
  itemCode?: string
  itemName?: string
  locationId?: string | null
  batchNo?: string
  serialNos?: string[]
  serialPoolId?: string | null
  serialCount?: number
  serialPreview?: string[]
  qty: string | number
  unitCost: string | number
  unitCostWithTax?: string | number
  taxRate?: string | number
  amount?: string | number
  taxAmount?: string | number
  amountWithTax?: string | number
  remark?: string
}

export interface InvOtherInDoc {
  id: string
  billNo: string
  warehouseId: string
  whName?: string
  billDate?: string
  bizDate?: string
  reasonCode: string
  docStatus: string
  taxIncluded?: boolean
  totalQty?: string | number
  totalAmount?: string | number | null
  totalTaxAmount?: string | number | null
  totalAmountWithTax?: string | number | null
  remark?: string
  items?: InvOtherInLine[]
  lines?: InvOtherInLine[]
  createdAt?: string
  auditedAt?: string | null
}

// --- 其他出库单 ---
export interface InvOtherOutLine {
  id?: string
  itemId: string
  itemCode?: string
  itemName?: string
  locationId?: string | null
  batchNo?: string
  serialNos?: string[]
  serialPoolId?: string | null
  serialCount?: number
  serialPreview?: string[]
  qty: string | number
  unitCost?: string | number | null
  amount?: string | number | null
  remark?: string
}

export interface InvOtherOutDoc {
  id: string
  billNo: string
  warehouseId: string
  whName?: string
  billDate?: string
  bizDate?: string
  reasonCode: string
  docStatus: string
  totalQty?: string | number
  totalAmount?: string | number | null
  remark?: string
  items?: InvOtherOutLine[]
  lines?: InvOtherOutLine[]
  createdAt?: string
  auditedAt?: string | null
}

// --- 调拨单 ---
export interface InvTransferLine {
  id?: string
  itemId: string
  itemCode?: string
  itemName?: string
  fromLocationId?: string | null
  toLocationId?: string | null
  batchNo?: string
  serialNos?: string[]
  serialPoolId?: string | null
  serialCount?: number
  serialPreview?: string[]
  qty: string | number
  unitCost?: string | number | null
  amount?: string | number | null
  remark?: string
}

export interface InvTransferDoc {
  id: string
  billNo: string
  transferMode: 'one_step' | 'two_step' | string
  fromWhId?: string
  fromWarehouseId?: string
  fromWhName?: string
  toWhId?: string
  toWarehouseId?: string
  toWhName?: string
  billDate?: string
  bizDate?: string
  docStatus: string
  inStatus?: string
  execStatus?: string
  totalQty?: string | number
  totalAmount?: string | number | null
  remark?: string
  items?: InvTransferLine[]
  lines?: InvTransferLine[]
  createdAt?: string
  auditedAt?: string | null
  receivedAt?: string | null
}

// --- 盘点管理 ---
export interface InvCountPlan {
  id: string
  planNo: string
  planName?: string
  warehouseId: string
  whName?: string
  countType: string
  blindMode: boolean
  freezeStock: boolean
  filterConfig?: Record<string, any>
  status: string
  remark?: string
  createdAt?: string
  startedAt?: string | null
}

export interface InvCountItem {
  id: string
  countId?: string
  itemId: string
  itemCode?: string
  itemName?: string
  locationId?: string
  locCode?: string
  locName?: string
  batchId?: string
  batchNo?: string
  bookQty?: string | number | null
  firstQty?: string | number | null
  recountQty?: string | number | null
  finalQty?: string | number | null
  diffQty?: string | number | null
  unitCost?: string | number | null
  diffAmount?: string | number | null
  exceedThreshold?: boolean
  serialNos?: string[]
  serialPoolId?: string | null
  serialCount?: number
  serialPreview?: string[]
  remark?: string
}

export interface InvCountDoc {
  id: string
  billNo: string
  planId: string
  planNo?: string
  warehouseId: string
  whName?: string
  countType?: string
  blindMode: boolean
  freezeStock: boolean
  status: string
  snapshotAt?: string
  items?: InvCountItem[]
  createdAt?: string
}

export interface InvCountDiffItem {
  id: string
  itemId: string
  itemCode?: string
  itemName?: string
  locationId?: string
  batchNo?: string
  direction?: string
  bookQty: string | number
  actualQty: string | number
  diffQty: string | number
  unitCost?: string | number | null
  diffAmount?: string | number | null
  serialNos?: string
  serialPoolId?: string | null
  serialCount?: number
  serialPreview?: string[]
  remark?: string
}

export interface InvCountDiffDoc {
  id: string
  billNo: string
  countId: string
  countBillNo?: string
  planId?: string
  warehouseId: string
  whName?: string
  docStatus: string
  gainQty?: string | number
  lossQty?: string | number
  netAmount?: string | number | null
  remark?: string
  items?: InvCountDiffItem[]
  createdAt?: string
  auditedAt?: string | null
}

// --- 库存预警 ---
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

// --- 收发存汇总 ---
export interface InvSummaryRow {
  warehouseId: string
  whCode?: string
  whName?: string
  itemId: string
  itemCode?: string
  itemName?: string
  spec?: string
  unitName?: string
  beginQty: string | number
  beginAmount?: string | number | null
  inQty: string | number
  inAmount?: string | number | null
  outQty: string | number
  outAmount?: string | number | null
  endQty: string | number
  endAmount?: string | number | null
  avgCost?: string | number | null
}

// ==================== API 接口 ====================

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

// 1. 实时库存与供需推演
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

// 2. 库存流水
export const listLedgers = (params?: {
  warehouseId?: string
  locationId?: string
  itemId?: string
  batchId?: string
  billType?: string
  billNo?: string
  direction?: string
  dateFrom?: string
  dateTo?: string
  page?: number
  pageSize?: number
}) => request<PageResult<LedgerView>>({ url: '/inv/ledgers', method: 'GET', params })

// 3. 批次与序列号
export const listBatches = (params?: {
  itemId?: string
  batchNo?: string
  status?: string
  page?: number
  pageSize?: number
}) => request<PageResult<InvBatch>>({ url: '/inv/batches', method: 'GET', params })

export const listSerials = (params?: {
  warehouseId?: string
  itemId?: string
  serialNo?: string
  status?: string
  page?: number
  pageSize?: number
}) => request<PageResult<InvSerial>>({ url: '/inv/serials', method: 'GET', params })

export const getSerialTrace = (serialNo: string) =>
  request<SerialTraceResp>({
    url: `/inv/serials/${encodeURIComponent(serialNo)}/trace`,
    method: 'GET',
  })

// 4. 期初库存单
export const listInitDocs = (params?: {
  warehouseId?: string
  billNo?: string
  docStatus?: string
  page?: number
  pageSize?: number
}) => request<PageResult<InvInitDoc>>({ url: '/inv/init', method: 'GET', params })

export const getInitDoc = (id: string) =>
  request<InvInitDoc>({ url: `/inv/init/${id}`, method: 'GET' })

export const createInitDoc = (data: Record<string, any>) =>
  request<InvInitDoc>({ url: '/inv/init', method: 'POST', data })

export const updateInitDoc = (id: string, data: Record<string, any>) =>
  request<InvInitDoc>({ url: `/inv/init/${id}`, method: 'PUT', data })

export const deleteInitDoc = (id: string) =>
  request<void>({ url: `/inv/init/${id}`, method: 'DELETE' })

export const auditInitDoc = (id: string) =>
  request<void>({ url: `/inv/init/${id}/audit`, method: 'POST' })

export const unauditInitDoc = (id: string) =>
  request<void>({ url: `/inv/init/${id}/unaudit`, method: 'POST' })

// 5. 其他入库单
export const listOtherInDocs = (params?: {
  warehouseId?: string
  billNo?: string
  reasonCode?: string
  docStatus?: string
  page?: number
  pageSize?: number
}) => request<PageResult<InvOtherInDoc>>({ url: '/inv/other-in', method: 'GET', params })

export const getOtherInDoc = (id: string) =>
  request<InvOtherInDoc>({ url: `/inv/other-in/${id}`, method: 'GET' })

export const createOtherInDoc = (data: Record<string, any>) =>
  request<InvOtherInDoc>({ url: '/inv/other-in', method: 'POST', data })

export const updateOtherInDoc = (id: string, data: Record<string, any>) =>
  request<InvOtherInDoc>({ url: `/inv/other-in/${id}`, method: 'PUT', data })

export const deleteOtherInDoc = (id: string) =>
  request<void>({ url: `/inv/other-in/${id}`, method: 'DELETE' })

export const auditOtherInDoc = (id: string) =>
  request<void>({ url: `/inv/other-in/${id}/audit`, method: 'POST' })

export const unauditOtherInDoc = (id: string) =>
  request<void>({ url: `/inv/other-in/${id}/unaudit`, method: 'POST' })

// 6. 其他出库单
export const listOtherOutDocs = (params?: {
  warehouseId?: string
  billNo?: string
  reasonCode?: string
  docStatus?: string
  page?: number
  pageSize?: number
}) => request<PageResult<InvOtherOutDoc>>({ url: '/inv/other-out', method: 'GET', params })

export const getOtherOutDoc = (id: string) =>
  request<InvOtherOutDoc>({ url: `/inv/other-out/${id}`, method: 'GET' })

export const createOtherOutDoc = (data: Record<string, any>) =>
  request<InvOtherOutDoc>({ url: '/inv/other-out', method: 'POST', data })

export const updateOtherOutDoc = (id: string, data: Record<string, any>) =>
  request<InvOtherOutDoc>({ url: `/inv/other-out/${id}`, method: 'PUT', data })

export const deleteOtherOutDoc = (id: string) =>
  request<void>({ url: `/inv/other-out/${id}`, method: 'DELETE' })

export const auditOtherOutDoc = (id: string) =>
  request<void>({ url: `/inv/other-out/${id}/audit`, method: 'POST' })

export const unauditOtherOutDoc = (id: string) =>
  request<void>({ url: `/inv/other-out/${id}/unaudit`, method: 'POST' })

// 7. 调拨单
export const listTransfers = (params?: {
  fromWarehouseId?: string
  toWarehouseId?: string
  transferMode?: string
  billNo?: string
  docStatus?: string
  page?: number
  pageSize?: number
}) => request<PageResult<InvTransferDoc>>({ url: '/inv/transfers', method: 'GET', params })

export const getTransfer = (id: string) =>
  request<InvTransferDoc>({ url: `/inv/transfers/${id}`, method: 'GET' })

export const createTransfer = (data: Record<string, any>) =>
  request<InvTransferDoc>({ url: '/inv/transfers', method: 'POST', data })

export const updateTransfer = (id: string, data: Record<string, any>) =>
  request<InvTransferDoc>({ url: `/inv/transfers/${id}`, method: 'PUT', data })

export const deleteTransfer = (id: string) =>
  request<void>({ url: `/inv/transfers/${id}`, method: 'DELETE' })

export const auditTransfer = (id: string) =>
  request<void>({ url: `/inv/transfers/${id}/audit`, method: 'POST' })

export const receiveTransfer = (id: string) =>
  request<void>({ url: `/inv/transfers/${id}/receive`, method: 'POST' })

export const unauditTransfer = (id: string) =>
  request<void>({ url: `/inv/transfers/${id}/unaudit`, method: 'POST' })

// 8. 盘点管理
export const listCountPlans = (params?: {
  warehouseId?: string
  countType?: string
  status?: string
  page?: number
  pageSize?: number
}) => request<PageResult<InvCountPlan>>({ url: '/inv/count-plans', method: 'GET', params })

export const getCountPlan = (id: string) =>
  request<InvCountPlan>({ url: `/inv/count-plans/${id}`, method: 'GET' })

export const createCountPlan = (data: Record<string, any>) =>
  request<InvCountPlan>({ url: '/inv/count-plans', method: 'POST', data })

export const startCountPlan = (id: string) =>
  request<InvCountDoc>({ url: `/inv/count-plans/${id}/start`, method: 'POST' })

export const listCounts = (params?: {
  warehouseId?: string
  status?: string
  billNo?: string
  page?: number
  pageSize?: number
}) => request<PageResult<InvCountDoc>>({ url: '/inv/counts', method: 'GET', params })

export const getCount = (id: string) =>
  request<InvCountDoc>({ url: `/inv/counts/${id}`, method: 'GET' })

export const updateCountItems = (
  id: string,
  items: {
    id: string
    firstQty?: string | number | null
    recountQty?: string | number | null
    serialNos?: string[]
    serialPoolId?: string | null
    remark?: string
  }[],
) => request<void>({ url: `/inv/counts/${id}/items`, method: 'PUT', data: { items } })

export const generateCountDiff = (id: string) =>
  request<InvCountDiffDoc>({ url: `/inv/counts/${id}/generate-diff`, method: 'POST' })

export const listCountDiffs = (params?: {
  warehouseId?: string
  docStatus?: string
  billNo?: string
  page?: number
  pageSize?: number
}) => request<PageResult<InvCountDiffDoc>>({ url: '/inv/count-diffs', method: 'GET', params })

export const getCountDiff = (id: string) =>
  request<InvCountDiffDoc>({ url: `/inv/count-diffs/${id}`, method: 'GET' })

export const auditCountDiff = (id: string) =>
  request<void>({ url: `/inv/count-diffs/${id}/audit`, method: 'POST' })

// 9. 收发存汇总
export const getSummary = (params: {
  year: number
  month: number
  warehouseId?: string
  itemId?: string
}) =>
  request<InvSummaryRow[] | PageResult<InvSummaryRow>>({
    url: '/inv/summary',
    method: 'GET',
    params,
  })

// 10. 单据序列号池（支持 10w+ 批量录入、文件导入、分页检索、预校验与出库挑号）
export interface SerialPoolListResp {
  poolId: string
  list: string[]
  total: number
  poolTotal: number
  preview: string[]
  page: number
  pageSize: number
}

export interface SerialPoolMutateResp {
  poolId: string
  added: number
  duplicates: number
  conflicts?: number
  conflictPreview?: string[]
  invalid: number
  total: number
  preview: string[]
}

export interface InStockSerialOption {
  serialNo: string
  batchId: string
  locationId: string
  createdAt: string
}

export interface SerialValidationIssue {
  serialNo: string
  reason: string
}

export interface ValidateSerialPoolResp {
  valid: boolean
  total: number
  errorCount: number
  errors: SerialValidationIssue[]
}

export const listSerialPool = (
  poolId: string,
  params?: { keyword?: string; page?: number; pageSize?: number },
) =>
  request<SerialPoolListResp>({
    url: `/inv/serial-pools/${poolId}`,
    method: 'GET',
    params,
  })

export const appendSerialPool = (
  poolId: string,
  data: { serialNos?: string[]; text?: string; excludePoolIds?: string[] },
) =>
  request<SerialPoolMutateResp>({
    url: `/inv/serial-pools/${poolId}/append`,
    method: 'POST',
    data,
  })

export const importSerialPool = (poolId: string, file: File, excludePoolIds?: string[]) => {
  const form = new FormData()
  form.append('file', file)
  if (excludePoolIds?.length) {
    form.append('excludePoolIds', excludePoolIds.join(','))
  }
  return request<SerialPoolMutateResp>({
    url: `/inv/serial-pools/${poolId}/import`,
    method: 'POST',
    data: form,
  })
}

export const listInStockSerialOptions = (params: {
  warehouseId?: string
  itemId?: string
  keyword?: string
  excludePoolId?: string
  excludePoolIds?: string[]
  page?: number
  pageSize?: number
}) => {
  const { excludePoolIds, ...rest } = params
  return request<PageResult<InStockSerialOption>>({
    url: '/inv/serial-pools/in-stock',
    method: 'GET',
    params: {
      ...rest,
      ...(excludePoolIds?.length ? { excludePoolIds: excludePoolIds.join(',') } : {}),
    },
  })
}

export const pickInStockSerials = (
  poolId: string,
  data: {
    warehouseId?: string
    itemId?: string
    keyword?: string
    count?: number
    serialNos?: string[]
    excludePoolIds?: string[]
  },
) =>
  request<SerialPoolMutateResp>({
    url: `/inv/serial-pools/${poolId}/pick-in-stock`,
    method: 'POST',
    data,
  })

export const validateSerialPool = (
  poolId: string,
  data: { direction: 'in' | 'out'; warehouseId?: string; itemId?: string; excludePoolIds?: string[] },
) =>
  request<ValidateSerialPoolResp>({
    url: `/inv/serial-pools/${poolId}/validate`,
    method: 'POST',
    data,
  })

export const removeSerialPoolItems = (
  poolId: string,
  data: { serialNos?: string[]; clearAll?: boolean },
) =>
  request<SerialPoolMutateResp>({
    url: `/inv/serial-pools/${poolId}/items`,
    method: 'DELETE',
    data,
  })

export const fetchSerialPoolCsvBlob = (poolId: string) =>
  request<Blob>({
    url: `/inv/serial-pools/${poolId}/export`,
    method: 'GET',
    responseType: 'blob',
  })

export interface BatchStockOption {
  batchNo: string
  availableQty: string | number
  qty: string | number
  mfgDate?: string
  expDate?: string
}

export interface SerialOption {
  serialNo: string
  batchNo?: string
  status: string
}

export const getInvBatchOptions = (params: { itemId: string; warehouseId?: string; keyword?: string }) =>
  request<BatchStockOption[]>({ url: '/inv/options/batches', method: 'GET', params })

export const getInvSerialOptions = (params: {
  itemId: string
  warehouseId?: string
  status?: string
  keyword?: string
}) => request<SerialOption[]>({ url: '/inv/options/serials', method: 'GET', params })
