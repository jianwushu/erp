import type { App, Component } from 'vue'
import { shallowRef } from 'vue'
import { registerModuleLocales, type LocaleGlobLoaders } from '../i18n'

export type ViewLoader = () => Promise<{ default: Component }>
export type KnownSlotName = 'login:form-prepend' | 'header:right' | 'user:form-extra' | 'dashboard:cards' | 'layout:overlay'
export type SlotName = KnownSlotName | (string & {})

export interface ModuleContext {
  app: App
  config: Record<string, any>
}

export interface FrontendModule {
  name: string
  /** 对应后端模块名（默认与 name 相同，如 system 模块对应后端 core） */
  backend?: string
  views?: Record<string, ViewLoader>
  slots?: Partial<Record<SlotName, ViewLoader>>
  /** 模块语言包（传 import.meta.glob('./locales/**\/*.ts')，支持单文件与按域目录分片懒加载） */
  locales?: LocaleGlobLoaders
  setup?: (ctx: ModuleContext) => void
}

export function defineModule(mod: FrontendModule): FrontendModule {
  return mod
}

const viewRegistry = new Map<string, ViewLoader>()
const slotRegistry = shallowRef<Record<string, ViewLoader[]>>({})
const activatedModules = new Set<string>()

/** 自动发现 src/modules/<name>/index.ts 并按后端已注册模块列表取交集激活 */
export function activateModules(
  app: App,
  backendModules: string[],
  backendConfig: Record<string, any>,
  viewOverrides?: Record<string, ViewLoader>,
) {
  const discovered = import.meta.glob<{ default: FrontendModule }>('../../modules/*/index.ts', { eager: true })
  const enabledSet = new Set(backendModules)
  const nextSlots: Record<string, ViewLoader[]> = {}

  for (const modExport of Object.values(discovered)) {
    const mod = modExport.default
    if (!mod || !mod.name) continue
    const backendName = mod.backend || mod.name
    if (!enabledSet.has(backendName)) continue
    if (activatedModules.has(mod.name)) continue

    activatedModules.add(mod.name)
    if (mod.views) {
      for (const [k, loader] of Object.entries(mod.views)) {
        viewRegistry.set(k, loader)
      }
    }
    if (mod.slots) {
      for (const [slotName, loader] of Object.entries(mod.slots)) {
        if (!loader) continue
        if (!nextSlots[slotName]) nextSlots[slotName] = []
        nextSlots[slotName].push(loader)
      }
    }
    if (mod.locales) {
      registerModuleLocales(mod.name, mod.locales)
    }
    mod.setup?.({ app, config: backendConfig[backendName] || {} })
  }

  // 应用 overrides 中的页面替换
  if (viewOverrides) {
    for (const [k, loader] of Object.entries(viewOverrides)) {
      viewRegistry.set(k, loader)
    }
  }

  slotRegistry.value = nextSlots
}

export function resolveView(componentKey: string): ViewLoader | undefined {
  return viewRegistry.get(componentKey)
}

export function getSlotLoaders(name: SlotName): ViewLoader[] {
  return slotRegistry.value[name] || []
}
