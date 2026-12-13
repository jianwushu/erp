<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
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
  formatMoney,
  formatQty,
  listStocks,
  listSupplyDemand,
  metaOf,
  STOCK_STATUS_OPTIONS,
  SUPPLY_STAGE_OPTIONS,
  toNumber,
  type StockView,
  type SupplyDemandItem,
} from '../../api'

const router = useRouter()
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

// 右侧流程中供需抽屉
const sdDrawerVisible = ref(false)
const sdLoading = ref(false)
const sdDirection = ref<'in' | 'out'>('in')
const sdIncludeDraft = ref(false)
const sdTarget = ref<StockView | null>(null)
const sdList = ref<SupplyDemandItem[]>([])

async function loadOptions() {
  const [whRes, itemRes] = await Promise.all([
    listWarehouses(),
    listItems({ page: 1, pageSize: 200 }),
  ])
  warehouses.value = unwrapList(whRes)
  items.value = unwrapList(itemRes)
}

async function openSupplyDemand(row: StockView, direction: 'in' | 'out') {
  sdTarget.value = row
  sdDirection.value = direction
  sdIncludeDraft.value = false
  sdDrawerVisible.value = true
  await loadSupplyDemand()
}

async function loadSupplyDemand() {
  if (!sdTarget.value) return
  sdLoading.value = true
  try {
    const res = await listSupplyDemand({
      itemId: sdTarget.value.itemId,
      warehouseId: sdTarget.value.warehouseId,
      direction: sdDirection.value,
      includeDraft: sdIncludeDraft.value,
    })
    sdList.value = unwrapList(res)
  } finally {
    sdLoading.value = false
  }
}

function goProjection(row: StockView) {
  router.push({
    path: '/inv/projection',
    query: {
      itemId: row.itemId,
      warehouseId: row.warehouseId,
    },
  })
}

