<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import { ArrowDown, Plus, Refresh, Search } from '@element-plus/icons-vue'
import { hasPerm } from '@/kernel/directives/perm'
import { useTable } from '@/kernel/composables/useTable'
import {
  calcDocPricing,
  DocColumnSelector,
  DocFormDrawer,
  DocTraceDrawer,
  ListPageLayout,
  useColumnConfig,
  useFieldPerm,
  useRowActionColWidth,
  type ColumnDef,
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
  metaOf,
  submitOrderChange,
  todayStr,
  type SalOrder,
  type SalOrderChange,
} from '../../api'

const route = useRoute()
const router = useRouter()
const { canViewSalPrice } = useFieldPerm()

const approvedOrders = ref<SalOrder[]>([])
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
} = useTable<SalOrderChange>(listOrderChanges, {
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

interface ChangeFormLine {
  changeType: 'modify' | 'add'
  orderItemId?: string
  itemId: string
  itemLabel: string
  unitId: string
  oldQty: string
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

const createVisible = ref(false)
const saving = ref(false)
const selectedOrder = ref<SalOrder | null>(null)
const form = reactive({
  orderId: '',
  billDate: todayStr(),
  changeReason: '',
  remark: '',
  items: [] as ChangeFormLine[],
})

const {
  columns: lineColumns,
  presets: linePresets,
  visibleKeys: lineVisibleKeys,
  activePresetKey: lineActivePreset,
  isVisible: isColVisible,
  applyPreset: applyLinePreset,
  resetColumns: resetLineColumns,
} = useColumnConfig(
  'sal_order_change_lines',
  [
    { key: 'item', label: '物料编码/名称', group: '核心字段', locked: true },
    { key: 'changeType', label: '变更类型', group: '核心字段', defaultVisible: true },
    { key: 'oldQty', label: '原数量', group: '数量与交期', defaultVisible: true },
    { key: 'newQty', label: '变更后数量', group: '数量与交期', defaultVisible: true },
    { key: 'executedQty', label: '已执行量', group: '数量与交期', defaultVisible: true },
    { key: 'oldPriceWithTax', label: '原含税单价', group: '价格', defaultVisible: true },
    { key: 'newPriceWithTax', label: '新含税单价', group: '价格', defaultVisible: true },
    { key: 'newExpectedDate', label: '新交期', group: '数量与交期', defaultVisible: true },
    { key: 'remark', label: '行备注', group: '其他信息', defaultVisible: false },
  ],
  [
    { key: 'all', label: '全部', keys: '*' },
    { key: 'compact', label: '精简', keys: ['item', 'changeType', 'oldQty', 'newQty', 'newPriceWithTax'] },
    { key: 'qty', label: '数量交期', keys: ['item', 'changeType', 'oldQty', 'newQty', 'executedQty', 'newExpectedDate'] },
  ],
)

const createPricing = computed(() => {
  try {
    return calcDocPricing({
      taxIncluded: selectedOrder.value?.taxIncluded ?? true,
      exchangeRate: selectedOrder.value?.exchangeRate || '1',
      lines: form.items.map((l) => ({
        qty: l.newQty || '0',
        price: l.newPrice || '0',
        priceWithTax: l.newPriceWithTax || '0',
        taxRate: l.newTaxRate || '0',
        discountRate: '0',
      })),
    })
  } catch {
    return null
  }
})

const createTotals = computed<DocTotalItem[]>(() => {
  const arr: DocTotalItem[] = [
    { label: '变更行数', value: form.items.length },
    { label: '原总数量', value: formatQty(selectedOrder.value?.totalQty) },
  ]
  if (canViewSalPrice.value && createPricing.value) {
    arr.push(
      { label: '变更后含税总额', value: `¥${formatMoney(createPricing.value.amountWithTax)}`, highlight: true },
    )
  }
  return arr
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
  if (prefillOrderId) await onSelectOrder(prefillOrderId)
}

function addNewLine() {
  form.items.push({
    changeType: 'add',
    itemId: '',
    itemLabel: '',
    unitId: '',
    oldQty: '0',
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

function onNewLineItemChange(line: ChangeFormLine) {
  const info = itemMap.value.get(line.itemId)
  if (!info) return
  line.unitId = info.baseUnitId || ''
  line.itemLabel = `${info.itemCode} ${info.itemName}`
  if (info.refSalPrice && Number(line.newPrice) === 0 && Number(line.newPriceWithTax) === 0) {
    line.newPrice = String(info.refSalPrice)
    line.newPriceWithTax = (Number(info.refSalPrice) * (1 + Number(line.newTaxRate || 0) / 100)).toFixed(4)
  }
}

async function handleCreate() {
  if (!form.orderId) {
    ElMessage.warning('请选择需要变更的销售订单')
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
    const created = await createOrderChange({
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
    ElMessage.success(`销售订单变更单已创建：${created.billNo}`)
    createVisible.value = false
    refresh()
  } finally {
    saving.value = false
  }
}

const drawerVisible = ref(false)
const drawerLoading = ref(false)
const drawerMode = ref<'view' | 'create'>('view')
const currentDetail = ref<SalOrderChange | null>(null)

async function openDetail(row: SalOrderChange) {
  drawerMode.value = 'view'
  drawerVisible.value = true
  drawerLoading.value = true
  try {
    currentDetail.value = await getOrderChange(row.id)
  } finally {
    drawerLoading.value = false
  }
}

async function reloadCurrentIfOpen(id: string) {
  if (drawerVisible.value && currentDetail.value?.id === id) {
    currentDetail.value = await getOrderChange(id)
  }
}

async function handleSubmit(row: SalOrderChange) {
  await ElMessageBox.confirm(`确认提交销售订单变更单「${row.billNo}」审批？`, '提交审批')
  const res = await submitOrderChange(row.id)
  ElMessage.success(res.docStatus === 'pending' ? '已提交审批' : '无审批流，已直接审核生效')
  refresh()
  await reloadCurrentIfOpen(row.id)
}

async function handleAudit(row: SalOrderChange) {
  await ElMessageBox.confirm(
    `确认直接审核销售订单变更单「${row.billNo}」？审核后变更将立即生效至原订单「${row.orderBillNo}」，并自动联动重算库存锁库。`,
    '审核确认',
    { type: 'warning' },
  )
  await auditOrderChange(row.id)
  ElMessage.success('变更单已审核生效')
  refresh()
  await reloadCurrentIfOpen(row.id)
}

async function handleDelete(row: SalOrderChange) {
  await ElMessageBox.confirm(`确认删除草稿变更单「${row.billNo}」？`, '删除确认', { type: 'warning' })
  await deleteOrderChange(row.id)
  ElMessage.success('已删除')
  if (drawerVisible.value && currentDetail.value?.id === row.id) drawerVisible.value = false
  refresh()
}

const traceVisible = ref(false)
const traceBillId = ref('')
function openTrace(row: SalOrderChange) {
  traceBillId.value = row.id
  traceVisible.value = true
}

function changeTypeLabel(t?: string): string {
  if (t === 'add') return '新增'
  if (t === 'cancel') return '取消'
  return '变更'
}

const allListColumns: ColumnDef[] = [
  { key: 'billNo', label: '变更单号', locked: true },
  { key: 'orderBillNo', label: '原销售订单' },
  { key: 'changeSeq', label: '变更次序' },
  { key: 'customerName', label: '客户' },
  { key: 'qtyChange', label: '数量变化' },
  { key: 'amountChange', label: '含税总额变化' },
  { key: 'changeReason', label: '变更原因' },
  { key: 'docStatus', label: '审批状态' },
]

const listColumnDefs = computed<ColumnDef[]>(() =>
  allListColumns.filter((c) => {
    if (c.key === 'amountChange' && !canViewSalPrice.value) return false
    return true
  }),
)

const {
  visibleKeys: listVisibleKeys,
  isVisible: isListColVisible,
  resetColumns: resetListColumns,
} = useColumnConfig('sal.order_change.list', allListColumns)

type RowActionKey = 'submit' | 'audit' | 'trace' | 'delete'

interface RowActionItem {
  key: RowActionKey
  label: string
  type?: 'primary' | 'success' | 'warning' | 'danger' | 'info'
  danger?: boolean
  divided?: boolean
}

function getRowActionLayout(row: SalOrderChange): {
  primary: RowActionItem | null
  inlineExtra: RowActionItem | null
  more: RowActionItem[]
} {
  const candidates: RowActionItem[] = []
  if ((row.docStatus === 'draft' || row.docStatus === 'rejected') && hasPerm('sal:order_change:submit')) {
    candidates.push({ key: 'submit', label: '提交审批', type: 'primary' })
  }
  if ((row.docStatus === 'draft' || row.docStatus === 'rejected') && hasPerm('sal:order_change:audit')) {
    candidates.push({ key: 'audit', label: '直审', type: 'success' })
  }
  candidates.push({ key: 'trace', label: '追溯', type: 'primary' })
  if (row.docStatus === 'draft' && hasPerm('sal:order_change:remove')) {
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

function rowActionsOf(row: SalOrderChange) {
  return rowActionMap.value.get(row.id) ?? getRowActionLayout(row)
}

const actionColWidth = useRowActionColWidth(rows, rowActionsOf)

function triggerRowAction(row: SalOrderChange, key: RowActionKey) {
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

function handleMoreCommand(row: SalOrderChange, cmd: string | number | Record<string, unknown>) {
  triggerRowAction(row, cmd as RowActionKey)
}

onMounted(async () => {
  await loadRefs()
  refresh()
  const prefillOrderId = typeof route.query.orderId === 'string' ? route.query.orderId : ''
  if (prefillOrderId) await openCreate(prefillOrderId)
  const prefillBillNo = typeof route.query.billNo === 'string' ? route.query.billNo : ''
  if (prefillBillNo) {
    query.orderBillNo = prefillBillNo
    refresh()
  }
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
    @refresh="refresh"
    @page-change="refresh"
    @reset-columns="resetListColumns"
  >
    <template #search>
      <el-form :inline="true" :model="query" @submit.prevent="search">
        <el-form-item label="单号">
          <el-input v-model="query.orderBillNo" placeholder="变更单号 / 原订单号" clearable style="width: 200px" @keyup.enter="search" />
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
      <el-button v-perm="'sal:order_change:add'" type="primary" :icon="Plus" @click="openCreate()">发起销售订单变更</el-button>
    </template>

    <el-table v-loading="loading" :data="rows" height="100%" border stripe>
      <el-table-column v-if="isListColVisible('billNo')" prop="billNo" label="变更单号" width="170" fixed="left">
        <template #default="{ row }">
          <el-link type="primary" @click="openDetail(row)">{{ row.billNo }}</el-link>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('orderBillNo')" prop="orderBillNo" label="原销售订单" min-width="160" show-overflow-tooltip />
      <el-table-column v-if="isListColVisible('changeSeq')" prop="changeSeq" label="变更次序" width="85" align="center">
        <template #default="{ row }">第 {{ row.changeSeq }} 次</template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('customerName')" prop="customerName" label="客户" min-width="150" show-overflow-tooltip />
      <el-table-column v-if="isListColVisible('qtyChange')" label="数量变化" width="145" align="right">
        <template #default="{ row }">
          <span class="tabular-nums">{{ formatQty(row.oldTotalQty) }} → {{ formatQty(row.newTotalQty) }}</span>
        </template>
      </el-table-column>
      <el-table-column v-if="canViewSalPrice && isListColVisible('amountChange')" label="含税总额变化" width="185" align="right">
        <template #default="{ row }">
          <span class="tabular-nums">¥{{ formatMoney(row.oldAmountWithTax) }} → ¥{{ formatMoney(row.newAmountWithTax) }}</span>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('changeReason')" prop="changeReason" label="变更原因" min-width="160" show-overflow-tooltip />
      <el-table-column v-if="isListColVisible('docStatus')" label="审批状态" width="95" align="center">
        <template #default="{ row }">
          <el-tag :type="metaOf(DOC_STATUS_OPTIONS, row.docStatus).type" size="small">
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
    <!-- 发起变更抽屉 -->
    <DocFormDrawer
      v-model="createVisible"
      title="发起销售订单变更"
      mode="create"
      bill-type="sal_order_change"
      :totals="createTotals"
      size="92%"
    >
      <template #toolbar>
        <el-button size="small" type="primary" :loading="saving" @click="handleCreate">保存变更草稿</el-button>
      </template>

      <template #header>
        <el-form :model="form" label-width="84px" size="small">
          <div class="grid grid-cols-1 gap-x-4 md:grid-cols-4">
            <el-form-item label="原销售订单" required>
              <el-select v-model="form.orderId" filterable placeholder="选择已审核未关闭的销售订单" style="width: 100%" @change="onSelectOrder">
                <el-option v-for="o in approvedOrders" :key="o.id" :label="`${o.billNo} (${o.customerName || ''})`" :value="o.id" />
              </el-select>
            </el-form-item>
            <el-form-item label="变更日期">
              <el-date-picker v-model="form.billDate" type="date" value-format="YYYY-MM-DD" style="width: 100%" />
            </el-form-item>
            <el-form-item label="客户">
              <el-input :model-value="selectedOrder?.customerName || '-'" disabled />
            </el-form-item>
            <el-form-item label="原含税总额">
              <el-input :model-value="`¥${formatMoney(selectedOrder?.totalAmountWithTax)}`" disabled />
            </el-form-item>
            <el-form-item label="变更原因" required class="md:col-span-2">
              <el-input v-model="form.changeReason" placeholder="如：客户追加数量 / 调整交期" />
            </el-form-item>
            <el-form-item label="变更备注" class="md:col-span-2">
              <el-input v-model="form.remark" placeholder="备注说明" />
            </el-form-item>
          </div>
        </el-form>
      </template>

      <template #detail-toolbar>
        <div class="flex items-center gap-2">
          <el-button size="small" type="primary" plain @click="addNewLine">+ 添加新增行</el-button>
          <span class="text-xs text-gray-500">变更单审核后即生效且不支持反审核；恢复变更请新增反向变更单</span>
        </div>
        <DocColumnSelector
          v-model="lineVisibleKeys"
          :columns="lineColumns"
          :presets="linePresets"
          :active-preset="lineActivePreset"
          @apply-preset="applyLinePreset"
          @reset="resetLineColumns"
        />
      </template>

      <el-table :data="form.items" border stripe size="small">
        <el-table-column type="index" label="#" width="45" align="center" />
        <el-table-column label="变更类型" width="100" align="center">
          <template #default="{ row }">
            <el-tag :type="row.changeType === 'add' ? 'success' : 'warning'" size="small">
              {{ changeTypeLabel(row.changeType) }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column label="物料" min-width="200">
          <template #default="{ row }">
            <el-select
              v-if="row.changeType === 'add'"
              v-model="row.itemId"
              filterable
              placeholder="选择新增物料"
              size="small"
              style="width: 100%"
              @change="onNewLineItemChange(row)"
            >
              <el-option v-for="it in mdmItems" :key="it.id" :label="`${it.itemCode} ${it.itemName}`" :value="it.id" />
            </el-select>
            <span v-else>{{ row.itemLabel }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="isColVisible('oldQty')" label="原数量" width="95" align="right">
          <template #default="{ row }">
            <span class="tabular-nums text-gray-500">{{ row.changeType === 'add' ? '-' : formatQty(row.oldQty) }}</span>
          </template>
        </el-table-column>
        <el-table-column label="变更后数量" width="110" align="right">
          <template #default="{ row }">
            <el-input v-model="row.newQty" size="small" />
          </template>
        </el-table-column>
        <el-table-column v-if="isColVisible('executedQty')" label="已执行量" width="90" align="right">
          <template #default="{ row }">
            <span class="tabular-nums">{{ formatQty(row.executedQty) }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="canViewSalPrice && isColVisible('oldPriceWithTax')" label="原含税单价" width="115" align="right">
          <template #default="{ row }">
            <span class="tabular-nums text-gray-500">{{ row.changeType === 'add' ? '-' : formatPrice(row.oldPriceWithTax) }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="canViewSalPrice" label="新未税单价" width="115" align="right">
          <template #default="{ row, $index }">
            <el-input v-if="selectedOrder && !selectedOrder.taxIncluded" v-model="row.newPrice" size="small" />
            <span v-else class="tabular-nums text-gray-600">{{ formatPrice(createPricing?.lines[$index]?.price ?? row.newPrice) }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="canViewSalPrice && isColVisible('newPriceWithTax')" label="新含税单价" width="120" align="right">
          <template #default="{ row, $index }">
            <el-input v-if="!selectedOrder || selectedOrder.taxIncluded" v-model="row.newPriceWithTax" size="small" />
            <span v-else class="tabular-nums text-gray-600">{{ formatPrice(createPricing?.lines[$index]?.priceWithTax ?? row.newPriceWithTax) }}</span>
          </template>
        </el-table-column>
        <el-table-column label="新税率%" width="90" align="right">
          <template #default="{ row }">
            <el-input v-model="row.newTaxRate" size="small" />
          </template>
        </el-table-column>
        <el-table-column v-if="isColVisible('newExpectedDate')" label="新交期" width="135">
          <template #default="{ row }">
            <el-date-picker v-model="row.newExpectedDate" type="date" value-format="YYYY-MM-DD" size="small" style="width: 100%" />
          </template>
        </el-table-column>
        <el-table-column label="行终止" width="80" align="center">
          <template #default="{ row }">
            <el-switch v-model="row.newClosed" size="small" />
          </template>
        </el-table-column>
        <el-table-column v-if="isColVisible('remark')" label="行备注" min-width="120">
          <template #default="{ row }">
            <el-input v-model="row.remark" size="small" />
          </template>
        </el-table-column>
        <el-table-column label="" width="55" align="center" fixed="right">
          <template #default="{ $index }">
            <el-button link type="danger" :disabled="form.items.length <= 1" @click="form.items.splice($index, 1)">删</el-button>
          </template>
        </el-table-column>
      </el-table>
    </DocFormDrawer>

    <!-- 详情抽屉 -->
    <DocFormDrawer
      v-model="drawerVisible"
      title="销售订单变更单"
      :mode="drawerMode"
      :loading="drawerLoading"
      bill-type="sal_order_change"
      :bill-id="currentDetail?.id || ''"
      :bill-no="currentDetail?.billNo || ''"
      :doc-status="currentDetail?.docStatus || ''"
      :audit-doc="currentDetail"
      size="88%"
    >
      <template #toolbar>
        <template v-if="currentDetail">
          <el-button
            v-if="currentDetail.docStatus === 'draft' || currentDetail.docStatus === 'rejected'"
            v-perm="'sal:order_change:submit'"
            size="small"
            type="primary"
            @click="handleSubmit(currentDetail)"
          >
            提交审批
          </el-button>
          <el-button
            v-if="currentDetail.docStatus === 'draft' || currentDetail.docStatus === 'rejected'"
            v-perm="'sal:order_change:audit'"
            size="small"
            type="success"
            @click="handleAudit(currentDetail)"
          >
            直审
          </el-button>
          <el-button v-if="currentDetail.docStatus === 'draft'" v-perm="'sal:order_change:remove'" size="small" type="danger" plain @click="handleDelete(currentDetail)">
            删除
          </el-button>
        </template>
      </template>

      <template #header>
        <el-descriptions v-if="currentDetail" :column="4" border size="small">
          <el-descriptions-item label="变更单号">{{ currentDetail.billNo }}</el-descriptions-item>
          <el-descriptions-item label="原销售订单">
            <el-link type="primary" @click="drawerVisible = false; router.push({ path: '/sal/order', query: { billNo: currentDetail.orderBillNo } })">
              {{ currentDetail.orderBillNo }}
            </el-link>
          </el-descriptions-item>
          <el-descriptions-item label="客户">{{ currentDetail.customerName || '-' }}</el-descriptions-item>
          <el-descriptions-item label="变更次序">第 {{ currentDetail.changeSeq }} 次</el-descriptions-item>
          <el-descriptions-item label="变更日期">{{ formatDate(currentDetail.billDate) }}</el-descriptions-item>
          <el-descriptions-item label="数量变化">{{ formatQty(currentDetail.oldTotalQty) }} → {{ formatQty(currentDetail.newTotalQty) }}</el-descriptions-item>
          <el-descriptions-item v-if="canViewSalPrice" label="含税总额变化">
            ¥{{ formatMoney(currentDetail.oldAmountWithTax) }} → ¥{{ formatMoney(currentDetail.newAmountWithTax) }}
          </el-descriptions-item>
          <el-descriptions-item label="变更原因" :span="2">{{ currentDetail.changeReason || '-' }}</el-descriptions-item>
          <el-descriptions-item label="变更备注" :span="2">{{ currentDetail.remark || '-' }}</el-descriptions-item>
        </el-descriptions>
      </template>

      <template #detail-toolbar>
        <span class="text-xs text-gray-500">变更明细（共 {{ currentDetail?.items?.length || 0 }} 行）</span>
        <DocColumnSelector
          v-model="lineVisibleKeys"
          :columns="lineColumns"
          :presets="linePresets"
          :active-preset="lineActivePreset"
          @apply-preset="applyLinePreset"
          @reset="resetLineColumns"
        />
      </template>

      <el-table :data="currentDetail?.items || []" border stripe size="small">
        <el-table-column prop="lineNo" label="#" width="45" align="center" />
        <el-table-column label="类型" width="80" align="center">
          <template #default="{ row }">
            <el-tag :type="row.changeType === 'add' ? 'success' : 'warning'" size="small">{{ changeTypeLabel(row.changeType) }}</el-tag>
          </template>
        </el-table-column>
        <el-table-column label="物料" min-width="180">
          <template #default="{ row }">{{ row.itemCode }} {{ row.itemName }}</template>
        </el-table-column>
        <el-table-column v-if="isColVisible('oldQty')" label="原数量" width="95" align="right">
          <template #default="{ row }"><span class="tabular-nums text-gray-500">{{ row.changeType === 'add' ? '-' : formatQty(row.oldQty) }}</span></template>
        </el-table-column>
        <el-table-column label="新数量" width="95" align="right">
          <template #default="{ row }"><span class="tabular-nums font-medium">{{ formatQty(row.newQty) }}</span></template>
        </el-table-column>
        <el-table-column v-if="isColVisible('executedQty')" label="已执行量" width="90" align="right">
          <template #default="{ row }">{{ formatQty(row.executedQty) }}</template>
        </el-table-column>
        <el-table-column v-if="canViewSalPrice && isColVisible('oldPriceWithTax')" label="原含税单价" width="115" align="right">
          <template #default="{ row }">{{ row.changeType === 'add' ? '-' : formatPrice(row.oldPriceWithTax) }}</template>
        </el-table-column>
        <el-table-column v-if="canViewSalPrice && isColVisible('newPriceWithTax')" label="新含税单价" width="115" align="right">
          <template #default="{ row }">{{ formatPrice(row.newPriceWithTax) }}</template>
        </el-table-column>
        <el-table-column label="税率变化" width="105" align="right">
          <template #default="{ row }">{{ row.oldTaxRate }}% → {{ row.newTaxRate }}%</template>
        </el-table-column>
        <el-table-column v-if="isColVisible('newExpectedDate')" label="交期变化" width="175" align="center">
          <template #default="{ row }">{{ row.oldExpectedDate || '-' }} → {{ row.newExpectedDate || '-' }}</template>
        </el-table-column>
        <el-table-column label="终止变化" width="110" align="center">
          <template #default="{ row }">{{ row.oldClosed ? '终止' : '正常' }} → {{ row.newClosed ? '终止' : '正常' }}</template>
        </el-table-column>
        <el-table-column v-if="isColVisible('remark')" prop="remark" label="行备注" min-width="110" />
      </el-table>
    </DocFormDrawer>

    <DocTraceDrawer v-model="traceVisible" bill-type="sal_order_change" :bill-id="traceBillId" />
    </template>
  </ListPageLayout>
</template>
