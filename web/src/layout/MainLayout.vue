<script setup lang="ts">
import { computed, provide, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import SidebarMenuItem from './SidebarMenuItem.vue'
import TabsBar from './TabsBar.vue'
import { ElMessageBox } from 'element-plus'
import { Expand, Fold, HomeFilled, SwitchButton, User } from '@element-plus/icons-vue'
import { useAuthStore, type MenuNode } from '@/kernel/stores/auth'
import { resetDynamicRoutes } from '@/kernel/router'
import { currentLocale, LOCALE_LABELS, resolveMenuTitle, setLocale, supportedLocales } from '@/kernel/i18n'
import SlotMount from '@/kernel/components/SlotMount.vue'
import {
  findMenuTrailWithPaths,
  TabActionsKey,
  useTabs,
  type BreadcrumbEntry,
  type TabItem,
} from '@/kernel/composables/useTabs'
import { overrides } from '@/overrides'

const { t, te } = useI18n()
const route = useRoute()
const router = useRouter()
const auth = useAuthStore()
const collapsed = ref(false)

const {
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
  reset: resetTabs,
  getRouteCacheKey,
  getWrappedComponent,
} = useTabs(auth.user?.id)

const visibleMenus = computed(() => filterVisible(auth.menus))

function filterVisible(nodes: MenuNode[]): MenuNode[] {
  return nodes
    .filter((n) => n.visible && n.status === 1)
    .map((n) => ({
      ...n,
      children: n.children ? filterVisible(n.children) : undefined,
    }))
}

const activeSidebarPath = computed(() => {
  if (typeof route.meta?.activeMenu === 'string' && route.meta.activeMenu) {
    return route.meta.activeMenu
  }
  const trail = findMenuTrailWithPaths(auth.menus, route.path)
  for (let i = trail.length - 1; i >= 0; i -= 1) {
    const { node, fullPath } = trail[i]
    if (node.menuType === 'M' && node.visible && node.status === 1) {
      return fullPath
    }
  }
  if (typeof route.meta?.parentPath === 'string' && route.meta.parentPath) {
    return route.meta.parentPath
  }
  return route.path
})

const breadcrumbs = computed<BreadcrumbEntry[]>(() => {
  const homeTitle = t('layout.dashboard')
  if (route.path === '/dashboard') {
    return [{ title: homeTitle }]
  }

  const trail = findMenuTrailWithPaths(auth.menus, route.path)
  if (trail.length > 0) {
    return [
      { title: homeTitle, path: '/dashboard' },
      ...trail.map(({ node, fullPath }, idx) => ({
        title: resolveMenuTitle(node),
        path:
          idx === trail.length - 1
            ? route.fullPath
            : node.menuType === 'M' && node.visible && node.status === 1
              ? fullPath
              : undefined,
      })),
    ]
  }

  const key = route.meta.i18nKey as string | undefined
  const fallbackTitle =
    key && te(key)
      ? t(key)
      : route.path === '/profile'
        ? t('layout.profile')
        : (route.meta.title as string) || homeTitle

  const parentPath = typeof route.meta?.parentPath === 'string' ? route.meta.parentPath : ''
  if (parentPath) {
    const parentTrail = findMenuTrailWithPaths(auth.menus, parentPath)
    if (parentTrail.length > 0) {
      return [
        { title: homeTitle, path: '/dashboard' },
        ...parentTrail.map(({ node, fullPath }) => ({
          title: resolveMenuTitle(node),
          path: node.menuType === 'M' && node.visible && node.status === 1 ? fullPath : undefined,
        })),
        { title: fallbackTitle, path: route.fullPath },
      ]
    }
  }

  return [
    { title: homeTitle, path: '/dashboard' },
    { title: fallbackTitle },
  ]
})

watch(
  [() => route.fullPath, () => auth.menus],
  () => {
    syncRoute(route, auth.menus)
  },
  { immediate: true },
)

function onSelectTab(tab: TabItem) {
  if (tab.fullPath !== route.fullPath) {
    router.push(tab.fullPath)
  }
}

function onRefreshTab(path: string) {
  if (path !== route.path) {
    const target = tabs.value.find((t) => t.path === path)
    if (target) {
      refreshTab(path)
      router.push(target.fullPath)
    }
    return
  }
  refreshTab(path)
}

function onCloseTab(path: string) {
  const nextPath = closeTab(path, route.path)
  if (nextPath) router.push(nextPath)
}

function onCloseLeft(path: string) {
  const nextPath = closeLeft(path, route.path)
  if (nextPath) router.push(nextPath)
}

function onCloseRight(path: string) {
  const nextPath = closeRight(path, route.path)
  if (nextPath) router.push(nextPath)
}

function onCloseOthers(path: string) {
  const nextPath = closeOthers(path, route.path)
  if (nextPath) router.push(nextPath)
}

function onCloseAll() {
  const nextPath = closeAll(route.path)
  if (nextPath) router.push(nextPath)
}

provide(TabActionsKey, {
  setTabTitle,
  refreshTab,
  closeRouteTab: (targetPath: string, fallbackTo?: string) => {
    const nextPath = closeTab(targetPath, route.path)
    if (nextPath) {
      router.push(fallbackTo || nextPath)
    } else if (fallbackTo && route.path !== fallbackTo) {
      router.push(fallbackTo)
    }
  },
})

async function handleLogout() {
  try {
    await ElMessageBox.confirm(t('layout.logoutConfirm'), t('common.confirmTitle'), { type: 'warning' })
  } catch {
    return
  }
  const loginPath = auth.getLoginPath()
  await auth.logout()
  resetTabs()
  resetDynamicRoutes()
  router.replace(loginPath)
}
</script>

<template>
  <div class="flex h-screen w-screen overflow-hidden">
    <aside
      data-tour="layout-sidebar"
      class="flex flex-col transition-all duration-200 shrink-0 select-none"
      :style="{
        width: collapsed ? '64px' : 'var(--ba-sidebar-width)',
        backgroundColor: 'var(--ba-sidebar-bg)',
        color: 'var(--ba-sidebar-text)',
      }"
    >
      <div class="flex items-center justify-center h-14 font-bold text-white tracking-wide border-b border-slate-700/60 px-3 truncate">
        <span v-if="!collapsed">{{ overrides.title }}</span>
        <span v-else>{{ overrides.title.slice(0, 2) }}</span>
      </div>

      <el-scrollbar class="flex-1">
        <el-menu
          :default-active="activeSidebarPath"
          :collapse="collapsed"
          router
          background-color="transparent"
          text-color="var(--ba-sidebar-text)"
          active-text-color="var(--ba-sidebar-active-text)"
          class="border-r-0!"
        >
          <el-menu-item index="/dashboard">
            <el-icon><HomeFilled /></el-icon>
            <template #title>{{ t('layout.dashboard') }}</template>
          </el-menu-item>

          <SidebarMenuItem
            v-for="dir in visibleMenus"
            :key="dir.id"
            :item="dir"
            parent-path="/"
          />
        </el-menu>
      </el-scrollbar>
    </aside>

    <div class="flex-1 flex flex-col min-w-0 overflow-hidden">
      <header
        class="flex items-center justify-between px-4 border-b border-slate-200 shrink-0"
        :style="{ height: 'var(--ba-header-height)', backgroundColor: 'var(--ba-header-bg)' }"
      >
        <div class="flex items-center gap-3 min-w-0">
          <el-button text @click="collapsed = !collapsed">
            <el-icon :size="18"><Expand v-if="collapsed" /><Fold v-else /></el-icon>
          </el-button>
          <el-breadcrumb separator="/" class="truncate">
            <el-breadcrumb-item
              v-for="(item, idx) in breadcrumbs"
              :key="`${idx}-${item.title}`"
              :to="item.path && idx < breadcrumbs.length - 1 ? item.path : undefined"
            >
              <span :class="idx === breadcrumbs.length - 1 ? 'font-medium text-slate-700' : 'text-slate-500'">
                {{ item.title }}
              </span>
            </el-breadcrumb-item>
          </el-breadcrumb>
        </div>

        <div data-tour="layout-header-right" class="flex items-center gap-3 shrink-0">
          <SlotMount name="header:right" />

          <!-- 语言切换器：后端配置仅 1 种语言时自动隐藏 -->
          <el-dropdown v-if="supportedLocales.length > 1" @command="setLocale">
            <el-button text size="small">{{ LOCALE_LABELS[currentLocale] || currentLocale }}</el-button>
            <template #dropdown>
              <el-dropdown-menu>
                <el-dropdown-item
                  v-for="loc in supportedLocales"
                  :key="loc"
                  :command="loc"
                  :disabled="loc === currentLocale"
                >
                  {{ LOCALE_LABELS[loc] || loc }}
                </el-dropdown-item>
              </el-dropdown-menu>
            </template>
          </el-dropdown>

          <el-dropdown>
            <span class="flex items-center gap-2 cursor-pointer text-sm text-slate-700">
              <el-avatar :size="28">{{ (auth.user?.nickname || auth.user?.username || 'U').slice(0, 1) }}</el-avatar>
              <span>{{ auth.user?.nickname || auth.user?.username }}</span>
            </span>
            <template #dropdown>
              <el-dropdown-menu>
                <el-dropdown-item @click="router.push('/profile')">
                  <el-icon><User /></el-icon>{{ t('layout.profile') }}
                </el-dropdown-item>
                <el-dropdown-item divided @click="handleLogout">
                  <el-icon><SwitchButton /></el-icon>{{ t('layout.logout') }}
                </el-dropdown-item>
              </el-dropdown-menu>
            </template>
          </el-dropdown>
        </div>
      </header>

      <div data-tour="layout-tabs">
        <TabsBar
          :tabs="tabs"
          :active-path="route.path"
          @select="onSelectTab"
          @refresh="onRefreshTab"
          @close="onCloseTab"
          @close-left="onCloseLeft"
          @close-right="onCloseRight"
          @close-others="onCloseOthers"
          @close-all="onCloseAll"
        />
      </div>

      <main class="flex-1 overflow-auto p-4">
        <router-view v-slot="{ Component, route: currentRoute }">
          <KeepAlive :include="cachedTabNames" :max="20">
            <component
              :is="getWrappedComponent(currentRoute)"
              :inner="Component"
              v-if="Component && isTrackableRoute(currentRoute)"
              :key="getRouteCacheKey(currentRoute)"
            />
          </KeepAlive>
          <component
            :is="Component"
            v-if="Component && !isTrackableRoute(currentRoute)"
            :key="currentRoute.fullPath"
          />
        </router-view>
      </main>
    </div>

    <SlotMount name="layout:overlay" />
  </div>
</template>
