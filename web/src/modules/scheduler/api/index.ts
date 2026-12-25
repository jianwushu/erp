import { request } from '@/kernel/http'
import type { PageResult } from '@/kernel/composables/useTable'

export interface JobParamOption {
  label: string
  value: string
}

export interface JobParam {
  key: string
  label: string
  type: string
  required: boolean
  default?: any
  options?: JobParamOption[]
  placeholder?: string
  desc?: string
}

export interface JobTypeInfo {
  key: string
  name: string
  description: string
  scope: string
  defaultCron: string
  defaultTimeoutSec: number
  params: JobParam[]
  instantiated: boolean
}

export interface JobDefinition {
  id: string
  jobKey: string
  name: string
  cronExpr: string
  status: number
  timeoutSec: number
  params: Record<string, any>
  lastRunAt?: string | null
  lastStatus: string
  lastDurationMs: number
  lastError: string
  remark: string
  version: number
  registered: boolean
  createdBy?: string
  createdByName?: string
  createdAt: string
  updatedBy?: string
  updatedByName?: string
  updatedAt: string
}

export interface JobRunLog {
  id: string
  jobKey: string
  jobName: string
  triggerType: string
  status: string
  params: Record<string, any>
  timeoutSec: number
  triggeredBy?: string | null
  triggeredByName?: string
  startedAt: string
  finishedAt?: string | null
  durationMs: number
  errorMsg: string
  createdAt: string
}

export interface CreateJobPayload {
  jobKey: string
  name: string
  cronExpr: string
  timeoutSec: number
  params: Record<string, any>
  status: number
  remark: string
}

export interface UpdateJobPayload {
  name: string
  cronExpr: string
  timeoutSec: number
  params?: Record<string, any>
  status: number
  remark: string
  version: number
}

export const listJobTypes = () =>
  request<JobTypeInfo[]>({ url: '/scheduler/job-types', method: 'GET' })

export const listJobs = (params: Record<string, any>) =>
  request<PageResult<JobDefinition>>({ url: '/scheduler/jobs', method: 'GET', params })

export const createJob = (data: CreateJobPayload) =>
  request({ url: '/scheduler/jobs', method: 'POST', data })

export const updateJob = (id: string, data: UpdateJobPayload) =>
  request({ url: `/scheduler/jobs/${id}`, method: 'PUT', data })

export const syncJobs = () =>
  request<{ created: number }>({ url: '/scheduler/sync-jobs', method: 'POST' })

export const deleteJob = (id: string) =>
  request({ url: `/scheduler/jobs/${id}`, method: 'DELETE' })

export const runJob = (id: string, params?: Record<string, any>) =>
  request<{ triggered: boolean }>({ url: `/scheduler/jobs/${id}/run`, method: 'POST', data: { params: params || {} } })

export const listJobLogs = (params: Record<string, any>) =>
  request<PageResult<JobRunLog>>({ url: '/scheduler/logs', method: 'GET', params })
