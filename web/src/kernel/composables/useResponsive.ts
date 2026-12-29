import { computed, ref } from 'vue'

const width = ref(typeof window !== 'undefined' ? window.innerWidth : 1280)
let initialized = false

function ensureListener() {
  if (initialized || typeof window === 'undefined') return
  initialized = true
  let rafId = 0
  window.addEventListener(
    'resize',
    () => {
      if (rafId) cancelAnimationFrame(rafId)
      rafId = requestAnimationFrame(() => {
        width.value = window.innerWidth
        rafId = 0
      })
    },
    { passive: true },
  )
}

/** 响应式三段断点：<768 移动端，768~1023 平板/窄屏，>=1024 桌面端 */
export function useResponsive() {
  ensureListener()
  const isMobile = computed(() => width.value < 768)
  const isTablet = computed(() => width.value >= 768 && width.value < 1024)
  const isDesktop = computed(() => width.value >= 1024)

  return {
    viewportWidth: width,
    isMobile,
    isTablet,
    isDesktop,
  }
}
