import { request } from '@/kernel/http'
import { i18n } from '@/kernel/i18n'

export interface OptionMeta {
  value: string
  label: string
  type?: 'info' | 'primary' | 'success' | 'warning' | 'danger'
}

function makeOption(
  value: string,
  labelKey: string,
  type?: 'info' | 'primary' | 'success' | 'warning' | 'danger',
): OptionMeta {
  return {
    value,
    type,
    get label() {
      return String(i18n.global.t(labelKey))
    },
  }
}

export const DOC_STATUS_OPTIONS: OptionMeta[] = [
  makeOption('draft', 'sal.common.docStatus.draft', 'info'),
  makeOption('pending', 'sal.common.docStatus.pending', 'warning'),
  makeOption('rejected', 'sal.common.docStatus.rejected', 'danger'),
  makeOption('approved', 'sal.common.docStatus.approved', 'success'),
  makeOption('voided', 'sal.common.docStatus.voided', 'info'),
]

export const EXEC_STATUS_OPTIONS: OptionMeta[] = [
  makeOption('none', 'sal.common.execStatus.none', 'info'),
  makeOption('partial', 'sal.common.execStatus.partial', 'warning'),
  makeOption('done', 'sal.common.execStatus.done', 'success'),
]

export const SHIP_STATUS_OPTIONS: OptionMeta[] = [
  makeOption('pending', 'sal.common.shipStatus.pending', 'info'),
  makeOption('shipped', 'sal.common.shipStatus.shipped', 'primary'),
  makeOption('delivered', 'sal.common.shipStatus.delivered', 'success'),
  makeOption('cancelled', 'sal.common.shipStatus.cancelled', 'danger'),
]

export const RETURN_TYPE_OPTIONS: OptionMeta[] = [
  makeOption('good', 'sal.common.returnType.good', 'success'),
  makeOption('defect', 'sal.common.returnType.defect', 'danger'),
]

export const SOURCE_CHANNEL_OPTIONS: OptionMeta[] = [
  makeOption('manual', 'sal.common.sourceChannelMap.manual', 'info'),
  makeOption('push', 'sal.common.sourceChannelMap.push', 'primary'),
  makeOption('import', 'sal.common.sourceChannelMap.import', 'warning'),
  makeOption('mcp', 'sal.common.sourceChannelMap.mcp', 'success'),
  makeOption('system', 'sal.common.sourceChannelMap.system', 'primary'),
]

export const PRICE_SOURCE_OPTIONS: OptionMeta[] = [
  makeOption('customer_price_list', 'sal.common.priceSourceMap.customer_price_list', 'success'),
  makeOption('level_price_list', 'sal.common.priceSourceMap.level_price_list', 'primary'),
  makeOption('history_so', 'sal.common.priceSourceMap.history_so', 'warning'),
  makeOption('ref_price', 'sal.common.priceSourceMap.ref_price', 'info'),
  makeOption('manual', 'sal.common.priceSourceMap.manual', 'info'),
]

export function metaOf(options: OptionMeta[], val?: string): OptionMeta {
  return options.find((o) => o.value === val) || { value: val || '', label: val || '-', type: 'info' }
}

export function todayStr(): string {
  return new Date().toISOString().slice(0, 10)
}

export function addDaysStr(days: number): string {
  const d = new Date()
  d.setDate(d.getDate() + days)
  return d.toISOString().slice(0, 10)
}

export function formatDate(v?: string | null): string {
  if (!v) return '-'
  return String(v).slice(0, 10)
}

export function formatMoney(v?: string | number | null): string {
  if (v === undefined || v === null || v === '') return '-'
  const n = Number(v)
  return Number.isFinite(n)
    ? n.toLocaleString('zh-CN', { minimumFractionDigits: 2, maximumFractionDigits: 2 })
    : String(v)
}

export function formatPrice(v?: string | number | null): string {
  if (v === undefined || v === null || v === '') return '-'
  const n = Number(v)
  if (!Number.isFinite(n)) return String(v)
  const fixed = n.toFixed(4).replace(/0+$/, '')
  const parts = fixed.split('.')
  if (parts.length === 1) return `${parts[0]}.00`
  if (parts[1].length < 2) return `${parts[0]}.${parts[1].padEnd(2, '0')}`
  return fixed
}

export function formatQty(v?: string | number | null): string {
  if (v === undefined || v === null || v === '') return '0'
  const n = Number(v)
  return Number.isFinite(n) ? Number(n.toFixed(4)).toString() : String(v)
}

export interface SalAuditFields {
  deptName?: string | null
  createdByName?: string | null
  createdAt?: string | null
  updatedByName?: string | null
  updatedAt?: string | null
  approvedByName?: string | null
  approvedAt?: string | null
}

export interface PageResult<T> {
  list: T[]
  total: number
  page: number
  pageSize: number
}

