import { request } from '@/kernel/http'
import type { PageResult } from '@/kernel/composables/useTable'

export interface FinAP {
  id: string
  billNo: string
  billDate: string
  supplierId: string
  supplierCode?: string
  supplierName?: string
  sourceBillType: string
  sourceBillNo: string
  isRed: boolean
  currencyCode: string
  amount: string
  taxAmount: string
  amountWithTax: string
  settledAmount: string
  balanceAmount: string
  dueDate?: string | null
  docStatus: string
  voucherId?: string | null
  remark?: string
}

export interface FinAR {
  id: string
  billNo: string
  billDate: string
  customerId: string
  customerCode?: string
  customerName?: string
  sourceBillType: string
  sourceBillNo: string
  isRed: boolean
  currencyCode: string
  amount: string
  taxAmount: string
  amountWithTax: string
  costAmount: string
  settledAmount: string
  balanceAmount: string
  dueDate?: string | null
  docStatus: string
  voucherId?: string | null
  remark?: string
}

export interface FinPayment {
  id: string
  billNo: string
  billDate: string
  supplierId: string
  supplierCode?: string
  supplierName?: string
  payType: string
  bankAccount: string
  payMethod: string
  currencyCode: string
  amount: string
  settledAmount: string
  unsettledAmount: string
  docStatus: string
  voucherId?: string | null
  remark?: string
}

export interface FinCollection {
  id: string
  billNo: string
  billDate: string
  customerId: string
  customerCode?: string
  customerName?: string
  collectType: string
  bankAccount: string
  payMethod: string
  currencyCode: string
  amount: string
  settledAmount: string
  unsettledAmount: string
  docStatus: string
  voucherId?: string | null
  remark?: string
}

export interface FinSettle {
  id: string
  direction: 'ap' | 'ar' | string
  targetBillId: string
  targetBillNo: string
  fundBillId: string
  fundBillNo: string
  partnerId: string
  settleDate: string
  settleAmount: string
  isReversed: boolean
  remark?: string
}

export interface StatementLine {
  date: string
  billType: string
  billNo: string
  sourceBillNo: string
  summary: string
  increaseAmount: string
  decreaseAmount: string
  runningBalance: string
}

export interface StatementResp {
  partnerType: string
  partnerId: string
  partnerCode: string
  partnerName: string
  from: string
  to: string
  openingBalance: string
  periodIncrease: string
  periodDecrease: string
  closingBalance: string
  lines: StatementLine[]
}

export interface VoucherTplEntry {
  direction: 'debit' | 'credit' | string
  accountCode: string
  accountName: string
  amountExpr: string
  summary?: string
  auxPartner?: boolean
}

export interface FinVoucherTpl {
  id?: string
  code: string
  name: string
  sourceBillType: string
  voucherWord: string
  summaryTpl: string
  entriesJson: string
  enabled: boolean
  remark?: string
}

export interface FinVoucherItem {
  id?: string
  lineNo: number
  summary: string
  accountCode: string
  accountName: string
  direction: 'debit' | 'credit' | string
  debitAmount: string | number
  creditAmount: string | number
  auxPartnerType?: string
  auxPartnerName?: string
  sourceBillNo?: string
}

export interface FinVoucher {
  id: string
  billNo: string
  voucherWord: string
  voucherDate: string
  periodMonth: string
  sourceBillType: string
  sourceBillNo: string
  summary: string
  totalDebit: string
  totalCredit: string
  docStatus: string
  externalVoucherNo?: string
  remark?: string
  items?: FinVoucherItem[]
}

// --- AP / AR ---
export const listAPs = (params?: Record<string, any>) =>
  request<PageResult<FinAP>>({ url: '/fin/aps', method: 'GET', params })
export const createAP = (data: Record<string, any>) =>
  request<FinAP>({ url: '/fin/aps', method: 'POST', data })
export const auditAP = (id: string) =>
  request<FinAP>({ url: `/fin/aps/${id}/audit`, method: 'POST' })

export const listARs = (params?: Record<string, any>) =>
  request<PageResult<FinAR>>({ url: '/fin/ars', method: 'GET', params })
