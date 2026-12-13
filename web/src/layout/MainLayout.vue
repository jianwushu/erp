<script setup lang="ts">
import { computed, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import SidebarMenuItem from './SidebarMenuItem.vue'
import { ElMessageBox } from 'element-plus'
import { Expand, Fold, HomeFilled, SwitchButton, User } from '@element-plus/icons-vue'
import { useAuthStore, type MenuNode } from '@/kernel/stores/auth'
import { resetDynamicRoutes } from '@/kernel/router'
import { currentLocale, LOCALE_LABELS, resolveMenuTitle, setLocale, supportedLocales } from '@/kernel/i18n'
import SlotMount from '@/kernel/components/SlotMount.vue'
import { overrides } from '@/overrides'

const { t, te } = useI18n()
const route = useRoute()
const router = useRouter()
const auth = useAuthStore()
const collapsed = ref(false)

const visibleMenus = computed(() => filterVisible(auth.menus))

const pageTitle = computed(() => {
  const key = route.meta.i18nKey as string | undefined
  if (key && te(key)) return t(key)
  if (route.path === '/dashboard') return t('layout.dashboard')
  if (route.path === '/profile') return t('layout.profile')
  return (route.meta.title as string) || t('layout.dashboard')
})

function filterVisible(nodes: MenuNode[]): MenuNode[] {
  return nodes
    .filter((n) => n.visible && n.status === 1)
    .map((n) => ({
      ...n,
      children: n.children ? filterVisible(n.children) : undefined,
    }))
}

function joinPath(parent: string, child: string): string {
  if (child.startsWith('/')) return child
  return `${parent.replace(/\/$/, '')}/${child.replace(/^\//, '')}`
}

async function handleLogout() {
  try {
    await ElMessageBox.confirm(t('layout.logoutConfirm'), t('common.confirmTitle'), { type: 'warning' })
  } catch {
    return
  }
  await auth.logout()
  resetDynamicRoutes()
  router.replace('/login')
}
</script>

<template>
  <div class="flex h-screen w-screen overflow-hidden">
    <aside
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
          :default-active="route.path"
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
        <div class="flex items-center gap-3">
          <el-button text @click="collapsed = !collapsed">
            <el-icon :size="18"><Expand v-if="collapsed" /><Fold v-else /></el-icon>
          </el-button>
          <span class="text-sm font-medium text-slate-700">{{ pageTitle }}</span>
        </div>

        <div class="flex items-center gap-3">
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

      <main class="flex-1 overflow-auto p-4">
        <router-view />
      </main>
    </div>
  </div>
</template>
