<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { ElMessage, ElMessageBox } from 'element-plus'
import { Plus, Refresh, Search } from '@element-plus/icons-vue'
import { hasPerm, useTable } from '@/kernel'
import {
  DocAuditInfo,
  ListPageLayout,
  sortNumeric,
  useActionColWidth,
  useColumnConfig,
  useFieldPerm,
  type ColumnDef,
} from '@/erp-kit'
import BatchSerialInput from '../../../components/BatchSerialInput.vue'
import {
  formatLocationLabel,
  normalizeLocationId,
} from '../../../composables/useWarehouseLocations'
import {
  auditCountDiff,
  cancelCountPlan,
  COUNT_PLAN_STATUS_OPTIONS,
  COUNT_STATUS_OPTIONS,
  COUNT_TYPE_OPTIONS,
  createCountPlan,
  DOC_STATUS_OPTIONS,
  formatDateTime,
  formatMoney,
  formatQty,
  generateCountDiff,
  getCount,
  getCountDiff,
  getInvOptions,
  listCountDiffs,
  listCountPlans,
  listCounts,
  metaOf,
  startCountPlan,
  toNumber,
  updateCountItems,
  type InvCategoryOption,
  type InvCountDiffDoc,
  type InvCountDoc,
  type InvCountItem,
  type InvCountPlan,
  type InvItemOption,
  type InvLocationOption,
  type InvWarehouseOption,
} from '@/modules/erp/inv/api'

const { t } = useI18n()
const { canViewInvCost } = useFieldPerm()

const activeTab = ref<'plan' | 'count' | 'diff'>('plan')
const warehouses = ref<InvWarehouseOption[]>([])
const categories = ref<InvCategoryOption[]>([])
const items = ref<InvItemOption[]>([])
const locations = ref<InvLocationOption[]>([])
const warehousesLoaded = ref(false)
const planDialogOptsLoaded = ref(false)
const spotItemsLoaded = ref(false)

async function ensureWarehouses() {
  if (warehousesLoaded.value) return
  const opt = await getInvOptions({ include: ['warehouses'] })
  warehouses.value = opt.warehouses || []
  warehousesLoaded.value = true
}

async function ensurePlanDialogOptions() {
  if (planDialogOptsLoaded.value) return
  const opt = await getInvOptions({ include: ['warehouses', 'categories', 'locations'] })
  warehouses.value = opt.warehouses || []
  categories.value = opt.categories || []
  locations.value = opt.locations || []
  warehousesLoaded.value = true
  planDialogOptsLoaded.value = true
}

async function ensureSpotItems() {
  if (spotItemsLoaded.value) return
  const opt = await getInvOptions({ include: ['items'] })
  items.value = opt.items || []
  spotItemsLoaded.value = true
}

const locationMap = computed(() => {
  const m = new Map<string, InvLocationOption>()
  for (const loc of locations.value) m.set(loc.id, loc)
  return m
})

function formatLocation(locationId?: string | null, locCode?: string, locName?: string): string {
  if (locCode && locName) return `${locCode} ${locName}`
  if (locCode || locName) return locCode || locName || '-'
  const id = normalizeLocationId(locationId)
  if (!id) return '-'
  const found = locationMap.value.get(id)
  if (found) return formatLocationLabel(found)
  return id.slice(0, 8)
}

const planLocations = computed(() =>
  planForm.warehouseId ? locations.value.filter((l) => l.warehouseId === planForm.warehouseId) : [],
)

const whMap = computed(() => {
  const m = new Map<string, string>()
  for (const w of warehouses.value) m.set(w.id, w.whName)
  return m
})

const itemTrackMap = computed(() => {
  const m = new Map<string, string>()
  for (const it of items.value) m.set(it.id, it.trackMode)
  return m
})

/** 盘点明细的追踪方式：物料主档未在本地缓存时返回空串，此时仍允许录入序列号 */
function itemTrackMode(itemId: string): string {
  return itemTrackMap.value.get(itemId) || ''
}

function toItemSerialList(raw: unknown): string[] {
  if (Array.isArray(raw)) return raw.map((x) => String(x).trim()).filter(Boolean)
  if (typeof raw === 'string') return raw.split(/[,，;；\n]/).map((s) => s.trim()).filter(Boolean)
  return []
}

// Tab 1: 盘点方案
const planTable = useTable<
  InvCountPlan,
  { warehouseId: string; countType: string; status: string }
>(listCountPlans, {
  warehouseId: '',
  countType: '',
  status: '',
})

const planDialogVisible = ref(false)
const planSaving = ref(false)
const planForm = reactive({
  planName: '',
  warehouseId: '',
  countType: 'full',
  blindMode: true,
  freezeStock: true,
  movedDays: 30,
  categoryId: '',
  itemIds: [] as string[],
  locationIds: [] as string[],
  remark: '',
})

// Tab 2: 盘点单
const countTable = useTable<
  InvCountDoc,
  { warehouseId: string; status: string; billNo: string }
>(listCounts, {
  warehouseId: '',
  status: '',
  billNo: '',
})

const countDialogVisible = ref(false)
const countSaving = ref(false)
const currentCount = ref<InvCountDoc | null>(null)
const countItems = ref<InvCountItem[]>([])

// Tab 3: 盘盈盘亏单
const diffTable = useTable<
  InvCountDiffDoc,
  { warehouseId: string; docStatus: string; billNo: string }
>(listCountDiffs, {
  warehouseId: '',
  docStatus: '',
  billNo: '',
})

const diffDrawerVisible = ref(false)
const currentDiff = ref<InvCountDiffDoc | null>(null)

