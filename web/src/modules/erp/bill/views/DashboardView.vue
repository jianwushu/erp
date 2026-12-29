<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRouter } from 'vue-router'
import { ElMessage } from 'element-plus'
import { Refresh, DataAnalysis, Checked, Guide } from '@element-plus/icons-vue'
import { PageTour, usePageTour } from '@/erp-kit'
import { currentLocale } from '@/kernel/i18n'
import { useAuthStore } from '@/kernel/stores/auth'
import { formatDateTime } from '@/utils/time'
import { getDashboard, type DashboardSummary } from '@/modules/erp/bill/api'

const { t } = useI18n()
const router = useRouter()
const auth = useAuthStore()

const loading = ref(false)
const data = ref<DashboardSummary | null>(null)

const invMod = computed(() => (data.value?.modules?.inv as Record<string, any>) || {})
const purMod = computed(() => (data.value?.modules?.pur as Record<string, any>) || {})
const salMod = computed(() => (data.value?.modules?.sal as Record<string, any>) || {})
const mfgMod = computed(() => (data.value?.modules?.mfg as Record<string, any>) || {})

function fmtMoney(val: string | number | null | undefined, masked?: boolean): string {
  if (masked || val === null || val === undefined) return '-'
  const num = Number(val)
  if (Number.isNaN(num)) return String(val)
  return num.toLocaleString(currentLocale.value, { minimumFractionDigits: 2, maximumFractionDigits: 2 })
}

const alertTypeLabels = computed<Record<string, string>>(() => ({
  below_safety: t('bill.dashboard.alertBelowSafety'),
  below_min: t('bill.dashboard.alertBelowRop'),
  below_rop: t('bill.dashboard.alertBelowRop'),
  above_max: t('bill.dashboard.alertAboveMax'),
  near_expiry: t('bill.dashboard.alertNearExpiry'),
  expired: t('bill.dashboard.alertExpired'),
  slow_moving: t('bill.dashboard.alertSlowMoving'),
}))

async function load() {
  loading.value = true
  try {
    data.value = await getDashboard()
  } catch (e: any) {
    ElMessage.error(e?.message || t('bill.dashboard.loadFailed'))
  } finally {
    loading.value = false
  }
}

const quickActionsRef = ref<HTMLElement | null>(null)
const kpiGridRef = ref<HTMLElement | null>(null)
const overviewSectionRef = ref<HTMLElement | null>(null)

const dashboardTour = usePageTour({
  key: 'erp.dashboard',
  version: 1,
  autoStart: true,
  delay: 650,
  steps: () => [
    {
      target: '[data-tour="layout-sidebar"]',
      title: t('bill.dashboard.tourSidebarTitle'),
      description: t('bill.dashboard.tourSidebarDesc'),
      placement: 'right',
    },
    {
      target: '[data-tour="layout-tabs"]',
      title: t('bill.dashboard.tourTabsTitle'),
      description: t('bill.dashboard.tourTabsDesc'),
      placement: 'bottom',
    },
    {
      target: () => quickActionsRef.value,
      title: t('bill.dashboard.tourQuickTitle'),
      description: t('bill.dashboard.tourQuickDesc'),
      placement: 'bottom-end',
    },
    {
      target: () => kpiGridRef.value,
      title: t('bill.dashboard.tourKpiTitle'),
      description: t('bill.dashboard.tourKpiDesc'),
      placement: 'bottom',
    },
    {
      target: () => overviewSectionRef.value,
      title: t('bill.dashboard.tourOverviewTitle'),
      description: t('bill.dashboard.tourOverviewDesc'),
      placement: 'top',
    },
    {
      target: '[data-tour="layout-header-right"]',
      title: t('bill.dashboard.tourHeaderRightTitle'),
      description: t('bill.dashboard.tourHeaderRightDesc'),
      placement: 'bottom-end',
    },
  ],
})

onMounted(load)
</script>

