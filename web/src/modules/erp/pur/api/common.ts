import { request } from '@/kernel/http'
import { i18n } from '@/kernel/i18n'

export interface PurOrgUser {
  id: string
  deptId?: string | null
  deptName?: string
  username: string
  nickname: string
}

export interface PurOrgDept {
  id: string
  parentId?: string | null
  name: string
}

export interface PurSupplierOption {
  id: string
  supplierCode: string
  supplierName: string
  shortName?: string
  currencyCode?: string
}

export interface PurTaxRateOption {
  id: string
  taxCode: string
  taxName: string
  rate: string | number
  isDefault: boolean
}

export interface PurCurrencyOption {
  id: string
  currencyCode: string
  currencyName: string
  symbol: string
  exchangeRate: string | number
  isBase: boolean
}

export interface PurItemOption {
  id: string
  itemCode: string
  itemName: string
  spec?: string
  model?: string
  itemType: string
  needStock?: boolean
  supplyType: string
  categoryId?: string | null
  baseUnitId: string
  baseUnitName?: string
  trackMode: string
  enableExpiry?: boolean
  shelfLifeDays?: number
  needInspect?: boolean
  defaultWhId?: string | null
}

export interface PurWarehouseOption {
  id: string
  whCode: string
  whName: string
  whType: string
  managerId?: string | null
  allowNegative: boolean
  enableLocation: boolean
  status: string
}

export interface PurLocationOption {
  id: string
  warehouseId: string
  locCode: string
  locName: string
}

export interface PurPaymentTermOption {
  id: string
  termCode: string
  termName: string
  creditDays: number
}

export interface PurOrgOptions {
  users: PurOrgUser[]
  depts: PurOrgDept[]
  suppliers: PurSupplierOption[]
  taxRates: PurTaxRateOption[]
  currencies: PurCurrencyOption[]
  paymentTerms?: PurPaymentTermOption[]
  items: PurItemOption[]
  warehouses: PurWarehouseOption[]
  locations: PurLocationOption[]
}

export type PurOrgOptionKey =
  | 'users'
  | 'depts'
  | 'suppliers'
  | 'taxRates'
  | 'currencies'
  | 'paymentTerms'
  | 'items'
  | 'warehouses'
  | 'locations'

export interface PurOptionPageResult<T> {
  list: T[]
  total: number
  page: number
  pageSize: number
  hasMore: boolean
}

const PUR_ORG_OPTIONS_TTL_MS = 30_000
const purOrgOptionsCache = new Map<string, { data: PurOrgOptions; expiresAt: number }>()
const purOrgOptionsInflight = new Map<string, Promise<PurOrgOptions>>()

export function clearPurOrgOptionsCache() {
  purOrgOptionsCache.clear()
  purOrgOptionsInflight.clear()
}

/**
 * 获取采购公用下拉选项；支持传 include 按需裁剪（如 ['warehouses', 'currencies', 'taxRates']）。
 * 内置按 include 并发去重与 30s 短时内存缓存，避免父子组件或短时切页重复请求。
 */
export const listPurOrgOptions = (include?: PurOrgOptionKey[]): Promise<PurOrgOptions> => {
  const normalized = include && include.length > 0 ? Array.from(new Set(include)).sort() : []
  const cacheKey = normalized.length > 0 ? normalized.join(',') : '__all__'
  const now = Date.now()
  const cached = purOrgOptionsCache.get(cacheKey)
  if (cached && cached.expiresAt > now) {
    return Promise.resolve(cached.data)
  }
  const inflight = purOrgOptionsInflight.get(cacheKey)
  if (inflight) return inflight

  const req = request<PurOrgOptions>({
    url: '/pur/org-options',
    method: 'GET',
    params: normalized.length > 0 ? { include: cacheKey } : undefined,
  })
    .then((data) => {
      purOrgOptionsCache.set(cacheKey, { data, expiresAt: Date.now() + PUR_ORG_OPTIONS_TTL_MS })
      return data
    })
    .finally(() => {
      purOrgOptionsInflight.delete(cacheKey)
    })

  purOrgOptionsInflight.set(cacheKey, req)
  return req
}

