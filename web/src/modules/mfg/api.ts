import { request } from '@/kernel/http'
import type { PageResult } from '@/kernel/composables/useTable'

export interface MfgOrderView {
  id: string
  billNo: string
  billDate: string
  itemId: string
  itemCode?: string
  itemName?: string
  spec?: string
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
  targetWhId?: string
  targetWhName?: string
  priority: number
  docStatus: string
  mfgStatus: string
  execStatus: string
  closed: boolean
  kittingRate: string
  shortageCount: number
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
  childItemId: string
  itemCode?: string
  itemName?: string
  spec?: string
  unitName?: string
  qtyPer: string
  scrapRate: string
  requiredQty: string
  reservedQty: string
  issuedQty: string
  shortageQty: string
  prQty: string
  supplyType: string
  onHandQty?: string
  availableQty?: string
  inTransitQty?: string
  pendingQty: string
  relatedDocs: BomRelatedDoc[]
  issueWhName?: string
  isKey: boolean
  isSubstituted: boolean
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
  shortageCount: number
  kittingRate: string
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

export const listMfgOrders = (params: Record<string, any>) =>
  request<PageResult<MfgOrderView>>({ url: '/mfg/orders', method: 'GET', params })

export const getMfgOrder = (id: string) =>
  request<MfgOrderDetailResp>({ url: `/mfg/orders/${id}`, method: 'GET' })

export const createMfgOrder = (data: Record<string, any>) =>
  request<MfgOrderDetailResp>({ url: '/mfg/orders', method: 'POST', data })

export const deleteMfgOrder = (id: string) =>
  request({ url: `/mfg/orders/${id}`, method: 'DELETE' })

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
  remark: string
  approvedAt?: string
  createdAt: string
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
  costUnitPrice?: string
  costAmount?: string
  remark: string
}

export interface MfgReceiptDetailResp extends MfgReceiptView {
  items: MfgReceiptItemView[]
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
