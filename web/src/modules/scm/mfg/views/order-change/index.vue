<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import { ArrowDown, Plus, Refresh, Search } from '@element-plus/icons-vue'
import { hasPerm } from '@/kernel/directives/perm'
import { useTable } from '@/kernel/composables/useTable'
import {
  DocColumnSelector,
  DocFormDrawer,
  DocTraceDrawer,
  ListPageLayout,
  useColumnConfig,
  useRowActionColWidth,
  type ColumnDef,
  type DocTabItem,
  type DocTotalItem,
} from '@/erp-kit'
import {
  auditMfgOrderChange,
  createMfgOrderChange,
  deleteMfgOrderChange,
  DOC_STATUS_OPTIONS,
  formatDate,
  formatQty,
  getMfgOrder,
  getMfgOrderChange,
  listMfgOrderChanges,
  listMfgOrders,
  metaOf,
  searchItems,
  todayStr,
  type MfgOrderChange,
  type MfgOrderDetailResp,
  type MfgOrderView,
} from '../../api'

const route = useRoute()
const router = useRouter()

const approvedOrders = ref<MfgOrderView[]>([])
const mdmItems = ref<Array<{ id: string; itemCode: string; itemName: string; baseUnitId: string; baseUnitName: string }>>([])
const itemMap = computed(() => {
  const m = new Map<string, (typeof mdmItems.value)[number]>()
  for (const it of mdmItems.value) m.set(it.id, it)
  return m
})

const { list: rows, total, loading, page, pageSize, query, load: refresh, search, reset } = useTable<MfgOrderChange>(
  listMfgOrderChanges,
  { orderBillNo: '', docStatus: '' },
)

async function loadRefs() {
  const [ordRes, itemRes] = await Promise.all([
    listMfgOrders({ docStatus: 'approved', page: 1, pageSize: 200 }),
    searchItems(''),
  ])
  approvedOrders.value = (ordRes.list || []).filter(
    (o) => !o.closed && o.mfgStatus !== 'finished' && o.mfgStatus !== 'closed',
  )
  mdmItems.value = itemRes.list || []
}

onMounted(async () => {
  const qBillNo = typeof route.query.billNo === 'string' ? route.query.billNo : ''
  if (qBillNo) query.orderBillNo = qBillNo
  await loadRefs()
  refresh()
  const prefillOrderId = typeof route.query.orderId === 'string' ? route.query.orderId : ''
  if (prefillOrderId) {
    await openCreate(prefillOrderId)
  }
})

// ==================== 详情列筛选配置 ====================

const {
  columns: detailColumns,
  presets: detailPresets,
  visibleKeys: detailVisibleKeys,
  activePresetKey: detailActivePreset,
  isVisible: isDetailColVisible,
  applyPreset: applyDetailPreset,
  resetColumns: resetDetailColumns,
} = useColumnConfig(
  'mfg_order_change_detail_lines',
  [
    { key: 'changeType', label: '变更类型', group: '核心差异', locked: true },
    { key: 'item', label: '子件物料', group: '核心差异', locked: true },
    { key: 'qtyDiff', label: '需求量变化', group: '核心差异', locked: true },
    { key: 'issuedQty', label: '已领料量', group: '执行情况', defaultVisible: true },
    { key: 'remark', label: '行备注', group: '其他信息', defaultVisible: false },
  ],
  [
    { key: 'all', label: '全部', keys: '*' },
    { key: 'core', label: '核心差异', keys: ['changeType', 'item', 'qtyDiff'] },
    { key: 'exec', label: '含执行情况', keys: ['changeType', 'item', 'qtyDiff', 'issuedQty', 'remark'] },
  ],
)

// ==================== 新建变更单 ====================

interface ChangeBomLine {
  changeType: 'modify' | 'add'
  orderBomId?: string
  childItemId: string
  itemLabel: string
  unitId: string
  oldRequiredQty: string
  issuedQty: string
  newRequiredQty: string
  remark: string
}

