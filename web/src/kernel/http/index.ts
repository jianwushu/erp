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
const AUTH_NOTICE_KEY = 'ba_auth_notice'

export const DEFAULT_LOGIN_ENTRY = 'default'
export const DEFAULT_LOGIN_PATH = '/login'

/** 登录入口定义：由各模块（如 tenant 多租户平台入口）注册，内核不感知具体入口。 */
export interface LoginEntryDef {
  /** 登录页路由路径 */
  path: string
  /** 登录接口地址（相对 /api/v1），供 auth.loginByEntry 使用 */
  loginUrl?: string
  /** 视为登录类请求、401 时不触发刷新的 URL 片段 */
  bypassUrls?: string[]
}

const loginEntryRegistry = new Map<string, LoginEntryDef>()

/** 注册一个登录入口（模块 setup 阶段调用；未注册任何入口时仅默认 /login）。 */
export function registerLoginEntry(key: string, def: LoginEntryDef) {
  loginEntryRegistry.set(key, def)
}

export function getLoginEntry(): string {
  return localStorage.getItem(LOGIN_ENTRY_KEY) || DEFAULT_LOGIN_ENTRY
}

export function setLoginEntry(entry: string) {
  localStorage.setItem(LOGIN_ENTRY_KEY, entry)
}

export function clearLoginEntry() {
  localStorage.removeItem(LOGIN_ENTRY_KEY)
}

export function getLoginEntryDef(key = getLoginEntry()): LoginEntryDef | undefined {
  return loginEntryRegistry.get(key)
}

export function resolveLoginPath(): string {
  return getLoginEntryDef()?.path || DEFAULT_LOGIN_PATH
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

/** 记录强制跳回登录页的原因提示（供登录页一次性展示，如租户已过期/停用）。 */
export function setAuthNotice(msg: string) {
  const text = msg.trim()
  if (text) sessionStorage.setItem(AUTH_NOTICE_KEY, text)
}

/** 读取并清空登录页原因提示。 */
export function consumeAuthNotice(): string {
  const text = sessionStorage.getItem(AUTH_NOTICE_KEY) || ''
  if (text) sessionStorage.removeItem(AUTH_NOTICE_KEY)
  return text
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
  if (u.includes('/system/auth/login') || u.includes('/system/auth/refresh') || u.includes('/system/auth/captcha')) {
    return true
  }
  for (const def of loginEntryRegistry.values()) {
    if (def.loginUrl && u.includes(def.loginUrl)) return true
    if (def.bypassUrls?.some((s) => !!s && u.includes(s))) return true
  }
  return false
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
      const reasonMsg = String(error.response?.data?.msg || '').trim()
      if (reasonMsg) setAuthNotice(reasonMsg)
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
