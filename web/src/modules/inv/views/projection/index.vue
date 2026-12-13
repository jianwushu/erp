<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { useRoute } from 'vue-router'
import { ElMessage } from 'element-plus'
import {
  listItems,
  listWarehouses,
  unwrapList,
  type MdmItem,
  type MdmWarehouse,
} from '@/modules/mdm/api'
import {
  BILL_TYPE_OPTIONS,
  formatDate,
  formatQty,
  getProjection,
  metaOf,
  SUPPLY_STAGE_OPTIONS,
  toNumber,
  type ProjectionDay,
  type ProjectionResp,
} from '../../api'

const route = useRoute()

const warehouses = ref<MdmWarehouse[]>([])
const items = ref<MdmItem[]>([])
const loading = ref(false)
const result = ref<ProjectionResp | null>(null)

const query = reactive({
  itemId: '',
  warehouseId: '',
  days: 30,
  includeDraft: false,
})

const daysList = computed<ProjectionDay[]>(() =>
  Array.isArray(result.value?.timeline) ? result.value!.timeline : [],
)

const minClosingQty = computed(() => {
  if (!daysList.value.length) return toNumber(result.value?.openingAvailableQty)
  return Math.min(...daysList.value.map((d) => toNumber(d.endingQty)))
})

const alertDaysCount = computed(
  () => daysList.value.filter((d) => d.belowZero || d.belowSafety).length,
)

const belowZeroDaysCount = computed(
  () => daysList.value.filter((d) => d.belowZero).length,
)

const maxBarScale = computed(() => {
  const vals = [
    Math.abs(toNumber(result.value?.openingAvailableQty)),
    Math.abs(toNumber(result.value?.safetyStock)),
    ...daysList.value.map((d) => Math.abs(toNumber(d.endingQty))),
  ]
  const m = Math.max(...vals, 1)
  return m
})

function barWidth(qty: string | number): string {
  const ratio = Math.min(100, Math.round((Math.abs(toNumber(qty)) / maxBarScale.value) * 100))
  return `${Math.max(ratio, toNumber(qty) === 0 ? 2 : 6)}%`
}

function barColorClass(day: ProjectionDay): string {
  if (day.belowZero || toNumber(day.endingQty) < 0) return 'bg-red-500'
  if (day.belowSafety) return 'bg-amber-500'
  return 'bg-emerald-500'
}

async function loadOptions() {
  const [whRes, itemRes] = await Promise.all([
    listWarehouses(),
    listItems({ page: 1, pageSize: 200 }),
  ])
  warehouses.value = unwrapList(whRes)
  items.value = unwrapList(itemRes)
}

async function loadProjection() {
  if (!query.itemId) {
    ElMessage.warning('请先选择需要推演的物料')
    return
  }
  loading.value = true
  try {
    result.value = await getProjection({
      itemId: query.itemId,
      warehouseId: query.warehouseId || undefined,
      days: query.days,
      includeDraft: query.includeDraft,
    })
  } finally {
    loading.value = false
  }
}

onMounted(async () => {
  await loadOptions()
  if (typeof route.query.itemId === 'string' && route.query.itemId) {
    query.itemId = route.query.itemId
  } else if (items.value.length > 0) {
    query.itemId = items.value[0].id
  }
  if (typeof route.query.warehouseId === 'string' && route.query.warehouseId) {
    query.warehouseId = route.query.warehouseId
  }
  if (query.itemId) {
    await loadProjection()
  }
})
</script>

