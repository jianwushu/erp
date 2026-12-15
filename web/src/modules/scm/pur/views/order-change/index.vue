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
  useFieldPerm,
  useRowActionColWidth,
  type ColumnDef,
  type DocTabItem,
  type DocTotalItem,
} from '@/erp-kit'
import { listItems, unwrapList, type MdmItem } from '@/modules/mdm/api'
import {
  auditOrderChange,
  createOrderChange,
  deleteOrderChange,
  DOC_STATUS_OPTIONS,
  formatDate,
  formatMoney,
  formatPrice,
  formatQty,
  getOrder,
  getOrderChange,
  listOrderChanges,
  listOrders,
  lookupBestPrice,
  metaOf,
  submitOrderChange,
  todayStr,
  type PurOrder,
  type PurOrderChange,
} from '../../api'

const route = useRoute()
const router = useRouter()
const { canViewPurPrice } = useFieldPerm()

const approvedOrders = ref<PurOrder[]>([])
const mdmItems = ref<MdmItem[]>([])
const itemMap = computed(() => {
  const m = new Map<string, MdmItem>()
  for (const it of mdmItems.value) m.set(it.id, it)
  return m
})

const {
  list: rows,
  total,
  loading,
  page,
  pageSize,
  query,
  load: refresh,
  search,
  reset,
} = useTable<PurOrderChange>(listOrderChanges, {
  orderBillNo: '',
  docStatus: '',
})

async function loadRefs() {
  const [ordRes, itemRes] = await Promise.all([
    listOrders({ docStatus: 'approved', page: 1, pageSize: 200 }),
    listItems({ page: 1, pageSize: 500 }),
  ])
  approvedOrders.value = (ordRes.list || []).filter((o) => !o.closed)
  mdmItems.value = unwrapList<MdmItem>(itemRes)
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
  'pur_order_change_detail_lines',
  [
    { key: 'changeType', label: '变更类型', group: '核心差异', locked: true },
    { key: 'item', label: '物料', group: '核心差异', locked: true },
    { key: 'qtyDiff', label: '数量变化', group: '核心差异', locked: true },
    { key: 'executedQty', label: '已执行量', group: '执行与交付', defaultVisible: true },
    { key: 'priceDiff', label: '未税单价变化', group: '价格财务', defaultVisible: true },
    { key: 'priceTaxDiff', label: '含税单价变化', group: '价格财务', defaultVisible: true },
    { key: 'dateDiff', label: '交期变化', group: '执行与交付', defaultVisible: true },
    { key: 'bizStatus', label: '业务状态变化', group: '执行与交付', defaultVisible: true },
    { key: 'remark', label: '行备注', group: '其他信息', defaultVisible: false },
  ],
  [
    { key: 'all', label: '全部', keys: '*' },
    { key: 'core', label: '核心差异', keys: ['changeType', 'item', 'qtyDiff', 'priceTaxDiff', 'bizStatus'] },
    { key: 'price', label: '价格财务', keys: ['changeType', 'item', 'qtyDiff', 'priceDiff', 'priceTaxDiff'] },
    { key: 'delivery', label: '执行交期', keys: ['changeType', 'item', 'qtyDiff', 'executedQty', 'dateDiff', 'bizStatus'] },
  ],
)

// ==================== 新建变更单 ====================

interface ChangeFormLine {
  changeType: 'modify' | 'add' | 'cancel'
  orderItemId?: string
  itemId: string
  itemLabel: string
  unitId: string
  oldQty: string
  linkedQty: string
  executedQty: string
  newQty: string
  oldPrice: string
  newPrice: string
  oldPriceWithTax: string
  newPriceWithTax: string
  oldTaxRate: string
  newTaxRate: string
  oldExpectedDate: string
  newExpectedDate: string
  oldClosed: boolean
  newClosed: boolean
  remark: string
}

function hasDownstream(row: ChangeFormLine): boolean {
  return Number(row.linkedQty || 0) > 0 || Number(row.executedQty || 0) > 0
}

