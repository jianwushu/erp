import { request } from '@/kernel/http'

export interface TraceNode {
  key: string
  billType: string
  billTypeName: string
  billId: string
  billNo: string
  docStatus: string
  execStatus?: string
  closed?: boolean
  status?: string
  statusLabel?: string
  statusTag?: string
  billDate: string
  amountWithTax: string
  totalQty?: string
  completedQty?: string
  remark?: string
  extra?: Record<string, string>
  isCenter: boolean
}

export interface TraceEdge {
  from: string
  to: string
  qty: string
  ruleCode: string
  countQty?: boolean
  lineCount?: number
  tgtStatus?: string
}

export interface TraceGraph {
  nodes: TraceNode[]
  edges: TraceEdge[]
}

export interface TraceDetailField {
  label: string
  value: string
}

export interface TraceDetailLine {
  lineNo: number
  itemCode?: string
  itemName: string
  spec?: string
  unitName?: string
  qty?: string
  amount?: string
}

export interface TraceDetail {
  billType: string
  billTypeName: string
  billId: string
  billNo: string
  statusLabel?: string
  statusTag?: string
  billDate?: string
  amountWithTax?: string
  amountMasked?: boolean
  totalQty?: string
  fields?: TraceDetailField[]
  lines?: TraceDetailLine[]
  lineCount: number
  remark?: string
}

export const traceBill = (billType: string, billId: string, maxHops = 10) =>
  request<TraceGraph>({ url: '/bill/trace', method: 'GET', params: { billType, billId, maxHops } })

export const getTraceNodeDetail = (billType: string, billId: string, maxLines = 5) =>
  request<TraceDetail>({
    url: '/bill/trace/detail',
    method: 'GET',
    params: { billType, billId, maxLines },
  })
