import { request } from '@/kernel/http'
import type { PageResult } from '@/kernel/composables/useTable'

export interface InvSummaryRow {
  warehouseId: string
  whCode?: string
  whName?: string
  itemId: string
  itemCode?: string
  itemName?: string
  spec?: string
  unitName?: string
  beginQty: string | number
  beginAmount?: string | number | null
  inQty: string | number
  inAmount?: string | number | null
  outQty: string | number
  outAmount?: string | number | null
  endQty: string | number
  endAmount?: string | number | null
  avgCost?: string | number | null
}

export const getSummary = (params: {
  year: number
  month: number
  warehouseId?: string
  itemId?: string
}) =>
  request<InvSummaryRow[] | PageResult<InvSummaryRow>>({
    url: '/inv/summary',
    method: 'GET',
    params,
  })