function changeTypeLabel(ct: string): string {
  if (ct === 'add') return '新增'
  if (ct === 'cancel') return '取消'
  return '修改'
}

function changeTypeTag(ct: string): 'success' | 'danger' | 'warning' {
  if (ct === 'add') return 'success'
  if (ct === 'cancel') return 'danger'
  return 'warning'
}

function onChangeTypeSelect(row: ChangeFormLine) {
  if (row.changeType === 'cancel') {
    row.newClosed = true
    row.newQty = '0'
  } else {
    row.newClosed = row.oldClosed
    if (Number(row.newQty) <= 0) {
      row.newQty = row.oldQty || '1'
    }
  }
}

const createVisible = ref(false)
const saving = ref(false)
const selectedOrder = ref<PurOrder | null>(null)
const form = reactive({
  orderId: '',
  billDate: todayStr(),
  changeReason: '',
  remark: '',
  items: [] as ChangeFormLine[],
})

const createHeaderTabs: DocTabItem[] = [{ name: 'remark', label: '备注与说明' }]

const createTotals = computed<DocTotalItem[]>(() => {
  const oldQty = form.items.reduce((s, r) => s + (Number(r.oldQty) || 0), 0)
  const newQty = form.items.reduce((s, r) => s + (r.changeType === 'cancel' ? 0 : Number(r.newQty) || 0), 0)
  return [
    { label: '明细行数', value: form.items.length },
    { label: '原总数量', value: formatQty(oldQty) },
    { label: '变更后总数量', value: formatQty(newQty), highlight: true },
  ]
})

async function onSelectOrder(orderId: string) {
  if (!orderId) {
    selectedOrder.value = null
    form.items = []
    return
  }
  const detail = await getOrder(orderId)
  selectedOrder.value = detail
  form.items = (detail.items || []).map((it) => ({
    changeType: 'modify',
    orderItemId: it.id,
    itemId: it.itemId,
    itemLabel: `${it.itemCode || ''} ${it.itemName || ''}`.trim(),
    unitId: it.unitId || '',
    oldQty: String(it.qty ?? '0'),
    linkedQty: String(it.linkedQty ?? '0'),
    executedQty: String(it.executedQty ?? '0'),
    newQty: String(it.qty ?? '0'),
    oldPrice: String(it.price ?? '0'),
    newPrice: String(it.price ?? '0'),
    oldPriceWithTax: String(it.priceWithTax ?? '0'),
    newPriceWithTax: String(it.priceWithTax ?? '0'),
    oldTaxRate: String(it.taxRate ?? '13'),
    newTaxRate: String(it.taxRate ?? '13'),
    oldExpectedDate: it.expectedDate ? formatDate(it.expectedDate) : '',
    newExpectedDate: it.expectedDate ? formatDate(it.expectedDate) : '',
    oldClosed: Boolean(it.closed),
    newClosed: Boolean(it.closed),
    remark: it.remark || '',
  }))
}

async function openCreate(prefillOrderId = '') {
  form.orderId = prefillOrderId
  form.billDate = todayStr()
  form.changeReason = ''
  form.remark = ''
  form.items = []
  selectedOrder.value = null
  createVisible.value = true
  if (prefillOrderId) {
    await onSelectOrder(prefillOrderId)
  }
}

function addNewLine() {
  form.items.push({
    changeType: 'add',
    itemId: '',
    itemLabel: '',
    unitId: '',
    oldQty: '0',
    linkedQty: '0',
    executedQty: '0',
    newQty: '1',
    oldPrice: '0',
    newPrice: '0',
    oldPriceWithTax: '0',
    newPriceWithTax: '0',
    oldTaxRate: '13',
    newTaxRate: '13',
    oldExpectedDate: '',
    newExpectedDate: '',
    oldClosed: false,
    newClosed: false,
    remark: '',
  })
}

