import { request } from '@/kernel/http'

export interface MdmCategory {
  id: string
  catCode: string
  catName: string
  parentId?: string | null
  sort: number
  remark?: string
  children?: MdmCategory[]
}

export const listCategories = (params?: { keyword?: string; flat?: boolean }) =>
  request<MdmCategory[]>({ url: '/mdm/categories', method: 'GET', params })

export const createCategory = (data: Partial<MdmCategory>) =>
  request<MdmCategory>({ url: '/mdm/categories', method: 'POST', data })

export const updateCategory = (id: string, data: Partial<MdmCategory>) =>
  request<MdmCategory>({ url: `/mdm/categories/${id}`, method: 'PUT', data })

export const deleteCategory = (id: string) =>
  request<void>({ url: `/mdm/categories/${id}`, method: 'DELETE' })
