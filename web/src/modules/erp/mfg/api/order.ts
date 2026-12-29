import { request } from '@/kernel/http'
import type { PageResult } from '@/kernel/composables/useTable'
import type { MfgPickDetailResp } from './pick'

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
  trackMode?: string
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
  ownerName?: string | null
  deptId?: string | null
  priority: number
  docStatus: string
  wfInstanceId?: string | null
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

export const batchPushOrderToPicks = (orderId: string, data: Record<string, any>) =>
  request<{ bills: Array<{ id: string; billNo: string; docStatus: string; lineCount: number; totalQty: string | number }> }>({
    url: `/mfg/orders/${orderId}/batch-push-pick`,
    method: 'POST',
    data,
  })