async function fillChangeLineBestPrice(line: ChangeFormLine) {
  if (!line.itemId) return
  const targetItemId = line.itemId
  const targetSupplierId = selectedOrder.value?.supplierId || ''
  try {
    const res = await lookupBestPrice({
      supplierId: targetSupplierId || undefined,
      itemId: targetItemId,
      qty: line.newQty || '1',
      billDate: form.billDate ? `${form.billDate}T00:00:00Z` : undefined,
    })
    if (line.itemId !== targetItemId || (selectedOrder.value?.supplierId || '') !== targetSupplierId) return
    if (res.matched && (res.price !== null || res.priceWithTax !== null)) {
      line.newPrice = res.price !== null && res.price !== undefined ? String(res.price) : '0'
      line.newTaxRate = String(res.taxRate ?? line.newTaxRate ?? '0')
      line.newPriceWithTax =
        res.priceWithTax !== null && res.priceWithTax !== undefined ? String(res.priceWithTax) : '0'
    }
  } catch {
    // 查价失败时保留 0 等待人工填写，不回退基础资料参考价
  }
}

function onNewLineItemChange(line: ChangeFormLine) {
  const info = itemMap.value.get(line.itemId)
  if (!info) return
  line.unitId = info.baseUnitId || ''
  line.itemLabel = `${info.itemCode} ${info.itemName}`
  if (Number(line.newPrice || 0) === 0 && Number(line.newPriceWithTax || 0) === 0) {
    void fillChangeLineBestPrice(line)
  }
}

async function handleCreate() {
  if (!form.orderId) {
    ElMessage.warning('请选择需要变更的采购订单')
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
    await createOrderChange({
      orderId: form.orderId,
      billDate: `${form.billDate}T00:00:00Z`,
      changeReason: form.changeReason.trim(),
      remark: form.remark.trim(),
      items: form.items.map((l) => ({
        changeType: l.changeType,
        orderItemId: l.orderItemId || undefined,
        itemId: l.itemId,
        unitId: l.unitId,
        newQty: l.newQty,
        newPrice: l.newPrice,
        newPriceWithTax: l.newPriceWithTax,
        newTaxRate: l.newTaxRate,
        newExpectedDate: l.newExpectedDate ? `${l.newExpectedDate}T00:00:00Z` : undefined,
        newClosed: l.newClosed,
        remark: l.remark,
      })),
    })
    ElMessage.success('采购订单变更单已创建')
    createVisible.value = false
    refresh()
  } finally {
    saving.value = false
  }
}

// ==================== 详情抽屉 ====================

const detailVisible = ref(false)
const detailLoading = ref(false)
const currentDetail = ref<PurOrderChange | null>(null)

const detailHeaderTabs: DocTabItem[] = [{ name: 'remark', label: '变更备注与说明' }]

const detailTotals = computed<DocTotalItem[]>(() => {
  if (!currentDetail.value) return []
  const arr: DocTotalItem[] = [
    { label: '变更行数', value: currentDetail.value.items?.length || 0 },
    {
      label: '数量对比',
      value: `${formatQty(currentDetail.value.oldTotalQty)} → ${formatQty(currentDetail.value.newTotalQty)}`,
    },
  ]
  if (canViewPurPrice.value) {
    const diff = Number(currentDetail.value.newAmountWithTax || 0) - Number(currentDetail.value.oldAmountWithTax || 0)
    arr.push(
      {
        label: '含税总额对比',
        value: `¥${formatMoney(currentDetail.value.oldAmountWithTax)} → ¥${formatMoney(currentDetail.value.newAmountWithTax)}`,
        highlight: true,
      },
      {
        label: '净额增减',
        value: `${diff >= 0 ? '+' : ''}¥${formatMoney(diff)}`,
        muted: diff === 0,
      },
    )
  }
  return arr
})

const detailSourceRef = computed(() => {
  if (!currentDetail.value?.orderBillNo) return null
  const billNo = currentDetail.value.orderBillNo
  return {
    label: '原采购订单',
    billNo,
    onClick: () => {
      detailVisible.value = false
      router.push({ path: '/pur/order', query: { billNo } })
    },
  }
})

async function openDetail(row: PurOrderChange) {
  detailVisible.value = true
  detailLoading.value = true
  try {
    currentDetail.value = await getOrderChange(row.id)
  } finally {
    detailLoading.value = false
  }
}

