import { request } from '@/kernel/http'
import type { AISpecResponse, AttachmentRef, ExtensionCatalog, OrgOptions } from './types'

export function getExtensions(bizType = '') {
  return request<ExtensionCatalog>({
    url: '/workflow/extensions',
    method: 'GET',
    params: bizType ? { bizType } : undefined,
  })
}

export function getOrgOptions(keyword = '') {
  return request<OrgOptions>({
    url: '/workflow/org-options',
    method: 'GET',
    params: keyword ? { keyword } : undefined,
  })
}

export function getAISpec(bizType = '') {
  return request<AISpecResponse>({
    url: '/workflow/ai-spec',
    method: 'GET',
    params: bizType ? { bizType } : undefined,
  })
}

export interface PreloadItem {
  key: string
  data?: Record<string, any>
  error?: string
}

export function executePreload(payload: {
  defCode?: string
  bizType?: string
  keys: string[]
  params?: Record<string, any>
  formData?: Record<string, any>
}) {
  return request<PreloadItem[]>({
    url: '/workflow/preload',
    method: 'POST',
    data: payload,
  })
}

/** 复用底座 platform/file 上传接口，返回工作流标准附件引用 */
export async function uploadWorkflowFile(file: File): Promise<AttachmentRef> {
  const fd = new FormData()
  fd.append('file', file)
  fd.append('bizType', 'workflow_instance')
  const meta = await request<{ id: string; origName: string; sizeBytes: number; mimeType: string }>({
    url: '/file/upload',
    method: 'POST',
    data: fd,
    headers: { 'Content-Type': 'multipart/form-data' },
  })
  return {
    fileId: meta.id,
    name: meta.origName || file.name,
    size: meta.sizeBytes || file.size,
    mime: meta.mimeType || file.type,
  }
}
