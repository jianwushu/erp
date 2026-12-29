<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { ElMessage } from 'element-plus'
import { Picture, Refresh, Search } from '@element-plus/icons-vue'
import { useTable } from '@/kernel/composables/useTable'
import { FieldLabel, ListPageLayout, PageTour, RemoteSelect, sortNumeric, useColumnConfig, useFieldPerm, usePageTour, type ColumnDef } from '@/erp-kit'
import { fetchFileObjectUrl } from '@/modules/platform/api'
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
  pageInvItems,
  STOCK_STATUS_OPTIONS,
  toNumber,
  type InvLocationOption,
  type InvWarehouseOption,
  type StockDetailResp,
  type StockView,
} from '@/modules/erp/inv/api'

const { t } = useI18n()
const { canViewInvCost } = useFieldPerm()

const route = useRoute()
const warehouses = ref<InvWarehouseOption[]>([])
const locations = ref<InvLocationOption[]>([])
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

// ==================== 物料缩略图缓存与多图预览 ====================

const thumbUrls = ref<Record<string, string>>({})
const thumbPending = new Set<string>()
const fullUrls = new Map<string, string>()
const viewerVisible = ref(false)
const viewerUrls = ref<string[]>([])
const viewerInitialIndex = ref(0)
const viewerLoading = ref(false)

async function ensureThumb(fileId?: string | null) {
  if (!fileId || thumbUrls.value[fileId] || thumbPending.has(fileId)) return
  thumbPending.add(fileId)
  try {
    const url = await fetchFileObjectUrl(fileId, 'thumb')
    thumbUrls.value = { ...thumbUrls.value, [fileId]: url }
  } catch {
    try {
      const url = await fetchFileObjectUrl(fileId, 'content')
      thumbUrls.value = { ...thumbUrls.value, [fileId]: url }
    } catch {
      // 忽略单张缩略图加载失败
    }
  } finally {
    thumbPending.delete(fileId)
  }
}

function collectRowImageIds(imageFileIds?: string[], coverFileId?: string | null): string[] {
  const seen = new Set<string>()
  const ids: string[] = []
  if (coverFileId && !seen.has(coverFileId)) {
    seen.add(coverFileId)
    ids.push(coverFileId)
  }
  for (const id of imageFileIds || []) {
    if (id && !seen.has(id)) {
      seen.add(id)
      ids.push(id)
    }
  }
  return ids
}

async function openImagePreview(imageFileIds?: string[], coverFileId?: string | null) {
  const ids = collectRowImageIds(imageFileIds, coverFileId)
  if (!ids.length || viewerLoading.value) return
  viewerLoading.value = true
  try {
    const urls = await Promise.all(
      ids.map(async (id) => {
        const cached = fullUrls.get(id)
        if (cached) return cached
        try {
          const url = await fetchFileObjectUrl(id, 'content')
          fullUrls.set(id, url)
          return url
        } catch {
          return thumbUrls.value[id] || ''
        }
      }),
    )
    const valid = urls.filter(Boolean)
    if (!valid.length) {
      ElMessage.error(t('inv.stock.imagePreviewFailed'))
      return
    }
    viewerUrls.value = valid
    viewerInitialIndex.value = 0
    viewerVisible.value = true
  } finally {
    viewerLoading.value = false
  }
}

watch(
  () => list.value,
  (rows) => {
    for (const row of rows) {
      if (row.coverFileId) void ensureThumb(row.coverFileId)
    }
  },
  { immediate: true },
)

onUnmounted(() => {
  for (const url of Object.values(thumbUrls.value)) {
    URL.revokeObjectURL(url)
  }
  for (const url of fullUrls.values()) {
    URL.revokeObjectURL(url)
  }
  fullUrls.clear()
})

// ==================== 库存多维明细抽屉（库存分布 / 预留占用 / 出入库流水） ====================

