import { request } from '@/kernel/http'
import type { PageResult } from '@/kernel/composables/useTable'

export interface BillTypeMeta {
  Code: string
  Name: string
  Prefix: string
  Module: string
  HasInventory: boolean
}

export interface BillCodeRule {
  id?: string
  billType: string
  name: string
  prefix: string
  dateFmt: string
  seqLen: number
  resetPolicy: 'day' | 'month' | 'year' | 'never'
  allowGap: boolean
  remark: string
  version: number
}

export interface BillConvertRule {
  id?: string
  ruleCode: string
  name: string
  srcType: string
  tgtType: string
  enabled: boolean
  mergePolicy: string
  splitPolicy: string
  overTolerance: string | number
  requireSrcApproved: boolean
  fieldMapping: Record<string, any>
  remark: string
  version: number
}

export interface BizAction {
  type: string
  ruleCode?: string
  bestEffort?: boolean
  condition?: string
  params?: Record<string, any>
}

export interface BillParam {
  id?: string
  paramKey: string
  module: string
  name: string
  valueType: 'bool' | 'int' | 'decimal' | 'enum' | 'string'
  paramValue: string
  options?: string[]
  remark: string
  version: number
}

export interface BillDocLog {
  id: string
  billType: string
  billId: string
  billNo: string
  action: string
  fromStatus: string
  toStatus: string
  sourceChannel: string
  operatorName: string
  comment: string
  createdAt: string
}

export interface TraceNode {
  key: string
  billType: string
  billTypeName: string
  billId: string
  billNo: string
  docStatus: string
  execStatus?: string
  closed?: boolean
  status?: string
  statusLabel?: string
  statusTag?: string
  billDate: string
  amountWithTax: string
  totalQty?: string
  completedQty?: string
  remark?: string
  extra?: Record<string, string>
  isCenter: boolean
}

export interface TraceEdge {
  from: string
  to: string
  qty: string
  ruleCode: string
  countQty?: boolean
  lineCount?: number
  tgtStatus?: string
}

export interface TraceGraph {
  nodes: TraceNode[]
  edges: TraceEdge[]
}

export interface TraceDetailField {
  label: string
  value: string
}

export interface TraceDetailLine {
  lineNo: number
  itemCode?: string
  itemName: string
  spec?: string
  unitName?: string
  qty?: string
  amount?: string
}

export interface TraceDetail {
  billType: string
  billTypeName: string
  billId: string
  billNo: string
  statusLabel?: string
  statusTag?: string
  billDate?: string
  amountWithTax?: string
  amountMasked?: boolean
  totalQty?: string
  fields?: TraceDetailField[]
  lines?: TraceDetailLine[]
  lineCount: number
  remark?: string
}

export const listBillTypes = () => request<BillTypeMeta[]>({ url: '/bill/types', method: 'GET' })

export const traceBill = (billType: string, billId: string, maxHops = 6) =>
  request<TraceGraph>({ url: '/bill/trace', method: 'GET', params: { billType, billId, maxHops } })

export const getTraceNodeDetail = (billType: string, billId: string, maxLines = 5) =>
  request<TraceDetail>({
    url: '/bill/trace/detail',
    method: 'GET',
    params: { billType, billId, maxLines },
  })

export const listCodeRules = (keyword?: string) =>
  request<BillCodeRule[]>({
    url: '/bill/code-rules',
    method: 'GET',
    params: keyword ? { keyword } : undefined,
  })

export const upsertCodeRule = (billType: string, data: Partial<BillCodeRule>) =>
  request<BillCodeRule>({ url: `/bill/code-rules/${billType}`, method: 'PUT', data })

export const previewCodeRule = (data: { prefix: string; dateFmt: string; seqLen: number }) =>
  request<{ sample: string }>({ url: '/bill/code-rules/preview', method: 'POST', data })

export const listConvertRules = (params?: { srcType?: string; tgtType?: string }) =>
  request<BillConvertRule[]>({ url: '/bill/convert-rules', method: 'GET', params })

export const upsertConvertRule = (data: Partial<BillConvertRule>) =>
  request<BillConvertRule>({ url: '/bill/convert-rules', method: 'PUT', data })

export const listParams = (module?: string) =>
  request<BillParam[]>({
    url: '/bill/params',
    method: 'GET',
    params: module ? { module } : undefined,
  })

export const upsertParam = (key: string, data: { paramValue: string; remark?: string }) =>
  request<BillParam>({ url: `/bill/params/${encodeURIComponent(key)}`, method: 'PUT', data })

export const listDocLogs = (params: {
  billType?: string
  billId?: string
  page?: number
  pageSize?: number
}) => request<PageResult<BillDocLog>>({ url: '/bill/doc-logs', method: 'GET', params })

// WP-21 供应链驾驶舱与每日对账
export interface ReconcileDiff {
  key: string
  summary: string
  expected?: string
  actual?: string
  diff?: string
}

