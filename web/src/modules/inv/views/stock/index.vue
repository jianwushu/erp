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
  formatDate,
  formatDateTime,
  formatMoney,
  formatQty,
  getStockDetail,
  listStocks,
  metaOf,
  STOCK_STATUS_OPTIONS,
  toNumber,
  type StockDetailResp,
  type StockView,
} from '../../api'

const { canViewInvCost } = useFieldPerm()

const warehouses = ref<MdmWarehouse[]>([])
const items = ref<MdmItem[]>([])

const { loading, list, total, page, pageSize, query, load, search, reset } = useTable<
  StockView,
  {
    warehouseId: string
    itemId: string
    stockStatus: string
    onlyNonZero: boolean
  }
>(listStocks, {
  warehouseId: '',
  itemId: '',
  stockStatus: '',
  onlyNonZero: true,
})

// ==================== 库存多维明细抽屉（库存分布 / 预留占用 / 出入库流水） ====================

const detailVisible = ref(false)
const detailLoading = ref(false)
const detailTab = ref<'stocks' | 'reserves' | 'ledgers'>('stocks')
const detailAllWh = ref(false)
const detailTarget = ref<StockView | null>(null)
const stockDetail = ref<StockDetailResp | null>(null)

async function loadOptions() {
  const [whRes, itemRes] = await Promise.all([
    listWarehouses(),
    listItems({ page: 1, pageSize: 200 }),
  ])
  warehouses.value = unwrapList(whRes)
  items.value = unwrapList(itemRes)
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
          <el-select v-model="query.warehouseId" clearable filterable placeholder="全部仓库" style="width: 180px">
            <el-option v-for="w in warehouses" :key="w.id" :label="`${w.whCode} ${w.whName}`" :value="w.id" />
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
          <el-button type="primary" @click="search">查询</el-button>
          <el-button @click="reset">重置</el-button>
        </el-form-item>
      </el-form>
    </el-card>

    <el-card shadow="never">
      <div class="mb-3 flex items-center justify-between">
        <div class="text-sm font-medium text-gray-700">
          实时库存台账（点击「明细」可查看分仓/分批次分布、预留占用与近期出入库流水）
        </div>
        <el-button size="small" @click="load">刷新</el-button>
      </div>

      <el-table v-loading="loading" :data="list" border stripe size="small">
        <el-table-column label="仓库" min-width="130" show-overflow-tooltip>
          <template #default="{ row }">
            <div class="font-medium">{{ row.whName || row.warehouseId }}</div>
            <div v-if="row.whCode" class="text-xs text-gray-400">{{ row.whCode }}</div>
          </template>
        </el-table-column>
        <el-table-column label="物料" min-width="200" show-overflow-tooltip>
          <template #default="{ row }">
            <el-link type="primary" @click="openStockDetail(row)">
              {{ row.itemName || row.itemId }}
            </el-link>
            <div class="text-xs text-gray-400">
              {{ row.itemCode }}<span v-if="row.spec"> · {{ row.spec }}</span>
            </div>
          </template>
        </el-table-column>
        <el-table-column prop="unitName" label="单位" width="70" align="center">
          <template #default="{ row }">{{ row.unitName || '-' }}</template>
        </el-table-column>
        <el-table-column label="批次" width="120" show-overflow-tooltip>
          <template #default="{ row }">{{ row.batchNo || '-' }}</template>
        </el-table-column>
        <el-table-column label="状态" width="90" align="center">
          <template #default="{ row }">
            <el-tag :type="metaOf(STOCK_STATUS_OPTIONS, row.stockStatus).tagType" size="small">
              {{ metaOf(STOCK_STATUS_OPTIONS, row.stockStatus).label }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column label="现存" width="95" align="right">
          <template #default="{ row }">
            <span class="tabular-nums font-medium">{{ formatQty(row.onHandQty) }}</span>
          </template>
        </el-table-column>
        <el-table-column label="预留" width="90" align="right">
          <template #default="{ row }">
            <span class="tabular-nums text-amber-600">{{ formatQty(row.reservedQty) }}</span>
          </template>
        </el-table-column>
        <el-table-column label="可用" width="95" align="right">
          <template #default="{ row }">
            <span class="tabular-nums font-semibold" :class="toNumber(row.availableQty) < 0 ? 'text-red-600' : 'text-emerald-700'">
              {{ formatQty(row.availableQty) }}
            </span>
          </template>
        </el-table-column>
        <el-table-column label="在途" width="85" align="right">
          <template #default="{ row }">
            <span class="tabular-nums text-gray-600">{{ formatQty(row.inTransitQty) }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="canViewInvCost" label="移动均价(成本)" width="125" align="right">
          <template #header>
            <el-tooltip content="存货核算成本默认不含进项税（受业务参数 pur.tax.deductible 控制）" placement="top">
              <span class="cursor-help border-b border-dashed border-gray-400">移动均价(成本)</span>
            </el-tooltip>
          </template>
          <template #default="{ row }">
            <span class="tabular-nums">{{ formatMoney(row.avgCost) }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="canViewInvCost" label="库存金额(成本)" width="130" align="right">
          <template #header>
            <el-tooltip content="按存货核算成本计算，默认不含进项税（受业务参数 pur.tax.deductible 控制）" placement="top">
              <span class="cursor-help border-b border-dashed border-gray-400">库存金额(成本)</span>
            </el-tooltip>
          </template>
          <template #default="{ row }">
            <span class="tabular-nums">{{ formatMoney(row.stockAmount) }}</span>
          </template>
        </el-table-column>
        <el-table-column label="操作" width="90" fixed="right" align="center">
          <template #default="{ row }">
            <el-button link type="primary" size="small" @click="openStockDetail(row)">明细</el-button>
          </template>
        </el-table-column>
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
              <el-table-column v-if="canViewInvCost" label="移动均价(成本)" width="120" align="right"><template #default="{ row }">{{ formatMoney(row.avgCost) }}</template></el-table-column>
              <el-table-column v-if="canViewInvCost" label="库存金额(成本)" width="125" align="right"><template #default="{ row }">{{ formatMoney(row.stockAmount) }}</template></el-table-column>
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
              <el-table-column v-if="canViewInvCost" label="金额" width="105" align="right">
                <template #default="{ row }">{{ formatMoney(row.amount) }}</template>
              </el-table-column>
            </el-table>
          </el-tab-pane>
        </el-tabs>
      </div>
    </el-drawer>
  </div>
</template>
