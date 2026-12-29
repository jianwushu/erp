<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { Refresh, Search } from '@element-plus/icons-vue'
import { ListPageLayout, sortNumeric, useColumnConfig, useFieldPerm, type ColumnDef } from '@/erp-kit'
import {
  formatMoney,
  formatQty,
  getInvOptions,
  getSummary,
  toNumber,
  type InvSummaryRow,
  type InvWarehouseOption,
} from '@/modules/erp/inv/api'

const { t } = useI18n()
const { canViewInvCost } = useFieldPerm()

const now = new Date()
const warehouses = ref<InvWarehouseOption[]>([])
const warehousesLoaded = ref(false)
const loading = ref(false)
const rows = ref<InvSummaryRow[]>([])

async function ensureWarehouses() {
  if (warehousesLoaded.value) return
  const opt = await getInvOptions({ include: ['warehouses'] })
  warehouses.value = opt.warehouses || []
  warehousesLoaded.value = true
}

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
  { key: 'warehouse', get label() { return t('inv.common.warehouse') }, locked: true },
  { key: 'item', get label() { return t('inv.common.item') }, locked: true },
  { key: 'unitName', get label() { return t('inv.common.unit') } },
  { key: 'begin', get label() { return t('inv.summary.begin') } },
  { key: 'in', get label() { return t('inv.summary.periodIn') } },
  { key: 'out', get label() { return t('inv.summary.periodOut') } },
  { key: 'end', get label() { return t('inv.summary.ending') } },
]

const {
  visibleKeys: listVisibleKeys,
  isVisible: isListColVisible,
  resetColumns: resetListColumns,
} = useColumnConfig('inv.summary.list', listColumnDefs)

