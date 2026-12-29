import { request } from '@/kernel/http'
import type { PageResult } from '@/kernel/composables/useTable'
import type { PurReceive } from './receive'
import type { PurReceipt } from './receipt'

export interface PurOrderItem {
  id?: string
  orderId?: string
  lineNo?: number
  itemId: string
  itemCode?: string
  itemName?: string
  spec?: string
  unitId?: string
  unitName?: string
  qty: string | number
  baseQty?: string | number
  linkedQty?: string | number
  executedQty?: string | number
  returnedQty?: string | number
  price?: string | number | null
  taxRate: string | number
  priceWithTax?: string | number | null
  discountRate?: string | number
  amount?: string | number | null
  taxAmount?: string | number | null
  amountWithTax?: string | number | null
  baseAmount?: string | number | null
  baseAmountWithTax?: string | number | null
  priceSource?: string
  expectedDate?: string | null
  warehouseId?: string | null
  warehouseName?: string
  srcType?: string
  srcId?: string | null
  srcLineId?: string | null
  closed?: boolean
  /** 变更状态：none 原始 / add 新增 / modify 变更 / cancel 取消（取最新已审核变更单） */
  changeStatus?: string
  changeBillNo?: string
  changeSeq?: number
  changeAt?: string | null
  changeCount?: number
  remark?: string
}

export interface PurOrder {
  id: string
  billNo: string
  billDate: string
  supplierId: string
  supplierCode?: string
  supplierName?: string
  buyerId?: string | null
  buyerName?: string
  deptId?: string | null
  deptName?: string
  requesterId?: string | null
  requesterName?: string
  requesterDeptId?: string | null
  requesterDeptName?: string
  warehouseId?: string | null
  warehouseName?: string
  warehouseNames?: string[]
  currencyCode: string
  exchangeRate: string | number
  taxIncluded: boolean
  expectedDate?: string | null
  sourcePrId?: string | null
  sourcePrBillNo?: string
  sourceChannel: string
  docStatus: string
  wfInstanceId?: string | null
  execStatus: string
  closed: boolean
  /** 统一状态（只读投影） */
  status?: string
  statusLabel?: string
  statusTag?: string
  closeReason?: string
  totalQty: string | number
  totalAmount?: string | number | null
  totalTaxAmount?: string | number | null
  totalAmountWithTax?: string | number | null
  baseAmount?: string | number | null
  baseAmountWithTax?: string | number | null
  extraFee?: string | number | null
  estAmountWithTax?: string | number | null
  actualReceiptAmount?: string | number | null
  actualReceiptAmountWithTax?: string | number | null
  actualReturnAmount?: string | number | null
  actualReturnAmountWithTax?: string | number | null
  actualNetSpendWithTax?: string | number | null
  /** 是否被已审核的变更单反写过 */
  changed?: boolean
  lastChangeBillNo?: string
  lastChangeType?: string
  remainQty?: string | number
  remainStockQty?: string | number
  remark?: string
  items?: PurOrderItem[]
  createdByName?: string
  updatedByName?: string
  approvedByName?: string
  createdAt?: string
  updatedAt?: string
  approvedAt?: string | null
}

export const listOrders = (params?: {
  billNo?: string
  supplierId?: string
  requesterId?: string
  requesterDeptId?: string
  requesterKeyword?: string
  buyerId?: string
  docStatus?: string
  execStatus?: string
  status?: string
  closed?: boolean | ''
  page?: number
  pageSize?: number
}) => request<PageResult<PurOrder>>({ url: '/pur/orders', method: 'GET', params })

export const getOrder = (id: string) =>
  request<PurOrder>({ url: `/pur/orders/${id}`, method: 'GET' })

export const createOrder = (data: Record<string, any>) =>
  request<PurOrder>({ url: '/pur/orders', method: 'POST', data })

export const updateOrder = (id: string, data: Record<string, any>) =>
  request<PurOrder>({ url: `/pur/orders/${id}`, method: 'PUT', data })

export const deleteOrder = (id: string) =>
  request<void>({ url: `/pur/orders/${id}`, method: 'DELETE' })

export const submitOrder = (id: string, comment?: string) =>
  request<PurOrder>({ url: `/pur/orders/${id}/submit`, method: 'POST', data: { comment } })

export const unauditOrder = (id: string) =>
  request<PurOrder>({ url: `/pur/orders/${id}/unaudit`, method: 'POST' })

export const closeOrder = (id: string, data?: { reason?: string }) =>
  request<PurOrder>({ url: `/pur/orders/${id}/close`, method: 'POST', data })

export const reopenOrder = (id: string) =>
  request<PurOrder>({ url: `/pur/orders/${id}/reopen`, method: 'POST' })

export const pushOrderToReceive = (id: string, data: Record<string, any> = {}) =>
  request<PurReceive>({ url: `/pur/orders/${id}/push-receive`, method: 'POST', data })

export const pushOrderToReceipt = (id: string, data: Record<string, any>) =>
  request<PurReceipt>({ url: `/pur/orders/${id}/push-receipt`, method: 'POST', data })

export const batchPushOrdersToReceives = (data: Record<string, any>) =>
  request<{ bills: Array<{ id: string; billNo: string; docStatus: string; supplierId?: string; warehouseId?: string; lineCount: number; totalQty: string | number }> }>({
    url: '/pur/orders/batch-push-receive',
    method: 'POST',
    data,
  })

export const batchPushOrdersToReceipts = (data: Record<string, any>) =>
  request<{ bills: Array<{ id: string; billNo: string; docStatus: string; supplierId?: string; warehouseId?: string; lineCount: number; totalQty: string | number }> }>({
    url: '/pur/orders/batch-push-receipt',
    method: 'POST',
    data,
  })