async function openCreatePlan() {
  await ensurePlanDialogOptions()
  Object.assign(planForm, {
    planName: '',
    warehouseId: (warehouses.value.find((w) => w.whType !== 'defect') || warehouses.value[0])?.id || '',
    countType: 'full',
    blindMode: true,
    freezeStock: true,
    movedDays: 30,
    categoryId: '',
    itemIds: [],
    locationIds: [],
    remark: '',
  })
  planDialogVisible.value = true
}

async function handleCreatePlan() {
  if (!planForm.warehouseId) {
    ElMessage.warning(t('inv.count.selectWarehouseWarn'))
    return
  }
  planSaving.value = true
  try {
    const filterConfig: Record<string, any> = {}
    if (planForm.countType === 'moved') filterConfig.movedDays = planForm.movedDays
    if (planForm.countType === 'category' && planForm.categoryId) {
      filterConfig.categoryId = planForm.categoryId
    }
    if (planForm.countType === 'spot' && planForm.itemIds.length) {
      filterConfig.itemIds = planForm.itemIds
    }
    if (planForm.countType === 'location' && planForm.locationIds.length) {
      filterConfig.locationIds = planForm.locationIds
    }
    await createCountPlan({
      planName: planForm.planName || undefined,
      warehouseId: planForm.warehouseId,
      countType: planForm.countType,
      blindMode: planForm.blindMode,
      freezeStock: planForm.freezeStock,
      filterConfig,
      remark: planForm.remark,
    })
    ElMessage.success(t('inv.count.planCreated'))
    planDialogVisible.value = false
    await planTable.load()
  } finally {
    planSaving.value = false
  }
}

function isCountEditable(status?: string | null): boolean {
  return status === 'counting' || status === 'recounting'
}

async function handleCancelPlan(row: InvCountPlan) {
  await ElMessageBox.confirm(
    `确认取消盘点方案 ${row.planNo}？若已冻结库存将同步自动解冻，未审核的盘盈盘亏草稿也将作废。`,
    '取消盘点方案',
    { type: 'warning' },
  )
  await cancelCountPlan(row.id)
  ElMessage.success('盘点方案已取消，相关冻结库存已解冻')
  await Promise.all([planTable.load(), countTable.load(), diffTable.load()])
}

async function handleStartPlan(row: InvCountPlan) {
  const freezeTip = row.freezeStock ? t('inv.count.freezeTipFrozen') : t('inv.count.freezeTipDynamic')
  await ElMessageBox.confirm(
    t('inv.count.startPlanConfirmMsg', { planNo: row.planNo, freezeTip }),
    t('inv.count.startPlanConfirmTitle'),
    { type: 'warning' },
  )
  await startCountPlan(row.id)
  ElMessage.success(t('inv.count.planStarted'))
  await Promise.all([planTable.load(), countTable.load()])
  activeTab.value = 'count'
}

async function openCountEntry(row: InvCountDoc) {
  const detail = await getCount(row.id)
  currentCount.value = detail
  countItems.value = (detail.items || []).map((it) => ({
    ...it,
    serialNos: toItemSerialList(it.serialNos),
    serialPoolId: it.serialPoolId || null,
    serialCount: Number(it.serialCount ?? toItemSerialList(it.serialNos).length),
    serialPreview: it.serialPreview || toItemSerialList(it.serialNos).slice(0, 3),
    firstQty: it.firstQty !== null && it.firstQty !== undefined ? String(it.firstQty) : '',
    recountQty: it.recountQty !== null && it.recountQty !== undefined ? String(it.recountQty) : '',
  }))
  countDialogVisible.value = true
}

function calcDiffQty(row: InvCountItem): number | null {
  const actualRaw =
    row.recountQty !== '' && row.recountQty !== null && row.recountQty !== undefined
      ? row.recountQty
      : row.firstQty
  if (actualRaw === '' || actualRaw === null || actualRaw === undefined) return null
  if (row.bookQty === null || row.bookQty === undefined) return null
  return toNumber(actualRaw) - toNumber(row.bookQty)
}

function isExceedThreshold(row: InvCountItem): boolean {
  if (row.exceedThreshold) return true
  const diff = calcDiffQty(row)
  if (diff === null || diff === 0) return false
  const book = Math.abs(toNumber(row.bookQty))
  if (book === 0) return Math.abs(diff) > 0
  return Math.abs(diff) / book > 0.05
}

async function handleSaveCountItems() {
  if (!currentCount.value) return
  // 序列号物料：差异数量必须与序列号条数一致，否则审核盘盈亏单时会被库存核心拒绝
  for (const it of countItems.value) {
    if (itemTrackMode(it.itemId) !== 'serial') continue
    const diff = calcDiffQty(it)
    if (diff === null || diff === 0) continue
    const serialCnt = it.serialPoolId ? Number(it.serialCount || 0) : (it.serialNos || []).length
    if (Math.abs(diff) !== serialCnt) {
      ElMessage.warning(
        t('inv.count.serialDiffMismatch', {
          item: it.itemCode || it.itemName || it.itemId,
          diff: Math.abs(diff),
          count: serialCnt,
        }),
      )
      return
    }
  }
  countSaving.value = true
  try {
    await updateCountItems(
      currentCount.value.id,
      countItems.value.map((it) => ({
        id: it.id,
        firstQty: it.firstQty === '' ? null : it.firstQty,
        recountQty: it.recountQty === '' ? null : it.recountQty,
        serialPoolId: it.serialPoolId || null,
        serialNos: !it.serialPoolId ? (it.serialNos || []) : undefined,
        remark: it.remark || '',
      })),
    )
    ElMessage.success(t('inv.count.countSaved'))
    const refreshed = await getCount(currentCount.value.id)
    currentCount.value = refreshed
    countItems.value = (refreshed.items || []).map((it) => ({
      ...it,
      serialNos: toItemSerialList(it.serialNos),
      serialPoolId: it.serialPoolId || null,
      serialCount: Number(it.serialCount ?? toItemSerialList(it.serialNos).length),
      serialPreview: it.serialPreview || toItemSerialList(it.serialNos).slice(0, 3),
      firstQty: it.firstQty !== null && it.firstQty !== undefined ? String(it.firstQty) : '',
      recountQty: it.recountQty !== null && it.recountQty !== undefined ? String(it.recountQty) : '',
    }))
    await countTable.load()
  } finally {
    countSaving.value = false
  }
}

