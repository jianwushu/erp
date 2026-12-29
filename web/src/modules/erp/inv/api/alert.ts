import { request } from '@/kernel/http'

export type AlertType =
  | 'below_safety'
  | 'below_min'
  | 'above_max'
  | 'near_expiry'
  | 'expired'
  | 'slow_moving'

export type AlertLevel = 'warn' | 'urgent'
export type AlertStatus = 'active' | 'resolved'

export interface InvAlertRule {
  id: string
  ruleName: string
  alertType: AlertType
  warehouseId?: string | null
  warehouseName?: string
  categoryId?: string | null
  categoryName?: string
  itemId?: string | null
  itemCode?: string
  itemName?: string
  includeInTransit: boolean
  nearExpiryDays: number
  slowMovingDays: number
  cooldownHours: number
  enabled: boolean
  remark?: string
  createdAt?: string
  updatedAt?: string
}

export interface AlertRulePayload {
  ruleName: string
  alertType: AlertType
  warehouseId?: string | null
  categoryId?: string | null
  itemId?: string | null
  includeInTransit?: boolean
  nearExpiryDays?: number
  slowMovingDays?: number
  cooldownHours?: number
  enabled?: boolean
  remark?: string
}

export interface InvAlertLog {
  id: string
  ruleId?: string | null
  warehouseId: string
  warehouseName?: string
  itemId: string
  itemCode?: string
  itemName?: string
  spec?: string
  batchId?: string
  batchNo?: string
  expiryDate?: string | null
  alertType: AlertType
  level: AlertLevel
  status: AlertStatus
  currentQty: string | number
  thresholdQty: string | number
  suggestQty: string | number
  message: string
  firstRaisedAt: string
  lastCheckedAt: string
  resolvedAt?: string | null
  resolveRemark?: string
}

export interface AlertLogPageResp {
  list: InvAlertLog[]
  total: number
  page: number
  pageSize: number
}

export interface ScanAlertResp {
  newCount: number
  updatedCount: number
  resolvedCount: number
  activeCount: number
  urgentCount: number
}

export const listAlertLogs = (params?: {
  status?: string
  alertType?: string
  level?: string
  warehouseId?: string
  keyword?: string
  page?: number
  pageSize?: number
}) => request<AlertLogPageResp>({ url: '/inv/alerts', method: 'GET', params })

export const scanAlerts = () =>
  request<ScanAlertResp>({ url: '/inv/alerts/scan', method: 'POST' })

export const resolveAlertLog = (id: string, remark?: string) =>
  request<{ resolved: boolean }>({
    url: `/inv/alerts/${id}/resolve`,
    method: 'POST',
    data: { remark },
  })

export const batchResolveAlertLogs = (ids: string[], remark?: string) =>
  request<{ resolvedCount: number }>({
    url: '/inv/alerts/batch-resolve',
    method: 'POST',
    data: { ids, remark },
  })

export const listAlertRules = (params?: { alertType?: string }) =>
  request<InvAlertRule[]>({ url: '/inv/alert-rules', method: 'GET', params })

export const createAlertRule = (data: AlertRulePayload) =>
  request<InvAlertRule>({ url: '/inv/alert-rules', method: 'POST', data })

export const updateAlertRule = (id: string, data: AlertRulePayload) =>
  request<InvAlertRule>({ url: `/inv/alert-rules/${id}`, method: 'PUT', data })

export const toggleAlertRule = (id: string, enabled: boolean) =>
  request<{ enabled: boolean }>({
    url: `/inv/alert-rules/${id}/toggle`,
    method: 'PUT',
    data: { enabled },
  })

export const deleteAlertRule = (id: string) =>
  request<{ deleted: boolean }>({ url: `/inv/alert-rules/${id}`, method: 'DELETE' })
