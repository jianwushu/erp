import { request } from '@/kernel/http'
import { i18n } from '@/kernel/i18n'

export interface InvItemOption {
  id: string
  itemCode: string
  itemName: string
  spec?: string
  model?: string
  itemType: string
  supplyType: string
  categoryId?: string
  baseUnitId: string
  baseUnitName?: string
  trackMode: string
  defaultWhId?: string
}

export interface InvWarehouseOption {
  id: string
  whCode: string
  whName: string
  whType: string
  allowNegative: boolean
  enableLocation: boolean
  status: string
}

export interface InvCategoryOption {
  id: string
  parentId?: string
  catCode: string
  catName: string
}

export interface InvLocationOption {
  id: string
  warehouseId: string
  locCode: string
  locName: string
}

export interface InvOrgUserOption {
  id: string
  deptId?: string | null
  deptName?: string
  username: string
  nickname: string
}

export interface InvOrgDeptOption {
  id: string
  parentId?: string | null
  name: string
}

export interface InvTaxRateOption {
  id: string
  taxCode: string
  taxName: string
  rate: string | number
  isDefault: boolean
}

export interface InvOptionsResp {
  items: InvItemOption[]
  warehouses: InvWarehouseOption[]
  categories: InvCategoryOption[]
  locations: InvLocationOption[]
  users?: InvOrgUserOption[]
  depts?: InvOrgDeptOption[]
  taxRates?: InvTaxRateOption[]
}

export type InvOptionKey = 'items' | 'warehouses' | 'categories' | 'locations' | 'users' | 'depts' | 'taxRates'

export interface InvOptionPageResult<T> {
  list: T[]
  total: number
  page: number
  pageSize: number
  hasMore: boolean
}

const INV_OPTIONS_TTL_MS = 30_000
const invOptionsCache = new Map<string, { data: InvOptionsResp; expiresAt: number }>()
const invOptionsInflight = new Map<string, Promise<InvOptionsResp>>()

export function clearInvOptionsCache() {
  invOptionsCache.clear()
  invOptionsInflight.clear()
}

/**
 * 获取库存公用下拉选项；支持传 include 按需裁剪（如 ['warehouses', 'locations']）。
 * 内置并发去重与 30s 短时内存缓存，避免父子组件或短时切页重复请求。
 */
export const getInvOptions = (params?: {
  warehouseId?: string
  keyword?: string
  include?: InvOptionKey[]
}): Promise<InvOptionsResp> => {
  const normalized =
    params?.include && params.include.length > 0
      ? Array.from(new Set(params.include)).sort()
      : []
  const includeStr = normalized.length > 0 ? normalized.join(',') : ''
  const wh = params?.warehouseId?.trim() || ''
  const kw = params?.keyword?.trim() || ''
  const cacheKey = `${includeStr || '__all__'}|wh=${wh}|kw=${kw}`

  const now = Date.now()
  const cached = invOptionsCache.get(cacheKey)
  if (cached && cached.expiresAt > now) {
    return Promise.resolve(cached.data)
  }
  const inflight = invOptionsInflight.get(cacheKey)
  if (inflight) return inflight

  const req = request<InvOptionsResp>({
    url: '/inv/options',
    method: 'GET',
    params: {
      warehouseId: wh || undefined,
      keyword: kw || undefined,
      include: includeStr || undefined,
    },
  })
    .then((data) => {
      invOptionsCache.set(cacheKey, { data, expiresAt: Date.now() + INV_OPTIONS_TTL_MS })
      return data
    })
    .finally(() => {
      invOptionsInflight.delete(cacheKey)
    })

  invOptionsInflight.set(cacheKey, req)
  return req
}

export const listInvOptions = (include?: InvOptionKey[], warehouseId?: string): Promise<InvOptionsResp> =>
  getInvOptions({ include, warehouseId })

export const pageInvItems = (params: { keyword?: string; page?: number; pageSize?: number }) =>
  request<InvOptionPageResult<InvItemOption>>({
    url: '/inv/options/items',
    method: 'GET',
    params,
  })

