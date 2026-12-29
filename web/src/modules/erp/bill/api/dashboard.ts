import { request } from '@/kernel/http'
import type { PageResult } from '@/kernel/composables/useTable'
import type { BillDocLog } from './meta'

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
  items?: ReconcileCheckResult[]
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
  request<ReconcileReport>({ url: `/bill/reconcile/${encodeURIComponent(id)}`, method: 'GET' })

export const runReconcile = () =>
  request<ReconcileReport>({ url: '/bill/reconcile/run', method: 'POST' })
