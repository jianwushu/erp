import { http, request } from '@/kernel/http'
import { i18n } from '@/kernel/i18n'

export interface IqcSupplierOption {
  id: string
  supplierCode: string
  supplierName: string
}

export interface IqcItemOption {
  id: string
  itemCode: string
  itemName: string
  spec?: string
  baseUnitName?: string
  needInspect?: boolean
}

export interface IqcReceiptLineOption {
  id: string
  lineNo: number
  itemId: string
  itemCode: string
  itemName: string
  unitName?: string
  batchNo?: string
  qty: string | number
  needInspect?: boolean
}

export interface IqcReceiptOption {
  id: string
  billNo: string
  supplierId: string
  supplierCode?: string
  supplierName?: string
  docStatus: string
  lines?: IqcReceiptLineOption[]
}

export interface IqcOptionsResp {
  suppliers: IqcSupplierOption[]
  items: IqcItemOption[]
  receipts: IqcReceiptOption[]
}

export type IqcOptionKey = 'suppliers' | 'items' | 'receipts'

export interface IqcOptionPageResult<T> {
  list: T[]
  total: number
  page: number
  pageSize: number
  hasMore: boolean
}

export interface IqcInspectionItem {
  category?: string
  method?: string
  tool?: string
  suggestedSampleSize?: string
  itemName: string
  standard: string
  lowerLimit?: string
  upperLimit?: string
  fixedValue?: string
  severity: string
}

export interface IqcInspectionTemplate {
  id?: string
  itemCode: string
  itemName?: string
  items: IqcInspectionItem[]
  updateEmp?: string
  updatedAt?: string
}

export interface IqcResultsExcelSpec {
  orderNo: string
  sampleCount: number
  includeSerialNo?: boolean
  items: Pick<IqcInspectionItem, 'category' | 'itemName' | 'lowerLimit' | 'upperLimit' | 'fixedValue'>[]
}

export interface IqcResultsImportResp {
  sampleSerialNos?: string[]
  measuredValues: string[][]
}

export interface PageResult<T> {
  list: T[]
  total: number
  page: number
  pageSize: number
}

async function downloadBlob(url: string, options: { params?: Record<string, any>; data?: any; headers?: Record<string, string> }, fallbackFilename: string) {
  const resp = await http.request<Blob>({
    url,
    method: 'post',
    params: options.params,
    data: options.data,
    headers: options.headers,
    responseType: 'blob',
  })
  const blob = resp instanceof Blob ? resp : new Blob([resp as any])
  const link = document.createElement('a')
  const blobUrl = window.URL.createObjectURL(blob)
  link.href = blobUrl
  link.download = fallbackFilename
  document.body.appendChild(link)
  link.click()
  document.body.removeChild(link)
  window.URL.revokeObjectURL(blobUrl)
}

// 聚合下拉选项（支持按 include 裁剪 + 并发去重 + 30s 短时内存缓存）
const IQC_OPTIONS_TTL_MS = 30_000
const iqcOptionsCache = new Map<string, { data: IqcOptionsResp; expiresAt: number }>()
const iqcOptionsInflight = new Map<string, Promise<IqcOptionsResp>>()

export function clearIqcOptionsCache() {
  iqcOptionsCache.clear()
  iqcOptionsInflight.clear()
}

export const getIqcOptions = (include?: IqcOptionKey[]): Promise<IqcOptionsResp> => {
  const normalized = include && include.length > 0 ? Array.from(new Set(include)).sort() : []
  const cacheKey = normalized.length > 0 ? normalized.join(',') : '__all__'
  const now = Date.now()
  const cached = iqcOptionsCache.get(cacheKey)
  if (cached && cached.expiresAt > now) {
    return Promise.resolve(cached.data)
  }
  const inflight = iqcOptionsInflight.get(cacheKey)
  if (inflight) return inflight

  const req = request<IqcOptionsResp>({
    url: '/qms/iqc/options',
    method: 'get',
    params: normalized.length > 0 ? { include: cacheKey } : undefined,
  })
    .then((data) => {
      iqcOptionsCache.set(cacheKey, { data, expiresAt: Date.now() + IQC_OPTIONS_TTL_MS })
      return data
    })
    .finally(() => {
      iqcOptionsInflight.delete(cacheKey)
    })

  iqcOptionsInflight.set(cacheKey, req)
  return req
}

