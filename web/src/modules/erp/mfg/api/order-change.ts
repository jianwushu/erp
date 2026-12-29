import { request } from '@/kernel/http'
import type { PageResult } from '@/kernel/composables/useTable'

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
  oldIssueWhName?: string
  newIssueWhId?: string | null
  newIssueWhName?: string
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
