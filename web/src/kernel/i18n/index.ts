import { computed, ref } from 'vue'
import { createI18n } from 'vue-i18n'
import zhCnEl from 'element-plus/es/locale/lang/zh-cn'
import enEl from 'element-plus/es/locale/lang/en'
import baseZhCN from './locales/zh-CN'
import baseEnUS from './locales/en-US'

const LOCALE_KEY = 'ba_locale'

export type LocaleGlobLoaders = Record<string, () => Promise<{ default: Record<string, any> }>>

export const LOCALE_LABELS: Record<string, string> = {
  'zh-CN': '简体中文',
  'en-US': 'English',
}

const elLocaleMap: Record<string, any> = {
  'zh-CN': zhCnEl,
  'en-US': enEl,
}

export const currentLocale = ref<string>(localStorage.getItem(LOCALE_KEY) || 'zh-CN')
export const supportedLocales = ref<string[]>(['zh-CN', 'en-US'])

export const elLocale = computed(() => elLocaleMap[currentLocale.value] || zhCnEl)

export const i18n = createI18n({
  legacy: false,
  locale: currentLocale.value,
  fallbackLocale: 'zh-CN',
  messages: {
    'zh-CN': baseZhCN,
    'en-US': baseEnUS,
  },
})

interface RegisteredLocaleSource {
  moduleName: string
  loaders: LocaleGlobLoaders
  loadedLangs: Set<string>
}

const moduleSources: RegisteredLocaleSource[] = []

/** 注册模块的多语言懒加载器（支持 ./locales/<lang>.ts 与 ./locales/<lang>/<domain>.ts 两种形态） */
export function registerModuleLocales(moduleName: string, loaders: LocaleGlobLoaders) {
  moduleSources.push({ moduleName, loaders, loadedLangs: new Set() })
}

/** 配置后端声明的默认语言与受支持语言列表 */
export function initI18nCapabilities(cfg?: { defaultLocale?: string; supportedLocales?: string[] }) {
  if (cfg?.supportedLocales?.length) {
    supportedLocales.value = cfg.supportedLocales
  }
  const saved = localStorage.getItem(LOCALE_KEY)
  const target =
    saved && supportedLocales.value.includes(saved)
      ? saved
      : cfg?.defaultLocale || supportedLocales.value[0] || 'zh-CN'
  return setLocale(target)
}

/** 切换语言并按需懒加载当前语言的全部已激活模块分片 */
export async function setLocale(lang: string) {
  currentLocale.value = lang
  localStorage.setItem(LOCALE_KEY, lang)
  ;(i18n.global.locale as any).value = lang

  for (const src of moduleSources) {
    if (src.loadedLangs.has(lang)) continue

    const merged: Record<string, any> = {}
    const tasks: Promise<void>[] = []

    for (const [filePath, loader] of Object.entries(src.loaders)) {
      // 匹配 .../locales/<lang>.ts 或 .../locales/<lang>/<domain>.ts
      const singleMatch = filePath.match(new RegExp(`/locales/${lang}\\.ts$`))
      const domainMatch = filePath.match(new RegExp(`/locales/${lang}/([^/]+)\\.ts$`))

      if (singleMatch) {
        tasks.push(
          loader().then((m) => {
            Object.assign(merged, m.default || {})
          }),
        )
      } else if (domainMatch) {
        const domain = domainMatch[1]
        tasks.push(
          loader().then((m) => {
            merged[domain] = { ...(merged[domain] || {}), ...(m.default || {}) }
          }),
        )
      }
    }

    await Promise.all(tasks)
    src.loadedLangs.add(lang)
    if (Object.keys(merged).length > 0) {
      i18n.global.mergeLocaleMessage(lang, { [src.moduleName]: merged })
    }
  }
}

/** 菜单多语言解析：有 i18nKey 且存在翻译则用翻译，否则回退 name */
export function resolveMenuTitle(menu: { name: string; i18nKey?: string }): string {
  if (menu.i18nKey && i18n.global.te(menu.i18nKey)) {
    return String(i18n.global.t(menu.i18nKey))
  }
  return menu.name
}

/** 字典项多语言解析：优先取 labelI18n[currentLocale]，缺失回退 label */
export function resolveDictLabel(item: { label: string; labelI18n?: Record<string, string> }): string {
  const translated = item.labelI18n?.[currentLocale.value]
  return translated || item.label
}
