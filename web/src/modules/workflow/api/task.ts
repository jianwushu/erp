import { request } from '@/kernel/http'
import type { AttachmentRef, CCItem, PageResult, TaskItem, WfDelegate, WfInstance } from './types'

export interface CenterCounts {
  todo: number
  unreadCC: number
  activeMine: number
}

export function getCenterCounts() {
  return request<CenterCounts>({
    url: '/workflow/center/counts',
    method: 'GET',
  })
}

export function listTodoTasks(params: { page?: number; pageSize?: number; keyword?: string }) {
  return request<PageResult<TaskItem>>({
    url: '/workflow/tasks/todo',
    method: 'GET',
    params,
  })
}

export function listDoneTasks(params: { page?: number; pageSize?: number; keyword?: string; status?: string }) {
  return request<PageResult<TaskItem>>({
    url: '/workflow/tasks/done',
    method: 'GET',
    params,
  })
}

export function handleTask(
  taskId: string,
  data: {
    action: 'approve' | 'reject' | 'transfer' | 'add_sign'
    comment?: string
    attachments?: AttachmentRef[]
    formDataPatch?: Record<string, any>
    targetNodeId?: string
    targetUserId?: string
    addSignType?: 'before' | 'after'
    addSignUsers?: string[]
  },
) {
  return request<WfInstance>({
    url: `/workflow/tasks/${taskId}/handle`,
    method: 'POST',
    data,
  })
}

export function listMyCC(params: { page?: number; pageSize?: number; keyword?: string; unreadOnly?: boolean }) {
  return request<PageResult<CCItem>>({
    url: '/workflow/cc',
    method: 'GET',
    params,
  })
}

export function markCCRead(id: string) {
  return request<void>({
    url: `/workflow/cc/${id}/read`,
    method: 'POST',
  })
}

export function listMyDelegates() {
  return request<WfDelegate[]>({
    url: '/workflow/delegates',
    method: 'GET',
  })
}

export function createDelegate(data: {
  delegateeId: string
  defCode?: string
  startAt: string
  endAt: string
  remark?: string
}) {
  return request<WfDelegate>({
    url: '/workflow/delegates',
    method: 'POST',
    data,
  })
}

export function updateDelegate(
  id: string,
  data: {
    delegateeId: string
    defCode?: string
    startAt: string
    endAt: string
    status: number
    remark?: string
  },
) {
  return request<WfDelegate>({
    url: `/workflow/delegates/${id}`,
    method: 'PUT',
    data,
  })
}

export function deleteDelegate(id: string) {
  return request<void>({
    url: `/workflow/delegates/${id}`,
    method: 'DELETE',
  })
}
