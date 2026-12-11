import axios, { type AxiosInstance, type AxiosRequestConfig } from 'axios'
import { ElMessage } from 'element-plus'

export interface ApiResponse<T = any> {
  code: number
  msg: string
  data: T
  detail?: any
}

export interface HttpClientOptions {
  baseURL: string
  getToken: () => string
  onTokenRefresh?: (newToken: string) => void
  onUnauthorized?: () => void
}

export function createHttpClient(opts: HttpClientOptions): AxiosInstance {
  const client = axios.create({
    baseURL: opts.baseURL,
    timeout: 30000
  })

  client.interceptors.request.use((config) => {
    const token = opts.getToken()
    if (token) {
      config.headers.Authorization = `Bearer ${token}`
    }
    return config
  })

  client.interceptors.response.use(
    (resp) => {
      // 无感续期：后端通过 X-New-Token 下发新 JWT
      const newToken = resp.headers['x-new-token']
      if (newToken && opts.onTokenRefresh) {
        opts.onTokenRefresh(String(newToken))
      }
      const body = resp.data as ApiResponse
      if (body && typeof body.code === 'number' && body.code !== 0) {
        const err: any = new Error(body.msg || '操作失败')
        err.code = body.code
        err.detail = body.detail
        ElMessage.error(body.msg || '操作失败')
        return Promise.reject(err)
      }
      return body?.data as any
    },
    (error) => {
      const status = error?.response?.status
      const body = error?.response?.data as ApiResponse | undefined
      if (status === 401) {
        opts.onUnauthorized?.()
        ElMessage.warning(body?.msg || '登录已过期，请重新登录')
      } else {
        ElMessage.error(body?.msg || error?.message || '网络请求异常')
      }
      const err: any = new Error(body?.msg || error?.message || '请求失败')
      err.detail = body?.detail
      return Promise.reject(err)
    }
  )

  return client
}

export type RequestFn = <T = any>(config: AxiosRequestConfig) => Promise<T>
