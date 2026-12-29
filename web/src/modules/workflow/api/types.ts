export type NodeType = 'start' | 'approve' | 'cc' | 'service' | 'condition' | 'parallel'
export type ApproverType =
  | 'user'
  | 'role'
  | 'dept_leader'
  | 'multi_dept_leader'
  | 'form_field'
  | 'custom_resolver'
  | 'initiator_self'
export type MultiMode = 'any' | 'all' | 'percent' | 'sequential'
export type EmptyAction = 'auto_pass' | 'reject' | 'assign_admin'
export type RejectStrategy = 'to_start' | 'to_prev' | 'to_any' | 'end_reject'
export type FieldPerm = 'read' | 'edit' | 'hide'

export interface ConditionRule {
  field: string
  operator: 'eq' | 'ne' | 'gt' | 'gte' | 'lt' | 'lte' | 'in' | 'not_in' | 'contains' | 'exists'
  value: any
}

export interface ConditionGroup {
  logic?: 'and' | 'or'
  rules?: ConditionRule[]
  groups?: ConditionGroup[]
}

export interface ApproverConfig {
  type: ApproverType
  userIds?: string[]
  roleIds?: string[]
  roleCodes?: string[]
  deptIds?: string[]
  formField?: string
  leaderLevel?: number
  resolverKey?: string
  resolverParams?: Record<string, any>
}

export interface FlowBranch {
  id: string
  name: string
  priority?: number
  isDefault?: boolean
  condition?: ConditionGroup
  next?: FlowNode | null
}

export interface FlowNode {
  id: string
  type: NodeType
  name: string
  next?: FlowNode | null
  branches?: FlowBranch[]
  presetKey?: string
  bizConfig?: Record<string, any>
  approver?: ApproverConfig
  multiMode?: MultiMode
  passThreshold?: number
  emptyAction?: EmptyAction
  rejectStrategy?: RejectStrategy
  timeoutHours?: number
  timeoutAction?: 'remind' | 'auto_pass' | 'auto_reject'
  dedupeInitiator?: boolean
  dedupeAdjacent?: boolean
  fieldPerms?: Record<string, FieldPerm>
}

export interface AttachmentRef {
  fileId: string
  name: string
  size?: number
  mime?: string
}

export interface FormFieldOption {
  label: string
  value: string
}

export interface VisibleCondition {
  field: string
  operator: string
  value: any
}

export interface PreloadBinding {
  key: string
  path?: string
  params?: Record<string, any>
  triggerFields?: string[]
  snapshotOnSubmit?: boolean
  requiredOnLoad?: boolean
}

export interface SubTableColumn {
  key: string
  label: string
  type: 'text' | 'number' | 'money' | 'select' | 'dict' | 'date'
  required?: boolean
  readonly?: boolean
  precision?: number
  unit?: string
  dictCode?: string
  options?: FormFieldOption[]
  formula?: string
  width?: number
}

export interface FormField {
  key: string
  label: string
  type:
    | 'text'
    | 'textarea'
    | 'number'
    | 'money'
    | 'metric'
    | 'date'
    | 'datetime'
    | 'daterange'
    | 'select'
    | 'radio'
    | 'checkbox'
    | 'dict'
    | 'user'
    | 'dept'
    | 'switch'
    | 'attachment'
    | 'subtable'
  required?: boolean
  placeholder?: string
  defaultValue?: any
  options?: FormFieldOption[]
  dictCode?: string
  unit?: string
  precision?: number
  min?: number
  max?: number
  group?: string
  span?: number
  format?: string
  readonly?: boolean
  hidden?: boolean
  sort?: number
  maxCount?: number
  maxSizeMB?: number
  accept?: string
  columns?: SubTableColumn[]
  minRows?: number
  maxRows?: number
  sumFrom?: string
  visibleWhen?: VisibleCondition
  preload?: PreloadBinding
}

export interface StartScope {
  mode: 'all' | 'custom'
  roleIds?: string[]
  deptIds?: string[]
  userIds?: string[]
}

export interface WorkflowSettings {
  allowWithdrawAfterFirstApprove?: boolean
}

export interface WfDefinition {
  id: string
  code: string
  name: string
  bizType: string
  category: string
  description: string
  icon: string
  sort: number
  status: number
  startScope: StartScope
  settings: WorkflowSettings
  draftFlow: FlowNode | null
  draftForm: FormField[]
  publishedFlow: FlowNode | null
  publishedForm: FormField[]
  publishedVersion: number
  publishedAt?: string
  version: number
  createdAt: string
  updatedAt: string
}

