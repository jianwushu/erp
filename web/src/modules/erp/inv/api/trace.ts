import { request } from '@/kernel/http'
import type { PageResult } from '@/kernel/composables/useTable'

export interface InvBatch {
  id: string
  itemId: string
  itemCode?: string
  itemName?: string
  batchNo: string
  prodDate?: string | null
  expiryDate?: string | null
  supplierId?: string | null
  supplierName?: string
  status: string
  remark?: string
  createdAt?: string
}

export interface InvSerial {
  id: string
  serialNo: string
  itemId: string
  itemCode?: string
  itemName?: string
  batchId?: string
  batchNo?: string
  warehouseId?: string
  whName?: string
  locationId?: string
  status: string
  lastBillType?: string
  lastBillId?: string | null
  lastBillNo?: string
  createdAt?: string
  updatedAt?: string
}

export interface InvSerialTrace {
  id: string
  serialId: string
  serialNo: string
  itemId: string
  warehouseId?: string
  whName?: string
  locationId?: string
  billType: string
  billId: string
  billNo: string
  action: string
  occurredAt: string
  operatorId?: string | null
  operatorName?: string
}

export interface SerialTraceResp {
  serial: InvSerial
  traces: InvSerialTrace[]
}

export interface SerialPoolListResp {
  poolId: string
  list: string[]
  total: number
  poolTotal: number
  preview: string[]
  page: number
  pageSize: number
}

export interface SerialPoolMutateResp {
  poolId: string
  added: number
  duplicates: number
  conflicts?: number
  conflictPreview?: string[]
  invalid: number
  total: number
  preview: string[]
}

export interface InStockSerialOption {
  serialNo: string
  batchId: string
  locationId: string
  createdAt: string
}

export interface SerialValidationIssue {
  serialNo: string
  reason: string
}

export interface ValidateSerialPoolResp {
  valid: boolean
  total: number
  errorCount: number
  errors: SerialValidationIssue[]
}

export interface BatchStockOption {
  batchNo: string
  availableQty: string | number
  qty: string | number
  mfgDate?: string
  expDate?: string
}

export interface SerialOption {
  serialNo: string
  batchNo?: string
  status: string
}

export const listBatches = (params?: {
  itemId?: string
  batchNo?: string
  status?: string
  page?: number
  pageSize?: number
}) => request<PageResult<InvBatch>>({ url: '/inv/batches', method: 'GET', params })

export const listSerials = (params?: {
  warehouseId?: string
  itemId?: string
  serialNo?: string
  status?: string
  page?: number
  pageSize?: number
}) => request<PageResult<InvSerial>>({ url: '/inv/serials', method: 'GET', params })

export const getSerialTrace = (serialNo: string) =>
  request<SerialTraceResp>({
    url: `/inv/serials/${encodeURIComponent(serialNo)}/trace`,
    method: 'GET',
  })

export const listSerialPool = (
  poolId: string,
  params?: { keyword?: string; page?: number; pageSize?: number },
) =>
  request<SerialPoolListResp>({
    url: `/inv/serial-pools/${poolId}`,
    method: 'GET',
    params,
  })

export const appendSerialPool = (
  poolId: string,
  data: { serialNos?: string[]; text?: string; excludePoolIds?: string[] },
) =>
  request<SerialPoolMutateResp>({
    url: `/inv/serial-pools/${poolId}/append`,
    method: 'POST',
    data,
  })

export const importSerialPool = (poolId: string, file: File, excludePoolIds?: string[]) => {
  const form = new FormData()
  form.append('file', file)
  if (excludePoolIds?.length) {
    form.append('excludePoolIds', excludePoolIds.join(','))
  }
  return request<SerialPoolMutateResp>({
    url: `/inv/serial-pools/${poolId}/import`,
    method: 'POST',
    data: form,
  })
}

export const listInStockSerialOptions = (params: {
  warehouseId?: string
  itemId?: string
  keyword?: string
  excludePoolId?: string
  excludePoolIds?: string[]
  page?: number
  pageSize?: number
}) => {
  const { excludePoolIds, ...rest } = params
  return request<PageResult<InStockSerialOption>>({
    url: '/inv/serial-pools/in-stock',
    method: 'GET',
    params: {
      ...rest,
      ...(excludePoolIds?.length ? { excludePoolIds: excludePoolIds.join(',') } : {}),
    },
  })
}

export const pickInStockSerials = (
  poolId: string,
  data: {
    warehouseId?: string
    itemId?: string
    keyword?: string
    count?: number
    serialNos?: string[]
    excludePoolIds?: string[]
  },
) =>
  request<SerialPoolMutateResp>({
    url: `/inv/serial-pools/${poolId}/pick-in-stock`,
    method: 'POST',
    data,
  })

export const validateSerialPool = (
  poolId: string,
  data: { direction: 'in' | 'out'; warehouseId?: string; itemId?: string; excludePoolIds?: string[] },
) =>
  request<ValidateSerialPoolResp>({
    url: `/inv/serial-pools/${poolId}/validate`,
    method: 'POST',
    data,
  })

export const removeSerialPoolItems = (
  poolId: string,
  data: { serialNos?: string[]; clearAll?: boolean },
) =>
  request<SerialPoolMutateResp>({
    url: `/inv/serial-pools/${poolId}/items`,
    method: 'DELETE',
    data,
  })

export const fetchSerialPoolCsvBlob = (poolId: string) =>
  request<Blob>({
    url: `/inv/serial-pools/${poolId}/export`,
    method: 'GET',
    responseType: 'blob',
  })

export const getInvBatchOptions = (params: { itemId: string; warehouseId?: string; keyword?: string }) =>
  request<BatchStockOption[]>({ url: '/inv/options/batches', method: 'GET', params })

export const getInvSerialOptions = (params: {
  itemId: string
  warehouseId?: string
  status?: string
  keyword?: string
}) => request<SerialOption[]>({ url: '/inv/options/serials', method: 'GET', params })
