import { request } from '@/kernel/http'
import type { PageResult } from '@/kernel/composables/useTable'

// ==================== 字典/选项常量（对齐 docs/91 §5-6） ====================

export const ITEM_TYPE_OPTIONS = [
  { value: 'raw', label: '原材料' },
  { value: 'semi', label: '半成品' },
  { value: 'finished', label: '产成品' },
  { value: 'goods', label: '商品' },
  { value: 'service', label: '服务/费用' },
] as const

export const SUPPLY_TYPE_OPTIONS = [
  { value: 'buy', label: '外购' },
  { value: 'make', label: '自制' },
  { value: 'outsource', label: '委外' },
] as const

export const TRACK_MODE_OPTIONS = [
  { value: 'none', label: '不启用' },
  { value: 'batch', label: '批次管理' },
  { value: 'serial', label: '序列号管理' },
] as const

export const PARTNER_STATUS_OPTIONS = [
  { value: 'potential', label: '潜在', tagType: 'info' },
  { value: 'active', label: '合作中', tagType: 'success' },
  { value: 'frozen', label: '已冻结', tagType: 'warning' },
  { value: 'blacklist', label: '黑名单', tagType: 'danger' },
] as const

export const PARTNER_GRADE_OPTIONS = ['A', 'B', 'C', 'D'] as const

export const WH_TYPE_OPTIONS = [
  { value: 'normal', label: '普通仓', tagType: '' },
  { value: 'defect', label: '不良品仓', tagType: 'warning' },
  { value: 'transit', label: '在途仓', tagType: 'info' },
  { value: 'virtual', label: '虚拟仓', tagType: 'success' },
] as const

export const STATUS_OPTIONS = [
  { value: 'active', label: '启用' },
  { value: 'inactive', label: '停用' },
] as const

export const BOM_TYPE_OPTIONS = [
  { value: 'standard', label: '标准 BOM', tagType: 'primary' },
  { value: 'engineering', label: '工程 BOM', tagType: 'info' },
  { value: 'customer', label: '客户定制 BOM', tagType: 'warning' },
  { value: 'trial', label: '试产 BOM', tagType: 'success' },
] as const

export const BOM_IMAGE_TAG_OPTIONS = [
  { value: 'assembly', label: '装配效果图' },
  { value: 'exploded', label: '爆炸图' },
  { value: 'blueprint', label: '工程图纸' },
  { value: 'label', label: '包装标签' },
] as const

export const BOM_DOC_STATUS_OPTIONS = [
  { value: 'draft', label: '草稿', tagType: 'info' },
  { value: 'pending', label: '待审核', tagType: 'warning' },
  { value: 'approved', label: '已审核', tagType: 'success' },
  { value: 'rejected', label: '已驳回', tagType: 'danger' },
  { value: 'voided', label: '已作废', tagType: 'info' },
] as const

export const BOM_ITEM_ROLE_OPTIONS = [
  { value: 'required', label: '必选件', tagType: 'primary' },
  { value: 'optional', label: '可选件', tagType: 'warning' },
  { value: 'phantom', label: '虚拟件', tagType: 'info' },
] as const

export const BOM_SUB_TYPE_OPTIONS = [
  { value: 'replace', label: '完全替代' },
  { value: 'partial', label: '部分替代' },
] as const

