import { request } from '@/kernel/http'
import type { PageResult } from '@/kernel/composables/useTable'
import type { FileMeta } from '@/modules/platform/api'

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
  subCoverFileId?: string | null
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
  imageCount?: number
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

export interface MoveBomItemPayload {
  sourceBomId: string
  bomItemId: string
  targetBomId?: string | null
  createChildBomForItemId?: string | null
  targetParentBomItemId?: string | null
}

export interface MoveBomItemResp {
  targetBomId: string
  createdChildBom: boolean
  createdChildCode?: string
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

export const uploadBomMedia = (file: File, opts?: { bizId?: string; tag?: string }) => {
  const fd = new FormData()
  fd.append('file', file)
  if (opts?.bizId) fd.append('bizId', opts.bizId)
  if (opts?.tag) fd.append('tag', opts.tag)
  return request<FileMeta>({
    url: '/mdm/boms/media',
    method: 'POST',
    data: fd,
    headers: { 'Content-Type': 'multipart/form-data' },
  })
}

export const deleteBomMedia = (fileId: string) =>
  request<void>({ url: `/mdm/boms/media/${fileId}`, method: 'DELETE' })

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

export const moveBomItem = (data: MoveBomItemPayload) =>
  request<MoveBomItemResp>({ url: '/mdm/boms/move-item', method: 'POST', data })
