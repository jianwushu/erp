<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { Refresh, Search } from '@element-plus/icons-vue'
import { useTable } from '@/kernel/composables/useTable'
import { ERP_FIELD_PERMS, ListPageLayout, useColumnConfig, useFieldPerm, type ColumnDef } from '@/erp-kit'
import {
  formatLocationLabel,
  normalizeLocationId,
} from '../../../composables/useWarehouseLocations'
import {
  BILL_TYPE_OPTIONS,
  DIRECTION_OPTIONS,
  formatDateTime,
  formatMoney,
  formatQty,
  getInvOptions,
  listLedgers,
  metaOf,
  type InvItemOption,
  type InvLocationOption,
  type InvWarehouseOption,
  type LedgerView,
} from '../../api'

const { canViewInvCost } = useFieldPerm()

const warehouses = ref<InvWarehouseOption[]>([])
const items = ref<InvItemOption[]>([])
const locations = ref<InvLocationOption[]>([])
const dateRange = ref<[string, string] | null>(null)

const locationMap = computed(() => {
  const m = new Map<string, InvLocationOption>()
  for (const loc of locations.value) m.set(loc.id, loc)
  return m
})

function getWarehouseLocations(warehouseId?: string | null): InvLocationOption[] {
  if (!warehouseId) return []
  return locations.value.filter((l) => l.warehouseId === warehouseId)
}

function formatLocation(locationId?: string | null, locCode?: string, locName?: string): string {
  if (locCode && locName) return `${locCode} ${locName}`
  if (locCode || locName) return locCode || locName || '-'
  const id = normalizeLocationId(locationId)
  if (!id) return '-'
  const found = locationMap.value.get(id)
  if (found) return formatLocationLabel(found)
  return id.slice(0, 8)
}

const { loading, list, total, page, pageSize, query, load, search, reset } = useTable<
  LedgerView,
  {
    warehouseId: string
    locationId: string
    itemId: string
    billType: string
    direction: string
    billNo: string
    dateFrom: string
    dateTo: string
  }
>(listLedgers, {
  warehouseId: '',
  locationId: '',
  itemId: '',
  billType: '',
  direction: '',
  billNo: '',
  dateFrom: '',
  dateTo: '',
})

const filterLocations = computed(() =>
  query.warehouseId ? getWarehouseLocations(query.warehouseId) : locations.value,
)

function handleFilterWhChange() {
  if (query.locationId && query.warehouseId) {
    const valid = getWarehouseLocations(query.warehouseId).some((l) => l.id === query.locationId)
    if (!valid) query.locationId = ''
  }
}

function handleDateChange(val: [string, string] | null) {
  query.dateFrom = val?.[0] || ''
  query.dateTo = val?.[1] || ''
}

function handleReset() {
  dateRange.value = null
  reset()
}

async function loadOptions() {
  const opt = await getInvOptions()
  warehouses.value = opt.warehouses || []
  items.value = opt.items || []
  locations.value = opt.locations || []
}

onMounted(async () => {
  await loadOptions()
  await load()
})

const allListColumns: ColumnDef[] = [
  { key: 'ledgerNo', label: '流水号', locked: true },
  { key: 'postedAt', label: '过账时间' },
  { key: 'postedByName', label: '过账人' },
  { key: 'warehouse', label: '仓库' },
  { key: 'location', label: '库位' },
  { key: 'item', label: '物料' },
  { key: 'billType', label: '单据类型' },
  { key: 'billNo', label: '单据编号' },
  { key: 'direction', label: '方向' },
  { key: 'qty', label: '变动数量' },
  { key: 'beforeQty', label: '变动前' },
  { key: 'afterQty', label: '变动后' },
  { key: 'unitCost', label: '单位成本(未税)', perm: ERP_FIELD_PERMS.INV_COST },
  { key: 'amount', label: '变动金额(未税成本)', perm: ERP_FIELD_PERMS.INV_COST },
  { key: 'taxRate', label: '税率(%)', defaultVisible: false, perm: ERP_FIELD_PERMS.INV_COST },
  { key: 'unitCostWithTax', label: '含税单位成本', defaultVisible: false, perm: ERP_FIELD_PERMS.INV_COST },
  { key: 'taxAmount', label: '变动税额', defaultVisible: false, perm: ERP_FIELD_PERMS.INV_COST },
  { key: 'amountWithTax', label: '变动含税金额', defaultVisible: false, perm: ERP_FIELD_PERMS.INV_COST },
  { key: 'reversal', label: '红冲' },
  { key: 'remark', label: '备注' },
]

const {
  columns: listColumnDefs,
  visibleKeys: listVisibleKeys,
  isVisible: isListColVisible,
  resetColumns: resetListColumns,
} = useColumnConfig('inv.ledger.list', allListColumns)
</script>

