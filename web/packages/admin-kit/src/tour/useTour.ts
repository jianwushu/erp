import { ref, nextTick } from 'vue'
import type { Router } from 'vue-router'

export interface TourStepConfig {
  id: string
  route?: string
  target: string // CSS 选择器，推荐 '[data-tour="..."]'
  title: string
  description: string
  placement?: 'top' | 'bottom' | 'left' | 'right'
  beforeEnter?: () => Promise<void> | void
}

export interface TourScenario {
  id: string
  name: string
  description: string
  steps: TourStepConfig[]
}

const STORAGE_KEY = 'admin_kit_completed_tours'

const open = ref(false)
const currentIndex = ref(0)
const activeScenario = ref<TourScenario | null>(null)
const resolvedTarget = ref<HTMLElement | null>(null)

function readCompleted(): string[] {
  try {
    return JSON.parse(localStorage.getItem(STORAGE_KEY) || '[]')
  } catch {
    return []
  }
}

function markCompleted(scenarioId: string) {
  const set = new Set(readCompleted())
  set.add(scenarioId)
  localStorage.setItem(STORAGE_KEY, JSON.stringify([...set]))
}

function waitForElement(selector: string, timeoutMs = 3000): Promise<HTMLElement | null> {
  return new Promise((resolve) => {
    const existing = document.querySelector<HTMLElement>(selector)
    if (existing) {
      resolve(existing)
      return
    }
    const observer = new MutationObserver(() => {
      const el = document.querySelector<HTMLElement>(selector)
      if (el) {
        observer.disconnect()
        resolve(el)
      }
    })
    observer.observe(document.body, { childList: true, subtree: true })
    setTimeout(() => {
      observer.disconnect()
      resolve(document.querySelector<HTMLElement>(selector))
    }, timeoutMs)
  })
}

export function useTour(router?: Router) {
  async function activateStep(idx: number) {
    const scenario = activeScenario.value
    if (!scenario || idx < 0 || idx >= scenario.steps.length) return
    const step = scenario.steps[idx]
    if (step.route && router && router.currentRoute.value.path !== step.route) {
      await router.push(step.route)
      await nextTick()
    }
    if (step.beforeEnter) {
      await step.beforeEnter()
      await nextTick()
    }
    resolvedTarget.value = await waitForElement(step.target)
    currentIndex.value = idx
  }

  async function startScenario(scenario: TourScenario) {
    activeScenario.value = scenario
    currentIndex.value = 0
    await activateStep(0)
    open.value = true
  }

  function finish() {
    if (activeScenario.value) {
      markCompleted(activeScenario.value.id)
    }
    open.value = false
  }

  function isCompleted(scenarioId: string): boolean {
    return readCompleted().includes(scenarioId)
  }

  return {
    open,
    currentIndex,
    activeScenario,
    resolvedTarget,
    startScenario,
    activateStep,
    finish,
    isCompleted
  }
}
