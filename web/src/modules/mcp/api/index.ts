import { request } from '@/kernel/http'

export interface McpToken {
  id: string
  userId: string
  name: string
  tokenPrefix: string
  allowWrite: boolean
  maxSensitivity?: 'S0' | 'S1' | 'S2'
  allowedTools?: string[]
  allowedPerms?: string[]
  expiresAt?: string
  lastUsedAt?: string
  status: number
  remark: string
  createdBy?: string
  createdByName?: string
  createdAt: string
  updatedBy?: string
  updatedByName?: string
  updatedAt?: string
}

export interface McpToolInfo {
  name: string
  description: string
  perm?: string
  risk: 'read' | 'write' | 'destructive'
  inputSchema?: Record<string, any>
}

export interface CreateTokenPayload {
  userId?: string
  name: string
  allowWrite: boolean
  maxSensitivity?: 'S0' | 'S1' | 'S2'
  allowedTools: string[]
  allowedPerms?: string[]
  expiresDays: number
  remark: string
}

export interface CreateTokenResult {
  token: McpToken
  plainToken: string
}

export interface UpdateTokenPayload {
  name: string
  allowWrite: boolean
  maxSensitivity?: 'S0' | 'S1' | 'S2'
  allowedTools: string[]
  allowedPerms?: string[]
  expiresDays?: number
  remark: string
}

export const listRegisteredTools = (scope?: 'self' | 'all') =>
  request<McpToolInfo[]>({ url: '/mcp/tools', method: 'GET', params: scope ? { scope } : undefined })

export const listMyTokens = () =>
  request<McpToken[]>({ url: '/mcp/my-tokens', method: 'GET' })

export const createMyToken = (data: CreateTokenPayload) =>
  request<CreateTokenResult>({ url: '/mcp/my-tokens', method: 'POST', data })

export const updateMyToken = (id: string, data: UpdateTokenPayload) =>
  request({ url: `/mcp/my-tokens/${id}`, method: 'PUT', data })

export const revokeMyToken = (id: string) =>
  request({ url: `/mcp/my-tokens/${id}`, method: 'DELETE' })

export const listAllTokens = (params: { page: number; pageSize: number; keyword?: string }) =>
  request<{ list: McpToken[]; total: number }>({ url: '/mcp/tokens', method: 'GET', params })

export const createManagedToken = (data: CreateTokenPayload) =>
  request<CreateTokenResult>({ url: '/mcp/tokens', method: 'POST', data })

export const updateManagedToken = (id: string, data: UpdateTokenPayload) =>
  request({ url: `/mcp/tokens/${id}`, method: 'PUT', data })

export const setTokenStatus = (id: string, status: number) =>
  request({ url: `/mcp/tokens/${id}/status`, method: 'PUT', data: { status } })

export const revokeManagedToken = (id: string) =>
  request({ url: `/mcp/tokens/${id}`, method: 'DELETE' })
