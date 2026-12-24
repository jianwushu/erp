import axios, { type AxiosRequestConfig, type InternalAxiosRequestConfig } from 'axios'
import { ElMessage } from 'element-plus'
import { currentLocale, i18n } from '../i18n'
import { appPath, stripAppBase } from '@/utils/base'

export interface ApiResponse<T = any> {
  code: number
  msg: string
  data: T
  traceId?: string
}

const ACCESS_KEY = 'ba_access_token'
const REFRESH_KEY = 'ba_refresh_token'
const LOGIN_ENTRY_KEY = 'ba_login_entry'

export type LoginEntry = 'tenant' | 'platform'
export const PLATFORM_LOGIN_PATH = '/platform/auth/login'

export function getLoginEntry(): LoginEntry {
  return localStorage.getItem(LOGIN_ENTRY_KEY) === 'platform' ? 'platform' : 'tenant'
}

export function setLoginEntry(entry: LoginEntry) {
  localStorage.setItem(LOGIN_ENTRY_KEY, entry)
}

export function clearLoginEntry() {
  localStorage.removeItem(LOGIN_ENTRY_KEY)
}

export function resolveLoginPath(): string {
  return getLoginEntry() === 'platform' ? PLATFORM_LOGIN_PATH : '/login'
}

export function getAccessToken(): string {
  return localStorage.getItem(ACCESS_KEY) || ''
}

export function getRefreshToken(): string {
  return localStorage.getItem(REFRESH_KEY) || ''
}

export function setTokens(accessToken: string, refreshToken: string) {
  localStorage.setItem(ACCESS_KEY, accessToken)
  localStorage.setItem(REFRESH_KEY, refreshToken)
}

export function clearTokens() {
  localStorage.removeItem(ACCESS_KEY)
  localStorage.removeItem(REFRESH_KEY)
}

export const http = axios.create({
  baseURL: appPath('/api/v1'),
  timeout: 20000,
})

http.interceptors.request.use((config: InternalAxiosRequestConfig) => {
  const token = getAccessToken()
  if (token) {
    config.headers.Authorization = `Bearer ${token}`
  }
  config.headers['Accept-Language'] = currentLocale.value
  return config
})

// 401 并发排队，确保同一时刻只发起一次 Refresh Token 轮换
let refreshing: Promise<string | null> | null = null
let redirectingToLogin = false

function isAuthBypassUrl(url?: string): boolean {
  const u = String(url || '')
  return (
    u.includes('/system/auth/login') ||
    u.includes('/tenant/platform/auth/login') ||
    u.includes('/system/auth/refresh') ||
    u.includes('/system/auth/captcha')
  )
}

async function doRefresh(): Promise<string | null> {
  const rt = getRefreshToken()
  if (!rt) {
    clearTokens()
    return null
  }
  try {
    const res = await axios.post<ApiResponse<{ accessToken: string; refreshToken: string }>>(
      appPath('/api/v1/system/auth/refresh'),
      { refreshToken: rt },
      { headers: { 'Accept-Language': currentLocale.value } },
    )
    if (res.data?.code === 0 && res.data.data?.accessToken) {
      setTokens(res.data.data.accessToken, res.data.data.refreshToken || rt)
      return res.data.data.accessToken
    }
  } catch (e: any) {
    // 网络异常或服务端 5xx 属于瞬时故障，保留本地令牌并向上抛出，避免误登出。
    if (!e?.response || e.response.status >= 500) {
      throw e
    }
  }
  clearTokens()
  return null
}

http.interceptors.response.use(
  (resp) => {
    const body = resp.data as ApiResponse
    if (body && typeof body.code === 'number') {
      if (body.code === 0) {
        return body.data
      }
      const fallbackMsg = String(i18n.global.t('common.requestFailed'))
      ElMessage.error(body.msg || fallbackMsg)
      return Promise.reject(new Error(body.msg || fallbackMsg))
    }
    return resp.data
  },
  async (error) => {
    const original = error.config as (AxiosRequestConfig & { _retry?: boolean }) | undefined
    const status = error.response?.status

    if (status === 401 && original && !original._retry && !isAuthBypassUrl(original.url)) {
      original._retry = true
      if (!refreshing) {
        refreshing = doRefresh().finally(() => {
          refreshing = null
        })
      }
      const newToken = await refreshing
      if (newToken) {
        original.headers = { ...original.headers, Authorization: `Bearer ${newToken}` }
        return http(original)
      }
      clearTokens()
      const loginPath = appPath(resolveLoginPath())
      if (window.location.pathname !== loginPath && !redirectingToLogin) {
        redirectingToLogin = true
        const redirect = encodeURIComponent(stripAppBase(window.location.pathname) + window.location.search)
        window.location.href = `${loginPath}?redirect=${redirect}`
      }
      return Promise.reject(error)
    }

    const msg = error.response?.data?.msg || error.message || String(i18n.global.t('common.networkError'))
    ElMessage.error(msg)
    return Promise.reject(new Error(msg))
  },
)

export function request<T = any>(config: AxiosRequestConfig): Promise<T> {
  return http(config) as Promise<T>
}
