import { request } from '@/kernel/http'

// ==================== 字典与通用工具 ====================

export interface OptionMeta {
  value: string
  label: string
  type?: 'info' | 'primary' | 'success' | 'warning' | 'danger'
}

export const DOC_STATUS_OPTIONS: OptionMeta[] = [
  { value: 'draft', label: '草稿', type: 'info' },
  { value: 'pending', label: '审批中', type: 'warning' },
  { value: 'rejected', label: '已驳回', type: 'danger' },
  { value: 'approved', label: '已审核', type: 'success' },
  { value: 'voided', label: '已作废', type: 'info' },
]

export const EXEC_STATUS_OPTIONS: OptionMeta[] = [
  { value: 'none', label: '未执行', type: 'info' },
  { value: 'partial', label: '部分执行', type: 'warning' },
  { value: 'done', label: '执行完毕', type: 'success' },
]

export const OPP_STAGE_OPTIONS: OptionMeta[] = [
  { value: 'lead', label: '线索(10%)', type: 'info' },
  { value: 'qualified', label: '需求确认(30%)', type: 'primary' },
  { value: 'proposal', label: '方案报价(50%)', type: 'warning' },
  { value: 'negotiation', label: '商务谈判(75%)', type: 'warning' },
  { value: 'won', label: '赢单(100%)', type: 'success' },
  { value: 'lost', label: '丢单(0%)', type: 'danger' },
]

export const PERIOD_TYPE_OPTIONS: OptionMeta[] = [
  { value: 'week', label: '周计划', type: 'info' },
  { value: 'month', label: '月计划', type: 'primary' },
  { value: 'quarter', label: '季计划', type: 'success' },
]

export const SHIP_STATUS_OPTIONS: OptionMeta[] = [
  { value: 'pending', label: '待发运', type: 'info' },
  { value: 'shipped', label: '在途', type: 'primary' },
  { value: 'delivered', label: '已签收', type: 'success' },
  { value: 'cancelled', label: '已取消', type: 'danger' },
]

export const RETURN_TYPE_OPTIONS: OptionMeta[] = [
  { value: 'good', label: '良品退货(普通仓)', type: 'success' },
  { value: 'defect', label: '不良品退货(不良仓)', type: 'danger' },
]

export const SOURCE_CHANNEL_OPTIONS: OptionMeta[] = [
  { value: 'manual', label: '人工录入', type: 'info' },
  { value: 'push', label: '上游下推', type: 'primary' },
  { value: 'import', label: 'Excel 导入', type: 'warning' },
  { value: 'mcp', label: 'AI/MCP', type: 'success' },
  { value: 'system', label: '系统自动', type: 'primary' },
]

export const PRICE_SOURCE_OPTIONS: OptionMeta[] = [
  { value: 'customer_price_list', label: '客户专属价目表', type: 'success' },
  { value: 'level_price_list', label: '客户等级价目表', type: 'primary' },
  { value: 'history_so', label: '历史订单价', type: 'warning' },
  { value: 'ref_price', label: '物料参考价', type: 'info' },
  { value: 'manual', label: '手工录入', type: 'info' },
]

export const COST_BASIS_OPTIONS: OptionMeta[] = [
  { value: 'avg', label: '库存移动均价' },
  { value: 'bom_rollup', label: 'BOM 卷算成本' },
  { value: 'price_list', label: '采购价目表' },
  { value: 'latest_pur', label: '最近采购价' },
  { value: 'standard', label: '参考采购价' },
]

export function metaOf(options: OptionMeta[], val?: string): OptionMeta {
  return options.find((o) => o.value === val) || { value: val || '', label: val || '-', type: 'info' }
}

export function todayStr(): string {
  return new Date().toISOString().slice(0, 10)
}

export function addDaysStr(days: number): string {
  const d = new Date()
  d.setDate(d.getDate() + days)
  return d.toISOString().slice(0, 10)
}

export function formatDate(v?: string | null): string {
  if (!v) return '-'
  return String(v).slice(0, 10)
}

export function formatMoney(v?: string | number | null): string {
  if (v === undefined || v === null || v === '') return '***'
  const n = Number(v)
  return Number.isFinite(n) ? n.toFixed(2) : String(v)
}

export function formatPrice(v?: string | number | null): string {
  if (v === undefined || v === null || v === '') return '***'
  const n = Number(v)
  return Number.isFinite(n) ? n.toFixed(4) : String(v)
}