export interface ReconcileCheckResult {
  code: string
  name: string
  module: string
  status: 'passed' | 'failed'
  diffCount: number
  samples?: ReconcileDiff[]
  error?: string
}

export interface ReconcileReport {
  id: string
  runNo: string
  triggerType: 'scheduled' | 'manual' | 'period_close' | string
  status: 'passed' | 'failed'
  totalChecks: number
  passedChecks: number
  diffCount: number
  durationMs: number
  items: ReconcileCheckResult[]
  triggeredBy?: string
  startedAt: string
  finishedAt: string
}

export interface DashboardSummary {
  generatedAt: string
  modules: Record<string, Record<string, any>>
  totalAiDrafts: number
  totalPending: number
  deadOutbox: number
  latestReconcile?: ReconcileReport
  recentLogs: BillDocLog[]
}

export const getDashboard = () =>
  request<DashboardSummary>({ url: '/bill/dashboard', method: 'GET' })

export const listReconcileLogs = (params?: {
  status?: string
  triggerType?: string
  page?: number
  pageSize?: number
}) => request<PageResult<ReconcileReport>>({ url: '/bill/reconcile', method: 'GET', params })

export const getReconcileLog = (id: string) =>
  request<ReconcileReport>({ url: `/bill/reconcile/${id}`, method: 'GET' })

export const runReconcile = () =>
  request<ReconcileReport>({ url: '/bill/reconcile/run', method: 'POST' })

// WP-20 AI 草稿箱与人工确认
export interface BillAIDraft {
  id: string
  billType: string
  billId: string
  billNo: string
  title: string
  toolName: string
  tokenName: string
  promptSummary: string
  confirmUrl: string
  status: 'pending' | 'confirmed' | 'voided'
  confirmedBy?: string
  confirmedAt?: string
  voidedBy?: string
  voidedAt?: string
  remark: string
  createdAt: string
}

export const listAIDrafts = (params?: {
  status?: string
  billType?: string
  keyword?: string
  page?: number
  pageSize?: number
}) => request<PageResult<BillAIDraft>>({ url: '/bill/ai-drafts', method: 'GET', params })

export const confirmAIDraft = (id: string, remark = '') =>
  request<BillAIDraft>({ url: `/bill/ai-drafts/${id}/confirm`, method: 'POST', data: { remark } })

export const voidAIDraft = (id: string, remark = '') =>
  request<BillAIDraft>({ url: `/bill/ai-drafts/${id}/void`, method: 'POST', data: { remark } })

export type BillAttachmentCategory =
  | 'contract'
  | 'invoice'
  | 'delivery_note'
  | 'payment_voucher'
  | 'quality_cert'
  | 'other'

export interface BillAttachment {
  id: string
  billType: string
  billId: string
  fileId: string
  category: BillAttachmentCategory | string
  docNo: string
  docDate?: string
  amount?: string | number | null
  fileName: string
  mimeType: string
  sizeBytes: number
  hasThumb: boolean
  remark: string
  uploadedBy?: string
  uploadedByName: string
  createdAt: string
  canDelete: boolean
}

export interface BillAttachmentListResp {
  list: BillAttachment[]
  total: number
  invoiceAmountTotal?: string | number | null
  contractCount: number
  invoiceCount: number
}

export const listBillAttachments = (params: {
  billType: string
  billId: string
  category?: string
}) =>
  request<BillAttachmentListResp>({
    url: '/bill/attachments',
    method: 'GET',
    params,
  })

export const countBillAttachments = (billType: string, billIds: string[]) =>
  request<Record<string, number>>({
    url: '/bill/attachments/counts',
    method: 'GET',
    params: { billType, billIds: billIds.join(',') },
  })

export const uploadBillAttachment = (payload: {
  file: File
  billType: string
  billId: string
  billNo?: string
  category: string
  docNo?: string
  docDate?: string
  amount?: string | number
  remark?: string
}) => {
  const form = new FormData()
  form.append('file', payload.file)
  form.append('billType', payload.billType)
  form.append('billId', payload.billId)
  if (payload.billNo) form.append('billNo', payload.billNo)
  form.append('category', payload.category || 'other')
  if (payload.docNo) form.append('docNo', payload.docNo)
  if (payload.docDate) form.append('docDate', payload.docDate)
  if (payload.amount !== undefined && payload.amount !== '' && payload.amount !== null) {
    form.append('amount', String(payload.amount))
  }
  if (payload.remark) form.append('remark', payload.remark)
  return request<BillAttachment>({
    url: '/bill/attachments',
    method: 'POST',
    data: form,
  })
}

export const updateBillAttachment = (
  id: string,
  data: {
    category: string
    docNo?: string
    docDate?: string | null
    amount?: string | number | null
    remark?: string
  },
) =>
  request<BillAttachment>({
    url: `/bill/attachments/${id}`,
    method: 'PUT',
    data,
  })

export const deleteBillAttachment = (id: string, billNo?: string) =>
  request({
    url: `/bill/attachments/${id}`,
    method: 'DELETE',
    params: billNo ? { billNo } : undefined,
  })