export type TagType = 'primary' | 'success' | 'warning' | 'danger' | 'info'

export interface OptionMeta {
  value: string
  label: string
  tagType?: TagType
}

function opt(value: string, labelKey: string, tagType?: TagType): OptionMeta {
  return {
    value,
    get label() {
      return i18n.global.t(labelKey)
    },
    ...(tagType ? { tagType } : {}),
  }
}

export const STOCK_STATUS_OPTIONS: readonly OptionMeta[] = [
  opt('normal', 'inv.options.stockStatus.normal', 'success'),
  opt('inspect', 'inv.options.stockStatus.inspect', 'warning'),
  opt('frozen', 'inv.options.stockStatus.frozen', 'danger'),
]

export const DIRECTION_OPTIONS: readonly OptionMeta[] = [
  opt('in', 'inv.options.direction.in', 'success'),
  opt('out', 'inv.options.direction.out', 'warning'),
]

export const DOC_STATUS_OPTIONS: readonly OptionMeta[] = [
  opt('draft', 'inv.options.docStatus.draft', 'info'),
  opt('pending', 'inv.options.docStatus.pending', 'warning'),
  opt('approved', 'inv.options.docStatus.approved', 'success'),
  opt('rejected', 'inv.options.docStatus.rejected', 'danger'),
  opt('voided', 'inv.options.docStatus.voided', 'info'),
]

export const BILL_TYPE_OPTIONS: readonly OptionMeta[] = [
  opt('inv_init', 'inv.options.billType.inv_init'),
  opt('inv_other_in', 'inv.options.billType.inv_other_in'),
  opt('inv_other_out', 'inv.options.billType.inv_other_out'),
  opt('inv_requisition', 'inv.options.billType.inv_requisition'),
  opt('inv_transfer', 'inv.options.billType.inv_transfer'),
  opt('inv_count_diff', 'inv.options.billType.inv_count_diff'),
  opt('pur_order', 'inv.options.billType.pur_order'),
  opt('pur_receipt', 'inv.options.billType.pur_receipt'),
  opt('pur_return', 'inv.options.billType.pur_return'),
  opt('sal_order', 'inv.options.billType.sal_order'),
  opt('sal_outbound', 'inv.options.billType.sal_outbound'),
  opt('sal_return', 'inv.options.billType.sal_return'),
  opt('mfg_order', 'inv.options.billType.mfg_order'),
  opt('mfg_pick', 'inv.options.billType.mfg_pick'),
  opt('mfg_return', 'inv.options.billType.mfg_return'),
  opt('mfg_receipt', 'inv.options.billType.mfg_receipt'),
]

export const OTHER_IN_REASON_OPTIONS: readonly OptionMeta[] = [
  opt('sample', 'inv.options.otherInReason.sample'),
  opt('gift', 'inv.options.otherInReason.gift'),
  opt('assembly', 'inv.options.otherInReason.assembly'),
  opt('return', 'inv.options.otherInReason.return'),
  opt('other', 'inv.options.otherInReason.other'),
]

export const OTHER_OUT_REASON_OPTIONS: readonly OptionMeta[] = [
  opt('internal_use', 'inv.options.otherOutReason.internal_use'),
  opt('rd_sample', 'inv.options.otherOutReason.rd_sample'),
  opt('scrap', 'inv.options.otherOutReason.scrap'),
  opt('loss', 'inv.options.otherOutReason.loss'),
  opt('personal', 'inv.options.otherOutReason.personal'),
  opt('dept_consume', 'inv.options.otherOutReason.dept_consume'),
  opt('rd_trial', 'inv.options.otherOutReason.rd_trial'),
  opt('maint_spare', 'inv.options.otherOutReason.maint_spare'),
  opt('sample', 'inv.options.otherOutReason.sample'),
  opt('other', 'inv.options.otherOutReason.other'),
]