async function handleGenerateDiff(row: InvCountDoc) {
  await ElMessageBox.confirm(
    t('inv.count.generateDiffConfirmMsg', { billNo: row.countNo || row.billNo || '' }),
    t('inv.count.generateDiffConfirmTitle'),
    { type: 'warning' },
  )
  await generateCountDiff(row.id)
  ElMessage.success(t('inv.count.diffGenerated'))
  countDialogVisible.value = false
  await Promise.all([countTable.load(), diffTable.load()])
  activeTab.value = 'diff'
}

async function openDiffDetail(row: InvCountDiffDoc) {
  currentDiff.value = await getCountDiff(row.id)
  diffDrawerVisible.value = true
}

async function handleAuditDiff(row: InvCountDiffDoc) {
  await ElMessageBox.confirm(
    t('inv.count.auditDiffConfirmMsg', { billNo: row.billNo }),
    t('inv.common.auditPostConfirmTitle'),
    { type: 'warning' },
  )
  await auditCountDiff(row.id)
  ElMessage.success(t('inv.count.auditDiffSuccess'))
  await Promise.all([diffTable.load(), countTable.load(), planTable.load()])
}

onMounted(async () => {
  await Promise.all([planTable.load(), countTable.load(), diffTable.load()])
})

// ==================== 列显隐配置（按 Tab 分离） ====================

const planColumnDefs: ColumnDef[] = [
  { key: 'planNo', get label() { return t('inv.count.planNo') }, locked: true },
  { key: 'planName', get label() { return t('inv.count.planName') } },
  { key: 'warehouse', get label() { return t('inv.count.countWarehouse') } },
  { key: 'countType', get label() { return t('inv.count.countType') } },
  { key: 'blindMode', get label() { return t('inv.count.blindMode') } },
  { key: 'freezeStock', get label() { return t('inv.count.freezeStock') } },
  { key: 'status', get label() { return t('inv.common.status') } },
  { key: 'createdAt', get label() { return t('inv.common.createdAt') } },
]

const countColumnDefs: ColumnDef[] = [
  { key: 'billNo', get label() { return t('inv.count.countBillNo') }, locked: true },
  { key: 'planNo', get label() { return t('inv.count.sourcePlan') } },
  { key: 'warehouse', get label() { return t('inv.common.warehouse') } },
  { key: 'mode', get label() { return t('inv.count.mode') } },
  { key: 'snapshotAt', get label() { return t('inv.count.snapshotAt') } },
  { key: 'status', get label() { return t('inv.common.status') } },
]

const allDiffColumnDefs: ColumnDef[] = [
  { key: 'billNo', get label() { return t('inv.count.diffBillNo') }, locked: true },
  { key: 'countBillNo', get label() { return t('inv.count.sourceCountBill') } },
  { key: 'warehouse', get label() { return t('inv.common.warehouse') } },
  { key: 'docStatus', get label() { return t('inv.common.status') } },
  { key: 'gainQty', get label() { return t('inv.count.gainQty') } },
  { key: 'lossQty', get label() { return t('inv.count.lossQty') } },
  { key: 'netAmount', get label() { return t('inv.count.netAmount') } },
  { key: 'createdAt', get label() { return t('inv.common.createdAt') } },
]

const diffColumnDefs = computed<ColumnDef[]>(() =>
  allDiffColumnDefs.filter((c) => {
    if (c.key === 'netAmount' && !canViewInvCost.value) return false
    return true
  }),
)

const planCols = useColumnConfig('inv.count.plan.list', planColumnDefs)
const countCols = useColumnConfig('inv.count.doc.list', countColumnDefs)
const diffCols = useColumnConfig('inv.count.diff.list', allDiffColumnDefs)

const planActionColWidth = useActionColWidth(planTable.list, (row) => {
  if (row.status === 'draft') {
    return hasPerm('inv:count:freeze') ? [t('inv.count.startCount')] : []
  }
  return [t('inv.count.started')]
})

const countActionColWidth = useActionColWidth(countTable.list, (row) => {
  const labels: string[] = []
  if (hasPerm('inv:count:edit')) {
    labels.push(t('inv.count.entryAction'))
    if (row.status === 'counting') labels.push(t('inv.count.generateDiffAction'))
  }
  return labels
})

const diffActionColWidth = useActionColWidth(diffTable.list, (row) => {
  const labels = [t('inv.common.viewDetail')]
  if ((row.docStatus === 'draft' || row.docStatus === 'pending') && hasPerm('inv:count:audit')) {
    labels.push(t('inv.common.auditPost'))
  }
  return labels
})

const activeLoading = computed(() => {
  if (activeTab.value === 'plan') return planTable.loading.value
  if (activeTab.value === 'count') return countTable.loading.value
  return diffTable.loading.value
})

const activeColumns = computed<ColumnDef[]>(() => {
  if (activeTab.value === 'plan') return planColumnDefs
  if (activeTab.value === 'count') return countColumnDefs
  return diffColumnDefs.value
})

