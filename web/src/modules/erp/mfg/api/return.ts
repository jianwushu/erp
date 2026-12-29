import { request } from '@/kernel/http'
import type { PageResult } from '@/kernel/composables/useTable'

export interface MfgReturnView {
  id: string
  billNo: string
  billDate: string
  orderId: string
  orderBillNo: string
  warehouseId?: string
  warehouseName?: string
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
  locationName?: string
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
