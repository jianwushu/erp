import { request } from '@/kernel/http'

export interface OnlineSession {
  sessionId: string
  userId: string
  username: string
  nickname: string
  deptName: string
  ip: string
  userAgent: string
  loginAt: string
  lastActiveAt: string
}

export const listOnline = (params?: Record<string, any>) =>
  request<OnlineSession[]>({ url: '/system/online', method: 'GET', params })
export const forceLogout = (sid: string) =>
  request({ url: `/system/online/${sid}`, method: 'DELETE' })
