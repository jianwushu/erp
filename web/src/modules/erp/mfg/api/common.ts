import { request } from '@/kernel/http'
import { i18n } from '@/kernel/i18n'
import type { MdmBom } from '@/modules/erp/mdm/api'

export type TagType = 'primary' | 'success' | 'warning' | 'danger' | 'info'

export interface OptionMeta {
  value: string
  readonly label: string
  tagType?: TagType
}

function makeOption(value: string, labelKey: string, tagType?: TagType): OptionMeta {
  return {
    value,
    get label() {
      return i18n.global.t(labelKey)
    },
    tagType,
  }
}

export const DOC_STATUS_OPTIONS: readonly OptionMeta[] = [
  makeOption('draft', 'mfg.common.docStatus.draft', 'info'),
  makeOption('pending', 'mfg.common.docStatus.pending', 'warning'),
  makeOption('approved', 'mfg.common.docStatus.approved', 'success'),
  makeOption('rejected', 'mfg.common.docStatus.rejected', 'danger'),
  makeOption('voided', 'mfg.common.docStatus.voided', 'info'),
]

export const PICK_TYPE_OPTIONS: readonly OptionMeta[] = [
  makeOption('kit', 'mfg.common.pickType.kit', 'primary'),
  makeOption('line', 'mfg.common.pickType.line', 'info'),
  makeOption('over', 'mfg.common.pickType.over', 'danger'),
]

export const RETURN_TYPE_OPTIONS: readonly OptionMeta[] = [
  makeOption('surplus', 'mfg.common.returnType.surplus', 'info'),
  makeOption('defect', 'mfg.common.returnType.defect', 'danger'),
]

export function metaOf(options: readonly OptionMeta[], value?: string): OptionMeta {
  if (!value) return { value: '', label: '-', tagType: 'info' }
  return options.find((o) => o.value === value) || { value, label: value, tagType: 'info' }
}

export function formatQty(val?: string | number | null): string {
  if (val === null || val === undefined || val === '') return '0'
  const n = Number(val)
  if (Number.isNaN(n)) return String(val)
  return Number.isInteger(n) ? String(n) : n.toFixed(4).replace(/\.?0+$/, '')
}

export function formatPrice(val?: string | number | null): string {
  if (val === null || val === undefined || val === '') return '-'
  const n = Number(val)
  if (Number.isNaN(n)) return String(val)
  if (n === 0) return '0.00'
  const s = n.toFixed(6).replace(/0+$/, '')
  const parts = s.split('.')
  if (!parts[1] || parts[1].length < 2) return n.toFixed(2)
  return s
}

export function formatMoney(val?: string | number | null): string {
  if (val === null || val === undefined || val === '') return '-'
  const n = Number(val)
  if (Number.isNaN(n)) return String(val)
  return n.toLocaleString('zh-CN', { minimumFractionDigits: 2, maximumFractionDigits: 2 })
}

export function formatDate(val?: string | null): string {
  if (!val) return '-'
  return val.slice(0, 10)
}

export function todayStr(): string {
  return new Date().toISOString().slice(0, 10)
}

export function toSerialList(raw: unknown): string[] {
  if (Array.isArray(raw)) return raw.map((x) => String(x).trim()).filter(Boolean)
  if (typeof raw === 'string') {
    return raw
      .split(/[,，;；\n]/)
      .map((s) => s.trim())
      .filter(Boolean)
  }
  return []
}

export interface MfgOrgUser {
  id: string
  deptId?: string | null
  deptName?: string
  username: string
  nickname: string
}

export interface MfgOrgDept {
  id: string
  parentId?: string | null
  name: string
}

export interface MfgItemOption {
  id: string
  itemCode: string
  itemName: string
  spec?: string
  model?: string
  itemType: string
  supplyType: string
  categoryId?: string | null
  baseUnitId: string
  baseUnitName?: string
  trackMode: string
  defaultWhId?: string | null
}

export interface MfgWarehouseOption {
  id: string
  whCode: string
  whName: string
  whType: string
  managerId?: string | null
  allowNegative: boolean
  enableLocation: boolean
  status: string
}

export interface MfgLocationOption {
  id: string
  warehouseId: string
  locCode: string
  locName: string
}

export interface MfgOrgOptions {
  users: MfgOrgUser[]
  depts: MfgOrgDept[]
  items: MfgItemOption[]
  warehouses: MfgWarehouseOption[]
  locations: MfgLocationOption[]
}

export type MfgOrgOptionKey = 'users' | 'depts' | 'items' | 'warehouses' | 'locations'

export interface MfgOptionPageResult<T> {
  list: T[]
  total: number
  page: number
  pageSize: number
  hasMore: boolean
}

export interface MfgOrderOption {
  id: string
  billNo: string
  itemId: string
  itemCode: string
  itemName: string
  trackMode?: string
  unitId: string
  planQty: string | number
  completedQty: string | number
  docStatus: string
  mfgStatus: string
  targetWhId?: string
  planTrackNo?: string
}

const MFG_ORG_OPTIONS_TTL_MS = 30_000
const mfgOrgOptionsCache = new Map<string, { data: MfgOrgOptions; expiresAt: number }>()
const mfgOrgOptionsInflight = new Map<string, Promise<MfgOrgOptions>>()

export function clearMfgOrgOptionsCache() {
  mfgOrgOptionsCache.clear()
  mfgOrgOptionsInflight.clear()
}

/**
 * 获取生产域公用下拉选项；支持传 include 按需裁剪（如 ['warehouses']）。
 * 内置并发去重与 30s 短时内存缓存，避免父子组件或短时切换重复触发相同请求。
 */
export const listMfgOrgOptions = (include?: MfgOrgOptionKey[]): Promise<MfgOrgOptions> => {
  const normalized = include && include.length > 0 ? Array.from(new Set(include)).sort() : []
  const cacheKey = normalized.length > 0 ? normalized.join(',') : '__all__'
  const now = Date.now()
  const cached = mfgOrgOptionsCache.get(cacheKey)
  if (cached && cached.expiresAt > now) {
    return Promise.resolve(cached.data)
  }
  const inflight = mfgOrgOptionsInflight.get(cacheKey)
  if (inflight) return inflight

  const req = request<MfgOrgOptions>({
    url: '/mfg/org-options',
    method: 'GET',
    params: normalized.length > 0 ? { include: cacheKey } : undefined,
  })
    .then((data) => {
      mfgOrgOptionsCache.set(cacheKey, { data, expiresAt: Date.now() + MFG_ORG_OPTIONS_TTL_MS })
      return data
    })
    .finally(() => {
      mfgOrgOptionsInflight.delete(cacheKey)
    })

  mfgOrgOptionsInflight.set(cacheKey, req)
  return req
}

export const pageMfgItems = (params: { keyword?: string; page?: number; pageSize?: number }) =>
  request<MfgOptionPageResult<MfgItemOption>>({
    url: '/mfg/options/items',
    method: 'GET',
    params,
  })

export const listMfgBomOptions = (itemId: string) =>
  request<MdmBom[]>({ url: `/mfg/bom-options/${itemId}`, method: 'GET' })

export const listMfgOrderOptions = (params?: { keyword?: string; mfgStatus?: string }) =>
  request<MfgOrderOption[]>({ url: '/mfg/order-options', method: 'GET', params })
