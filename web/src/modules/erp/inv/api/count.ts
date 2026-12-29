import { request } from '@/kernel/http'
import type { PageResult } from '@/kernel/composables/useTable'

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
  countNo: string
  billNo?: string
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
  qty?: string | number
  bookQty: string | number
  actualQty: string | number
  diffQty: string | number
  unitCost?: string | number | null
  amount?: string | number | null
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
  countNo?: string
  countBillNo?: string
  planId?: string
  warehouseId: string
  whName?: string
  docStatus: string
  profitQty?: string | number
  gainQty?: string | number
  lossQty?: string | number
  profitAmount?: string | number | null
  lossAmount?: string | number | null
  netAmount?: string | number | null
  remark?: string
  items?: InvCountDiffItem[]
  createdAt?: string
  approvedAt?: string | null
  auditedAt?: string | null
}

export const listCountPlans = (params?: {
  warehouseId?: string
  countType?: string
  status?: string
  page?: number
  pageSize?: number
}) => request<PageResult<InvCountPlan>>({ url: '/inv/count-plans', method: 'GET', params })

export const createCountPlan = (data: Record<string, any>) =>
  request<InvCountPlan>({ url: '/inv/count-plans', method: 'POST', data })

export const startCountPlan = (id: string) =>
  request<InvCountDoc>({ url: `/inv/count-plans/${id}/start`, method: 'POST' })

export const cancelCountPlan = (id: string) =>
  request<InvCountPlan>({ url: `/inv/count-plans/${id}/cancel`, method: 'POST' })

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