export interface WfInstance {
  id: string
  instNo: string
  defId: string
  defCode: string
  defName: string
  defVersion: number
  bizType: string
  bizId?: string
  title: string
  summary: string
  flowSnapshot: FlowNode | null
  formSnapshot: FormField[]
  formData: Record<string, any>
  selfAssignees?: Record<string, string[]>
  initiatorId: string
  initiatorName: string
  initiatorDeptId?: string
  initiatorDeptName: string
  status: 'draft' | 'running' | 'approved' | 'rejected' | 'withdrawn' | 'terminated'
  currentNodeNames: string
  startedAt?: string
  finishedAt?: string
  durationSec: number
  createdAt: string
}

export interface WfTask {
  id: string
  instanceId: string
  branchPath: string
  nodeId: string
  nodeName: string
  nodePreset: string
  taskType: 'approve' | 'add_sign'
  approveMode: MultiMode
  approvePercent: number
  seqOrder: number
  parentTaskId?: string
  addSignType?: string
  assigneeId: string
  assigneeName: string
  originalAssigneeId?: string
  originalAssigneeName?: string
  status: 'pending' | 'approved' | 'rejected' | 'cancelled' | 'transferred' | 'waiting'
  comment: string
  dueAt?: string
  remindCount: number
  handledAt?: string
  createdAt: string
}

export interface WfHistory {
  id: string
  instanceId: string
  taskId?: string
  nodeId: string
  nodeName: string
  action: string
  operatorId?: string
  operatorName: string
  comment: string
  targetInfo: string
  attachments: AttachmentRef[]
  durationSec: number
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
}

export interface WfDelegate {
  id: string
  delegatorId: string
  delegatorName: string
  delegateeId: string
  delegateeName: string
  defCode: string
  startAt: string
  endAt: string
  status: number
  remark: string
  createdAt: string
}

export interface PredictedStep {
  nodeId: string
  nodeName: string
  nodeType: NodeType
  presetKey?: string
  branchName?: string
  approverType?: ApproverType
  multiMode?: MultiMode
  parallelGroup?: string
}

export interface InstanceDetail {
  instance: WfInstance
  tasks: WfTask[]
  histories: WfHistory[]
  predictedPath: PredictedStep[]
  currentTask?: WfTask
  currentFieldPerms?: Record<string, FieldPerm>
  bizData?: any
}

export interface TaskItem {
  task: WfTask
  instance: WfInstance
}

export interface CCItem {
  cc: WfCC
  instance: WfInstance
}

export interface ValidationIssue {
  level: 'error' | 'warning'
  scope: 'flow' | 'form'
  targetId?: string
  message: string
}

export interface DefinitionPackage {
  schemaVersion: number
  kind: 'workflow.definition'
  code: string
  name: string
  bizType?: string
  category?: string
  description?: string
  icon?: string
  startScope?: StartScope
  settings?: WorkflowSettings
  formSchema: FormField[]
  flow: FlowNode | null
}

export interface BizObjectOption {
  code: string
  name: string
  module?: string
  formSchema?: FormField[]
}

export interface NodePresetMeta {
  key: string
  name: string
  nodeType: 'approve' | 'service'
  description?: string
  icon?: string
  color?: string
  bizTypes?: string[]
  configSchema?: FormField[]
}

export interface ApproverResolverMeta {
  key: string
  name: string
  description?: string
  bizTypes?: string[]
  paramsSchema?: FormField[]
}

export interface DataLoaderMeta {
  key: string
  name: string
  description?: string
  bizTypes?: string[]
  paramsSchema?: FormField[]
  outputFields?: FormField[]
}

export interface ExtensionCatalog {
  bizObjects: BizObjectOption[]
  nodePresets: NodePresetMeta[]
  approverResolvers: ApproverResolverMeta[]
  dataLoaders: DataLoaderMeta[]
}

export interface UserOption {
  id: string
  username: string
  nickname: string
  deptId?: string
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
  leaderUserId?: string
}

export interface OrgOptions {
  users: UserOption[]
  roles: RoleOption[]
  depts: DeptOption[]
}

export interface AISpecResponse {
  schemaVersion: number
  markdown: string
  extensions: ExtensionCatalog
  examples: Record<string, DefinitionPackage>
}

export interface PageResult<T> {
  list: T[]
  total: number
}
