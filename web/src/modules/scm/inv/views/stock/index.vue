<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { Refresh, Search } from '@element-plus/icons-vue'
import { useTable } from '@/kernel/composables/useTable'
import { ListPageLayout, useColumnConfig, useFieldPerm, type ColumnDef } from '@/erp-kit'
import {
  formatLocationLabel,
  normalizeLocationId,
} from '../../../composables/useWarehouseLocations'
import {
  BILL_TYPE_OPTIONS,
  formatDate,
  formatDateTime,
  formatMoney,
  formatQty,
  getInvOptions,
  getStockDetail,
  listStocks,
  metaOf,
  STOCK_STATUS_OPTIONS,
  toNumber,
  type InvItemOption,
  type InvLocationOption,
  type InvWarehouseOption,
  type StockDetailResp,
  type StockView,
} from '../../api'

const { canViewInvCost } = useFieldPerm()

const route = useRoute()
const warehouses = ref<InvWarehouseOption[]>([])
const items = ref<InvItemOption[]>([])
const locations = ref<InvLocationOption[]>([])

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
  StockView,
  {
    warehouseId: string
    locationId: string
    itemId: string
    stockStatus: string
    onlyNonZero: boolean
  }
>(listStocks, {
  warehouseId: '',
  locationId: '',
  itemId: '',
  stockStatus: '',
  onlyNonZero: true,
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

// ==================== 库存多维明细抽屉（库存分布 / 预留占用 / 出入库流水） ====================

const detailVisible = ref(false)
const detailLoading = ref(false)
const detailTab = ref<'stocks' | 'reserves' | 'ledgers'>('stocks')
const detailAllWh = ref(false)
const detailTarget = ref<StockView | null>(null)
const stockDetail = ref<StockDetailResp | null>(null)

async function loadOptions() {
  const opt = await getInvOptions()
  warehouses.value = opt.warehouses || []
  items.value = opt.items || []
  locations.value = opt.locations || []
}

async function openStockDetail(row: StockView) {
  detailTarget.value = row
  detailTab.value = 'stocks'
  detailAllWh.value = false
  detailVisible.value = true
  await fetchStockDetail()
}

async function fetchStockDetail() {
  if (!detailTarget.value) return
  detailLoading.value = true
  try {
    stockDetail.value = await getStockDetail({
      itemId: detailTarget.value.itemId,
      warehouseId: detailAllWh.value ? undefined : detailTarget.value.warehouseId,
      ledgerLimit: 50,
    })
  } finally {
    detailLoading.value = false
  }
}

async function applyRouteQuery() {
  // 支持从销售订单等上游单据带参跳转：?warehouseId=&itemId=
  const qWh = typeof route.query.warehouseId === 'string' ? route.query.warehouseId : ''
  const qItem = typeof route.query.itemId === 'string' ? route.query.itemId : ''
  query.warehouseId = qWh
  query.itemId = qItem
}

watch(
  () => [route.query.warehouseId, route.query.itemId],
  async () => {
    if (route.path !== '/inv/stock') return
    await applyRouteQuery()
    await load()
  },
)

onMounted(async () => {
  await loadOptions()
  await applyRouteQuery()
  await load()
})

const allListColumns: ColumnDef[] = [
  { key: 'warehouse', label: '仓库', locked: true },
  { key: 'location', label: '库位' },
  { key: 'item', label: '物料', locked: true },
  { key: 'unitName', label: '单位' },
  { key: 'batchNo', label: '批次' },
  { key: 'stockStatus', label: '状态' },
  { key: 'onHandQty', label: '现存' },
  { key: 'reservedQty', label: '预留' },
  { key: 'availableQty', label: '可用' },
  { key: 'inTransitQty', label: '在途' },
  { key: 'avgCost', label: '移动均价(未税成本)' },
  { key: 'stockAmount', label: '库存金额(未税成本)' },
  { key: 'avgCostWithTax', label: '含税移动均价', defaultVisible: false },
  { key: 'stockTaxAmount', label: '库存税额', defaultVisible: false },
  { key: 'stockAmountWithTax', label: '含税库存金额', defaultVisible: false },
]

const listColumnDefs = computed<ColumnDef[]>(() =>
  allListColumns.filter((c) => {
    if (
      (c.key === 'avgCost' ||
        c.key === 'stockAmount' ||
        c.key === 'avgCostWithTax' ||
        c.key === 'stockTaxAmount' ||
        c.key === 'stockAmountWithTax') &&
      !canViewInvCost.value
    )
      return false
    return true
  }),
)

const {
  visibleKeys: listVisibleKeys,
  isVisible: isListColVisible,
  resetColumns: resetListColumns,
} = useColumnConfig('inv.stock.list', allListColumns)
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
            style="width: 180px"
            @change="handleFilterWhChange"
          >
            <el-option v-for="w in warehouses" :key="w.id" :label="`${w.whCode} ${w.whName}`" :value="w.id" />
          </el-select>
        </el-form-item>
        <el-form-item label="库位">
          <el-select
            v-model="query.locationId"
            clearable
            filterable
            placeholder="全部库位"
            style="width: 180px"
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
          <el-select v-model="query.itemId" clearable filterable placeholder="全部物料" style="width: 220px">
            <el-option v-for="it in items" :key="it.id" :label="`${it.itemCode} ${it.itemName}`" :value="it.id" />
          </el-select>
        </el-form-item>
        <el-form-item label="库存状态">
          <el-select v-model="query.stockStatus" clearable placeholder="全部状态" style="width: 130px">
            <el-option v-for="opt in STOCK_STATUS_OPTIONS" :key="opt.value" :label="opt.label" :value="opt.value" />
          </el-select>
        </el-form-item>
        <el-form-item>
          <el-checkbox v-model="query.onlyNonZero" @change="search">仅看有库存</el-checkbox>
        </el-form-item>
        <el-form-item>
          <el-button type="primary" :icon="Search" @click="search">查询</el-button>
          <el-button :icon="Refresh" @click="reset">重置</el-button>
        </el-form-item>
      </el-form>
    </template>

    <template #toolbar>
      <div class="text-sm font-medium text-slate-600">
        实时库存台账（点击「明细」可查看分仓/分批次分布、预留占用与近期出入库流水）
      </div>
    </template>

    <el-table v-loading="loading" :data="list" height="100%" border stripe>
      <el-table-column v-if="isListColVisible('warehouse')" label="仓库" min-width="140" show-overflow-tooltip>
        <template #default="{ row }">
          <div class="font-medium">{{ row.whName || row.warehouseId }}</div>
          <div v-if="row.whCode" class="text-xs text-gray-400">{{ row.whCode }}</div>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('location')" label="库位" min-width="140" show-overflow-tooltip>
        <template #default="{ row }">
          <template v-if="row.locCode || row.locName">
            <div class="font-medium">{{ row.locName || row.locCode }}</div>
            <div v-if="row.locCode && row.locName" class="text-xs text-gray-400">{{ row.locCode }}</div>
          </template>
          <span v-else class="text-gray-400">{{ formatLocation(row.locationId) }}</span>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('item')" label="物料" min-width="210" show-overflow-tooltip>
        <template #default="{ row }">
          <el-link type="primary" @click="openStockDetail(row)">
            {{ row.itemName || row.itemId }}
          </el-link>
          <div class="text-xs text-gray-400">
            {{ row.itemCode }}<span v-if="row.spec"> · {{ row.spec }}</span>
          </div>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('unitName')" prop="unitName" label="单位" width="70" align="center">
        <template #default="{ row }">{{ row.unitName || '-' }}</template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('batchNo')" label="批次" min-width="125" show-overflow-tooltip>
        <template #default="{ row }">{{ row.batchNo || '-' }}</template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('stockStatus')" label="状态" width="90" align="center">
        <template #default="{ row }">
          <el-tag :type="metaOf(STOCK_STATUS_OPTIONS, row.stockStatus).tagType" size="small">
            {{ metaOf(STOCK_STATUS_OPTIONS, row.stockStatus).label }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('onHandQty')" label="现存" width="95" align="right">
        <template #default="{ row }">
          <span class="tabular-nums font-medium">{{ formatQty(row.onHandQty) }}</span>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('reservedQty')" label="预留" width="90" align="right">
        <template #default="{ row }">
          <span class="tabular-nums text-amber-600">{{ formatQty(row.reservedQty) }}</span>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('availableQty')" label="可用" width="95" align="right">
        <template #default="{ row }">
          <span class="tabular-nums font-semibold" :class="toNumber(row.availableQty) < 0 ? 'text-red-600' : 'text-emerald-700'">
            {{ formatQty(row.availableQty) }}
          </span>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('inTransitQty')" label="在途" width="85" align="right">
        <template #default="{ row }">
          <span class="tabular-nums text-gray-600">{{ formatQty(row.inTransitQty) }}</span>
        </template>
      </el-table-column>
      <el-table-column v-if="canViewInvCost && isListColVisible('avgCost')" label="移动均价(未税成本)" width="145" align="right">
        <template #header>
          <el-tooltip content="存货核算成本默认不含进项税（受业务参数 pur.tax.deductible 控制）" placement="top">
            <span class="cursor-help border-b border-dashed border-gray-400">移动均价(未税成本)</span>
          </el-tooltip>
        </template>
        <template #default="{ row }">
          <span class="tabular-nums">{{ formatMoney(row.avgCost) }}</span>
        </template>
      </el-table-column>
      <el-table-column v-if="canViewInvCost && isListColVisible('stockAmount')" label="库存金额(未税成本)" width="150" align="right">
        <template #header>
          <el-tooltip content="按存货核算成本计算，默认不含进项税（受业务参数 pur.tax.deductible 控制）" placement="top">
            <span class="cursor-help border-b border-dashed border-gray-400">库存金额(未税成本)</span>
          </el-tooltip>
        </template>
        <template #default="{ row }">
          <span class="tabular-nums">{{ formatMoney(row.stockAmount) }}</span>
        </template>
      </el-table-column>
      <el-table-column v-if="canViewInvCost && isListColVisible('avgCostWithTax')" label="含税移动均价" width="125" align="right">
        <template #default="{ row }">
          <span class="tabular-nums">{{ formatMoney(row.avgCostWithTax) }}</span>
        </template>
      </el-table-column>
      <el-table-column v-if="canViewInvCost && isListColVisible('stockTaxAmount')" label="库存税额" width="110" align="right">
        <template #default="{ row }">
          <span class="tabular-nums text-gray-500">{{ formatMoney(row.stockTaxAmount) }}</span>
        </template>
      </el-table-column>
      <el-table-column v-if="canViewInvCost && isListColVisible('stockAmountWithTax')" label="含税库存金额" width="125" align="right">
        <template #default="{ row }">
          <span class="tabular-nums">{{ formatMoney(row.stockAmountWithTax) }}</span>
        </template>
      </el-table-column>
      <el-table-column label="操作" width="90" fixed="right" align="center">
        <template #default="{ row }">
          <div class="erp-row-actions">
            <el-button link type="primary" @click="openStockDetail(row)">明细</el-button>
          </div>
        </template>
      </el-table-column>
    </el-table>

    <template #extra>

    <!-- 物料实时库存多维明细抽屉 -->
    <el-drawer
      v-model="detailVisible"
      :title="`库存多维明细 · ${stockDetail?.itemCode || detailTarget?.itemCode || ''} ${stockDetail?.itemName || detailTarget?.itemName || ''}`"
      size="78%"
      destroy-on-close
    >
      <div v-loading="detailLoading" class="space-y-4">
        <div class="flex flex-wrap items-center justify-between gap-3 rounded bg-gray-50 p-3">
          <div class="flex flex-wrap items-center gap-6 text-sm">
            <div><span class="text-gray-500">现存合计：</span><b class="tabular-nums">{{ formatQty(stockDetail?.totalOnHand) }}</b></div>
            <div><span class="text-gray-500">预留合计：</span><b class="tabular-nums text-amber-600">{{ formatQty(stockDetail?.totalReserved) }}</b></div>
            <div><span class="text-gray-500">可用合计：</span><b class="tabular-nums text-emerald-700">{{ formatQty(stockDetail?.totalAvailable) }}</b></div>
            <div><span class="text-gray-500">在途合计：</span><b class="tabular-nums text-blue-600">{{ formatQty(stockDetail?.totalInTransit) }}</b></div>
          </div>
          <el-checkbox v-model="detailAllWh" @change="fetchStockDetail">查看全部仓库分布</el-checkbox>
        </div>

        <el-tabs v-model="detailTab">
          <el-tab-pane :label="`库存分布 (${stockDetail?.stocks?.length || 0})`" name="stocks">
            <el-table :data="stockDetail?.stocks || []" border stripe size="small" empty-text="暂无库存记录">
              <el-table-column prop="whName" label="仓库" min-width="130" />
              <el-table-column label="库位" min-width="130" show-overflow-tooltip>
                <template #default="{ row }">{{ formatLocation(row.locationId, row.locCode, row.locName) }}</template>
              </el-table-column>
              <el-table-column label="批次号" width="130">
                <template #default="{ row }">{{ row.batchNo || '-' }}</template>
              </el-table-column>
              <el-table-column label="效期" width="105" align="center">
                <template #default="{ row }">{{ formatDate(row.expiryDate) }}</template>
              </el-table-column>
              <el-table-column label="状态" width="85" align="center">
                <template #default="{ row }">
                  <el-tag :type="metaOf(STOCK_STATUS_OPTIONS, row.stockStatus).tagType" size="small">
                    {{ metaOf(STOCK_STATUS_OPTIONS, row.stockStatus).label }}
                  </el-tag>
                </template>
              </el-table-column>
              <el-table-column label="现存" width="90" align="right"><template #default="{ row }">{{ formatQty(row.onHandQty) }}</template></el-table-column>
              <el-table-column label="预留" width="90" align="right"><template #default="{ row }">{{ formatQty(row.reservedQty) }}</template></el-table-column>
              <el-table-column label="可用" width="90" align="right"><template #default="{ row }">{{ formatQty(row.availableQty) }}</template></el-table-column>
              <el-table-column v-if="canViewInvCost" label="移动均价(未税成本)" width="140" align="right"><template #default="{ row }">{{ formatMoney(row.avgCost) }}</template></el-table-column>
              <el-table-column v-if="canViewInvCost" label="库存金额(未税成本)" width="145" align="right"><template #default="{ row }">{{ formatMoney(row.stockAmount) }}</template></el-table-column>
              <el-table-column v-if="canViewInvCost" label="库存税额" width="105" align="right"><template #default="{ row }">{{ formatMoney(row.stockTaxAmount) }}</template></el-table-column>
              <el-table-column v-if="canViewInvCost" label="含税库存金额" width="120" align="right"><template #default="{ row }">{{ formatMoney(row.stockAmountWithTax) }}</template></el-table-column>
            </el-table>
          </el-tab-pane>

          <el-tab-pane :label="`预留占用 (${stockDetail?.reserves?.length || 0})`" name="reserves">
            <el-table :data="stockDetail?.reserves || []" border stripe size="small" empty-text="暂无生效中预留占用">
              <el-table-column label="来源单据类型" width="120">
                <template #default="{ row }">{{ metaOf(BILL_TYPE_OPTIONS, row.billType).label }}</template>
              </el-table-column>
              <el-table-column prop="billNo" label="来源单号" min-width="150" />
              <el-table-column prop="reserveType" label="预留类型" width="90" align="center" />
              <el-table-column label="预留总量" width="95" align="right"><template #default="{ row }">{{ formatQty(row.qty) }}</template></el-table-column>
              <el-table-column label="已核销" width="90" align="right"><template #default="{ row }">{{ formatQty(row.consumedQty) }}</template></el-table-column>
              <el-table-column label="已释放" width="90" align="right"><template #default="{ row }">{{ formatQty(row.releasedQty) }}</template></el-table-column>
              <el-table-column label="状态" width="85" align="center">
                <template #default="{ row }">
                  <el-tag :type="row.status === 'active' ? 'warning' : 'info'" size="small">{{ row.status }}</el-tag>
                </template>
              </el-table-column>
            </el-table>
          </el-tab-pane>

          <el-tab-pane :label="`近期出入库流水 (${stockDetail?.ledgers?.length || 0})`" name="ledgers">
            <el-table :data="stockDetail?.ledgers || []" border stripe size="small" empty-text="暂无库存流水">
              <el-table-column label="过账时间" width="155">
                <template #default="{ row }">{{ formatDateTime(row.postedAt) }}</template>
              </el-table-column>
              <el-table-column prop="whName" label="仓库" width="120" show-overflow-tooltip />
              <el-table-column label="库位" width="130" show-overflow-tooltip>
                <template #default="{ row }">{{ formatLocation(row.locationId, row.locCode, row.locName) }}</template>
              </el-table-column>
              <el-table-column label="单据类型" width="115">
                <template #default="{ row }">{{ metaOf(BILL_TYPE_OPTIONS, row.billType).label }}</template>
              </el-table-column>
              <el-table-column prop="billNo" label="单据号" min-width="145" />
              <el-table-column label="方向" width="70" align="center">
                <template #default="{ row }">
                  <el-tag :type="row.direction === 'in' ? 'success' : 'warning'" size="small">
                    {{ row.direction === 'in' ? '入库' : '出库' }}
                  </el-tag>
                </template>
              </el-table-column>
              <el-table-column label="数量" width="90" align="right">
                <template #default="{ row }">
                  <span :class="row.direction === 'in' ? 'text-emerald-700' : 'text-amber-600'">
                    {{ row.direction === 'in' ? '+' : '-' }}{{ formatQty(row.qty) }}
                  </span>
                </template>
              </el-table-column>
              <el-table-column label="变动前 → 后" width="135" align="right">
                <template #default="{ row }">{{ formatQty(row.beforeQty) }} → {{ formatQty(row.afterQty) }}</template>
              </el-table-column>
              <el-table-column v-if="canViewInvCost" label="变动金额(未税成本)" width="140" align="right">
                <template #default="{ row }">{{ formatMoney(row.amount) }}</template>
              </el-table-column>
              <el-table-column v-if="canViewInvCost" label="税额" width="95" align="right">
                <template #default="{ row }">{{ formatMoney(row.taxAmount) }}</template>
              </el-table-column>
              <el-table-column v-if="canViewInvCost" label="变动含税金额" width="120" align="right">
                <template #default="{ row }">{{ formatMoney(row.amountWithTax) }}</template>
              </el-table-column>
            </el-table>
          </el-tab-pane>
        </el-tabs>
      </div>
    </el-drawer>
    </template>
  </ListPageLayout>
</template>