export function formatQty(v?: string | number | null): string {
  if (v === undefined || v === null || v === '') return '0'
  const n = Number(v)
  return Number.isFinite(n) ? Number(n.toFixed(4)).toString() : String(v)
}

// ==================== 核心类型定义 ====================

export interface SalAuditFields {
  deptName?: string | null
  createdByName?: string | null
  createdAt?: string | null
  updatedByName?: string | null
  updatedAt?: string | null
  approvedByName?: string | null
  approvedAt?: string | null
}

export interface PageResult<T> {
  list: T[]
  total: number
  page: number
  pageSize: number
}

export interface SalPriceListItem {
  id?: string
  lineNo?: number
  itemId: string
  itemCode?: string
  itemName?: string
  spec?: string
  unitId: string
  unitName?: string
  minQty: string
  price?: string
  taxRate: string
  priceWithTax?: string
  floorPrice?: string
  floorPriceWithTax?: string
  closed?: boolean
  changeStatus?: string
  remark?: string
}

export interface SalPriceList extends SalAuditFields {
  id: string
  billNo: string
  name: string
  customerId?: string | null
  customerCode?: string
  customerName?: string
  priceLevel: string
  currencyCode: string
  taxIncluded: boolean
  effectiveFrom: string
  effectiveTo?: string | null
  docStatus: string
  closed?: boolean
  status?: string
  statusLabel?: string
  statusTag?: string
  closedBy?: string | null
  closedAt?: string | null
  closeReason?: string
  replacedFromId?: string | null
  changed?: boolean
  lastChangeBillNo?: string
  wfInstanceId?: string
  remark: string
  items?: SalPriceListItem[]
}

export interface SalOpportunityItem {
  id?: string
  lineNo?: number
  itemId: string
  itemCode?: string
  itemName?: string
  spec?: string
  unitId: string
  unitName?: string
  qty: string
  plannedQty?: string
  linkedQty?: string
  executedQty?: string
  estPrice?: string
  taxRate: string
  estPriceWithTax?: string
  estAmount?: string
  estAmountWithTax?: string
  expectedDate?: string | null
  remark?: string
}

export interface SalOpportunity {
  id: string
  billNo: string
  billDate: string
  title: string
  customerId: string
  customerName?: string
  stage: string
  winProb: string
  canPrePlan?: boolean
  expectedCloseDate?: string | null
  currencyCode: string
  exchangeRate: string
  taxIncluded: boolean
  planTrackNo?: string
  lossReason?: string
  totalQty: string
  totalAmount?: string
  totalAmountWithTax?: string
  weightedAmount?: string
  weightedAmountWithTax?: string
  estCost?: string
  estProfit?: string
  estMarginRate?: string
  execStatus: string
  closed: boolean
  remark: string
  items?: SalOpportunityItem[]
}

export interface SalForecastItem {
  id?: string
  lineNo?: number
  customerId?: string | null
  itemId: string
  itemCode?: string
  itemName?: string
  unitId: string
  unitName?: string
  qty: string
  consumedQty?: string
  remainingQty?: string
  targetPrice?: string
  taxRate: string
  targetPriceWithTax?: string
  estAmount?: string
  estAmountWithTax?: string
  expectedDate?: string | null
  remark?: string
}

export interface SalForecast {
  id: string
  billNo: string
  billDate: string
  title: string
  periodType: string
  periodStart: string
  periodEnd: string
  customerId?: string | null
  customerName?: string
  currencyCode: string
  exchangeRate: string
  taxIncluded: boolean
  docStatus: string
  execStatus: string
  closed: boolean
  totalQty: string
  totalAmount?: string
  totalAmountWithTax?: string
  remark: string
  items?: SalForecastItem[]
}

export interface SalQuotationItem {
  id?: string
  lineNo?: number
  itemId: string
  itemCode?: string
  itemName?: string
  unitId: string
  unitName?: string
  qty: string
  linkedQty?: string
  executedQty?: string
  price?: string
  taxRate: string
  priceWithTax?: string
  discountRate: string
  amount?: string
  amountWithTax?: string
  priceSource?: string
  floorPrice?: string
  belowFloor?: boolean
  deliveryDate?: string | null
  remark?: string
}