// ==================== 票据与合同台账（bill_voucher） ====================
export type BillVoucherStatus = 'pending_file' | 'archived' | 'voided'
export type BillVoucherCodeMode = 'auto' | 'manual' | 'none'

export interface BillVoucherRef {
  id: string
  billType: string
  billTypeName: string
  billId: string
  billNo: string
  billStatus?: string
  billLocked: boolean
  createdAt: string
}

export interface BillVoucher {
  id: string
  category: BillAttachmentCategory | string
  docNo: string
  codeMode: BillVoucherCodeMode | string
  status: BillVoucherStatus | string
  docDate?: string
  amount?: string | number | null
  fileId?: string | null
  fileName: string
  mimeType: string
  sizeBytes: number
  hasThumb: boolean
  remark: string
  uploadedBy?: string
  uploadedByName: string
  createdAt: string
  updatedAt: string
  refs: BillVoucherRef[]
  locked: boolean
  lockedReason?: string
  canEdit: boolean
  canUploadFile: boolean
  canVoid: boolean
  canDelete: boolean
}

export interface VoucherByBillResp {
  list: BillVoucher[]
  total: number
  contractCount: number
  pendingContractCount: number
  invoiceCount: number
  invoiceAmountTotal?: string | number | null
  billLocked: boolean
  billLockedReason?: string
  canOverride: boolean
}

export interface ListVouchersResp {
  list: BillVoucher[]
  total: number
  pendingTotalCount: number
  pendingContractCount: number
  canOverride: boolean
}

export const listVouchers = (params?: {
  category?: string
  status?: string
  billType?: string
  keyword?: string
  dateFrom?: string
  dateTo?: string
  page?: number
  pageSize?: number
}) => request<ListVouchersResp>({ url: '/bill/vouchers', method: 'GET', params })

export const listVouchersByBill = (params: {
  billType: string
  billId: string
  category?: string
}) => request<VoucherByBillResp>({ url: '/bill/vouchers/by-bill', method: 'GET', params })

export const countVouchers = (billType: string, billIds: string[]) =>
  request<Record<string, number>>({
    url: '/bill/vouchers/counts',
    method: 'GET',
    params: { billType, billIds: billIds.join(',') },
  })

export const quickGenerateContract = (data: {
  billType: string
  billId: string
  billNo?: string
  remark?: string
}) => request<BillVoucher>({ url: '/bill/vouchers/quick-contract', method: 'POST', data })

export const createVoucher = (payload: {
  file?: File | null
  billType?: string
  billId?: string
  billNo?: string
  category: string
  codeMode?: BillVoucherCodeMode
  docNo?: string
  docDate?: string
  amount?: string | number
  remark?: string
}) => {
  const form = new FormData()
  if (payload.file) form.append('file', payload.file)
  if (payload.billType) form.append('billType', payload.billType)
  if (payload.billId) form.append('billId', payload.billId)
  if (payload.billNo) form.append('billNo', payload.billNo)
  form.append('category', payload.category || 'other')
  if (payload.codeMode) form.append('codeMode', payload.codeMode)
  if (payload.docNo) form.append('docNo', payload.docNo)
  if (payload.docDate) form.append('docDate', payload.docDate)
  if (payload.amount !== undefined && payload.amount !== '' && payload.amount !== null) {
    form.append('amount', String(payload.amount))
  }
  if (payload.remark) form.append('remark', payload.remark)
  return request<BillVoucher>({ url: '/bill/vouchers', method: 'POST', data: form })
}

export const uploadVoucherFile = (id: string, file: File) => {
  const form = new FormData()
  form.append('file', file)
  return request<BillVoucher>({ url: `/bill/vouchers/${id}/file`, method: 'POST', data: form })
}

export const updateVoucher = (
  id: string,
  data: {
    category: string
    docNo?: string
    docDate?: string | null
    amount?: string | number | null
    remark?: string
  },
) => request<BillVoucher>({ url: `/bill/vouchers/${id}`, method: 'PUT', data })

export const addVoucherRef = (
  id: string,
  data: { billType: string; billId: string; billNo?: string },
) => request<BillVoucher>({ url: `/bill/vouchers/${id}/refs`, method: 'POST', data })

export const removeVoucherRef = (id: string, refId: string) =>
  request({ url: `/bill/vouchers/${id}/refs/${refId}`, method: 'DELETE' })

export const voidVoucher = (id: string, remark = '') =>
  request<BillVoucher>({ url: `/bill/vouchers/${id}/void`, method: 'POST', data: { remark } })

export const deleteVoucher = (id: string) =>
  request({ url: `/bill/vouchers/${id}`, method: 'DELETE' })

export const batchDeleteVouchers = (ids: string[]) =>
  request<{ deletedCount: number }>({
    url: '/bill/vouchers/batch-delete',
    method: 'POST',
    data: { ids },
  })
