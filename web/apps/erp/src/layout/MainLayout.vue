<script setup lang="ts">
import { onMounted, computed } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { AppTour, useTour } from '@erp/admin-kit'
import { useAuthStore } from '@/stores/auth'
import { api } from '@/api'
import { ERP_TOUR_SCENARIOS } from '@/tours/scenarios'

const route = useRoute()
const router = useRouter()
const authStore = useAuthStore()
const { startScenario, isCompleted } = useTour(router)

const activeMenu = computed(() => route.path)

onMounted(async () => {
  if (!authStore.profileLoaded) {
    try {
      const me = await api.me()
      if (me) {
        authStore.setProfile(me.permissions || [], me.fieldPerms, me.menus || [])
      }
    } catch {
      // 401 已由拦截器处理
    }
  }
  // 首次登录自动播放 3 分钟快速上手引导（仅一次，可随时跳过）
  if (!isCompleted('quick-start') && route.path === '/dashboard') {
    setTimeout(() => startScenario(ERP_TOUR_SCENARIOS[0]), 600)
  }
})

function handleLogout() {
  authStore.logout()
  router.push('/login')
}
</script>

<template>
  <div class="h-screen flex overflow-hidden bg-slate-50">
    <!-- 左侧导航栏 -->
    <aside class="w-56 bg-slate-900 text-slate-100 flex flex-col shrink-0">
      <div class="h-14 flex items-center px-4 border-b border-slate-800 gap-2">
        <span class="w-7 h-7 rounded bg-blue-600 flex items-center justify-center font-bold text-white text-sm">E</span>
        <div class="truncate">
          <div class="font-semibold text-sm leading-tight">轻量供应链 ERP</div>
          <div class="text-[11px] text-slate-400 truncate">{{ authStore.tenantName || authStore.tenantCode }}</div>
        </div>
      </div>

      <el-scrollbar class="flex-1">
        <el-menu
          :default-active="activeMenu"
          router
          background-color="#0f172a"
          text-color="#cbd5e1"
          active-text-color="#60a5fa"
          class="!border-r-0"
        >
          <el-menu-item index="/dashboard">
            <el-icon><Odometer /></el-icon>
            <span>供应链驾驶舱</span>
          </el-menu-item>

          <el-sub-menu v-if="authStore.hasAnyPerm(['scm:item:list', 'scm:partner:list', 'scm:warehouse:list'])" index="master">
            <template #title>
              <el-icon><Box /></el-icon>
              <span>基础资料中心</span>
            </template>
            <el-menu-item v-if="authStore.hasPerm('scm:item:list')" index="/scm/master/items">物料 / SKU 档案</el-menu-item>
            <el-menu-item v-if="authStore.hasPerm('scm:partner:list')" index="/scm/master/partners">供应商与客户</el-menu-item>
            <el-menu-item v-if="authStore.hasPerm('scm:warehouse:list')" index="/scm/master/warehouses">仓库与库位</el-menu-item>
          </el-sub-menu>

          <el-sub-menu v-if="authStore.hasPerm('scm:po:list')" index="purchase">
            <template #title>
              <el-icon><ShoppingCart /></el-icon>
              <span>采购管理</span>
            </template>
            <el-menu-item index="/scm/pur/orders">采购订单与收货</el-menu-item>
          </el-sub-menu>

          <el-sub-menu v-if="authStore.hasAnyPerm(['scm:so:list', 'scm:shipment:list'])" index="sales">
            <template #title>
              <el-icon><Sell /></el-icon>
              <span>销售与发货</span>
            </template>
            <el-menu-item v-if="authStore.hasPerm('scm:so:list')" index="/scm/sal/orders">销售订单与出库</el-menu-item>
            <el-menu-item v-if="authStore.hasPerm('scm:shipment:list')" index="/scm/sal/shipments">发货物流与退货</el-menu-item>
          </el-sub-menu>

          <el-sub-menu v-if="authStore.hasAnyPerm(['scm:inv:stock', 'scm:inv:ops', 'scm:inv:ledger'])" index="inventory">
            <template #title>
              <el-icon><Files /></el-icon>
              <span>库存业务核心</span>
            </template>
            <el-menu-item v-if="authStore.hasPerm('scm:inv:stock')" index="/scm/inv/stocks">实时库存（四维）</el-menu-item>
            <el-menu-item v-if="authStore.hasPerm('scm:inv:ops')" index="/scm/inv/ops">调拨 / 盘点 / 追溯</el-menu-item>
            <el-menu-item v-if="authStore.hasPerm('scm:inv:ledger')" index="/scm/inv/ledgers">不可变库存流水</el-menu-item>
          </el-sub-menu>

          <el-menu-item v-if="authStore.hasPerm('scm:mfg:list')" index="/scm/mfg">
            <el-icon><Tools /></el-icon>
            <span>BOM 与轻量生产</span>
          </el-menu-item>

          <el-menu-item v-if="authStore.hasPerm('scm:report:view')" index="/scm/reports">
            <el-icon><DataAnalysis /></el-icon>
            <span>收发存报表与预警</span>
          </el-menu-item>

          <el-sub-menu v-if="authStore.hasAnyPerm(['sys:rbac:manage', 'sys:coderule:list', 'plat:tenant:manage'])" index="sys">
            <template #title>
              <el-icon><Setting /></el-icon>
              <span>系统与权限管理</span>
            </template>
            <el-menu-item v-if="authStore.hasPerm('sys:rbac:manage')" index="/sys/rbac">权限管理（用户/角色/菜单/部门）</el-menu-item>
            <el-menu-item v-if="authStore.hasPerm('sys:coderule:list')" index="/sys/settings">单据编码规则</el-menu-item>
            <el-menu-item v-if="authStore.hasPerm('plat:tenant:manage')" index="/sys/tenants">多租户运营管理</el-menu-item>
          </el-sub-menu>
        </el-menu>
      </el-scrollbar>
    </aside>

    <!-- 右侧主内容区 -->
    <div class="flex-1 flex flex-col min-w-0">
      <header class="h-14 bg-white border-b border-slate-200 px-5 flex items-center justify-between shrink-0">
        <div class="flex items-center gap-3">
          <span class="font-medium text-slate-700">{{ route.meta.title || '工作台' }}</span>
          <el-tag size="small" type="info" effect="plain">租户: {{ authStore.tenantCode }}</el-tag>
        </div>

        <div class="flex items-center gap-3">
          <!-- 全局漫游引导入口（随时重放演示，告别 Odoo 迷失感） -->
          <el-dropdown trigger="click">
            <el-button data-tour="topbar-tour-btn" type="primary" plain>
              <el-icon class="mr-1"><QuestionFilled /></el-icon>
              操作引导
            </el-button>
            <template #dropdown>
              <el-dropdown-menu>
                <el-dropdown-item
                  v-for="sc in ERP_TOUR_SCENARIOS"
                  :key="sc.id"
                  @click="startScenario(sc)"
                >
                  <div>
                    <div class="font-medium text-slate-800">{{ sc.name }}</div>
                    <div class="text-xs text-slate-400">{{ sc.description }}</div>
                  </div>
                </el-dropdown-item>
              </el-dropdown-menu>
            </template>
          </el-dropdown>

          <el-dropdown trigger="click">
            <span class="cursor-pointer text-sm text-slate-700 flex items-center gap-1">
              <el-icon><User /></el-icon>
              {{ authStore.nickname || authStore.username }}
            </span>
            <template #dropdown>
              <el-dropdown-menu>
                <el-dropdown-item @click="handleLogout">退出登录</el-dropdown-item>
              </el-dropdown-menu>
            </template>
          </el-dropdown>
        </div>
      </header>

      <main class="flex-1 overflow-auto p-4">
        <router-view />
      </main>
    </div>

    <!-- 全局跨页漫游引导组件 -->
    <AppTour />
  </div>
</template>