const detailVisible = ref(false)
const detailLoading = ref(false)
const detailTab = ref<'stocks' | 'reserves' | 'ledgers'>('stocks')
const detailAllWh = ref(false)
const detailTarget = ref<StockView | null>(null)
const stockDetail = ref<StockDetailResp | null>(null)

const detailCoverFileId = computed(() => stockDetail.value?.coverFileId || detailTarget.value?.coverFileId || null)
const detailImageFileIds = computed(() =>
  collectRowImageIds(
    stockDetail.value?.imageFileIds?.length ? stockDetail.value.imageFileIds : detailTarget.value?.imageFileIds,
    detailCoverFileId.value,
  ),
)

watch(detailCoverFileId, (fid) => {
  if (fid) void ensureThumb(fid)
})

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
  await applyRouteQuery()
  await load()
})

const allListColumns: ColumnDef[] = [
  { key: 'warehouse', get label() { return t('inv.common.warehouse') }, locked: true },
  { key: 'location', get label() { return t('inv.common.location') } },
  { key: 'item', get label() { return t('inv.common.item') }, locked: true },
  { key: 'unitName', get label() { return t('inv.common.unit') } },
  { key: 'batchNo', get label() { return t('inv.common.batch') } },
  { key: 'stockStatus', get label() { return t('inv.common.status') } },
  { key: 'onHandQty', get label() { return t('inv.stock.onHand') } },
  { key: 'reservedQty', get label() { return t('inv.stock.reserved') } },
  { key: 'availableQty', get label() { return t('inv.stock.available') } },
  { key: 'inTransitQty', get label() { return t('inv.stock.inTransit') } },
  { key: 'avgCost', get label() { return t('inv.stock.avgCostExclTax') } },
  { key: 'stockAmount', get label() { return t('inv.stock.stockAmountExclTax') } },
  { key: 'avgCostWithTax', get label() { return t('inv.stock.avgCostInclTax') }, defaultVisible: false },
  { key: 'stockTaxAmount', get label() { return t('inv.stock.stockTaxAmount') }, defaultVisible: false },
  { key: 'stockAmountWithTax', get label() { return t('inv.stock.stockAmountInclTax') }, defaultVisible: false },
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

const stockSearchRef = ref<HTMLElement | null>(null)
const stockTour = usePageTour({
  key: 'erp.scm.inv.stock',
  version: 1,
  autoStart: false,
  steps: () => [
    {
      target: () => stockSearchRef.value,
      title: t('inv.stock.tourSearchTitle'),
      description: t('inv.stock.tourSearchDesc'),
      placement: 'bottom',
    },
    {
      title: t('inv.stock.tourFourQtyTitle'),
      description: t('inv.stock.tourFourQtyDesc'),
    },
    {
      title: t('inv.stock.tourDrillTitle'),
      description: t('inv.stock.tourDrillDesc'),
    },
  ],
})
</script>

<template>
  <ListPageLayout
    v-model:visible-keys="listVisibleKeys"
    v-model:page="page"
    v-model:page-size="pageSize"
    :loading="loading"
    :columns="listColumnDefs"
    :total="total"
    show-tour
    @refresh="load"
    @page-change="load"
    @reset-columns="resetListColumns"
    @start-tour="stockTour.start()"
  >
    <template #search>
      <div ref="stockSearchRef">
      <el-form :inline="true" :model="query" @submit.prevent="search">
        <el-form-item :label="t('inv.common.warehouse')">
          <el-select
            v-model="query.warehouseId"
            clearable
            filterable
            :placeholder="t('inv.common.allWarehouses')"
            style="width: 180px"
            @visible-change="(v: boolean) => v && ensureWarehouses()"
            @change="handleFilterWhChange"
          >
            <el-option v-for="w in warehouses" :key="w.id" :label="`${w.whCode} ${w.whName}`" :value="w.id" />
          </el-select>
        </el-form-item>
        <el-form-item :label="t('inv.common.location')">
          <el-select
            v-model="query.locationId"
            clearable
            filterable
            :placeholder="t('inv.common.allLocations')"
            style="width: 180px"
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
            style="width: 220px"
          />
        </el-form-item>
        <el-form-item :label="t('inv.stock.stockStatus')">
          <el-select v-model="query.stockStatus" clearable :placeholder="t('inv.common.allStatuses')" style="width: 130px">
            <el-option v-for="opt in STOCK_STATUS_OPTIONS" :key="opt.value" :label="opt.label" :value="opt.value" />
          </el-select>
        </el-form-item>
        <el-form-item>
          <el-checkbox v-model="query.onlyNonZero" @change="search">{{ t('inv.stock.onlyNonZero') }}</el-checkbox>
        </el-form-item>
        <el-form-item>
          <el-button type="primary" :icon="Search" @click="search">{{ t('inv.common.search') }}</el-button>
          <el-button :icon="Refresh" @click="reset">{{ t('inv.common.reset') }}</el-button>
        </el-form-item>
      </el-form>
      </div>
    </template>

    <template #toolbar>
      <div class="text-sm font-medium text-slate-600">
        {{ t('inv.stock.toolbarHint') }}
      </div>
    </template>

    <el-table v-loading="loading" :data="list" height="100%" border stripe>
      <el-table-column v-if="isListColVisible('warehouse')" prop="whName" sortable :label="t('inv.common.warehouse')" min-width="140" show-overflow-tooltip>
        <template #default="{ row }">
          <div class="font-medium">{{ row.whName || row.warehouseId }}</div>
          <div v-if="row.whCode" class="text-xs text-gray-400">{{ row.whCode }}</div>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('location')" prop="locName" sortable :label="t('inv.common.location')" min-width="140" show-overflow-tooltip>
        <template #default="{ row }">
          <template v-if="row.locCode || row.locName">
            <div class="font-medium">{{ row.locName || row.locCode }}</div>
            <div v-if="row.locCode && row.locName" class="text-xs text-gray-400">{{ row.locCode }}</div>
          </template>
          <span v-else class="text-gray-400">{{ formatLocation(row.locationId) }}</span>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('item')" prop="itemName" sortable :label="t('inv.common.item')" min-width="250">
        <template #default="{ row }">
          <div class="flex items-center gap-2.5">
            <div
              class="relative flex h-9 w-9 shrink-0 items-center justify-center overflow-hidden rounded border bg-slate-50"
              :class="
                row.coverFileId
                  ? 'cursor-pointer border-slate-200 transition hover:border-blue-400 hover:shadow-sm'
                  : 'border-dashed border-slate-200 text-slate-300'
              "
              :title="row.coverFileId ? t('inv.stock.clickPreviewImage') : undefined"
              @click.stop="row.coverFileId && openImagePreview(row.imageFileIds, row.coverFileId)"
            >
              <img
                v-if="row.coverFileId && thumbUrls[row.coverFileId]"
                :src="thumbUrls[row.coverFileId]"
                :alt="row.itemName || row.itemCode || ''"
                class="h-full w-full object-cover"
              />
              <el-icon v-else :size="16"><Picture /></el-icon>
              <span
                v-if="(row.imageFileIds?.length || 0) > 1"
                class="absolute bottom-0 right-0 rounded-tl bg-slate-900/70 px-1 text-[10px] leading-tight text-white"
              >
                {{ row.imageFileIds!.length }}
              </span>
            </div>
            <div class="min-w-0 flex-1">
              <div class="truncate">
                <el-link type="primary" @click="openStockDetail(row)">
                  {{ row.itemName || row.itemId }}
                </el-link>
              </div>
              <div class="truncate text-xs text-gray-400">
                {{ row.itemCode }}<span v-if="row.spec"> · {{ row.spec }}</span>
              </div>
            </div>
          </div>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('unitName')" prop="unitName" sortable :label="t('inv.common.unit')" width="70" align="center">
        <template #default="{ row }">{{ row.unitName || '-' }}</template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('batchNo')" prop="batchNo" sortable :label="t('inv.common.batch')" min-width="125" show-overflow-tooltip>
        <template #default="{ row }">{{ row.batchNo || '-' }}</template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('stockStatus')" prop="stockStatus" sortable :label="t('inv.common.status')" width="90" align="center">
        <template #default="{ row }">
          <el-tag :type="metaOf(STOCK_STATUS_OPTIONS, row.stockStatus).tagType" size="small">
            {{ metaOf(STOCK_STATUS_OPTIONS, row.stockStatus).label }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('onHandQty')" prop="onHandQty" sortable :sort-method="sortNumeric('onHandQty')" :label="t('inv.stock.onHand')" width="105" align="right">
        <template #header>
          <FieldLabel :label="t('inv.stock.onHand')" :hint="t('inv.stock.onHandHint')" />
        </template>
        <template #default="{ row }">
          <span class="tabular-nums font-medium">{{ formatQty(row.onHandQty) }}</span>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('reservedQty')" prop="reservedQty" sortable :sort-method="sortNumeric('reservedQty')" :label="t('inv.stock.reserved')" width="100" align="right">
        <template #header>
          <FieldLabel :label="t('inv.stock.reserved')" :hint="t('inv.stock.reservedHint')" />
        </template>
        <template #default="{ row }">
          <span class="tabular-nums text-amber-600">{{ formatQty(row.reservedQty) }}</span>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('availableQty')" prop="availableQty" sortable :sort-method="sortNumeric('availableQty')" :label="t('inv.stock.available')" width="105" align="right">
        <template #header>
          <FieldLabel :label="t('inv.stock.available')" :hint="t('inv.stock.availableHint')" />
        </template>
        <template #default="{ row }">
          <span class="tabular-nums font-semibold" :class="toNumber(row.availableQty) < 0 ? 'text-red-600' : 'text-emerald-700'">
            {{ formatQty(row.availableQty) }}
          </span>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('inTransitQty')" prop="inTransitQty" sortable :sort-method="sortNumeric('inTransitQty')" :label="t('inv.stock.inTransit')" width="95" align="right">
        <template #header>
          <FieldLabel :label="t('inv.stock.inTransit')" :hint="t('inv.stock.inTransitHint')" />
        </template>
        <template #default="{ row }">
          <span class="tabular-nums text-gray-600">{{ formatQty(row.inTransitQty) }}</span>
        </template>
      </el-table-column>
      <el-table-column v-if="canViewInvCost && isListColVisible('avgCost')" prop="avgCost" sortable :sort-method="sortNumeric('avgCost')" :label="t('inv.stock.avgCostExclTax')" width="145" align="right">
        <template #header>
          <el-tooltip :content="t('inv.stock.avgCostTip')" placement="top">
            <span class="cursor-help border-b border-dashed border-gray-400">{{ t('inv.stock.avgCostExclTax') }}</span>
          </el-tooltip>
        </template>
        <template #default="{ row }">
          <span class="tabular-nums">{{ formatMoney(row.avgCost) }}</span>
        </template>
      </el-table-column>
      <el-table-column v-if="canViewInvCost && isListColVisible('stockAmount')" prop="stockAmount" sortable :sort-method="sortNumeric('stockAmount')" :label="t('inv.stock.stockAmountExclTax')" width="150" align="right">
        <template #header>
          <el-tooltip :content="t('inv.stock.stockAmountTip')" placement="top">
            <span class="cursor-help border-b border-dashed border-gray-400">{{ t('inv.stock.stockAmountExclTax') }}</span>
          </el-tooltip>
        </template>
        <template #default="{ row }">
          <span class="tabular-nums">{{ formatMoney(row.stockAmount) }}</span>
        </template>
      </el-table-column>
      <el-table-column v-if="canViewInvCost && isListColVisible('avgCostWithTax')" prop="avgCostWithTax" sortable :sort-method="sortNumeric('avgCostWithTax')" :label="t('inv.stock.avgCostInclTax')" width="125" align="right">
        <template #default="{ row }">
          <span class="tabular-nums">{{ formatMoney(row.avgCostWithTax) }}</span>
        </template>
      </el-table-column>
      <el-table-column v-if="canViewInvCost && isListColVisible('stockTaxAmount')" prop="stockTaxAmount" sortable :sort-method="sortNumeric('stockTaxAmount')" :label="t('inv.stock.stockTaxAmount')" width="110" align="right">
        <template #default="{ row }">
          <span class="tabular-nums text-gray-500">{{ formatMoney(row.stockTaxAmount) }}</span>
        </template>
      </el-table-column>
      <el-table-column v-if="canViewInvCost && isListColVisible('stockAmountWithTax')" prop="stockAmountWithTax" sortable :sort-method="sortNumeric('stockAmountWithTax')" :label="t('inv.stock.stockAmountInclTax')" width="125" align="right">
        <template #default="{ row }">
          <span class="tabular-nums">{{ formatMoney(row.stockAmountWithTax) }}</span>
        </template>
      </el-table-column>
      <el-table-column :label="t('inv.common.actions')" width="90" fixed="right" align="center">
        <template #default="{ row }">
          <div class="ba-row-actions">
            <el-button link type="primary" @click="openStockDetail(row)">{{ t('inv.common.detail') }}</el-button>
          </div>
        </template>
      </el-table-column>
    </el-table>

    <template #extra>

    <!-- 物料实时库存多维明细抽屉 -->
    <el-drawer
      v-model="detailVisible"
      :title="t('inv.stock.drawerTitle', { code: stockDetail?.itemCode || detailTarget?.itemCode || '', name: stockDetail?.itemName || detailTarget?.itemName || '' })"
      size="78%"
      destroy-on-close
    >
      <div v-loading="detailLoading" class="space-y-4">
        <div class="flex flex-wrap items-center justify-between gap-3 rounded bg-gray-50 p-3">
          <div class="flex flex-wrap items-center gap-5 text-sm">
            <div
              v-if="detailCoverFileId"
              class="relative flex h-12 w-12 shrink-0 cursor-pointer items-center justify-center overflow-hidden rounded border border-slate-200 bg-white transition hover:border-blue-400 hover:shadow-sm"
              :title="t('inv.stock.clickPreviewImage')"
              @click="openImagePreview(detailImageFileIds, detailCoverFileId)"
            >
              <img
                v-if="thumbUrls[detailCoverFileId]"
                :src="thumbUrls[detailCoverFileId]"
                :alt="stockDetail?.itemName || detailTarget?.itemName || ''"
                class="h-full w-full object-cover"
              />
              <el-icon v-else :size="18" class="text-slate-300"><Picture /></el-icon>
              <span
                v-if="detailImageFileIds.length > 1"
                class="absolute bottom-0 right-0 rounded-tl bg-slate-900/70 px-1 text-[10px] leading-tight text-white"
              >
                {{ detailImageFileIds.length }}
              </span>
            </div>
            <div><span class="text-gray-500">{{ t('inv.stock.totalOnHand') }}</span><b class="tabular-nums">{{ formatQty(stockDetail?.totalOnHand) }}</b></div>
            <div><span class="text-gray-500">{{ t('inv.stock.totalReserved') }}</span><b class="tabular-nums text-amber-600">{{ formatQty(stockDetail?.totalReserved) }}</b></div>
            <div><span class="text-gray-500">{{ t('inv.stock.totalAvailable') }}</span><b class="tabular-nums text-emerald-700">{{ formatQty(stockDetail?.totalAvailable) }}</b></div>
            <div><span class="text-gray-500">{{ t('inv.stock.totalInTransit') }}</span><b class="tabular-nums text-blue-600">{{ formatQty(stockDetail?.totalInTransit) }}</b></div>
          </div>
          <el-checkbox v-model="detailAllWh" @change="fetchStockDetail">{{ t('inv.stock.allWarehousesDist') }}</el-checkbox>
        </div>

        <el-tabs v-model="detailTab">
          <el-tab-pane :label="t('inv.stock.tabStocks', { count: stockDetail?.stocks?.length || 0 })" name="stocks">
            <el-table :data="stockDetail?.stocks || []" border stripe size="small" :empty-text="t('inv.stock.emptyStocks')">
              <el-table-column prop="whName" :label="t('inv.common.warehouse')" min-width="130" />
              <el-table-column :label="t('inv.common.location')" min-width="130" show-overflow-tooltip>
                <template #default="{ row }">{{ formatLocation(row.locationId, row.locCode, row.locName) }}</template>
              </el-table-column>
              <el-table-column :label="t('inv.common.batchNo')" width="130">
                <template #default="{ row }">{{ row.batchNo || '-' }}</template>
              </el-table-column>
              <el-table-column :label="t('inv.stock.expiryDate')" width="105" align="center">
                <template #default="{ row }">{{ formatDate(row.expiryDate) }}</template>
              </el-table-column>
              <el-table-column :label="t('inv.common.status')" width="85" align="center">
                <template #default="{ row }">
                  <el-tag :type="metaOf(STOCK_STATUS_OPTIONS, row.stockStatus).tagType" size="small">
                    {{ metaOf(STOCK_STATUS_OPTIONS, row.stockStatus).label }}
                  </el-tag>
                </template>
              </el-table-column>
              <el-table-column :label="t('inv.stock.onHand')" width="90" align="right"><template #default="{ row }">{{ formatQty(row.onHandQty) }}</template></el-table-column>
              <el-table-column :label="t('inv.stock.reserved')" width="90" align="right"><template #default="{ row }">{{ formatQty(row.reservedQty) }}</template></el-table-column>
              <el-table-column :label="t('inv.stock.available')" width="90" align="right"><template #default="{ row }">{{ formatQty(row.availableQty) }}</template></el-table-column>
              <el-table-column v-if="canViewInvCost" :label="t('inv.stock.avgCostExclTax')" width="140" align="right"><template #default="{ row }">{{ formatMoney(row.avgCost) }}</template></el-table-column>
              <el-table-column v-if="canViewInvCost" :label="t('inv.stock.stockAmountExclTax')" width="145" align="right"><template #default="{ row }">{{ formatMoney(row.stockAmount) }}</template></el-table-column>
              <el-table-column v-if="canViewInvCost" :label="t('inv.stock.stockTaxAmount')" width="105" align="right"><template #default="{ row }">{{ formatMoney(row.stockTaxAmount) }}</template></el-table-column>
              <el-table-column v-if="canViewInvCost" :label="t('inv.stock.stockAmountInclTax')" width="120" align="right"><template #default="{ row }">{{ formatMoney(row.stockAmountWithTax) }}</template></el-table-column>
            </el-table>
          </el-tab-pane>

          <el-tab-pane :label="t('inv.stock.tabReserves', { count: stockDetail?.reserves?.length || 0 })" name="reserves">
            <el-table :data="stockDetail?.reserves || []" border stripe size="small" :empty-text="t('inv.stock.emptyReserves')">
              <el-table-column :label="t('inv.stock.sourceBillType')" width="120">
                <template #default="{ row }">{{ metaOf(BILL_TYPE_OPTIONS, row.billType).label }}</template>
              </el-table-column>
              <el-table-column prop="billNo" :label="t('inv.stock.sourceBillNo')" min-width="150" />
              <el-table-column prop="reserveType" :label="t('inv.stock.reserveType')" width="90" align="center" />
              <el-table-column :label="t('inv.stock.reserveQty')" width="95" align="right"><template #default="{ row }">{{ formatQty(row.qty) }}</template></el-table-column>
              <el-table-column :label="t('inv.stock.consumedQty')" width="90" align="right"><template #default="{ row }">{{ formatQty(row.consumedQty) }}</template></el-table-column>
              <el-table-column :label="t('inv.stock.releasedQty')" width="90" align="right"><template #default="{ row }">{{ formatQty(row.releasedQty) }}</template></el-table-column>
              <el-table-column :label="t('inv.common.status')" width="85" align="center">
                <template #default="{ row }">
                  <el-tag :type="row.status === 'active' ? 'warning' : 'info'" size="small">{{ row.status }}</el-tag>
                </template>
              </el-table-column>
            </el-table>
          </el-tab-pane>

          <el-tab-pane :label="t('inv.stock.tabLedgers', { count: stockDetail?.ledgers?.length || 0 })" name="ledgers">
            <el-table :data="stockDetail?.ledgers || []" border stripe size="small" :empty-text="t('inv.stock.emptyLedgers')">
              <el-table-column :label="t('inv.stock.postedAt')" width="155">
                <template #default="{ row }">{{ formatDateTime(row.postedAt) }}</template>
              </el-table-column>
              <el-table-column prop="whName" :label="t('inv.common.warehouse')" width="120" show-overflow-tooltip />
              <el-table-column :label="t('inv.common.location')" width="130" show-overflow-tooltip>
                <template #default="{ row }">{{ formatLocation(row.locationId, row.locCode, row.locName) }}</template>
              </el-table-column>
              <el-table-column :label="t('inv.common.billType')" width="115">
                <template #default="{ row }">{{ metaOf(BILL_TYPE_OPTIONS, row.billType).label }}</template>
              </el-table-column>
              <el-table-column prop="billNo" :label="t('inv.stock.billNoCol')" min-width="145" />
              <el-table-column :label="t('inv.stock.direction')" width="70" align="center">
                <template #default="{ row }">
                  <el-tag :type="row.direction === 'in' ? 'success' : 'warning'" size="small">
                    {{ row.direction === 'in' ? t('inv.stock.dirIn') : t('inv.stock.dirOut') }}
                  </el-tag>
                </template>
              </el-table-column>
              <el-table-column :label="t('inv.common.qty')" width="90" align="right">
                <template #default="{ row }">
                  <span :class="row.direction === 'in' ? 'text-emerald-700' : 'text-amber-600'">
                    {{ row.direction === 'in' ? '+' : '-' }}{{ formatQty(row.qty) }}
                  </span>
                </template>
              </el-table-column>
              <el-table-column :label="t('inv.stock.beforeAfterQty')" width="135" align="right">
                <template #default="{ row }">{{ formatQty(row.beforeQty) }} → {{ formatQty(row.afterQty) }}</template>
              </el-table-column>
              <el-table-column v-if="canViewInvCost" :label="t('inv.stock.changeAmountExclTax')" width="140" align="right">
                <template #default="{ row }">{{ formatMoney(row.amount) }}</template>
              </el-table-column>
              <el-table-column v-if="canViewInvCost" :label="t('inv.common.taxAmount')" width="95" align="right">
                <template #default="{ row }">{{ formatMoney(row.taxAmount) }}</template>
              </el-table-column>
              <el-table-column v-if="canViewInvCost" :label="t('inv.stock.changeAmountInclTax')" width="120" align="right">
                <template #default="{ row }">{{ formatMoney(row.amountWithTax) }}</template>
              </el-table-column>
            </el-table>
          </el-tab-pane>
        </el-tabs>
      </div>
    </el-drawer>

    <el-image-viewer
      v-if="viewerVisible && viewerUrls.length > 0"
      :url-list="viewerUrls"
      :initial-index="viewerInitialIndex"
      teleported
      @close="viewerVisible = false"
    />

    <PageTour
      v-model="stockTour.open.value"
      :steps="stockTour.resolvedSteps.value"
      @finish="stockTour.handleFinish"
      @close="stockTour.handleClose"
    />
    </template>
  </ListPageLayout>
</template>