const createVisible = ref(false)
const saving = ref(false)
const selectedOrder = ref<MfgOrderDetailResp | null>(null)
const form = reactive({
  orderId: '',
  billDate: todayStr(),
  changeReason: '',
  newPlanQty: '1',
  newPlanStartDate: '',
  newPlanEndDate: '',
  remark: '',
  items: [] as ChangeBomLine[],
})

const createHeaderTabs: DocTabItem[] = [{ name: 'remark', label: '变更备注与说明' }]

const createTotals = computed<DocTotalItem[]>(() => {
  const arr: DocTotalItem[] = [{ label: '变更行数', value: form.items.length }]
  if (selectedOrder.value) {
    arr.push({
      label: '计划产量变化',
      value: `${formatQty(selectedOrder.value.planQty)} → ${formatQty(form.newPlanQty || '0')}`,
      highlight: true,
    })
  } else {
    arr.push({ label: '新计划产量', value: formatQty(form.newPlanQty || '0'), highlight: true })
  }
  return arr
})

async function onSelectOrder(orderId: string) {
  if (!orderId) {
    selectedOrder.value = null
    form.items = []
    return
  }
  const detail = await getMfgOrder(orderId)
  selectedOrder.value = detail
  form.newPlanQty = String(detail.planQty || '1')
  form.newPlanStartDate = detail.planStartDate ? detail.planStartDate.slice(0, 10) : ''
  form.newPlanEndDate = detail.planEndDate ? detail.planEndDate.slice(0, 10) : ''
  form.items = (detail.boms || []).map((b) => ({
    changeType: 'modify',
    orderBomId: b.id,
    childItemId: b.childItemId,
    itemLabel: `${b.itemCode || ''} ${b.itemName || ''}`.trim(),
    unitId: b.unitId || '',
    oldRequiredQty: String(b.requiredQty || '0'),
    issuedQty: String(b.issuedQty || '0'),
    newRequiredQty: String(b.requiredQty || '0'),
    remark: '',
  }))
}

async function openCreate(prefillOrderId = '') {
  form.orderId = prefillOrderId
  form.billDate = todayStr()
  form.changeReason = ''
  form.newPlanQty = '1'
  form.newPlanStartDate = ''
  form.newPlanEndDate = ''
  form.remark = ''
  form.items = []
  selectedOrder.value = null
  createVisible.value = true
  if (prefillOrderId) {
    await onSelectOrder(prefillOrderId)
  }
}

function addNewBomLine() {
  form.items.push({
    changeType: 'add',
    childItemId: '',
    itemLabel: '',
    unitId: '',
    oldRequiredQty: '0',
    issuedQty: '0',
    newRequiredQty: '1',
    remark: '',
  })
}

function onNewItemChange(line: ChangeBomLine) {
  const info = itemMap.value.get(line.childItemId)
  if (!info) return
  line.unitId = info.baseUnitId
  line.itemLabel = `${info.itemCode} ${info.itemName}`
}

async function handleCreate() {
  if (!form.orderId) {
    ElMessage.warning('请选择原生产订单')
    return
  }
  if (!form.changeReason.trim()) {
    ElMessage.warning('请填写变更原因')
    return
  }
  if (!form.items.length) {
    ElMessage.warning('请至少保留一条变更明细')
    return
  }
  saving.value = true
  try {
    await createMfgOrderChange({
      orderId: form.orderId,
      billDate: `${form.billDate}T00:00:00Z`,
      changeReason: form.changeReason.trim(),
      newPlanQty: form.newPlanQty,
      newPlanStartDate: form.newPlanStartDate ? `${form.newPlanStartDate}T00:00:00Z` : undefined,
      newPlanEndDate: form.newPlanEndDate ? `${form.newPlanEndDate}T00:00:00Z` : undefined,
      remark: form.remark.trim(),
      items: form.items.map((l) => ({
        changeType: l.changeType,
        orderBomId: l.orderBomId || undefined,
        childItemId: l.childItemId,
        unitId: l.unitId,
        newRequiredQty: l.newRequiredQty,
        remark: l.remark,
      })),
    })
    ElMessage.success('生产订单变更单已创建')
    createVisible.value = false
    refresh()
  } finally {
    saving.value = false
  }
}

