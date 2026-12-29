import { request } from '@/kernel/http'
import type {
  DefinitionPackage,
  FlowNode,
  FormField,
  PageResult,
  PredictedStep,
  StartScope,
  ValidationIssue,
  WfDefinition,
  WorkflowSettings,
} from './types'

export function listDefinitions(params: {
  page?: number
  pageSize?: number
  keyword?: string
  category?: string
  bizType?: string
  status?: number
}) {
  return request<PageResult<WfDefinition>>({
    url: '/workflow/definitions',
    method: 'GET',
    params,
  })
}

export function getDefinition(id: string) {
  return request<WfDefinition>({
    url: `/workflow/definitions/${id}`,
    method: 'GET',
  })
}

export function createDefinition(data: {
  code: string
  name: string
  bizType?: string
  category?: string
  description?: string
  icon?: string
  sort?: number
  startScope?: StartScope
  settings?: WorkflowSettings
}) {
  return request<WfDefinition>({
    url: '/workflow/definitions',
    method: 'POST',
    data,
  })
}

export function updateDefinition(
  id: string,
  data: {
    name?: string
    bizType?: string
    category?: string
    description?: string
    icon?: string
    sort?: number
    startScope?: StartScope
    settings?: WorkflowSettings
  },
) {
  return request<WfDefinition>({
    url: `/workflow/definitions/${id}`,
    method: 'PUT',
    data,
  })
}

export function saveDesign(id: string, data: { flow: FlowNode | null; form: FormField[] }) {
  return request<{ definition: WfDefinition; issues: ValidationIssue[] }>({
    url: `/workflow/definitions/${id}/design`,
    method: 'PUT',
    data,
  })
}

export function validateDesign(id: string, data?: { flow: FlowNode | null; form: FormField[] }) {
  return request<{ valid: boolean; issues: ValidationIssue[] }>({
    url: `/workflow/definitions/${id}/validate`,
    method: 'POST',
    data: data || {},
  })
}

export function publishDefinition(id: string, autoEnable = true) {
  return request<WfDefinition>({
    url: `/workflow/definitions/${id}/publish`,
    method: 'POST',
    data: { autoEnable },
  })
}

export function setDefinitionStatus(id: string, status: number) {
  return request<{ status: number }>({
    url: `/workflow/definitions/${id}/status`,
    method: 'PUT',
    data: { status },
  })
}

export function deleteDefinition(id: string) {
  return request<void>({
    url: `/workflow/definitions/${id}`,
    method: 'DELETE',
  })
}

export function exportDefinition(id: string) {
  return request<DefinitionPackage>({
    url: `/workflow/definitions/${id}/export`,
    method: 'GET',
  })
}

export function previewImport(pkg: DefinitionPackage) {
  return request<{ valid: boolean; issues: ValidationIssue[]; package: DefinitionPackage }>({
    url: '/workflow/definitions/import/preview',
    method: 'POST',
    data: pkg,
  })
}

export function importDefinition(pkg: DefinitionPackage, targetId?: string) {
  return request<{ definition: WfDefinition; issues: ValidationIssue[] }>({
    url: '/workflow/definitions/import',
    method: 'POST',
    data: { targetId: targetId || undefined, package: pkg },
  })
}

export function predictPath(id: string, formData: Record<string, any>, useDraft = false) {
  return request<PredictedStep[]>({
    url: `/workflow/definitions/${id}/predict`,
    method: 'POST',
    data: { formData, useDraft },
  })
}

export interface SimulateStep extends PredictedStep {
  assignees?: string[]
  emptyAction?: string
  warning?: string
}

export interface SimulateResult {
  steps: SimulateStep[]
  formData: Record<string, any>
  matchedIds: string[]
}

export function simulateDefinition(
  id: string,
  data: {
    initiatorId?: string
    formData: Record<string, any>
    selfAssignees?: Record<string, string[]>
    flow?: FlowNode | null
    formSchema?: FormField[]
    useDraft?: boolean
  },
) {
  return request<SimulateResult>({
    url: `/workflow/definitions/${id}/simulate`,
    method: 'POST',
    data,
  })
}

export function listApplyCatalog() {
  return request<WfDefinition[]>({
    url: '/workflow/apply/catalog',
    method: 'GET',
  })
}
