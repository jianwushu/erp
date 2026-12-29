<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { Refresh, Search } from '@element-plus/icons-vue'
import { useTable } from '@/kernel/composables/useTable'
import { ERP_FIELD_PERMS, ListPageLayout, RemoteSelect, sortNumeric, useColumnConfig, useFieldPerm, type ColumnDef } from '@/erp-kit'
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
  pageInvItems,
  type InvLocationOption,
  type InvWarehouseOption,
  type LedgerView,
} from '@/modules/erp/inv/api'

const { t } = useI18n()
const { canViewInvCost } = useFieldPerm()

const warehouses = ref<InvWarehouseOption[]>([])
const locations = ref<InvLocationOption[]>([])
const dateRange = ref<[string, string] | null>(null)
const warehousesLoaded = ref(false)
const locationsLoaded = ref(false)

async function ensureWarehouses() {
  if (warehousesLoaded.value) return
  const opt = await getInvOptions({ include: ['warehouses'] })
  warehouses.value = opt.warehouses || []
  warehousesLoaded.value = true
}

async function ensureLocations() {
  if (locationsLoaded.value) return
  const opt = await getInvOptions({ include: ['locations'] })
  locations.value = opt.locations || []
  locationsLoaded.value = true
}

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

onMounted(async () => {
  await load()
})