const activeVisibleKeys = computed<string[]>({
  get: () => {
    if (activeTab.value === 'plan') return planCols.visibleKeys.value
    if (activeTab.value === 'count') return countCols.visibleKeys.value
    return diffCols.visibleKeys.value
  },
  set: (val) => {
    if (activeTab.value === 'plan') planCols.visibleKeys.value = val
    else if (activeTab.value === 'count') countCols.visibleKeys.value = val
    else diffCols.visibleKeys.value = val
  },
})

const activePage = computed<number>({
  get: () => {
    if (activeTab.value === 'plan') return planTable.page.value
    if (activeTab.value === 'count') return countTable.page.value
    return diffTable.page.value
  },
  set: (val) => {
    if (activeTab.value === 'plan') planTable.page.value = val
    else if (activeTab.value === 'count') countTable.page.value = val
    else diffTable.page.value = val
  },
})

const activePageSize = computed<number>({
  get: () => {
    if (activeTab.value === 'plan') return planTable.pageSize.value
    if (activeTab.value === 'count') return countTable.pageSize.value
    return diffTable.pageSize.value
  },
  set: (val) => {
    if (activeTab.value === 'plan') planTable.pageSize.value = val
    else if (activeTab.value === 'count') countTable.pageSize.value = val
    else diffTable.pageSize.value = val
  },
})

const activeTotal = computed(() => {
  if (activeTab.value === 'plan') return planTable.total.value
  if (activeTab.value === 'count') return countTable.total.value
  return diffTable.total.value
})

function refreshActiveTab() {
  if (activeTab.value === 'plan') void planTable.load()
  else if (activeTab.value === 'count') void countTable.load()
  else void diffTable.load()
}

function resetActiveColumns() {
  if (activeTab.value === 'plan') planCols.resetColumns()
  else if (activeTab.value === 'count') countCols.resetColumns()
  else diffCols.resetColumns()
}
</script>

