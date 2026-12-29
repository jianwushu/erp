import { request } from '@/kernel/http'
import type { PageResult } from '@/kernel/composables/useTable'

export interface PurShipment {
  id: string
  shipmentNo: string
  supplierId: string
  supplierName?: string
  warehouseId?: string | null
  orderIds: string[]
  orderNos: string
  receiptIds: string[]
  receiptNos: string
  carrier: string
  trackingNo: string
  shipStatus: 'pending' | 'shipped' | 'delivered' | 'cancelled' | string
  status?: string
  statusLabel?: string
  statusTag?: string
  shippedAt?: string | null
  expectedArrivalAt?: string | null
  deliveredAt?: string | null
  senderName: string
  senderPhone?: string | null
  shippingAddress: string
  freightAmount?: string | number | null
  freightPayer: 'supplier' | 'buyer' | string
  receiptNote: string
  remark: string
  createdAt?: string
}

export const listShipments = (params?: {
  keyword?: string
  supplierId?: string
  orderId?: string
  shipStatus?: string
  status?: string
  page?: number
  pageSize?: number
}) => request<PageResult<PurShipment>>({ url: '/pur/shipments', method: 'GET', params })

export const getShipment = (id: string) =>
  request<PurShipment>({ url: `/pur/shipments/${id}`, method: 'GET' })

export const createShipment = (data: Record<string, any>) =>
  request<PurShipment>({ url: '/pur/shipments', method: 'POST', data })

export const updateShipment = (id: string, data: Record<string, any>) =>
  request<PurShipment>({ url: `/pur/shipments/${id}`, method: 'PUT', data })

export const deleteShipment = (id: string) =>
  request<void>({ url: `/pur/shipments/${id}`, method: 'DELETE' })

export const dispatchShipment = (
  id: string,
  data?: { carrier?: string; trackingNo?: string; expectedArrivalAt?: string | null },
) => request<PurShipment>({ url: `/pur/shipments/${id}/dispatch`, method: 'POST', data: data || {} })

export const deliverShipment = (id: string, receiptNote = '') =>
  request<PurShipment>({ url: `/pur/shipments/${id}/deliver`, method: 'POST', data: { receiptNote } })
