import { request } from '@/kernel/http'
import type { PageResult } from '@/kernel/composables/useTable'

export interface InvReqDeptOption {
  id: string
  parentId?: string | null
  name: string
  code?: string
}

export interface InvReqUserOption {
  id: string
  username: string
  nickname: string
  deptId?: string | null
  deptName?: string
}

export interface InvReqWarehouseOption {
  id: string
  whCode: string
  whName: string
  whType?: string
  status?: string
}

export interface InvReqItemOption {
  id: string
  itemCode: string
  itemName: string
  spec?: string
  model?: string
  baseUnitId?: string
  baseUnitName?: string
}

export interface InvRequisitionOptionsResp {
  depts: InvReqDeptOption[]
  users: InvReqUserOption[]
  warehouses: InvReqWarehouseOption[]
  items: InvReqItemOption[]
}

export interface InvRequisitionItem {
  id?: string
  requisitionId?: string
  lineNo?: number
  itemId: string
  itemCode?: string
  itemName?: string
  spec?: string
  unitId?: string
  unitName?: string
  qty: string | number
  linkedQty?: string | number
  executedQty?: string | number
  remainQty?: string | number
  availableQty?: string | number
  estUnitCost?: string | number | null
  estAmount?: string | number | null
  requiredDate?: string | null
  closed?: boolean
  remark?: string
}

export interface InvRequisitionDownstreamDoc {
  tgtType: string
  tgtId: string
  tgtBillNo: string
  tgtStatus: string
  qty: string | number
}

export interface InvRequisition {
  id: string
  billNo: string
  billDate: string
  deptId?: string | null
  deptName?: string
  applicantId?: string | null
  applicantName?: string
  warehouseId?: string | null
  whName?: string
  purposeCode: string
  requiredDate?: string | null
  docStatus: string
  execStatus: string
  status: string
  statusLabel?: string
  statusTag?: string
  closed: boolean
  closeReason?: string
  sourceChannel: string
  totalQty: string | number
  linkedQty?: string | number
  executedQty?: string | number
  remainQty?: string | number
  estAmount?: string | number | null
  remark?: string
  version?: number
  wfInstanceId?: string | null
  approvedAt?: string | null
  createdAt?: string
  updatedAt?: string
  createdByName?: string
  updatedByName?: string
  approvedByName?: string
  items?: InvRequisitionItem[]
  downstreamDocs?: InvRequisitionDownstreamDoc[]
}

export const INV_REQUISITION_PURPOSE_OPTIONS = [
  { value: 'personal', labelKey: 'inv.requisition.purpose.personal', tagType: 'primary' as const },
  { value: 'dept_consume', labelKey: 'inv.requisition.purpose.dept_consume', tagType: 'info' as const },
  { value: 'rd_trial', labelKey: 'inv.requisition.purpose.rd_trial', tagType: 'warning' as const },
  { value: 'maint_spare', labelKey: 'inv.requisition.purpose.maint_spare', tagType: 'warning' as const },
  { value: 'sample', labelKey: 'inv.requisition.purpose.sample', tagType: 'success' as const },
  { value: 'other', labelKey: 'inv.requisition.purpose.other', tagType: 'info' as const },
]

export const todayStr = () => {
  const d = new Date()
  const y = d.getFullYear()
  const m = String(d.getMonth() + 1).padStart(2, '0')
  const day = String(d.getDate()).padStart(2, '0')
  return `${y}-${m}-${day}`
}

export type InvReqOptionKey = 'depts' | 'users' | 'warehouses' | 'items'

const INV_REQ_OPTIONS_TTL_MS = 30_000
const invReqOptionsCache = new Map<string, { data: InvRequisitionOptionsResp; expiresAt: number }>()
const invReqOptionsInflight = new Map<string, Promise<InvRequisitionOptionsResp>>()

export function clearInvRequisitionOptionsCache() {
  invReqOptionsCache.clear()
  invReqOptionsInflight.clear()
}

export const getInvRequisitionOptions = (params?: {
  itemKeyword?: string
  lite?: boolean
  include?: InvReqOptionKey[]
}): Promise<InvRequisitionOptionsResp> => {
  const normalized =
    params?.include && params.include.length > 0
      ? Array.from(new Set(params.include)).sort()
      : []
  const includeStr = normalized.length > 0 ? normalized.join(',') : ''
  const kw = params?.itemKeyword?.trim() || ''
  const lite = params?.lite ? '1' : ''
  const cacheKey = `${includeStr || (lite ? '__lite__' : '__all__')}|kw=${kw}`

  const now = Date.now()
  const cached = invReqOptionsCache.get(cacheKey)
  if (cached && cached.expiresAt > now) {
    return Promise.resolve(cached.data)
  }
  const inflight = invReqOptionsInflight.get(cacheKey)
  if (inflight) return inflight

  const req = request<InvRequisitionOptionsResp>({
    url: '/inv/requisition-options',
    method: 'GET',
    params: {
      itemKeyword: kw || undefined,
      lite: lite || undefined,
      include: includeStr || undefined,
    },
  })
    .then((data) => {
      invReqOptionsCache.set(cacheKey, { data, expiresAt: Date.now() + INV_REQ_OPTIONS_TTL_MS })
      return data
    })
    .finally(() => {
      invReqOptionsInflight.delete(cacheKey)
    })

  invReqOptionsInflight.set(cacheKey, req)
  return req
}

export const listInvRequisitions = (params?: {
  billNo?: string
  deptId?: string
  applicantKeyword?: string
  warehouseId?: string
  purposeCode?: string
  status?: string
  page?: number
  pageSize?: number
}) => request<PageResult<InvRequisition>>({ url: '/inv/requisitions', method: 'GET', params })

export const getInvRequisition = (id: string) =>
  request<InvRequisition>({ url: `/inv/requisitions/${id}`, method: 'GET' })

export const createInvRequisition = (data: Record<string, any>) =>
  request<InvRequisition>({ url: '/inv/requisitions', method: 'POST', data })

export const updateInvRequisition = (id: string, data: Record<string, any>) =>
  request<InvRequisition>({ url: `/inv/requisitions/${id}`, method: 'PUT', data })

export const deleteInvRequisition = (id: string) =>
  request<void>({ url: `/inv/requisitions/${id}`, method: 'DELETE' })

export const submitInvRequisition = (id: string, comment = '') =>
  request<InvRequisition>({ url: `/inv/requisitions/${id}/submit`, method: 'POST', data: { comment } })

export const unauditInvRequisition = (id: string) =>
  request<InvRequisition>({ url: `/inv/requisitions/${id}/unaudit`, method: 'POST' })

export const closeInvRequisition = (id: string, data: { reason: string }) =>
  request<InvRequisition>({ url: `/inv/requisitions/${id}/close`, method: 'POST', data })

export const reopenInvRequisition = (id: string) =>
  request<InvRequisition>({ url: `/inv/requisitions/${id}/reopen`, method: 'POST' })

export const pushInvRequisitionToOtherOut = (
  id: string,
  data: {
    warehouseId: string
    billDate?: string
    handlerId?: string | null
    remark?: string
    lines?: Array<{ srcLineId: string; qty: string | number }>
  },
) =>
  request<{ id: string; billNo: string }>({
    url: `/inv/requisitions/${id}/push-other-out`,
    method: 'POST',
    data,
  })