<template>
  <ListPageLayout
    v-model:visible-keys="activeVisibleKeys"
    v-model:page="activePage"
    v-model:page-size="activePageSize"
    :loading="activeLoading"
    :columns="activeColumns"
    :total="activeTotal"
    @refresh="refreshActiveTab"
    @page-change="refreshActiveTab"
    @reset-columns="resetActiveColumns"
  >
    <template #search>
      <el-form v-if="activeTab === 'plan'" :inline="true" :model="planTable.query" @submit.prevent="planTable.search">
        <el-form-item :label="t('inv.common.warehouse')">
          <el-select
            v-model="planTable.query.warehouseId"
            clearable
            filterable
            :placeholder="t('inv.common.allWarehouses')"
            style="width: 165px"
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
        <el-form-item :label="t('inv.count.countType')">
          <el-select
            v-model="planTable.query.countType"
            clearable
            :placeholder="t('inv.common.allTypes')"
            style="width: 145px"
          >
            <el-option
              v-for="opt in COUNT_TYPE_OPTIONS"
              :key="opt.value"
              :label="opt.label"
              :value="opt.value"
            />
          </el-select>
        </el-form-item>
        <el-form-item>
          <el-button type="primary" :icon="Search" @click="planTable.search">{{ t('inv.common.search') }}</el-button>
          <el-button :icon="Refresh" @click="planTable.reset">{{ t('inv.common.reset') }}</el-button>
        </el-form-item>
      </el-form>

      <el-form v-else-if="activeTab === 'count'" :inline="true" :model="countTable.query" @submit.prevent="countTable.search">
        <el-form-item :label="t('inv.common.warehouse')">
          <el-select
            v-model="countTable.query.warehouseId"
            clearable
            filterable
            :placeholder="t('inv.common.allWarehouses')"
            style="width: 165px"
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
        <el-form-item :label="t('inv.count.countBillNo')">
          <el-input
            v-model="countTable.query.billNo"
            clearable
            :placeholder="t('inv.common.billNoKeyword')"
            style="width: 160px"
            @keyup.enter="countTable.search"
          />
        </el-form-item>
        <el-form-item>
          <el-button type="primary" :icon="Search" @click="countTable.search">{{ t('inv.common.search') }}</el-button>
          <el-button :icon="Refresh" @click="countTable.reset">{{ t('inv.common.reset') }}</el-button>
        </el-form-item>
      </el-form>

      <el-form v-else :inline="true" :model="diffTable.query" @submit.prevent="diffTable.search">
        <el-form-item :label="t('inv.common.warehouse')">
          <el-select
            v-model="diffTable.query.warehouseId"
            clearable
            filterable
            :placeholder="t('inv.common.allWarehouses')"
            style="width: 165px"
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
        <el-form-item :label="t('inv.common.status')">
          <el-select
            v-model="diffTable.query.docStatus"
            clearable
            :placeholder="t('inv.common.allStatuses')"
            style="width: 120px"
          >
            <el-option
              v-for="opt in DOC_STATUS_OPTIONS"
              :key="opt.value"
              :label="opt.label"
              :value="opt.value"
            />
          </el-select>
        </el-form-item>
        <el-form-item>
          <el-button type="primary" :icon="Search" @click="diffTable.search">{{ t('inv.common.search') }}</el-button>
          <el-button :icon="Refresh" @click="diffTable.reset">{{ t('inv.common.reset') }}</el-button>
        </el-form-item>
      </el-form>
    </template>

    <template #header>
      <el-tabs v-model="activeTab" class="inv-count-tabs">
        <el-tab-pane :label="t('inv.count.tabPlan')" name="plan" />
        <el-tab-pane :label="t('inv.count.tabCount')" name="count" />
        <el-tab-pane :label="t('inv.count.tabDiff')" name="diff" />
      </el-tabs>
    </template>

    <template #toolbar>
      <el-button
        v-if="activeTab === 'plan'"
        v-perm="'inv:count:add'"
        type="primary"
        :icon="Plus"
        @click="openCreatePlan"
      >
        {{ t('inv.count.createPlanBtn') }}
      </el-button>
    </template>

    <!-- Tab 1: 盘点方案 -->
    <el-table v-if="activeTab === 'plan'" v-loading="planTable.loading.value" :data="planTable.list.value" height="100%" border stripe>
      <el-table-column v-if="planCols.isVisible('planNo')" prop="planNo" sortable :label="t('inv.count.planNo')" width="165" fixed="left" show-overflow-tooltip />
      <el-table-column v-if="planCols.isVisible('planName')" prop="planName" sortable :label="t('inv.count.planName')" min-width="160" show-overflow-tooltip>
        <template #default="{ row }">{{ row.planName || '-' }}</template>
      </el-table-column>
      <el-table-column v-if="planCols.isVisible('warehouse')" prop="whName" sortable :label="t('inv.count.countWarehouse')" min-width="150" show-overflow-tooltip>
        <template #default="{ row }">
          {{ row.whName || whMap.get(row.warehouseId) || row.warehouseId }}
        </template>
      </el-table-column>
      <el-table-column v-if="planCols.isVisible('countType')" prop="countType" sortable :label="t('inv.count.countType')" width="125" align="center">
        <template #default="{ row }">
          <el-tag size="small" type="info">
            {{ metaOf(COUNT_TYPE_OPTIONS, row.countType).label }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column v-if="planCols.isVisible('blindMode')" prop="blindMode" sortable :label="t('inv.count.blindMode')" width="80" align="center">
        <template #default="{ row }">
          <el-tag :type="row.blindMode ? 'warning' : 'info'" size="small">
            {{ row.blindMode ? t('inv.count.blindMode') : t('inv.count.openMode') }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column v-if="planCols.isVisible('freezeStock')" prop="freezeStock" sortable :label="t('inv.count.freezeStock')" width="90" align="center">
        <template #default="{ row }">
          <el-tag :type="row.freezeStock ? 'danger' : 'success'" size="small">
            {{ row.freezeStock ? t('inv.count.frozen') : t('inv.count.dynamic') }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column v-if="planCols.isVisible('status')" prop="status" sortable :label="t('inv.common.status')" width="95" align="center">
        <template #default="{ row }">
          <el-tag :type="metaOf(COUNT_PLAN_STATUS_OPTIONS, row.status).tagType" size="small">
            {{ metaOf(COUNT_PLAN_STATUS_OPTIONS, row.status).label }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column v-if="planCols.isVisible('createdAt')" prop="createdAt" sortable :label="t('inv.common.createdAt')" width="160" align="center">
        <template #default="{ row }">{{ formatDateTime(row.createdAt) }}</template>
      </el-table-column>
      <el-table-column :label="t('inv.common.actions')" :width="planActionColWidth" fixed="right" align="center">
        <template #default="{ row }">
          <div class="ba-row-actions">
            <el-button
              v-if="row.status === 'draft'"
              v-perm="'inv:count:freeze'"
              link
              type="success"
              @click="handleStartPlan(row)"
            >
              {{ t('inv.count.startCount') }}
            </el-button>
            <el-button
              v-if="row.status !== 'completed' && row.status !== 'cancelled'"
              v-perm="'inv:count:freeze'"
              link
              type="danger"
              @click="handleCancelPlan(row)"
            >
              取消
            </el-button>
            <span v-else class="text-xs text-gray-400">{{ metaOf(COUNT_PLAN_STATUS_OPTIONS, row.status).label }}</span>
          </div>
        </template>
      </el-table-column>
    </el-table>

    <!-- Tab 2: 盘点单 -->
    <el-table v-else-if="activeTab === 'count'" v-loading="countTable.loading.value" :data="countTable.list.value" height="100%" border stripe>
      <el-table-column v-if="countCols.isVisible('billNo')" prop="countNo" sortable :label="t('inv.count.countBillNo')" width="170" fixed="left" show-overflow-tooltip>
        <template #default="{ row }">{{ row.countNo || row.billNo || '-' }}</template>
      </el-table-column>
      <el-table-column v-if="countCols.isVisible('planNo')" prop="planNo" sortable :label="t('inv.count.sourcePlan')" min-width="160" show-overflow-tooltip>
        <template #default="{ row }">{{ row.planNo || row.planId }}</template>
      </el-table-column>
      <el-table-column v-if="countCols.isVisible('warehouse')" prop="whName" sortable :label="t('inv.common.warehouse')" min-width="150" show-overflow-tooltip>
        <template #default="{ row }">
          {{ row.whName || whMap.get(row.warehouseId) || row.warehouseId }}
        </template>
      </el-table-column>
      <el-table-column v-if="countCols.isVisible('mode')" :label="t('inv.count.mode')" width="130" align="center">
        <template #default="{ row }">
          <el-tag :type="row.blindMode ? 'warning' : 'info'" size="small" class="mr-1">
            {{ row.blindMode ? t('inv.count.blindMode') : t('inv.count.openMode') }}
          </el-tag>
          <el-tag v-if="row.freezeStock" type="danger" size="small">{{ t('inv.count.frozen') }}</el-tag>
        </template>
      </el-table-column>
      <el-table-column v-if="countCols.isVisible('snapshotAt')" prop="snapshotAt" sortable :label="t('inv.count.snapshotAt')" width="160" align="center">
        <template #default="{ row }">{{ formatDateTime(row.snapshotAt || row.createdAt) }}</template>
      </el-table-column>
      <el-table-column v-if="countCols.isVisible('status')" prop="status" sortable :label="t('inv.common.status')" width="120" align="center">
        <template #default="{ row }">
          <el-tag :type="metaOf(COUNT_STATUS_OPTIONS, row.status).tagType" size="small">
            {{ metaOf(COUNT_STATUS_OPTIONS, row.status).label }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column :label="t('inv.common.actions')" :width="countActionColWidth" fixed="right" align="center">
        <template #default="{ row }">
          <div class="ba-row-actions">
            <el-button
              v-perm="'inv:count:edit'"
              link
              type="primary"
              @click="openCountEntry(row)"
            >
              {{ t('inv.count.entryAction') }}
            </el-button>
            <el-button
              v-if="isCountEditable(row.status)"
              v-perm="'inv:count:edit'"
              link
              type="success"
              @click="handleGenerateDiff(row)"
            >
              {{ t('inv.count.generateDiffAction') }}
            </el-button>
          </div>
        </template>
      </el-table-column>
    </el-table>

    <!-- Tab 3: 盘盈盘亏单 -->
    <el-table v-else v-loading="diffTable.loading.value" :data="diffTable.list.value" height="100%" border stripe>
      <el-table-column v-if="diffCols.isVisible('billNo')" prop="billNo" sortable :label="t('inv.count.diffBillNo')" width="170" fixed="left" show-overflow-tooltip />
      <el-table-column v-if="diffCols.isVisible('countBillNo')" prop="countNo" sortable :label="t('inv.count.sourceCountBill')" min-width="165" show-overflow-tooltip>
        <template #default="{ row }">{{ row.countNo || row.countBillNo || row.countId }}</template>
      </el-table-column>
      <el-table-column v-if="diffCols.isVisible('warehouse')" prop="whName" sortable :label="t('inv.common.warehouse')" min-width="150" show-overflow-tooltip>
        <template #default="{ row }">
          {{ row.whName || whMap.get(row.warehouseId) || row.warehouseId }}
        </template>
      </el-table-column>
      <el-table-column v-if="diffCols.isVisible('docStatus')" prop="docStatus" sortable :label="t('inv.common.status')" width="95" align="center">
        <template #default="{ row }">
          <el-tag :type="metaOf(DOC_STATUS_OPTIONS, row.docStatus).tagType" size="small">
            {{ metaOf(DOC_STATUS_OPTIONS, row.docStatus).label }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column v-if="diffCols.isVisible('gainQty')" prop="profitQty" sortable :sort-method="sortNumeric('profitQty')" :label="t('inv.count.gainQty')" width="100" align="right">
        <template #default="{ row }">
          <span class="tabular-nums text-emerald-700">+{{ formatQty(row.profitQty ?? row.gainQty) }}</span>
        </template>
      </el-table-column>
      <el-table-column v-if="diffCols.isVisible('lossQty')" prop="lossQty" sortable :sort-method="sortNumeric('lossQty')" :label="t('inv.count.lossQty')" width="100" align="right">
        <template #default="{ row }">
          <span class="tabular-nums text-red-600">-{{ formatQty(row.lossQty) }}</span>
        </template>
      </el-table-column>
      <el-table-column v-if="canViewInvCost && diffCols.isVisible('netAmount')" prop="netAmount" sortable :sort-method="sortNumeric('netAmount')" :label="t('inv.count.netAmount')" width="120" align="right">
        <template #default="{ row }">
          <span class="tabular-nums font-medium">{{ formatMoney(row.netAmount) }}</span>
        </template>
      </el-table-column>
      <el-table-column v-if="diffCols.isVisible('createdAt')" prop="createdAt" sortable :label="t('inv.common.createdAt')" width="160" align="center">
        <template #default="{ row }">{{ formatDateTime(row.createdAt) }}</template>
      </el-table-column>
      <el-table-column :label="t('inv.common.actions')" :width="diffActionColWidth" fixed="right" align="center">
        <template #default="{ row }">
          <div class="ba-row-actions">
            <el-button link type="primary" @click="openDiffDetail(row)">{{ t('inv.common.viewDetail') }}</el-button>
            <el-button
              v-if="row.docStatus === 'draft' || row.docStatus === 'pending'"
              v-perm="'inv:count:audit'"
              link
              type="success"
              @click="handleAuditDiff(row)"
            >
              {{ t('inv.common.auditPost') }}
            </el-button>
          </div>
        </template>
      </el-table-column>
    </el-table>

    <template #extra>

    <!-- 新建盘点方案弹窗 -->
    <el-dialog v-model="planDialogVisible" :title="t('inv.count.planDialogTitle')" width="540px">
      <el-form :model="planForm" label-width="100px">
        <el-form-item :label="t('inv.count.planName')">
          <el-input v-model="planForm.planName" :placeholder="t('inv.count.planNamePlaceholder')" />
        </el-form-item>
        <el-form-item :label="t('inv.count.countWarehouse')" required>
          <el-select
            v-model="planForm.warehouseId"
            filterable
            class="w-full"
            @change="planForm.locationIds = []"
          >
            <el-option
              v-for="w in warehouses"
              :key="w.id"
              :label="`${w.whCode} ${w.whName}`"
              :value="w.id"
            />
          </el-select>
        </el-form-item>
        <el-form-item :label="t('inv.count.countType')" required>
          <el-select
            v-model="planForm.countType"
            class="w-full"
            @change="(val: string) => val === 'spot' && ensureSpotItems()"
          >
            <el-option
              v-for="opt in COUNT_TYPE_OPTIONS"
              :key="opt.value"
              :label="opt.label"
              :value="opt.value"
            />
          </el-select>
        </el-form-item>
        <el-form-item v-if="planForm.countType === 'moved'" :label="t('inv.count.movedDays')">
          <el-input-number v-model="planForm.movedDays" :min="1" :max="365" />
        </el-form-item>
        <el-form-item v-if="planForm.countType === 'category'" :label="t('inv.count.itemCategory')">
          <el-select v-model="planForm.categoryId" clearable filterable class="w-full">
            <el-option
              v-for="c in categories"
              :key="c.id"
              :label="`${c.catCode} ${c.catName}`"
              :value="c.id"
            />
          </el-select>
        </el-form-item>
        <el-form-item v-if="planForm.countType === 'spot'" :label="t('inv.count.spotItems')">
          <el-select v-model="planForm.itemIds" multiple filterable class="w-full">
            <el-option
              v-for="it in items"
              :key="it.id"
              :label="`${it.itemCode} ${it.itemName}`"
              :value="it.id"
            />
          </el-select>
        </el-form-item>
        <el-form-item v-if="planForm.countType === 'location'" :label="t('inv.count.countLocations')">
          <el-select
            v-model="planForm.locationIds"
            multiple
            filterable
            :placeholder="t('inv.count.locationsPlaceholder')"
            class="w-full"
          >
            <el-option
              v-for="loc in planLocations"
              :key="loc.id"
              :label="formatLocationLabel(loc)"
              :value="loc.id"
            />
          </el-select>
        </el-form-item>
        <el-form-item :label="t('inv.count.countMode')">
          <div class="flex items-center gap-6">
            <el-checkbox v-model="planForm.blindMode">{{ t('inv.count.blindModeCheck') }}</el-checkbox>
            <el-checkbox v-model="planForm.freezeStock">{{ t('inv.count.freezeStockCheck') }}</el-checkbox>
          </div>
        </el-form-item>
        <el-form-item :label="t('inv.common.remark')">
          <el-input v-model="planForm.remark" type="textarea" :rows="2" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="planDialogVisible = false">{{ t('inv.common.cancel') }}</el-button>
        <el-button type="primary" :loading="planSaving" @click="handleCreatePlan">{{ t('inv.count.createPlanSubmit') }}</el-button>
      </template>
    </el-dialog>

    <!-- 实盘与复盘录入弹窗 -->
    <el-dialog
      v-model="countDialogVisible"
      :title="t('inv.count.entryDialogTitle', { billNo: currentCount?.countNo || currentCount?.billNo || '' })"
      width="920px"
    >
      <div v-if="currentCount" class="mb-3 flex flex-wrap items-center justify-between gap-2 rounded bg-gray-50 p-2.5 text-xs">
        <div>
          <span>{{ t('inv.count.warehouseLabel') }}<strong>{{ currentCount.whName || whMap.get(currentCount.warehouseId) }}</strong></span>
          <el-tag :type="currentCount.blindMode ? 'warning' : 'info'" size="small" class="ml-3">
            {{ currentCount.blindMode ? t('inv.count.blindModeHidden') : t('inv.count.openModeLabel') }}
          </el-tag>
          <span class="ml-3 text-gray-500">{{ t('inv.count.thresholdTip') }}</span>
        </div>
        <el-button
          v-if="isCountEditable(currentCount.status)"
          v-perm="'inv:count:edit'"
          type="success"
          size="small"
          @click="handleGenerateDiff(currentCount)"
        >
          {{ t('inv.count.oneClickGenerateDiff') }}
        </el-button>
      </div>

      <el-table :data="countItems" border size="small" max-height="420">
        <el-table-column :label="t('inv.common.item')" min-width="190" show-overflow-tooltip>
          <template #default="{ row }">
            <div class="font-medium">{{ row.itemName || row.itemId }}</div>
            <div v-if="row.itemCode" class="text-xs text-gray-400">{{ row.itemCode }}</div>
          </template>
        </el-table-column>
        <el-table-column :label="t('inv.common.location')" width="135" show-overflow-tooltip>
          <template #default="{ row }">{{ formatLocation(row.locationId, row.locCode, row.locName) }}</template>
        </el-table-column>
        <el-table-column prop="batchNo" :label="t('inv.common.batch')" width="110">
          <template #default="{ row }">{{ row.batchNo || '-' }}</template>
        </el-table-column>
        <el-table-column
          v-if="currentCount && !currentCount.blindMode"
          :label="t('inv.count.bookQty')"
          width="100"
          align="right"
        >
          <template #default="{ row }">
            <span class="tabular-nums">{{ formatQty(row.bookQty) }}</span>
          </template>
        </el-table-column>
        <el-table-column :label="t('inv.count.serialRequiredCol')" min-width="200">
          <template #default="{ row }">
            <BatchSerialInput
              field="serial"
              v-model="row.serialNos"
              v-model:pool-id="row.serialPoolId"
              v-model:serial-count="row.serialCount"
              v-model:serial-preview="row.serialPreview"
              pool-mode
              :item-id="row.itemId"
              :warehouse-id="currentCount?.warehouseId"
              :track-mode="itemTrackMode(row.itemId)"
              :qty="Math.abs(calcDiffQty(row) ?? 0)"
              :direction="(calcDiffQty(row) ?? 0) < 0 ? 'out' : 'in'"
              :disabled="!isCountEditable(currentCount?.status)"
            />
          </template>
        </el-table-column>
        <el-table-column :label="t('inv.count.firstQty')" width="120">
          <template #default="{ row }">
            <el-input
              v-model="row.firstQty"
              :disabled="!isCountEditable(currentCount?.status)"
              size="small"
              :placeholder="t('inv.count.firstQtyPlaceholder')"
            />
          </template>
        </el-table-column>
        <el-table-column :label="t('inv.count.recountQty')" width="125">
          <template #default="{ row }">
            <el-input
              v-model="row.recountQty"
              :disabled="!isCountEditable(currentCount?.status)"
              size="small"
              :placeholder="t('inv.count.recountQtyPlaceholder')"
            />
          </template>
        </el-table-column>
        <el-table-column
          v-if="currentCount && !currentCount.blindMode"
          :label="t('inv.count.diffCol')"
          width="105"
          align="right"
        >
          <template #default="{ row }">
            <span
              v-if="calcDiffQty(row) !== null"
              class="tabular-nums font-semibold"
              :class="
                isExceedThreshold(row)
                  ? 'rounded bg-red-100 px-1.5 py-0.5 text-red-700'
                  : calcDiffQty(row)! > 0
                    ? 'text-emerald-700'
                    : calcDiffQty(row)! < 0
                      ? 'text-amber-600'
                      : 'text-gray-500'
              "
            >
              {{ calcDiffQty(row)! > 0 ? '+' : '' }}{{ formatQty(calcDiffQty(row)) }}
            </span>
            <span v-else class="text-gray-300">-</span>
          </template>
        </el-table-column>
        <el-table-column :label="t('inv.common.remark')" min-width="120">
          <template #default="{ row }">
            <el-input
              v-model="row.remark"
              :disabled="!isCountEditable(currentCount?.status)"
              size="small"
            />
          </template>
        </el-table-column>
      </el-table>

      <template #footer>
        <el-button @click="countDialogVisible = false">{{ t('inv.common.close') }}</el-button>
        <el-button
          v-if="isCountEditable(currentCount?.status)"
          type="primary"
          :loading="countSaving"
          @click="handleSaveCountItems"
        >
          {{ t('inv.count.saveCountResult') }}
        </el-button>
      </template>
    </el-dialog>

    <!-- 盘盈盘亏单明细抽屉 -->
    <el-drawer
      v-model="diffDrawerVisible"
      :title="t('inv.count.diffDrawerTitle', { billNo: currentDiff?.billNo || '' })"
      size="720px"
    >
      <template v-if="currentDiff">
        <el-descriptions :column="2" border size="small" class="mb-4">
          <el-descriptions-item :label="t('inv.count.diffBillNo')">{{ currentDiff.billNo }}</el-descriptions-item>
          <el-descriptions-item :label="t('inv.common.docStatus')">
            <el-tag :type="metaOf(DOC_STATUS_OPTIONS, currentDiff.docStatus).tagType" size="small">
              {{ metaOf(DOC_STATUS_OPTIONS, currentDiff.docStatus).label }}
            </el-tag>
          </el-descriptions-item>
          <el-descriptions-item :label="t('inv.common.warehouse')">
            {{ currentDiff.whName || whMap.get(currentDiff.warehouseId) }}
          </el-descriptions-item>
          <el-descriptions-item :label="t('inv.common.auditedAt')">
            {{ formatDateTime(currentDiff.approvedAt || currentDiff.auditedAt) }}
          </el-descriptions-item>
        </el-descriptions>

        <el-table :data="currentDiff.items || []" border size="small">
          <el-table-column :label="t('inv.common.item')" min-width="180" show-overflow-tooltip>
            <template #default="{ row }">
              {{ row.itemCode }} {{ row.itemName || row.itemId }}
            </template>
          </el-table-column>
          <el-table-column :label="t('inv.count.bookQtyShort')" width="90" align="right">
            <template #default="{ row }">{{ formatQty(row.bookQty) }}</template>
          </el-table-column>
          <el-table-column :label="t('inv.count.actualQtyShort')" width="90" align="right">
            <template #default="{ row }">{{ formatQty(row.actualQty) }}</template>
          </el-table-column>
          <el-table-column :label="t('inv.count.diffQtyShort')" width="95" align="right">
            <template #default="{ row }">
              <span
                class="tabular-nums font-semibold"
                :class="toNumber(row.diffQty) >= 0 ? 'text-emerald-700' : 'text-red-600'"
              >
                {{ toNumber(row.diffQty) > 0 ? '+' : '' }}{{ formatQty(row.diffQty) }}
              </span>
            </template>
          </el-table-column>
          <el-table-column :label="t('inv.common.serialNo')" min-width="180">
            <template #default="{ row }">
              <BatchSerialInput
                field="serial"
                :model-value="toItemSerialList(row.serialNos)"
                :pool-id="row.serialPoolId || null"
                :serial-count="row.serialCount || toItemSerialList(row.serialNos).length"
                :serial-preview="row.serialPreview || toItemSerialList(row.serialNos).slice(0, 3)"
                pool-mode
                :item-id="row.itemId"
                :warehouse-id="currentDiff?.warehouseId"
                :direction="row.direction === 'out' ? 'out' : 'in'"
                disabled
              />
            </template>
          </el-table-column>
          <el-table-column v-if="canViewInvCost" :label="t('inv.count.diffAmount')" width="110" align="right">
            <template #default="{ row }">{{ formatMoney(row.amount ?? row.diffAmount) }}</template>
          </el-table-column>
        </el-table>

        <DocAuditInfo :doc="currentDiff" />
      </template>
    </el-drawer>
    </template>
  </ListPageLayout>
</template>

<style scoped>
.inv-count-tabs :deep(.el-tabs__header) {
  margin-bottom: 0;
}
</style>
