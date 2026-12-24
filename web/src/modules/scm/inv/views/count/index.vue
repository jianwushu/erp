<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { Plus, Refresh, Search } from '@element-plus/icons-vue'
import { hasPerm, useTable } from '@/kernel'
import {
  DocAuditInfo,
  ListPageLayout,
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
} from '../../api'

const { canViewInvCost } = useFieldPerm()

const activeTab = ref<'plan' | 'count' | 'diff'>('plan')
const warehouses = ref<InvWarehouseOption[]>([])
const categories = ref<InvCategoryOption[]>([])
const items = ref<InvItemOption[]>([])
const locations = ref<InvLocationOption[]>([])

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

function openCreatePlan() {
  Object.assign(planForm, {
    planName: '',
    warehouseId: warehouses.value[0]?.id || '',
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
    ElMessage.warning('请选择盘点仓库')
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
    ElMessage.success('盘点方案已创建')
    planDialogVisible.value = false
    await planTable.load()
  } finally {
    planSaving.value = false
  }
}

async function handleStartPlan(row: InvCountPlan) {
  const freezeTip = row.freezeStock ? '并冻结范围内库存' : '（不停产动态盘点）'
  await ElMessageBox.confirm(
    `确认启动盘点方案「${row.planNo}」？系统将生成账面快照盘点单${freezeTip}。`,
    '启动盘点确认',
    { type: 'warning' },
  )
  await startCountPlan(row.id)
  ElMessage.success('盘点已启动，已生成盘点单')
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
        `物料 ${it.itemCode || it.itemName || it.itemId} 差异 ${Math.abs(diff)} 与已录序列号 ${serialCnt} 个不一致`,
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
    ElMessage.success('实盘数据已保存')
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
    `确认根据盘点单「${row.billNo}」的差异行生成盘盈盘亏单？`,
    '生成盈亏单确认',
    { type: 'warning' },
  )
  await generateCountDiff(row.id)
  ElMessage.success('盘盈盘亏单已生成')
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
    `确认审核盘盈盘亏单「${row.billNo}」？将自动过账调整库存并解除该盘点方案的库存冻结。`,
    '审核过账确认',
    { type: 'warning' },
  )
  await auditCountDiff(row.id)
  ElMessage.success('审核过账成功，已自动解冻')
  await Promise.all([diffTable.load(), countTable.load(), planTable.load()])
}

async function loadOptions() {
  const opt = await getInvOptions()
  warehouses.value = opt.warehouses || []
  categories.value = opt.categories || []
  items.value = opt.items || []
  locations.value = opt.locations || []
}

onMounted(async () => {
  await loadOptions()
  await Promise.all([planTable.load(), countTable.load(), diffTable.load()])
})

// ==================== 列显隐配置（按 Tab 分离） ====================

const planColumnDefs: ColumnDef[] = [
  { key: 'planNo', label: '方案编号', locked: true },
  { key: 'planName', label: '方案名称' },
  { key: 'warehouse', label: '盘点仓库' },
  { key: 'countType', label: '盘点类型' },
  { key: 'blindMode', label: '盲盘' },
  { key: 'freezeStock', label: '冻结库存' },
  { key: 'status', label: '状态' },
  { key: 'createdAt', label: '创建时间' },
]

const countColumnDefs: ColumnDef[] = [
  { key: 'billNo', label: '盘点单号', locked: true },
  { key: 'planNo', label: '来源方案' },
  { key: 'warehouse', label: '仓库' },
  { key: 'mode', label: '模式' },
  { key: 'snapshotAt', label: '快照时间' },
  { key: 'status', label: '状态' },
]

const allDiffColumnDefs: ColumnDef[] = [
  { key: 'billNo', label: '盈亏单号', locked: true },
  { key: 'countBillNo', label: '来源盘点单' },
  { key: 'warehouse', label: '仓库' },
  { key: 'docStatus', label: '状态' },
  { key: 'gainQty', label: '盘盈数量' },
  { key: 'lossQty', label: '盘亏数量' },
  { key: 'netAmount', label: '净盈亏金额(未税成本)' },
  { key: 'createdAt', label: '创建时间' },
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
    return hasPerm('inv:count:freeze') ? ['启动盘点'] : []
  }
  return ['已启动']
})

