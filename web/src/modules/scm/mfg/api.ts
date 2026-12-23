import { request } from '@/kernel/http'
import type { PageResult } from '@/kernel/composables/useTable'

// ==================== 通用枚举与格式化工具 ====================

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

export const PICK_TYPE_OPTIONS: readonly OptionMeta[] = [
  { value: 'kit', label: '配套领料', tagType: 'primary' },
  { value: 'line', label: '按行领料', tagType: 'info' },
  { value: 'over', label: '超领', tagType: 'danger' },
]

export const RETURN_TYPE_OPTIONS: readonly OptionMeta[] = [
  { value: 'surplus', label: '余料退库', tagType: 'info' },
  { value: 'defect', label: '来料不良退库', tagType: 'danger' },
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

export function formatPrice(val?: string | number | null): string {
  if (val === null || val === undefined || val === '') return '-'
  const n = Number(val)
  if (Number.isNaN(n)) return String(val)
  if (n === 0) return '0.00'
  const s = n.toFixed(6).replace(/0+$/, '')
  const parts = s.split('.')
  if (!parts[1] || parts[1].length < 2) return n.toFixed(2)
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

export function todayStr(): string {
  return new Date().toISOString().slice(0, 10)
}

export function toSerialList(raw: unknown): string[] {
  if (Array.isArray(raw)) return raw.map((x) => String(x).trim()).filter(Boolean)
  if (typeof raw === 'string') {
    return raw
      .split(/[,，;；\n]/)
      .map((s) => s.trim())
      .filter(Boolean)
  }
  return []
}

export interface MfgOrderStockLine {
  orderBomId: string
  itemId: string
  needQty: string
  availableQty: string
  reservedQty: string
}

export interface MfgOrderView {
  id: string
  billNo: string
  billDate: string
  itemId: string
  itemCode?: string
  itemName?: string
  spec?: string
  unitId?: string
  unitName?: string
  bomId?: string
  bomVersion: string
  bomCoverFileId?: string
  planQty: string
  completedQty: string
  scrapQty: string
  planStartDate?: string
  planEndDate?: string
  planTrackNo: string
  srcType?: string
  srcId?: string | null
  srcLineId?: string | null
  targetWhId?: string
  targetWhName?: string
  ownerId?: string | null
  deptId?: string | null
  priority: number
  docStatus: string
  mfgStatus: string
  execStatus: string
  closed: boolean
  /** 统一状态（只读投影） */
  status?: string
  statusLabel?: string
  statusTag?: string
  closeReason?: string
  sourceChannel?: string
  stockLines?: MfgOrderStockLine[]
  estMaterialCost?: string
  estLaborCost?: string
  estOverheadCost?: string
  estTotalCost?: string
  estUnitCost?: string
  actualMaterialCost?: string
  actualLaborCost?: string
  actualOverheadCost?: string
  actualTotalCost?: string
  actualReceiptCost?: string
  remark: string
  remainPickQty?: string | number
  deptName?: string | null
  createdByName?: string | null
  createdAt?: string | null
  updatedByName?: string | null
  updatedAt?: string | null
  approvedByName?: string | null
  approvedAt?: string | null
}

export interface BomRelatedDoc {
  docType: string
  docId: string
  billNo: string
  docStatus: string
  qty: string
  active: boolean
}

export interface MfgOrderBomView {
  id: string
  lineNo: number
  bomItemId?: string | null
  childItemId: string
  itemCode?: string
  itemName?: string
  spec?: string
  trackMode?: string
  unitId?: string
  unitName?: string
  qtyPer: string
  scrapRate: string
  requiredQty: string
  reservedQty: string
  issuedQty: string
  returnedQty?: string
  shortageQty: string
  prQty: string
  supplyType: string
  onHandQty?: string
  availableQty?: string
  inTransitQty?: string
  pendingQty: string
  relatedDocs: BomRelatedDoc[]
  issueWhId?: string | null
  issueWhName?: string
  isKey: boolean
  isSubstituted: boolean
  remark?: string
}

export interface ShortageLogView {
  id: string
  orderId: string
  orderBomId: string
  orderBillNo: string
  itemId: string
  itemCode?: string
  itemName?: string
  spec?: string
  unitName?: string
  planTrackNo: string
  requiredQty: string
  availableQty: string
  inTransitQty: string
  shortageQty: string
  prQty: string
  actionTaken: string
  prId?: string
  prBillNo: string
  estAmount?: string
  estAmountWithTax?: string
  notified: boolean
  resolved: boolean
  createdAt: string
}

export interface MfgOrderDetailResp extends MfgOrderView {
  boms: MfgOrderBomView[]
  shortages: ShortageLogView[]
}

export interface SubstituteCandidate {
  orderBomId: string
  mainItemId: string
  mainItemCode: string
  mainItemName: string
  shortageQty: string
  subItemId: string
  subItemCode: string
  subItemName: string
  subSpec: string
  subUnitName: string
  conversionRate: string
  subRequiredQty: string
  subAvailable: string
  priority: number
}

export interface MfgPreviewResp {
  itemId: string
  itemCode: string
  itemName: string
  bomCode?: string
  bomVersion?: string
  planQty: string
  totalMaterialCount: number
  readyMaterialCount: number
  maxBuildableQty: string
  materialCostExclTax?: string
  materialCostInclTax?: string
  estLaborCost?: string
  estOverheadCost?: string
  estTotalCost?: string
  estUnitCost?: string
  estDeliveryDate: string
  maxPurLeadDays: number
  prodLeadDays: number
  alerts: Array<{ level: string; message: string }>
}

export interface MfgOrgUser {
  id: string
  deptId?: string | null
  deptName?: string
  username: string
  nickname: string
}

export interface MfgOrgDept {
  id: string
  parentId?: string | null
  name: string
}

export interface MfgItemOption {
  id: string
  itemCode: string
  itemName: string
  spec?: string
  model?: string
  itemType: string
  supplyType: string
  categoryId?: string | null
  baseUnitId: string
  trackMode: string
  defaultWhId?: string | null
}

export interface MfgWarehouseOption {
  id: string
  whCode: string
  whName: string
  whType: string
  managerId?: string | null
  allowNegative: boolean
  enableLocation: boolean
  status: string
}

export interface MfgLocationOption {
  id: string
  warehouseId: string
  locCode: string
  locName: string
}

export interface MfgOrgOptions {
  users: MfgOrgUser[]
  depts: MfgOrgDept[]
  items: MfgItemOption[]
  warehouses: MfgWarehouseOption[]
  locations: MfgLocationOption[]
}

export interface MfgOrderOption {
  id: string
  billNo: string
  itemId: string
  itemCode: string
  itemName: string
  unitId: string
  planQty: string | number
  completedQty: string | number
  docStatus: string
  mfgStatus: string
  targetWhId?: string
  planTrackNo?: string
}

export const listMfgOrgOptions = () =>
  request<MfgOrgOptions>({ url: '/mfg/org-options', method: 'GET' })

export const listMfgBomOptions = (itemId: string) =>
  request<import('@/modules/mdm/api').MdmBom[]>({ url: `/mfg/bom-options/${itemId}`, method: 'GET' })

export const listMfgOrderOptions = (params?: { keyword?: string; mfgStatus?: string }) =>
  request<MfgOrderOption[]>({ url: '/mfg/order-options', method: 'GET', params })

export const listMfgOrders = (params: Record<string, any>) =>
  request<PageResult<MfgOrderView>>({ url: '/mfg/orders', method: 'GET', params })

export const getMfgOrder = (id: string) =>
  request<MfgOrderDetailResp>({ url: `/mfg/orders/${id}`, method: 'GET' })

export const createMfgOrder = (data: Record<string, any>) =>
  request<MfgOrderDetailResp>({ url: '/mfg/orders', method: 'POST', data })

export const updateMfgOrder = (id: string, data: Record<string, any>) =>
  request<MfgOrderDetailResp>({ url: `/mfg/orders/${id}`, method: 'PUT', data })

export const deleteMfgOrder = (id: string) =>
  request({ url: `/mfg/orders/${id}`, method: 'DELETE' })

export const submitMfgOrder = (id: string, comment?: string) =>
  request<MfgOrderDetailResp>({ url: `/mfg/orders/${id}/submit`, method: 'POST', data: { comment } })

export const auditMfgOrder = (id: string) =>
  request<MfgOrderDetailResp>({ url: `/mfg/orders/${id}/audit`, method: 'POST' })

export const unauditMfgOrder = (id: string) =>
  request<MfgOrderDetailResp>({ url: `/mfg/orders/${id}/unaudit`, method: 'POST' })

export const releaseMfgOrder = (id: string) =>
  request<any>({ url: `/mfg/orders/${id}/release`, method: 'POST' })

export const unreleaseMfgOrder = (id: string) =>
  request<MfgOrderDetailResp>({ url: `/mfg/orders/${id}/unrelease`, method: 'POST' })

export const reReserveMfgOrder = (id: string) =>
  request<any>({ url: `/mfg/orders/${id}/re-reserve`, method: 'POST' })

export const listMfgSubstitutes = (id: string) =>
  request<SubstituteCandidate[]>({ url: `/mfg/orders/${id}/substitutes`, method: 'GET' })

export const applyMfgSubstitute = (id: string, data: { orderBomId: string; subItemId: string }) =>
  request<MfgOrderDetailResp>({ url: `/mfg/orders/${id}/substitute`, method: 'POST', data })

export const closeMfgOrder = (
  id: string,
  payload: { reason?: string; actualLaborCost?: string; actualOverheadCost?: string } = {},
) => request<MfgOrderDetailResp>({ url: `/mfg/orders/${id}/close`, method: 'POST', data: payload })

export const triggerShortagePr = (orderId: string, orderBomIds?: string[]) =>
  request<any>({ url: `/mfg/orders/${orderId}/trigger-shortage-pr`, method: 'POST', data: { orderBomIds: orderBomIds || [] } })

export const createSubOrderFromShortage = (orderId: string, orderBomId: string) =>
  request<any>({ url: `/mfg/orders/${orderId}/shortage-mo`, method: 'POST', data: { orderBomId } })

export const pushPickFromOrder = (orderId: string) =>
  request<MfgPickDetailResp>({ url: `/mfg/orders/${orderId}/push-pick`, method: 'POST' })

export const pushReturnFromPick = (pickId: string) =>
  request<MfgReturnDetailResp>({ url: `/mfg/picks/${pickId}/push-return`, method: 'POST' })

export const pushReceiptFromPick = (pickId: string) =>
  request<MfgReceiptDetailResp>({ url: `/mfg/picks/${pickId}/push-receipt`, method: 'POST' })

// ==================== WP-17：领料 / 退料 / 完工入库 / 成本差异 ====================

export interface KitPickSuggestion {
  orderBomId: string
  itemId: string
  itemCode: string
  itemName: string
  spec: string
  trackMode?: string
  unitId: string
  unitName: string
  warehouseId?: string
  requiredQty: string
  issuedQty: string
  remainingQty: string
  suggestQty: string
}

export interface MfgPickView {
  id: string
  billNo: string
  billDate: string
  orderId: string
  orderBillNo: string
  warehouseId?: string
  pickType: string
  kitQty: string
  isOverPick: boolean
  overReason: string
  planTrackNo: string
  docStatus: string
  postSeq: number
  totalQty: string
  totalCostAmount?: string
  remainReturnQty?: string | number
  remainReceiptQty?: string | number
  remark: string
  approvedAt?: string
  createdAt: string
  /** 是否允许反审核（后端按下游单据、已审核入库单、工单状态等实时计算） */
  canUnaudit?: boolean
  unauditBlockedReason?: string
}

export interface MfgPickItemView {
  id: string
  pickId: string
  lineNo: number
  orderId: string
  orderBomId?: string
  itemId: string
  itemCode?: string
  itemName?: string
  spec?: string
  trackMode?: string
  unitId: string
  unitName?: string
  qty: string
  baseQty: string
  overQty: string
  warehouseId: string
  warehouseName?: string
  locationId?: string
  batchNo: string
  serialNos: string
  serialPoolId?: string | null
  serialCount?: number
  serialPreview?: string[]
  costUnitPrice?: string
  costAmount?: string
  remark: string
}

export interface MfgPickDetailResp extends MfgPickView {
  items: MfgPickItemView[]
}

export interface MfgReturnView {
  id: string
  billNo: string
  billDate: string
  orderId: string
  orderBillNo: string
  warehouseId?: string
  returnType: string
  returnReason: string
  planTrackNo: string
  docStatus: string
  postSeq: number
  totalQty: string
  totalCostAmount?: string
  remark: string
  approvedAt?: string
  createdAt: string
  canUnaudit?: boolean
  unauditBlockedReason?: string
}

export interface MfgReturnItemView {
  id: string
  returnId: string
  lineNo: number
  orderId: string
  orderBomId?: string
  itemId: string
  itemCode?: string
  itemName?: string
  spec?: string
  trackMode?: string
  unitId: string
  unitName?: string
  qty: string
  baseQty: string
  warehouseId: string
  warehouseName?: string
  locationId?: string
  batchNo: string
  serialNos?: string[]
  serialPoolId?: string | null
  serialCount?: number
  serialPreview?: string[]
  costUnitPrice?: string
  costAmount?: string
  remark: string
}

export interface MfgReturnDetailResp extends MfgReturnView {
  items: MfgReturnItemView[]
}

export interface MfgReceiptView {
  id: string
  billNo: string
  billDate: string
  orderId: string
  orderBillNo: string
  warehouseId?: string
  planTrackNo: string
  docStatus: string
  postSeq: number
  totalGoodQty: string
  totalScrapQty: string
  totalCostAmount?: string
  remark: string
  approvedAt?: string
  createdAt: string
  canUnaudit?: boolean
  unauditBlockedReason?: string
}

export interface MfgReceiptItemView {
  id: string
  receiptId: string
  lineNo: number
  orderId: string
  itemId: string
  itemCode?: string
  itemName?: string
  spec?: string
  trackMode?: string
  unitId: string
  unitName?: string
  goodQty: string
  scrapQty: string
  warehouseId: string
  warehouseName?: string
  locationId?: string
  batchNo: string
  serialNos: string
  serialPoolId?: string | null
  serialCount?: number
  serialPreview?: string[]
  costUnitPrice?: string
  costAmount?: string
  remark: string
}

export interface MfgReceiptDetailResp extends MfgReceiptView {
  items: MfgReceiptItemView[]
}

export interface ReceiptMaterialMatchLine {
  orderBomId: string
  lineNo: number
  childItemId: string
  itemCode?: string
  itemName?: string
  spec?: string
  unitId: string
  unitName?: string
  qtyPer: string
  requiredQty: string
  issuedQty: string
  returnedQty: string
  netIssuedQty: string
  consumedQty: string
  availablePickQty: string
  needQty: string
  shortageQty: string
  satisfied: boolean
}

export interface ReceiptMaterialMatchResp {
  orderId: string
  orderBillNo: string
  planQty: string
  completedQty: string
  pendingGoodQty: string
  incomingGoodQty: string
  hasBom: boolean
  maxReceivableQty: string
  satisfied: boolean
  lines: ReceiptMaterialMatchLine[]
}

export interface MfgCostVarianceView {
  id: string
  orderId: string
  orderBillNo: string
  itemId: string
  itemCode?: string
  itemName?: string
  planQty: string
  completedQty: string
  estTotalCost?: string
  actualMaterialCost?: string
  actualLaborCost?: string
  actualOverheadCost?: string
  actualTotalCost?: string
  receiptCostAmount?: string
  varianceAmount?: string
  materialVariance?: string
  laborVariance?: string
  overheadVariance?: string
  closedAt: string
  remark: string
}

export const suggestKitPick = (orderId: string, kitQty: string) =>
  request<KitPickSuggestion[]>({ url: `/mfg/orders/${orderId}/kit-pick-suggest`, method: 'GET', params: { kitQty } })

export const listMfgPicks = (params: Record<string, any>) =>
  request<PageResult<MfgPickView>>({ url: '/mfg/picks', method: 'GET', params })

export const createMfgPick = (data: Record<string, any>) =>
  request<any>({ url: '/mfg/picks', method: 'POST', data })

export const getMfgPick = (id: string) =>
  request<MfgPickDetailResp>({ url: `/mfg/picks/${id}`, method: 'GET' })

export const updateMfgPick = (id: string, data: Record<string, any>) =>
  request<MfgPickDetailResp>({ url: `/mfg/picks/${id}`, method: 'PUT', data })

export const deleteMfgPick = (id: string) =>
  request({ url: `/mfg/picks/${id}`, method: 'DELETE' })

export const auditMfgPick = (id: string) =>
  request<any>({ url: `/mfg/picks/${id}/audit`, method: 'POST' })

export const unauditMfgPick = (id: string) =>
  request<any>({ url: `/mfg/picks/${id}/unaudit`, method: 'POST' })

export const listMfgReturns = (params: Record<string, any>) =>
  request<PageResult<MfgReturnView>>({ url: '/mfg/returns', method: 'GET', params })

export const createMfgReturn = (data: Record<string, any>) =>
  request<any>({ url: '/mfg/returns', method: 'POST', data })

export const getMfgReturn = (id: string) =>
  request<MfgReturnDetailResp>({ url: `/mfg/returns/${id}`, method: 'GET' })

export const updateMfgReturn = (id: string, data: Record<string, any>) =>
  request<MfgReturnDetailResp>({ url: `/mfg/returns/${id}`, method: 'PUT', data })

export const deleteMfgReturn = (id: string) =>
  request({ url: `/mfg/returns/${id}`, method: 'DELETE' })

export const auditMfgReturn = (id: string) =>
  request<any>({ url: `/mfg/returns/${id}/audit`, method: 'POST' })

export const unauditMfgReturn = (id: string) =>
  request<any>({ url: `/mfg/returns/${id}/unaudit`, method: 'POST' })

export const listMfgReceipts = (params: Record<string, any>) =>
  request<PageResult<MfgReceiptView>>({ url: '/mfg/receipts', method: 'GET', params })

export const getMfgReceiptMaterialMatch = (params: {
  orderId: string
  goodQty?: string
  excludeReceiptId?: string
}) =>
  request<ReceiptMaterialMatchResp>({ url: '/mfg/receipts/material-match', method: 'GET', params })

export const createMfgReceipt = (data: Record<string, any>) =>
  request<any>({ url: '/mfg/receipts', method: 'POST', data })

export const getMfgReceipt = (id: string) =>
  request<MfgReceiptDetailResp>({ url: `/mfg/receipts/${id}`, method: 'GET' })

export const updateMfgReceipt = (id: string, data: Record<string, any>) =>
  request<MfgReceiptDetailResp>({ url: `/mfg/receipts/${id}`, method: 'PUT', data })

export const deleteMfgReceipt = (id: string) =>
  request({ url: `/mfg/receipts/${id}`, method: 'DELETE' })

export const auditMfgReceipt = (id: string) =>
  request<any>({ url: `/mfg/receipts/${id}/audit`, method: 'POST' })

export const unauditMfgReceipt = (id: string) =>
  request<any>({ url: `/mfg/receipts/${id}/unaudit`, method: 'POST' })

export const listWarehousesSimple = () =>
  request<Array<{ id: string; whCode: string; whName: string }>>({ url: '/mdm/warehouses', method: 'GET' })

export interface PickStockBatchItem {
  warehouseId: string
  itemId: string
  batchId: string
  batchNo?: string
  expiryDate?: string
  onHandQty: string
  reservedQty: string
  availableQty: string
}

export interface PickBatchMasterItem {
  id: string
  itemId: string
  batchNo: string
  expiryDate?: string
  status: string
}

export interface PickSerialItem {
  id: string
  serialNo: string
  warehouseId: string
  itemId: string
  batchId?: string
  status: string
}

export const listInvStocksForPick = (params: { warehouseId?: string; itemId?: string; stockStatus?: string; onlyNonZero?: boolean; pageSize?: number }) =>
  request<PageResult<PickStockBatchItem>>({ url: '/inv/stocks', method: 'GET', params })

export const listInvBatchesForPick = (params: { itemId?: string; status?: string; pageSize?: number }) =>
  request<PageResult<PickBatchMasterItem>>({ url: '/inv/batches', method: 'GET', params })

export const listInvSerialsForPick = (params: { warehouseId?: string; itemId?: string; status?: string; pageSize?: number }) =>
  request<PageResult<PickSerialItem>>({ url: '/inv/serials', method: 'GET', params })

export const searchItems = (keyword = '') =>
  request<PageResult<{ id: string; itemCode: string; itemName: string; spec: string; baseUnitId: string; baseUnitName: string }>>({
    url: '/mdm/items',
    method: 'GET',
    params: { keyword, page: 1, pageSize: 100 },
  })

// ==================== 生产订单变更单 ====================

export interface MfgOrderChangeItem {
  id?: string
  lineNo?: number
  changeType: 'modify' | 'add' | string
  orderBomId?: string | null
  childItemId: string
  childItemCode?: string
  childItemName?: string
  spec?: string
  unitId: string
  unitName?: string
  oldRequiredQty?: string | number
  newRequiredQty: string | number
  issuedQty?: string | number
  oldIssueWhId?: string | null
  newIssueWhId?: string | null
  remark?: string
}

export interface MfgOrderChange {
  id: string
  billNo: string
  billDate: string
  orderId: string
  orderBillNo: string
  itemId: string
  itemCode?: string
  itemName?: string
  changeSeq: number
  changeReason: string
  docStatus: string
  oldPlanQty: string | number
  newPlanQty: string | number
  completedQty: string | number
  oldPlanStartDate?: string
  newPlanStartDate?: string
  oldPlanEndDate?: string
  newPlanEndDate?: string
  remark?: string
  approvedAt?: string | null
  createdAt?: string
  items?: MfgOrderChangeItem[]
}

export const listMfgOrderChanges = (params?: Record<string, any>) =>
  request<PageResult<MfgOrderChange>>({ url: '/mfg/order-changes', method: 'GET', params })

export const getMfgOrderChange = (id: string) =>
  request<MfgOrderChange>({ url: `/mfg/order-changes/${id}`, method: 'GET' })

export const createMfgOrderChange = (data: Record<string, any>) =>
  request<MfgOrderChange>({ url: '/mfg/order-changes', method: 'POST', data })

export const deleteMfgOrderChange = (id: string) =>
  request<void>({ url: `/mfg/order-changes/${id}`, method: 'DELETE' })

export const auditMfgOrderChange = (id: string) =>
  request<MfgOrderChange>({ url: `/mfg/order-changes/${id}/audit`, method: 'POST' })
