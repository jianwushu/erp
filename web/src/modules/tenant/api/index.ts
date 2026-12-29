import { request } from '@/kernel/http'
import type { PageResult } from '@/kernel/composables/useTable'
import type { MenuNode } from '@/kernel/stores/auth'

export interface SysTenant {
  id: string
  code: string
  name: string
  domain: string
  packageId?: string | null
  packageName?: string
  contactName: string
  contactPhone: string
  expireAt?: string | null
  status: number
  remark: string
  createdBy?: string
  createdByName?: string
  createdAt: string
  updatedBy?: string
  updatedByName?: string
  updatedAt?: string
}

export interface SysTenantPackage {
  id: string
  name: string
  menuIds: string[]
  status: number
  remark: string
  createdBy?: string
  createdByName?: string
  createdAt: string
  updatedBy?: string
  updatedByName?: string
  updatedAt?: string
}

export interface SaveTenantPayload {
  code: string
  name: string
  domain?: string
  packageId?: string | null
  contactName?: string
  contactPhone?: string
  expireAt?: string | null
  status: number
  remark?: string
  adminPassword?: string
}

export interface SavePackagePayload {
  name: string
  menuIds: string[]
  status: number
  remark?: string
}

export interface PublicTenantOption {
  code: string
  name: string
  expired?: boolean
  expireAt?: string | null
}

export interface CurrentTenantPackage {
  id: string
  name: string
  remark?: string
  status: number
}

export interface CurrentTenantInfo {
  id: string
  code: string
  name: string
  isPlatform: boolean
  expireAt?: string | null
  package?: CurrentTenantPackage | null
}

export const listPublicTenants = () =>
  request<PublicTenantOption[]>({ url: '/tenant/public/options', method: 'GET' })

export const getCurrentTenant = () =>
  request<CurrentTenantInfo>({ url: '/tenant/current', method: 'GET' })

export const listTenants = (params: { page: number; pageSize: number; keyword?: string; status?: number | '' }) =>
  request<PageResult<SysTenant>>({ url: '/tenant/tenants', method: 'GET', params })

export const createTenant = (data: SaveTenantPayload) =>
  request<SysTenant>({ url: '/tenant/tenants', method: 'POST', data })

export const updateTenant = (id: string, data: SaveTenantPayload) =>
  request<void>({ url: `/tenant/tenants/${id}`, method: 'PUT', data })

export const deleteTenant = (id: string) =>
  request<void>({ url: `/tenant/tenants/${id}`, method: 'DELETE' })

export const listPackages = (params: { page: number; pageSize: number; keyword?: string; status?: number | '' }) =>
  request<PageResult<SysTenantPackage>>({ url: '/tenant/packages', method: 'GET', params })

export const listActivePackages = () =>
  request<SysTenantPackage[]>({ url: '/tenant/packages/options', method: 'GET' })

export const createPackage = (data: SavePackagePayload) =>
  request<SysTenantPackage>({ url: '/tenant/packages', method: 'POST', data })

export const updatePackage = (id: string, data: SavePackagePayload) =>
  request<void>({ url: `/tenant/packages/${id}`, method: 'PUT', data })

export const deletePackage = (id: string) =>
  request<void>({ url: `/tenant/packages/${id}`, method: 'DELETE' })

export const listSystemMenus = async () => {
  const res = await request<{ menus?: MenuNode[] }>({ url: '/system/options', method: 'GET' })
  return res?.menus || []
}