export interface SalQuotation extends SalAuditFields {
  id: string
  billNo: string
  billDate: string
  customerId: string
  customerName?: string
  ownerId?: string | null
  deptId?: string | null
  sourceOppId?: string | null
  sourceChannel?: string
  closeReason?: string
  wfInstanceId?: string
  quoteVersion: number
  validFrom: string
  validTo: string
  currencyCode: string
  exchangeRate: string
  taxIncluded: boolean
  belowFloorPrice: boolean
  lowMargin: boolean
  docStatus: string
  execStatus: string
  closed: boolean
  status?: string
  statusLabel?: string
  statusTag?: string
  totalQty: string
  totalAmount?: string
  totalAmountWithTax?: string
  estCost?: string
  estProfit?: string
  estMarginRate?: string
  remainQty?: string | number
  remark: string
  items?: SalQuotationItem[]
}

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
  customerName?: string
  ownerId?: string | null
  deptId?: string | null
  warehouseId?: string | null
  warehouseName?: string
  sourceQuoteId?: string | null
  sourceOppId?: string | null
  planTrackNo?: string
  sourceChannel?: string
  currencyCode: string
  exchangeRate: string
  taxIncluded: boolean
  paymentTermId?: string | null
  expectedDate?: string | null
  creditExceeded: boolean
  creditWarning?: string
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

export interface SalOutboundItem {
  id?: string
  lineNo?: number
  soId?: string | null
  soItemId?: string | null
  itemId: string
  itemCode?: string
  itemName?: string
  unitId: string
  unitName?: string
  qty: string
  linkedQty?: string
  returnedQty?: string
  warehouseId: string
  warehouseName?: string
  locationId?: string | null
  batchNo?: string
  serialNos?: string
  serialPoolId?: string | null
  serialCount?: number
  serialPreview?: string[]
  price?: string
  taxRate: string
  priceWithTax?: string
  amount?: string
  amountWithTax?: string
  costUnitPrice?: string
  costAmount?: string
  lineProfit?: string
  remark?: string
}

export interface SalOutbound extends SalAuditFields {
  id: string
  billNo: string
  billDate: string
  customerId: string
  customerName?: string
  warehouseId: string
  warehouseName?: string
  warehouseNames?: string[]
  orderId?: string | null
  orderBillNo?: string
  currencyCode: string
  exchangeRate: string
  taxIncluded: boolean
  sourceChannel?: string
  postSeq?: number
  docStatus: string
  execStatus: string
  status?: string
  statusLabel?: string
  statusTag?: string
  onTimeDelivery?: boolean | null
  wfInstanceId?: string
  totalQty: string
  totalAmount?: string
  totalAmountWithTax?: string
  totalCostAmount?: string
  actualProfit?: string
  actualMarginRate?: string
  remainQty?: string | number
  remark: string
  items?: SalOutboundItem[]
}

export interface SalShipment {
  id: string
  shipmentNo: string
  customerId: string
  customerName?: string
  outboundIds: string[]
  outboundNos: string
  carrier: string
  trackingNo: string
  shipStatus: string
  status?: string
  statusLabel?: string
  statusTag?: string
  shippedAt?: string | null
  deliveredAt?: string | null
  receiverName: string
  receiverPhone?: string
  shippingAddress: string
  freightAmount: string
  receiptNote: string
  remark: string
}

export interface SalReturnItem {
  id?: string
  lineNo?: number
  outboundId?: string | null
  outboundItemId?: string | null
  soId?: string | null
  soItemId?: string | null
  itemId: string
  itemCode?: string
  itemName?: string
  unitId: string
  unitName?: string
  qty: string
  warehouseId: string
  warehouseName?: string
  locationId?: string | null
  batchNo?: string
  serialNos?: string
  serialPoolId?: string | null
  serialCount?: number
  serialPreview?: string[]
  price?: string
  taxRate: string
  priceWithTax?: string
  amount?: string
  amountWithTax?: string
  costUnitPrice?: string
  costAmount?: string
  remark?: string
}

export interface SalReturn extends SalAuditFields {
  id: string
  billNo: string
  billDate: string
  customerId: string
  customerName?: string
  warehouseId: string
  warehouseName?: string
  warehouseNames?: string[]
  returnType: string
  outboundId?: string | null
  outboundBillNo?: string
  orderId?: string | null
  orderBillNo?: string
  currencyCode: string
  exchangeRate: string
  taxIncluded: boolean
  returnReason: string
  isQualityIssue: boolean
  sourceChannel?: string
  postSeq?: number
  wfInstanceId?: string
  docStatus: string
  status?: string
  statusLabel?: string
  statusTag?: string
  totalQty: string
  totalAmount?: string
  totalAmountWithTax?: string
  totalCostAmount?: string
  remark: string
  items?: SalReturnItem[]
}

