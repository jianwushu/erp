import { request } from '@/kernel/http'
import type { PageResult } from '@/kernel/composables/useTable'

export interface MdmWarehouse {
  id: string
  whCode: string
  whName: string
  whType: string
  managerId?: string | null
  allowNegative: boolean
  enableLocation: boolean
  status: string
  address?: string
  remark?: string
}

export interface MdmLocation {
  id: string
  warehouseId: string
  locCode: string
  locName: string
  zone: string
  status: string
  remark?: string
}

export interface RoleWarehouseConfig {
  roleId: string
  allWarehouse: boolean
  warehouseIds: string[]
}

export const listWarehouses = (params?: { keyword?: string; whType?: string; status?: string }) =>
  request<MdmWarehouse[] | PageResult<MdmWarehouse>>({
    url: '/mdm/warehouses',
    method: 'GET',
    params,
  })

export const createWarehouse = (data: Partial<MdmWarehouse>) =>
  request<MdmWarehouse>({ url: '/mdm/warehouses', method: 'POST', data })

export const updateWarehouse = (id: string, data: Partial<MdmWarehouse>) =>
  request<MdmWarehouse>({ url: `/mdm/warehouses/${id}`, method: 'PUT', data })

export const deleteWarehouse = (id: string) =>
  request<void>({ url: `/mdm/warehouses/${id}`, method: 'DELETE' })

export const listLocations = (params?: { warehouseId?: string; keyword?: string }) =>
  request<MdmLocation[] | PageResult<MdmLocation>>({
    url: '/mdm/locations',
    method: 'GET',
    params,
  })

export const createLocation = (data: Partial<MdmLocation>) =>
  request<MdmLocation>({ url: '/mdm/locations', method: 'POST', data })

export const updateLocation = (id: string, data: Partial<MdmLocation>) =>
  request<MdmLocation>({ url: `/mdm/locations/${id}`, method: 'PUT', data })

export const deleteLocation = (id: string) =>
  request<void>({ url: `/mdm/locations/${id}`, method: 'DELETE' })

export const getRoleWarehouse = (roleId: string) =>
  request<RoleWarehouseConfig>({ url: `/mdm/role-warehouses/${roleId}`, method: 'GET' })

export const saveRoleWarehouse = (
  roleId: string,
  data: { allWarehouse: boolean; warehouseIds: string[] },
) => request<RoleWarehouseConfig>({ url: `/mdm/role-warehouses/${roleId}`, method: 'PUT', data })