// ==================== 详情抽屉 ====================

const detailVisible = ref(false)
const detailLoading = ref(false)
const currentDetail = ref<MfgOrderChange | null>(null)

const detailHeaderTabs: DocTabItem[] = [{ name: 'remark', label: '变更备注与说明' }]

const detailTotals = computed<DocTotalItem[]>(() => {
  if (!currentDetail.value) return []
  return [
    { label: '变更行数', value: currentDetail.value.items?.length || 0 },
    {
      label: '计划产量变化',
      value: `${formatQty(currentDetail.value.oldPlanQty)} → ${formatQty(currentDetail.value.newPlanQty)}`,
      highlight: true,
    },
  ]
})

const detailSourceRef = computed(() => {
  if (!currentDetail.value?.orderBillNo) return null
  const billNo = currentDetail.value.orderBillNo
  return {
    label: '原生产订单',
    billNo,
    onClick: () => {
      detailVisible.value = false
      router.push({ path: '/mfg/order', query: { billNo } })
    },
  }
})

async function openDetail(row: MfgOrderChange) {
  detailVisible.value = true
  detailLoading.value = true
  try {
    currentDetail.value = await getMfgOrderChange(row.id)
  } finally {
    detailLoading.value = false
  }
}

async function handleAudit(row: MfgOrderChange) {
  await ElMessageBox.confirm(
    `确认审核生产订单变更单「${row.billNo}」？审核后将原子更新原工单「${row.orderBillNo}」产量与 BOM，并重新对齐库存预扣。`,
    '审核确认',
    { type: 'warning' },
  )
  await auditMfgOrderChange(row.id)
  ElMessage.success('变更单已审核生效')
  refresh()
  if (detailVisible.value && currentDetail.value?.id === row.id) {
    await openDetail(row)
  }
}

async function handleDelete(row: MfgOrderChange) {
  await ElMessageBox.confirm(`确认删除草稿变更单「${row.billNo}」？`, '删除确认', { type: 'warning' })
  await deleteMfgOrderChange(row.id)
  ElMessage.success('已删除')
  if (detailVisible.value && currentDetail.value?.id === row.id) {
    detailVisible.value = false
  }
  refresh()
}

// ==================== 追溯 ====================

const traceVisible = ref(false)
const traceBillId = ref('')
function openTrace(row: MfgOrderChange) {
  traceBillId.value = row.id
  traceVisible.value = true
}

const allListColumns: ColumnDef[] = [
  { key: 'billNo', label: '变更单号', locked: true },
  { key: 'orderBillNo', label: '原生产订单' },
  { key: 'item', label: '产成品' },
  { key: 'billDate', label: '变更日期' },
  { key: 'changeSeq', label: '变更次序' },
  { key: 'planQty', label: '计划产量变化' },
  { key: 'changeReason', label: '变更原因' },
  { key: 'docStatus', label: '审批状态' },
]

const {
  visibleKeys: listVisibleKeys,
  isVisible: isListColVisible,
  resetColumns: resetListColumns,
} = useColumnConfig('mfg.order_change.list', allListColumns)

type RowActionKey = 'audit' | 'trace' | 'delete'

interface RowActionItem {
  key: RowActionKey
  label: string
  type?: 'primary' | 'success' | 'warning' | 'danger' | 'info'
  danger?: boolean
  divided?: boolean
}

