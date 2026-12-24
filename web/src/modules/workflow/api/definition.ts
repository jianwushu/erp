import { request } from '@/kernel/http'
import type { PageResult } from '@/kernel/composables/useTable'
import type { FormField } from './options'

export interface ConditionRule {
  field: string
  operator: 'eq' | 'ne' | 'gt' | 'gte' | 'lt' | 'lte' | 'in' | 'not_in' | 'contains' | 'exists'
  value: any
}

export interface ConditionGroup {
  logic: 'and' | 'or'
  rules?: ConditionRule[]
  groups?: ConditionGroup[]
}

export type GraphNodeType =
  | 'start'
  | 'approval'
  | 'exclusive_gateway'
  | 'parallel_gateway'
  | 'cc'
  | 'end'

export type ApproverType =
  | 'user'
  | 'role'
  | 'dept_leader'
  | 'multi_dept_leader'
  | 'form_field'
  | 'custom_resolver'

export type ApproveMode = 'any' | 'all' | 'percent' | 'sequential'
export type EmptyStrategy = 'auto_pass' | 'reject' | 'assign_admin'
export type TimeoutAction = 'remind' | 'escalate' | 'auto_pass'

export interface GraphNode {
  id: string
  type: GraphNodeType
  name: string
  x?: number
  y?: number
  approverType?: ApproverType
  approverIds?: string[]
  approverField?: string
  leaderLevel?: number
  resolverKey?: string
  approveMode?: ApproveMode
  approvePercent?: number
  emptyStrategy?: EmptyStrategy
  allowRejectTo?: string[]
  timeoutHours?: number
  timeoutAction?: TimeoutAction
  dedupeInitiator?: boolean
  dedupeAdjacent?: boolean
}

export interface GraphEdge {
  id: string
  from: string
  to: string
  label?: string
  priority?: number
  isDefault?: boolean
  conditions?: ConditionRule[]
  conditionGroup?: ConditionGroup
}

export interface WorkflowGraph {
  nodes: GraphNode[]
  edges: GraphEdge[]
}

export interface NodeConfig {
  key: string
  name: string
  approverType: 'user' | 'role' | 'dept_leader'
  approverIds?: string[]
  approveMode: 'any' | 'all'
  emptyStrategy?: 'auto_pass' | 'reject'
  conditions?: ConditionRule[]
}

export interface WfDefinitionSettings {
  allowWithdrawAfterFirstApprove?: boolean
  allowWithdraw?: boolean
}

export interface DefinitionExportPayload {
  schemaVersion: number
  kind: string
  exportedAt?: string
  definition: {
    code: string
    name: string
    category?: string
    description?: string
    bizType?: string
    settings?: WfDefinitionSettings
    nodes?: NodeConfig[]
    graph?: WorkflowGraph
    formSchema?: FormField[]
  }
}

export interface WfDefinition {
  id: string
  code: string
  name: string
  bizType: string
  category: string
  description: string
  nodes: NodeConfig[]
  graph?: WorkflowGraph
  settings?: WfDefinitionSettings
  formSchema: FormField[]
  status: number
  version: number
  createdAt: string
  updatedAt: string
}

export interface SimulateStep {
  nodeId: string
  nodeName: string
  nodeType: GraphNodeType | string
  approvers?: Array<{ id?: string; name?: string; nickname?: string; username?: string }>
  assignees?: Array<{ id?: string; name?: string; nickname?: string; username?: string }>
  approverNames?: string[]
  approveMode?: string
  skipped?: boolean
  reason?: string
  skipReason?: string
  warnings?: string[]
}

export interface SimulateResult {
  steps?: SimulateStep[]
  path?: SimulateStep[]
  matchedEdges?: string[]
  visitedNodeIds?: string[]
  takenEdgeIds?: string[]
  warnings?: string[]
}

export const listDefinitions = (params: Record<string, any>) =>
  request<PageResult<WfDefinition>>({ url: '/workflow/definitions', method: 'GET', params })

export const listEnabledDefinitions = () =>
  request<WfDefinition[]>({ url: '/workflow/definitions/enabled', method: 'GET' })

export const getDefinition = (id: string) =>
  request<WfDefinition>({ url: `/workflow/definitions/${id}`, method: 'GET' })

export const createDefinition = (data: Record<string, any>) =>
  request<WfDefinition>({ url: '/workflow/definitions', method: 'POST', data })

export const updateDefinition = (id: string, data: Record<string, any>) =>
  request<WfDefinition>({ url: `/workflow/definitions/${id}`, method: 'PUT', data })

export const setDefinitionStatus = (id: string, status: 0 | 1) =>
  request<WfDefinition>({ url: `/workflow/definitions/${id}/status`, method: 'PUT', data: { status } })

export const deleteDefinition = (id: string) =>
  request({ url: `/workflow/definitions/${id}`, method: 'DELETE' })

export const exportDefinition = (id: string) =>
  request<DefinitionExportPayload>({ url: `/workflow/definitions/${id}/export`, method: 'GET' })

export const importDefinition = (payload: DefinitionExportPayload) =>
  request<WfDefinition>({ url: '/workflow/definitions/import', method: 'POST', data: payload })

export const simulateDefinition = (data: {
  graph?: WorkflowGraph
  nodes?: NodeConfig[]
  formData: Record<string, any>
  initiatorDeptId?: string
}) => request<SimulateResult>({ url: '/workflow/definitions/simulate', method: 'POST', data })
