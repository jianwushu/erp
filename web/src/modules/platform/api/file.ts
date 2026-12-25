import { getAccessToken, request } from '@/kernel/http'
import { appPath } from '@/utils/base'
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
  createdBy?: string
  createdByName?: string
  createdAt: string
  updatedBy?: string
  updatedByName?: string
  updatedAt?: string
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

export function parseContentDispositionFilename(header: string | null | undefined): string {
  if (!header) return ''
  // 优先解析 RFC 5987: filename*=UTF-8''...
  const starMatch = header.match(/filename\*\s*=\s*(?:UTF-8''|utf-8'')([^;\r\n]+)/i)
  if (starMatch?.[1]) {
    const raw = starMatch[1].trim().replace(/^"(.*)"$/, '$1')
    try {
      return decodeURIComponent(raw)
    } catch {
      return raw
    }
  }
  const plainMatch = header.match(/filename\s*=\s*(?:"([^"]*)"|([^;\r\n]+))/i)
  const fallback = (plainMatch?.[1] || plainMatch?.[2] || '').trim()
  return fallback
}

export async function downloadFileBlob(id: string, origName?: string): Promise<void> {
  let blob: Blob
  let filename = (origName || '').trim()

  if (filename) {
    blob = await fetchFileBlob(id, 'download')
  } else {
    // 未提供文件名时，尝试从响应头 Content-Disposition 解析服务端保存的原始文件名
    let fetched = false
    let resolvedBlob: Blob | null = null
    try {
      const token = getAccessToken()
      const headers: Record<string, string> = {}
      if (token) headers.Authorization = `Bearer ${token}`
      const resp = await fetch(appPath(`/api/v1/file/objects/${encodeURIComponent(id)}/download`), {
        method: 'GET',
        headers,
      })
      if (resp.ok) {
        const parsed = parseContentDispositionFilename(resp.headers.get('Content-Disposition'))
        if (parsed) filename = parsed
        resolvedBlob = await resp.blob()
        fetched = true
      }
    } catch {
      // 网络或跨域异常时回退到统一 axios 实例
    }
    blob = fetched && resolvedBlob ? resolvedBlob : await fetchFileBlob(id, 'download')
  }

  const url = URL.createObjectURL(blob)
  try {
    const a = document.createElement('a')
    a.href = url
    a.download = filename || 'download'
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
