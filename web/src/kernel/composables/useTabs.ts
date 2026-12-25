import {
  computed,
  defineComponent,
  h,
  inject,
  markRaw,
  provide,
  ref,
  shallowReactive,
  shallowRef,
  watch,
  type Component,
  type InjectionKey,
  type VNode,
} from 'vue'
import {
  routeLocationKey,
  useRoute,
  type RouteLocationNormalizedLoaded,
} from 'vue-router'
import type { MenuNode } from '@/kernel/stores/auth'

const ROUTE_KEYS = [
  'path',
  'name',
  'params',
  'query',
  'hash',
  'fullPath',
  'matched',
  'meta',
  'redirectedFrom',
] as const

function cloneRouteSnapshot(r: RouteLocationNormalizedLoaded): RouteLocationNormalizedLoaded {
  return {
    path: r.path,
    name: r.name,
    params: { ...r.params },
    query: { ...r.query },
    hash: r.hash,
    fullPath: r.fullPath,
    matched: [...r.matched],
    meta: { ...r.meta },
    redirectedFrom: r.redirectedFrom,
  }
}

export interface TabItem {
  path: string
  fullPath: string
  title: string
  customTitle?: string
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

/** 布局向业务页面提供的标签页操作能力（页面通过 useTabActions() 获取）。 */
export interface TabActions {
  /** 覆盖当前页签标题（如编辑页加载数据后展示“编辑采购订单 · 单号”） */
  setTabTitle(path: string, title: string): void
  /** 关闭指定页签并跳转：优先 fallbackTo，其次相邻页签 */
  closeRouteTab(targetPath: string, fallbackTo?: string): void
  /** 刷新指定页签（重建缓存实例） */
  refreshTab(path: string): void
}

export const TabActionsKey: InjectionKey<TabActions> = Symbol('ba:tab-actions')

/** 业务页面获取标签页操作；不在布局内（或未提供）时返回 null，调用方需可选链判空。 */
export function useTabActions(): TabActions | null {
  return inject(TabActionsKey, null)
}

const STORAGE_KEY_PREFIX = 'ba_open_tabs_v1'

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
        customTitle: typeof item.customTitle === 'string' ? item.customTitle : undefined,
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
  const wrapperMap = new Map<string, Component>()

  function persist() {
    try {
      const serializable = tabs.value
        .filter((t) => !t.affix)
        .map(({ path, fullPath, title, customTitle, i18nKey, icon, parentPath }) => ({
          path,
          fullPath,
          title,
          customTitle,
          i18nKey,
          icon,
          parentPath,
        }))
      sessionStorage.setItem(storageKey, JSON.stringify(serializable))
    } catch {
      // 忽略无痕模式或存储配额限制
    }
  }

  function isTrackableRoute(route: RouteLocationNormalizedLoaded): boolean {
    if (route.meta?.public) return false
    if (route.name === 'NotFound') return false
    if (!route.path || route.path === '/' || route.path === '/login') return false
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
      if (effectiveTrail.length > 0) {
        nextTabs.push(t)
      }
    }
    if (nextTabs.length !== tabs.value.length) {
      tabs.value = nextTabs
      persist()
    }
  }

  function deriveEditRouteTitle(baseTitle: string, route: RouteLocationNormalizedLoaded): string | undefined {
    if (!route.path.endsWith('/edit') || !baseTitle.endsWith('编辑')) return undefined
    const entity = baseTitle.slice(0, -2)
    if (!entity) return undefined
    const hasId = typeof route.query.id === 'string' && route.query.id.trim() !== ''
    if (!hasId) return `新建${entity}`
    if (route.query.mode === 'view') return `查看${entity}`
    return `编辑${entity}`
  }

  function syncRoute(route: RouteLocationNormalizedLoaded, menus: MenuNode[]) {
    pruneByMenus(menus)
    if (!isTrackableRoute(route)) return

    const trail = findMenuTrail(menus, route.path)
    const matchedMenu = trail[trail.length - 1]
    const rawTitle =
      matchedMenu?.name ||
      (typeof route.meta?.title === 'string' ? route.meta.title : '') ||
      route.path
    const derivedTitle = deriveEditRouteTitle(rawTitle, route)
    const metaTitle = derivedTitle || rawTitle
    const metaI18nKey = derivedTitle
      ? undefined
      : matchedMenu?.i18nKey ||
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
        existing.customTitle = undefined
        existing.version += 1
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

  function setTabTitle(path: string, title: string) {
    const target = tabs.value.find((t) => t.path === path)
    if (!target || target.affix) return
    const next = title.trim()
    if (!next || target.customTitle === next) return
    target.customTitle = next
    persist()
  }

  function refreshTab(path: string) {
    const target = tabs.value.find((t) => t.path === path)
    if (!target) return
    target.version += 1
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

  /**
   * 为路由组件套一层带 name 的包装组件，供 KeepAlive 的 include 精确匹配。
   *
   * 同一个缓存 key（path::version）必须始终返回同一个包装组件类型：
   * KeepAlive 命中缓存时会把缓存 vnode 的 type/key 与本次渲染的 vnode 比对，
   * 一旦同 key 下类型变了（重新解析组件、HMR 等），就会在 activate 中走到 unmount，
   * 抛出 "parentComponent.ctx.deactivate is not a function"。
   *
   * 注意：`<router-view v-slot>` 暴露的 `Component` 是**已创建的 VNode**（每次渲染都是新对象），
   * 不能当成组件类型缓存到 ref 里比较/回写 —— 那样等于在渲染期间修改响应式状态，
   * 会让 RouterView 反复重渲染，dev 下报
   * "Maximum recursive updates exceeded in component <RouterView>"。
   * 因此包装组件类型只按缓存 key 建一次，内部 VNode 由父级渲染时通过 prop 传入。
   */
  function getWrappedComponent(route: RouteLocationNormalizedLoaded): Component {
    const cacheName = getRouteCacheKey(route)
    const cached = wrapperMap.get(cacheName)
    if (cached) return cached
    const ownPath = route.path
    const initialSnapshot = cloneRouteSnapshot(route)
    const wrapped = markRaw(
      defineComponent({
        name: cacheName,
        props: { inner: { type: null, required: false } },
        setup(props: { inner?: VNode }) {
          const globalRoute = useRoute()
          // 为每个 KeepAlive 页签隔离一份 scoped route，仅在当前激活路由属于本页签 path 时同步，
          // 防止非激活页签中的 computed/watch(route.query.id) 响应其他页签的路由参数而误调接口。
          const current = shallowRef<RouteLocationNormalizedLoaded>(
            globalRoute.path === ownPath ? cloneRouteSnapshot(globalRoute) : initialSnapshot,
          )
          watch(
            () => globalRoute.fullPath,
            () => {
              if (globalRoute.path === ownPath) {
                current.value = cloneRouteSnapshot(globalRoute)
              }
            },
            { flush: 'sync' },
          )
          const scopedRoute = {} as RouteLocationNormalizedLoaded
          for (const key of ROUTE_KEYS) {
            Object.defineProperty(scopedRoute, key, {
              get: () => current.value[key],
              enumerable: true,
            })
          }
          provide(routeLocationKey, shallowReactive(scopedRoute))
          return () => (props.inner ? h(props.inner) : null)
        },
      }),
    )
    wrapperMap.set(cacheName, wrapped)
    return wrapped
  }

  return {
    tabs,
    cachedTabNames,
    isTrackableRoute,
    syncRoute,
    setTabTitle,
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