export interface SalPreviewAlert {
  level: 'info' | 'warning' | 'error'
  message: string
}

export interface SalCreditCheck {
  customerId: string
  customerName?: string
  controlMode: string
  creditLimit: string
  openSoAmount?: string
  arBalance?: string
  usedCredit: string
  addAmount: string
  projectedUsed: string
  availableCredit: string
  exceeded: boolean
  exceededAmount: string
  message?: string
}

export interface SalPreviewLineResp {
  lineNo: number
  itemId: string
  itemCode?: string
  itemName?: string
  qty: string
  price?: string
  priceWithTax?: string
  revenue?: string
  revenueWithTax?: string
  floorPrice?: string
  belowFloor: boolean
  unitCost?: string
  estCost?: string
  costSource: string
  costMissing: boolean
  estGrossProfit?: string
  estGrossMargin?: string
  availableQty: string
  shortageQty: string
  stockStatus: string
}

export interface SalPreviewResp {
  costBasis: string
  revenue?: string
  taxAmount?: string
  revenueWithTax?: string
  estCost?: string
  estGrossProfit?: string
  estGrossMargin?: string
  minMarginRate: string
  belowFloorPrice: boolean
  lowMargin: boolean
  costMissingCount: number
  shortageLineCount: number
  credit?: SalCreditCheck
  lines: SalPreviewLineResp[]
  alerts: SalPreviewAlert[]
}

export interface SalPriceLookupResp {
  priceSource: string
  sourceBillNo?: string
  price?: string
  taxRate: string
  priceWithTax?: string
  floorPrice?: string
  floorPriceWithTax?: string
  currencyCode: string
}

export interface SalHistoryPriceItem {
  billNo: string
  billDate: string
  qty: string
  price?: string
  taxRate: string
  priceWithTax?: string
  amountWithTax?: string
  currencyCode: string
}

// ==================== API 请求函数 ====================

const get = <T>(url: string, params?: Record<string, any>) => request<T>({ url, method: 'GET', params })
const post = <T>(url: string, data?: Record<string, any>) => request<T>({ url, method: 'POST', data })
const put = <T>(url: string, data?: Record<string, any>) => request<T>({ url, method: 'PUT', data })
const del = <T = void>(url: string) => request<T>({ url, method: 'DELETE' })

// 取价 / 历史价
export const lookupSalesPrice = (data: { customerId: string; itemId: string; qty?: string; billDate?: string }) =>
  post<SalPriceLookupResp>('/sal/price-lookup', data)
export const getHistoryPrices = (params: { customerId: string; itemId: string; limit?: number }) =>
  get<SalHistoryPriceItem[]>('/sal/history-prices', params)

// 销售价目表（统一走提交审批，不支持反审核）
export const listPriceLists = (params?: Record<string, any>) => get<PageResult<SalPriceList>>('/sal/price-lists', params)
export const getPriceList = (id: string) => get<SalPriceList>(`/sal/price-lists/${id}`)
export const createPriceList = (data: Record<string, any>) => post<SalPriceList>('/sal/price-lists', data)
export const updatePriceList = (id: string, data: Record<string, any>) => put<SalPriceList>(`/sal/price-lists/${id}`, data)
export const deletePriceList = (id: string) => del(`/sal/price-lists/${id}`)
export const submitPriceList = (id: string) => post<SalPriceList>(`/sal/price-lists/${id}/submit`, {})
export const closePriceList = (id: string, reason = '', effectiveTo?: string) =>
  post<SalPriceList>(`/sal/price-lists/${id}/close`, effectiveTo ? { reason, effectiveTo } : { reason })

// 销售价目变更单
export interface SalPriceChangeItem {
  id?: string
  lineNo?: number
  changeType: 'modify' | 'add' | 'cancel' | string
  priceListItemId?: string | null
  itemId: string
  itemCode?: string
  itemName?: string
  spec?: string
  unitId: string
  unitName?: string
  minQty: string | number
  oldPrice?: string | number | null
  newPrice?: string | number | null
  oldTaxRate?: string | number
  newTaxRate?: string | number
  oldPriceWithTax?: string | number | null
  newPriceWithTax?: string | number | null
  oldFloorPrice?: string | number | null
  newFloorPrice?: string | number | null
  oldFloorPriceWithTax?: string | number | null
  newFloorPriceWithTax?: string | number | null
  oldClosed?: boolean
  newClosed?: boolean
  remark?: string
}

