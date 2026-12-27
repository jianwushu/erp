import { nextTick, onBeforeUnmount, onMounted, ref } from 'vue'
import { useAuthStore } from '@/kernel/stores/auth'

export interface TourStepConfig {
  /** CSS 选择器、DOM 元素或返回元素的函数；省略则居中展示说明卡片 */
  target?: string | HTMLElement | null | (() => HTMLElement | null)
  title: string
  description: string
  placement?: 'top' | 'bottom' | 'left' | 'right' | 'top-start' | 'top-end' | 'bottom-start' | 'bottom-end'
}

export interface ResolvedTourStep {
  target?: HTMLElement
  title: string
  description: string
  placement?: TourStepConfig['placement']
}

export interface UsePageTourOptions {
  /** 引导唯一标识，如 erp.dashboard / erp.doc.form */
  key: string
  /** 引导版本号，内容大改后递增可重新向老用户触发 */
  version?: number
  /** 首次访问是否自动弹出（默认 false，仅通过按钮手动重看） */
  autoStart?: boolean
  /** 自动弹出延迟（ms），等待异步数据与 DOM 渲染完成 */
  delay?: number
  /** 延迟获取步骤定义（支持依赖 i18n / 响应式状态） */
  steps: () => TourStepConfig[]
}

const STORAGE_PREFIX = 'ba:tour:'

function resolveTarget(target: TourStepConfig['target']): HTMLElement | null {
  if (!target) return null
  if (typeof target === 'string') {
    return document.querySelector<HTMLElement>(target)
  }
  if (typeof target === 'function') {
    return target()
  }
  return target
}

function isVisibleElement(el: HTMLElement | null): el is HTMLElement {
  if (!el || !el.isConnected) return false
  const rect = el.getBoundingClientRect()
  return rect.width > 0 && rect.height > 0
}

export function usePageTour(options: UsePageTourOptions) {
  const auth = useAuthStore()
  const open = ref(false)
  const resolvedSteps = ref<ResolvedTourStep[]>([])
  let timer: number | null = null

  const version = options.version ?? 1

  function storageKey(): string {
    const uid = auth.user?.id || 'anon'
    return `${STORAGE_PREFIX}${uid}:${options.key}:v${version}`
  }

  function hasSeen(): boolean {
    try {
      return localStorage.getItem(storageKey()) === '1'
    } catch {
      return false
    }
  }

  function markDone() {
    try {
      localStorage.setItem(storageKey(), '1')
    } catch {
      // 忽略无痕模式等存储异常
    }
  }

  function collectSteps(): ResolvedTourStep[] {
    const raw = options.steps() || []
    const out: ResolvedTourStep[] = []
    for (const s of raw) {
      if (s.target === undefined) {
        out.push({
          title: s.title,
          description: s.description,
          placement: s.placement,
        })
        continue
      }
      const el = resolveTarget(s.target)
      if (isVisibleElement(el)) {
        out.push({
          target: el,
          title: s.title,
          description: s.description,
          placement: s.placement,
        })
      }
    }
    return out
  }

  async function start() {
    await nextTick()
    const steps = collectSteps()
    if (steps.length === 0) return
    resolvedSteps.value = steps
    open.value = true
  }

  function handleFinish() {
    markDone()
    open.value = false
  }

  function handleClose() {
    markDone()
    open.value = false
  }

  onMounted(() => {
    if (!options.autoStart || hasSeen()) return
    timer = window.setTimeout(() => {
      if (!hasSeen()) {
        start()
      }
    }, options.delay ?? 500)
  })

  onBeforeUnmount(() => {
    if (timer !== null) {
      window.clearTimeout(timer)
      timer = null
    }
  })

  return {
    open,
    resolvedSteps,
    start,
    markDone,
    handleFinish,
    handleClose,
  }
}