<template>
  <div v-loading="loading" class="space-y-4">
    <!-- 顶部欢迎与快捷入口 -->
    <el-card shadow="never">
      <div class="flex flex-wrap items-center justify-between gap-3">
        <div>
          <div class="flex items-center gap-2">
            <el-icon class="text-blue-600" :size="20"><DataAnalysis /></el-icon>
            <h2 class="text-lg font-semibold text-slate-800">
              {{ t('bill.dashboard.welcomeTitle', { name: auth.user?.nickname || auth.user?.username || '' }) }}
            </h2>
          </div>
          <p class="text-xs text-slate-500 mt-1">
            {{ t('bill.dashboard.updatedAt', { time: formatDateTime(data?.generatedAt) }) }}
            <span v-if="data?.deadOutbox" class="ml-3 text-red-500 font-medium">
              {{ t('bill.dashboard.deadOutboxAlert', { count: data.deadOutbox }) }}
            </span>
          </p>
        </div>
        <div ref="quickActionsRef" class="flex flex-wrap items-center gap-2">
          <el-button size="small" @click="router.push('/inv/stock')">{{ t('bill.dashboard.quickStock') }}</el-button>
          <el-button size="small" @click="router.push('/pur/order')">{{ t('bill.dashboard.quickPurOrder') }}</el-button>
          <el-button size="small" @click="router.push('/sal/order')">{{ t('bill.dashboard.quickSalOrder') }}</el-button>
          <el-button size="small" @click="router.push('/mfg/order')">{{ t('bill.dashboard.quickMfgOrder') }}</el-button>
          <el-button size="small" type="primary" plain :icon="Checked" @click="router.push('/bill/reconcile')">
            {{ t('bill.dashboard.quickReconcile') }}
          </el-button>
          <el-button size="small" :icon="Refresh" :loading="loading" @click="load">{{ t('bill.common.refresh') }}</el-button>
          <el-button size="small" :icon="Guide" @click="dashboardTour.start()">{{ t('common.pageGuide') }}</el-button>
        </div>
      </div>
    </el-card>

    <!-- 6 张核心 KPI 卡片 -->
    <div ref="kpiGridRef" class="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-6 gap-4">
      <el-card shadow="never" class="kpi-card">
        <div class="text-xs text-slate-500">{{ t('bill.dashboard.kpiPendingBills') }}</div>
        <div class="text-2xl font-bold text-slate-800 mt-1 tabular-nums">
          {{ data?.totalPending ?? 0 }}
        </div>
        <div class="text-xs text-slate-400 mt-2 flex justify-between">
          <span>{{ t('bill.dashboard.kpiDeadOutbox') }}</span>
          <span :class="(data?.deadOutbox ?? 0) > 0 ? 'text-red-500 font-medium' : ''">
            {{ data?.deadOutbox ?? 0 }}
          </span>
        </div>
      </el-card>

      <el-card shadow="never" class="kpi-card cursor-pointer" @click="router.push('/inv/stock')">
        <div class="text-xs text-slate-500">{{ t('bill.dashboard.kpiActiveAlerts') }}</div>
        <div
          class="text-2xl font-bold mt-1 tabular-nums"
          :class="(invMod.activeAlertCount ?? 0) > 0 ? 'text-amber-600' : 'text-emerald-600'"
        >
          {{ invMod.activeAlertCount ?? 0 }}
        </div>
        <div class="text-xs text-slate-400 mt-2 flex justify-between">
          <span>{{ t('bill.dashboard.kpiInStockSku') }}</span>
          <span class="tabular-nums">{{ invMod.skuCount ?? 0 }}</span>
        </div>
      </el-card>

      <el-card shadow="never" class="kpi-card cursor-pointer" @click="router.push('/workspace/ai-drafts')">
        <div class="text-xs text-slate-500">{{ t('bill.dashboard.kpiPendingAiDrafts') }}</div>
        <div class="text-2xl font-bold text-blue-600 mt-1 tabular-nums">
          {{ data?.totalAiDrafts ?? 0 }}
        </div>
        <div class="text-xs text-slate-400 mt-2">{{ t('bill.dashboard.kpiAiDraftsHint') }}</div>
      </el-card>

      <el-card shadow="never" class="kpi-card cursor-pointer" @click="router.push('/pur/order')">
        <div class="text-xs text-slate-500">{{ purMod.priceMasked ? t('bill.dashboard.kpiMonthPurOrders') : t('bill.dashboard.kpiMonthPurAmount') }}</div>
        <div v-if="!purMod.priceMasked" class="text-2xl font-bold text-slate-800 mt-1 tabular-nums">
          ¥ {{ fmtMoney(purMod.monthAmount, purMod.priceMasked) }}
        </div>
        <div v-else class="text-2xl font-bold text-slate-800 mt-1 tabular-nums">
          {{ t('bill.dashboard.orderCountUnit', { count: purMod.monthOrderCount ?? 0 }) }}
        </div>
        <div class="text-xs text-slate-400 mt-2 flex justify-between">
          <span>{{ t('bill.dashboard.kpiMonthCount', { count: purMod.monthOrderCount ?? 0 }) }}</span>
          <span>{{ t('bill.dashboard.kpiOpenReceiptPos', { count: purMod.openReceiptPos ?? 0 }) }}</span>
        </div>
      </el-card>

      <el-card
        v-if="!salMod.priceMasked || !salMod.marginMasked"
        shadow="never"
        class="kpi-card cursor-pointer"
        @click="router.push('/sal/order')"
      >
        <div class="text-xs text-slate-500">
          {{ !salMod.priceMasked && !salMod.marginMasked ? t('bill.dashboard.kpiMonthSalAndMargin') : !salMod.priceMasked ? t('bill.dashboard.kpiMonthSalAmount') : t('bill.dashboard.kpiMonthMarginRate') }}
        </div>
        <div v-if="!salMod.priceMasked" class="text-2xl font-bold text-emerald-700 mt-1 tabular-nums">
          ¥ {{ fmtMoney(salMod.monthAmount, salMod.priceMasked) }}
        </div>
        <div v-else-if="!salMod.marginMasked" class="text-2xl font-bold text-emerald-700 mt-1 tabular-nums">
          {{ salMod.monthMarginRate ?? '0.00' }}%
        </div>
        <div v-if="!salMod.marginMasked" class="text-xs text-slate-400 mt-2 flex justify-between">
          <span>{{ t('bill.dashboard.kpiMarginExclTax', { amount: fmtMoney(salMod.monthProfit, salMod.marginMasked) }) }}</span>
          <span class="tabular-nums">{{ salMod.monthMarginRate ?? '0.00' }}%</span>
        </div>
      </el-card>

      <el-card shadow="never" class="kpi-card cursor-pointer" @click="router.push('/inv/stock')">
        <div class="text-xs text-slate-500">{{ invMod.costMasked ? t('bill.dashboard.kpiStockTotalQty') : t('bill.dashboard.kpiStockValue') }}</div>
        <div v-if="!invMod.costMasked" class="text-2xl font-bold text-indigo-700 mt-1 tabular-nums">
          ¥ {{ fmtMoney(invMod.totalValue, invMod.costMasked) }}
        </div>
        <div v-else class="text-2xl font-bold text-indigo-700 mt-1 tabular-nums">
          {{ invMod.totalQty ?? '0.00' }}
        </div>
        <div class="text-xs text-slate-400 mt-2 flex justify-between">
          <span>{{ t('bill.dashboard.kpiOnHandQty') }}</span>
          <span class="tabular-nums">{{ invMod.totalQty ?? '0.00' }}</span>
        </div>
      </el-card>
    </div>

    <!-- 中区：生产财务概览 + 库存预警 -->
    <div ref="overviewSectionRef" class="grid grid-cols-1 lg:grid-cols-3 gap-4">
      <!-- 左 2 列：生产概览 -->
      <div class="lg:col-span-2 space-y-4">
        <div class="grid grid-cols-1 gap-4">
          <el-card shadow="never">
            <template #header>
              <span class="font-medium text-slate-700">{{ t('bill.dashboard.mfgOverviewTitle') }}</span>
            </template>
            <div class="space-y-3 text-sm">
              <div class="flex justify-between">
                <span class="text-slate-500">{{ t('bill.dashboard.wipOrderCount') }}</span>
                <span class="font-semibold tabular-nums">{{ mfgMod.wipOrderCount ?? 0 }}</span>
              </div>
              <div class="flex justify-between">
                <span class="text-slate-500">{{ t('bill.dashboard.openShortages') }}</span>
                <span
                  class="font-semibold tabular-nums"
                  :class="(mfgMod.openShortages ?? 0) > 0 ? 'text-red-600' : 'text-emerald-600'"
                >
                  {{ mfgMod.openShortages ?? 0 }}
                </span>
              </div>
              <div class="flex justify-between">
                <span class="text-slate-500">{{ t('bill.dashboard.openOutboundSos') }}</span>
                <span class="font-semibold tabular-nums">{{ salMod.openOutboundSos ?? 0 }}</span>
              </div>
            </div>
          </el-card>
        </div>
      </div>

      <!-- 右 1 列：活跃库存预警 -->
      <div class="space-y-4">
        <el-card shadow="never">
          <template #header>
            <div class="flex items-center justify-between">
              <span class="font-medium text-slate-700">{{ t('bill.dashboard.latestAlertsTitle') }}</span>
              <el-button type="primary" link size="small" @click="router.push('/inv/alert')">{{ t('inv.menu.alert') }}</el-button>
            </div>
          </template>
          <div v-if="(invMod.recentAlerts || []).length > 0" class="space-y-2.5">
            <div
              v-for="al in invMod.recentAlerts"
              :key="al.id"
              class="p-2 rounded bg-slate-50 border border-slate-100 text-xs"
            >
              <div class="flex items-center justify-between mb-1">
                <el-tag size="small" :type="al.level === 'urgent' || al.level === 'critical' ? 'danger' : 'warning'">
                  {{ alertTypeLabels[al.alertType] || al.alertType }}
                </el-tag>
                <span class="text-slate-400">{{ formatDateTime(al.firstRaisedAt) }}</span>
              </div>
              <div class="text-slate-700 truncate" :title="al.message">{{ al.message }}</div>
            </div>
          </div>
          <el-empty v-else :description="t('bill.dashboard.noActiveAlerts')" :image-size="50" />
        </el-card>
      </div>
    </div>

    <!-- 最近单据活动 -->
    <el-card shadow="never">
      <template #header>
        <span class="font-medium text-slate-700">{{ t('bill.dashboard.recentLogsTitle') }}</span>
      </template>
      <el-table :data="data?.recentLogs || []" size="small" stripe>
        <el-table-column prop="billType" :label="t('bill.dashboard.colBillType')" width="150" />
        <el-table-column prop="billNo" :label="t('bill.dashboard.colBillNo')" width="180" />
        <el-table-column prop="action" :label="t('bill.dashboard.colAction')" width="110" />
        <el-table-column :label="t('bill.dashboard.colStatusChange')" width="160">
          <template #default="{ row }">
            <span>{{ row.fromStatus || '-' }} → {{ row.toStatus || '-' }}</span>
          </template>
        </el-table-column>
        <el-table-column prop="sourceChannel" :label="t('bill.dashboard.colChannel')" width="100" />
        <el-table-column prop="operatorName" :label="t('bill.dashboard.colOperator')" width="120" />
        <el-table-column prop="comment" :label="t('bill.common.remark')" min-width="180" show-overflow-tooltip />
        <el-table-column :label="t('bill.dashboard.colTime')" width="170">
          <template #default="{ row }">{{ formatDateTime(row.createdAt) }}</template>
        </el-table-column>
      </el-table>
    </el-card>

    <PageTour
      v-model="dashboardTour.open.value"
      :steps="dashboardTour.resolvedSteps.value"
      @finish="dashboardTour.handleFinish"
      @close="dashboardTour.handleClose"
    />
  </div>
</template>
