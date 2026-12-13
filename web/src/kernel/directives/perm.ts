import type { App, Directive } from 'vue'
import { useAuthStore } from '../stores/auth'

export function hasPerm(code: string | string[]): boolean {
  const auth = useAuthStore()
  if (auth.isAdmin || auth.permissions.includes('*')) return true
  if (Array.isArray(code)) {
    return code.some((c) => auth.permissions.includes(c))
  }
  return auth.permissions.includes(code)
}

const permDirective: Directive<HTMLElement, string | string[]> = {
  mounted(el, binding) {
    if (binding.value && !hasPerm(binding.value)) {
      el.parentNode?.removeChild(el)
    }
  },
}

export function registerPermDirective(app: App) {
  app.directive('perm', permDirective)
}