export const pageIqcSuppliers = (params: { keyword?: string; page?: number; pageSize?: number }) =>
  request<IqcOptionPageResult<IqcSupplierOption>>({
    url: '/qms/iqc/options/suppliers',
    method: 'get',
    params,
  })

export const pageIqcItems = (params: { keyword?: string; page?: number; pageSize?: number }) =>
  request<IqcOptionPageResult<IqcItemOption>>({
    url: '/qms/iqc/options/items',
    method: 'get',
    params,
  })

export const getIqcReceiptOption = (id: string) =>
  request<IqcReceiptOption>({ url: `/qms/iqc/receipt-options/${id}`, method: 'get' })

// AQL 抽样计算与标准表
export const calcAqlPlan = (data: {
  lotQty: number
  inspectionLevel: string
  aqlValue: string
  strictness: string
}) => request<any>({ url: '/qms/iqc/aql/calc', method: 'post', data })

export const getAqlTables = () =>
  request<Record<string, any>>({ url: '/qms/iqc/aql/tables', method: 'get' })

// 检验项模板
export const listIqcTemplates = (params?: Record<string, any>) =>
  request<PageResult<IqcInspectionTemplate>>({ url: '/qms/iqc/templates', method: 'get', params })

export const getIqcTemplateByCode = (itemCode: string) =>
  request<IqcInspectionTemplate | null>({ url: '/qms/iqc/templates/by-code', method: 'get', params: { itemCode } })

export const getIqcTemplateForOrder = (itemCode: string) =>
  request<IqcInspectionTemplate | null>({ url: '/qms/iqc/template', method: 'get', params: { itemCode } })

export const saveIqcTemplate = (data: { itemCode: string; items: IqcInspectionItem[] }) =>
  request<IqcInspectionTemplate>({ url: '/qms/iqc/template', method: 'put', data })

export const deleteIqcTemplate = (itemCode: string) =>
  request<void>({ url: '/qms/iqc/template', method: 'delete', params: { itemCode } })

export const downloadIqcTemplateFile = () =>
  downloadBlob('/qms/iqc/template/import-template', {}, i18n.global.t('qms.files.templateImportFilename'))

export const importIqcTemplates = (file: File, updateSupport: boolean) => {
  const formData = new FormData()
  formData.append('file', file)
  return request<{ message: string }>({
    url: '/qms/iqc/template/import',
    method: 'post',
    params: { updateSupport },
    data: formData,
    headers: { 'Content-Type': 'multipart/form-data' },
  })
}

// 转移策略
export const listIqcRules = (params?: Record<string, any>) =>
  request<PageResult<any>>({ url: '/qms/iqc/rules', method: 'get', params })

export const saveIqcRule = (data: any) =>
  request<any>({ url: '/qms/iqc/rules', method: data?.id ? 'put' : 'post', data })

export const deleteIqcRule = (id: string) =>
  request<void>({ url: `/qms/iqc/rules/${id}`, method: 'delete' })

// 检验单
export const listIqcOrders = (params?: Record<string, any>) =>
  request<PageResult<any>>({ url: '/qms/iqc/orders', method: 'get', params })

export const createIqcOrder = (data: any) =>
  request<any>({ url: '/qms/iqc/orders', method: 'post', data })

export const submitIqcInspection = (data: any) =>
  request<any>({ url: '/qms/iqc/orders/inspect', method: 'post', data })

export const deleteIqcOrder = (id: string) =>
  request<void>({ url: `/qms/iqc/orders/${id}`, method: 'delete' })

export const exportIqcOrders = (params?: Record<string, any>) =>
  downloadBlob('/qms/iqc/orders/export', { params }, i18n.global.t('qms.files.ordersExportFilename'))

export const downloadIqcResultsTemplate = (spec: IqcResultsExcelSpec) => {
  const formData = new URLSearchParams()
  formData.append('spec', JSON.stringify(spec))
  return downloadBlob(
    '/qms/iqc/orders/inspect/excel/template',
    { data: formData, headers: { 'Content-Type': 'application/x-www-form-urlencoded' } },
    i18n.global.t('qms.files.resultsTemplateFilename'),
  )
}

export const importIqcResults = (file: File, spec: IqcResultsExcelSpec) => {
  const formData = new FormData()
  formData.append('file', file)
  formData.append('spec', JSON.stringify(spec))
  return request<IqcResultsImportResp>({
    url: '/qms/iqc/orders/inspect/excel/import',
    method: 'post',
    data: formData,
    headers: { 'Content-Type': 'multipart/form-data' },
  })
}
