import { request } from '@/kernel/http'

export interface SysDept {
  id: string
  parentId?: string | null
  name: string
  sort: number
  leader: string
  phone: string
  email: string
  status: number
  children?: SysDept[]
  createdBy?: string
  createdByName?: string
  createdAt?: string
  updatedBy?: string
  updatedByName?: string
  updatedAt?: string
}

export const listDepts = () =>
  request<SysDept[]>({ url: '/system/depts', method: 'GET' })
export const createDept = (data: Record<string, any>) =>
  request<SysDept>({ url: '/system/depts', method: 'POST', data })
export const updateDept = (id: string, data: Record<string, any>) =>
  request({ url: `/system/depts/${id}`, method: 'PUT', data })
export const deleteDept = (id: string) =>
  request({ url: `/system/depts/${id}`, method: 'DELETE' })
