import { request } from '@/kernel/http'
import type { PageResult, SalAuditFields } from './common'
import type { SalOutbound } from './outbound'

export interface SalOrderItem {
  id?: string
  lineNo?: number
  itemId: string
  itemCode?: string
  itemName?: string
  spec?: string
  unitId: string
  unitName?: string
  qty: string
  baseQty?: string
  linkedQty?: string
  executedQty?: string
  returnedQty?: string
  reservedQty?: string
  price?: string
  taxRate: string
  priceWithTax?: string
  discountRate: string
  amount?: string
  amountWithTax?: string
  priceSource?: string
  floorPrice?: string
  belowFloor?: boolean
  expectedDate?: string | null
  warehouseId?: string | null
  srcType?: string
  srcId?: string | null
  srcLineId?: string | null
  closed?: boolean
  changeStatus?: string
  changeBillNo?: string
  changeSeq?: number
  changeAt?: string | null
  changeCount?: number
  remark?: string
}

export interface SalOrder extends SalAuditFields {
  id: string
  billNo: string
  billDate: string
  customerId: string
  customerCode?: string
  customerName?: string
  ownerId?: string | null
  ownerName?: string
  ownerDeptName?: string
  deptId?: string | null
  deptName?: string
  warehouseId?: string | null
  warehouseName?: string
  sourceQuoteId?: string | null
  sourceQuoteNo?: string
  planTrackNo?: string
  sourceChannel?: string
  currencyCode: string
  exchangeRate: string
  taxIncluded: boolean
  paymentTermId?: string | null
  paymentTermCode?: string
  paymentTermName?: string
  expectedDate?: string | null
  belowFloorPrice: boolean
  lowMargin: boolean
  reserved: boolean
  docStatus: string
  execStatus: string
  closed: boolean
  /** 统一状态（只读投影） */
  status?: string
  statusLabel?: string
  statusTag?: string
  closeReason?: string
  changed?: boolean
  lastChangeBillNo?: string
  lastChangeType?: string
  wfInstanceId?: string
  totalQty: string
  totalAmount?: string
  totalTaxAmount?: string
  totalAmountWithTax?: string
  baseAmount?: string
  baseAmountWithTax?: string
  estRevenue?: string
  estCost?: string
  estProfit?: string
  estMarginRate?: string
  actualOutRevenue?: string
  actualOutCost?: string
  actualReturnRevenue?: string
  actualReturnCost?: string
  actualNetRevenue?: string
  actualNetCost?: string
  actualNetProfit?: string
  profitVariance?: string
  remainQty?: string | number
  remark: string
  items?: SalOrderItem[]
}

export interface SalOrderStock {
  itemId: string
  warehouseId: string
  onHandQty: string
  reservedQty: string
  availableQty: string
  inTransitQty: string
}

export interface SalOrderStockOption {
  warehouseId: string
  whCode?: string
  whName?: string
  itemId: string
  itemCode?: string
  itemName?: string
  spec?: string
  unitName?: string
  onHandQty: string
  reservedQty: string
  availableQty: string
  inTransitQty: string
}

export const listOrders = (params?: Record<string, any>) =>
  request<PageResult<SalOrder>>({ url: '/sal/orders', method: 'GET', params })

/** 销售订单录单可用量查询（只读，遵循仓库权限） */
export const lookupOrderStock = (params: { itemId: string; warehouseId: string }) =>
  request<SalOrderStock>({ url: '/sal/order-stock', method: 'GET', params })

/** 销售订单批量可用量查询（只读，遵循仓库权限） */
export const lookupOrderStockBatch = (items: { itemId: string; warehouseId: string }[]) =>
  request<SalOrderStock[]>({ url: '/sal/order-stock/batch', method: 'POST', data: { items } })

/** 销售录单库存选择器（仓库+物料汇总，分页，不含成本字段） */
export const listOrderStockOptions = (params?: {
  keyword?: string
  warehouseId?: string
  itemId?: string
  onlyNonZero?: boolean
  page?: number
  pageSize?: number
}) => request<PageResult<SalOrderStockOption>>({ url: '/sal/order-stock/options', method: 'GET', params })

export const getOrder = (id: string) =>
  request<SalOrder>({ url: `/sal/orders/${id}`, method: 'GET' })

export const createOrder = (data: Record<string, any>) =>
  request<SalOrder>({ url: '/sal/orders', method: 'POST', data })

export const updateOrder = (id: string, data: Record<string, any>) =>
  request<SalOrder>({ url: `/sal/orders/${id}`, method: 'PUT', data })

export const deleteOrder = (id: string) =>
  request<void>({ url: `/sal/orders/${id}`, method: 'DELETE' })

export const submitOrder = (id: string) =>
  request<SalOrder>({ url: `/sal/orders/${id}/submit`, method: 'POST', data: {} })

export const unauditOrder = (id: string) =>
  request<SalOrder>({ url: `/sal/orders/${id}/unaudit`, method: 'POST' })

export const closeOrder = (id: string, reason = '') =>
  request<SalOrder>({ url: `/sal/orders/${id}/close`, method: 'POST', data: { reason } })

export const reopenOrder = (id: string) =>
  request<SalOrder>({ url: `/sal/orders/${id}/reopen`, method: 'POST' })

export const pushOrderToOutbound = (id: string, warehouseId?: string) =>
  request<SalOutbound>({
    url: `/sal/orders/${id}/push-outbound`,
    method: 'POST',
    data: warehouseId ? { warehouseId } : {},
  })

export interface SalBatchPushBillSummary {
  id: string
  billNo: string
  docStatus: string
  customerId?: string
  warehouseId?: string
  lineCount: number
  totalQty: string | number
}

export const batchPushOrdersToOutbounds = (data: Record<string, any>) =>
  request<{ bills: SalBatchPushBillSummary[] }>({
    url: '/sal/orders/batch-push-outbound',
    method: 'POST',
    data,
  })