export interface SalPriceChange extends SalAuditFields {
  id: string
  billNo: string
  billDate: string
  priceListId: string
  priceListBillNo: string
  customerId?: string | null
  customerName?: string
  priceLevel: string
  currencyCode: string
  taxIncluded: boolean
  changeSeq: number
  changeReason: string
  docStatus: string
  status?: string
  statusLabel?: string
  statusTag?: string
  remark?: string
  items?: SalPriceChangeItem[]
}

export interface SalPriceLineChange {
  changeId: string
  changeBillNo: string
  changeSeq: number
  billDate: string
  changeReason: string
  changeType: string
  approvedAt?: string | null
  oldPrice?: string | null
  newPrice?: string | null
  oldPriceWithTax?: string | null
  newPriceWithTax?: string | null
  oldFloorPrice?: string | null
  newFloorPrice?: string | null
  oldFloorPriceWithTax?: string | null
  newFloorPriceWithTax?: string | null
  oldTaxRate: string
  newTaxRate: string
  oldClosed: boolean
  newClosed: boolean
  remark?: string
}

export const listPriceChanges = (params?: Record<string, any>) => get<PageResult<SalPriceChange>>('/sal/price-changes', params)
export const getPriceChange = (id: string) => get<SalPriceChange>(`/sal/price-changes/${id}`)
export const createPriceChange = (data: Record<string, any>) => post<SalPriceChange>('/sal/price-changes', data)
export const updatePriceChange = (id: string, data: Record<string, any>) => put<SalPriceChange>(`/sal/price-changes/${id}`, data)
export const deletePriceChange = (id: string) => del<void>(`/sal/price-changes/${id}`)
export const submitPriceChange = (id: string) => post<SalPriceChange>(`/sal/price-changes/${id}/submit`, {})
export const listPriceLineChanges = (priceListItemId: string) =>
  get<{ list: SalPriceLineChange[]; total: number }>('/sal/price-lists/line-changes', { priceListItemId })

// 销售报价（统一走提交审批）
export const listQuotations = (params?: Record<string, any>) => get<PageResult<SalQuotation>>('/sal/quotations', params)
export const getQuotation = (id: string) => get<SalQuotation>(`/sal/quotations/${id}`)
export const createQuotation = (data: Record<string, any>) => post<SalQuotation>('/sal/quotations', data)
export const updateQuotation = (id: string, data: Record<string, any>) => put<SalQuotation>(`/sal/quotations/${id}`, data)
export const deleteQuotation = (id: string) => del(`/sal/quotations/${id}`)
export const submitQuotation = (id: string) => post<SalQuotation>(`/sal/quotations/${id}/submit`, {})
export const unauditQuotation = (id: string) => post<SalQuotation>(`/sal/quotations/${id}/unaudit`)
export const closeQuotation = (id: string, reason = '') => post<SalQuotation>(`/sal/quotations/${id}/close`, { reason })
export const reopenQuotation = (id: string) => post<SalQuotation>(`/sal/quotations/${id}/reopen`)
export const pushQuotationToOrder = (id: string) => post<SalOrder>(`/sal/quotations/${id}/push-order`)

// 销售订单（统一走提交审批）
export const listOrders = (params?: Record<string, any>) => get<PageResult<SalOrder>>('/sal/orders', params)

export interface SalOrderStock {
  itemId: string
  warehouseId: string
  onHandQty: string
  reservedQty: string
  availableQty: string
  inTransitQty: string
}

// 销售订单录单可用量查询（只读，遵循仓库权限）
export const lookupOrderStock = (params: { itemId: string; warehouseId: string }) =>
  get<SalOrderStock>('/sal/order-stock', params)

// 销售订单批量可用量查询（只读，遵循仓库权限）
export const lookupOrderStockBatch = (items: { itemId: string; warehouseId: string }[]) =>
  post<SalOrderStock[]>('/sal/order-stock/batch', { items })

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

