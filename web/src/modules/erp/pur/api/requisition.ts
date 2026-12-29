import { request } from '@/kernel/http'
import type { PageResult } from '@/kernel/composables/useTable'
import type { PurOrder } from './order'
import type { PurRFQ } from './rfq'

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
  wfInstanceId?: string | null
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
  createdByName?: string
  updatedByName?: string
  approvedByName?: string
  createdAt?: string
  updatedAt?: string
  approvedAt?: string | null
}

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

export interface PurBatchPushBillSummary {
  id: string
  billNo: string
  docStatus: string
  supplierId?: string
  warehouseId?: string
  lineCount: number
  totalQty: string | number
}

export interface PurBatchPushResp {
  bills: PurBatchPushBillSummary[]
}

export const batchPushRequisitionsToOrders = (data: Record<string, any>) =>
  request<PurBatchPushResp>({ url: '/pur/requisitions/batch-push-po', method: 'POST', data })

export const pushRequisitionToRFQ = (id: string, data?: { title?: string; supplierIds?: string[] }) =>
  request<PurRFQ>({ url: `/pur/requisitions/${id}/push-rfq`, method: 'POST', data })
