import { request } from '@/kernel/http'
import type { PageResult } from '@/kernel/composables/useTable'

export interface MdmTaxRate {
  id: string
  taxCode: string
  taxName: string
  rate: string | number
  isDefault: boolean
  remark?: string
}

export interface MdmCurrency {
  id: string
  currencyCode: string
  currencyName: string
  symbol: string
  exchangeRate: string | number
  isBase: boolean
  remark?: string
}

export const listTaxRates = () =>
  request<MdmTaxRate[] | PageResult<MdmTaxRate>>({ url: '/mdm/tax-rates', method: 'GET' })

export const createTaxRate = (data: Partial<MdmTaxRate>) =>
  request<MdmTaxRate>({ url: '/mdm/tax-rates', method: 'POST', data })

export const updateTaxRate = (id: string, data: Partial<MdmTaxRate>) =>
  request<MdmTaxRate>({ url: `/mdm/tax-rates/${id}`, method: 'PUT', data })

export const deleteTaxRate = (id: string) =>
  request<void>({ url: `/mdm/tax-rates/${id}`, method: 'DELETE' })

export const listCurrencies = () =>
  request<MdmCurrency[] | PageResult<MdmCurrency>>({ url: '/mdm/currencies', method: 'GET' })

export const createCurrency = (data: Partial<MdmCurrency>) =>
  request<MdmCurrency>({ url: '/mdm/currencies', method: 'POST', data })

export const updateCurrency = (id: string, data: Partial<MdmCurrency>) =>
  request<MdmCurrency>({ url: `/mdm/currencies/${id}`, method: 'PUT', data })

export const deleteCurrency = (id: string) =>
  request<void>({ url: `/mdm/currencies/${id}`, method: 'DELETE' })
