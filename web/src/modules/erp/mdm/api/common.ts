import { request } from '@/kernel/http'
import { i18n } from '@/kernel/i18n'
import type { PageResult } from '@/kernel/composables/useTable'
import type { MdmCategory } from './category'
import type { MdmUnit } from './unit'
import type { MdmTaxRate, MdmCurrency } from './finance'
import type { MdmPaymentTerm } from './payment-term'
import type { MdmWarehouse, MdmLocation } from './warehouse'
import type { MdmItem } from './item'

const t = (key: string) => i18n.global.t(key)

export const ITEM_TYPE_OPTIONS = [
  { value: 'raw', get label() { return t('mdm.options.itemType.raw') } },
  { value: 'semi', get label() { return t('mdm.options.itemType.semi') } },
  { value: 'finished', get label() { return t('mdm.options.itemType.finished') } },
  { value: 'goods', get label() { return t('mdm.options.itemType.goods') } },
  { value: 'service', get label() { return t('mdm.options.itemType.service') } },
] as const

export const SUPPLY_TYPE_OPTIONS = [
  { value: 'buy', get label() { return t('mdm.options.supplyType.buy') } },
  { value: 'make', get label() { return t('mdm.options.supplyType.make') } },
  { value: 'outsource', get label() { return t('mdm.options.supplyType.outsource') } },
] as const

export const TRACK_MODE_OPTIONS = [
  { value: 'none', get label() { return t('mdm.options.trackMode.none') } },
  { value: 'batch', get label() { return t('mdm.options.trackMode.batch') } },
  { value: 'serial', get label() { return t('mdm.options.trackMode.serial') } },
] as const

export const PARTNER_STATUS_OPTIONS = [
  { value: 'potential', get label() { return t('mdm.options.partnerStatus.potential') }, tagType: 'info' },
  { value: 'active', get label() { return t('mdm.options.partnerStatus.active') }, tagType: 'success' },
  { value: 'frozen', get label() { return t('mdm.options.partnerStatus.frozen') }, tagType: 'warning' },
  { value: 'blacklist', get label() { return t('mdm.options.partnerStatus.blacklist') }, tagType: 'danger' },
] as const

export const PARTNER_GRADE_OPTIONS = ['A', 'B', 'C', 'D'] as const

export const WH_TYPE_OPTIONS = [
  { value: 'normal', get label() { return t('mdm.options.whType.normal') }, tagType: '' },
  { value: 'defect', get label() { return t('mdm.options.whType.defect') }, tagType: 'warning' },
  { value: 'transit', get label() { return t('mdm.options.whType.transit') }, tagType: 'info' },
  { value: 'virtual', get label() { return t('mdm.options.whType.virtual') }, tagType: 'success' },
] as const

export const STATUS_OPTIONS = [
  { value: 'active', get label() { return t('mdm.options.status.active') } },
  { value: 'inactive', get label() { return t('mdm.options.status.inactive') } },
] as const

export const BOM_TYPE_OPTIONS = [
  { value: 'standard', get label() { return t('mdm.options.bomType.standard') }, tagType: 'primary' },
  { value: 'engineering', get label() { return t('mdm.options.bomType.engineering') }, tagType: 'info' },
  { value: 'customer', get label() { return t('mdm.options.bomType.customer') }, tagType: 'warning' },
  { value: 'trial', get label() { return t('mdm.options.bomType.trial') }, tagType: 'success' },
] as const

export const BOM_IMAGE_TAG_OPTIONS = [
  { value: 'assembly', get label() { return t('mdm.options.bomImageTag.assembly') } },
  { value: 'exploded', get label() { return t('mdm.options.bomImageTag.exploded') } },
  { value: 'blueprint', get label() { return t('mdm.options.bomImageTag.blueprint') } },
  { value: 'label', get label() { return t('mdm.options.bomImageTag.label') } },
] as const

export const BOM_DOC_STATUS_OPTIONS = [
  { value: 'draft', get label() { return t('mdm.options.bomDocStatus.draft') }, tagType: 'info' },
  { value: 'pending', get label() { return t('mdm.options.bomDocStatus.pending') }, tagType: 'warning' },
  { value: 'approved', get label() { return t('mdm.options.bomDocStatus.approved') }, tagType: 'success' },
  { value: 'rejected', get label() { return t('mdm.options.bomDocStatus.rejected') }, tagType: 'danger' },
  { value: 'voided', get label() { return t('mdm.options.bomDocStatus.voided') }, tagType: 'info' },
] as const