export const pagePurSuppliers = (params: { keyword?: string; page?: number; pageSize?: number }) =>
  request<PurOptionPageResult<PurSupplierOption>>({
    url: '/pur/options/suppliers',
    method: 'GET',
    params,
  })

export const pagePurItems = (params: { keyword?: string; page?: number; pageSize?: number }) =>
  request<PurOptionPageResult<PurItemOption>>({
    url: '/pur/options/items',
    method: 'GET',
    params,
  })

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

export const PURCHASE_MODE_OPTIONS: OptionMeta[] = [
  makeOption('formal', 'pur.common.purchaseMode.formal', 'primary'),
  makeOption('sporadic', 'pur.common.purchaseMode.sporadic', 'warning'),
]

export const PLATFORM_TYPE_OPTIONS: OptionMeta[] = [
  makeOption('jd', 'pur.common.platformType.jd', 'danger'),
  makeOption('taobao', 'pur.common.platformType.taobao', 'warning'),
  makeOption('1688', 'pur.common.platformType.1688', 'primary'),
  makeOption('pdd', 'pur.common.platformType.pdd', 'danger'),
  makeOption('offline_store', 'pur.common.platformType.offline_store', 'success'),
  makeOption('other', 'pur.common.platformType.other', 'info'),
]

export function purchaseModeMeta(mode?: string): OptionMeta {
  return PURCHASE_MODE_OPTIONS.find((o) => o.value === mode) || PURCHASE_MODE_OPTIONS[0]
}

export function platformTypeLabel(code?: string): string {
  if (!code) return ''
  return PLATFORM_TYPE_OPTIONS.find((o) => o.value === code)?.label || code
}

export const DOC_STATUS_OPTIONS: readonly OptionMeta[] = [
  makeOption('draft', 'pur.common.docStatus.draft', 'info'),
  makeOption('pending', 'pur.common.docStatus.pending', 'warning'),
  makeOption('approved', 'pur.common.docStatus.approved', 'success'),
  makeOption('rejected', 'pur.common.docStatus.rejected', 'danger'),
  makeOption('voided', 'pur.common.docStatus.voided', 'info'),
]

export const EXEC_STATUS_OPTIONS: readonly OptionMeta[] = [
  makeOption('none', 'pur.common.execStatus.none', 'info'),
  makeOption('partial', 'pur.common.execStatus.partial', 'warning'),
  makeOption('done', 'pur.common.execStatus.done', 'success'),
]

export const SOURCE_CHANNEL_OPTIONS: readonly OptionMeta[] = [
  makeOption('manual', 'pur.common.sourceChannel.manual', 'info'),
  makeOption('push', 'pur.common.sourceChannel.push', 'primary'),
  makeOption('import', 'pur.common.sourceChannel.import', 'warning'),
  makeOption('mcp', 'pur.common.sourceChannel.mcp', 'success'),
  makeOption('system', 'pur.common.sourceChannel.system', 'primary'),
]

export const PRICE_SOURCE_OPTIONS: readonly OptionMeta[] = [
  makeOption('price_list', 'pur.common.priceSource.price_list', 'success'),
  makeOption('general_price_list', 'pur.common.priceSource.general_price_list', 'primary'),
  makeOption('quote', 'pur.common.priceSource.quote', 'primary'),
  makeOption('last_po', 'pur.common.priceSource.last_po', 'warning'),
  makeOption('ref_price', 'pur.common.priceSource.ref_price', 'info'),
  makeOption('manual', 'pur.common.priceSource.manual', 'info'),
]

export const PRICE_SCOPE_OPTIONS: readonly OptionMeta[] = [
  makeOption('supplier', 'pur.common.priceScope.supplier', 'primary'),
  makeOption('general', 'pur.common.priceScope.general', 'success'),
]