<template>
  <ListPageLayout
    v-model:visible-keys="listVisibleKeys"
    v-model:page="page"
    v-model:page-size="pageSize"
    :loading="loading"
    :columns="listColumnDefs"
    :total="total"
    @refresh="load"
    @page-change="load"
    @reset-columns="resetListColumns"
  >
    <template #search>
      <el-form :inline="true" :model="query" @submit.prevent="search">
        <el-form-item label="仓库">
          <el-select
            v-model="query.warehouseId"
            clearable
            filterable
            placeholder="全部仓库"
            style="width: 170px"
            @change="handleFilterWhChange"
          >
            <el-option
              v-for="w in warehouses"
              :key="w.id"
              :label="`${w.whCode} ${w.whName}`"
              :value="w.id"
            />
          </el-select>
        </el-form-item>
        <el-form-item label="库位">
          <el-select
            v-model="query.locationId"
            clearable
            filterable
            placeholder="全部库位"
            style="width: 170px"
          >
            <el-option
              v-for="loc in filterLocations"
              :key="loc.id"
              :label="formatLocationLabel(loc)"
              :value="loc.id"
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
          <el-button type="primary" :icon="Search" @click="search">查询</el-button>
          <el-button :icon="Refresh" @click="handleReset">重置</el-button>
        </el-form-item>
      </el-form>
    </template>

    <el-table v-loading="loading" :data="list" height="100%" border stripe>
      <el-table-column v-if="isListColVisible('ledgerNo')" prop="ledgerNo" label="流水号" width="160" fixed="left" show-overflow-tooltip />
      <el-table-column v-if="isListColVisible('postedAt')" label="过账时间" width="155" align="center">
        <template #default="{ row }">{{ formatDateTime(row.postedAt) }}</template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('postedByName')" label="过账人" width="110" show-overflow-tooltip>
        <template #default="{ row }">{{ row.postedByName || '-' }}</template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('warehouse')" label="仓库" min-width="130" show-overflow-tooltip>
        <template #default="{ row }">{{ row.whName || row.warehouseId }}</template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('location')" label="库位" min-width="140" show-overflow-tooltip>
        <template #default="{ row }">{{ formatLocation(row.locationId, row.locCode, row.locName) }}</template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('item')" label="物料" min-width="180" show-overflow-tooltip>
        <template #default="{ row }">
          <div class="font-medium">{{ row.itemName || row.itemId }}</div>
          <div v-if="row.itemCode" class="text-xs text-gray-400">{{ row.itemCode }}</div>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('billType')" label="单据类型" width="115">
        <template #default="{ row }">
          {{ metaOf(BILL_TYPE_OPTIONS, row.billType).label }}
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('billNo')" prop="billNo" label="单据编号" min-width="150" show-overflow-tooltip />
      <el-table-column v-if="isListColVisible('direction')" label="方向" width="80" align="center">
        <template #default="{ row }">
          <el-tag :type="metaOf(DIRECTION_OPTIONS, row.direction).tagType" size="small">
            {{ metaOf(DIRECTION_OPTIONS, row.direction).label }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('qty')" label="变动数量" width="100" align="right">
        <template #default="{ row }">
          <span
            class="tabular-nums font-semibold"
            :class="row.direction === 'in' ? 'text-emerald-700' : 'text-amber-600'"
          >
            {{ row.direction === 'in' ? '+' : '-' }}{{ formatQty(row.qty) }}
          </span>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('beforeQty')" label="变动前" width="90" align="right">
        <template #default="{ row }">
          <span class="tabular-nums text-gray-500">{{ formatQty(row.beforeQty) }}</span>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('afterQty')" label="变动后" width="90" align="right">
        <template #default="{ row }">
          <span class="tabular-nums font-medium">{{ formatQty(row.afterQty) }}</span>
        </template>
      </el-table-column>
      <el-table-column v-if="canViewInvCost && isListColVisible('unitCost')" label="单位成本(未税)" width="120" align="right">
        <template #default="{ row }">
          <span class="tabular-nums">{{ formatMoney(row.unitCost) }}</span>
        </template>
      </el-table-column>
      <el-table-column v-if="canViewInvCost && isListColVisible('amount')" label="变动金额(未税成本)" width="145" align="right">
        <template #default="{ row }">
          <span class="tabular-nums">{{ formatMoney(row.amount) }}</span>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('taxRate')" label="税率(%)" width="85" align="right">
        <template #default="{ row }">
          <span class="tabular-nums">{{ row.taxRate != null ? `${Number(row.taxRate)}%` : '0%' }}</span>
        </template>
      </el-table-column>
      <el-table-column v-if="canViewInvCost && isListColVisible('unitCostWithTax')" label="含税单位成本" width="120" align="right">
        <template #default="{ row }">
          <span class="tabular-nums">{{ formatMoney(row.unitCostWithTax) }}</span>
        </template>
      </el-table-column>
      <el-table-column v-if="canViewInvCost && isListColVisible('taxAmount')" label="变动税额" width="105" align="right">
        <template #default="{ row }">
          <span class="tabular-nums text-gray-500">{{ formatMoney(row.taxAmount) }}</span>
        </template>
      </el-table-column>
      <el-table-column v-if="canViewInvCost && isListColVisible('amountWithTax')" label="变动含税金额" width="125" align="right">
        <template #default="{ row }">
          <span class="tabular-nums">{{ formatMoney(row.amountWithTax) }}</span>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('reversal')" label="红冲" width="70" align="center">
        <template #default="{ row }">
          <el-tag v-if="row.reversalOf" type="danger" size="small">冲销</el-tag>
          <span v-else class="text-gray-300">-</span>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('remark')" prop="remark" label="备注" min-width="140" show-overflow-tooltip />
    </el-table>
  </ListPageLayout>
</template>
