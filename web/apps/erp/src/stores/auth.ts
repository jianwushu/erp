import { defineStore } from 'pinia'
import { ref } from 'vue'

export interface FieldPerms {
  purPrice: boolean
  salPrice: boolean
  invCost: boolean
}

export const useAuthStore = defineStore('auth', () => {
  const token = ref(localStorage.getItem('erp_token') || '')
  const tenantCode = ref(localStorage.getItem('erp_tenant_code') || 'demo')
  const tenantName = ref(localStorage.getItem('erp_tenant_name') || '')
  const username = ref(localStorage.getItem('erp_username') || '')
  const nickname = ref(localStorage.getItem('erp_nickname') || '')
  const isAdmin = ref(localStorage.getItem('erp_is_admin') === 'true')
  const isPlatform = ref(localStorage.getItem('erp_is_platform') === 'true')
  const profileLoaded = ref(false)
  const permissions = ref<string[]>([])
  const menus = ref<any[]>([])
  const fieldPerms = ref<FieldPerms>({ purPrice: false, salPrice: false, invCost: false })

  function setSession(payload: {
    token: string
    tenantCode?: string
    tenantName?: string
    username: string
    nickname: string
    isAdmin?: boolean
    isPlatform?: boolean
  }) {
    token.value = payload.token
    tenantCode.value = payload.tenantCode || tenantCode.value
    tenantName.value = payload.tenantName || ''
    username.value = payload.username
    nickname.value = payload.nickname
    isAdmin.value = !!payload.isAdmin
    isPlatform.value = !!payload.isPlatform
    profileLoaded.value = false

    localStorage.setItem('erp_token', token.value)
    localStorage.setItem('erp_tenant_code', tenantCode.value)
    localStorage.setItem('erp_tenant_name', tenantName.value)
    localStorage.setItem('erp_username', username.value)
    localStorage.setItem('erp_nickname', nickname.value)
    localStorage.setItem('erp_is_admin', String(isAdmin.value))
    localStorage.setItem('erp_is_platform', String(isPlatform.value))
  }

  function updateToken(newToken: string) {
    token.value = newToken
    localStorage.setItem('erp_token', newToken)
  }

  function setProfile(perms: string[], fp: FieldPerms, userMenus: any[] = []) {
    permissions.value = perms || []
    menus.value = userMenus || []
    if (fp) fieldPerms.value = fp
    profileLoaded.value = true
  }

  function hasPerm(perm?: string): boolean {
    if (!perm) return true
    if (isAdmin.value || isPlatform.value) return true
    return permissions.value.includes('*') || permissions.value.includes(perm)
  }

  function hasAnyPerm(perms: string[]): boolean {
    if (isAdmin.value || isPlatform.value) return true
    return perms.some((p) => hasPerm(p))
  }

  function logout() {
    token.value = ''
    permissions.value = []
    menus.value = []
    profileLoaded.value = false
    fieldPerms.value = { purPrice: false, salPrice: false, invCost: false }
    localStorage.removeItem('erp_token')
  }

  return {
    token,
    tenantCode,
    tenantName,
    username,
    nickname,
    isAdmin,
    isPlatform,
    profileLoaded,
    permissions,
    menus,
    fieldPerms,
    setSession,
    updateToken,
    setProfile,
    hasPerm,
    hasAnyPerm,
    logout
  }
})