export const PRICE_TYPE_OPTIONS: readonly OptionMeta[] = [
  makeOption('purchase', 'pur.common.priceType.purchase', 'primary'),
  makeOption('outsource', 'pur.common.priceType.outsource', 'warning'),
  makeOption('vmi', 'pur.common.priceType.vmi', 'info'),
]

export const PRICE_LIST_EFF_STATUS_OPTIONS: readonly OptionMeta[] = [
  makeOption('active', 'pur.common.priceListEffStatus.active', 'success'),
  makeOption('pending_effective', 'pur.common.priceListEffStatus.pending_effective', 'warning'),
  makeOption('expired', 'pur.common.priceListEffStatus.expired', 'info'),
  makeOption('closed', 'pur.common.priceListEffStatus.closed', 'danger'),
]

export const RFQ_STATUS_OPTIONS: readonly OptionMeta[] = [
  makeOption('draft', 'pur.common.rfqStatus.draft', 'info'),
  makeOption('inquiring', 'pur.common.rfqStatus.inquiring', 'primary'),
  makeOption('evaluating', 'pur.common.rfqStatus.evaluating', 'warning'),
  makeOption('awarded', 'pur.common.rfqStatus.awarded', 'success'),
  makeOption('closed', 'pur.common.rfqStatus.closed', 'danger'),
]

export const QUOTE_STATUS_OPTIONS: readonly OptionMeta[] = [
  makeOption('draft', 'pur.common.quoteStatus.draft', 'info'),
  makeOption('confirmed', 'pur.common.quoteStatus.confirmed', 'primary'),
  makeOption('awarded', 'pur.common.quoteStatus.awarded', 'success'),
  makeOption('rejected', 'pur.common.quoteStatus.rejected', 'danger'),
  makeOption('expired', 'pur.common.quoteStatus.expired', 'warning'),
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
  if (!parts[1] || parts[1].length < 2) {
    return n.toFixed(2)
  }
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

export function formatDateTime(val?: string | null): string {
  if (!val) return '-'
  return val.replace('T', ' ').slice(0, 19)
}

export function toNumber(val?: string | number | null): number {
  if (val === null || val === undefined || val === '') return 0
  const n = Number(val)
  return Number.isNaN(n) ? 0 : n
}

export function todayStr(): string {
  return new Date().toISOString().slice(0, 10)
}

export function addDaysStr(days: number): string {
  const d = new Date()
  d.setDate(d.getDate() + days)
  return d.toISOString().slice(0, 10)
}

export interface ExtOrderCheckMatch {
  id: string
  billNo: string
  billDate: string
  docStatus: string
  shopName?: string
  extOrderNo: string
}

export interface PurLineChange {
  changeId: string
  changeBillNo: string
  changeSeq: number
  changeType: 'add' | 'modify' | 'cancel' | string
  changeReason?: string
  approvedAt?: string | null
  oldQty: string | number
  newQty: string | number
  executedQty: string | number
  oldPrice?: string | number | null
  newPrice?: string | number | null
  oldPriceWithTax?: string | number | null
  newPriceWithTax?: string | number | null
  oldTaxRate: string | number
  newTaxRate: string | number
  oldExpectedDate?: string
  newExpectedDate?: string
  oldClosed: boolean
  newClosed: boolean
  minQty?: string | number
  oldLeadTimeDays?: number
  newLeadTimeDays?: number
  remark?: string
}

/** 查询上游单据行（pur_order 采购订单行 / pur_requisition 采购申请行 / pur_price_list 采购价目表行）的变更明细 */
export const listLineChanges = (
  srcType: 'pur_order' | 'pur_requisition' | 'pur_price_list',
  srcLineId: string,
) =>
  srcType === 'pur_price_list'
    ? request<{ list: PurLineChange[]; total: number }>({
        url: '/pur/price-lists/line-changes',
        method: 'GET',
        params: { srcLineId },
      })
    : request<{ list: PurLineChange[]; total: number }>({
        url: '/pur/line-changes',
        method: 'GET',
        params: { srcType, srcLineId },
      })
