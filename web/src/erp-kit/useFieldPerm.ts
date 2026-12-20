import { computed } from 'vue'
import { useAuthStore } from '@/kernel/stores/auth'

export const ERP_FIELD_PERMS = {
  PUR_PRICE: 'erp:field:pur_price',
  PUR_EST_PRICE: 'erp:field:pur_est_price',
  SAL_PRICE: 'erp:field:sal_price',
  INV_COST: 'erp:field:inv_cost',
  MARGIN: 'erp:field:margin',
  PARTNER_CONTACT: 'erp:field:partner_contact',
} as const

export type ErpFieldPermCode = (typeof ERP_FIELD_PERMS)[keyof typeof ERP_FIELD_PERMS]
export type ErpFieldPermRequirement = string | readonly string[]

/**
 * ERP L5 字段级权限 Composable。
 * 读取当前登录用户的权限集合（超级管理员默认拥有全部字段权限），
 * 用于前端列表列、表单项、任务预览面板自动隐藏无权字段。
 */
export function useFieldPerm() {
  const auth = useAuthStore()

  const hasFieldPerm = (perm?: ErpFieldPermRequirement): boolean => {
    if (!perm) return true
    if (typeof perm === 'string') {
      if (auth.isAdmin) return true
      return auth.permissions.includes(perm) || auth.permissions.includes('*')
    }
    if (perm.length === 0) return true
    if (auth.isAdmin) return true
    return perm.some((p) => !p || auth.permissions.includes(p) || auth.permissions.includes('*'))
  }

  const canViewPurPrice = computed(() => hasFieldPerm(ERP_FIELD_PERMS.PUR_PRICE))
  const canViewPurEstPrice = computed(() => hasFieldPerm(ERP_FIELD_PERMS.PUR_EST_PRICE))
  const canViewSalPrice = computed(() => hasFieldPerm(ERP_FIELD_PERMS.SAL_PRICE))
  const canViewInvCost = computed(() => hasFieldPerm(ERP_FIELD_PERMS.INV_COST))
  const canViewMargin = computed(() => hasFieldPerm(ERP_FIELD_PERMS.MARGIN))
  const canViewPartnerContact = computed(() => hasFieldPerm(ERP_FIELD_PERMS.PARTNER_CONTACT))

  const maskValue = (val: string | number | null | undefined, perm?: ErpFieldPermRequirement, fallback = '***'): string => {
    if (!hasFieldPerm(perm)) return fallback
    if (val === null || val === undefined || val === '') return '-'
    return String(val)
  }

  return {
    hasFieldPerm,
    canViewPurPrice,
    canViewPurEstPrice,
    canViewSalPrice,
    canViewInvCost,
    canViewMargin,
    canViewPartnerContact,
    maskValue,
  }
}
