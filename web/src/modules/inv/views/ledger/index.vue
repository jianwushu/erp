<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useTable } from '@/kernel/composables/useTable'
import { useFieldPerm } from '@/erp-kit'
import {
  listItems,
  listWarehouses,
  unwrapList,
  type MdmItem,
  type MdmWarehouse,
} from '@/modules/mdm/api'
import {
  BILL_TYPE_OPTIONS,
  DIRECTION_OPTIONS,
  formatDateTime,
  formatMoney,
  formatQty,
  listLedgers,
  metaOf,
  type LedgerView,
} from '../../api'

const { canViewInvCost } = useFieldPerm()

const warehouses = ref<MdmWarehouse[]>([])
const items = ref<MdmItem[]>([])
const dateRange = ref<[string, string] | null>(null)

const { loading, list, total, page, pageSize, query, load, search, reset } = useTable<
  LedgerView,
  {
    warehouseId: string
    itemId: string
    billType: string
    direction: string
    billNo: string
    dateFrom: string
    dateTo: string
  }
>(listLedgers, {
  warehouseId: '',
  itemId: '',
  billType: '',
  direction: '',
  billNo: '',
  dateFrom: '',
  dateTo: '',
})

function handleDateChange(val: [string, string] | null) {
  query.dateFrom = val?.[0] || ''
  query.dateTo = val?.[1] || ''
}

function handleReset() {
  dateRange.value = null
  reset()
}

async function loadOptions() {
  const [whRes, itemRes] = await Promise.all([
    listWarehouses(),
    listItems({ page: 1, pageSize: 200 }),
  ])
  warehouses.value = unwrapList(whRes)
  items.value = unwrapList(itemRes)
}

onMounted(async () => {
  await loadOptions()
  await load()
})
</script>

<template>
  <div class="p-4 space-y-3">
    <el-card shadow="never">
      <el-form :inline="true" :model="query" class="flex flex-wrap items-center gap-y-2">
        <el-form-item label="仓库">
          <el-select
            v-model="query.warehouseId"
            clearable
            filterable
            placeholder="全部仓库"
            style="width: 170px"
          >
            <el-option
              v-for="w in warehouses"
              :key="w.id"
              :label="`${w.whCode} ${w.whName}`"
              :value="w.id"
            />
          </el-select>
        </el-form-item>
        <el-form-item label="物料">
          <el-select
            v-model="query.itemId"
            clearable
            filterable
            placeholder="全部物料"
            style="width: 200px"
          >
            <el-option
              v-for="it in items"
              :key="it.id"
              :label="`${it.itemCode} ${it.itemName}`"
              :value="it.id"
            />
          </el-select>
        </el-form-item>
        <el-form-item label="单据类型">
          <el-select
            v-model="query.billType"
            clearable
            filterable
            placeholder="全部类型"
            style="width: 150px"
          >
            <el-option
              v-for="opt in BILL_TYPE_OPTIONS"
              :key="opt.value"
              :label="opt.label"
              :value="opt.value"
            />
          </el-select>
        </el-form-item>
        <el-form-item label="方向">
          <el-select v-model="query.direction" clearable placeholder="全部" style="width: 100px">
            <el-option
              v-for="opt in DIRECTION_OPTIONS"
              :key="opt.value"
              :label="opt.label"
              :value="opt.value"
            />
          </el-select>
        </el-form-item>
        <el-form-item label="单号">
          <el-input
            v-model="query.billNo"
            clearable
            placeholder="单据编号"
            style="width: 150px"
            @keyup.enter="search"
          />
        </el-form-item>
        <el-form-item label="日期">
          <el-date-picker
            v-model="dateRange"
            type="daterange"
            value-format="YYYY-MM-DD"
            start-placeholder="开始日期"
            end-placeholder="结束日期"
            style="width: 240px"
            @change="handleDateChange"
          />
        </el-form-item>
        <el-form-item>
          <el-button type="primary" @click="search">查询</el-button>
          <el-button @click="handleReset">重置</el-button>
        </el-form-item>
      </el-form>
    </el-card>

    <el-card shadow="never">
      <el-table v-loading="loading" :data="list" border stripe size="small">
        <el-table-column prop="ledgerNo" label="流水号" width="160" show-overflow-tooltip />
        <el-table-column label="过账时间" width="155" align="center">
          <template #default="{ row }">{{ formatDateTime(row.postedAt) }}</template>
        </el-table-column>
        <el-table-column label="仓库" width="130" show-overflow-tooltip>
          <template #default="{ row }">{{ row.whName || row.warehouseId }}</template>
        </el-table-column>
        <el-table-column label="物料" min-width="180" show-overflow-tooltip>
          <template #default="{ row }">
            <div class="font-medium">{{ row.itemName || row.itemId }}</div>
            <div v-if="row.itemCode" class="text-xs text-gray-400">{{ row.itemCode }}</div>
          </template>
        </el-table-column>
        <el-table-column label="单据类型" width="115">
          <template #default="{ row }">
            {{ metaOf(BILL_TYPE_OPTIONS, row.billType).label }}
          </template>
        </el-table-column>
        <el-table-column prop="billNo" label="单据编号" width="150" show-overflow-tooltip />
        <el-table-column label="方向" width="80" align="center">
          <template #default="{ row }">
            <el-tag :type="metaOf(DIRECTION_OPTIONS, row.direction).tagType" size="small">
              {{ metaOf(DIRECTION_OPTIONS, row.direction).label }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column label="变动数量" width="100" align="right">
          <template #default="{ row }">
            <span
              class="tabular-nums font-semibold"
              :class="row.direction === 'in' ? 'text-emerald-700' : 'text-amber-600'"
            >
              {{ row.direction === 'in' ? '+' : '-' }}{{ formatQty(row.qty) }}
            </span>
          </template>
        </el-table-column>
        <el-table-column label="变动前" width="90" align="right">
          <template #default="{ row }">
            <span class="tabular-nums text-gray-500">{{ formatQty(row.beforeQty) }}</span>
          </template>
        </el-table-column>
        <el-table-column label="变动后" width="90" align="right">
          <template #default="{ row }">
            <span class="tabular-nums font-medium">{{ formatQty(row.afterQty) }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="canViewInvCost" label="单位成本" width="100" align="right">
          <template #default="{ row }">
            <span class="tabular-nums">{{ formatMoney(row.unitCost) }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="canViewInvCost" label="变动金额" width="115" align="right">
          <template #default="{ row }">
            <span class="tabular-nums">{{ formatMoney(row.amount) }}</span>
          </template>
        </el-table-column>
        <el-table-column label="红冲" width="70" align="center">
          <template #default="{ row }">
            <el-tag v-if="row.reversalOf" type="danger" size="small">冲销</el-tag>
            <span v-else class="text-gray-300">-</span>
          </template>
        </el-table-column>
        <el-table-column prop="remark" label="备注" min-width="130" show-overflow-tooltip />
      </el-table>

      <div class="mt-3 flex justify-end">
        <el-pagination
          v-model:current-page="page"
          v-model:page-size="pageSize"
          :total="total"
          :page-sizes="[20, 50, 100]"
          layout="total, sizes, prev, pager, next"
          @current-change="load"
          @size-change="search"
        />
      </div>
    </el-card>
  </div>
</template>
