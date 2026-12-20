import { request } from '@/kernel/http'
import type { PageResult } from '@/kernel/composables/useTable'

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

export type FormFieldType =
  | 'text'
  | 'textarea'
  | 'number'
  | 'money'
  | 'date'
  | 'datetime'
  | 'select'
  | 'dict'
  | 'user'
  | 'dept'
  | 'switch'

export interface FormFieldOption {
  label: string
  value: string
}

export interface FormField {
  key: string
  label: string
  type: FormFieldType
  required?: boolean
  placeholder?: string
  options?: Array<FormFieldOption | string>
  dictCode?: string
  unit?: string
  precision?: number
  group?: string
  span?: number
  format?: string
  readonly?: boolean
  sort?: number
}

export interface BizObjectOption {
  code: string
  name: string
  module?: string
  formSchema?: FormField[]
}

export const GENERAL_BIZ_TYPE_FILTER = '__general__'

export function normalizeFieldOptions(options?: Array<FormFieldOption | string>): FormFieldOption[] {
  if (!options) return []
  return options
    .map((o) => {
      if (typeof o === 'string') {
        const v = o.trim()
        return { label: v, value: v }
      }
      const label = (o.label || o.value || '').trim()
      const value = (o.value || o.label || '').trim()
      return { label, value }
    })
    .filter((o) => o.value !== '')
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

export interface WfDefinitionSettings {
  allowWithdrawAfterFirstApprove?: boolean
  allowWithdraw?: boolean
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

export interface WfInstance {
  id: string
  definitionId: string
  definitionCode: string
  definitionName: string
  definitionVersion: number
  nodesSnapshot: NodeConfig[]
  graphSnapshot?: WorkflowGraph
  activeNodes?: string[]
  bizType: string
  bizId?: string
  title: string
  summary: string
  formData: Record<string, any>
  initiatorId: string
  initiatorName: string
  initiatorDeptId?: string
  currentNodeIndex: number
  currentNodeName: string
  status: 'pending' | 'approved' | 'rejected' | 'withdrawn'
  finishedAt?: string
  version: number
  createdAt: string
}

export interface WfTask {
  id: string
  instanceId: string
  nodeId?: string
  nodeIndex: number
  nodeKey: string
  nodeName: string
  approveMode: ApproveMode
  approvePercent?: number
  seqOrder?: number
  parentTaskId?: string
  addSignType?: 'before' | 'after' | string
  assigneeId: string
  assigneeName: string
  originalAssigneeId?: string
  originalAssigneeName?: string
  dueAt?: string
  status: 'pending' | 'approved' | 'rejected' | 'cancelled' | 'transferred' | 'returned' | 'waiting'
  comment: string
  handledAt?: string
  createdAt: string
}

export interface WfHistory {
  id: string
  instanceId: string
  taskId?: string
  nodeKey: string
  nodeName: string
  action: string
  operatorId?: string
  operatorName: string
  comment: string
  createdAt: string
}

export interface WfCC {
  id: string
  instanceId: string
  nodeId: string
  nodeName: string
  userId: string
  userName: string
  isRead: boolean
  readAt?: string
  createdAt: string
  title?: string
  definitionName?: string
  initiatorName?: string
  instanceStatus?: string
}

export interface WfDelegate {
  id: string
  delegatorId: string
  delegatorName: string
  delegateeId: string
  delegateeName: string
  bizType: string
  startAt: string
  endAt: string
  status: number
  remark: string
  createdAt: string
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

export interface TaskItem extends WfTask {
  title: string
  summary: string
  definitionCode: string
  definitionName: string
  initiatorName: string
  instanceStatus: string
}

export interface ReturnableNode {
  nodeId: string
  nodeName: string
}

export interface InstanceDetail {
  instance: WfInstance
  formSchema?: FormField[]
  tasks: WfTask[]
  history: WfHistory[]
  ccs?: WfCC[]
  returnableNodes?: ReturnableNode[]
}

export interface UserOption {
  id: string
  username: string
  nickname: string
}

export interface RoleOption {
  id: string
  code: string
  name: string
}

export interface DeptOption {
  id: string
  parentId?: string
  name: string
  leader: string
}

// 组织选项
export const listUserOptions = (keyword = '') =>
  request<UserOption[]>({ url: '/workflow/options/users', method: 'GET', params: { keyword } })

export const listRoleOptions = () =>
  request<RoleOption[]>({ url: '/workflow/options/roles', method: 'GET' })

export const listDeptOptions = () =>
  request<DeptOption[]>({ url: '/workflow/options/depts', method: 'GET' })

export const listBizObjectOptions = () =>
  request<BizObjectOption[]>({ url: '/workflow/options/biz-objects', method: 'GET' })

// 流程定义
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

// 审批实例
export const listMyInstances = (params: Record<string, any>) =>
  request<PageResult<WfInstance>>({ url: '/workflow/instances/mine', method: 'GET', params })

export const listAllInstances = (params: Record<string, any>) =>
  request<PageResult<WfInstance>>({ url: '/workflow/instances', method: 'GET', params })

export const startInstance = (data: Record<string, any>) =>
  request<WfInstance>({ url: '/workflow/instances', method: 'POST', data })

export const getInstanceDetail = (id: string) =>
  request<InstanceDetail>({ url: `/workflow/instances/${id}`, method: 'GET' })

export const withdrawInstance = (id: string, comment = '') =>
  request({ url: `/workflow/instances/${id}/withdraw`, method: 'POST', data: { comment } })

// 任务待办 / 已办
export const listTodoTasks = (params: Record<string, any>) =>
  request<PageResult<TaskItem>>({ url: '/workflow/tasks/todo', method: 'GET', params })

export const listDoneTasks = (params: Record<string, any>) =>
  request<PageResult<TaskItem>>({ url: '/workflow/tasks/done', method: 'GET', params })

export const approveTask = (id: string, comment = '') =>
  request({ url: `/workflow/tasks/${id}/approve`, method: 'POST', data: { comment } })

export const rejectTask = (id: string, comment = '') =>
  request({ url: `/workflow/tasks/${id}/reject`, method: 'POST', data: { comment } })

export const transferTask = (id: string, targetUserId: string, comment = '') =>
  request({ url: `/workflow/tasks/${id}/transfer`, method: 'POST', data: { targetUserId, comment } })

export const returnTask = (id: string, targetNodeId: string, comment = '') =>
  request({ url: `/workflow/tasks/${id}/return`, method: 'POST', data: { targetNodeId, comment } })

export const addSignTask = (
  id: string,
  mode: 'before' | 'after',
  targetUserIds: string[],
  comment = '',
) =>
  request({
    url: `/workflow/tasks/${id}/add-sign`,
    method: 'POST',
    data: { mode, targetUserIds, comment },
  })

// 抄送我的
export const listMyCC = (params: Record<string, any>) =>
  request<PageResult<WfCC>>({ url: '/workflow/cc', method: 'GET', params })

export const markCCRead = (id: string) =>
  request({ url: `/workflow/cc/${id}/read`, method: 'POST' })

// 审批代理
export const listDelegates = (params: Record<string, any>) =>
  request<PageResult<WfDelegate>>({ url: '/workflow/delegates', method: 'GET', params })

export const createDelegate = (data: Record<string, any>) =>
  request<WfDelegate>({ url: '/workflow/delegates', method: 'POST', data })

export const updateDelegate = (id: string, data: Record<string, any>) =>
  request<WfDelegate>({ url: `/workflow/delegates/${id}`, method: 'PUT', data })

export const deleteDelegate = (id: string) =>
  request({ url: `/workflow/delegates/${id}`, method: 'DELETE' })
