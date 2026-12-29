import { defineStore } from 'pinia'
import { computed, ref } from 'vue'
import { request } from '../http'
import { overrides, type ColorMode, type SidebarTheme } from '@/overrides'

export interface SiteAppearanceConfig {
  title?: string
  subtitle?: string
  logo?: string
  primaryColor?: string
  sidebarTheme?: string
}

export interface ThemePreset {
  key: string
  color: string
}

export const THEME_PRESETS: ThemePreset[] = [
  { key: 'daybreak', color: '#409eff' },
  { key: 'geek', color: '#2563eb' },
  { key: 'emerald', color: '#10b981' },
  { key: 'amber', color: '#f59e0b' },
  { key: 'violet', color: '#7c3aed' },
  { key: 'crimson', color: '#e11d48' },
]

interface SidebarPalette {
  bg: string
  text: string
  activeText: string
  border: string
  hoverBg: string
  isLight: boolean
}

const SIDEBAR_PALETTES: Record<SidebarTheme, SidebarPalette> = {
  dark: {
    bg: '#1e293b',
    text: '#cbd5e1',
    activeText: '#ffffff',
    border: 'rgba(51, 65, 85, 0.7)',
    hoverBg: 'rgba(255, 255, 255, 0.08)',
    isLight: false,
  },
  obsidian: {
    bg: '#0f172a',
    text: '#94a3b8',
    activeText: '#ffffff',
    border: 'rgba(30, 41, 59, 0.9)',
    hoverBg: 'rgba(255, 255, 255, 0.08)',
    isLight: false,
  },
  light: {
    bg: '#ffffff',
    text: '#334155',
    activeText: '#2563eb',
    border: '#e2e8f0',
    hoverBg: '#f1f5f9',
    isLight: true,
  },
}

const DARK_MODE_SIDEBAR_FALLBACK: SidebarPalette = {
  bg: '#1d1e1f',
  text: '#cbd5e1',
  activeText: '#ffffff',
  border: '#303133',
  hoverBg: 'rgba(255, 255, 255, 0.08)',
  isLight: false,
}

const USER_PRIMARY_KEY = 'ba_theme_primary'
const USER_SIDEBAR_KEY = 'ba_theme_sidebar'
const USER_MODE_KEY = 'ba_theme_mode'
const HEX_RE = /^#[0-9a-fA-F]{6}$/

function normalizeHex(val?: string | null): string {
  const s = String(val || '').trim()
  return HEX_RE.test(s) ? s.toLowerCase() : ''
}

function normalizeSidebarTheme(val?: string | null): SidebarTheme | '' {
  const s = String(val || '').trim().toLowerCase()
  if (s === 'dark' || s === 'obsidian' || s === 'light') return s
  return ''
}

function normalizeColorMode(val?: string | null): ColorMode | '' {
  const s = String(val || '').trim().toLowerCase()
  if (s === 'light' || s === 'dark' || s === 'system') return s
  return ''
}

function hexToRgb(hex: string): [number, number, number] {
  const n = parseInt(hex.slice(1), 16)
  return [(n >> 16) & 255, (n >> 8) & 255, n & 255]
}

function rgbToHex(r: number, g: number, b: number): string {
  const clamp = (v: number) => Math.max(0, Math.min(255, Math.round(v)))
  return `#${[clamp(r), clamp(g), clamp(b)].map((v) => v.toString(16).padStart(2, '0')).join('')}`
}

function mixHex(c1: string, c2: string, weight: number): string {
  const [r1, g1, b1] = hexToRgb(c1)
  const [r2, g2, b2] = hexToRgb(c2)
  return rgbToHex(
    r1 * (1 - weight) + r2 * weight,
    g1 * (1 - weight) + g2 * weight,
    b1 * (1 - weight) + b2 * weight,
  )
}

function applyThemeToDOM(
  primary: string,
  sidebarTheme: SidebarTheme,
  isDark: boolean,
  title: string,
  logo: string,
) {
  if (typeof document === 'undefined') return
  const root = document.documentElement
  const color = normalizeHex(primary) || '#409eff'

  root.classList.toggle('dark', isDark)
  root.style.colorScheme = isDark ? 'dark' : 'light'

  // Element Plus 亮/暗模式对应的主色色阶混色基色
  const lightMixBase = isDark ? '#141414' : '#ffffff'
  const darkMixBase = isDark ? '#ffffff' : '#000000'

  root.style.setProperty('--ba-primary-color', color)
  root.style.setProperty('--el-color-primary', color)
  root.style.setProperty('--el-color-primary-light-3', mixHex(color, lightMixBase, 0.3))
  root.style.setProperty('--el-color-primary-light-5', mixHex(color, lightMixBase, 0.5))
  root.style.setProperty('--el-color-primary-light-7', mixHex(color, lightMixBase, 0.7))
  root.style.setProperty('--el-color-primary-light-8', mixHex(color, lightMixBase, 0.8))
  root.style.setProperty('--el-color-primary-light-9', mixHex(color, lightMixBase, 0.9))
  root.style.setProperty('--el-color-primary-dark-2', mixHex(color, darkMixBase, 0.2))

  // 暗黑模式下浅色侧边栏自动降级为柔和暗色，避免刺眼白边栏
  const effectiveSidebar: SidebarTheme = isDark && sidebarTheme === 'light' ? 'obsidian' : sidebarTheme
  const palette =
    isDark && sidebarTheme === 'light'
      ? DARK_MODE_SIDEBAR_FALLBACK
      : SIDEBAR_PALETTES[effectiveSidebar] || SIDEBAR_PALETTES.dark

  root.style.setProperty('--ba-sidebar-bg', palette.bg)
  root.style.setProperty('--ba-sidebar-text', palette.text)
  root.style.setProperty('--ba-sidebar-active-text', palette.isLight ? color : palette.activeText)
  root.style.setProperty('--ba-sidebar-border', palette.border)
  root.style.setProperty('--ba-sidebar-hover-bg', palette.hoverBg)
  root.style.setProperty('--ba-header-bg', isDark ? '#1d1e1f' : '#ffffff')
  root.style.setProperty('--ba-page-bg', isDark ? '#141414' : '#f1f5f9')
  root.dataset.sidebarTheme = isDark ? 'dark' : effectiveSidebar

  if (title) {
    document.title = title
  }
  if (logo) {
    let link = document.querySelector<HTMLLinkElement>('link[rel="icon"]')
    if (!link) {
      link = document.createElement('link')
      link.rel = 'icon'
      document.head.appendChild(link)
    }
    link.href = logo
  }
}

