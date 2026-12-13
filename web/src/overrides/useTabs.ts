import { computed, defineComponent, h, markRaw, ref, type Component } from 'vue'
import type { RouteLocationNormalizedLoaded } from 'vue-router'
import type { MenuNode } from '@/kernel/stores/auth'

export interface TabItem {
  path: string
  fullPath: string
  title: string
  i18nKey?: string
  icon?: string
  parentPath?: string
  affix?: boolean
  version: number
}

export interface BreadcrumbEntry {
  title: string
  i18nKey?: string
  path?: string
}

const STORAGE_KEY_PREFIX = 'erp_open_tabs_v1'

const DASHBOARD_TAB: TabItem = {
  path: '/dashboard',
  fullPath: '/dashboard',
  title: '首页',
  i18nKey: 'layout.dashboard',
  icon: 'HomeFilled',
  affix: true,
  version: 0,
}

export function joinMenuPath(parent: string, child: string): string {
  if (!child) return parent || '/'
  if (child.startsWith('/')) return child
  return `${parent.replace(/\/$/, '')}/${child.replace(/^\//, '')}`
}

export interface MenuTrailEntry {
  node: MenuNode
  fullPath: string
}

export function findMenuTrailWithPaths(
  menus: MenuNode[],
  targetPath: string,
  parentPath = '',
): MenuTrailEntry[] {
  for (const node of menus) {
    const fullPath = joinMenuPath(parentPath, node.path)
    if (node.menuType === 'M' && fullPath === targetPath) {
      return [{ node, fullPath }]
    }
    if (node.children?.length) {
      const childTrail = findMenuTrailWithPaths(node.children, targetPath, fullPath)
      if (childTrail.length > 0) {
        return [{ node, fullPath }, ...childTrail]
      }
    }
  }
  return []
}

export function findMenuTrail(
  menus: MenuNode[],
  targetPath: string,
  parentPath = '',
): MenuNode[] {
  return findMenuTrailWithPaths(menus, targetPath, parentPath).map((item) => item.node)
}

function loadInitialTabs(storageKey: string): TabItem[] {
  try {
    const raw = sessionStorage.getItem(storageKey)
    if (!raw) return [{ ...DASHBOARD_TAB }]
    const parsed = JSON.parse(raw)
    if (!Array.isArray(parsed)) return [{ ...DASHBOARD_TAB }]
    const restored: TabItem[] = parsed
      .filter((item) => item && typeof item.path === 'string' && item.path !== '/dashboard')
      .map((item) => ({
        path: item.path,
        fullPath: typeof item.fullPath === 'string' ? item.fullPath : item.path,
        title: typeof item.title === 'string' ? item.title : item.path,
        i18nKey: typeof item.i18nKey === 'string' ? item.i18nKey : undefined,
        icon: typeof item.icon === 'string' ? item.icon : undefined,
        parentPath: typeof item.parentPath === 'string' ? item.parentPath : undefined,
        affix: false,
        version: 0,
      }))
    return [{ ...DASHBOARD_TAB }, ...restored]
  } catch {
    return [{ ...DASHBOARD_TAB }]
  }
}

export function getTabCacheName(path: string, version: number): string {
  return `${path}::${version}`
}

