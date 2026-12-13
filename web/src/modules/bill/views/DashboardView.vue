<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage } from 'element-plus'
import { Refresh, CircleCheck, WarningFilled, DataAnalysis, Checked } from '@element-plus/icons-vue'
import SlotMount from '@/kernel/components/SlotMount.vue'
import { useAuthStore } from '@/kernel/stores/auth'
import { formatDateTime } from '@/utils/time'
import { getDashboard, runReconcile, type DashboardSummary } from '../api'

const router = useRouter()
const auth = useAuthStore()

const loading = ref(false)
const reconciling = ref(false)
const data = ref<DashboardSummary | null>(null)

const invMod = computed(() => (data.value?.modules?.inv as Record<string, any>) || {})
const purMod = computed(() => (data.value?.modules?.pur as Record<string, any>) || {})
const salMod = computed(() => (data.value?.modules?.sal as Record<string, any>) || {})
const mfgMod = computed(() => (data.value?.modules?.mfg as Record<string, any>) || {})
const finMod = computed(() => (data.value?.modules?.fin as Record<string, any>) || {})

const latestRec = computed(() => data.value?.latestReconcile || null)

function fmtMoney(val: string | number | null | undefined, masked?: boolean): string {
  if (masked || val === null || val === undefined) return '***'
  const num = Number(val)
  if (Number.isNaN(num)) return String(val)
  return num.toLocaleString('zh-CN', { minimumFractionDigits: 2, maximumFractionDigits: 2 })
}

// 合并近 6 个月采购与销售趋势点用于 SVG 双柱图
const trendSeries = computed(() => {
  const purList: Array<{ month: string; amount: string | null }> = purMod.value.monthlyTrend || []
  const salList: Array<{ month: string; amount: string | null; profit: string | null }> =
    salMod.value.monthlyTrend || []
  const monthSet = new Set<string>()
  purList.forEach((p) => monthSet.add(p.month))
  salList.forEach((s) => monthSet.add(s.month))
  const months = Array.from(monthSet).sort()
  const purMap = new Map(purList.map((p) => [p.month, Number(p.amount ?? 0)]))
  const salMap = new Map(salList.map((s) => [s.month, Number(s.amount ?? 0)]))
  const profitMap = new Map(salList.map((s) => [s.month, Number(s.profit ?? 0)]))
  const rows = months.map((m) => ({
    month: m,
    pur: purMap.get(m) || 0,
    sal: salMap.get(m) || 0,
    profit: profitMap.get(m) || 0,
  }))
  const maxVal = Math.max(1, ...rows.flatMap((r) => [r.pur, r.sal]))
  return { rows, maxVal }
})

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