onMounted(async () => {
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
        <el-form-item :label="t('inv.summary.fiscalYear')">
          <el-select v-model="query.year" style="width: 110px">
            <el-option v-for="y in yearOptions" :key="y" :label="t('inv.summary.yearLabel', { year: y })" :value="y" />
          </el-select>
        </el-form-item>
        <el-form-item :label="t('inv.summary.month')">
          <el-select v-model="query.month" style="width: 100px">
            <el-option v-for="m in 12" :key="m" :label="t('inv.summary.monthLabel', { month: m })" :value="m" />
          </el-select>
        </el-form-item>
        <el-form-item :label="t('inv.common.warehouse')">
          <el-select
            v-model="query.warehouseId"
            clearable
            filterable
            :placeholder="t('inv.common.allWarehouses')"
            style="width: 180px"
            @visible-change="(v: boolean) => v && ensureWarehouses()"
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
          <el-button type="primary" :icon="Search" :loading="loading" @click="loadSummary">{{ t('inv.common.search') }}</el-button>
          <el-button :icon="Refresh" @click="handleReset">{{ t('inv.common.reset') }}</el-button>
        </el-form-item>
      </el-form>
    </template>

    <template #header>
      <div class="grid grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-4">
        <div class="rounded border border-slate-200 bg-slate-50/70 px-3.5 py-2.5">
          <div class="text-xs text-slate-500">{{ t('inv.summary.beginTotal') }}</div>
          <div class="mt-1 text-lg font-bold tabular-nums text-slate-800">{{ formatQty(totals.beginQty) }}</div>
          <div v-if="canViewInvCost" class="mt-0.5 text-xs text-slate-500 tabular-nums">
            {{ t('inv.summary.costAmountPrefix', { amount: formatMoney(totals.beginAmount) }) }}
          </div>
        </div>
        <div class="rounded border border-slate-200 bg-slate-50/70 px-3.5 py-2.5">
          <div class="text-xs text-slate-500">{{ t('inv.summary.inTotal') }}</div>
          <div class="mt-1 text-lg font-bold tabular-nums text-emerald-700">
            +{{ formatQty(totals.inQty) }}
          </div>
          <div v-if="canViewInvCost" class="mt-0.5 text-xs text-slate-500 tabular-nums">
            {{ t('inv.summary.costAmountPrefix', { amount: formatMoney(totals.inAmount) }) }}
          </div>
        </div>
        <div class="rounded border border-slate-200 bg-slate-50/70 px-3.5 py-2.5">
          <div class="text-xs text-slate-500">{{ t('inv.summary.outTotal') }}</div>
          <div class="mt-1 text-lg font-bold tabular-nums text-amber-600">
            -{{ formatQty(totals.outQty) }}
          </div>
          <div v-if="canViewInvCost" class="mt-0.5 text-xs text-slate-500 tabular-nums">
            {{ t('inv.summary.costAmountPrefix', { amount: formatMoney(totals.outAmount) }) }}
          </div>
        </div>
        <div class="rounded border border-slate-200 bg-slate-50/70 px-3.5 py-2.5">
          <div class="text-xs text-slate-500">{{ t('inv.summary.endTotal') }}</div>
          <div class="mt-1 text-lg font-bold tabular-nums text-blue-700">
            {{ formatQty(totals.endQty) }}
          </div>
          <div v-if="canViewInvCost" class="mt-0.5 text-xs text-slate-500 tabular-nums">
            {{ t('inv.summary.costAmountPrefix', { amount: formatMoney(totals.endAmount) }) }}
          </div>
        </div>
      </div>
    </template>

    <el-table v-loading="loading" :data="rows" height="100%" border stripe :empty-text="t('inv.summary.emptyText')">
      <el-table-column v-if="isListColVisible('warehouse')" prop="whName" sortable :label="t('inv.common.warehouse')" min-width="140" show-overflow-tooltip>
        <template #default="{ row }">{{ row.whName || row.warehouseId }}</template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('item')" prop="itemName" sortable :label="t('inv.common.item')" min-width="200" show-overflow-tooltip>
        <template #default="{ row }">
          <div class="font-medium">{{ row.itemName || row.itemId }}</div>
          <div class="text-xs text-gray-400">
            {{ row.itemCode }}<span v-if="row.spec"> · {{ row.spec }}</span>
          </div>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('unitName')" prop="unitName" sortable :label="t('inv.common.unit')" width="65" align="center">
        <template #default="{ row }">{{ row.unitName || '-' }}</template>
      </el-table-column>

      <el-table-column v-if="isListColVisible('begin')" :label="t('inv.summary.begin')" align="center">
        <el-table-column prop="beginQty" sortable :sort-method="sortNumeric('beginQty')" :label="t('inv.common.qty')" width="95" align="right">
          <template #default="{ row }">
            <span class="tabular-nums">{{ formatQty(row.beginQty) }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="canViewInvCost" prop="beginAmount" sortable :sort-method="sortNumeric('beginAmount')" :label="t('inv.common.amountExclTax')" width="120" align="right">
          <template #default="{ row }">
            <span class="tabular-nums">{{ formatMoney(row.beginAmount) }}</span>
          </template>
        </el-table-column>
      </el-table-column>

      <el-table-column v-if="isListColVisible('in')" :label="t('inv.summary.periodIn')" align="center">
        <el-table-column prop="inQty" sortable :sort-method="sortNumeric('inQty')" :label="t('inv.common.qty')" width="95" align="right">
          <template #default="{ row }">
            <span class="tabular-nums text-emerald-700">{{ formatQty(row.inQty) }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="canViewInvCost" prop="inAmount" sortable :sort-method="sortNumeric('inAmount')" :label="t('inv.common.amountExclTax')" width="120" align="right">
          <template #default="{ row }">
            <span class="tabular-nums text-emerald-700">{{ formatMoney(row.inAmount) }}</span>
          </template>
        </el-table-column>
      </el-table-column>

      <el-table-column v-if="isListColVisible('out')" :label="t('inv.summary.periodOut')" align="center">
        <el-table-column prop="outQty" sortable :sort-method="sortNumeric('outQty')" :label="t('inv.common.qty')" width="95" align="right">
          <template #default="{ row }">
            <span class="tabular-nums text-amber-600">{{ formatQty(row.outQty) }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="canViewInvCost" prop="outAmount" sortable :sort-method="sortNumeric('outAmount')" :label="t('inv.common.amountExclTax')" width="120" align="right">
          <template #default="{ row }">
            <span class="tabular-nums text-amber-600">{{ formatMoney(row.outAmount) }}</span>
          </template>
        </el-table-column>
      </el-table-column>

      <el-table-column v-if="isListColVisible('end')" :label="t('inv.summary.ending')" align="center">
        <el-table-column prop="endQty" sortable :sort-method="sortNumeric('endQty')" :label="t('inv.common.qty')" width="95" align="right">
          <template #default="{ row }">
            <span class="tabular-nums font-semibold text-blue-700">
              {{ formatQty(row.endQty) }}
            </span>
          </template>
        </el-table-column>
        <el-table-column v-if="canViewInvCost" prop="endAmount" sortable :sort-method="sortNumeric('endAmount')" :label="t('inv.common.amountExclTax')" width="125" align="right">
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
