<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { useFieldPerm } from '@/erp-kit'
import { listWarehouses, unwrapList, type MdmWarehouse } from '@/modules/mdm/api'
import {
  closePeriod,
  formatMoney,
  formatQty,
  getSummary,
  toNumber,
  type InvSummaryRow,
} from '../../api'

const { canViewInvCost } = useFieldPerm()

const now = new Date()
const warehouses = ref<MdmWarehouse[]>([])
const loading = ref(false)
const closing = ref(false)
const rows = ref<InvSummaryRow[]>([])

const query = reactive({
  year: now.getFullYear(),
  month: now.getMonth() + 1,
  warehouseId: '',
})

const yearOptions = computed(() => {
  const y = now.getFullYear()
  return [y - 2, y - 1, y, y + 1]
})

const totals = computed(() => {
  return rows.value.reduce(
    (acc, r) => {
      acc.beginQty += toNumber(r.beginQty)
      acc.beginAmount += toNumber(r.beginAmount)
      acc.inQty += toNumber(r.inQty)
      acc.inAmount += toNumber(r.inAmount)
      acc.outQty += toNumber(r.outQty)
      acc.outAmount += toNumber(r.outAmount)
      acc.endQty += toNumber(r.endQty)
      acc.endAmount += toNumber(r.endAmount)
      return acc
    },
    {
      beginQty: 0,
      beginAmount: 0,
      inQty: 0,
      inAmount: 0,
      outQty: 0,
      outAmount: 0,
      endQty: 0,
      endAmount: 0,
    },
  )
})

async function loadSummary() {
  loading.value = true
  try {
    const res = await getSummary({
      year: query.year,
      month: query.month,
      warehouseId: query.warehouseId || undefined,
    })
    rows.value = unwrapList(res)
  } finally {
    loading.value = false
  }
}

async function handlePeriodClose() {
  const periodLabel = `${query.year} 年 ${String(query.month).padStart(2, '0')} 月`
  await ElMessageBox.confirm(
    `确认执行 ${periodLabel} 的库存月结关账？系统将校验当期无待审库存单据并生成期末结存快照，关账后当期禁止新增或反审核库存流水。`,
    '库存月结关账确认',
    { type: 'warning', confirmButtonText: '确认月结关账' },
  )
  closing.value = true
  try {
    await closePeriod({ year: query.year, month: query.month })
    ElMessage.success(`${periodLabel} 库存月结关账完成`)
    await loadSummary()
  } finally {
    closing.value = false
  }
}

onMounted(async () => {
  warehouses.value = unwrapList(await listWarehouses())
  await loadSummary()
})
</script>

