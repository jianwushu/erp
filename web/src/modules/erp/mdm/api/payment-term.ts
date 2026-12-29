import { request } from '@/kernel/http'
import type { PageResult } from '@/kernel/composables/useTable'

export interface PaymentStage {
  name: string
  ratio: number | string
  days: number
  remark?: string
}

export interface MdmPaymentTerm {
  id: string
  termCode: string
  termName: string
  creditDays: number
  stages: PaymentStage[]
  remark?: string
}

export const listPaymentTerms = (params?: { keyword?: string }) =>
  request<MdmPaymentTerm[] | PageResult<MdmPaymentTerm>>({
    url: '/mdm/payment-terms',
    method: 'GET',
    params,
  })

export const createPaymentTerm = (data: Partial<MdmPaymentTerm>) =>
  request<MdmPaymentTerm>({ url: '/mdm/payment-terms', method: 'POST', data })

export const updatePaymentTerm = (id: string, data: Partial<MdmPaymentTerm>) =>
  request<MdmPaymentTerm>({ url: `/mdm/payment-terms/${id}`, method: 'PUT', data })

export const deletePaymentTerm = (id: string) =>
  request<void>({ url: `/mdm/payment-terms/${id}`, method: 'DELETE' })