async function handleSubmit(row: PurOrderChange) {
  await ElMessageBox.confirm(
    `确认提交采购订单变更单「${row.billNo}」审批？提交后将按审批流规则流转给采购经理。`,
    '提交审批',
    { type: 'warning' },
  )
  const res = await submitOrderChange(row.id)
  ElMessage.success(res.docStatus === 'pending' ? '已提交审批，等待审批人处理' : '无审批流，变更已直接生效')
  refresh()
  if (detailVisible.value && currentDetail.value?.id === row.id) {
    await openDetail(row)
  }
}

async function handleAudit(row: PurOrderChange) {
  await ElMessageBox.confirm(
    `确认直接审核采购订单变更单「${row.billNo}」？审核后变更将立即原子生效至原采购订单「${row.orderBillNo}」。`,
    '审核确认',
    { type: 'warning' },
  )
  await auditOrderChange(row.id)
  ElMessage.success('变更单已审核生效')
  refresh()
  if (detailVisible.value && currentDetail.value?.id === row.id) {
    await openDetail(row)
  }
}

async function handleDelete(row: PurOrderChange) {
  await ElMessageBox.confirm(`确认删除草稿变更单「${row.billNo}」？`, '删除确认', { type: 'warning' })
  await deleteOrderChange(row.id)
  ElMessage.success('已删除')
  if (detailVisible.value && currentDetail.value?.id === row.id) {
    detailVisible.value = false
  }
  refresh()
}

// ==================== 追溯 ====================

const traceVisible = ref(false)
const traceBillId = ref('')
function openTrace(row: PurOrderChange) {
  traceBillId.value = row.id
  traceVisible.value = true
}

const allListColumns: ColumnDef[] = [
  { key: 'billNo', label: '变更单号', locked: true },
  { key: 'orderBillNo', label: '原采购订单' },
  { key: 'changeSeq', label: '变更次序' },
  { key: 'supplierName', label: '供应商' },
  { key: 'qtyChange', label: '数量变化' },
  { key: 'amountChange', label: '含税总额变化' },
  { key: 'changeReason', label: '变更原因' },
  { key: 'docStatus', label: '审批状态' },
]

const listColumnDefs = computed<ColumnDef[]>(() =>
  allListColumns.filter((c) => {
    if (c.key === 'amountChange' && !canViewPurPrice.value) return false
    return true
  }),
)

const {
  visibleKeys: listVisibleKeys,
  isVisible: isListColVisible,
  resetColumns: resetListColumns,
} = useColumnConfig('pur.order_change.list', allListColumns)

type RowActionKey = 'submit' | 'audit' | 'trace' | 'delete'

interface RowActionItem {
  key: RowActionKey
  label: string
  type?: 'primary' | 'success' | 'warning' | 'danger' | 'info'
  danger?: boolean
  divided?: boolean
}

function getRowActionLayout(row: PurOrderChange): {
  primary: RowActionItem | null
  inlineExtra: RowActionItem | null
  more: RowActionItem[]
} {
  const candidates: RowActionItem[] = []
  if ((row.docStatus === 'draft' || row.docStatus === 'rejected') && hasPerm('pur:order_change:submit')) {
    candidates.push({ key: 'submit', label: '提交审批', type: 'primary' })
  }
  if ((row.docStatus === 'draft' || row.docStatus === 'rejected') && hasPerm('pur:order_change:audit')) {
    candidates.push({ key: 'audit', label: '直审生效', type: 'success' })
  }
  candidates.push({ key: 'trace', label: '追溯', type: 'primary' })
  if (row.docStatus === 'draft' && hasPerm('pur:order_change:remove')) {
    candidates.push({ key: 'delete', label: '删除', type: 'danger', danger: true, divided: true })
  }

  const primaryOrder: RowActionKey[] = ['submit', 'audit', 'trace']
  const primaryIdx = candidates.findIndex((item) => primaryOrder.includes(item.key))
  const primary = primaryIdx >= 0 ? candidates.splice(primaryIdx, 1)[0] : null

  if (candidates.length === 1) {
    return { primary, inlineExtra: candidates[0], more: [] }
  }
  return { primary, inlineExtra: null, more: candidates }
}

