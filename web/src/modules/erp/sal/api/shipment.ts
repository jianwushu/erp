import { request } from '@/kernel/http'
import type { PageResult } from './common'

export interface SalShipment {
  id: string
  shipmentNo: string
  customerId: string
  customerName?: string
  outboundIds: string[]
  outboundNos: string
  carrier: string
  trackingNo: string
  shipStatus: string
  status?: string
  statusLabel?: string
  statusTag?: string
  shippedAt?: string | null
  deliveredAt?: string | null
  receiverName: string
  receiverPhone?: string
  shippingAddress: string
  freightAmount: string
  receiptNote: string
  remark: string
}

export const listShipments = (params?: Record<string, any>) =>
  request<PageResult<SalShipment>>({ url: '/sal/shipments', method: 'GET', params })

export const getShipment = (id: string) =>
  request<SalShipment>({ url: `/sal/shipments/${id}`, method: 'GET' })

export const createShipment = (data: Record<string, any>) =>
  request<SalShipment>({ url: '/sal/shipments', method: 'POST', data })

export const updateShipment = (id: string, data: Record<string, any>) =>
  request<SalShipment>({ url: `/sal/shipments/${id}`, method: 'PUT', data })

export const deleteShipment = (id: string) =>
  request<void>({ url: `/sal/shipments/${id}`, method: 'DELETE' })

export const dispatchShipment = (id: string) =>
  request<SalShipment>({ url: `/sal/shipments/${id}/dispatch`, method: 'POST' })

export const deliverShipment = (id: string, receiptNote = '') =>
  request<SalShipment>({ url: `/sal/shipments/${id}/deliver`, method: 'POST', data: { receiptNote } })
