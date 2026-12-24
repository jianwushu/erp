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

export const listBillTypes = () => request<BillTypeMeta[]>({ url: '/bill/types', method: 'GET' })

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
