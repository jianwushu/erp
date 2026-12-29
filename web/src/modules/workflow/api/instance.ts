import { request } from '@/kernel/http'
import type { InstanceDetail, PageResult, WfInstance } from './types'

export function startInstance(data: {
  defId: string
  draftId?: string
  title?: string
  summary?: string
  formData: Record<string, any>
  selfAssignees?: Record<string, string[]>
  saveAsDraft?: boolean
}) {
  return request<WfInstance>({
    url: '/workflow/instances',
    method: 'POST',
    data,
  })
}

export function resubmitInstance(
  id: string,
  data: {
    title?: string
    summary?: string
    formData: Record<string, any>
    selfAssignees?: Record<string, string[]>
  },
) {
  return request<WfInstance>({
    url: `/workflow/instances/${id}/resubmit`,
    method: 'POST',
    data,
  })
}

export function getInstanceDetail(id: string) {
  return request<InstanceDetail>({
    url: `/workflow/instances/${id}`,
    method: 'GET',
  })
}

export function listMyInstances(params: { page?: number; pageSize?: number; keyword?: string; status?: string }) {
  return request<PageResult<WfInstance>>({
    url: '/workflow/instances/mine',
    method: 'GET',
    params,
  })
}

export function listInstances(params: {
  page?: number
  pageSize?: number
  keyword?: string
  status?: string
  defCode?: string
}) {
  return request<PageResult<WfInstance>>({
    url: '/workflow/instances',
    method: 'GET',
    params,
  })
}

export function withdrawInstance(id: string, reason = '') {
  return request<void>({
    url: `/workflow/instances/${id}/withdraw`,
    method: 'POST',
    data: { reason },
  })
}

export function deleteDraftInstance(id: string) {
  return request<void>({
    url: `/workflow/instances/${id}`,
    method: 'DELETE',
  })
}

export function remindInstance(id: string) {
  return request<void>({
    url: `/workflow/instances/${id}/remind`,
    method: 'POST',
  })
}

export function terminateInstance(id: string, reason = '') {
  return request<void>({
    url: `/workflow/instances/${id}/terminate`,
    method: 'POST',
    data: { reason },
  })
}

export function purgeInstances(ids: string[]) {
  return request<{ deleted: number }>({
    url: '/workflow/instances/purge',
    method: 'POST',
    data: { ids },
  })
}

export function exportInstancesCSV(params: { keyword?: string; status?: string; defCode?: string }) {
  return request<Blob>({
    url: '/workflow/instances/export',
    method: 'GET',
    params,
    responseType: 'blob',
  })
}

export function fetchAttachmentBlob(instanceId: string, fileId: string, inline = false): Promise<Blob> {
  return request<Blob>({
    url: `/workflow/instances/${instanceId}/attachments/${fileId}`,
    method: 'GET',
    params: inline ? { inline: 1 } : undefined,
    responseType: 'blob',
  })
}