<template>
  <div class="p-4 space-y-3">
    <el-card shadow="never">
      <div class="flex flex-wrap items-center justify-between gap-2">
        <el-form :inline="true" :model="query" class="flex flex-wrap items-center gap-y-2">
          <el-form-item label="会计年度">
            <el-select v-model="query.year" style="width: 110px">
              <el-option v-for="y in yearOptions" :key="y" :label="`${y} 年`" :value="y" />
            </el-select>
          </el-form-item>
          <el-form-item label="月份">
            <el-select v-model="query.month" style="width: 100px">
              <el-option v-for="m in 12" :key="m" :label="`${m} 月`" :value="m" />
            </el-select>
          </el-form-item>
          <el-form-item label="仓库">
            <el-select
              v-model="query.warehouseId"
              clearable
              filterable
              placeholder="全部仓库"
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
          <el-form-item>
            <el-button type="primary" :loading="loading" @click="loadSummary">查询汇总</el-button>
          </el-form-item>
        </el-form>

        <el-button
          v-perm="'inv:period:close'"
          type="danger"
          plain
          :loading="closing"
          @click="handlePeriodClose"
        >
          库存月结关账
        </el-button>
      </div>
    </el-card>

    <!-- 汇总 KPI 卡片 -->
    <div class="grid grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-4">
      <el-card shadow="never">
        <div class="text-xs text-gray-500">期初结存合计</div>
        <div class="mt-1 text-xl font-bold tabular-nums">{{ formatQty(totals.beginQty) }}</div>
        <div v-if="canViewInvCost" class="mt-0.5 text-xs text-gray-500 tabular-nums">
          金额：¥ {{ formatMoney(totals.beginAmount) }}
        </div>
      </el-card>
      <el-card shadow="never">
        <div class="text-xs text-gray-500">本期入库合计</div>
        <div class="mt-1 text-xl font-bold tabular-nums text-emerald-700">
          +{{ formatQty(totals.inQty) }}
        </div>
        <div v-if="canViewInvCost" class="mt-0.5 text-xs text-gray-500 tabular-nums">
          金额：¥ {{ formatMoney(totals.inAmount) }}
        </div>
      </el-card>
      <el-card shadow="never">
        <div class="text-xs text-gray-500">本期出库合计</div>
        <div class="mt-1 text-xl font-bold tabular-nums text-amber-600">
          -{{ formatQty(totals.outQty) }}
        </div>
        <div v-if="canViewInvCost" class="mt-0.5 text-xs text-gray-500 tabular-nums">
          金额：¥ {{ formatMoney(totals.outAmount) }}
        </div>
      </el-card>
      <el-card shadow="never">
        <div class="text-xs text-gray-500">期末结存合计</div>
        <div class="mt-1 text-xl font-bold tabular-nums text-blue-700">
          {{ formatQty(totals.endQty) }}
        </div>
        <div v-if="canViewInvCost" class="mt-0.5 text-xs text-gray-500 tabular-nums">
          金额：¥ {{ formatMoney(totals.endAmount) }}
        </div>
      </el-card>
    </div>

    <el-card shadow="never">
      <el-table v-loading="loading" :data="rows" border stripe size="small" empty-text="当期暂无收发存记录">
        <el-table-column label="仓库" min-width="130" show-overflow-tooltip>
          <template #default="{ row }">{{ row.whName || row.warehouseId }}</template>
        </el-table-column>
        <el-table-column label="物料" min-width="190" show-overflow-tooltip>
          <template #default="{ row }">
            <div class="font-medium">{{ row.itemName || row.itemId }}</div>
            <div class="text-xs text-gray-400">
              {{ row.itemCode }}<span v-if="row.spec"> · {{ row.spec }}</span>
            </div>
          </template>
        </el-table-column>
        <el-table-column prop="unitName" label="单位" width="65" align="center">
          <template #default="{ row }">{{ row.unitName || '-' }}</template>
        </el-table-column>

        <el-table-column label="期初" align="center">
          <el-table-column label="数量" width="95" align="right">
            <template #default="{ row }">
              <span class="tabular-nums">{{ formatQty(row.beginQty) }}</span>
            </template>
          </el-table-column>
          <el-table-column v-if="canViewInvCost" label="金额" width="110" align="right">
            <template #default="{ row }">
              <span class="tabular-nums">{{ formatMoney(row.beginAmount) }}</span>
            </template>
          </el-table-column>
        </el-table-column>

        <el-table-column label="本期入库" align="center">
          <el-table-column label="数量" width="95" align="right">
            <template #default="{ row }">
              <span class="tabular-nums text-emerald-700">{{ formatQty(row.inQty) }}</span>
            </template>
          </el-table-column>
          <el-table-column v-if="canViewInvCost" label="金额" width="110" align="right">
            <template #default="{ row }">
              <span class="tabular-nums text-emerald-700">{{ formatMoney(row.inAmount) }}</span>
            </template>
          </el-table-column>
        </el-table-column>

        <el-table-column label="本期出库" align="center">
          <el-table-column label="数量" width="95" align="right">
            <template #default="{ row }">
              <span class="tabular-nums text-amber-600">{{ formatQty(row.outQty) }}</span>
            </template>
          </el-table-column>
          <el-table-column v-if="canViewInvCost" label="金额" width="110" align="right">
            <template #default="{ row }">
              <span class="tabular-nums text-amber-600">{{ formatMoney(row.outAmount) }}</span>
            </template>
          </el-table-column>
        </el-table-column>

        <el-table-column label="期末结存" align="center">
          <el-table-column label="数量" width="95" align="right">
            <template #default="{ row }">
              <span class="tabular-nums font-semibold text-blue-700">
                {{ formatQty(row.endQty) }}
              </span>
            </template>
          </el-table-column>
          <el-table-column v-if="canViewInvCost" label="金额" width="115" align="right">
            <template #default="{ row }">
              <span class="tabular-nums font-semibold text-blue-700">
                {{ formatMoney(row.endAmount) }}
              </span>
            </template>
          </el-table-column>
        </el-table-column>
      </el-table>
    </el-card>
  </div>
</template>
