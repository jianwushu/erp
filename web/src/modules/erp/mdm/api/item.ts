import { request } from '@/kernel/http'
import type { PageResult } from '@/kernel/composables/useTable'
import type { FileMeta } from '@/modules/platform/api'

export interface MdmItemUom {
  id?: string
  itemId?: string
  unitId: string
  unitCode?: string
  unitName?: string
  conversionRate: string | number
  barcode?: string
  isPurDefault: boolean
  isSalDefault: boolean
}

export interface MdmItemImage {
  id?: string
  itemId?: string
  fileId: string
  origName?: string
  mimeType?: string
  sizeBytes?: number
  tag?: string
  isCover: boolean
  sort: number
}

export interface MdmItem {
  id: string
  itemCode: string
  itemName: string
  spec: string
  model: string
  barcode: string
  categoryId?: string | null
  categoryName?: string
  itemType: string
  needStock?: boolean
  supplyType: string
  baseUnitId: string
  baseUnitCode?: string
  baseUnitName?: string
  trackMode: string
  enableExpiry: boolean
  shelfLifeDays: number
  needInspect?: boolean
  safetyStock: string | number
  minStock: string | number
  maxStock: string | number
  leadTimeDays: number
  refPurPrice?: string | number | null
  refSalPrice?: string | number | null
  stdCost?: string | number | null
  stdLaborCost?: string | number | null
  stdOverheadCost?: string | number | null
  defaultTaxRateId?: string | null
  defaultWhId?: string | null
  coverFileId?: string | null
  extAttrs?: Record<string, any>
  status: string
  remark?: string
  bomCount?: number
  defaultBomId?: string | null
  defaultBomCode?: string
  defaultBomVersion?: string
  uoms?: MdmItemUom[]
  images?: MdmItemImage[]
  createdAt?: string
  updatedAt?: string
}

export const listItems = (params?: {
  keyword?: string
  categoryId?: string
  itemType?: string
  supplyType?: string
  status?: string
  page?: number
  pageSize?: number
}) => request<PageResult<MdmItem>>({ url: '/mdm/items', method: 'GET', params })

export const getItem = (id: string) =>
  request<MdmItem>({ url: `/mdm/items/${id}`, method: 'GET' })

export const createItem = (data: Partial<MdmItem>) =>
  request<MdmItem>({ url: '/mdm/items', method: 'POST', data })

export const updateItem = (id: string, data: Partial<MdmItem>) =>
  request<MdmItem>({ url: `/mdm/items/${id}`, method: 'PUT', data })

export const deleteItem = (id: string) =>
  request<void>({ url: `/mdm/items/${id}`, method: 'DELETE' })

export const updateItemStatus = (id: string, status: string) =>
  request<void>({ url: `/mdm/items/${id}/status`, method: 'PUT', data: { status } })

export const uploadItemMedia = (file: File, opts?: { bizId?: string; tag?: string }) => {
  const fd = new FormData()
  fd.append('file', file)
  if (opts?.bizId) fd.append('bizId', opts.bizId)
  if (opts?.tag) fd.append('tag', opts.tag)
  return request<FileMeta>({
    url: '/mdm/items/media',
    method: 'POST',
    data: fd,
    headers: { 'Content-Type': 'multipart/form-data' },
  })
}

export const deleteItemMedia = (fileId: string) =>
  request<void>({ url: `/mdm/items/media/${fileId}`, method: 'DELETE' })