export interface SalLineChange {
  changeId: string
  changeBillNo: string
  changeSeq: number
  changeType: string
  changeReason: string
  approvedAt?: string | null
  oldQty: string
  newQty: string
  executedQty: string
  oldPrice?: string | null
  newPrice?: string | null
  oldPriceWithTax?: string | null
  newPriceWithTax?: string | null
  oldTaxRate: string
  newTaxRate: string
  oldExpectedDate?: string
  newExpectedDate?: string
  oldClosed: boolean
  newClosed: boolean
  remark?: string
}

export const listLineChanges = (srcType: string, srcLineId: string) =>
  request<{ list: SalLineChange[]; total: number }>({
    url: '/sal/line-changes',
    method: 'GET',
    params: { srcType, srcLineId },
  })

export interface SalOrgUser {
  id: string
  deptId?: string | null
  deptName?: string
  username: string
  nickname: string
}

export interface SalOrgDept {
  id: string
  parentId?: string | null
  name: string
}

export interface SalCustomerOption {
  id: string
  customerCode: string
  customerName: string
  shortName?: string
  currencyCode?: string
  priceLevel?: string
  paymentTermId?: string | null
}

export interface SalTaxRateOption {
  id: string
  taxCode: string
  taxName: string
  rate: string | number
  isDefault?: boolean
}

export interface SalCurrencyOption {
  id: string
  currencyCode: string
  currencyName: string
  symbol?: string
  exchangeRate: string | number
  isBase?: boolean
}

export interface SalPaymentTermOption {
  id: string
  termCode: string
  termName: string
  creditDays: number
}

export interface SalItemOption {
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
  refSalPrice?: string | number | null
}

export interface SalWarehouseOption {
  id: string
  whCode: string
  whName: string
  whType: string
  managerId?: string | null
  allowNegative: boolean
  enableLocation: boolean
  status: string
}

export interface SalLocationOption {
  id: string
  warehouseId: string
  locCode: string
  locName: string
}

export interface SalOrgOptions {
  users: SalOrgUser[]
  depts: SalOrgDept[]
  customers: SalCustomerOption[]
  taxRates: SalTaxRateOption[]
  currencies: SalCurrencyOption[]
  paymentTerms: SalPaymentTermOption[]
  items: SalItemOption[]
  warehouses: SalWarehouseOption[]
  locations: SalLocationOption[]
}

export type SalOrgOptionKey =
  | 'users'
  | 'depts'
  | 'customers'
  | 'taxRates'
  | 'currencies'
  | 'paymentTerms'
  | 'items'
  | 'warehouses'
  | 'locations'

export interface SalOptionPageResult<T> {
  list: T[]
  total: number
  page: number
  pageSize: number
  hasMore: boolean
}

const SAL_ORG_OPTIONS_TTL_MS = 30_000
const salOrgOptionsCache = new Map<string, { data: SalOrgOptions; expiresAt: number }>()
const salOrgOptionsInflight = new Map<string, Promise<SalOrgOptions>>()

export function clearSalOrgOptionsCache() {
  salOrgOptionsCache.clear()
  salOrgOptionsInflight.clear()
}

/**
 * 获取销售公用下拉选项；支持传 include 按需裁剪（如 ['warehouses', 'currencies', 'taxRates']）。
 * 内置并发去重与 30s 短时内存缓存，避免父子组件或短时切换重复触发相同请求。
 */
export const listSalOrgOptions = (include?: SalOrgOptionKey[]): Promise<SalOrgOptions> => {
  const normalized = include && include.length > 0 ? Array.from(new Set(include)).sort() : []
  const cacheKey = normalized.length > 0 ? normalized.join(',') : '__all__'
  const now = Date.now()
  const cached = salOrgOptionsCache.get(cacheKey)
  if (cached && cached.expiresAt > now) {
    return Promise.resolve(cached.data)
  }
  const inflight = salOrgOptionsInflight.get(cacheKey)
  if (inflight) return inflight

  const req = request<SalOrgOptions>({
    url: '/sal/org-options',
    method: 'GET',
    params: normalized.length > 0 ? { include: cacheKey } : undefined,
  })
    .then((data) => {
      salOrgOptionsCache.set(cacheKey, { data, expiresAt: Date.now() + SAL_ORG_OPTIONS_TTL_MS })
      return data
    })
    .finally(() => {
      salOrgOptionsInflight.delete(cacheKey)
    })

  salOrgOptionsInflight.set(cacheKey, req)
  return req
}

export const pageSalCustomerOptions = (params: { keyword?: string; page?: number; pageSize?: number }) =>
  request<SalOptionPageResult<SalCustomerOption>>({
    url: '/sal/options/customers',
    method: 'GET',
    params,
  })

export const pageSalItemOptions = (params: { keyword?: string; page?: number; pageSize?: number }) =>
  request<SalOptionPageResult<SalItemOption>>({
    url: '/sal/options/items',
    method: 'GET',
    params,
  })
