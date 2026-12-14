import { http, request, type ApiResponse } from '@/kernel/http'
import type { PageResult } from '@/kernel/composables/useTable'

export interface ColumnDef {
  key: string
  title: string
  required?: boolean
  example?: string
  options?: string[]
  width?: number
  isHeader?: boolean
  maskPerm?: string
}

export interface ProviderInfo {
  key: string
  name: string
  canImport: boolean
  canExport: boolean
  importPerm: string
  exportPerm: string
  columns: ColumnDef[]
}

export interface RowError {
  rowNum: number
  field?: string
  message: string
}

export interface ImpexpJob {
  id: string
  jobType: 'import' | 'export'
  providerKey: string
  providerName: string
  status: 'queued' | 'running' | 'success' | 'partial_failed' | 'failed'
  fileId?: string
  errorFileId?: string
  totalRows: number
  successRows: number
  failedRows: number
  summary?: Record<string, any>
  createdBy?: string
  createdAt: string
  finishedAt?: string
}

export interface PreviewResponse {
  job: ImpexpJob
  totalRows: number
  totalDocs: number
  successRows: number
  failedRows: number
  errors?: RowError[]
  fileId?: string
  errorFileId?: string
  summary?: Record<string, any>
}

export interface CommitResponse {
  async: boolean
  job: ImpexpJob
  totalRows: number
  totalDocs: number
  successRows: number
  failedRows: number
  errors?: RowError[]
  errorFileId?: string
  summary?: Record<string, any>
}

export const listProviders = () =>
  request<ProviderInfo[]>({ url: '/impexp/providers', method: 'GET' })

export const listJobs = (params: Record<string, any>) =>
  request<PageResult<ImpexpJob>>({ url: '/impexp/jobs', method: 'GET', params })

export const getJob = (id: string) =>
  request<ImpexpJob>({ url: `/impexp/jobs/${id}`, method: 'GET' })

export async function downloadTemplate(provider: string, fallbackName?: string): Promise<void> {
  const resp = await http.request<Blob>({
    url: `/impexp/template/${encodeURIComponent(provider)}`,
    method: 'GET',
    responseType: 'blob',
  })
  triggerBlobDownload(resp as unknown as Blob, fallbackName || `${provider}_template.xlsx`)
}

export function previewImport(
  provider: string,
  file: File,
  opts?: { mode?: string; dedupByExtNo?: boolean },
): Promise<PreviewResponse> {
  const fd = new FormData()
  fd.append('file', file)
  if (opts?.mode) fd.append('mode', opts.mode)
  if (opts?.dedupByExtNo) fd.append('dedupByExtNo', 'true')
  return request<PreviewResponse>({
    url: `/impexp/import/${encodeURIComponent(provider)}/preview`,
    method: 'POST',
    data: fd,
    headers: { 'Content-Type': 'multipart/form-data' },
    timeout: 60000,
  })
}

export function commitImport(
  provider: string,
  payload: {
    file?: File | null
    fileId?: string
    origName?: string
    mode: 'atomic' | 'partial'
    dedupByExtNo: boolean
  },
): Promise<CommitResponse> {
  if (payload.file) {
    const fd = new FormData()
    fd.append('file', payload.file)
    fd.append('mode', payload.mode)
    fd.append('dedupByExtNo', payload.dedupByExtNo ? 'true' : 'false')
    if (payload.fileId) fd.append('fileId', payload.fileId)
    return request<CommitResponse>({
      url: `/impexp/import/${encodeURIComponent(provider)}/commit`,
      method: 'POST',
      data: fd,
      headers: { 'Content-Type': 'multipart/form-data' },
      timeout: 120000,
    })
  }
  return request<CommitResponse>({
    url: `/impexp/import/${encodeURIComponent(provider)}/commit`,
    method: 'POST',
    data: {
      fileId: payload.fileId,
      origName: payload.origName,
      mode: payload.mode,
      dedupByExtNo: payload.dedupByExtNo,
    },
    timeout: 120000,
  })
}

export async function exportProvider(
  provider: string,
  query: Record<string, any> = {},
  asyncMode = false,
  filename?: string,
): Promise<{ async: boolean; job?: ImpexpJob }> {
  const data = await http.request<Blob>({
    url: `/impexp/export/${encodeURIComponent(provider)}`,
    method: 'POST',
    params: asyncMode ? { async: 1 } : undefined,
    data: query,
    responseType: 'blob',
    timeout: 120000,
  })
  const blob = data as unknown as Blob
  if (blob instanceof Blob && blob.type.includes('application/json')) {
    const text = await blob.text()
    const parsed = JSON.parse(text) as ApiResponse<{ async: boolean; job: ImpexpJob }>
    if (parsed.code !== 0) {
      throw new Error(parsed.msg || 'Export failed')
    }
    return { async: true, job: parsed.data?.job }
  }
  triggerBlobDownload(blob, filename || `${provider}_export.xlsx`)
  return { async: false }
}

export async function downloadJobFile(fileId: string, fallbackName: string): Promise<void> {
  const blob = await http.request<Blob>({
    url: `/file/objects/${encodeURIComponent(fileId)}/download`,
    method: 'GET',
    responseType: 'blob',
  })
  triggerBlobDownload(blob as unknown as Blob, fallbackName)
}

function triggerBlobDownload(blob: Blob, filename: string) {
  const url = URL.createObjectURL(blob)
  const a = document.createElement('a')
  a.href = url
  a.download = filename
  document.body.appendChild(a)
  a.click()
  document.body.removeChild(a)
  URL.revokeObjectURL(url)
}