export const useAppearanceStore = defineStore('appearance', () => {
  const serverConfig = ref<SiteAppearanceConfig>({})
  const userPrimaryColor = ref<string>(normalizeHex(localStorage.getItem(USER_PRIMARY_KEY)))
  const userSidebarTheme = ref<SidebarTheme | ''>(normalizeSidebarTheme(localStorage.getItem(USER_SIDEBAR_KEY)))
  const userColorMode = ref<ColorMode | ''>(normalizeColorMode(localStorage.getItem(USER_MODE_KEY)))

  const mediaQuery =
    typeof window !== 'undefined' && typeof window.matchMedia === 'function'
      ? window.matchMedia('(prefers-color-scheme: dark)')
      : null
  const systemPrefersDark = ref<boolean>(Boolean(mediaQuery?.matches))
  let mediaListenerBound = false

  const title = computed(() => serverConfig.value.title?.trim() || overrides.title || 'Base Admin')
  const subtitle = computed(() => serverConfig.value.subtitle?.trim() || overrides.subtitle || '')
  const logo = computed(() => serverConfig.value.logo?.trim() || overrides.logo || '')

  const primaryColor = computed(
    () =>
      userPrimaryColor.value ||
      normalizeHex(serverConfig.value.primaryColor) ||
      normalizeHex(overrides.primaryColor) ||
      '#409eff',
  )

  const sidebarTheme = computed<SidebarTheme>(
    () =>
      userSidebarTheme.value ||
      normalizeSidebarTheme(serverConfig.value.sidebarTheme) ||
      overrides.sidebarTheme ||
      'dark',
  )

  const colorMode = computed<ColorMode>(
    () => userColorMode.value || overrides.colorMode || 'light',
  )

  const isDark = computed(() =>
    colorMode.value === 'dark' || (colorMode.value === 'system' && systemPrefersDark.value),
  )

  const isLightSidebar = computed(() => !isDark.value && sidebarTheme.value === 'light')
  const hasUserOverride = computed(() => Boolean(userPrimaryColor.value || userSidebarTheme.value || userColorMode.value))

  function syncDOM() {
    applyThemeToDOM(primaryColor.value, sidebarTheme.value, isDark.value, title.value, logo.value)
  }

  function init() {
    if (mediaQuery && !mediaListenerBound) {
      mediaListenerBound = true
      const onChange = (e: MediaQueryListEvent) => {
        systemPrefersDark.value = e.matches
        if (colorMode.value === 'system') syncDOM()
      }
      mediaQuery.addEventListener('change', onChange)
    }
    syncDOM()
  }

  let siteConfigSeq = 0

  function applyServerSiteConfig(cfg?: SiteAppearanceConfig | null) {
    siteConfigSeq += 1
    serverConfig.value = cfg || {}
    syncDOM()
  }

  async function fetchSiteConfig(params?: { tenantCode?: string; entry?: string }) {
    const seq = ++siteConfigSeq
    try {
      const data = await request<SiteAppearanceConfig>({
        url: '/system/site/config',
        method: 'GET',
        params,
      })
      if (seq !== siteConfigSeq) return
      serverConfig.value = data || {}
      syncDOM()
    } catch {
      // 公开配置拉取失败时静默保持当前配置
    }
  }

  function setUserPrimaryColor(hex: string) {
    const valid = normalizeHex(hex)
    if (!valid) return
    userPrimaryColor.value = valid
    localStorage.setItem(USER_PRIMARY_KEY, valid)
    syncDOM()
  }

  function setUserSidebarTheme(theme: SidebarTheme) {
    userSidebarTheme.value = theme
    localStorage.setItem(USER_SIDEBAR_KEY, theme)
    syncDOM()
  }

  function setUserColorMode(mode: ColorMode) {
    userColorMode.value = mode
    localStorage.setItem(USER_MODE_KEY, mode)
    syncDOM()
  }

  function resetUserTheme() {
    userPrimaryColor.value = ''
    userSidebarTheme.value = ''
    userColorMode.value = ''
    localStorage.removeItem(USER_PRIMARY_KEY)
    localStorage.removeItem(USER_SIDEBAR_KEY)
    localStorage.removeItem(USER_MODE_KEY)
    syncDOM()
  }

  return {
    title,
    subtitle,
    logo,
    primaryColor,
    sidebarTheme,
    colorMode,
    isDark,
    isLightSidebar,
    hasUserOverride,
    init,
    applyServerSiteConfig,
    fetchSiteConfig,
    setUserPrimaryColor,
    setUserSidebarTheme,
    setUserColorMode,
    resetUserTheme,
  }
})