export const createAR = (data: Record<string, any>) =>
  request<FinAR>({ url: '/fin/ars', method: 'POST', data })
export const auditAR = (id: string) =>
  request<FinAR>({ url: `/fin/ars/${id}/audit`, method: 'POST' })

// --- Payment / Collection ---
export const listPayments = (params?: Record<string, any>) =>
  request<PageResult<FinPayment>>({ url: '/fin/payments', method: 'GET', params })
export const createPayment = (data: Record<string, any>) =>
  request<FinPayment>({ url: '/fin/payments', method: 'POST', data })
export const auditPayment = (id: string) =>
  request<FinPayment>({ url: `/fin/payments/${id}/audit`, method: 'POST' })
export const unauditPayment = (id: string) =>
  request<FinPayment>({ url: `/fin/payments/${id}/unaudit`, method: 'POST' })
export const deletePayment = (id: string) =>
  request<void>({ url: `/fin/payments/${id}`, method: 'DELETE' })

export const listCollections = (params?: Record<string, any>) =>
  request<PageResult<FinCollection>>({ url: '/fin/collections', method: 'GET', params })
export const createCollection = (data: Record<string, any>) =>
  request<FinCollection>({ url: '/fin/collections', method: 'POST', data })
export const auditCollection = (id: string) =>
  request<FinCollection>({ url: `/fin/collections/${id}/audit`, method: 'POST' })
export const unauditCollection = (id: string) =>
  request<FinCollection>({ url: `/fin/collections/${id}/unaudit`, method: 'POST' })
export const deleteCollection = (id: string) =>
  request<void>({ url: `/fin/collections/${id}`, method: 'DELETE' })

// --- Settle & Statement ---
export const listSettles = (params?: Record<string, any>) =>
  request<PageResult<FinSettle>>({ url: '/fin/settles', method: 'GET', params })
export const executeSettle = (data: {
  direction: 'ap' | 'ar'
  fundBillId: string
  autoFifo?: boolean
  items?: { targetBillId: string; amount: string | number }[]
  remark?: string
}) => request<FinSettle[]>({ url: '/fin/settles', method: 'POST', data })
export const reverseSettle = (id: string) =>
  request<void>({ url: `/fin/settles/${id}/reverse`, method: 'POST' })

export const getPartnerStatement = (params: {
  partnerType: 'supplier' | 'customer'
  partnerId: string
  from?: string
  to?: string
}) => request<StatementResp>({ url: '/fin/statements', method: 'GET', params })

// --- Voucher Tpl & Voucher ---
export const listVoucherTpls = () =>
  request<FinVoucherTpl[]>({ url: '/fin/voucher-tpls', method: 'GET' })
export const createVoucherTpl = (data: Record<string, any>) =>
  request<FinVoucherTpl>({ url: '/fin/voucher-tpls', method: 'POST', data })
export const updateVoucherTpl = (id: string, data: Record<string, any>) =>
  request<FinVoucherTpl>({ url: `/fin/voucher-tpls/${id}`, method: 'PUT', data })

export const listVouchers = (params?: Record<string, any>) =>
  request<PageResult<FinVoucher>>({ url: '/fin/vouchers', method: 'GET', params })
export const getVoucher = (id: string) =>
  request<FinVoucher>({ url: `/fin/vouchers/${id}`, method: 'GET' })
export const createVoucher = (data: Record<string, any>) =>
  request<FinVoucher>({ url: '/fin/vouchers', method: 'POST', data })
export const generateVoucher = (data: { sourceBillType: string; sourceBillId: string }) =>
  request<FinVoucher>({ url: '/fin/vouchers/generate', method: 'POST', data })
export const auditVoucher = (id: string) =>
  request<FinVoucher>({ url: `/fin/vouchers/${id}/audit`, method: 'POST' })
export const unauditVoucher = (id: string) =>
  request<FinVoucher>({ url: `/fin/vouchers/${id}/unaudit`, method: 'POST' })
export const deleteVoucher = (id: string) =>
  request<void>({ url: `/fin/vouchers/${id}`, method: 'DELETE' })
