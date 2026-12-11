import type { Directive } from 'vue'

/**
 * 通用按钮权限指令：v-permission="'scm:po:approve'"
 */
export function createPermissionDirective(hasPerm: (perm: string) => boolean): Directive<HTMLElement, string | string[]> {
  return {
    mounted(el, binding) {
      const val = binding.value
      if (!val) return
      const list = Array.isArray(val) ? val : [val]
      const allowed = list.some((p) => hasPerm(p))
      if (!allowed) {
        el.parentNode?.removeChild(el)
      }
    }
  }
}
