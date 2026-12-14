<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { hasPerm, useTable } from '@/kernel'
import { DocAuditInfo, useFieldPerm } from '@/erp-kit'
import {
  listCategories,
  listItems,
  listWarehouses,
  unwrapList,
  type MdmCategory,
  type MdmItem,
  type MdmWarehouse,
} from '@/modules/mdm/api'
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
  listCountDiffs,
  listCountPlans,
  listCounts,
  metaOf,
  startCountPlan,
  toNumber,
  updateCountItems,
  type InvCountDiffDoc,
  type InvCountDoc,
  type InvCountItem,
  type InvCountPlan,
} from '../../api'

const { canViewInvCost } = useFieldPerm()

const activeTab = ref<'plan' | 'count' | 'diff'>('plan')
const warehouses = ref<MdmWarehouse[]>([])
const categories = ref<MdmCategory[]>([])
const items = ref<MdmItem[]>([])

const whMap = computed(() => {
  const m = new Map<string, string>()
  for (const w of warehouses.value) m.set(w.id, w.whName)
  return m
})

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
  countSaving.value = true
  try {
    await updateCountItems(
      currentCount.value.id,
      countItems.value.map((it) => ({
        id: it.id,
        firstQty: it.firstQty === '' ? null : it.firstQty,
        recountQty: it.recountQty === '' ? null : it.recountQty,
        remark: it.remark || '',
      })),
    )
    ElMessage.success('实盘数据已保存')
    const refreshed = await getCount(currentCount.value.id)
    currentCount.value = refreshed
    countItems.value = (refreshed.items || []).map((it) => ({
      ...it,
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
  const [whRes, catRes, itemRes] = await Promise.all([
    hasPerm('mdm:warehouse:list')
      ? listWarehouses().catch(() => [] as MdmWarehouse[])
      : Promise.resolve([] as MdmWarehouse[]),
    hasPerm('mdm:category:list')
      ? listCategories().catch(() => [] as MdmCategory[])
      : Promise.resolve([] as MdmCategory[]),
    hasPerm('mdm:item:list')
      ? listItems({ page: 1, pageSize: 200 }).catch(() => [] as MdmItem[])
      : Promise.resolve([] as MdmItem[]),
  ])
  warehouses.value = unwrapList(whRes)
  categories.value = unwrapList(catRes)
  items.value = unwrapList(itemRes)
}

onMounted(async () => {
  await loadOptions()
  await Promise.all([planTable.load(), countTable.load(), diffTable.load()])
})
</script>

<template>
  <div class="p-4">
    <el-card shadow="never">
      <el-tabs v-model="activeTab">
        <!-- Tab 1: 盘点方案 -->
        <el-tab-pane label="1. 盘点方案" name="plan">
          <div class="mb-3 flex flex-wrap items-center justify-between gap-2">
            <el-form :inline="true" :model="planTable.query" class="flex flex-wrap gap-y-2">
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
                <el-button type="primary" @click="planTable.search">查询</el-button>
                <el-button @click="planTable.reset">重置</el-button>
              </el-form-item>
            </el-form>
            <el-button v-perm="'inv:count:add'" type="primary" @click="openCreatePlan">
              新建盘点方案
            </el-button>
          </div>

          <el-table v-loading="planTable.loading.value" :data="planTable.list.value" border stripe size="small">
            <el-table-column prop="planNo" label="方案编号" width="165" />
            <el-table-column prop="planName" label="方案名称" min-width="150" show-overflow-tooltip>
              <template #default="{ row }">{{ row.planName || '-' }}</template>
            </el-table-column>
            <el-table-column label="盘点仓库" width="145" show-overflow-tooltip>
              <template #default="{ row }">
                {{ row.whName || whMap.get(row.warehouseId) || row.warehouseId }}
              </template>
            </el-table-column>
            <el-table-column label="盘点类型" width="125" align="center">
              <template #default="{ row }">
                <el-tag size="small" type="info">
                  {{ metaOf(COUNT_TYPE_OPTIONS, row.countType).label }}
                </el-tag>
              </template>
            </el-table-column>
            <el-table-column label="盲盘" width="75" align="center">
              <template #default="{ row }">
                <el-tag :type="row.blindMode ? 'warning' : 'info'" size="small">
                  {{ row.blindMode ? '盲盘' : '明盘' }}
                </el-tag>
              </template>
            </el-table-column>
            <el-table-column label="冻结库存" width="85" align="center">
              <template #default="{ row }">
                <el-tag :type="row.freezeStock ? 'danger' : 'success'" size="small">
                  {{ row.freezeStock ? '冻结' : '不停产' }}
                </el-tag>
              </template>
            </el-table-column>
            <el-table-column label="状态" width="95" align="center">
              <template #default="{ row }">
                <el-tag :type="metaOf(COUNT_PLAN_STATUS_OPTIONS, row.status).tagType" size="small">
                  {{ metaOf(COUNT_PLAN_STATUS_OPTIONS, row.status).label }}
                </el-tag>
              </template>
            </el-table-column>
            <el-table-column label="创建时间" width="155" align="center">
              <template #default="{ row }">{{ formatDateTime(row.createdAt) }}</template>
            </el-table-column>
            <el-table-column label="操作" width="120" fixed="right" align="center">
              <template #default="{ row }">
                <el-button
                  v-if="row.status === 'draft'"
                  v-perm="'inv:count:freeze'"
                  link
                  type="success"
                  size="small"
                  @click="handleStartPlan(row)"
                >
                  启动盘点
                </el-button>
                <span v-else class="text-xs text-gray-400">已启动</span>
              </template>
            </el-table-column>
          </el-table>

          <div class="mt-3 flex justify-end">
            <el-pagination
              v-model:current-page="planTable.page.value"
              v-model:page-size="planTable.pageSize.value"
              :total="planTable.total.value"
              layout="total, sizes, prev, pager, next"
              @current-change="planTable.load"
              @size-change="planTable.search"
            />
          </div>
        </el-tab-pane>

        <!-- Tab 2: 盘点单 -->
        <el-tab-pane label="2. 盘点单（实盘与复盘）" name="count">
          <div class="mb-3 flex flex-wrap items-center justify-between gap-2">
            <el-form :inline="true" :model="countTable.query" class="flex flex-wrap gap-y-2">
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
                  style="width: 150px"
                  @keyup.enter="countTable.search"
                />
              </el-form-item>
              <el-form-item>
                <el-button type="primary" @click="countTable.search">查询</el-button>
                <el-button @click="countTable.reset">重置</el-button>
              </el-form-item>
            </el-form>
            <el-button size="small" @click="countTable.load">刷新</el-button>
          </div>

          <el-table v-loading="countTable.loading.value" :data="countTable.list.value" border stripe size="small">
            <el-table-column prop="billNo" label="盘点单号" width="165" />
            <el-table-column prop="planNo" label="来源方案" width="155">
              <template #default="{ row }">{{ row.planNo || row.planId }}</template>
            </el-table-column>
            <el-table-column label="仓库" width="145" show-overflow-tooltip>
              <template #default="{ row }">
                {{ row.whName || whMap.get(row.warehouseId) || row.warehouseId }}
              </template>
            </el-table-column>
            <el-table-column label="模式" width="120" align="center">
              <template #default="{ row }">
                <el-tag :type="row.blindMode ? 'warning' : 'info'" size="small" class="mr-1">
                  {{ row.blindMode ? '盲盘' : '明盘' }}
                </el-tag>
                <el-tag v-if="row.freezeStock" type="danger" size="small">冻结</el-tag>
              </template>
            </el-table-column>
            <el-table-column label="快照时间" width="155" align="center">
              <template #default="{ row }">{{ formatDateTime(row.snapshotAt || row.createdAt) }}</template>
            </el-table-column>
            <el-table-column label="状态" width="120" align="center">
              <template #default="{ row }">
                <el-tag :type="metaOf(COUNT_STATUS_OPTIONS, row.status).tagType" size="small">
                  {{ metaOf(COUNT_STATUS_OPTIONS, row.status).label }}
                </el-tag>
              </template>
            </el-table-column>
            <el-table-column label="操作" width="210" fixed="right" align="center">
              <template #default="{ row }">
                <el-button
                  v-perm="'inv:count:edit'"
                  link
                  type="primary"
                  size="small"
                  @click="openCountEntry(row)"
                >
                  实盘/复盘录入
                </el-button>
                <el-button
                  v-if="row.status === 'counting'"
                  v-perm="'inv:count:edit'"
                  link
                  type="success"
                  size="small"
                  @click="handleGenerateDiff(row)"
                >
                  生成盈亏单
                </el-button>
              </template>
            </el-table-column>
          </el-table>

          <div class="mt-3 flex justify-end">
            <el-pagination
              v-model:current-page="countTable.page.value"
              v-model:page-size="countTable.pageSize.value"
              :total="countTable.total.value"
              layout="total, sizes, prev, pager, next"
              @current-change="countTable.load"
              @size-change="countTable.search"
            />
          </div>
        </el-tab-pane>

        <!-- Tab 3: 盘盈盘亏单 -->
        <el-tab-pane label="3. 盘盈盘亏单" name="diff">
          <div class="mb-3 flex flex-wrap items-center justify-between gap-2">
            <el-form :inline="true" :model="diffTable.query" class="flex flex-wrap gap-y-2">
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
                <el-button type="primary" @click="diffTable.search">查询</el-button>
                <el-button @click="diffTable.reset">重置</el-button>
              </el-form-item>
            </el-form>
            <el-button size="small" @click="diffTable.load">刷新</el-button>
          </div>

          <el-table v-loading="diffTable.loading.value" :data="diffTable.list.value" border stripe size="small">
            <el-table-column prop="billNo" label="盈亏单号" width="165" />
            <el-table-column label="来源盘点单" width="160">
              <template #default="{ row }">{{ row.countBillNo || row.countId }}</template>
            </el-table-column>
            <el-table-column label="仓库" width="145" show-overflow-tooltip>
              <template #default="{ row }">
                {{ row.whName || whMap.get(row.warehouseId) || row.warehouseId }}
              </template>
            </el-table-column>
            <el-table-column label="状态" width="95" align="center">
              <template #default="{ row }">
                <el-tag :type="metaOf(DOC_STATUS_OPTIONS, row.docStatus).tagType" size="small">
                  {{ metaOf(DOC_STATUS_OPTIONS, row.docStatus).label }}
                </el-tag>
              </template>
            </el-table-column>
            <el-table-column label="盘盈数量" width="100" align="right">
              <template #default="{ row }">
                <span class="tabular-nums text-emerald-700">+{{ formatQty(row.gainQty) }}</span>
              </template>
            </el-table-column>
            <el-table-column label="盘亏数量" width="100" align="right">
              <template #default="{ row }">
                <span class="tabular-nums text-red-600">-{{ formatQty(row.lossQty) }}</span>
              </template>
            </el-table-column>
            <el-table-column v-if="canViewInvCost" label="净盈亏金额" width="120" align="right">
              <template #default="{ row }">
                <span class="tabular-nums font-medium">{{ formatMoney(row.netAmount) }}</span>
              </template>
            </el-table-column>
            <el-table-column label="创建时间" width="155" align="center">
              <template #default="{ row }">{{ formatDateTime(row.createdAt) }}</template>
            </el-table-column>
            <el-table-column label="操作" width="170" fixed="right" align="center">
              <template #default="{ row }">
                <el-button link type="primary" size="small" @click="openDiffDetail(row)">
                  查看明细
                </el-button>
                <el-button
                  v-if="row.docStatus === 'draft' || row.docStatus === 'pending'"
                  v-perm="'inv:count:audit'"
                  link
                  type="success"
                  size="small"
                  @click="handleAuditDiff(row)"
                >
                  审核过账
                </el-button>
              </template>
            </el-table-column>
          </el-table>

          <div class="mt-3 flex justify-end">
            <el-pagination
              v-model:current-page="diffTable.page.value"
              v-model:page-size="diffTable.pageSize.value"
              :total="diffTable.total.value"
              layout="total, sizes, prev, pager, next"
              @current-change="diffTable.load"
              @size-change="diffTable.search"
            />
          </div>
        </el-tab-pane>
      </el-tabs>
    </el-card>

    <!-- 新建盘点方案弹窗 -->
    <el-dialog v-model="planDialogVisible" title="新建盘点方案" width="540px">
      <el-form :model="planForm" label-width="100px">
        <el-form-item label="方案名称">
          <el-input v-model="planForm.planName" placeholder="例如：2026年Q4主仓全盘" />
        </el-form-item>
        <el-form-item label="盘点仓库" required>
          <el-select v-model="planForm.warehouseId" filterable class="w-full">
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
          <el-table-column v-if="canViewInvCost" label="差异金额" width="110" align="right">
            <template #default="{ row }">{{ formatMoney(row.diffAmount) }}</template>
          </el-table-column>
        </el-table>

        <DocAuditInfo :doc="currentDiff" />
      </template>
    </el-drawer>
  </div>
</template>
