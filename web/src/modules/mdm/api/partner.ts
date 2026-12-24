import { request } from '@/kernel/http'
import type { PageResult } from '@/kernel/composables/useTable'

export interface MdmPartnerContact {
  id?: string
  partnerType?: string
  partnerId?: string
  name: string
  title?: string
  phone: string
  email?: string
  isDefault: boolean
  remark?: string
}

export interface MdmPartnerAddress {
  id?: string
  partnerType?: string
  partnerId?: string
  label: string
  address: string
  receiver: string
  phone: string
  isDefault: boolean
  remark?: string
}

export interface MdmSupplier {
  id: string
  supplierCode: string
  supplierName: string
  shortName: string
  category: string
  grade: string
  creditScore: string | number
  status: string
  taxNo?: string
  bankName?: string
  bankAccount?: string
  defaultTaxRateId?: string | null
  currencyCode: string
  paymentTermId?: string | null
  ownerId?: string | null
  deptId?: string | null
  remark?: string
  contacts?: MdmPartnerContact[]
  addresses?: MdmPartnerAddress[]
  createdAt?: string
  updatedAt?: string
}

export interface MdmCustomer {
  id: string
  customerCode: string
  customerName: string
  shortName: string
  category: string
  grade: string
  creditScore: string | number
  status: string
  creditLimit: string | number
  creditDays: number
  priceLevel: string
  taxNo?: string
  bankName?: string
  bankAccount?: string
  defaultTaxRateId?: string | null
  currencyCode: string
  paymentTermId?: string | null
  salesmanId?: string | null
  deptId?: string | null
  remark?: string
  contacts?: MdmPartnerContact[]
  addresses?: MdmPartnerAddress[]
  createdAt?: string
  updatedAt?: string
}

export const listSuppliers = (params?: {
  keyword?: string
  status?: string
  grade?: string
  page?: number
  pageSize?: number
}) => request<PageResult<MdmSupplier>>({ url: '/mdm/suppliers', method: 'GET', params })

export const getSupplier = (id: string) =>
  request<MdmSupplier>({ url: `/mdm/suppliers/${id}`, method: 'GET' })

export const createSupplier = (data: Partial<MdmSupplier>) =>
  request<MdmSupplier>({ url: '/mdm/suppliers', method: 'POST', data })

export const updateSupplier = (id: string, data: Partial<MdmSupplier>) =>
  request<MdmSupplier>({ url: `/mdm/suppliers/${id}`, method: 'PUT', data })

export const deleteSupplier = (id: string) =>
  request<void>({ url: `/mdm/suppliers/${id}`, method: 'DELETE' })

export const listCustomers = (params?: {
  keyword?: string
  status?: string
  grade?: string
  page?: number
  pageSize?: number
}) => request<PageResult<MdmCustomer>>({ url: '/mdm/customers', method: 'GET', params })

export const getCustomer = (id: string) =>
  request<MdmCustomer>({ url: `/mdm/customers/${id}`, method: 'GET' })

export const createCustomer = (data: Partial<MdmCustomer>) =>
  request<MdmCustomer>({ url: '/mdm/customers', method: 'POST', data })

export const updateCustomer = (id: string, data: Partial<MdmCustomer>) =>
  request<MdmCustomer>({ url: `/mdm/customers/${id}`, method: 'PUT', data })

export const deleteCustomer = (id: string) =>
  request<void>({ url: `/mdm/customers/${id}`, method: 'DELETE' })