export const BOM_SUB_STATUS_OPTIONS = [
  { value: 'active', label: '启用' },
  { value: 'disabled', label: '停用' },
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

// ==================== 类型定义 ====================

export interface MdmCategory {
  id: string
  catCode: string
  catName: string
  parentId?: string | null
  sort: number
  remark?: string
  children?: MdmCategory[]
}

export interface MdmUnit {
  id: string
  unitCode: string
  unitName: string
  precision: number
  remark?: string
}

export interface MdmTaxRate {
  id: string
  taxCode: string
  taxName: string
  rate: string | number
  isDefault: boolean
  remark?: string
}

export interface MdmCurrency {
  id: string
  currencyCode: string
  currencyName: string
  symbol: string
  exchangeRate: string | number
  isBase: boolean
  remark?: string
}

export interface PaymentStage {
  name: string
  ratio: number | string
  days: number
  remark?: string
}

export interface MdmPaymentTerm {
  id: string
  termCode: string
  termName: string
  creditDays: number
  stages: PaymentStage[]
  remark?: string
}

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

export interface MdmPartnerContact {
  id?: string
  partnerType?: string
  partnerId?: string
  name: string
  title?: string
  phone: string
  email?: string
  isDefault: boolean
  remark?: string
}

export interface MdmPartnerAddress {
  id?: string
  partnerType?: string
  partnerId?: string
  label: string
  address: string
  receiver: string
  phone: string
  isDefault: boolean
  remark?: string
}

export interface MdmSupplier {
  id: string
  supplierCode: string
  supplierName: string
  shortName: string
  category: string
  grade: string
  creditScore: string | number
  status: string
  taxNo?: string
  bankName?: string
  bankAccount?: string
  defaultTaxRateId?: string | null
  currencyCode: string
  paymentTermId?: string | null
  ownerId?: string | null
  deptId?: string | null
  remark?: string
  contacts?: MdmPartnerContact[]
  addresses?: MdmPartnerAddress[]
  createdAt?: string
  updatedAt?: string
}

export interface MdmCustomer {
  id: string
  customerCode: string
  customerName: string
  shortName: string
  category: string
  grade: string
  creditScore: string | number
  status: string
  creditLimit: string | number
  creditDays: number
  priceLevel: string
  taxNo?: string
  bankName?: string
  bankAccount?: string
  defaultTaxRateId?: string | null
  currencyCode: string
  paymentTermId?: string | null
  salesmanId?: string | null
  deptId?: string | null
  remark?: string
  contacts?: MdmPartnerContact[]
  addresses?: MdmPartnerAddress[]
  createdAt?: string
  updatedAt?: string
}

export interface MdmWarehouse {
  id: string
  whCode: string
  whName: string
  whType: string
  managerId?: string | null
  allowNegative: boolean
  enableLocation: boolean
  status: string
  address?: string
  remark?: string
}

export interface MdmLocation {
  id: string
  warehouseId: string
  locCode: string
  locName: string
  zone: string
  status: string
  remark?: string
}

export interface RoleWarehouseConfig {
  roleId: string
  allWarehouse: boolean
  warehouseIds: string[]
}

// ==================== 分类 API ====================

export const listCategories = (params?: { keyword?: string; flat?: boolean }) =>
  request<MdmCategory[]>({ url: '/mdm/categories', method: 'GET', params })

export const createCategory = (data: Partial<MdmCategory>) =>
  request<MdmCategory>({ url: '/mdm/categories', method: 'POST', data })

export const updateCategory = (id: string, data: Partial<MdmCategory>) =>
  request<MdmCategory>({ url: `/mdm/categories/${id}`, method: 'PUT', data })

export const deleteCategory = (id: string) =>
  request<void>({ url: `/mdm/categories/${id}`, method: 'DELETE' })

// ==================== 单位 API ====================

export const listUnits = (params?: { keyword?: string }) =>
  request<MdmUnit[] | PageResult<MdmUnit>>({ url: '/mdm/units', method: 'GET', params })

export const createUnit = (data: Partial<MdmUnit>) =>
  request<MdmUnit>({ url: '/mdm/units', method: 'POST', data })

export const updateUnit = (id: string, data: Partial<MdmUnit>) =>
  request<MdmUnit>({ url: `/mdm/units/${id}`, method: 'PUT', data })

export const deleteUnit = (id: string) =>
  request<void>({ url: `/mdm/units/${id}`, method: 'DELETE' })

// ==================== 税率 API ====================

export const listTaxRates = () =>
  request<MdmTaxRate[] | PageResult<MdmTaxRate>>({ url: '/mdm/tax-rates', method: 'GET' })

export const createTaxRate = (data: Partial<MdmTaxRate>) =>
  request<MdmTaxRate>({ url: '/mdm/tax-rates', method: 'POST', data })

export const updateTaxRate = (id: string, data: Partial<MdmTaxRate>) =>
  request<MdmTaxRate>({ url: `/mdm/tax-rates/${id}`, method: 'PUT', data })

export const deleteTaxRate = (id: string) =>
  request<void>({ url: `/mdm/tax-rates/${id}`, method: 'DELETE' })

// ==================== 币种 API ====================

export const listCurrencies = () =>
  request<MdmCurrency[] | PageResult<MdmCurrency>>({ url: '/mdm/currencies', method: 'GET' })

export const createCurrency = (data: Partial<MdmCurrency>) =>
  request<MdmCurrency>({ url: '/mdm/currencies', method: 'POST', data })

export const updateCurrency = (id: string, data: Partial<MdmCurrency>) =>
  request<MdmCurrency>({ url: `/mdm/currencies/${id}`, method: 'PUT', data })

export const deleteCurrency = (id: string) =>
  request<void>({ url: `/mdm/currencies/${id}`, method: 'DELETE' })

// ==================== 结算条件 API ====================

export const listPaymentTerms = (params?: { keyword?: string }) =>
  request<MdmPaymentTerm[] | PageResult<MdmPaymentTerm>>({
    url: '/mdm/payment-terms',
    method: 'GET',
    params,
  })

export const createPaymentTerm = (data: Partial<MdmPaymentTerm>) =>
  request<MdmPaymentTerm>({ url: '/mdm/payment-terms', method: 'POST', data })

export const updatePaymentTerm = (id: string, data: Partial<MdmPaymentTerm>) =>
  request<MdmPaymentTerm>({ url: `/mdm/payment-terms/${id}`, method: 'PUT', data })

export const deletePaymentTerm = (id: string) =>
  request<void>({ url: `/mdm/payment-terms/${id}`, method: 'DELETE' })

// ==================== 物料 API ====================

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

// ==================== 供应商 API ====================

export const listSuppliers = (params?: {
  keyword?: string
  status?: string
  grade?: string
  page?: number
  pageSize?: number
}) => request<PageResult<MdmSupplier>>({ url: '/mdm/suppliers', method: 'GET', params })

export const getSupplier = (id: string) =>
  request<MdmSupplier>({ url: `/mdm/suppliers/${id}`, method: 'GET' })

export const createSupplier = (data: Partial<MdmSupplier>) =>
  request<MdmSupplier>({ url: '/mdm/suppliers', method: 'POST', data })

export const updateSupplier = (id: string, data: Partial<MdmSupplier>) =>
  request<MdmSupplier>({ url: `/mdm/suppliers/${id}`, method: 'PUT', data })

export const deleteSupplier = (id: string) =>
  request<void>({ url: `/mdm/suppliers/${id}`, method: 'DELETE' })

// ==================== 客户 API ====================

export const listCustomers = (params?: {
  keyword?: string
  status?: string
  grade?: string
  page?: number
  pageSize?: number
}) => request<PageResult<MdmCustomer>>({ url: '/mdm/customers', method: 'GET', params })

export const getCustomer = (id: string) =>
  request<MdmCustomer>({ url: `/mdm/customers/${id}`, method: 'GET' })

export const createCustomer = (data: Partial<MdmCustomer>) =>
  request<MdmCustomer>({ url: '/mdm/customers', method: 'POST', data })

export const updateCustomer = (id: string, data: Partial<MdmCustomer>) =>
  request<MdmCustomer>({ url: `/mdm/customers/${id}`, method: 'PUT', data })

export const deleteCustomer = (id: string) =>
  request<void>({ url: `/mdm/customers/${id}`, method: 'DELETE' })

// ==================== 仓库与库位 API ====================

export const listWarehouses = (params?: { keyword?: string; whType?: string; status?: string }) =>
  request<MdmWarehouse[] | PageResult<MdmWarehouse>>({
    url: '/mdm/warehouses',
    method: 'GET',
    params,
  })

export const createWarehouse = (data: Partial<MdmWarehouse>) =>
  request<MdmWarehouse>({ url: '/mdm/warehouses', method: 'POST', data })

export const updateWarehouse = (id: string, data: Partial<MdmWarehouse>) =>
  request<MdmWarehouse>({ url: `/mdm/warehouses/${id}`, method: 'PUT', data })

export const deleteWarehouse = (id: string) =>
  request<void>({ url: `/mdm/warehouses/${id}`, method: 'DELETE' })

export const listLocations = (params?: { warehouseId?: string; keyword?: string }) =>
  request<MdmLocation[] | PageResult<MdmLocation>>({
    url: '/mdm/locations',
    method: 'GET',
    params,
  })

export const createLocation = (data: Partial<MdmLocation>) =>
  request<MdmLocation>({ url: '/mdm/locations', method: 'POST', data })

export const updateLocation = (id: string, data: Partial<MdmLocation>) =>
  request<MdmLocation>({ url: `/mdm/locations/${id}`, method: 'PUT', data })

export const deleteLocation = (id: string) =>
  request<void>({ url: `/mdm/locations/${id}`, method: 'DELETE' })

// ==================== 角色仓库权限 API ====================

export const listRoleWarehouses = () =>
  request<RoleWarehouseConfig[]>({ url: '/mdm/role-warehouses', method: 'GET' })

export const getRoleWarehouse = (roleId: string) =>
  request<RoleWarehouseConfig>({ url: `/mdm/role-warehouses/${roleId}`, method: 'GET' })

export const saveRoleWarehouse = (
  roleId: string,
  data: { allWarehouse: boolean; warehouseIds: string[] },
) => request<RoleWarehouseConfig>({ url: `/mdm/role-warehouses/${roleId}`, method: 'PUT', data })

// ==================== BOM 类型与 API ====================

export interface MdmBomSubstitute {
  id?: string
  bomId?: string
  bomItemId?: string
  subItemId: string
  subItemCode?: string
  subItemName?: string
  subSpec?: string
  subUnitName?: string
  conversionRate: string | number
  priority: number
  subType?: string
  groupNo?: string
  status?: string
  refCost?: string | number | null
  remark?: string
}

export interface MdmBomItem {
  id?: string
  bomId?: string
  lineNo: number
  childItemId: string
  childItemCode?: string
  childItemName?: string
  childSpec?: string
  childItemType?: string
  childSupplyType?: string
  childCoverFileId?: string | null
  unitId: string
  unitCode?: string
  unitName?: string
  qty: string | number
  scrapRate: string | number
  positionNo?: string
  isKey: boolean
  itemRole?: string
  optionGroup?: string
  sort?: number
  issueWhId?: string | null
  issueWhName?: string
  childBomId?: string | null
  childBomCode?: string
  childBomVersion?: string
  refCost?: string | number | null
  remark?: string
  substitutes?: MdmBomSubstitute[]
}

export interface MdmBomImage {
  id?: string
  bomId?: string
  fileId: string
  tag: string
  caption?: string
  version?: string
  isCover: boolean
  sort: number
}

export interface MdmBom {
  id: string
  bomCode: string
  parentItemId: string
  parentItemCode?: string
  parentItemName?: string
  parentSpec?: string
  parentUnitName?: string
  bomName: string
  bomType: string
  version: string
  isDefault: boolean
  baseQty: string | number
  effectiveFrom?: string | null
  effectiveTo?: string | null
  docStatus: string
  coverFileId?: string | null
  sourceBomId?: string | null
  sourceBomCode?: string
  customAttrs?: Record<string, any>
  remark?: string
  itemCount: number
  substituteCount?: number
  imageCount: number
  estCostExclTax?: string | number | null
  estCostInclTax?: string | number | null
  createdAt?: string
  updatedAt?: string
  items?: MdmBomItem[]
  images?: MdmBomImage[]
}

export interface BomMindMapSubRef {
  id: string
  bomCode: string
  bomName: string
  bomType: string
  version: string
  isDefault: boolean
  docStatus: string
  usedByCount?: number
}

export interface BomMindMapSubstituteNode {
  id: string
  subItemId: string
  subItemCode: string
  subItemName: string
  subSpec: string
  subUnitName: string
  conversionRate: string | number
  priority: number
  subType: string
  groupNo: string
  status: string
  refCost?: string | number | null
  remark: string
}

export interface BomMindMapItemNode {
  id: string
  bomId: string
  ownerBomCode?: string
  ownerBomName?: string
  ownerBomVersion?: string
  ownerBomDocStatus?: string
  ownerParentItemId?: string | null
  lineNo: number
  level: number
  childItemId: string
  itemCode: string
  itemName: string
  spec: string
  itemType: string
  supplyType: string
  coverFileId?: string | null
  unitId: string
  unitName: string
  qty: string | number
  scrapRate: string | number
  positionNo: string
  isKey: boolean
  itemRole: string
  optionGroup: string
  issueWhId?: string | null
  issueWhName?: string
  childBomId?: string | null
  activeChildBomId?: string | null
  activeChildBomCode?: string
  activeChildBomName?: string
  activeChildBomVersion?: string
  activeChildBomDocStatus?: string
  activeChildBomUsedByCount?: number
  availableChildBoms?: BomMindMapSubRef[]
  refCost?: string | number | null
  remark: string
  cycleDetected?: boolean
  substitutes?: BomMindMapSubstituteNode[]
  children?: BomMindMapItemNode[]
}

export interface BomMindMapBomBranch {
  id: string
  bomCode: string
  bomName: string
  bomType: string
  version: string
  isDefault: boolean
  docStatus: string
  baseQty: string | number
  coverFileId?: string | null
  sourceBomId?: string | null
  sourceBomCode?: string
  customAttrs?: Record<string, any>
  itemCount: number
  substituteCount: number
  estCostExclTax?: string | number | null
  estCostInclTax?: string | number | null
  remark: string
  children: BomMindMapItemNode[]
}

export interface BomMindMapResp {
  itemId: string
  itemCode: string
  itemName: string
  spec: string
  model: string
  itemType: string
  supplyType: string
  baseUnitName: string
  coverFileId?: string | null
  bomCount: number
  defaultBomId?: string | null
  boms: BomMindMapBomBranch[]
}

export interface CloneBomPayload {
  bomCode?: string
  bomName?: string
  bomType?: string
  version?: string
  isDefault?: boolean
  customAttrs?: Record<string, any>
  remark?: string
}

export interface BomExplodeLine {
  level: number
  bomId: string
  bomItemId: string
  parentItemId: string
  childItemId: string
  itemCode: string
  itemName: string
  spec: string
  itemType: string
  supplyType: string
  coverFileId?: string | null
  unitId: string
  unitName: string
  qty: string | number
  baseQty: string | number
  scrapRate: string | number
  netQty: string | number
  refCost: string | number
  refAmount: string | number
  positionNo?: string
  isKey: boolean
  issueWhId?: string | null
  childBomId?: string | null
}

export interface BomCompareHeader {
  id: string
  bomCode: string
  bomName: string
  bomType: string
  version: string
  isDefault: boolean
  docStatus: string
  baseQty: string | number
  coverFileId?: string | null
  itemCount: number
  estCostExclTax?: string | number | null
  estCostInclTax?: string | number | null
}

export interface BomCompareCell {
  bomId: string
  present: boolean
  qty?: string | number | null
  scrapRate?: string | number | null
  netQty?: string | number | null
  estCost?: string | number | null
  diffType: 'same' | 'added' | 'removed' | 'changed'
}

export interface BomCompareRow {
  childItemId: string
  itemCode: string
  itemName: string
  spec: string
  unitName: string
  coverFileId?: string | null
  hasDiff: boolean
  cells: BomCompareCell[]
}

export interface BomCompareResult {
  parentItemId: string
  headers: BomCompareHeader[]
  rows: BomCompareRow[]
}

export interface BomWhereUsedItem {
  bomId: string
  bomCode: string
  bomName: string
  bomType: string
  version: string
  isDefault: boolean
  docStatus: string
  baseQty: string | number
  parentItemId: string
  parentItemCode: string
  parentItemName: string
  parentSpec: string
  parentCoverFileId?: string | null
  qty: string | number
  scrapRate: string | number
  unitId: string
  unitName: string
  positionNo?: string
  isKey: boolean
}

export const listBoms = (params?: {
  keyword?: string
  parentItemId?: string
  bomType?: string
  docStatus?: string
  isDefault?: string
  page?: number
  pageSize?: number
}) => request<PageResult<MdmBom>>({ url: '/mdm/boms', method: 'GET', params })

export const getBom = (id: string) =>
  request<MdmBom>({ url: `/mdm/boms/${id}`, method: 'GET' })

export const createBom = (data: Partial<MdmBom>) =>
  request<MdmBom>({ url: '/mdm/boms', method: 'POST', data })

export const updateBom = (id: string, data: Partial<MdmBom>) =>
  request<MdmBom>({ url: `/mdm/boms/${id}`, method: 'PUT', data })

export const deleteBom = (id: string) =>
  request<void>({ url: `/mdm/boms/${id}`, method: 'DELETE' })

export const submitBom = (id: string) =>
  request<MdmBom>({ url: `/mdm/boms/${id}/submit`, method: 'POST' })

export const auditBom = (id: string) =>
  request<MdmBom>({ url: `/mdm/boms/${id}/audit`, method: 'POST' })

export const unauditBom = (id: string) =>
  request<MdmBom>({ url: `/mdm/boms/${id}/unaudit`, method: 'POST' })

export const voidBom = (id: string) =>
  request<MdmBom>({ url: `/mdm/boms/${id}/void`, method: 'POST' })

export const setDefaultBom = (id: string) =>
  request<MdmBom>({ url: `/mdm/boms/${id}/set-default`, method: 'POST' })

export const listBomsByParent = (itemId: string) =>
  request<MdmBom[]>({ url: `/mdm/boms/by-parent/${itemId}`, method: 'GET' })

export const compareBoms = (ids: string[]) =>
  request<BomCompareResult>({
    url: '/mdm/boms/compare',
    method: 'GET',
    params: { ids: ids.join(',') },
  })

export const explodeBom = (
  id: string,
  params?: { qty?: number | string; multiLevel?: boolean; mergeSame?: boolean; includeScrap?: boolean },
) => request<BomExplodeLine[]>({ url: `/mdm/boms/${id}/explode`, method: 'GET', params })

export const whereUsedBom = (itemId: string) =>
  request<BomWhereUsedItem[]>({ url: `/mdm/boms/where-used/${itemId}`, method: 'GET' })

export const getItemBomMindMap = (
  itemId: string,
  params?: {
    bomId?: string
    maxDepth?: number
    includeVoided?: boolean
    includeSubstitutes?: boolean
    childBomOverrides?: string
  },
) => request<BomMindMapResp>({ url: `/mdm/boms/mindmap/by-item/${itemId}`, method: 'GET', params })

export const cloneBom = (id: string, data?: CloneBomPayload) =>
  request<MdmBom>({ url: `/mdm/boms/${id}/clone`, method: 'POST', data: data || {} })

// ==================== 物料与 BOM 专属图纸/图片上传删除（不依赖管理员 file:* 权限） ====================

function buildMediaForm(file: File, opts?: { bizId?: string; tag?: string }) {
  const fd = new FormData()
  fd.append('file', file)
  if (opts?.bizId) fd.append('bizId', opts.bizId)
  if (opts?.tag) fd.append('tag', opts.tag)
  return fd
}

export const uploadItemMedia = (file: File, opts?: { bizId?: string; tag?: string }) =>
  request<import('@/modules/platform/api').FileMeta>({
    url: '/mdm/items/media',
    method: 'POST',
    data: buildMediaForm(file, opts),
    headers: { 'Content-Type': 'multipart/form-data' },
  })

export const deleteItemMedia = (fileId: string) =>
  request<void>({ url: `/mdm/items/media/${fileId}`, method: 'DELETE' })

export const uploadBomMedia = (file: File, opts?: { bizId?: string; tag?: string }) =>
  request<import('@/modules/platform/api').FileMeta>({
    url: '/mdm/boms/media',
    method: 'POST',
    data: buildMediaForm(file, opts),
    headers: { 'Content-Type': 'multipart/form-data' },
  })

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

export const getMdmOptions = () =>
  request<MdmOptionsResp>({ url: '/mdm/options', method: 'GET' })

export const deleteBomMedia = (fileId: string) =>
  request<void>({ url: `/mdm/boms/media/${fileId}`, method: 'DELETE' })
