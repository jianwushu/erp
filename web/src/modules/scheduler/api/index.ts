import { request } from '@/kernel/http'
import type { PageResult } from '@/kernel/composables/useTable'

export interface JobDefinition {
  id: string
  jobKey: string
  name: string
  cronExpr: string
  status: number
  lastRunAt?: string | null
  lastStatus: string
  lastDurationMs: number
  lastError: string
  remark: string
  version: number
  createdAt: string
  updatedAt: string
}

export interface JobRunLog {
  id: string
  jobKey: string
  jobName: string
  triggerType: string
  status: string
  startedAt: string
  finishedAt?: string | null
  durationMs: number
  errorMsg: string
  createdAt: string
}

export interface UpdateJobPayload {
  name: string
  cronExpr: string
  status: number
  remark: string
  version: number
}

export const listJobs = (params: Record<string, any>) =>
  request<PageResult<JobDefinition>>({ url: '/scheduler/jobs', method: 'GET', params })

export const updateJob = (id: string, data: UpdateJobPayload) =>
  request({ url: `/scheduler/jobs/${id}`, method: 'PUT', data })

export const runJob = (id: string) =>
  request<{ triggered: boolean }>({ url: `/scheduler/jobs/${id}/run`, method: 'POST' })

export const listJobLogs = (params: Record<string, any>) =>
  request<PageResult<JobRunLog>>({ url: '/scheduler/logs', method: 'GET', params })
