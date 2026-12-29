import { request } from '@/kernel/http'
import type { PageResult } from '@/kernel/composables/useTable'

export interface LedgerView {
  id: string
  ledgerNo: string
  warehouseId: string
  whName?: string
  locationId?: string
  locCode?: string
  locName?: string
  itemId: string
  itemCode?: string
  itemName?: string
  batchId?: string
  batchNo?: string
  stockStatus: string
  billType: string
  billId: string
  billNo: string
  billLineId: string
  postSeq: number
  direction: string
  qty: string | number
  beforeQty: string | number
  afterQty: string | number
  unitCost?: string | number | null
  amount?: string | number | null
  taxRate?: string | number | null
  unitCostWithTax?: string | number | null
  taxAmount?: string | number | null
  amountWithTax?: string | number | null
  costMethod?: string
  reversalOf?: string | null
  remark?: string
  postedAt: string
  postedBy?: string | null
  postedByName?: string
}

export const listLedgers = (params?: {
  warehouseId?: string
  locationId?: string
  itemId?: string
  batchId?: string
  billType?: string
  billNo?: string
  direction?: string
  dateFrom?: string
  dateTo?: string
  page?: number
  pageSize?: number
}) => request<PageResult<LedgerView>>({ url: '/inv/ledgers', method: 'GET', params })
