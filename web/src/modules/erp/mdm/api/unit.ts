import { request } from '@/kernel/http'
import type { PageResult } from '@/kernel/composables/useTable'

export interface MdmUnit {
  id: string
  unitCode: string
  unitName: string
  precision: number
  remark?: string
}

export const listUnits = (params?: { keyword?: string }) =>
  request<MdmUnit[] | PageResult<MdmUnit>>({ url: '/mdm/units', method: 'GET', params })

export const createUnit = (data: Partial<MdmUnit>) =>
  request<MdmUnit>({ url: '/mdm/units', method: 'POST', data })

export const updateUnit = (id: string, data: Partial<MdmUnit>) =>
  request<MdmUnit>({ url: `/mdm/units/${id}`, method: 'PUT', data })

export const deleteUnit = (id: string) =>
  request<void>({ url: `/mdm/units/${id}`, method: 'DELETE' })
