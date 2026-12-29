import { request } from '@/kernel/http'
import type { PageResult } from '@/kernel/composables/useTable'
import type { MfgReturnDetailResp } from './return'
import type { MfgReceiptDetailResp } from './receipt'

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
  warehouseName?: string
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

export interface MfgPickDetailResp extends MfgPickView {
  items: MfgPickItemView[]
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

export const pushReturnFromPick = (pickId: string) =>
  request<MfgReturnDetailResp>({ url: `/mfg/picks/${pickId}/push-return`, method: 'POST' })

export const pushReceiptFromPick = (pickId: string) =>
  request<MfgReceiptDetailResp>({ url: `/mfg/picks/${pickId}/push-receipt`, method: 'POST' })