const countActionColWidth = useActionColWidth(countTable.list, (row) => {
  const labels: string[] = []
  if (hasPerm('inv:count:edit')) {
    labels.push('实盘/复盘录入')
    if (row.status === 'counting') labels.push('生成盈亏单')
  }
  return labels
})

const diffActionColWidth = useActionColWidth(diffTable.list, (row) => {
  const labels = ['查看明细']
  if ((row.docStatus === 'draft' || row.docStatus === 'pending') && hasPerm('inv:count:audit')) {
    labels.push('审核过账')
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
        <el-form-item label="仓库">
          <el-select
            v-model="planTable.query.warehouseId"
            clearable
            filterable
            placeholder="全部仓库"
            style="width: 165px"
          >
            <el-option
              v-for="w in warehouses"
              :key="w.id"
              :label="`${w.whCode} ${w.whName}`"
              :value="w.id"
            />
          </el-select>
        </el-form-item>
        <el-form-item label="盘点类型">
          <el-select
            v-model="planTable.query.countType"
            clearable
            placeholder="全部类型"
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
          <el-button type="primary" :icon="Search" @click="planTable.search">查询</el-button>
          <el-button :icon="Refresh" @click="planTable.reset">重置</el-button>
        </el-form-item>
      </el-form>

      <el-form v-else-if="activeTab === 'count'" :inline="true" :model="countTable.query" @submit.prevent="countTable.search">
        <el-form-item label="仓库">
          <el-select
            v-model="countTable.query.warehouseId"
            clearable
            filterable
            placeholder="全部仓库"
            style="width: 165px"
          >
            <el-option
              v-for="w in warehouses"
              :key="w.id"
              :label="`${w.whCode} ${w.whName}`"
              :value="w.id"
            />
          </el-select>
        </el-form-item>
        <el-form-item label="盘点单号">
          <el-input
            v-model="countTable.query.billNo"
            clearable
            placeholder="单号关键字"
            style="width: 160px"
            @keyup.enter="countTable.search"
          />
        </el-form-item>
        <el-form-item>
          <el-button type="primary" :icon="Search" @click="countTable.search">查询</el-button>
          <el-button :icon="Refresh" @click="countTable.reset">重置</el-button>
        </el-form-item>
      </el-form>

      <el-form v-else :inline="true" :model="diffTable.query" @submit.prevent="diffTable.search">
        <el-form-item label="仓库">
          <el-select
            v-model="diffTable.query.warehouseId"
            clearable
            filterable
            placeholder="全部仓库"
            style="width: 165px"
          >
            <el-option
              v-for="w in warehouses"
              :key="w.id"
              :label="`${w.whCode} ${w.whName}`"
              :value="w.id"
            />
          </el-select>
        </el-form-item>
        <el-form-item label="状态">
          <el-select
            v-model="diffTable.query.docStatus"
            clearable
            placeholder="全部状态"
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
          <el-button type="primary" :icon="Search" @click="diffTable.search">查询</el-button>
          <el-button :icon="Refresh" @click="diffTable.reset">重置</el-button>
        </el-form-item>
      </el-form>
    </template>

    <template #header>
      <el-tabs v-model="activeTab" class="inv-count-tabs">
        <el-tab-pane label="1. 盘点方案" name="plan" />
        <el-tab-pane label="2. 盘点单（实盘与复盘）" name="count" />
        <el-tab-pane label="3. 盘盈盘亏单" name="diff" />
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
        新建盘点方案
      </el-button>
    </template>

    <!-- Tab 1: 盘点方案 -->
    <el-table v-if="activeTab === 'plan'" v-loading="planTable.loading.value" :data="planTable.list.value" height="100%" border stripe>
      <el-table-column v-if="planCols.isVisible('planNo')" prop="planNo" label="方案编号" width="165" fixed="left" show-overflow-tooltip />
      <el-table-column v-if="planCols.isVisible('planName')" prop="planName" label="方案名称" min-width="160" show-overflow-tooltip>
        <template #default="{ row }">{{ row.planName || '-' }}</template>
      </el-table-column>
      <el-table-column v-if="planCols.isVisible('warehouse')" label="盘点仓库" min-width="150" show-overflow-tooltip>
        <template #default="{ row }">
          {{ row.whName || whMap.get(row.warehouseId) || row.warehouseId }}
        </template>
      </el-table-column>
      <el-table-column v-if="planCols.isVisible('countType')" label="盘点类型" width="125" align="center">
        <template #default="{ row }">
          <el-tag size="small" type="info">
            {{ metaOf(COUNT_TYPE_OPTIONS, row.countType).label }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column v-if="planCols.isVisible('blindMode')" label="盲盘" width="80" align="center">
        <template #default="{ row }">
          <el-tag :type="row.blindMode ? 'warning' : 'info'" size="small">
            {{ row.blindMode ? '盲盘' : '明盘' }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column v-if="planCols.isVisible('freezeStock')" label="冻结库存" width="90" align="center">
        <template #default="{ row }">
          <el-tag :type="row.freezeStock ? 'danger' : 'success'" size="small">
            {{ row.freezeStock ? '冻结' : '不停产' }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column v-if="planCols.isVisible('status')" label="状态" width="95" align="center">
        <template #default="{ row }">
          <el-tag :type="metaOf(COUNT_PLAN_STATUS_OPTIONS, row.status).tagType" size="small">
            {{ metaOf(COUNT_PLAN_STATUS_OPTIONS, row.status).label }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column v-if="planCols.isVisible('createdAt')" label="创建时间" width="160" align="center">
        <template #default="{ row }">{{ formatDateTime(row.createdAt) }}</template>
      </el-table-column>
      <el-table-column label="操作" :width="planActionColWidth" fixed="right" align="center">
        <template #default="{ row }">
          <div class="erp-row-actions">
            <el-button
              v-if="row.status === 'draft'"
              v-perm="'inv:count:freeze'"
              link
              type="success"
              @click="handleStartPlan(row)"
            >
              启动盘点
            </el-button>
            <span v-else class="text-xs text-gray-400">已启动</span>
          </div>
        </template>
      </el-table-column>
    </el-table>

    <!-- Tab 2: 盘点单 -->
    <el-table v-else-if="activeTab === 'count'" v-loading="countTable.loading.value" :data="countTable.list.value" height="100%" border stripe>
      <el-table-column v-if="countCols.isVisible('billNo')" prop="billNo" label="盘点单号" width="170" fixed="left" show-overflow-tooltip />
      <el-table-column v-if="countCols.isVisible('planNo')" prop="planNo" label="来源方案" min-width="160" show-overflow-tooltip>
        <template #default="{ row }">{{ row.planNo || row.planId }}</template>
      </el-table-column>
      <el-table-column v-if="countCols.isVisible('warehouse')" label="仓库" min-width="150" show-overflow-tooltip>
        <template #default="{ row }">
          {{ row.whName || whMap.get(row.warehouseId) || row.warehouseId }}
        </template>
      </el-table-column>
      <el-table-column v-if="countCols.isVisible('mode')" label="模式" width="130" align="center">
        <template #default="{ row }">
          <el-tag :type="row.blindMode ? 'warning' : 'info'" size="small" class="mr-1">
            {{ row.blindMode ? '盲盘' : '明盘' }}
          </el-tag>
          <el-tag v-if="row.freezeStock" type="danger" size="small">冻结</el-tag>
        </template>
      </el-table-column>
      <el-table-column v-if="countCols.isVisible('snapshotAt')" label="快照时间" width="160" align="center">
        <template #default="{ row }">{{ formatDateTime(row.snapshotAt || row.createdAt) }}</template>
      </el-table-column>
      <el-table-column v-if="countCols.isVisible('status')" label="状态" width="120" align="center">
        <template #default="{ row }">
          <el-tag :type="metaOf(COUNT_STATUS_OPTIONS, row.status).tagType" size="small">
            {{ metaOf(COUNT_STATUS_OPTIONS, row.status).label }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column label="操作" :width="countActionColWidth" fixed="right" align="center">
        <template #default="{ row }">
          <div class="erp-row-actions">
            <el-button
              v-perm="'inv:count:edit'"
              link
              type="primary"
              @click="openCountEntry(row)"
            >
              实盘/复盘录入
            </el-button>
            <el-button
              v-if="row.status === 'counting'"
              v-perm="'inv:count:edit'"
              link
              type="success"
              @click="handleGenerateDiff(row)"
            >
              生成盈亏单
            </el-button>
          </div>
        </template>
      </el-table-column>
    </el-table>

    <!-- Tab 3: 盘盈盘亏单 -->
    <el-table v-else v-loading="diffTable.loading.value" :data="diffTable.list.value" height="100%" border stripe>
      <el-table-column v-if="diffCols.isVisible('billNo')" prop="billNo" label="盈亏单号" width="170" fixed="left" show-overflow-tooltip />
      <el-table-column v-if="diffCols.isVisible('countBillNo')" label="来源盘点单" min-width="165" show-overflow-tooltip>
        <template #default="{ row }">{{ row.countBillNo || row.countId }}</template>
      </el-table-column>
      <el-table-column v-if="diffCols.isVisible('warehouse')" label="仓库" min-width="150" show-overflow-tooltip>
        <template #default="{ row }">
          {{ row.whName || whMap.get(row.warehouseId) || row.warehouseId }}
        </template>
      </el-table-column>
      <el-table-column v-if="diffCols.isVisible('docStatus')" label="状态" width="95" align="center">
        <template #default="{ row }">
          <el-tag :type="metaOf(DOC_STATUS_OPTIONS, row.docStatus).tagType" size="small">
            {{ metaOf(DOC_STATUS_OPTIONS, row.docStatus).label }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column v-if="diffCols.isVisible('gainQty')" label="盘盈数量" width="100" align="right">
        <template #default="{ row }">
          <span class="tabular-nums text-emerald-700">+{{ formatQty(row.gainQty) }}</span>
        </template>
      </el-table-column>
      <el-table-column v-if="diffCols.isVisible('lossQty')" label="盘亏数量" width="100" align="right">
        <template #default="{ row }">
          <span class="tabular-nums text-red-600">-{{ formatQty(row.lossQty) }}</span>
        </template>
      </el-table-column>
      <el-table-column v-if="canViewInvCost && diffCols.isVisible('netAmount')" label="净盈亏金额(未税成本)" width="120" align="right">
        <template #default="{ row }">
          <span class="tabular-nums font-medium">{{ formatMoney(row.netAmount) }}</span>
        </template>
      </el-table-column>
      <el-table-column v-if="diffCols.isVisible('createdAt')" label="创建时间" width="160" align="center">
        <template #default="{ row }">{{ formatDateTime(row.createdAt) }}</template>
      </el-table-column>
      <el-table-column label="操作" :width="diffActionColWidth" fixed="right" align="center">
        <template #default="{ row }">
          <div class="erp-row-actions">
            <el-button link type="primary" @click="openDiffDetail(row)">查看明细</el-button>
            <el-button
              v-if="row.docStatus === 'draft' || row.docStatus === 'pending'"
              v-perm="'inv:count:audit'"
              link
              type="success"
              @click="handleAuditDiff(row)"
            >
              审核过账
            </el-button>
          </div>
        </template>
      </el-table-column>
    </el-table>

    <template #extra>

    <!-- 新建盘点方案弹窗 -->
    <el-dialog v-model="planDialogVisible" title="新建盘点方案" width="540px">
      <el-form :model="planForm" label-width="100px">
        <el-form-item label="方案名称">
          <el-input v-model="planForm.planName" placeholder="例如：2026年Q4主仓全盘" />
        </el-form-item>
        <el-form-item label="盘点仓库" required>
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
        <el-form-item label="盘点类型" required>
          <el-select v-model="planForm.countType" class="w-full">
            <el-option
              v-for="opt in COUNT_TYPE_OPTIONS"
              :key="opt.value"
              :label="opt.label"
              :value="opt.value"
            />
          </el-select>
        </el-form-item>
        <el-form-item v-if="planForm.countType === 'moved'" label="近 N 天动碰">
          <el-input-number v-model="planForm.movedDays" :min="1" :max="365" />
        </el-form-item>
        <el-form-item v-if="planForm.countType === 'category'" label="物料分类">
          <el-select v-model="planForm.categoryId" clearable filterable class="w-full">
            <el-option
              v-for="c in categories"
              :key="c.id"
              :label="`${c.catCode} ${c.catName}`"
              :value="c.id"
            />
          </el-select>
        </el-form-item>
        <el-form-item v-if="planForm.countType === 'spot'" label="抽盘物料">
          <el-select v-model="planForm.itemIds" multiple filterable class="w-full">
            <el-option
              v-for="it in items"
              :key="it.id"
              :label="`${it.itemCode} ${it.itemName}`"
              :value="it.id"
            />
          </el-select>
        </el-form-item>
        <el-form-item v-if="planForm.countType === 'location'" label="盘点库位">
          <el-select
            v-model="planForm.locationIds"
            multiple
            filterable
            placeholder="留空表示该仓全部库位"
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
        <el-form-item label="盘点模式">
          <div class="flex items-center gap-6">
            <el-checkbox v-model="planForm.blindMode">盲盘（录入时隐藏账面数）</el-checkbox>
            <el-checkbox v-model="planForm.freezeStock">冻结库存（盘点期间禁止出入库）</el-checkbox>
          </div>
        </el-form-item>
        <el-form-item label="备注">
          <el-input v-model="planForm.remark" type="textarea" :rows="2" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="planDialogVisible = false">取消</el-button>
        <el-button type="primary" :loading="planSaving" @click="handleCreatePlan">创建方案</el-button>
      </template>
    </el-dialog>

    <!-- 实盘与复盘录入弹窗 -->
    <el-dialog
      v-model="countDialogVisible"
      :title="`实盘与复盘录入 - ${currentCount?.billNo || ''}`"
      width="920px"
    >
      <div v-if="currentCount" class="mb-3 flex flex-wrap items-center justify-between gap-2 rounded bg-gray-50 p-2.5 text-xs">
        <div>
          <span>仓库：<strong>{{ currentCount.whName || whMap.get(currentCount.warehouseId) }}</strong></span>
          <el-tag :type="currentCount.blindMode ? 'warning' : 'info'" size="small" class="ml-3">
            {{ currentCount.blindMode ? '盲盘模式（已隐藏账面数）' : '明盘模式' }}
          </el-tag>
          <span class="ml-3 text-gray-500">差异超过 5% 将自动标红提示复盘</span>
        </div>
        <el-button
          v-if="currentCount.status === 'counting'"
          v-perm="'inv:count:edit'"
          type="success"
          size="small"
          @click="handleGenerateDiff(currentCount)"
        >
          一键生成盈亏单
        </el-button>
      </div>

      <el-table :data="countItems" border size="small" max-height="420">
        <el-table-column label="物料" min-width="190" show-overflow-tooltip>
          <template #default="{ row }">
            <div class="font-medium">{{ row.itemName || row.itemId }}</div>
            <div v-if="row.itemCode" class="text-xs text-gray-400">{{ row.itemCode }}</div>
          </template>
        </el-table-column>
        <el-table-column label="库位" width="135" show-overflow-tooltip>
          <template #default="{ row }">{{ formatLocation(row.locationId, row.locCode, row.locName) }}</template>
        </el-table-column>
        <el-table-column prop="batchNo" label="批次" width="110">
          <template #default="{ row }">{{ row.batchNo || '-' }}</template>
        </el-table-column>
        <el-table-column
          v-if="currentCount && !currentCount.blindMode"
          label="账面数量"
          width="100"
          align="right"
        >
          <template #default="{ row }">
            <span class="tabular-nums">{{ formatQty(row.bookQty) }}</span>
          </template>
        </el-table-column>
        <el-table-column label="序列号（序列号物料必录）" min-width="200">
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
              :disabled="currentCount?.status !== 'counting'"
            />
          </template>
        </el-table-column>
        <el-table-column label="一盘实盘数" width="120">
          <template #default="{ row }">
            <el-input
              v-model="row.firstQty"
              :disabled="currentCount?.status !== 'counting'"
              size="small"
              placeholder="实盘数"
            />
          </template>
        </el-table-column>
        <el-table-column label="复盘数（选填）" width="125">
          <template #default="{ row }">
            <el-input
              v-model="row.recountQty"
              :disabled="currentCount?.status !== 'counting'"
              size="small"
              placeholder="复盘覆盖"
            />
          </template>
        </el-table-column>
        <el-table-column
          v-if="currentCount && !currentCount.blindMode"
          label="差异"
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
        <el-table-column label="备注" min-width="120">
          <template #default="{ row }">
            <el-input
              v-model="row.remark"
              :disabled="currentCount?.status !== 'counting'"
              size="small"
            />
          </template>
        </el-table-column>
      </el-table>

      <template #footer>
        <el-button @click="countDialogVisible = false">关闭</el-button>
        <el-button
          v-if="currentCount?.status === 'counting'"
          type="primary"
          :loading="countSaving"
          @click="handleSaveCountItems"
        >
          保存实盘结果
        </el-button>
      </template>
    </el-dialog>

    <!-- 盘盈盘亏单明细抽屉 -->
    <el-drawer
      v-model="diffDrawerVisible"
      :title="`盘盈盘亏单明细 - ${currentDiff?.billNo || ''}`"
      size="720px"
    >
      <template v-if="currentDiff">
        <el-descriptions :column="2" border size="small" class="mb-4">
          <el-descriptions-item label="盈亏单号">{{ currentDiff.billNo }}</el-descriptions-item>
          <el-descriptions-item label="单据状态">
            <el-tag :type="metaOf(DOC_STATUS_OPTIONS, currentDiff.docStatus).tagType" size="small">
              {{ metaOf(DOC_STATUS_OPTIONS, currentDiff.docStatus).label }}
            </el-tag>
          </el-descriptions-item>
          <el-descriptions-item label="仓库">
            {{ currentDiff.whName || whMap.get(currentDiff.warehouseId) }}
          </el-descriptions-item>
          <el-descriptions-item label="审核时间">
            {{ formatDateTime(currentDiff.auditedAt) }}
          </el-descriptions-item>
        </el-descriptions>

        <el-table :data="currentDiff.items || []" border size="small">
          <el-table-column label="物料" min-width="180" show-overflow-tooltip>
            <template #default="{ row }">
              {{ row.itemCode }} {{ row.itemName || row.itemId }}
            </template>
          </el-table-column>
          <el-table-column label="账面数" width="90" align="right">
            <template #default="{ row }">{{ formatQty(row.bookQty) }}</template>
          </el-table-column>
          <el-table-column label="实盘数" width="90" align="right">
            <template #default="{ row }">{{ formatQty(row.actualQty) }}</template>
          </el-table-column>
          <el-table-column label="差异数" width="95" align="right">
            <template #default="{ row }">
              <span
                class="tabular-nums font-semibold"
                :class="toNumber(row.diffQty) >= 0 ? 'text-emerald-700' : 'text-red-600'"
              >
                {{ toNumber(row.diffQty) > 0 ? '+' : '' }}{{ formatQty(row.diffQty) }}
              </span>
            </template>
          </el-table-column>
          <el-table-column label="序列号" min-width="180">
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
          <el-table-column v-if="canViewInvCost" label="差异金额(未税成本)" width="110" align="right">
            <template #default="{ row }">{{ formatMoney(row.diffAmount) }}</template>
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
