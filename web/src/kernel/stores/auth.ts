import { defineStore } from 'pinia'
import { ref } from 'vue'
import {
  clearLoginEntry,
  clearTokens,
  DEFAULT_LOGIN_ENTRY,
  getAccessToken,
  getLoginEntry,
  getLoginEntryDef,
  request,
  resolveLoginPath,
  setLoginEntry,
  setTokens,
} from '../http'
import { useAppearanceStore, type SiteAppearanceConfig } from './appearance'

export interface MenuNode {
  id: string
  parentId?: string | null
  module: string
  menuType: 'D' | 'M' | 'B'
  name: string
  i18nKey?: string
  path: string
  component: string
  perms: string
  icon: string
  sort: number
  visible: boolean
  status: number
  children?: MenuNode[]
}

export interface UserInfo {
  id: string
  deptId?: string | null
  username: string
  nickname: string
  email: string
  phone: string
  gender: string
  avatar: string
}

export interface LoginPayload {
  username: string
  password: string
  captchaId?: string
  captchaCode?: string
  extra?: Record<string, any>
}

export const useAuthStore = defineStore('auth', () => {
  const user = ref<UserInfo | null>(null)
  const isAdmin = ref(false)
  const permissions = ref<string[]>([])
  const menus = ref<MenuNode[]>([])
  const loaded = ref(false)
  /** 当前登录入口 key（由服务端 /system/auth/me 返回的 loginEntry 或登录方式决定） */
  const loginEntry = ref<string>(getLoginEntry())

  const capabilities = ref<{
    modules: string[]
    config: Record<string, any>
    i18n?: { defaultLocale: string; supportedLocales: string[] }
  }>({
    modules: [],
    config: {},
  })
  const capabilitiesLoaded = ref(false)

  async function fetchCapabilities() {
    if (capabilitiesLoaded.value) return capabilities.value
    const data = await request<{
      modules: string[]
      config: Record<string, any>
      i18n?: { defaultLocale: string; supportedLocales: string[] }
    }>({
      url: '/system/capabilities',
      method: 'GET',
    })
    capabilities.value = data || { modules: ['core'], config: {} }
    capabilitiesLoaded.value = true
    return capabilities.value
  }

  async function login(payload: LoginPayload) {
    const data = await request<{ accessToken: string; refreshToken: string }>({
      url: '/system/auth/login',
      method: 'POST',
      data: payload,
    })
    setTokens(data.accessToken, data.refreshToken)
    setLoginEntry(DEFAULT_LOGIN_ENTRY)
    loginEntry.value = DEFAULT_LOGIN_ENTRY
    loaded.value = false
    try {
      await fetchMe()
    } catch (e) {
      clearSession()
      throw e
    }
  }

  /** 通过已注册的登录入口登录（如 tenant 模块注册的 platform 入口）。 */
  async function loginByEntry(entryKey: string, payload: LoginPayload) {
    const def = getLoginEntryDef(entryKey)
    if (!def?.loginUrl) {
      throw new Error(`login entry "${entryKey}" is not registered`)
    }
    const data = await request<{ accessToken: string; refreshToken: string }>({
      url: def.loginUrl,
      method: 'POST',
      data: payload,
    })
    setTokens(data.accessToken, data.refreshToken)
    setLoginEntry(entryKey)
    loginEntry.value = entryKey
    loaded.value = false
    try {
      await fetchMe()
    } catch (e) {
      clearSession()
      throw e
    }
  }

  async function fetchMe() {
    if (!getAccessToken()) return null
    const data = await request<{
      user: UserInfo
      isAdmin: boolean
      permissions: string[]
      menus: MenuNode[]
      loginEntry?: string
      siteConfig?: SiteAppearanceConfig
    }>({
      url: '/system/auth/me',
      method: 'GET',
    })
    user.value = data.user
    isAdmin.value = !!data.isAdmin
    if (typeof data.loginEntry === 'string' && data.loginEntry) {
      setLoginEntry(data.loginEntry)
      loginEntry.value = data.loginEntry
    }
    if (data.siteConfig) {
      useAppearanceStore().applyServerSiteConfig(data.siteConfig)
    }
    permissions.value = data.permissions || []
    menus.value = data.menus || []
    loaded.value = true
    return data
  }

  function clearSession() {
    clearTokens()
    clearLoginEntry()
    loginEntry.value = DEFAULT_LOGIN_ENTRY
    user.value = null
    isAdmin.value = false
    permissions.value = []
    menus.value = []
    loaded.value = false
  }

  function getLoginPath(): string {
    return resolveLoginPath()
  }

  async function logout() {
    try {
      if (getAccessToken()) {
        await request({ url: '/system/auth/logout', method: 'POST' })
      }
    } catch {
      // 登出接口失败不阻断本地会话清理与跳转
    } finally {
      clearSession()
    }
  }

  return {
    user,
    isAdmin,
    permissions,
    menus,
    loaded,
    loginEntry,
    capabilities,
    fetchCapabilities,
    login,
    loginByEntry,
    fetchMe,
    logout,
    clearSession,
    getLoginPath,
  }
})