export const TRANSFER_MODE_OPTIONS: readonly OptionMeta[] = [
  opt('one_step', 'inv.options.transferMode.one_step', 'success'),
  opt('two_step', 'inv.options.transferMode.two_step', 'warning'),
]

export const TRANSFER_EXEC_OPTIONS: readonly OptionMeta[] = [
  opt('none', 'inv.options.transferExec.none', 'info'),
  opt('in_transit', 'inv.options.transferExec.in_transit', 'warning'),
  opt('received', 'inv.options.transferExec.received', 'success'),
  opt('done', 'inv.options.transferExec.done', 'success'),
]

export const COUNT_TYPE_OPTIONS: readonly OptionMeta[] = [
  opt('full', 'inv.options.countType.full'),
  opt('cycle', 'inv.options.countType.cycle'),
  opt('spot', 'inv.options.countType.spot'),
  opt('moved', 'inv.options.countType.moved'),
  opt('location', 'inv.options.countType.location'),
  opt('category', 'inv.options.countType.category'),
]

export const COUNT_PLAN_STATUS_OPTIONS: readonly OptionMeta[] = [
  opt('draft', 'inv.options.countPlanStatus.draft', 'info'),
  opt('running', 'inv.options.countPlanStatus.running', 'warning'),
  opt('counting', 'inv.options.countPlanStatus.counting', 'warning'),
  opt('recounting', 'inv.options.countPlanStatus.recounting', 'danger'),
  opt('diff_generated', 'inv.options.countPlanStatus.diff_generated', 'primary'),
  opt('completed', 'inv.options.countPlanStatus.completed', 'success'),
  opt('cancelled', 'inv.options.countPlanStatus.cancelled', 'info'),
  opt('closed', 'inv.options.countPlanStatus.closed', 'info'),
]

export const COUNT_STATUS_OPTIONS: readonly OptionMeta[] = [
  opt('counting', 'inv.options.countStatus.counting', 'warning'),
  opt('recounting', 'inv.options.countStatus.recounting', 'danger'),
  opt('diff_generated', 'inv.options.countStatus.diff_generated', 'primary'),
  opt('completed', 'inv.options.countStatus.completed', 'success'),
  opt('cancelled', 'inv.options.countStatus.cancelled', 'info'),
]

export const BATCH_STATUS_OPTIONS: readonly OptionMeta[] = [
  opt('normal', 'inv.options.batchStatus.normal', 'success'),
  opt('frozen', 'inv.options.batchStatus.frozen', 'danger'),
  opt('expired', 'inv.options.batchStatus.expired', 'warning'),
]

export const SERIAL_STATUS_OPTIONS: readonly OptionMeta[] = [
  opt('in_stock', 'inv.options.serialStatus.in_stock', 'success'),
  opt('in_transit', 'inv.options.serialStatus.in_transit', 'warning'),
  opt('out_stock', 'inv.options.serialStatus.out_stock', 'info'),
  opt('scrapped', 'inv.options.serialStatus.scrapped', 'danger'),
]

export const SERIAL_ACTION_OPTIONS: readonly OptionMeta[] = [
  opt('in', 'inv.options.serialAction.in', 'success'),
  opt('out', 'inv.options.serialAction.out', 'primary'),
  opt('reverse_in', 'inv.options.serialAction.reverse_in', 'warning'),
  opt('reverse_out', 'inv.options.serialAction.reverse_out', 'warning'),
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

export interface InvStockPickOption {
  warehouseId: string
  whCode?: string
  whName?: string
  itemId: string
  itemCode?: string
  itemName?: string
  spec?: string
  unitName?: string
  onHandQty: string
  reservedQty: string
  availableQty: string
  inTransitQty: string
}

export const listInvStockPickOptions = (params?: {
  keyword?: string
  warehouseId?: string
  itemId?: string
  onlyNonZero?: boolean
  ignoreWhScope?: boolean
  page?: number
  pageSize?: number
}) =>
  request<{ list: InvStockPickOption[]; total: number }>({
    url: '/inv/options/stock-pick',
    method: 'GET',
    params,
  })
