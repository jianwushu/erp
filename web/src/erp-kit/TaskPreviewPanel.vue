<script setup lang="ts">
import { computed, onUnmounted, ref, watch } from 'vue'
import { useFieldPerm } from './useFieldPerm'

export interface TaskPreviewAlert {
  level: 'info' | 'warning' | 'error'
  message: string
}

export interface TaskPreviewData {
  // 采购指标
  totalAmount?: string | null
  totalTax?: string | null
  totalWithTax?: string | null
  extraFee?: string | null
  savingVsAvg?: string | null
  gapVsLowest?: string | null

  // 销售指标
  revenue?: string | null
  taxAmount?: string | null
  revenueWithTax?: string | null
  estCost?: string | null
  estGrossProfit?: string | null
  estGrossMargin?: string | null
  creditUsed?: string | null
  creditLimit?: string | null
  creditExceeded?: boolean

  // 生产/计划指标
  materialCost?: string | null
  materialCostWithTax?: string | null
  laborAndOverhead?: string | null
  estUnitCost?: string | null
  kittingRate?: string | null
  estDeliveryDate?: string | null

  // 通用诊断预警
  costBasis?: string
  alerts?: TaskPreviewAlert[]
}

const props = withDefaults(
  defineProps<{
    mode: 'purchase' | 'sales' | 'mfg'
    data?: TaskPreviewData | null
    /** 当传入 payload 与 fetcher 时，自动 300ms 防抖拉取实时测算结果 */
    payload?: unknown
    fetcher?: (payload: any) => Promise<TaskPreviewData>
    debounceMs?: number
    currencySymbol?: string
    showCostBasisSwitch?: boolean
  }>(),
  {
    data: null,
    payload: undefined,
    fetcher: undefined,
    debounceMs: 300,
    currencySymbol: '¥',
    showCostBasisSwitch: false,
  },
)

const emit = defineEmits<{
  (e: 'update:costBasis', basis: string): void
  (e: 'loaded', data: TaskPreviewData): void
}>()

const { canViewPurPrice, canViewSalPrice, canViewInvCost, canViewMargin } = useFieldPerm()

const loading = ref(false)
const fetchedData = ref<TaskPreviewData | null>(null)
const selectedBasis = ref(props.data?.costBasis || 'avg')
let timer: ReturnType<typeof setTimeout> | null = null

const viewData = computed<TaskPreviewData>(() => fetchedData.value || props.data || {})

function scheduleFetch() {
  if (!props.fetcher) return
  if (timer) clearTimeout(timer)
  timer = setTimeout(async () => {
    if (!props.fetcher) return
    loading.value = true
    try {
      const res = await props.fetcher(props.payload)
      fetchedData.value = res
      emit('loaded', res)
    } finally {
      loading.value = false
    }
  }, props.debounceMs)
}

watch(
  () => props.payload,
  () => {
    if (props.fetcher) scheduleFetch()
  },
  { deep: true },
)

onUnmounted(() => {
  if (timer) clearTimeout(timer)
})

function numClass(val?: string | null) {
  const n = Number(val)
  if (!Number.isFinite(n) || n === 0) return 'text-gray-800'
  return n > 0 ? 'text-emerald-600' : 'text-red-600'
}
</script>

