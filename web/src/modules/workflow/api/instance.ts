import { request } from '@/kernel/http'
import type { PageResult } from '@/kernel/composables/useTable'
import type { FormField } from './options'
import type { NodeConfig, WorkflowGraph } from './definition'
import type { WfTask } from './task'
import type { WfCC } from './cc'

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
