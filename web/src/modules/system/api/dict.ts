import { request } from '@/kernel/http'

export interface SysDictType {
  id: string
  name: string
  code: string
  status: number
  remark: string
  createdBy?: string
  createdByName?: string
  createdAt?: string
  updatedBy?: string
  updatedByName?: string
  updatedAt?: string
}

export interface SysDictData {
  id: string
  dictCode: string
  label: string
  labelI18n?: Record<string, string>
  value: string
  tagType: string
  sort: number
  status: number
  remark: string
  createdBy?: string
  createdByName?: string
  createdAt?: string
  updatedBy?: string
  updatedByName?: string
  updatedAt?: string
}

export const listDictTypes = (params?: Record<string, any>) =>
  request<SysDictType[]>({ url: '/system/dict/types', method: 'GET', params })
export const createDictType = (data: Record<string, any>) =>
  request<SysDictType>({ url: '/system/dict/types', method: 'POST', data })
export const updateDictType = (id: string, data: Record<string, any>) =>
  request({ url: `/system/dict/types/${id}`, method: 'PUT', data })
export const deleteDictType = (id: string) =>
  request({ url: `/system/dict/types/${id}`, method: 'DELETE' })

export const listDictData = (dictCode: string) =>
  request<SysDictData[]>({ url: '/system/dict/data', method: 'GET', params: { dictCode } })
export const createDictData = (data: Record<string, any>) =>
  request<SysDictData>({ url: '/system/dict/data', method: 'POST', data })
export const updateDictData = (id: string, data: Record<string, any>) =>
  request({ url: `/system/dict/data/${id}`, method: 'PUT', data })
export const deleteDictData = (id: string) =>
  request({ url: `/system/dict/data/${id}`, method: 'DELETE' })