const rowActionMap = computed(() => {
  const map = new Map<string, ReturnType<typeof getRowActionLayout>>()
  for (const r of rows.value) {
    map.set(r.id, getRowActionLayout(r))
  }
  return map
})

function rowActionsOf(row: PurOrderChange) {
  return rowActionMap.value.get(row.id) ?? getRowActionLayout(row)
}

const actionColWidth = useRowActionColWidth(rows, rowActionsOf)

function triggerRowAction(row: PurOrderChange, key: RowActionKey) {
  switch (key) {
    case 'submit':
      void handleSubmit(row)
      break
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

function handleMoreCommand(row: PurOrderChange, cmd: string | number | Record<string, unknown>) {
  triggerRowAction(row, cmd as RowActionKey)
}
</script>

<template>
  <ListPageLayout
    v-model:visible-keys="listVisibleKeys"
    v-model:page="page"
    v-model:page-size="pageSize"
    :loading="loading"
    :columns="listColumnDefs"
    :total="total"
    @refresh="refresh"
    @page-change="refresh"
    @reset-columns="resetListColumns"
  >
    <template #search>
      <el-form :inline="true" :model="query" @submit.prevent="search">
        <el-form-item label="单号">
          <el-input v-model="query.orderBillNo" placeholder="变更单号 / 原订单号" clearable style="width: 200px" @keyup.enter="search" />
        </el-form-item>
        <el-form-item label="状态">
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
      <el-button v-perm="'pur:order_change:add'" type="primary" :icon="Plus" @click="openCreate()">发起采购订单变更</el-button>
    </template>

    <el-table v-loading="loading" :data="rows" height="100%" border stripe>
      <el-table-column v-if="isListColVisible('billNo')" prop="billNo" label="变更单号" width="170" fixed="left">
        <template #default="{ row }">
          <el-link type="primary" @click="openDetail(row)">{{ row.billNo }}</el-link>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('orderBillNo')" prop="orderBillNo" label="原采购订单" min-width="160" show-overflow-tooltip>
        <template #default="{ row }">
          <el-link type="info" @click="router.push({ path: '/pur/order', query: { billNo: row.orderBillNo } })">
            {{ row.orderBillNo }}
          </el-link>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('changeSeq')" prop="changeSeq" label="变更次序" width="85" align="center">
        <template #default="{ row }">第 {{ row.changeSeq }} 次</template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('supplierName')" prop="supplierName" label="供应商" min-width="150" show-overflow-tooltip />
      <el-table-column v-if="isListColVisible('qtyChange')" label="数量变化" width="145" align="right">
        <template #default="{ row }">
          <span class="tabular-nums">{{ formatQty(row.oldTotalQty) }} → {{ formatQty(row.newTotalQty) }}</span>
        </template>
      </el-table-column>
      <el-table-column v-if="canViewPurPrice && isListColVisible('amountChange')" label="含税总额变化" width="185" align="right">
        <template #default="{ row }">
          <span class="tabular-nums">¥{{ formatMoney(row.oldAmountWithTax) }} → ¥{{ formatMoney(row.newAmountWithTax) }}</span>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('changeReason')" prop="changeReason" label="变更原因" min-width="160" show-overflow-tooltip />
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
      title="发起采购订单变更"
      mode="create"
      :header-tabs="createHeaderTabs"
      detail-tab-label="变更明细"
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
            <el-form-item label="原采购订单" required>
              <el-select v-model="form.orderId" filterable placeholder="选择已审核未关闭订单" style="width: 100%" @change="onSelectOrder">
                <el-option v-for="o in approvedOrders" :key="o.id" :label="`${o.billNo} (${o.supplierName || ''})`" :value="o.id" />
              </el-select>
            </el-form-item>
            <el-form-item label="变更日期">
              <el-date-picker v-model="form.billDate" type="date" value-format="YYYY-MM-DD" style="width: 100%" />
            </el-form-item>
            <el-form-item label="变更原因" required>
              <el-input v-model="form.changeReason" placeholder="如：客户追加需求 / 价格调整 / 交期变更" />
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
          支持新增 / 修改 / 取消；存在下游入库或关联单据的行不可取消，修改与取消会自动反写上游采购申请单数量
        </span>
        <el-button v-if="form.orderId" size="small" type="primary" plain @click="addNewLine">+ 新增采购行</el-button>
      </template>

      <el-table :data="form.items" border stripe size="small">
        <el-table-column label="变更类型" width="105" align="center">
          <template #default="{ row }">
            <el-tag v-if="row.changeType === 'add'" type="success" size="small">新增</el-tag>
            <el-select v-else v-model="row.changeType" size="small" style="width: 82px" @change="onChangeTypeSelect(row)">
              <el-option label="修改" value="modify" />
              <el-option label="取消" value="cancel" :disabled="hasDownstream(row)" />
            </el-select>
          </template>
        </el-table-column>
        <el-table-column label="物料" min-width="190">
          <template #default="{ row }">
            <span v-if="row.changeType !== 'add'" :class="row.changeType === 'cancel' ? 'line-through text-gray-400' : ''">{{ row.itemLabel }}</span>
            <el-select v-else v-model="row.itemId" filterable placeholder="选择物料" size="small" style="width: 100%" @change="onNewLineItemChange(row)">
              <el-option v-for="it in mdmItems" :key="it.id" :label="`${it.itemCode} ${it.itemName}`" :value="it.id" />
            </el-select>
          </template>
        </el-table-column>
        <el-table-column label="原数量 / 已关联 / 已入库" width="155" align="right">
          <template #default="{ row }">{{ formatQty(row.oldQty) }} / {{ formatQty(row.linkedQty) }} / {{ formatQty(row.executedQty) }}</template>
        </el-table-column>
        <el-table-column label="新数量" width="105">
          <template #default="{ row }">
            <el-input v-model="row.newQty" :disabled="row.changeType === 'cancel'" size="small" />
          </template>
        </el-table-column>
        <el-table-column v-if="canViewPurPrice" label="参考采购价" width="95" align="right">
          <template #default="{ row }">
            <span class="font-mono text-gray-400">
              {{ itemMap.get(row.itemId)?.refPurPrice !== null && itemMap.get(row.itemId)?.refPurPrice !== undefined ? formatPrice(itemMap.get(row.itemId)?.refPurPrice) : '-' }}
            </span>
          </template>
        </el-table-column>
        <el-table-column v-if="canViewPurPrice" :label="selectedOrder?.taxIncluded ? '新含税单价' : '新未税单价'" width="115">
          <template #default="{ row }">
            <el-input v-if="selectedOrder?.taxIncluded" v-model="row.newPriceWithTax" :disabled="row.changeType === 'cancel'" size="small" />
            <el-input v-else v-model="row.newPrice" :disabled="row.changeType === 'cancel'" size="small" />
          </template>
        </el-table-column>
        <el-table-column label="税率%" width="80">
          <template #default="{ row }"><el-input v-model="row.newTaxRate" :disabled="row.changeType === 'cancel'" size="small" /></template>
        </el-table-column>
        <el-table-column label="新预计交期" width="135">
          <template #default="{ row }">
            <el-date-picker v-model="row.newExpectedDate" type="date" value-format="YYYY-MM-DD" :disabled="row.changeType === 'cancel'" size="small" style="width: 100%" />
          </template>
        </el-table-column>
        <el-table-column label="业务状态" width="90" align="center">
          <template #default="{ row }">
            <el-tag v-if="row.changeType === 'cancel'" type="danger" size="small">业务终止</el-tag>
            <el-tag v-else-if="row.changeType === 'add'" type="success" size="small">新增行</el-tag>
            <el-tag v-else type="info" size="small">正常</el-tag>
          </template>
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
      title="采购订单变更单"
      mode="view"
      :loading="detailLoading"
      bill-type="pur_order_change"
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
            v-if="currentDetail.docStatus === 'draft' || currentDetail.docStatus === 'rejected'"
            v-perm="'pur:order_change:submit'"
            size="small"
            type="primary"
            @click="handleSubmit(currentDetail)"
          >
            提交审批
          </el-button>
          <el-button
            v-if="currentDetail.docStatus === 'draft' || currentDetail.docStatus === 'rejected'"
            v-perm="'pur:order_change:audit'"
            size="small"
            type="success"
            @click="handleAudit(currentDetail)"
          >
            直审生效
          </el-button>
          <el-button
            v-if="currentDetail.docStatus === 'draft'"
            v-perm="'pur:order_change:remove'"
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
          <el-descriptions-item label="原采购订单">
            <el-link
              type="primary"
              @click="detailVisible = false; router.push({ path: '/pur/order', query: { billNo: currentDetail.orderBillNo } })"
            >
              {{ currentDetail.orderBillNo }}
            </el-link>
          </el-descriptions-item>
          <el-descriptions-item label="供应商">{{ currentDetail.supplierName || '-' }}</el-descriptions-item>
          <el-descriptions-item label="变更日期">{{ formatDate(currentDetail.billDate) }}</el-descriptions-item>
          <el-descriptions-item label="变更次序">第 {{ currentDetail.changeSeq }} 次</el-descriptions-item>
          <el-descriptions-item label="变更原因" :span="4">{{ currentDetail.changeReason || '-' }}</el-descriptions-item>
        </el-descriptions>
      </template>

      <template #header-tab-remark>
        <div class="text-xs text-gray-600">
          备注：{{ currentDetail?.remark || '无备注' }}
        </div>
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
        <el-table-column label="类型" width="75" align="center">
          <template #default="{ row }">
            <el-tag :type="changeTypeTag(row.changeType)" size="small">{{ changeTypeLabel(row.changeType) }}</el-tag>
          </template>
        </el-table-column>
        <el-table-column label="物料" min-width="180">
          <template #default="{ row }">{{ row.itemCode }} {{ row.itemName }}</template>
        </el-table-column>
        <el-table-column label="数量变化" width="140" align="right">
          <template #default="{ row }">
            <span class="tabular-nums">{{ formatQty(row.oldQty) }} → <b>{{ formatQty(row.newQty) }}</b></span>
          </template>
        </el-table-column>
        <el-table-column v-if="isDetailColVisible('executedQty')" label="已执行量" width="90" align="right">
          <template #default="{ row }">{{ formatQty(row.executedQty) }}</template>
        </el-table-column>
        <el-table-column v-if="canViewPurPrice && isDetailColVisible('priceDiff')" label="未税单价变化" width="150" align="right">
          <template #default="{ row }">{{ formatPrice(row.oldPrice) }} → {{ formatPrice(row.newPrice) }}</template>
        </el-table-column>
        <el-table-column v-if="canViewPurPrice && isDetailColVisible('priceTaxDiff')" label="含税单价变化" width="150" align="right">
          <template #default="{ row }">{{ formatPrice(row.oldPriceWithTax) }} → {{ formatPrice(row.newPriceWithTax) }}</template>
        </el-table-column>
        <el-table-column v-if="isDetailColVisible('dateDiff')" label="交期变化" width="175" align="center">
          <template #default="{ row }">{{ row.oldExpectedDate || '-' }} → {{ row.newExpectedDate || '-' }}</template>
        </el-table-column>
        <el-table-column v-if="isDetailColVisible('bizStatus')" label="业务状态" width="115" align="center">
          <template #default="{ row }">{{ row.oldClosed ? '终止' : '正常' }} → {{ row.newClosed ? '终止' : '正常' }}</template>
        </el-table-column>
        <el-table-column v-if="isDetailColVisible('remark')" prop="remark" label="行备注" min-width="120" />
      </el-table>
    </DocFormDrawer>

    <DocTraceDrawer v-model="traceVisible" bill-type="pur_order_change" :bill-id="traceBillId" />
    </template>
  </ListPageLayout>
</template>
