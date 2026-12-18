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