function getRowActionLayout(row: MfgOrderChange): {
  primary: RowActionItem | null
  inlineExtra: RowActionItem | null
  more: RowActionItem[]
} {
  const candidates: RowActionItem[] = []
  if (row.docStatus === 'draft' && hasPerm('mfg:order_change:audit')) {
    candidates.push({ key: 'audit', label: '审核生效', type: 'success' })
  }
  candidates.push({ key: 'trace', label: '追溯', type: 'primary' })
  if (row.docStatus === 'draft' && hasPerm('mfg:order_change:remove')) {
    candidates.push({ key: 'delete', label: '删除', type: 'danger', danger: true, divided: true })
  }

  const primaryOrder: RowActionKey[] = ['audit', 'trace']
  const primaryIdx = candidates.findIndex((item) => primaryOrder.includes(item.key))
  const primary = primaryIdx >= 0 ? candidates.splice(primaryIdx, 1)[0] : null

  if (candidates.length === 1) {
    return { primary, inlineExtra: candidates[0], more: [] }
  }
  return { primary, inlineExtra: null, more: candidates }
}

const rowActionMap = computed(() => {
  const map = new Map<string, ReturnType<typeof getRowActionLayout>>()
  for (const r of rows.value) map.set(r.id, getRowActionLayout(r))
  return map
})

function rowActionsOf(row: MfgOrderChange) {
  return rowActionMap.value.get(row.id) ?? getRowActionLayout(row)
}

const actionColWidth = useRowActionColWidth(rows, rowActionsOf)

function triggerRowAction(row: MfgOrderChange, key: RowActionKey) {
  switch (key) {
    case 'audit':
      void handleAudit(row)
      break
    case 'trace':
      openTrace(row)
      break
    case 'delete':
      void handleDelete(row)
      break
  }
}

function handleMoreCommand(row: MfgOrderChange, cmd: string | number | Record<string, unknown>) {
  triggerRowAction(row, cmd as RowActionKey)
}
</script>

