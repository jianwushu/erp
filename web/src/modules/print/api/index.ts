import { request } from '@/kernel/http'
import type { PageResult } from '@/kernel/composables/useTable'

export type TemplateType = 'doc' | 'overlay' | 'label'
export type PrintMode = 'browser' | 'client' | 'pdf'
export type PaperOrientation = 'portrait' | 'landscape'

export interface PrintFieldDef {
  key: string
  label: string
  type: 'text' | 'number' | 'money' | 'date' | 'barcode' | 'qrcode' | 'image'
  example?: string
}

export interface PrintTableDef {
  key: string
  label: string
  columns: PrintFieldDef[]
}

export interface PrintBizMeta {
  bizType: string
  name: string
  module: string
  supportedTypes: TemplateType[]
  requiredPerm?: string
  supportSplit?: boolean
  hasTemplate?: boolean
  headerFields: PrintFieldDef[]
  tables?: PrintTableDef[]
  sampleData?: Record<string, any>
}

export interface LabelConfig {
  cols: number
  gapXMm: number
  gapYMm: number
  marginLeftMm: number
  marginTopMm: number
}

export interface PrintTemplateItem {
  id: string
  code: string
  name: string
  bizType: string
  bizName: string
  templateType: TemplateType
  engine: string
  paperWidthMm: string | number
  paperHeightMm: string | number
  orientation: PaperOrientation
  bgFileId?: string
  offsetXMm: string | number
  offsetYMm: string | number
  isDefault: boolean
  isSystem: boolean
  status: number
  version: number
  remark: string
  createdAt: string
  updatedAt: string
}

export interface PrintTemplateDetail extends PrintTemplateItem {
  bgOpacity: number
  labelConfig: LabelConfig
  schemaJson: Record<string, any>
}

export interface PrintTemplateOption {
  id: string
  code: string
  name: string
  bizType: string
  templateType: TemplateType
  paperWidthMm: string | number
  paperHeightMm: string | number
  orientation: PaperOrientation
  bgFileId?: string
  bgOpacity: number
  offsetXMm: string | number
  offsetYMm: string | number
  labelConfig: LabelConfig
  schemaJson: Record<string, any>
  isDefault: boolean
  version: number
}

export interface RenderDataItem {
  bizId: string
  bizNo: string
  printCount: number
  lastPrintedAt?: string
  lastPrintedBy?: string
  data: Record<string, any>
}

export interface RenderDataResp {
  bizType: string
  template?: PrintTemplateOption
  items: RenderDataItem[]
}

export interface PrintLogItem {
  id: string
  templateId: string
  templateName: string
  templateVersion: number
  bizType: string
  bizName: string
  bizId: string
  bizNo: string
  copies: number
  printMode: PrintMode
  printerName: string
  operatorId: string
  operatorName: string
  printedAt: string
}

export interface BizPrintStat {
  bizId: string
  printCount: number
  lastPrintedAt?: string
  lastPrintedBy?: string
}

export const listPrintBizTypes = () =>
  request<PrintBizMeta[]>({ url: '/print/biz-types', method: 'GET' })

export const getPrintBizSchema = (bizType: string) =>
  request<PrintBizMeta>({ url: `/print/biz-types/${encodeURIComponent(bizType)}/schema`, method: 'GET' })

export const listPrintTemplates = (params: Record<string, any>) =>
  request<PageResult<PrintTemplateItem>>({ url: '/print/templates', method: 'GET', params })

export const getPrintTemplate = (id: string) =>
  request<PrintTemplateDetail>({ url: `/print/templates/${id}`, method: 'GET' })

export const createPrintTemplate = (data: Record<string, any>) =>
  request<PrintTemplateDetail>({ url: '/print/templates', method: 'POST', data })

export const updatePrintTemplate = (id: string, data: Record<string, any>) =>
  request<PrintTemplateDetail>({ url: `/print/templates/${id}`, method: 'PUT', data })

export const savePrintTemplateDesign = (id: string, data: Record<string, any>) =>
  request<PrintTemplateDetail>({ url: `/print/templates/${id}/design`, method: 'PUT', data })

export const deletePrintTemplate = (id: string) =>
  request<void>({ url: `/print/templates/${id}`, method: 'DELETE' })

export const copyPrintTemplate = (id: string, data: { code: string; name: string }) =>
  request<PrintTemplateDetail>({ url: `/print/templates/${id}/copy`, method: 'POST', data })

export const setDefaultPrintTemplate = (id: string) =>
  request<void>({ url: `/print/templates/${id}/default`, method: 'PUT' })

export const exportPrintTemplate = (id: string) =>
  request<Record<string, any>>({ url: `/print/templates/${id}/export`, method: 'GET' })

export const importPrintTemplate = (data: Record<string, any>) =>
  request<PrintTemplateDetail>({ url: '/print/templates/import', method: 'POST', data })

export const listPrintOptions = (bizType: string) =>
  request<PrintTemplateOption[]>({ url: '/print/options', method: 'GET', params: { bizType } })

export const fetchPrintRenderData = (data: {
  bizType: string
  templateId?: string
  ids: string[]
  params?: Record<string, any>
}) => request<RenderDataResp>({ url: '/print/render-data', method: 'POST', data })

export const queryBizPrintStats = (bizType: string, ids: string[]) =>
  request<Record<string, BizPrintStat>>({
    url: '/print/stats',
    method: 'GET',
    params: { bizType, ids: ids.join(',') },
  })

export const recordPrintLogs = (data: {
  templateId: string
  bizType: string
  items: { bizId: string; bizNo: string }[]
  copies: number
  printMode: PrintMode
  printerName?: string
}) => request<void>({ url: '/print/logs', method: 'POST', data })

export const listPrintLogs = (params: Record<string, any>) =>
  request<PageResult<PrintLogItem>>({ url: '/print/logs', method: 'GET', params })

export const fetchBgFileBlob = (fileId: string) =>
  request<Blob>({ url: `/print/bg-files/${fileId}`, method: 'GET', responseType: 'blob' })
