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

export interface BillBizFlow {
  id?: string
  billType: string
  triggerEvent: string
  name: string
  actions: BizAction[]
  enabled: boolean
  remark: string
  version: number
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

export interface BillPeriod {
  id: string
  year: number
  month: number
  invStatus: 'open' | 'closed'
  finStatus: 'open' | 'closed'
  invClosedAt?: string
  finClosedAt?: string
  remark: string
  version: number
}

export interface BillOutbox {
  id: string
  topic: string
  payload: Record<string, any>
  status: 'pending' | 'sent' | 'dead'
  retryCount: number
  nextRetryAt: string
  lastError: string
  createdAt: string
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
  billDate: string
  amountWithTax: string
  isCenter: boolean
}

export interface TraceEdge {
  from: string
  to: string
  qty: string
  ruleCode: string
}

export interface TraceGraph {
  nodes: TraceNode[]
  edges: TraceEdge[]
}

export const listBillTypes = () => request<BillTypeMeta[]>({ url: '/bill/types', method: 'GET' })

export const traceBill = (billType: string, billId: string, maxHops = 6) =>
  request<TraceGraph>({ url: '/bill/trace', method: 'GET', params: { billType, billId, maxHops } })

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

export const listBizFlows = (billType?: string) =>
  request<BillBizFlow[]>({
    url: '/bill/biz-flows',
    method: 'GET',
    params: billType ? { billType } : undefined,
  })

export const upsertBizFlow = (data: Partial<BillBizFlow>) =>
  request<BillBizFlow>({ url: '/bill/biz-flows', method: 'PUT', data })

export const applyBizFlowTemplate = (template: 'trade' | 'lean_mfg') =>
  request<BillBizFlow[]>({ url: '/bill/biz-flows/apply-template', method: 'POST', data: { template } })

export const listParams = (module?: string) =>
  request<BillParam[]>({
    url: '/bill/params',
    method: 'GET',
    params: module ? { module } : undefined,
  })

export const upsertParam = (key: string, data: { paramValue: string; remark?: string }) =>
  request<BillParam>({ url: `/bill/params/${encodeURIComponent(key)}`, method: 'PUT', data })

export const listPeriods = (year?: number) =>
  request<BillPeriod[]>({
    url: '/bill/periods',
    method: 'GET',
    params: year ? { year } : undefined,
  })

export const initYearPeriods = (year: number) =>
  request<BillPeriod[]>({ url: '/bill/periods/init', method: 'POST', data: { year } })

export const closePeriod = (id: string, domain: 'inv' | 'fin', remark = '') =>
  request<BillPeriod>({ url: `/bill/periods/${id}/close`, method: 'POST', data: { domain, remark } })

export const reopenPeriod = (id: string, domain: 'inv' | 'fin', remark = '') =>
  request<BillPeriod>({ url: `/bill/periods/${id}/reopen`, method: 'POST', data: { domain, remark } })

export const listDocLogs = (params: {
  billType?: string
  billId?: string
  page?: number
  pageSize?: number
}) => request<PageResult<BillDocLog>>({ url: '/bill/doc-logs', method: 'GET', params })

export const listOutbox = (params: {
  status?: string
  topic?: string
  page?: number
  pageSize?: number
}) => request<PageResult<BillOutbox>>({ url: '/bill/outbox', method: 'GET', params })

export const retryOutbox = (id: string) =>
  request<BillOutbox>({ url: `/bill/outbox/${id}/retry`, method: 'POST' })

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
