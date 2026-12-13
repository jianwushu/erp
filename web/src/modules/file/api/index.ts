import { request } from '@/kernel/http'
import type { PageResult } from '@/kernel/composables/useTable'

export interface FileMeta {
  id: string
  bizType: string
  bizId?: string
  tag: string
  origName: string
  mimeType: string
  sizeBytes: number
  sha256: string
  width: number
  height: number
  hasThumb: boolean
  isTemp: boolean
  expiresAt?: string
  createdAt: string
}

export interface UploadFileExtra {
  bizType?: string
  bizId?: string
  tag?: string
}

export const listFiles = (params: Record<string, any>) =>
  request<PageResult<FileMeta>>({ url: '/file/objects', method: 'GET', params })

export const uploadFile = (file: File, extra?: UploadFileExtra) => {
  const form = new FormData()
  form.append('file', file)
  if (extra?.bizType) form.append('bizType', extra.bizType)
  if (extra?.bizId) form.append('bizId', extra.bizId)
  if (extra?.tag) form.append('tag', extra.tag)
  return request<FileMeta>({
    url: '/file/upload',
    method: 'POST',
    data: form,
    headers: { 'Content-Type': 'multipart/form-data' },
  })
}

export const deleteFile = (id: string) =>
  request({ url: `/file/objects/${id}`, method: 'DELETE' })

export const fetchFileBlob = (id: string, kind: 'content' | 'thumb' | 'download' = 'content') =>
  request<Blob>({
    url: `/file/objects/${id}/${kind}`,
    method: 'GET',
    responseType: 'blob',
  })

export async function fetchFileObjectUrl(id: string, kind: 'content' | 'thumb' = 'content'): Promise<string> {
  const blob = await fetchFileBlob(id, kind)
  return URL.createObjectURL(blob)
}

export async function downloadFileBlob(id: string, origName: string): Promise<void> {
  const blob = await fetchFileBlob(id, 'download')
  const url = URL.createObjectURL(blob)
  try {
    const a = document.createElement('a')
    a.href = url
    a.download = origName || 'download'
    document.body.appendChild(a)
    a.click()
    document.body.removeChild(a)
  } finally {
    URL.revokeObjectURL(url)
  }
}

export function isImageMime(mimeType?: string): boolean {
  return Boolean(mimeType && mimeType.toLowerCase().startsWith('image/'))
}

export function formatFileSize(bytes: number): string {
  if (!Number.isFinite(bytes) || bytes < 0) return '0 B'
  if (bytes < 1024) return `${bytes} B`
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`
  return `${(bytes / (1024 * 1024)).toFixed(2)} MB`
}