<template>
  <div v-loading="loading" class="erp-task-preview space-y-3 text-sm">
    <!-- 成本口径切换（销售/生产模式可选） -->
    <div v-if="showCostBasisSwitch && canViewInvCost" class="flex items-center justify-between gap-2">
      <span class="text-xs text-gray-500">成本口径</span>
      <el-select
        v-model="selectedBasis"
        size="small"
        style="width: 145px"
        @change="emit('update:costBasis', selectedBasis)"
      >
        <el-option label="移动平均成本" value="avg" />
        <el-option label="最近采购价" value="latest_pur" />
        <el-option label="采购价目表" value="price_list" />
        <el-option label="标准成本" value="standard" />
        <el-option label="BOM 卷算" value="bom_rollup" />
      </el-select>
    </div>

    <!-- 采购任务预览（花多少钱） -->
    <template v-if="mode === 'purchase'">
      <template v-if="canViewPurPrice">
        <div class="rounded-lg bg-blue-50 p-3">
          <div class="text-xs text-blue-600">预计总花费（含税）</div>
          <div class="mt-1 text-2xl font-bold tabular-nums text-blue-800">
            {{ currencySymbol }}{{ viewData.totalWithTax || '0.00' }}
          </div>
          <div class="mt-1 flex justify-between text-xs text-gray-600">
            <span>未税：{{ currencySymbol }}{{ viewData.totalAmount || '0.00' }}</span>
            <span>税额：{{ currencySymbol }}{{ viewData.totalTax || '0.00' }}</span>
          </div>
        </div>

        <div class="grid grid-cols-2 gap-2">
          <div class="rounded border border-gray-100 bg-gray-50 p-2">
            <div class="text-xs text-gray-500">相对近90天均价</div>
            <div class="mt-0.5 font-semibold tabular-nums" :class="numClass(viewData.savingVsAvg)">
              {{ viewData.savingVsAvg ? `${currencySymbol}${viewData.savingVsAvg}` : '-' }}
            </div>
          </div>
          <div class="rounded border border-gray-100 bg-gray-50 p-2">
            <div class="text-xs text-gray-500">距有效最低报价</div>
            <div class="mt-0.5 font-semibold tabular-nums text-gray-800">
              {{ viewData.gapVsLowest ? `${currencySymbol}${viewData.gapVsLowest}` : '-' }}
            </div>
          </div>
        </div>
      </template>
      <el-alert v-else type="info" :closable="false" title="当前角色无采购价格查看权限，金额指标已隐藏" />
    </template>

    <!-- 销售任务预览（赚多少钱） -->
    <template v-else-if="mode === 'sales'">
      <div v-if="canViewSalPrice" class="rounded-lg bg-blue-50 p-3">
        <div class="text-xs text-blue-600">客户应付总额（含税）</div>
        <div class="mt-1 text-2xl font-bold tabular-nums text-blue-800">
          {{ currencySymbol }}{{ viewData.revenueWithTax || '0.00' }}
        </div>
        <div class="mt-1 flex justify-between text-xs text-gray-600">
          <span>未税收入：{{ currencySymbol }}{{ viewData.revenue || '0.00' }}</span>
          <span>销项税：{{ currencySymbol }}{{ viewData.taxAmount || '0.00' }}</span>
        </div>
      </div>

      <div v-if="canViewInvCost || canViewMargin" class="grid grid-cols-2 gap-2">
        <div v-if="canViewInvCost" class="rounded border border-gray-100 bg-gray-50 p-2">
          <div class="text-xs text-gray-500">预计销售成本</div>
          <div class="mt-0.5 font-semibold tabular-nums text-gray-800">
            {{ currencySymbol }}{{ viewData.estCost || '0.00' }}
          </div>
        </div>
        <div v-if="canViewMargin" class="rounded border border-gray-100 bg-emerald-50 p-2">
          <div class="text-xs text-emerald-700">预计毛利 / 毛利率</div>
          <div class="mt-0.5 font-bold tabular-nums" :class="numClass(viewData.estGrossProfit)">
            {{ currencySymbol }}{{ viewData.estGrossProfit || '0.00' }}
            <span v-if="viewData.estGrossMargin" class="ml-1 text-xs">({{ viewData.estGrossMargin }}%)</span>
          </div>
        </div>
      </div>

      <div v-if="viewData.creditLimit" class="rounded border border-gray-100 p-2 text-xs">
        <div class="flex items-center justify-between">
          <span class="text-gray-500">客户信用占用</span>
          <el-tag :type="viewData.creditExceeded ? 'danger' : 'success'" size="small">
            {{ viewData.creditExceeded ? '超信用额度' : '信用正常' }}
          </el-tag>
        </div>
        <div class="mt-1 tabular-nums text-gray-700">
          {{ currencySymbol }}{{ viewData.creditUsed || '0.00' }} / {{ currencySymbol }}{{ viewData.creditLimit }}
        </div>
      </div>
    </template>

    <!-- 生产/计划任务预览 -->
    <template v-else>
      <div class="grid grid-cols-2 gap-2">
        <div class="rounded border border-gray-100 bg-gray-50 p-2">
          <div class="text-xs text-gray-500">物料齐套率</div>
          <div class="mt-0.5 text-lg font-bold tabular-nums text-blue-700">
            {{ viewData.kittingRate || '-' }}
          </div>
        </div>
        <div class="rounded border border-gray-100 bg-gray-50 p-2">
          <div class="text-xs text-gray-500">预计可交货日期</div>
          <div class="mt-0.5 font-semibold tabular-nums text-gray-800">
            {{ viewData.estDeliveryDate || '-' }}
          </div>
        </div>
      </div>

      <div v-if="canViewInvCost || canViewPurPrice" class="rounded-lg bg-amber-50 p-3">
        <div class="text-xs text-amber-700">预计原料采购/材料成本</div>
        <div class="mt-1 flex justify-between text-xs text-gray-700">
          <span>未税：{{ currencySymbol }}{{ viewData.materialCost || '0.00' }}</span>
          <span class="font-semibold">含税：{{ currencySymbol }}{{ viewData.materialCostWithTax || '0.00' }}</span>
        </div>
        <div v-if="viewData.estUnitCost" class="mt-1 text-xs text-gray-600">
          预计产成品单位成本：<span class="font-semibold tabular-nums">{{ currencySymbol }}{{ viewData.estUnitCost }}</span>
        </div>
      </div>
    </template>

    <!-- 风险与诊断预警列表 -->
    <div v-if="viewData.alerts?.length" class="space-y-1.5">
      <div class="text-xs font-medium text-gray-500">风险与提示</div>
      <el-alert
        v-for="(al, idx) in viewData.alerts"
        :key="idx"
        :type="al.level"
        :title="al.message"
        :closable="false"
        show-icon
      />
    </div>

    <slot />
  </div>
</template>