export const BOM_ITEM_ROLE_OPTIONS = [
  { value: 'required', get label() { return t('mdm.options.bomItemRole.required') }, tagType: 'primary' },
  { value: 'optional', get label() { return t('mdm.options.bomItemRole.optional') }, tagType: 'warning' },
  { value: 'phantom', get label() { return t('mdm.options.bomItemRole.phantom') }, tagType: 'info' },
] as const

export const BOM_SUB_TYPE_OPTIONS = [
  { value: 'replace', get label() { return t('mdm.options.bomSubType.replace') } },
  { value: 'partial', get label() { return t('mdm.options.bomSubType.partial') } },
] as const

export function labelOf(
  options: readonly { value: string; label: string }[],
  val?: string,
): string {
  if (!val) return '-'
  return options.find((o) => o.value === val)?.label ?? val
}

export function unwrapList<T>(res: T[] | PageResult<T> | null | undefined): T[] {
  if (!res) return []
  return Array.isArray(res) ? res : res.list || []
}

/**
 * 入库类单据（采购订单/入库/退料等）的默认仓库：
 * 优先普通仓中的原料仓 → 普通仓 → 任意启用仓库。
 * 仓库列表按 wh_code 排序，不良品仓可能排在首位，不能直接取 list[0]。
 */
export function pickDefaultWarehouse(
  list: MdmWarehouse[] | null | undefined,
): MdmWarehouse | undefined {
  const whs = list || []
  const active = whs.filter((w) => !w.status || w.status === 'active')
  const pool = active.length ? active : whs
  const normal = pool.filter((w) => (w.whType || 'normal') === 'normal')
  const isRaw = (w: MdmWarehouse) => /原料|raw/i.test(`${w.whName || ''}${w.whCode || ''}`)
  return normal.find(isRaw) || normal[0] || pool.find(isRaw) || pool[0]
}

export interface MdmOptionsResp {
  categories: MdmCategory[]
  units: MdmUnit[]
  taxRates: MdmTaxRate[]
  currencies: MdmCurrency[]
  paymentTerms: MdmPaymentTerm[]
  warehouses: MdmWarehouse[]
  locations: MdmLocation[]
  items: MdmItem[]
}

export type MdmOptionKey =
  | 'categories'
  | 'units'
  | 'taxRates'
  | 'currencies'
  | 'paymentTerms'
  | 'warehouses'
  | 'locations'
  | 'items'

export interface MdmOptionPageResult<T> {
  list: T[]
  total: number
  page: number
  pageSize: number
  hasMore: boolean
}

const MDM_OPTIONS_TTL_MS = 30_000
const mdmOptionsCache = new Map<string, { data: MdmOptionsResp; expiresAt: number }>()
const mdmOptionsInflight = new Map<string, Promise<MdmOptionsResp>>()

export function clearMdmOptionsCache() {
  mdmOptionsCache.clear()
  mdmOptionsInflight.clear()
}

/**
 * 获取 MDM 业务页精简只读下拉选项；支持传 include 按需裁剪（如 ['categories', 'units', 'taxRates', 'warehouses']）。
 * 内置并发去重与 30s 短时内存缓存，避免父子组件或短时切换重复触发相同请求。
 */
export const listMdmOptions = (include?: MdmOptionKey[]): Promise<MdmOptionsResp> => {
  const normalized = include && include.length > 0 ? Array.from(new Set(include)).sort() : []
  const cacheKey = normalized.length > 0 ? normalized.join(',') : '__all__'
  const now = Date.now()
  const cached = mdmOptionsCache.get(cacheKey)
  if (cached && cached.expiresAt > now) {
    return Promise.resolve(cached.data)
  }
  const inflight = mdmOptionsInflight.get(cacheKey)
  if (inflight) return inflight

  const req = request<MdmOptionsResp>({
    url: '/mdm/options',
    method: 'GET',
    params: normalized.length > 0 ? { include: cacheKey } : undefined,
  })
    .then((data) => {
      mdmOptionsCache.set(cacheKey, { data, expiresAt: Date.now() + MDM_OPTIONS_TTL_MS })
      return data
    })
    .finally(() => {
      mdmOptionsInflight.delete(cacheKey)
    })

  mdmOptionsInflight.set(cacheKey, req)
  return req
}

/** 向后兼容别名 */
export const getMdmOptions = listMdmOptions

export const pageMdmItems = (params: { keyword?: string; page?: number; pageSize?: number }) =>
  request<MdmOptionPageResult<MdmItem>>({
    url: '/mdm/options/items',
    method: 'GET',
    params,
  })
