import { defineStore } from 'pinia'
import { computed, ref } from 'vue'
import {
  clearLoginEntry,
  clearTokens,
  getAccessToken,
  getLoginEntry,
  PLATFORM_LOGIN_PATH,
  request,
  setLoginEntry,
  setTokens,
} from '../http'

export interface TenantInfo {
  id: string
  code: string
  name: string
  isPlatform: boolean
}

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

export const useAuthStore = defineStore('auth', () => {
  const user = ref<UserInfo | null>(null)
  const isAdmin = ref(false)
  const tenant = ref<TenantInfo | null>(null)
  const isPlatform = computed(() => !!tenant.value?.isPlatform)
  const permissions = ref<string[]>([])
  const menus = ref<MenuNode[]>([])
  const loaded = ref(false)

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

  async function login(payload: {
    username: string
    password: string
    captchaId?: string
    captchaCode?: string
    extra?: Record<string, any>
  }) {
    const data = await request<{ accessToken: string; refreshToken: string }>({
      url: '/system/auth/login',
      method: 'POST',
      data: payload,
    })
    setTokens(data.accessToken, data.refreshToken)
    setLoginEntry('tenant')
    loaded.value = false
    try {
      await fetchMe()
    } catch (e) {
      clearSession()
      throw e
    }
  }

  async function platformLogin(payload: {
    username: string
    password: string
    captchaId?: string
    captchaCode?: string
  }) {
    const data = await request<{ accessToken: string; refreshToken: string }>({
      url: '/tenant/platform/auth/login',
      method: 'POST',
      data: payload,
    })
    setTokens(data.accessToken, data.refreshToken)
    setLoginEntry('platform')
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
      tenant?: TenantInfo
    }>({
      url: '/system/auth/me',
      method: 'GET',
    })
    user.value = data.user
    isAdmin.value = !!data.isAdmin
    tenant.value = data.tenant || null
    if (data.tenant) {
      setLoginEntry(data.tenant.isPlatform ? 'platform' : 'tenant')
    }
    permissions.value = data.permissions || []
    menus.value = data.menus || []
    loaded.value = true
    return data
  }

  function clearSession() {
    clearTokens()
    clearLoginEntry()
    user.value = null
    isAdmin.value = false
    tenant.value = null
    permissions.value = []
    menus.value = []
    loaded.value = false
  }

  function getLoginPath(): string {
    return isPlatform.value || getLoginEntry() === 'platform' ? PLATFORM_LOGIN_PATH : '/login'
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
    tenant,
    isPlatform,
    permissions,
    menus,
    loaded,
    capabilities,
    fetchCapabilities,
    login,
    platformLogin,
    fetchMe,
    logout,
    clearSession,
    getLoginPath,
  }
})
