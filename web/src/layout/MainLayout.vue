<script setup lang="ts">
import { computed, provide, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import SidebarMenuItem from './SidebarMenuItem.vue'
import TabsBar from './TabsBar.vue'
import ThemeSettingsDrawer from './ThemeSettingsDrawer.vue'
import { ElMessageBox } from 'element-plus'
import { Brush, Expand, Fold, HomeFilled, SwitchButton, User } from '@element-plus/icons-vue'
import { useAuthStore, type MenuNode } from '@/kernel/stores/auth'
import { useAppearanceStore } from '@/kernel/stores/appearance'
import { resetDynamicRoutes } from '@/kernel/router'
import { currentLocale, LOCALE_LABELS, resolveMenuTitle, setLocale, supportedLocales } from '@/kernel/i18n'
import AppLogo from '@/kernel/components/AppLogo.vue'
import SlotMount from '@/kernel/components/SlotMount.vue'
import { useResponsive } from '@/kernel/composables/useResponsive'
import {
  findMenuTrailWithPaths,
  TabActionsKey,
  useTabs,
  type BreadcrumbEntry,
  type TabItem,
} from '@/kernel/composables/useTabs'

const { t, te } = useI18n()
const route = useRoute()
const router = useRouter()
const auth = useAuthStore()
const appearance = useAppearanceStore()
const { isMobile, isTablet } = useResponsive()
const collapsed = ref(false)
const mobileMenuOpen = ref(false)
const themeDrawerOpen = ref(false)

watch(
  isTablet,
  (tablet) => {
    if (tablet) collapsed.value = true
  },
  { immediate: true },
)

watch(
  () => route.fullPath,
  () => {
    if (mobileMenuOpen.value) mobileMenuOpen.value = false
  },
)

function toggleMenu() {
  if (isMobile.value) {
    mobileMenuOpen.value = !mobileMenuOpen.value
  } else {
    collapsed.value = !collapsed.value
  }
}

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
    <!-- 桌面 / 平板固定侧边栏 -->
    <aside
      v-if="!isMobile"
      data-tour="layout-sidebar"
      class="ba-sidebar flex flex-col transition-all duration-200 shrink-0 select-none"
      :class="appearance.isLightSidebar ? 'border-r border-slate-200' : ''"
      :style="{
        width: collapsed ? '64px' : 'var(--ba-sidebar-width)',
        backgroundColor: 'var(--ba-sidebar-bg)',
        color: 'var(--ba-sidebar-text)',
      }"
    >
      <div
        class="flex items-center justify-center gap-2.5 h-14 font-bold tracking-wide px-3 truncate shrink-0"
        :class="appearance.isLightSidebar ? 'text-slate-800' : 'text-white'"
        :style="{ borderBottom: '1px solid var(--ba-sidebar-border)' }"
      >
        <AppLogo :size="28" />
        <span v-if="!collapsed" class="truncate text-base">{{ appearance.title }}</span>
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

    <!-- 移动端抽屉侧边栏 -->
    <el-drawer
      v-if="isMobile"
      v-model="mobileMenuOpen"
      direction="ltr"
      :size="240"
      :with-header="false"
      body-class="!p-0"
      append-to-body
    >
      <div
        class="ba-sidebar flex flex-col h-full select-none"
        :style="{
          backgroundColor: 'var(--ba-sidebar-bg)',
          color: 'var(--ba-sidebar-text)',
        }"
      >
        <div
          class="flex items-center gap-2.5 h-14 font-bold tracking-wide px-4 truncate shrink-0"
          :class="appearance.isLightSidebar ? 'text-slate-800' : 'text-white'"
          :style="{ borderBottom: '1px solid var(--ba-sidebar-border)' }"
        >
          <AppLogo :size="28" />
          <span class="truncate text-base">{{ appearance.title }}</span>
        </div>

        <el-scrollbar class="flex-1">
          <el-menu
            :default-active="activeSidebarPath"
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
      </div>
    </el-drawer>

    <div class="flex-1 flex flex-col min-w-0 overflow-hidden">
      <header
        class="flex items-center justify-between px-2.5 sm:px-4 border-b border-slate-200 shrink-0 gap-2"
        :style="{ height: 'var(--ba-header-height)', backgroundColor: 'var(--ba-header-bg)' }"
      >
        <div class="flex items-center gap-2 sm:gap-3 min-w-0">
          <el-button text class="!px-1.5" @click="toggleMenu">
            <el-icon :size="18"><Expand v-if="isMobile ? !mobileMenuOpen : collapsed" /><Fold v-else /></el-icon>
          </el-button>
          <span v-if="isMobile && breadcrumbs.length" class="text-sm font-medium text-slate-700 truncate">
            {{ breadcrumbs[breadcrumbs.length - 1].title }}
          </span>
          <el-breadcrumb v-else separator="/" class="truncate">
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

        <div data-tour="layout-header-right" class="ba-header-actions flex items-center gap-1 sm:gap-1.5 shrink-0">
          <SlotMount name="header:right" />

          <!-- 主题外观设置 -->
          <el-tooltip :content="t('layout.theme.title')" placement="bottom">
            <el-button text circle class="!w-8 !h-8 !p-0 !m-0" @click="themeDrawerOpen = true">
              <el-icon :size="17"><Brush /></el-icon>
            </el-button>
          </el-tooltip>

          <!-- 语言切换器：图标按钮，后端配置仅 1 种语言时自动隐藏 -->
          <el-dropdown v-if="supportedLocales.length > 1" trigger="click" @command="setLocale">
            <el-button
              text
              circle
              class="!w-8 !h-8 !p-0 !m-0"
              :title="`${t('layout.language')} (${LOCALE_LABELS[currentLocale] || currentLocale})`"
            >
              <svg
                width="17"
                height="17"
                viewBox="0 0 24 24"
                fill="none"
                stroke="currentColor"
                stroke-width="1.8"
                stroke-linecap="round"
                stroke-linejoin="round"
                aria-hidden="true"
              >
                <path d="m5 8 6 6" />
                <path d="m4 14 6-6 2-3" />
                <path d="M2 5h12" />
                <path d="M7 2h1" />
                <path d="m22 22-5-10-5 10" />
                <path d="M14 18h6" />
              </svg>
            </el-button>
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

          <el-dropdown class="ml-1 sm:ml-1.5">
            <span class="flex items-center gap-2 cursor-pointer text-sm text-slate-700">
              <el-avatar :size="28">{{ (auth.user?.nickname || auth.user?.username || 'U').slice(0, 1) }}</el-avatar>
              <span class="hidden sm:inline">{{ auth.user?.nickname || auth.user?.username }}</span>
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

      <main class="flex-1 overflow-auto p-2.5 sm:p-4">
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

    <ThemeSettingsDrawer v-model="themeDrawerOpen" />
    <SlotMount name="layout:overlay" />
  </div>
</template>