// 销售录单库存选择器（仓库+物料汇总，分页，不含成本字段）
export const listOrderStockOptions = (params?: {
  keyword?: string
  warehouseId?: string
  itemId?: string
  onlyNonZero?: boolean
  page?: number
  pageSize?: number
}) => get<PageResult<SalOrderStockOption>>('/sal/order-stock/options', params)
export const getOrder = (id: string) => get<SalOrder>(`/sal/orders/${id}`)
export const createOrder = (data: Record<string, any>) => post<SalOrder>('/sal/orders', data)
export const updateOrder = (id: string, data: Record<string, any>) => put<SalOrder>(`/sal/orders/${id}`, data)
export const deleteOrder = (id: string) => del(`/sal/orders/${id}`)
export const submitOrder = (id: string) => post<SalOrder>(`/sal/orders/${id}/submit`, {})
export const unauditOrder = (id: string) => post<SalOrder>(`/sal/orders/${id}/unaudit`)
export const closeOrder = (id: string, reason = '') => post<SalOrder>(`/sal/orders/${id}/close`, { reason })
export const reopenOrder = (id: string) => post<SalOrder>(`/sal/orders/${id}/reopen`)
export const pushOrderToOutbound = (id: string, warehouseId?: string) =>
  post<SalOutbound>(`/sal/orders/${id}/push-outbound`, warehouseId ? { warehouseId } : {})

// 销售出库
export const listOutbounds = (params?: Record<string, any>) => get<PageResult<SalOutbound>>('/sal/outbounds', params)
export const getOutbound = (id: string) => get<SalOutbound>(`/sal/outbounds/${id}`)
export const createOutbound = (data: Record<string, any>) => post<SalOutbound>('/sal/outbounds', data)
export const updateOutbound = (id: string, data: Record<string, any>) => put<SalOutbound>(`/sal/outbounds/${id}`, data)
export const deleteOutbound = (id: string) => del(`/sal/outbounds/${id}`)
export const auditOutbound = (id: string) => post<SalOutbound>(`/sal/outbounds/${id}/audit`)
export const unauditOutbound = (id: string) => post<SalOutbound>(`/sal/outbounds/${id}/unaudit`)
export const pushOutboundToReturn = (id: string, data: { returnType?: string; warehouseId?: string } = {}) =>
  post<SalReturn>(`/sal/outbounds/${id}/push-return`, data)

// 发运管理
export const listShipments = (params?: Record<string, any>) => get<PageResult<SalShipment>>('/sal/shipments', params)
export const getShipment = (id: string) => get<SalShipment>(`/sal/shipments/${id}`)
export const createShipment = (data: Record<string, any>) => post<SalShipment>('/sal/shipments', data)
export const updateShipment = (id: string, data: Record<string, any>) => put<SalShipment>(`/sal/shipments/${id}`, data)
export const deleteShipment = (id: string) => del(`/sal/shipments/${id}`)
export const dispatchShipment = (id: string) => post<SalShipment>(`/sal/shipments/${id}/dispatch`)
export const deliverShipment = (id: string, receiptNote = '') => post<SalShipment>(`/sal/shipments/${id}/deliver`, { receiptNote })

// 销售退货
export const listReturns = (params?: Record<string, any>) => get<PageResult<SalReturn>>('/sal/returns', params)
export const getReturn = (id: string) => get<SalReturn>(`/sal/returns/${id}`)
export const createReturn = (data: Record<string, any>) => post<SalReturn>('/sal/returns', data)
export const updateReturn = (id: string, data: Record<string, any>) => put<SalReturn>(`/sal/returns/${id}`, data)
export const deleteReturn = (id: string) => del(`/sal/returns/${id}`)
export const auditReturn = (id: string) => post<SalReturn>(`/sal/returns/${id}/audit`)
export const unauditReturn = (id: string) => post<SalReturn>(`/sal/returns/${id}/unaudit`)

// ==================== WP-18 客户 360（历史售价/信誉度/评价/异常） ====================

export interface CustomerPriceHistoryItem {
  date: string
  sourceType: 'sal_quotation' | 'sal_price_list' | 'sal_order' | string
  billId: string
  billNo: string
  customerId: string
  itemId: string
  itemCode: string
  itemName: string
  spec: string
  qty: string
  unitName: string
  currencyCode: string
  price?: string | null
  taxRate?: string | null
  priceWithTax?: string | null
  discountRate: string
  dealStatus: string
  marginRate?: string | null
  changePct?: string | null
}

export interface CustomerPriceStats {
  minPrice?: string | null
  maxPrice?: string | null
  avg90dPrice?: string | null
  minPriceWithTax?: string | null
  maxPriceWithTax?: string | null
  avg90dWithTax?: string | null
  recordCount: number
}