<template>
  <ListPageLayout
    v-model:visible-keys="listVisibleKeys"
    v-model:page="page"
    v-model:page-size="pageSize"
    :loading="loading"
    :columns="allListColumns"
    :total="total"
    @refresh="refresh"
    @page-change="refresh"
    @reset-columns="resetListColumns"
  >
    <template #search>
      <el-form :inline="true" :model="query" @submit.prevent="search">
        <el-form-item label="单号">
          <el-input v-model="query.orderBillNo" placeholder="变更单号 / 原工单号" clearable style="width: 200px" @keyup.enter="search" />
        </el-form-item>
        <el-form-item label="审批状态">
          <el-select v-model="query.docStatus" placeholder="全部" clearable style="width: 120px">
            <el-option v-for="o in DOC_STATUS_OPTIONS" :key="o.value" :label="o.label" :value="o.value" />
          </el-select>
        </el-form-item>
        <el-form-item>
          <el-button type="primary" :icon="Search" @click="search">查询</el-button>
          <el-button :icon="Refresh" @click="reset">重置</el-button>
        </el-form-item>
      </el-form>
    </template>

    <template #toolbar>
      <el-button v-perm="'mfg:order_change:add'" type="primary" :icon="Plus" @click="openCreate()">发起生产订单变更</el-button>
    </template>

    <el-table v-loading="loading" :data="rows" height="100%" border stripe>
      <el-table-column v-if="isListColVisible('billNo')" prop="billNo" label="变更单号" width="170" fixed="left">
        <template #default="{ row }">
          <el-link type="primary" @click="openDetail(row)">{{ row.billNo }}</el-link>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('orderBillNo')" prop="orderBillNo" label="原生产订单" min-width="160" show-overflow-tooltip>
        <template #default="{ row }">
          <el-link type="info" @click="router.push({ path: '/mfg/order', query: { billNo: row.orderBillNo } })">
            {{ row.orderBillNo }}
          </el-link>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('item')" label="产成品" min-width="180" show-overflow-tooltip>
        <template #default="{ row }">{{ row.itemCode }} {{ row.itemName }}</template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('billDate')" label="变更日期" width="110">
        <template #default="{ row }">{{ formatDate(row.billDate) }}</template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('changeSeq')" prop="changeSeq" label="变更次序" width="90" align="center">
        <template #default="{ row }">第 {{ row.changeSeq }} 次</template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('planQty')" label="计划产量变化" width="145" align="right">
        <template #default="{ row }">
          <span class="tabular-nums">{{ formatQty(row.oldPlanQty) }} → {{ formatQty(row.newPlanQty) }}</span>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('changeReason')" prop="changeReason" label="变更原因" min-width="170" show-overflow-tooltip />
      <el-table-column v-if="isListColVisible('docStatus')" label="审批状态" width="95" align="center">
        <template #default="{ row }">
          <el-tag :type="metaOf(DOC_STATUS_OPTIONS, row.docStatus).tagType" size="small">
            {{ metaOf(DOC_STATUS_OPTIONS, row.docStatus).label }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column label="操作" :width="actionColWidth" fixed="right">
        <template #default="{ row }">
          <div class="erp-row-actions">
            <el-button link type="primary" @click="openDetail(row)">详情</el-button>
            <el-button
              v-if="rowActionsOf(row).primary"
              link
              :type="rowActionsOf(row).primary!.type"
              @click="triggerRowAction(row, rowActionsOf(row).primary!.key)"
            >
              {{ rowActionsOf(row).primary!.label }}
            </el-button>
            <el-button
              v-if="rowActionsOf(row).inlineExtra"
              link
              :type="rowActionsOf(row).inlineExtra!.type"
              @click="triggerRowAction(row, rowActionsOf(row).inlineExtra!.key)"
            >
              {{ rowActionsOf(row).inlineExtra!.label }}
            </el-button>
            <el-dropdown
              v-if="rowActionsOf(row).more.length"
              trigger="click"
              @command="handleMoreCommand(row, $event)"
            >
              <el-button link type="primary">
                更多<el-icon class="el-icon--right"><ArrowDown /></el-icon>
              </el-button>
              <template #dropdown>
                <el-dropdown-menu>
                  <el-dropdown-item
                    v-for="act in rowActionsOf(row).more"
                    :key="act.key"
                    :command="act.key"
                    :divided="act.divided"
                    :style="act.danger ? { color: 'var(--el-color-danger)' } : undefined"
                  >
                    {{ act.label }}
                  </el-dropdown-item>
                </el-dropdown-menu>
              </template>
            </el-dropdown>
          </div>
        </template>
      </el-table-column>
    </el-table>

    <template #extra>
      <!-- 6 段式：新建变更单抽屉 -->
      <DocFormDrawer
        v-model="createVisible"
        title="发起生产订单变更"
        mode="create"
        :header-tabs="createHeaderTabs"
        detail-tab-label="BOM 用料变更明细"
        :totals="createTotals"
        :show-trace-tab="false"
        :show-log-tab="false"
        size="88%"
      >
        <template #toolbar>
          <el-button size="small" type="primary" :loading="saving" @click="handleCreate">保存变更单草稿</el-button>
        </template>

        <template #header>
          <el-form :model="form" label-width="90px" size="small">
            <div class="grid grid-cols-1 gap-x-4 md:grid-cols-3">
              <el-form-item label="原生产订单" required>
                <el-select v-model="form.orderId" filterable placeholder="选择执行中工单" style="width: 100%" @change="onSelectOrder">
                  <el-option
                    v-for="o in approvedOrders"
                    :key="o.id"
                    :label="`${o.billNo} (${o.itemName || ''})`"
                    :value="o.id"
                  />
                </el-select>
              </el-form-item>
              <el-form-item label="变更日期">
                <el-date-picker v-model="form.billDate" type="date" value-format="YYYY-MM-DD" style="width: 100%" />
              </el-form-item>
              <el-form-item label="变更原因" required>
                <el-input v-model="form.changeReason" placeholder="如：客户加急改产 / 工程变更 BOM" />
              </el-form-item>
              <el-form-item label="新计划产量" required>
                <el-input v-model="form.newPlanQty" :placeholder="`>= 已完工 ${selectedOrder?.completedQty || 0}`" />
              </el-form-item>
              <el-form-item label="新计划开工">
                <el-date-picker v-model="form.newPlanStartDate" type="date" value-format="YYYY-MM-DD" style="width: 100%" />
              </el-form-item>
              <el-form-item label="新计划完工">
                <el-date-picker v-model="form.newPlanEndDate" type="date" value-format="YYYY-MM-DD" style="width: 100%" />
              </el-form-item>
            </div>
          </el-form>
        </template>

        <template #header-tab-remark>
          <el-form :model="form" label-width="90px" size="small">
            <el-form-item label="变更备注">
              <el-input v-model="form.remark" placeholder="补充变更说明" />
            </el-form-item>
          </el-form>
        </template>

        <template #detail-toolbar>
          <span class="text-xs text-gray-500">
            支持新增 / 修改；新需求量不得小于已领料量，审核生效后原子更新原工单产量与 BOM
          </span>
          <el-button v-if="form.orderId" size="small" type="primary" plain @click="addNewBomLine">+ 新增用料行</el-button>
        </template>

        <el-table :data="form.items" border stripe size="small" empty-text="请选择原生产订单">
          <el-table-column label="类型" width="75" align="center">
            <template #default="{ row }">
              <el-tag :type="row.changeType === 'add' ? 'success' : 'warning'" size="small">
                {{ row.changeType === 'add' ? '新增' : '修改' }}
              </el-tag>
            </template>
          </el-table-column>
          <el-table-column label="子件物料" min-width="200">
            <template #default="{ row }">
              <span v-if="row.changeType === 'modify'">{{ row.itemLabel }}</span>
              <el-select
                v-else
                v-model="row.childItemId"
                filterable
                placeholder="选择物料"
                size="small"
                style="width: 100%"
                @change="onNewItemChange(row)"
              >
                <el-option v-for="it in mdmItems" :key="it.id" :label="`${it.itemCode} ${it.itemName}`" :value="it.id" />
              </el-select>
            </template>
          </el-table-column>
          <el-table-column label="原需求 / 已领料" width="140" align="right">
            <template #default="{ row }">{{ formatQty(row.oldRequiredQty) }} / {{ formatQty(row.issuedQty) }}</template>
          </el-table-column>
          <el-table-column label="新需求量" width="120">
            <template #default="{ row }"><el-input v-model="row.newRequiredQty" size="small" /></template>
          </el-table-column>
          <el-table-column label="备注" min-width="140">
            <template #default="{ row }"><el-input v-model="row.remark" size="small" /></template>
          </el-table-column>
          <el-table-column label="" width="55" align="center" fixed="right">
            <template #default="{ row, $index }">
              <el-button v-if="row.changeType === 'add'" link type="danger" @click="form.items.splice($index, 1)">删</el-button>
            </template>
          </el-table-column>
        </el-table>
      </DocFormDrawer>

      <!-- 6 段式：变更详情抽屉 -->
      <DocFormDrawer
        v-model="detailVisible"
        title="生产订单变更单"
        mode="view"
        :loading="detailLoading"
        bill-type="mfg_order_change"
        :bill-id="currentDetail?.id || ''"
        :bill-no="currentDetail?.billNo || ''"
        :doc-status="currentDetail?.docStatus || ''"
        :change-label="currentDetail ? `第 ${currentDetail.changeSeq} 次变更` : ''"
        change-tag-type="warning"
        :header-tabs="detailHeaderTabs"
        detail-tab-label="变更明细对比"
        :totals="detailTotals"
        :audit-doc="currentDetail"
        :source-ref="detailSourceRef"
        size="86%"
      >
        <template #toolbar>
          <template v-if="currentDetail">
            <el-button
              v-if="currentDetail.docStatus === 'draft'"
              v-perm="'mfg:order_change:audit'"
              size="small"
              type="success"
              @click="handleAudit(currentDetail)"
            >
              审核生效
            </el-button>
            <el-button
              v-if="currentDetail.docStatus === 'draft'"
              v-perm="'mfg:order_change:remove'"
              size="small"
              type="danger"
              plain
              @click="handleDelete(currentDetail)"
            >
              删除
            </el-button>
          </template>
        </template>

        <template #header>
          <el-descriptions v-if="currentDetail" :column="4" border size="small">
            <el-descriptions-item label="原生产订单">
              <el-link
                type="primary"
                @click="detailVisible = false; router.push({ path: '/mfg/order', query: { billNo: currentDetail.orderBillNo } })"
              >
                {{ currentDetail.orderBillNo }}
              </el-link>
            </el-descriptions-item>
            <el-descriptions-item label="产成品">{{ currentDetail.itemCode }} {{ currentDetail.itemName }}</el-descriptions-item>
            <el-descriptions-item label="变更日期">{{ formatDate(currentDetail.billDate) }}</el-descriptions-item>
            <el-descriptions-item label="变更次序">第 {{ currentDetail.changeSeq }} 次</el-descriptions-item>
            <el-descriptions-item label="计划产量变化">
              {{ formatQty(currentDetail.oldPlanQty) }} → {{ formatQty(currentDetail.newPlanQty) }}
            </el-descriptions-item>
            <el-descriptions-item label="计划开工变化">
              {{ formatDate(currentDetail.oldPlanStartDate) }} → {{ formatDate(currentDetail.newPlanStartDate) }}
            </el-descriptions-item>
            <el-descriptions-item label="计划完工变化">
              {{ formatDate(currentDetail.oldPlanEndDate) }} → {{ formatDate(currentDetail.newPlanEndDate) }}
            </el-descriptions-item>
            <el-descriptions-item label="已完工">{{ formatQty(currentDetail.completedQty) }}</el-descriptions-item>
            <el-descriptions-item label="变更原因" :span="4">{{ currentDetail.changeReason || '-' }}</el-descriptions-item>
          </el-descriptions>
        </template>

        <template #header-tab-remark>
          <div class="text-xs text-gray-600">备注：{{ currentDetail?.remark || '无备注' }}</div>
        </template>

        <template #detail-toolbar>
          <span class="text-xs text-gray-500">注：变更单审核生效后不可反审核，如需恢复请发起新的反向变更单</span>
          <DocColumnSelector
            v-model="detailVisibleKeys"
            :columns="detailColumns"
            :presets="detailPresets"
            :active-preset="detailActivePreset"
            @apply-preset="applyDetailPreset"
            @reset="resetDetailColumns"
          />
        </template>

        <el-table :data="currentDetail?.items || []" border stripe size="small">
          <el-table-column prop="lineNo" label="#" width="45" align="center" />
          <el-table-column v-if="isDetailColVisible('changeType')" label="类型" width="75" align="center">
            <template #default="{ row }">
              <el-tag :type="row.changeType === 'add' ? 'success' : 'warning'" size="small">
                {{ row.changeType === 'add' ? '新增' : '修改' }}
              </el-tag>
            </template>
          </el-table-column>
          <el-table-column v-if="isDetailColVisible('item')" label="子件物料" min-width="190">
            <template #default="{ row }">{{ row.childItemCode }} {{ row.childItemName }}</template>
          </el-table-column>
          <el-table-column v-if="isDetailColVisible('qtyDiff')" label="需求量变化" width="150" align="right">
            <template #default="{ row }">
              <span class="tabular-nums">
                {{ formatQty(row.oldRequiredQty) }} → <b>{{ formatQty(row.newRequiredQty) }}</b>
              </span>
            </template>
          </el-table-column>
          <el-table-column v-if="isDetailColVisible('issuedQty')" prop="issuedQty" label="已领料量" width="95" align="right" />
          <el-table-column v-if="isDetailColVisible('remark')" prop="remark" label="行备注" min-width="140" />
        </el-table>
      </DocFormDrawer>

      <DocTraceDrawer v-model="traceVisible" bill-type="mfg_order_change" :bill-id="traceBillId" />
    </template>
  </ListPageLayout>
</template>
