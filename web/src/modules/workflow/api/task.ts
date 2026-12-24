import { request } from '@/kernel/http'
import type { PageResult } from '@/kernel/composables/useTable'
import type { ApproveMode } from './definition'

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

export interface TaskItem extends WfTask {
  title: string
  summary: string
  definitionCode: string
  definitionName: string
  initiatorName: string
  instanceStatus: string
}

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
