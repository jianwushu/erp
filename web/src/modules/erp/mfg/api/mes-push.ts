import { request } from '@/kernel/http'
import type { PageResult } from '@/kernel/composables/useTable'

export interface MesConfigView {
  id?: string
  configured: boolean
  name: string
  endpointUrl: string
  httpMethod: 'POST' | 'PUT' | string
  authType: 'none' | 'bearer' | 'basic' | 'api_key' | string
  authHeader: string
  authUsername: string
  hasAuthToken: boolean
  customHeaders: Record<string, string>
  timeoutSeconds: number
  enabled: boolean
  remark: string
  updatedAt?: string
}

export interface SaveMesConfigReq {
  name: string
  endpointUrl: string
  httpMethod: string
  authType: string
  authHeader: string
  authToken?: string
  clearAuthToken?: boolean
  authUsername?: string
  customHeaders?: Record<string, string>
  timeoutSeconds: number
  enabled: boolean
  remark?: string
}

export interface MesPushOrderView {
  id: string
  billNo: string
  billDate: string
  itemId: string
  itemCode?: string
  itemName?: string
  spec?: string
  model?: string
  unitName?: string
  bomVersion: string
  planQty: string
  completedQty: string
  planStartDate?: string
  planEndDate?: string
  planTrackNo: string
  targetWhName?: string
  priority: number
  mfgStatus: string
  releasedAt?: string
  remark: string
  pushCount: number
  lastPushStatus: '' | 'success' | 'failed'
  lastPushAt?: string
  lastPushError?: string
}

export interface MesPushLogView {
  id: string
  orderId: string
  orderBillNo: string
  itemId: string
  itemCode: string
  itemName: string
  planQty: string
  endpointUrl: string
  httpMethod: string
  requestPayload: string
  responseStatus: number
  responseBody: string
  status: 'success' | 'failed'
  errorMessage: string
  durationMs: number
  pushedBy?: string
  pushedByName?: string
  pushedAt: string
  createdAt: string
}

export interface BatchPushMesItemResult {
  orderId: string
  orderBillNo?: string
  status: 'success' | 'failed'
  errorMessage?: string
  log?: MesPushLogView
}

export interface BatchPushMesResp {
  total: number
  successCount: number
  failCount: number
  results: BatchPushMesItemResult[]
}

export const getMesConfig = () =>
  request<MesConfigView>({ url: '/mfg/mes-push/config', method: 'GET' })

export const saveMesConfig = (data: SaveMesConfigReq) =>
  request<MesConfigView>({ url: '/mfg/mes-push/config', method: 'PUT', data })

export const listMesPushOrders = (params: Record<string, any>) =>
  request<PageResult<MesPushOrderView>>({ url: '/mfg/mes-push/orders', method: 'GET', params })

export const pushOrderToMes = (orderId: string) =>
  request<MesPushLogView>({ url: `/mfg/mes-push/orders/${orderId}/push`, method: 'POST' })

export const batchPushOrdersToMes = (orderIds: string[]) =>
  request<BatchPushMesResp>({
    url: '/mfg/mes-push/orders/batch-push',
    method: 'POST',
    data: { orderIds },
  })

export const listMesPushLogs = (params: Record<string, any>) =>
  request<PageResult<MesPushLogView>>({ url: '/mfg/mes-push/logs', method: 'GET', params })