function projectedValue(row: StockView): number {
  if (row.projectedAvailableQty !== undefined && row.projectedAvailableQty !== null) {
    return toNumber(row.projectedAvailableQty)
  }
  return (
    toNumber(row.availableQty) +
    toNumber(row.expectedInQty) -
    toNumber(row.expectedOutQty)
  )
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
        <el-form-item label="物料">
          <el-select
            v-model="query.itemId"
            clearable
            filterable
            placeholder="全部物料"
            style="width: 220px"
          >
            <el-option
              v-for="it in items"
              :key="it.id"
              :label="`${it.itemCode} ${it.itemName}`"
              :value="it.id"
            />
          </el-select>
        </el-form-item>
        <el-form-item label="库存状态">
          <el-select
            v-model="query.stockStatus"
            clearable
            placeholder="全部状态"
            style="width: 130px"
          >
            <el-option
              v-for="opt in STOCK_STATUS_OPTIONS"
              :key="opt.value"
              :label="opt.label"
              :value="opt.value"
            />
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
          实时库存台账（点击「预计入 / 预计出」数值可穿透查看流程中单据）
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
        <el-table-column label="物料" min-width="190" show-overflow-tooltip>
          <template #default="{ row }">
            <div class="font-medium">{{ row.itemName || row.itemId }}</div>
            <div class="text-xs text-gray-400">
              {{ row.itemCode }}<span v-if="row.spec"> · {{ row.spec }}</span>
            </div>
          </template>
        </el-table-column>
        <el-table-column prop="unitName" label="单位" width="70" align="center">
          <template #default="{ row }">{{ row.unitName || '-' }}</template>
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
            <span
              class="tabular-nums font-semibold"
              :class="toNumber(row.availableQty) < 0 ? 'text-red-600' : 'text-emerald-700'"
            >
              {{ formatQty(row.availableQty) }}
            </span>
          </template>
        </el-table-column>
        <el-table-column label="在途" width="85" align="right">
          <template #default="{ row }">
            <span class="tabular-nums text-gray-600">{{ formatQty(row.inTransitQty) }}</span>
          </template>
        </el-table-column>
        <el-table-column label="预计入" width="95" align="right">
          <template #default="{ row }">
            <el-button
              link
              type="success"
              class="tabular-nums font-medium"
              @click="openSupplyDemand(row, 'in')"
            >
              +{{ formatQty(row.expectedInQty) }}
            </el-button>
          </template>
        </el-table-column>
        <el-table-column label="预计出" width="95" align="right">
          <template #default="{ row }">
            <el-button
              link
              type="warning"
              class="tabular-nums font-medium"
              @click="openSupplyDemand(row, 'out')"
            >
              -{{ formatQty(row.expectedOutQty) }}
            </el-button>
          </template>
        </el-table-column>
        <el-table-column label="预计可用" width="105" align="right">
          <template #default="{ row }">
            <span
              class="tabular-nums font-bold"
              :class="projectedValue(row) < 0 ? 'text-red-600' : 'text-blue-700'"
            >
              {{ formatQty(projectedValue(row)) }}
            </span>
          </template>
        </el-table-column>
        <el-table-column v-if="canViewInvCost" label="移动均价" width="105" align="right">
          <template #default="{ row }">
            <span class="tabular-nums">{{ formatMoney(row.avgCost) }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="canViewInvCost" label="库存金额" width="120" align="right">
          <template #default="{ row }">
            <span class="tabular-nums">{{ formatMoney(row.stockAmount) }}</span>
          </template>
        </el-table-column>
        <el-table-column label="操作" width="110" fixed="right" align="center">
          <template #default="{ row }">
            <el-button
              v-perm="'inv:projection:list'"
              link
              type="primary"
              size="small"
              @click="goProjection(row)"
            >
              时间轴推演
            </el-button>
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

    <!-- 流程中供需明细抽屉 -->
    <el-drawer
      v-model="sdDrawerVisible"
      :title="
        sdDirection === 'in'
          ? '流程中预计入库明细'
          : '流程中预计出库明细'
      "
      size="680px"
    >
      <div v-if="sdTarget" class="mb-3 flex flex-wrap items-center justify-between gap-2 rounded bg-gray-50 p-3 text-sm">
        <div>
          <span class="font-medium">{{ sdTarget.itemCode }} {{ sdTarget.itemName }}</span>
          <span class="ml-3 text-gray-500">仓库：{{ sdTarget.whName || sdTarget.warehouseId }}</span>
        </div>
        <div class="flex items-center gap-3">
          <el-checkbox v-model="sdIncludeDraft" @change="loadSupplyDemand">
            包含草稿预览
          </el-checkbox>
          <el-button
            v-perm="'inv:projection:list'"
            type="primary"
            link
            size="small"
            @click="goProjection(sdTarget)"
          >
            查看时间轴推演
          </el-button>
        </div>
      </div>

      <el-table v-loading="sdLoading" :data="sdList" border stripe size="small" empty-text="暂无流程中供需单据">
        <el-table-column prop="billNo" label="单据编号" min-width="150" show-overflow-tooltip />
        <el-table-column label="单据类型" width="115">
          <template #default="{ row }">
            {{ metaOf(BILL_TYPE_OPTIONS, row.billType).label }}
          </template>
        </el-table-column>
        <el-table-column label="状态" width="95" align="center">
          <template #default="{ row }">
            <el-tag :type="metaOf(SUPPLY_STAGE_OPTIONS, row.stage).tagType" size="small">
              {{ metaOf(SUPPLY_STAGE_OPTIONS, row.stage).label }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column label="预计日期" width="110" align="center">
          <template #default="{ row }">
            {{ formatDate(row.expectedDate) }}
          </template>
        </el-table-column>
        <el-table-column label="数量" width="100" align="right">
          <template #default="{ row }">
            <span
              class="tabular-nums font-semibold"
              :class="sdDirection === 'in' ? 'text-emerald-700' : 'text-amber-600'"
            >
              {{ sdDirection === 'in' ? '+' : '-' }}{{ formatQty(row.qty) }}
            </span>
          </template>
        </el-table-column>
        <el-table-column prop="remark" label="备注" min-width="110" show-overflow-tooltip />
      </el-table>
    </el-drawer>
  </div>
</template>
