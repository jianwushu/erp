<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { Refresh, Search } from '@element-plus/icons-vue'
import { ListPageLayout, useColumnConfig, useFieldPerm, type ColumnDef } from '@/erp-kit'
import {
  formatMoney,
  formatQty,
  getInvOptions,
  getSummary,
  toNumber,
  type InvSummaryRow,
  type InvWarehouseOption,
} from '../../api'

const { canViewInvCost } = useFieldPerm()

const now = new Date()
const warehouses = ref<InvWarehouseOption[]>([])
const loading = ref(false)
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
    const raw = res as unknown as InvSummaryRow[] | { items?: InvSummaryRow[]; list?: InvSummaryRow[] }
    rows.value = Array.isArray(raw) ? raw : (raw?.items ?? raw?.list ?? [])
  } finally {
    loading.value = false
  }
}

function handleReset() {
  query.year = now.getFullYear()
  query.month = now.getMonth() + 1
  query.warehouseId = ''
  void loadSummary()
}

const listColumnDefs: ColumnDef[] = [
  { key: 'warehouse', label: '仓库', locked: true },
  { key: 'item', label: '物料', locked: true },
  { key: 'unitName', label: '单位' },
  { key: 'begin', label: '期初' },
  { key: 'in', label: '本期入库' },
  { key: 'out', label: '本期出库' },
  { key: 'end', label: '期末结存' },
]

const {
  visibleKeys: listVisibleKeys,
  isVisible: isListColVisible,
  resetColumns: resetListColumns,
} = useColumnConfig('inv.summary.list', listColumnDefs)

onMounted(async () => {
  const opt = await getInvOptions()
  warehouses.value = opt.warehouses || []
  await loadSummary()
})
</script>

<template>
  <ListPageLayout
    v-model:visible-keys="listVisibleKeys"
    :loading="loading"
    :columns="listColumnDefs"
    @refresh="loadSummary"
    @reset-columns="resetListColumns"
  >
    <template #search>
      <el-form :inline="true" :model="query" @submit.prevent="loadSummary">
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
          <el-button type="primary" :icon="Search" :loading="loading" @click="loadSummary">查询</el-button>
          <el-button :icon="Refresh" @click="handleReset">重置</el-button>
        </el-form-item>
      </el-form>
    </template>

    <template #header>
      <div class="grid grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-4">
        <div class="rounded border border-slate-200 bg-slate-50/70 px-3.5 py-2.5">
          <div class="text-xs text-slate-500">期初结存合计</div>
          <div class="mt-1 text-lg font-bold tabular-nums text-slate-800">{{ formatQty(totals.beginQty) }}</div>
          <div v-if="canViewInvCost" class="mt-0.5 text-xs text-slate-500 tabular-nums">
            未税成本金额：¥ {{ formatMoney(totals.beginAmount) }}
          </div>
        </div>
        <div class="rounded border border-slate-200 bg-slate-50/70 px-3.5 py-2.5">
          <div class="text-xs text-slate-500">本期入库合计</div>
          <div class="mt-1 text-lg font-bold tabular-nums text-emerald-700">
            +{{ formatQty(totals.inQty) }}
          </div>
          <div v-if="canViewInvCost" class="mt-0.5 text-xs text-slate-500 tabular-nums">
            未税成本金额：¥ {{ formatMoney(totals.inAmount) }}
          </div>
        </div>
        <div class="rounded border border-slate-200 bg-slate-50/70 px-3.5 py-2.5">
          <div class="text-xs text-slate-500">本期出库合计</div>
          <div class="mt-1 text-lg font-bold tabular-nums text-amber-600">
            -{{ formatQty(totals.outQty) }}
          </div>
          <div v-if="canViewInvCost" class="mt-0.5 text-xs text-slate-500 tabular-nums">
            未税成本金额：¥ {{ formatMoney(totals.outAmount) }}
          </div>
        </div>
        <div class="rounded border border-slate-200 bg-slate-50/70 px-3.5 py-2.5">
          <div class="text-xs text-slate-500">期末结存合计</div>
          <div class="mt-1 text-lg font-bold tabular-nums text-blue-700">
            {{ formatQty(totals.endQty) }}
          </div>
          <div v-if="canViewInvCost" class="mt-0.5 text-xs text-slate-500 tabular-nums">
            未税成本金额：¥ {{ formatMoney(totals.endAmount) }}
          </div>
        </div>
      </div>
    </template>

    <el-table v-loading="loading" :data="rows" height="100%" border stripe empty-text="当期暂无收发存记录">
      <el-table-column v-if="isListColVisible('warehouse')" label="仓库" min-width="140" show-overflow-tooltip>
        <template #default="{ row }">{{ row.whName || row.warehouseId }}</template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('item')" label="物料" min-width="200" show-overflow-tooltip>
        <template #default="{ row }">
          <div class="font-medium">{{ row.itemName || row.itemId }}</div>
          <div class="text-xs text-gray-400">
            {{ row.itemCode }}<span v-if="row.spec"> · {{ row.spec }}</span>
          </div>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('unitName')" prop="unitName" label="单位" width="65" align="center">
        <template #default="{ row }">{{ row.unitName || '-' }}</template>
      </el-table-column>

      <el-table-column v-if="isListColVisible('begin')" label="期初" align="center">
        <el-table-column label="数量" width="95" align="right">
          <template #default="{ row }">
            <span class="tabular-nums">{{ formatQty(row.beginQty) }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="canViewInvCost" label="未税成本金额" width="120" align="right">
          <template #default="{ row }">
            <span class="tabular-nums">{{ formatMoney(row.beginAmount) }}</span>
          </template>
        </el-table-column>
      </el-table-column>

      <el-table-column v-if="isListColVisible('in')" label="本期入库" align="center">
        <el-table-column label="数量" width="95" align="right">
          <template #default="{ row }">
            <span class="tabular-nums text-emerald-700">{{ formatQty(row.inQty) }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="canViewInvCost" label="未税成本金额" width="120" align="right">
          <template #default="{ row }">
            <span class="tabular-nums text-emerald-700">{{ formatMoney(row.inAmount) }}</span>
          </template>
        </el-table-column>
      </el-table-column>

      <el-table-column v-if="isListColVisible('out')" label="本期出库" align="center">
        <el-table-column label="数量" width="95" align="right">
          <template #default="{ row }">
            <span class="tabular-nums text-amber-600">{{ formatQty(row.outQty) }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="canViewInvCost" label="未税成本金额" width="120" align="right">
          <template #default="{ row }">
            <span class="tabular-nums text-amber-600">{{ formatMoney(row.outAmount) }}</span>
          </template>
        </el-table-column>
      </el-table-column>

      <el-table-column v-if="isListColVisible('end')" label="期末结存" align="center">
        <el-table-column label="数量" width="95" align="right">
          <template #default="{ row }">
            <span class="tabular-nums font-semibold text-blue-700">
              {{ formatQty(row.endQty) }}
            </span>
          </template>
        </el-table-column>
        <el-table-column v-if="canViewInvCost" label="未税成本金额" width="125" align="right">
          <template #default="{ row }">
            <span class="tabular-nums font-semibold text-blue-700">
              {{ formatMoney(row.endAmount) }}
            </span>
          </template>
        </el-table-column>
      </el-table-column>
    </el-table>
  </ListPageLayout>
</template>