export interface CustomerPriceHistoryResp {
  items: CustomerPriceHistoryItem[]
  stats: CustomerPriceStats
}

export interface CustomerScoreSnapshot {
  id: string
  customerId: string
  periodMonth: string
  paymentOnTimeRate: string
  paymentScore: string
  returnRate: string
  returnScore: string
  fulfillRate: string
  fulfillScore: string
  evalRawAvg: string
  evalScore: string
  incidentDeduct: string
  totalScore: string
  grade: string
  outboundQty: string
  nonQualityReturnQty: string
  orderCount: number
  cancelledCount: number
  evalCount: number
  incidentCount: number
  hasFinData: boolean
  calculatedAt: string
}

export interface CustomerScoreResp {
  latest: CustomerScoreSnapshot | null
  history: CustomerScoreSnapshot[]
}

export interface Customer360Summary {
  customerId: string
  score: CustomerScoreSnapshot | null
  credit: SalCreditCheck | null
  orderCount: number
  openOrderCount: number
  totalOrderAmount?: string | null
  outboundCount: number
  totalOutboundAmount?: string | null
  returnCount: number
  totalReturnAmount?: string | null
  activePriceListCount: number
  recentEvalCount: number
  openIncidentCount: number
}

export interface CustomerEvalRecord {
  id: string
  billNo: string
  billDate: string
  customerId: string
  customerCode?: string
  customerName?: string
  evalMode: 'order' | 'periodic' | string
  evalPeriod?: string
  sourceBillType?: string
  sourceBillNo?: string
  starRating: number
  communicationScore: string
  paymentWillingnessScore: string
  potentialScore: string
  cooperationScore: string
  totalScore: string
  tags?: string
  comment?: string
  docStatus: string
  approvedAt?: string | null
}

export interface CustomerIncidentRecord {
  id: string
  customerId: string
  incidentDate: string
  incidentType: 'overdue' | 'reject' | 'breach' | 'other' | string
  severity: 'low' | 'medium' | 'high' | 'critical' | string
  title: string
  description?: string
  deductScore: string
  sourceBillType?: string
  sourceBillNo?: string
  attachmentIds?: string
  status: 'open' | 'resolved' | 'closed' | string
  resolutionNote?: string
}

// ==================== 销售订单变更单 ====================

export interface SalOrderChangeItem {
  id?: string
  lineNo?: number
  changeType: 'modify' | 'add' | 'cancel' | string
  orderItemId?: string | null
  itemId: string
  itemCode?: string
  itemName?: string
  spec?: string
  unitId: string
  unitName?: string
  oldQty?: string | number
  newQty: string | number
  executedQty?: string | number
  oldPrice?: string | number | null
  newPrice?: string | number | null
  oldPriceWithTax?: string | number | null
  newPriceWithTax?: string | number | null
  oldTaxRate?: string | number
  newTaxRate?: string | number
  oldExpectedDate?: string | null
  newExpectedDate?: string | null
  oldClosed?: boolean
  newClosed?: boolean
  remark?: string
}

export interface SalOrderChange extends SalAuditFields {
  id: string
  billNo: string
  billDate: string
  orderId: string
  orderBillNo: string
  customerId: string
  customerName?: string
  changeSeq: number
  changeReason: string
  docStatus: string
  status?: string
  statusLabel?: string
  statusTag?: string
  oldTotalQty: string | number
  newTotalQty: string | number
  oldAmountWithTax?: string | number | null
  newAmountWithTax?: string | number | null
  remark?: string
  items?: SalOrderChangeItem[]
}

export const listOrderChanges = (params?: {
  orderId?: string
  orderBillNo?: string
  docStatus?: string
  status?: string
  page?: number
  pageSize?: number
}) => get<PageResult<SalOrderChange>>('/sal/order-changes', params)

export const getOrderChange = (id: string) =>
  get<SalOrderChange>(`/sal/order-changes/${id}`)

export const createOrderChange = (data: Record<string, any>) =>
  post<SalOrderChange>('/sal/order-changes', data)

export const deleteOrderChange = (id: string) =>
  del<void>(`/sal/order-changes/${id}`)

export const submitOrderChange = (id: string) =>
  post<SalOrderChange>(`/sal/order-changes/${id}/submit`, {})

// ==================== 行级变更下钻 ====================