const allListColumns: ColumnDef[] = [
  { key: 'ledgerNo', get label() { return t('inv.ledger.ledgerNo') }, locked: true },
  { key: 'postedAt', get label() { return t('inv.ledger.postedAt') } },
  { key: 'postedByName', get label() { return t('inv.ledger.postedBy') } },
  { key: 'warehouse', get label() { return t('inv.common.warehouse') } },
  { key: 'location', get label() { return t('inv.common.location') } },
  { key: 'item', get label() { return t('inv.common.item') } },
  { key: 'billType', get label() { return t('inv.common.billType') } },
  { key: 'billNo', get label() { return t('inv.common.billNo') } },
  { key: 'direction', get label() { return t('inv.ledger.direction') } },
  { key: 'qty', get label() { return t('inv.ledger.changeQty') } },
  { key: 'beforeQty', get label() { return t('inv.ledger.beforeQty') } },
  { key: 'afterQty', get label() { return t('inv.ledger.afterQty') } },
  { key: 'unitCost', get label() { return t('inv.ledger.unitCostExclTax') }, perm: ERP_FIELD_PERMS.INV_COST },
  { key: 'amount', get label() { return t('inv.ledger.changeAmountExclTax') }, perm: ERP_FIELD_PERMS.INV_COST },
  { key: 'taxRate', get label() { return t('inv.common.taxRate') }, defaultVisible: false, perm: ERP_FIELD_PERMS.INV_COST },
  { key: 'unitCostWithTax', get label() { return t('inv.ledger.unitCostInclTax') }, defaultVisible: false, perm: ERP_FIELD_PERMS.INV_COST },
  { key: 'taxAmount', get label() { return t('inv.ledger.changeTaxAmount') }, defaultVisible: false, perm: ERP_FIELD_PERMS.INV_COST },
  { key: 'amountWithTax', get label() { return t('inv.ledger.changeAmountInclTax') }, defaultVisible: false, perm: ERP_FIELD_PERMS.INV_COST },
  { key: 'reversal', get label() { return t('inv.ledger.reversal') } },
  { key: 'remark', get label() { return t('inv.common.remark') } },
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
        <el-form-item :label="t('inv.common.warehouse')">
          <el-select
            v-model="query.warehouseId"
            clearable
            filterable
            :placeholder="t('inv.common.allWarehouses')"
            style="width: 170px"
            @visible-change="(v: boolean) => v && ensureWarehouses()"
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
        <el-form-item :label="t('inv.common.location')">
          <el-select
            v-model="query.locationId"
            clearable
            filterable
            :placeholder="t('inv.common.allLocations')"
            style="width: 170px"
            @visible-change="(v: boolean) => v && ensureLocations()"
          >
            <el-option
              v-for="loc in filterLocations"
              :key="loc.id"
              :label="formatLocationLabel(loc)"
              :value="loc.id"
            />
          </el-select>
        </el-form-item>
        <el-form-item :label="t('inv.common.item')">
          <RemoteSelect
            v-model="query.itemId"
            :fetcher="pageInvItems"
            :label-formatter="(it: any) => `${it.itemCode} ${it.itemName}`"
            clearable
            :placeholder="t('inv.common.allItems')"
            style="width: 200px"
          />
        </el-form-item>
        <el-form-item :label="t('inv.common.billType')">
          <el-select
            v-model="query.billType"
            clearable
            filterable
            :placeholder="t('inv.common.allTypes')"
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
        <el-form-item :label="t('inv.ledger.direction')">
          <el-select v-model="query.direction" clearable :placeholder="t('inv.common.all')" style="width: 100px">
            <el-option
              v-for="opt in DIRECTION_OPTIONS"
              :key="opt.value"
              :label="opt.label"
              :value="opt.value"
            />
          </el-select>
        </el-form-item>
        <el-form-item :label="t('inv.common.billNoShort')">
          <el-input
            v-model="query.billNo"
            clearable
            :placeholder="t('inv.common.billNo')"
            style="width: 150px"
            @keyup.enter="search"
          />
        </el-form-item>
        <el-form-item :label="t('inv.common.date')">
          <el-date-picker
            v-model="dateRange"
            type="daterange"
            value-format="YYYY-MM-DD"
            :start-placeholder="t('inv.common.startDate')"
            :end-placeholder="t('inv.common.endDate')"
            style="width: 240px"
            @change="handleDateChange"
          />
        </el-form-item>
        <el-form-item>
          <el-button type="primary" :icon="Search" @click="search">{{ t('inv.common.search') }}</el-button>
          <el-button :icon="Refresh" @click="handleReset">{{ t('inv.common.reset') }}</el-button>
        </el-form-item>
      </el-form>
    </template>

    <el-table v-loading="loading" :data="list" height="100%" border stripe>
      <el-table-column v-if="isListColVisible('ledgerNo')" prop="ledgerNo" sortable :label="t('inv.ledger.ledgerNo')" width="160" fixed="left" show-overflow-tooltip />
      <el-table-column v-if="isListColVisible('postedAt')" prop="postedAt" sortable :label="t('inv.ledger.postedAt')" width="155" align="center">
        <template #default="{ row }">{{ formatDateTime(row.postedAt) }}</template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('postedByName')" prop="postedByName" sortable :label="t('inv.ledger.postedBy')" width="110" show-overflow-tooltip>
        <template #default="{ row }">{{ row.postedByName || '-' }}</template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('warehouse')" prop="whName" sortable :label="t('inv.common.warehouse')" min-width="130" show-overflow-tooltip>
        <template #default="{ row }">{{ row.whName || row.warehouseId }}</template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('location')" prop="locCode" sortable :label="t('inv.common.location')" min-width="140" show-overflow-tooltip>
        <template #default="{ row }">{{ formatLocation(row.locationId, row.locCode, row.locName) }}</template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('item')" prop="itemName" sortable :label="t('inv.common.item')" min-width="180" show-overflow-tooltip>
        <template #default="{ row }">
          <div class="font-medium">{{ row.itemName || row.itemId }}</div>
          <div v-if="row.itemCode" class="text-xs text-gray-400">{{ row.itemCode }}</div>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('billType')" prop="billType" sortable :label="t('inv.common.billType')" width="115">
        <template #default="{ row }">
          {{ metaOf(BILL_TYPE_OPTIONS, row.billType).label }}
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('billNo')" prop="billNo" sortable :label="t('inv.common.billNo')" min-width="150" show-overflow-tooltip />
      <el-table-column v-if="isListColVisible('direction')" prop="direction" sortable :label="t('inv.ledger.direction')" width="80" align="center">
        <template #default="{ row }">
          <el-tag :type="metaOf(DIRECTION_OPTIONS, row.direction).tagType" size="small">
            {{ metaOf(DIRECTION_OPTIONS, row.direction).label }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('qty')" prop="qty" sortable :sort-method="sortNumeric('qty')" :label="t('inv.ledger.changeQty')" width="100" align="right">
        <template #default="{ row }">
          <span
            class="tabular-nums font-semibold"
            :class="row.direction === 'in' ? 'text-emerald-700' : 'text-amber-600'"
          >
            {{ row.direction === 'in' ? '+' : '-' }}{{ formatQty(row.qty) }}
          </span>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('beforeQty')" prop="beforeQty" sortable :sort-method="sortNumeric('beforeQty')" :label="t('inv.ledger.beforeQty')" width="90" align="right">
        <template #default="{ row }">
          <span class="tabular-nums text-gray-500">{{ formatQty(row.beforeQty) }}</span>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('afterQty')" prop="afterQty" sortable :sort-method="sortNumeric('afterQty')" :label="t('inv.ledger.afterQty')" width="90" align="right">
        <template #default="{ row }">
          <span class="tabular-nums font-medium">{{ formatQty(row.afterQty) }}</span>
        </template>
      </el-table-column>
      <el-table-column v-if="canViewInvCost && isListColVisible('unitCost')" prop="unitCost" sortable :sort-method="sortNumeric('unitCost')" :label="t('inv.ledger.unitCostExclTax')" width="120" align="right">
        <template #default="{ row }">
          <span class="tabular-nums">{{ formatMoney(row.unitCost) }}</span>
        </template>
      </el-table-column>
      <el-table-column v-if="canViewInvCost && isListColVisible('amount')" prop="amount" sortable :sort-method="sortNumeric('amount')" :label="t('inv.ledger.changeAmountExclTax')" width="145" align="right">
        <template #default="{ row }">
          <span class="tabular-nums">{{ formatMoney(row.amount) }}</span>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('taxRate')" prop="taxRate" sortable :sort-method="sortNumeric('taxRate')" :label="t('inv.common.taxRate')" width="85" align="right">
        <template #default="{ row }">
          <span class="tabular-nums">{{ row.taxRate != null ? `${Number(row.taxRate)}%` : '0%' }}</span>
        </template>
      </el-table-column>
      <el-table-column v-if="canViewInvCost && isListColVisible('unitCostWithTax')" prop="unitCostWithTax" sortable :sort-method="sortNumeric('unitCostWithTax')" :label="t('inv.ledger.unitCostInclTax')" width="120" align="right">
        <template #default="{ row }">
          <span class="tabular-nums">{{ formatMoney(row.unitCostWithTax) }}</span>
        </template>
      </el-table-column>
      <el-table-column v-if="canViewInvCost && isListColVisible('taxAmount')" prop="taxAmount" sortable :sort-method="sortNumeric('taxAmount')" :label="t('inv.ledger.changeTaxAmount')" width="105" align="right">
        <template #default="{ row }">
          <span class="tabular-nums text-gray-500">{{ formatMoney(row.taxAmount) }}</span>
        </template>
      </el-table-column>
      <el-table-column v-if="canViewInvCost && isListColVisible('amountWithTax')" prop="amountWithTax" sortable :sort-method="sortNumeric('amountWithTax')" :label="t('inv.ledger.changeAmountInclTax')" width="125" align="right">
        <template #default="{ row }">
          <span class="tabular-nums">{{ formatMoney(row.amountWithTax) }}</span>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('reversal')" prop="reversalOf" sortable :label="t('inv.ledger.reversal')" width="70" align="center">
        <template #default="{ row }">
          <el-tag v-if="row.reversalOf" type="danger" size="small">{{ t('inv.ledger.reversedTag') }}</el-tag>
          <span v-else class="text-gray-300">-</span>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('remark')" prop="remark" :label="t('inv.common.remark')" min-width="140" show-overflow-tooltip />
    </el-table>
  </ListPageLayout>
</template>
