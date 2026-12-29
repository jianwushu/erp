import { request } from '@/kernel/http'

export type BillAttachmentCategory =
  | 'contract'
  | 'invoice'
  | 'delivery_note'
  | 'payment_voucher'
  | 'quality_cert'
  | 'other'

export type BillVoucherStatus = 'pending_file' | 'archived' | 'voided'
export type BillVoucherCodeMode = 'auto' | 'manual' | 'none'

export interface BillVoucherRef {
  id: string
  billType: string
  billTypeName: string
  billId: string
  billNo: string
  billStatus?: string
  billLocked: boolean
  createdAt: string
}

export interface BillVoucher {
  id: string
  category: BillAttachmentCategory | string
  docNo: string
  codeMode: BillVoucherCodeMode | string
  status: BillVoucherStatus | string
  docDate?: string
  amount?: string | number | null
  fileId?: string | null
  fileName: string
  mimeType: string
  sizeBytes: number
  hasThumb: boolean
  remark: string
  uploadedBy?: string
  uploadedByName: string
  createdAt: string
  updatedAt: string
  refs: BillVoucherRef[]
  locked: boolean
  lockedReason?: string
  canEdit: boolean
  canUploadFile: boolean
  canVoid: boolean
  canDelete: boolean
}

export interface VoucherByBillResp {
  list: BillVoucher[]
  total: number
  contractCount: number
  pendingContractCount: number
  invoiceCount: number
  invoiceAmountTotal?: string | number | null
  billLocked: boolean
  billLockedReason?: string
  canOverride: boolean
}

export interface ListVouchersResp {
  list: BillVoucher[]
  total: number
  pendingTotalCount: number
  pendingContractCount: number
  canOverride: boolean
}

export const listVouchers = (params?: {
  category?: string
  status?: string
  billType?: string
  keyword?: string
  dateFrom?: string
  dateTo?: string
  page?: number
  pageSize?: number
}) => request<ListVouchersResp>({ url: '/bill/vouchers', method: 'GET', params })

export const listVouchersByBill = (params: {
  billType: string
  billId: string
  category?: string
}) => request<VoucherByBillResp>({ url: '/bill/vouchers/by-bill', method: 'GET', params })

export const countVouchers = (billType: string, billIds: string[]) =>
  request<Record<string, number>>({
    url: '/bill/vouchers/counts',
    method: 'GET',
    params: { billType, billIds: billIds.join(',') },
  })

export const quickGenerateContract = (data: {
  billType: string
  billId: string
  billNo?: string
  remark?: string
}) => request<BillVoucher>({ url: '/bill/vouchers/quick-contract', method: 'POST', data })

export const createVoucher = (payload: {
  file?: File | null
  billType?: string
  billId?: string
  billNo?: string
  category: string
  codeMode?: BillVoucherCodeMode
  docNo?: string
  docDate?: string
  amount?: string | number
  remark?: string
}) => {
  const form = new FormData()
  if (payload.file) form.append('file', payload.file)
  if (payload.billType) form.append('billType', payload.billType)
  if (payload.billId) form.append('billId', payload.billId)
  if (payload.billNo) form.append('billNo', payload.billNo)
  form.append('category', payload.category || 'other')
  if (payload.codeMode) form.append('codeMode', payload.codeMode)
  if (payload.docNo) form.append('docNo', payload.docNo)
  if (payload.docDate) form.append('docDate', payload.docDate)
  if (payload.amount !== undefined && payload.amount !== '' && payload.amount !== null) {
    form.append('amount', String(payload.amount))
  }
  if (payload.remark) form.append('remark', payload.remark)
  return request<BillVoucher>({ url: '/bill/vouchers', method: 'POST', data: form })
}

export const uploadVoucherFile = (id: string, file: File) => {
  const form = new FormData()
  form.append('file', file)
  return request<BillVoucher>({ url: `/bill/vouchers/${id}/file`, method: 'POST', data: form })
}

export const updateVoucher = (
  id: string,
  data: {
    category: string
    docNo?: string
    docDate?: string | null
    amount?: string | number | null
    remark?: string
  },
) => request<BillVoucher>({ url: `/bill/vouchers/${id}`, method: 'PUT', data })

export const addVoucherRef = (
  id: string,
  data: { billType: string; billId: string; billNo?: string },
) => request<BillVoucher>({ url: `/bill/vouchers/${id}/refs`, method: 'POST', data })

export const removeVoucherRef = (id: string, refId: string) =>
  request({ url: `/bill/vouchers/${id}/refs/${refId}`, method: 'DELETE' })

export const voidVoucher = (id: string, remark = '') =>
  request<BillVoucher>({ url: `/bill/vouchers/${id}/void`, method: 'POST', data: { remark } })

export const deleteVoucher = (id: string) =>
  request({ url: `/bill/vouchers/${id}`, method: 'DELETE' })

export const batchDeleteVouchers = (ids: string[]) =>
  request<{ deletedCount: number }>({
    url: '/bill/vouchers/batch-delete',
    method: 'POST',
    data: { ids },
  })