<template>
  <div class="p-4 space-y-3">
    <el-card shadow="never">
      <el-form :inline="true" :model="query" class="flex flex-wrap items-center gap-y-2">
        <el-form-item label="物料" required>
          <el-select
            v-model="query.itemId"
            filterable
            placeholder="请选择物料"
            style="width: 240px"
          >
            <el-option
              v-for="it in items"
              :key="it.id"
              :label="`${it.itemCode} ${it.itemName}`"
              :value="it.id"
            />
          </el-select>
        </el-form-item>
        <el-form-item label="仓库">
          <el-select
            v-model="query.warehouseId"
            clearable
            filterable
            placeholder="全部仓库汇总"
            style="width: 180px"
          >
            <el-option
              v-for="w in warehouses"
              :key="w.id"
              :label="`${w.whCode} ${w.whName}`"
              :value="w.id"
            />
          </el-select>
        </el-form-item>
        <el-form-item label="推演天数">
          <el-select v-model="query.days" style="width: 110px">
            <el-option :value="7" label="未来 7 天" />
            <el-option :value="15" label="未来 15 天" />
            <el-option :value="30" label="未来 30 天" />
            <el-option :value="60" label="未来 60 天" />
            <el-option :value="90" label="未来 90 天" />
          </el-select>
        </el-form-item>
        <el-form-item label="含草稿">
          <el-switch v-model="query.includeDraft" />
        </el-form-item>
        <el-form-item>
          <el-button type="primary" :loading="loading" @click="loadProjection">开始推演</el-button>
        </el-form-item>
      </el-form>
    </el-card>

    <!-- 顶部 KPI 卡片 -->
    <div v-if="result" class="grid grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-4">
      <el-card shadow="never">
        <div class="text-xs text-gray-500">期初可用现存</div>
        <div class="mt-1 text-2xl font-bold tabular-nums text-gray-800">
          {{ formatQty(result.openingAvailableQty) }}
        </div>
        <div class="mt-0.5 text-xs text-gray-400 tabular-nums">
          现存 {{ formatQty(result.openingOnHandQty) }} · 预留 {{ formatQty(result.openingReservedQty) }}
        </div>
      </el-card>
      <el-card shadow="never">
        <div class="text-xs text-gray-500">安全库存阈值</div>
        <div class="mt-1 text-2xl font-bold tabular-nums text-blue-700">
          {{ formatQty(result.safetyStock) }}
        </div>
      </el-card>
      <el-card shadow="never">
        <div class="text-xs text-gray-500">推演期最低预计结余</div>
        <div
          class="mt-1 text-2xl font-bold tabular-nums"
          :class="
            minClosingQty < 0
              ? 'text-red-600'
              : minClosingQty < toNumber(result.safetyStock)
                ? 'text-amber-600'
                : 'text-emerald-700'
          "
        >
          {{ formatQty(minClosingQty) }}
        </div>
      </el-card>
      <el-card shadow="never">
        <div class="text-xs text-gray-500">预警天数（跌破安全 / 跌破 0）</div>
        <div class="mt-1 flex items-baseline gap-2">
          <span
            class="text-2xl font-bold tabular-nums"
            :class="alertDaysCount > 0 ? 'text-amber-600' : 'text-emerald-700'"
          >
            {{ alertDaysCount }} 天
          </span>
          <span v-if="belowZeroDaysCount > 0" class="text-xs font-medium text-red-600">
            （含 {{ belowZeroDaysCount }} 天缺货）
          </span>
        </div>
        <div
          v-if="result.firstBelowZeroDate || result.firstBelowSafetyDate"
          class="mt-0.5 text-xs text-gray-400 tabular-nums"
        >
          <span v-if="result.firstBelowZeroDate">首次缺货 {{ result.firstBelowZeroDate }}</span>
          <span v-else-if="result.firstBelowSafetyDate">
            首次低于安全 {{ result.firstBelowSafetyDate }}
          </span>
        </div>
      </el-card>
    </div>

    <!-- 每日结余可视化条形对比 -->
    <el-card v-if="result" v-loading="loading" shadow="never">
      <div class="mb-3 flex flex-wrap items-center justify-between gap-2">
        <span class="text-sm font-medium text-gray-700">每日结余趋势对比</span>
        <div class="flex items-center gap-4 text-xs text-gray-500">
          <span class="flex items-center gap-1">
            <span class="inline-block h-2.5 w-2.5 rounded-sm bg-emerald-500" /> 正常
          </span>
          <span class="flex items-center gap-1">
            <span class="inline-block h-2.5 w-2.5 rounded-sm bg-amber-500" /> 跌破安全库存
          </span>
          <span class="flex items-center gap-1">
            <span class="inline-block h-2.5 w-2.5 rounded-sm bg-red-500" /> 跌破 0（缺货）
          </span>
        </div>
      </div>

      <div v-if="daysList.length" class="max-h-72 space-y-1.5 overflow-y-auto pr-2">
        <div
          v-for="day in daysList"
          :key="day.date"
          class="flex items-center gap-3 text-xs"
        >
          <div class="w-24 shrink-0 tabular-nums text-gray-600">{{ day.date }}</div>
          <div class="h-4 flex-1 overflow-hidden rounded bg-gray-100">
            <div
              class="h-full rounded transition-all"
              :class="barColorClass(day)"
              :style="{ width: barWidth(day.endingQty) }"
            />
          </div>
          <div
            class="w-20 shrink-0 text-right tabular-nums font-medium"
            :class="
              day.belowZero
                ? 'text-red-600'
                : day.belowSafety
                  ? 'text-amber-600'
                  : 'text-gray-700'
            "
          >
            {{ formatQty(day.endingQty) }}
          </div>
        </div>
      </div>
      <el-empty v-else description="暂无推演数据" :image-size="60" />
    </el-card>

    <!-- 每日入/出明细展开表 -->
    <el-card v-if="result" v-loading="loading" shadow="never">
      <div class="mb-3 text-sm font-medium text-gray-700">每日供需明细（点击行左侧箭头展开当日单据）</div>
      <el-table :data="daysList" border stripe size="small" row-key="date">
        <el-table-column type="expand">
          <template #default="{ row }">
            <div class="px-6 py-2">
              <el-table
                v-if="row.details && row.details.length"
                :data="row.details"
                border
                size="small"
              >
                <el-table-column prop="billNo" label="单据编号" min-width="150" />
                <el-table-column label="单据类型" width="120">
                  <template #default="{ row: item }">
                    {{ metaOf(BILL_TYPE_OPTIONS, item.billType).label }}
                  </template>
                </el-table-column>
                <el-table-column label="方向" width="80" align="center">
                  <template #default="{ row: item }">
                    <el-tag :type="item.direction === 'in' ? 'success' : 'warning'" size="small">
                      {{ item.direction === 'in' ? '入库' : '出库' }}
                    </el-tag>
                  </template>
                </el-table-column>
                <el-table-column label="阶段状态" width="100" align="center">
                  <template #default="{ row: item }">
                    <el-tag :type="metaOf(SUPPLY_STAGE_OPTIONS, item.stage).tagType" size="small">
                      {{ metaOf(SUPPLY_STAGE_OPTIONS, item.stage).label }}
                    </el-tag>
                  </template>
                </el-table-column>
                <el-table-column label="预计日期" width="110" align="center">
                  <template #default="{ row: item }">
                    {{ formatDate(item.expectedDate) }}
                  </template>
                </el-table-column>
                <el-table-column label="数量" width="110" align="right">
                  <template #default="{ row: item }">
                    <span
                      class="tabular-nums font-semibold"
                      :class="item.direction === 'in' ? 'text-emerald-700' : 'text-amber-600'"
                    >
                      {{ item.direction === 'in' ? '+' : '-' }}{{ formatQty(item.qty) }}
                    </span>
                  </template>
                </el-table-column>
                <el-table-column label="备注 / 跟踪号" min-width="140" show-overflow-tooltip>
                  <template #default="{ row: item }">
                    {{ item.remark || item.planTrackNo || '-' }}
                  </template>
                </el-table-column>
              </el-table>
              <div v-else class="py-2 text-xs text-gray-400">当日无预计入库或出库单据</div>
            </div>
          </template>
        </el-table-column>
        <el-table-column prop="date" label="日期" width="130" align="center" />
        <el-table-column label="期初可用" width="120" align="right">
          <template #default="{ row }">
            <span class="tabular-nums text-gray-600">{{ formatQty(row.openingQty) }}</span>
          </template>
        </el-table-column>
        <el-table-column label="当日预计入" width="130" align="right">
          <template #default="{ row }">
            <span class="tabular-nums text-emerald-700">
              {{ toNumber(row.expectedInQty) > 0 ? `+${formatQty(row.expectedInQty)}` : '0' }}
            </span>
          </template>
        </el-table-column>
        <el-table-column label="当日预计出" width="130" align="right">
          <template #default="{ row }">
            <span class="tabular-nums text-amber-600">
              {{ toNumber(row.expectedOutQty) > 0 ? `-${formatQty(row.expectedOutQty)}` : '0' }}
            </span>
          </template>
        </el-table-column>
        <el-table-column label="期末预计结余" width="140" align="right">
          <template #default="{ row }">
            <span
              class="tabular-nums font-bold"
              :class="
                row.belowZero
                  ? 'text-red-600'
                  : row.belowSafety
                    ? 'text-amber-600'
                    : 'text-gray-800'
              "
            >
              {{ formatQty(row.endingQty) }}
            </span>
          </template>
        </el-table-column>
        <el-table-column label="预警状态" width="130" align="center">
          <template #default="{ row }">
            <el-tag v-if="row.belowZero" type="danger" size="small">跌破 0 缺货</el-tag>
            <el-tag v-else-if="row.belowSafety" type="warning" size="small">低于安全库存</el-tag>
            <el-tag v-else type="success" size="small">正常</el-tag>
          </template>
        </el-table-column>
        <el-table-column label="当日单据数" width="110" align="center">
          <template #default="{ row }">
            <span class="tabular-nums text-gray-600">{{ row.details?.length || 0 }}</span>
          </template>
        </el-table-column>
      </el-table>
    </el-card>
  </div>
</template>
