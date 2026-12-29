import { request } from '@/kernel/http'
import type { PageResult } from '@/kernel/composables/useTable'

export interface MfgReceiptView {
  id: string
  billNo: string
  billDate: string
  orderId: string
  orderBillNo: string
  warehouseId?: string
  warehouseName?: string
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
  locationName?: string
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