export function useTabs(userId?: string) {
  const storageKey = `${STORAGE_KEY_PREFIX}:${userId || 'anon'}`
  const tabs = ref<TabItem[]>(loadInitialTabs(storageKey))
  const wrapperMap = new Map<string, { raw: Component; wrapped: Component }>()

  function persist() {
    try {
      const serializable = tabs.value
        .filter((t) => !t.affix)
        .map(({ path, fullPath, title, i18nKey, icon, parentPath }) => ({
          path,
          fullPath,
          title,
          i18nKey,
          icon,
          parentPath,
        }))
      sessionStorage.setItem(storageKey, JSON.stringify(serializable))
    } catch {
      // 忽略无痕模式或存储配额限制
    }
  }

  function evictWrappersForPath(path: string, keepVersion?: number) {
    const prefix = `${path}::`
    for (const key of Array.from(wrapperMap.keys())) {
      if (!key.startsWith(prefix)) continue
      if (keepVersion !== undefined && key === getTabCacheName(path, keepVersion)) continue
      wrapperMap.delete(key)
    }
  }

  function isTrackableRoute(route: RouteLocationNormalizedLoaded): boolean {
    if (route.meta?.public) return false
    if (route.name === 'NotFound') return false
    if (!route.path || route.path === '/' || route.path === '/login') return false
    if (route.path === '/workspace/dashboard' || route.meta?.componentKey === 'bill/dashboard/index') {
      return false
    }
    return true
  }

  function pruneByMenus(menus: MenuNode[]) {
    if (menus.length === 0) return
    const nextTabs: TabItem[] = []
    for (const t of tabs.value) {
      if (t.affix || t.path === '/profile') {
        nextTabs.push(t)
        continue
      }
      const trail = findMenuTrail(menus, t.path)
      const parentTrail = trail.length === 0 && t.parentPath ? findMenuTrail(menus, t.parentPath) : []
      const effectiveTrail = trail.length > 0 ? trail : parentTrail
      const leaf = effectiveTrail[effectiveTrail.length - 1]
      if (
        effectiveTrail.length > 0 &&
        t.path !== '/workspace/dashboard' &&
        leaf?.component !== 'bill/dashboard/index'
      ) {
        nextTabs.push(t)
      } else {
        evictWrappersForPath(t.path)
      }
    }
    if (nextTabs.length !== tabs.value.length) {
      tabs.value = nextTabs
      persist()
    }
  }

  function syncRoute(route: RouteLocationNormalizedLoaded, menus: MenuNode[]) {
    pruneByMenus(menus)
    if (!isTrackableRoute(route)) return

    const trail = findMenuTrail(menus, route.path)
    const matchedMenu = trail[trail.length - 1]
    const metaTitle =
      matchedMenu?.name ||
      (typeof route.meta?.title === 'string' ? route.meta.title : '') ||
      route.path
    const metaI18nKey =
      matchedMenu?.i18nKey ||
      (typeof route.meta?.i18nKey === 'string' ? route.meta.i18nKey : undefined)
    const metaIcon =
      matchedMenu?.icon ||
      (typeof route.meta?.icon === 'string' ? route.meta.icon : undefined)
    const metaParentPath =
      typeof route.meta?.parentPath === 'string' ? route.meta.parentPath : undefined

    const existing = tabs.value.find((t) => t.path === route.path)
    if (existing) {
      if (existing.path !== '/dashboard') {
        existing.title = metaTitle
        existing.i18nKey = metaI18nKey
        existing.icon = metaIcon
        if (metaParentPath) existing.parentPath = metaParentPath
      }
      if (existing.fullPath !== route.fullPath) {
        existing.fullPath = route.fullPath
        existing.version += 1
        evictWrappersForPath(existing.path, existing.version)
      }
      persist()
      return
    }

    tabs.value.push({
      path: route.path,
      fullPath: route.fullPath,
      title: metaTitle,
      i18nKey: metaI18nKey,
      icon: metaIcon,
      parentPath: metaParentPath,
      affix: route.path === '/dashboard',
      version: 0,
    })
    persist()
  }

  function refreshTab(path: string) {
    const target = tabs.value.find((t) => t.path === path)
    if (!target) return
    target.version += 1
    evictWrappersForPath(path, target.version)
  }

  function removeTabs(predicate: (tab: TabItem, idx: number) => boolean, activePath: string): string | null {
    const kept: TabItem[] = []
    let activeRemoved = false
    let activeOldIdx = -1

    tabs.value.forEach((tab, idx) => {
      if (tab.path === activePath) {
        activeOldIdx = idx
      }
      if (!tab.affix && predicate(tab, idx)) {
        evictWrappersForPath(tab.path)
        if (tab.path === activePath) {
          activeRemoved = true
        }
      } else {
        kept.push(tab)
      }
    })

    tabs.value = kept
    persist()

    if (!activeRemoved) return null
    if (kept.length === 0) return '/dashboard'
    const fallbackIdx = Math.min(activeOldIdx, kept.length - 1)
    return kept[Math.max(0, fallbackIdx)].fullPath
  }

  function closeTab(path: string, activePath: string): string | null {
    return removeTabs((t) => t.path === path, activePath)
  }

  function closeLeft(anchorPath: string, activePath: string): string | null {
    const anchorIdx = tabs.value.findIndex((t) => t.path === anchorPath)
    if (anchorIdx <= 0) return null
    const next = removeTabs((_, idx) => idx < anchorIdx, activePath)
    return next ? anchorPath : null
  }

  function closeRight(anchorPath: string, activePath: string): string | null {
    const anchorIdx = tabs.value.findIndex((t) => t.path === anchorPath)
    if (anchorIdx < 0) return null
    const next = removeTabs((_, idx) => idx > anchorIdx, activePath)
    return next ? anchorPath : null
  }

  function closeOthers(anchorPath: string, activePath: string): string | null {
    const next = removeTabs((t) => t.path !== anchorPath, activePath)
    return next ? anchorPath : null
  }

  function closeAll(activePath: string): string | null {
    const next = removeTabs(() => true, activePath)
    if (next) return next
    if (activePath !== '/dashboard') return '/dashboard'
    return null
  }

  function reset() {
    wrapperMap.clear()
    tabs.value = [{ ...DASHBOARD_TAB }]
    try {
      sessionStorage.removeItem(storageKey)
    } catch {
      // ignore
    }
  }

  const cachedTabNames = computed(() =>
    tabs.value.map((t) => getTabCacheName(t.path, t.version)),
  )

  function getRouteCacheKey(route: RouteLocationNormalizedLoaded): string {
    const tab = tabs.value.find((t) => t.path === route.path)
    return getTabCacheName(route.path, tab ? tab.version : 0)
  }

  function getWrappedComponent(rawComp: Component, route: RouteLocationNormalizedLoaded): Component {
    const cacheName = getRouteCacheKey(route)
    const cached = wrapperMap.get(cacheName)
    if (cached && cached.raw === rawComp) {
      return cached.wrapped
    }
    const wrapped = markRaw(
      defineComponent({
        name: cacheName,
        render() {
          return h(rawComp)
        },
      }),
    )
    wrapperMap.set(cacheName, { raw: rawComp, wrapped })
    return wrapped
  }

  return {
    tabs,
    cachedTabNames,
    isTrackableRoute,
    syncRoute,
    refreshTab,
    closeTab,
    closeLeft,
    closeRight,
    closeOthers,
    closeAll,
    reset,
    getRouteCacheKey,
    getWrappedComponent,
  }
}