async function handleQuickReconcile() {
  reconciling.value = true
  try {
    const rep = await runReconcile()
    if (rep.status === 'passed') {
      ElMessage.success(`对账完成（${rep.runNo}）：全部 ${rep.totalChecks} 项不变式校验通过，0 差异`)
    } else {
      ElMessage.warning(`对账完成（${rep.runNo}）：发现 ${rep.diffCount} 项差异，请前往对账报告排查`)
    }
    await load()
  } catch (e: any) {
    ElMessage.error(e?.message || '执行对账失败')
  } finally {
    reconciling.value = false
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

      <el-card shadow="never" class="kpi-card cursor-pointer" @click="router.push('/inv/alert')">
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
        <div class="text-xs text-slate-500">本月采购额（含税）</div>
        <div class="text-2xl font-bold text-slate-800 mt-1 tabular-nums">
          ¥ {{ fmtMoney(purMod.monthAmount, purMod.priceMasked) }}
        </div>
        <div class="text-xs text-slate-400 mt-2 flex justify-between">
          <span>本月 {{ purMod.monthOrderCount ?? 0 }} 单</span>
          <span>待入库 {{ purMod.openReceiptPos ?? 0 }} 单</span>
        </div>
      </el-card>

      <el-card shadow="never" class="kpi-card cursor-pointer" @click="router.push('/sal/order')">
        <div class="text-xs text-slate-500">本月销售额 / 毛利率</div>
        <div class="text-2xl font-bold text-emerald-700 mt-1 tabular-nums">
          ¥ {{ fmtMoney(salMod.monthAmount, salMod.priceMasked) }}
        </div>
        <div class="text-xs text-slate-400 mt-2 flex justify-between">
          <span>毛利 ¥ {{ fmtMoney(salMod.monthProfit, salMod.marginMasked) }}</span>
          <span class="tabular-nums">
            {{ salMod.marginMasked ? '***' : `${salMod.monthMarginRate ?? '0.00'}%` }}
          </span>
        </div>
      </el-card>

      <el-card shadow="never" class="kpi-card cursor-pointer" @click="router.push('/inv/stock')">
        <div class="text-xs text-slate-500">库存资金占用</div>
        <div class="text-2xl font-bold text-indigo-700 mt-1 tabular-nums">
          ¥ {{ fmtMoney(invMod.totalValue, invMod.costMasked) }}
        </div>
        <div class="text-xs text-slate-400 mt-2 flex justify-between">
          <span>现存总量</span>
          <span class="tabular-nums">{{ invMod.totalQty ?? '0.00' }}</span>
        </div>
      </el-card>
    </div>

    <!-- 中区：采销趋势 + 生产财务概览 + 每日对账健康卡片 -->
    <div class="grid grid-cols-1 lg:grid-cols-3 gap-4">
      <!-- 左 2 列：采销趋势 + 财务/生产概览 -->
      <div class="lg:col-span-2 space-y-4">
        <el-card shadow="never">
          <template #header>
            <div class="flex items-center justify-between">
              <span class="font-medium text-slate-700">近 6 个月采销金额趋势</span>
              <div class="flex items-center gap-3 text-xs text-slate-500">
                <span class="inline-flex items-center gap-1">
                  <span class="w-2.5 h-2.5 rounded-sm bg-blue-500 inline-block" /> 采购额
                </span>
                <span class="inline-flex items-center gap-1">
                  <span class="w-2.5 h-2.5 rounded-sm bg-emerald-500 inline-block" /> 销售额
                </span>
              </div>
            </div>
          </template>
          <div v-if="trendSeries.rows.length > 0" class="w-full overflow-x-auto">
            <svg viewBox="0 0 600 190" class="w-full h-48">
              <line x1="40" y1="155" x2="580" y2="155" stroke="#e2e8f0" stroke-width="1" />
              <line x1="40" y1="90" x2="580" y2="90" stroke="#f1f5f9" stroke-dasharray="4 4" />
              <line x1="40" y1="25" x2="580" y2="25" stroke="#f1f5f9" stroke-dasharray="4 4" />
              <g
                v-for="(row, idx) in trendSeries.rows"
                :key="row.month"
                :transform="`translate(${55 + idx * (510 / Math.max(1, trendSeries.rows.length))}, 0)`"
              >
                <rect
                  :x="6"
                  :y="155 - (row.pur / trendSeries.maxVal) * 125"
                  width="18"
                  :height="Math.max(2, (row.pur / trendSeries.maxVal) * 125)"
                  rx="3"
                  fill="#3b82f6"
                />
                <rect
                  :x="28"
                  :y="155 - (row.sal / trendSeries.maxVal) * 125"
                  width="18"
                  :height="Math.max(2, (row.sal / trendSeries.maxVal) * 125)"
                  rx="3"
                  fill="#10b981"
                />
                <text x="26" y="174" text-anchor="middle" font-size="11" fill="#64748b">
                  {{ row.month }}
                </text>
              </g>
            </svg>
          </div>
          <el-empty v-else description="暂无近 6 个月已审核采销订单数据" :image-size="60" />
        </el-card>

        <div class="grid grid-cols-1 md:grid-cols-2 gap-4">
          <el-card shadow="never">
            <template #header>
              <span class="font-medium text-slate-700">财务往来概览</span>
            </template>
            <div class="space-y-3 text-sm">
              <div class="flex justify-between">
                <span class="text-slate-500">应收余额</span>
                <span class="font-semibold tabular-nums">¥ {{ fmtMoney(finMod.arBalance, finMod.arMasked) }}</span>
              </div>
              <div class="flex justify-between">
                <span class="text-slate-500">逾期应收</span>
                <span class="font-semibold text-red-600 tabular-nums">
                  ¥ {{ fmtMoney(finMod.arOverdue, finMod.arMasked) }}
                </span>
              </div>
              <el-divider class="!my-2" />
              <div class="flex justify-between">
                <span class="text-slate-500">应付余额</span>
                <span class="font-semibold tabular-nums">¥ {{ fmtMoney(finMod.apBalance, finMod.apMasked) }}</span>
              </div>
              <div class="flex justify-between">
                <span class="text-slate-500">逾期应付</span>
                <span class="font-semibold text-amber-600 tabular-nums">
                  ¥ {{ fmtMoney(finMod.apOverdue, finMod.apMasked) }}
                </span>
              </div>
            </div>
          </el-card>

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
                <span class="text-slate-500">平均齐套率</span>
                <span class="font-semibold text-blue-600 tabular-nums">{{ mfgMod.avgKittingPct ?? '0.00' }}%</span>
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

      <!-- 右 1 列：每日不变式对账卡片 + 活跃库存预警 -->
      <div class="space-y-4">
        <el-card shadow="never">
          <template #header>
            <div class="flex items-center justify-between">
              <span class="font-medium text-slate-700">每日不变式对账（I1~I10）</span>
              <el-button
                v-perm="'bill:reconcile:run'"
                type="primary"
                link
                size="small"
                :loading="reconciling"
                @click="handleQuickReconcile"
              >
                立即对账
              </el-button>
            </div>
          </template>
          <div v-if="latestRec" class="space-y-3">
            <div class="flex items-center gap-3">
              <el-icon
                :size="32"
                :class="latestRec.status === 'passed' ? 'text-emerald-500' : 'text-red-500'"
              >
                <CircleCheck v-if="latestRec.status === 'passed'" />
                <WarningFilled v-else />
              </el-icon>
              <div>
                <div class="font-semibold text-base">
                  {{ latestRec.status === 'passed' ? '全部通过 · 0 差异' : `发现 ${latestRec.diffCount} 项差异` }}
                </div>
                <div class="text-xs text-slate-500">
                  批次 {{ latestRec.runNo }} · 耗时 {{ latestRec.durationMs }} ms
                </div>
              </div>
            </div>
            <div class="text-xs text-slate-500 space-y-1">
              <div class="flex justify-between">
                <span>通过检查项</span>
                <span class="tabular-nums font-medium">{{ latestRec.passedChecks }} / {{ latestRec.totalChecks }}</span>
              </div>
              <div class="flex justify-between">
                <span>执行时间</span>
                <span>{{ formatDateTime(latestRec.startedAt) }}</span>
              </div>
            </div>
            <el-button class="w-full" size="small" @click="router.push('/bill/reconcile')">
              查看完整对账报告
            </el-button>
          </div>
          <div v-else class="text-center py-4 space-y-2">
            <div class="text-sm text-slate-400">尚未执行过对账校验</div>
            <el-button
              v-perm="'bill:reconcile:run'"
              type="primary"
              size="small"
              :loading="reconciling"
              @click="handleQuickReconcile"
            >
              立即执行首次对账
            </el-button>
          </div>
        </el-card>

        <el-card shadow="never">
          <template #header>
            <div class="flex items-center justify-between">
              <span class="font-medium text-slate-700">最新库存预警</span>
              <el-button type="primary" link size="small" @click="router.push('/inv/alert')">全部预警</el-button>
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

    <!-- 兼容其它模块注册到 dashboard:cards 的扩展卡片 -->
    <div class="grid grid-cols-1 md:grid-cols-2 gap-4">
      <SlotMount name="dashboard:cards" />
    </div>
  </div>
</template>
