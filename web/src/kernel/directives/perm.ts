import type { App, Directive } from 'vue'
import { useAuthStore } from '../stores/auth'

export function hasPerm(code: string | string[]): boolean {
  const auth = useAuthStore()
  // 后端在租户套餐受限时不会下发 "*"，此时即便 isAdmin 也需按显式权限码判定
  if (auth.permissions.includes('*')) return true
  if (Array.isArray(code)) {
    return code.some((c) => auth.permissions.includes(c))
  }
  return auth.permissions.includes(code)
}

function applyPerm(el: HTMLElement, binding: { value?: string | string[] }) {
  if (!binding.value) return
  const allowed = hasPerm(binding.value)
  if (el.dataset.baPermDisplay === undefined) {
    el.dataset.baPermDisplay = el.style.display
  }
  el.style.display = allowed ? el.dataset.baPermDisplay : 'none'
}

const permDirective: Directive<HTMLElement, string | string[]> = {
  mounted(el, binding) {
    applyPerm(el, binding)
  },
  updated(el, binding) {
    applyPerm(el, binding)
  },
}

export function registerPermDirective(app: App) {
  app.directive('perm', permDirective)
}
