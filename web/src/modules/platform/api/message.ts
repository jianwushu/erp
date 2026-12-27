import { request } from '@/kernel/http'
import type { PageResult } from '@/kernel/composables/useTable'

export interface InboxMessage {
  id: string
  userId: string
  category: string
  level: string
  title: string
  content: string
  bizType: string
  bizId?: string
  actionUrl: string
  isRead: boolean
  readAt?: string
  createdAt: string
}

export interface ChannelConfig {
  id: string
  name: string
  channelType: string
  webhookUrl: string
  secret?: string
  corpId: string
  agentId: number
  appId: string
  portalBaseUrl: string
  smtpHost: string
  smtpPort: number
  smtpUser: string
  smtpPass?: string
  smtpFrom: string
  minLevel: string
  categories: string[]
  status: number
  remark: string
  hasSecret?: boolean
  hasSmtpPass?: boolean
  createdBy?: string
  createdByName?: string
  createdAt: string
  updatedBy?: string
  updatedByName?: string
  updatedAt: string
}

export const listInbox = (params: Record<string, any>) =>
  request<PageResult<InboxMessage>>({ url: '/message/inbox', method: 'GET', params })

export const getUnreadCount = () =>
  request<{ count: number }>({ url: '/message/inbox/unread-count', method: 'GET' })

export const markInboxRead = (id: string) =>
  request({ url: `/message/inbox/${id}/read`, method: 'POST' })

export const markAllInboxRead = () =>
  request({ url: '/message/inbox/read-all', method: 'POST' })

export const deleteInbox = (id: string) =>
  request({ url: `/message/inbox/${id}`, method: 'DELETE' })

export const deleteInboxBatch = (ids: string[]) =>
  request<{ deleted: number }>({ url: '/message/inbox/batch-delete', method: 'POST', data: { ids } })

export const listChannels = (params: Record<string, any>) =>
  request<PageResult<ChannelConfig>>({ url: '/message/channels', method: 'GET', params })

export const createChannel = (data: Record<string, any>) =>
  request<ChannelConfig>({ url: '/message/channels', method: 'POST', data })

export const updateChannel = (id: string, data: Record<string, any>) =>
  request({ url: `/message/channels/${id}`, method: 'PUT', data })

export const deleteChannel = (id: string) =>
  request({ url: `/message/channels/${id}`, method: 'DELETE' })

export interface VarHint {
  key: string
  label: string
}

export interface RouteTarget {
  channelId: string
  deliverMode?: 'per_user' | 'batch'
  batchAll?: boolean
  mentionMode?: 'none' | 'all' | 'recipients' | 'custom'
  mentionEmails?: string[]
}

export interface SceneRoute {
  id: string
  sceneCode: string
  enabled: boolean
  inboxEnabled: boolean
  msgFormat: 'auto' | 'text' | 'markdown'
  titleTpl: string
  contentTpl: string
  targets: RouteTarget[]
  extraEmails: string[]
  extraRoleCodes: string[]
  remark: string
  updatedAt?: string
}

export interface SceneView {
  code: string
  module: string
  name: string
  category: string
  defaultLevel: string
  description: string
  defaultInbox: boolean
  audienceHint: string
  isBroadcast: boolean
  varHints: VarHint[]
  registered: boolean
  configured: boolean
  route?: SceneRoute
}

export const testChannel = (id: string, receiver?: string) =>
  request({ url: `/message/channels/${id}/test`, method: 'POST', data: receiver ? { receiver } : {} })

export const listScenes = () =>
  request<SceneView[]>({ url: '/message/scenes', method: 'GET' })

export const upsertSceneRoute = (code: string, data: Record<string, any>) =>
  request<SceneRoute>({ url: `/message/scenes/${encodeURIComponent(code)}/route`, method: 'PUT', data })

export const deleteSceneRoute = (code: string) =>
  request({ url: `/message/scenes/${encodeURIComponent(code)}/route`, method: 'DELETE' })