export interface SalLineChange {
  changeId: string
  changeBillNo: string
  changeSeq: number
  changeType: string
  changeReason: string
  approvedAt?: string | null
  oldQty: string
  newQty: string
  executedQty: string
  oldPrice?: string | null
  newPrice?: string | null
  oldPriceWithTax?: string | null
  newPriceWithTax?: string | null
  oldTaxRate: string
  newTaxRate: string
  oldExpectedDate?: string
  newExpectedDate?: string
  oldClosed: boolean
  newClosed: boolean
  remark?: string
}

export const listLineChanges = (srcType: string, srcLineId: string) =>
  get<{ list: SalLineChange[]; total: number }>('/sal/line-changes', { srcType, srcLineId })

// ==================== 组织人员与基础资料聚合下拉 ====================

export interface SalOrgUser {
  id: string
  deptId?: string | null
  deptName?: string
  username: string
  nickname: string
}

export interface SalOrgDept {
  id: string
  parentId?: string | null
  name: string
}

export interface SalCustomerOption {
  id: string
  customerCode: string
  customerName: string
  shortName?: string
  currencyCode?: string
  priceLevel?: string
  paymentTermId?: string | null
}

export interface SalTaxRateOption {
  id: string
  taxCode: string
  taxName: string
  rate: string | number
  isDefault?: boolean
}

export interface SalCurrencyOption {
  id: string
  currencyCode: string
  currencyName: string
  symbol?: string
  exchangeRate: string | number
  isBase?: boolean
}

export interface SalPaymentTermOption {
  id: string
  termCode: string
  termName: string
  creditDays: number
}

export interface SalItemOption {
  id: string
  itemCode: string
  itemName: string
  spec?: string
  model?: string
  itemType: string
  supplyType: string
  categoryId?: string | null
  baseUnitId: string
  trackMode: string
  defaultWhId?: string | null
}

export interface SalWarehouseOption {
  id: string
  whCode: string
  whName: string
  whType: string
  managerId?: string | null
  allowNegative: boolean
  enableLocation: boolean
  isMrpIncluded: boolean
  status: string
}

export interface SalLocationOption {
  id: string
  warehouseId: string
  locCode: string
  locName: string
}

export interface SalOrgOptions {
  users: SalOrgUser[]
  depts: SalOrgDept[]
  customers: SalCustomerOption[]
  taxRates: SalTaxRateOption[]
  currencies: SalCurrencyOption[]
  paymentTerms: SalPaymentTermOption[]
  items: SalItemOption[]
  warehouses: SalWarehouseOption[]
  locations: SalLocationOption[]
}

export const listSalOrgOptions = () => get<SalOrgOptions>('/sal/org-options')

// ==================== 销售分析报表 ====================

export interface SalPriceTrendPoint {
  period: string
  avgPrice?: string | null
  minPrice?: string | null
  maxPrice?: string | null
  totalQty: string
  totalAmount?: string | null
  orderCount: number
}

export interface SalPriceTrendResp {
  itemId: string
  itemCode?: string
  itemName?: string
  taxIncluded: boolean
  granularity: string
  points: SalPriceTrendPoint[]
}

export interface SalPriceCompareRow {
  itemId: string
  itemCode?: string
  itemName?: string
  spec?: string
  customerId: string
  customerCode?: string
  customerName?: string
  orderCount: number
  totalQty: string
  totalAmount?: string | null
  avgPrice?: string | null
  minPrice?: string | null
  maxPrice?: string | null
  lastPrice?: string | null
  lastBillDate?: string
}

export interface SalMarginAnalysisRow {
  keyId: string
  keyCode?: string
  keyName?: string
  docCount: number
  totalQty: string
  revenue?: string | null
  cost?: string | null
  profit?: string | null
  marginRate?: string | null
  sharePct: string
}

export interface SalMarginAnalysisResp {
  basis: string
  groupBy: string
  taxIncluded: boolean
  totalRevenue?: string | null
  totalCost?: string | null
  totalProfit?: string | null
  marginRate?: string | null
  rows: SalMarginAnalysisRow[]
}

export const getSalPriceTrend = (params: Record<string, any>) =>
  get<SalPriceTrendResp>('/sal/analytics/price-trend', params)
export const getSalPriceCompare = (params?: Record<string, any>) =>
  get<{ list: SalPriceCompareRow[]; total: number }>('/sal/analytics/price-compare', params)
export const getSalMarginAnalysis = (params?: Record<string, any>) =>
  get<SalMarginAnalysisResp>('/sal/analytics/margin-analysis', params)
