<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage } from 'element-plus'
import { Refresh, DataAnalysis, Checked } from '@element-plus/icons-vue'
import { useAuthStore } from '@/kernel/stores/auth'
import { formatDateTime } from '@/utils/time'
import { getDashboard, type DashboardSummary } from '../api'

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
  return num.toLocaleString('zh-CN', { minimumFractionDigits: 2, maximumFractionDigits: 2 })
}

const alertTypeLabels: Record<string, string> = {
  below_safety: '低于安全库存',
  below_rop: '低于再订货点',
  above_max: '超储预警',
  near_expiry: '近效期',
  expired: '已过期',
  slow_moving: '呆滞库存',
}

async function load() {
  loading.value = true
  try {
    data.value = await getDashboard()
  } catch (e: any) {
    ElMessage.error(e?.message || '加载驾驶舱数据失败')
  } finally {
    loading.value = false
  }
}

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
              供应链驾驶舱 · 欢迎回来，{{ auth.user?.nickname || auth.user?.username }}
            </h2>
          </div>
          <p class="text-xs text-slate-500 mt-1">
            数据更新时间：{{ formatDateTime(data?.generatedAt) }}
            <span v-if="data?.deadOutbox" class="ml-3 text-red-500 font-medium">
              存在 {{ data.deadOutbox }} 条可靠事件死信待处理
            </span>
          </p>
        </div>
        <div class="flex flex-wrap items-center gap-2">
          <el-button size="small" @click="router.push('/inv/stock')">实时库存</el-button>
          <el-button size="small" @click="router.push('/pur/order')">采购订单</el-button>
          <el-button size="small" @click="router.push('/sal/order')">销售订单</el-button>
          <el-button size="small" @click="router.push('/mfg/order')">生产订单</el-button>
          <el-button size="small" type="primary" plain :icon="Checked" @click="router.push('/bill/reconcile')">
            每日对账报告
          </el-button>
          <el-button size="small" :icon="Refresh" :loading="loading" @click="load">刷新</el-button>
        </div>
      </div>
    </el-card>

    <!-- 6 张核心 KPI 卡片 -->
    <div class="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-6 gap-4">
      <el-card shadow="never" class="kpi-card">
        <div class="text-xs text-slate-500">待审批单据</div>
        <div class="text-2xl font-bold text-slate-800 mt-1 tabular-nums">
          {{ data?.totalPending ?? 0 }}
        </div>
        <div class="text-xs text-slate-400 mt-2 flex justify-between">
          <span>死信事件</span>
          <span :class="(data?.deadOutbox ?? 0) > 0 ? 'text-red-500 font-medium' : ''">
            {{ data?.deadOutbox ?? 0 }}
          </span>
        </div>
      </el-card>

      <el-card shadow="never" class="kpi-card cursor-pointer" @click="router.push('/inv/stock')">
        <div class="text-xs text-slate-500">活跃库存预警</div>
        <div
          class="text-2xl font-bold mt-1 tabular-nums"
          :class="(invMod.activeAlertCount ?? 0) > 0 ? 'text-amber-600' : 'text-emerald-600'"
        >
          {{ invMod.activeAlertCount ?? 0 }}
        </div>
        <div class="text-xs text-slate-400 mt-2 flex justify-between">
          <span>在库 SKU</span>
          <span class="tabular-nums">{{ invMod.skuCount ?? 0 }}</span>
        </div>
      </el-card>

      <el-card shadow="never" class="kpi-card cursor-pointer" @click="router.push('/workspace/ai-drafts')">
        <div class="text-xs text-slate-500">待确认 AI 草稿</div>
        <div class="text-2xl font-bold text-blue-600 mt-1 tabular-nums">
          {{ data?.totalAiDrafts ?? 0 }}
        </div>
        <div class="text-xs text-slate-400 mt-2">点击前往 AI 草稿箱人工确认</div>
      </el-card>

      <el-card shadow="never" class="kpi-card cursor-pointer" @click="router.push('/pur/order')">
        <div class="text-xs text-slate-500">{{ purMod.priceMasked ? '本月采购单据' : '本月采购额（含税）' }}</div>
        <div v-if="!purMod.priceMasked" class="text-2xl font-bold text-slate-800 mt-1 tabular-nums">
          ¥ {{ fmtMoney(purMod.monthAmount, purMod.priceMasked) }}
        </div>
        <div v-else class="text-2xl font-bold text-slate-800 mt-1 tabular-nums">
          {{ purMod.monthOrderCount ?? 0 }} 单
        </div>
        <div class="text-xs text-slate-400 mt-2 flex justify-between">
          <span>本月 {{ purMod.monthOrderCount ?? 0 }} 单</span>
          <span>待入库 {{ purMod.openReceiptPos ?? 0 }} 单</span>
        </div>
      </el-card>

      <el-card
        v-if="!salMod.priceMasked || !salMod.marginMasked"
        shadow="never"
        class="kpi-card cursor-pointer"
        @click="router.push('/sal/order')"
      >
        <div class="text-xs text-slate-500">
          {{ !salMod.priceMasked && !salMod.marginMasked ? '本月销售额(含税) / 毛利率' : !salMod.priceMasked ? '本月销售额（含税）' : '本月毛利率' }}
        </div>
        <div v-if="!salMod.priceMasked" class="text-2xl font-bold text-emerald-700 mt-1 tabular-nums">
          ¥ {{ fmtMoney(salMod.monthAmount, salMod.priceMasked) }}
        </div>
        <div v-else-if="!salMod.marginMasked" class="text-2xl font-bold text-emerald-700 mt-1 tabular-nums">
          {{ salMod.monthMarginRate ?? '0.00' }}%
        </div>
        <div v-if="!salMod.marginMasked" class="text-xs text-slate-400 mt-2 flex justify-between">
          <span>毛利(未税) ¥ {{ fmtMoney(salMod.monthProfit, salMod.marginMasked) }}</span>
          <span class="tabular-nums">{{ salMod.monthMarginRate ?? '0.00' }}%</span>
        </div>
      </el-card>

      <el-card shadow="never" class="kpi-card cursor-pointer" @click="router.push('/inv/stock')">
        <div class="text-xs text-slate-500">{{ invMod.costMasked ? '库存现存总量' : '库存资金占用' }}</div>
        <div v-if="!invMod.costMasked" class="text-2xl font-bold text-indigo-700 mt-1 tabular-nums">
          ¥ {{ fmtMoney(invMod.totalValue, invMod.costMasked) }}
        </div>
        <div v-else class="text-2xl font-bold text-indigo-700 mt-1 tabular-nums">
          {{ invMod.totalQty ?? '0.00' }}
        </div>
        <div class="text-xs text-slate-400 mt-2 flex justify-between">
          <span>现存总量</span>
          <span class="tabular-nums">{{ invMod.totalQty ?? '0.00' }}</span>
        </div>
      </el-card>
    </div>

    <!-- 中区：生产财务概览 + 库存预警 -->
    <div class="grid grid-cols-1 lg:grid-cols-3 gap-4">
      <!-- 左 2 列：生产概览 -->
      <div class="lg:col-span-2 space-y-4">
        <div class="grid grid-cols-1 gap-4">
          <el-card shadow="never">
            <template #header>
              <span class="font-medium text-slate-700">生产执行概览</span>
            </template>
            <div class="space-y-3 text-sm">
              <div class="flex justify-between">
                <span class="text-slate-500">在制工单数</span>
                <span class="font-semibold tabular-nums">{{ mfgMod.wipOrderCount ?? 0 }}</span>
              </div>
              <div class="flex justify-between">
                <span class="text-slate-500">未处理缺料项</span>
                <span
                  class="font-semibold tabular-nums"
                  :class="(mfgMod.openShortages ?? 0) > 0 ? 'text-red-600' : 'text-emerald-600'"
                >
                  {{ mfgMod.openShortages ?? 0 }}
                </span>
              </div>
              <div class="flex justify-between">
                <span class="text-slate-500">待出库销售订单</span>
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
              <span class="font-medium text-slate-700">最新库存预警</span>
              <el-button type="primary" link size="small" @click="router.push('/inv/stock')">实时库存</el-button>
            </div>
          </template>
          <div v-if="(invMod.recentAlerts || []).length > 0" class="space-y-2.5">
            <div
              v-for="al in invMod.recentAlerts"
              :key="al.id"
              class="p-2 rounded bg-slate-50 border border-slate-100 text-xs"
            >
              <div class="flex items-center justify-between mb-1">
                <el-tag size="small" :type="al.level === 'critical' ? 'danger' : 'warning'">
                  {{ alertTypeLabels[al.alertType] || al.alertType }}
                </el-tag>
                <span class="text-slate-400">{{ formatDateTime(al.firstRaisedAt) }}</span>
              </div>
              <div class="text-slate-700 truncate" :title="al.message">{{ al.message }}</div>
            </div>
          </div>
          <el-empty v-else description="当前无活跃库存预警" :image-size="50" />
        </el-card>
      </div>
    </div>

    <!-- 最近单据活动 -->
    <el-card shadow="never">
      <template #header>
        <span class="font-medium text-slate-700">最近单据操作动态</span>
      </template>
      <el-table :data="data?.recentLogs || []" size="small" stripe>
        <el-table-column prop="billType" label="单据类型" width="150" />
        <el-table-column prop="billNo" label="单据编号" width="180" />
        <el-table-column prop="action" label="动作" width="110" />
        <el-table-column label="状态变化" width="160">
          <template #default="{ row }">
            <span>{{ row.fromStatus || '-' }} → {{ row.toStatus || '-' }}</span>
          </template>
        </el-table-column>
        <el-table-column prop="sourceChannel" label="渠道" width="100" />
        <el-table-column prop="operatorName" label="操作人" width="120" />
        <el-table-column prop="comment" label="备注" min-width="180" show-overflow-tooltip />
        <el-table-column label="时间" width="170">
          <template #default="{ row }">{{ formatDateTime(row.createdAt) }}</template>
        </el-table-column>
      </el-table>
    </el-card>
  </div>
</template>
