<script setup lang="ts">
import { computed, onActivated, onMounted, reactive, ref } from 'vue'
import { useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { ElMessage, ElMessageBox } from 'element-plus'
import { ArrowDown, Download, Plus, Refresh, Search, Upload } from '@element-plus/icons-vue'
import { hasPerm } from '@/kernel/directives/perm'
import { useTable } from '@/kernel/composables/useTable'
import {
  DocTraceDrawer,
  ImpExpDialog,
  ListPageLayout,
  RemoteSelect,
  sortNumeric,
  SplitMergeWorkbench,
  TableRowActions,
  UNIFIED_STATUS_OPTIONS,
  unifiedStatusMeta,
  useColumnConfig,
  useFieldPerm,
  type ColumnDef,
  type TableRowActionItem,
  type WorkbenchSourceLine,
  type WorkbenchTargetPayload,
} from '@/erp-kit'
import { useBillNoQuery } from '../../../composables/useBillNoQuery'
import { exportProvider } from '@/modules/platform/api'
import {
  batchPushOrdersToOutbounds,
  closeOrder,
  deleteOrder,
  formatDate,
  formatMoney,
  formatQty,
  getOrder,
  listOrders,
  listSalOrgOptions,
  pageSalCustomerOptions,
  pushOrderToOutbound,
  reopenOrder,
  submitOrder,
  todayStr,
  unauditOrder,
  type SalCustomerOption,
  type SalOrder,
  type SalOrgDept,
  type SalOrgUser,
  type SalWarehouseOption,
} from '@/modules/erp/sal/api'

const { t } = useI18n()
const router = useRouter()
const { canViewSalPrice, canViewMargin } = useFieldPerm()

const warehouses = ref<SalWarehouseOption[]>([])
const orgUsers = ref<SalOrgUser[]>([])
const orgDepts = ref<SalOrgDept[]>([])
const deptsLoaded = ref(false)
const deptsLoading = ref(false)
const usersLoaded = ref(false)
const usersLoading = ref(false)

// 销售订单默认发货仓优先选成品仓，避免误取“原料仓”
function pickSalesWarehouse(list: SalWarehouseOption[] | null | undefined): SalWarehouseOption | undefined {
  const whs = list || []
  const active = whs.filter((w) => !w.status || w.status === 'active')
  const pool = active.length ? active : whs
  const normal = pool.filter((w) => (w.whType || 'normal') === 'normal')
  const base = normal.length ? normal : pool
  const isRaw = (w: SalWarehouseOption) => /原料|raw/i.test(`${w.whName || ''}${w.whCode || ''}`)
  return (
    base.find((w) => /成品|finished/i.test(`${w.whName || ''}${w.whCode || ''}`)) ||
    base.find((w) => !isRaw(w)) ||
    base[0]
  )
}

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
} = useTable<SalOrder>(listOrders, {
  billNo: '',
  customerId: '',
  ownerId: '',
  deptId: '',
  status: '',
})

async function ensureWarehouses(): Promise<SalWarehouseOption[]> {
  if (warehouses.value.length > 0) return warehouses.value
  const res = await listSalOrgOptions(['warehouses']).catch(() => ({ warehouses: [] as SalWarehouseOption[] }))
  warehouses.value = res?.warehouses || []
  return warehouses.value
}

async function ensureDeptsLoaded(visible: boolean) {
  if (!visible || deptsLoaded.value || deptsLoading.value) return
  deptsLoading.value = true
  try {
    const res = await listSalOrgOptions(['depts']).catch(() => ({ depts: [] as SalOrgDept[] }))
    orgDepts.value = res?.depts || []
    deptsLoaded.value = true
  } finally {
    deptsLoading.value = false
  }
}

async function ensureUsersLoaded(visible: boolean) {
  if (!visible || usersLoaded.value || usersLoading.value) return
  usersLoading.value = true
  try {
    const res = await listSalOrgOptions(['users']).catch(() => ({ users: [] as SalOrgUser[] }))
    orgUsers.value = res?.users || []
    usersLoaded.value = true
  } finally {
    usersLoading.value = false
  }
}

function fetchCustomerPage(params: { keyword: string; page: number; pageSize: number }) {
  return pageSalCustomerOptions(params)
}

useBillNoQuery(query, search)

let firstActivation = true
onMounted(() => {
  refresh()
})

// 从专属编辑页保存返回或切回列表页签时刷新列表
onActivated(() => {
  if (firstActivation) {
    firstActivation = false
    return
  }
  refresh()
})

function canContinueOrder(order?: SalOrder | null): boolean {
  return Boolean(order && (order.status === 'approved' || order.status === 'in_progress'))
}

function canPushOutbound(order?: SalOrder | null): boolean {
  return Boolean(
    order && (order.status === 'approved' || order.status === 'in_progress') && Number(order.remainQty || 0) > 0,
  )
}

type RowActionKey =
  | 'edit'
  | 'submit'
  | 'audit'
  | 'push'
  | 'change'
  | 'unaudit'
  | 'close'
  | 'reopen'
  | 'trace'
  | 'delete'

interface RowActionItem {
  key: RowActionKey
  label: string
  type?: 'primary' | 'success' | 'warning' | 'danger' | 'info'
  danger?: boolean
  divided?: boolean
}

function getRowActionLayout(row: SalOrder): {
  primary: RowActionItem | null
  inlineExtra: RowActionItem | null
  more: RowActionItem[]
} {
  const candidates: RowActionItem[] = []
  const editable = row.status === 'draft' || row.status === 'rejected'
  if (row.status === 'draft' && hasPerm('sal:order:edit')) {
    candidates.push({ key: 'edit', label: t('sal.common.edit'), type: 'primary' })
  }
  if (editable && hasPerm('sal:order:submit')) {
    candidates.push({ key: 'submit', label: t('sal.common.submitApproval'), type: 'primary' })
  }
  if (canPushOutbound(row) && hasPerm('sal:order:push')) {
    candidates.push({ key: 'push', label: t('sal.order.actionPushOutbound'), type: 'primary' })
  }
  if (canContinueOrder(row) && hasPerm('sal:order_change:add')) {
    candidates.push({ key: 'change', label: t('sal.order.actionStartChange'), type: 'warning' })
  }
  if (row.status === 'approved' && hasPerm('sal:order:unaudit')) {
    candidates.push({ key: 'unaudit', label: t('sal.common.unaudit'), type: 'warning' })
  }
  if (canContinueOrder(row) && hasPerm('sal:order:close')) {
    candidates.push({ key: 'close', label: t('sal.common.close'), type: 'info' })
  }
  if (row.status === 'closed' && hasPerm('sal:order:reopen')) {
    candidates.push({ key: 'reopen', label: t('sal.common.reopen'), type: 'primary' })
  }
  candidates.push({ key: 'trace', label: t('sal.common.trace'), type: 'primary' })
  if (row.status === 'draft' && hasPerm('sal:order:remove')) {
    candidates.push({ key: 'delete', label: t('sal.common.delete'), type: 'danger', danger: true, divided: true })
  }

  // 主操作按流转优先级择一外露，其余次要操作超过 1 项时收进「更多」下拉
  const primaryOrder: RowActionKey[] = ['edit', 'submit', 'push', 'reopen']
  const primaryIdx = candidates.findIndex((item) => primaryOrder.includes(item.key))
  const primary = primaryIdx >= 0 ? candidates.splice(primaryIdx, 1)[0] : null

  if (candidates.length === 1) {
    return { primary, inlineExtra: candidates[0], more: [] }
  }
  return { primary, inlineExtra: null, more: candidates }
}

function openCreate() {
  router.push('/sal/order/edit')
}

function goEdit(row: SalOrder) {
  router.push({ path: '/sal/order/edit', query: { id: row.id } })
}

function triggerRowAction(row: SalOrder, key: RowActionKey) {
  switch (key) {
    case 'edit':
      goEdit(row)
      break
    case 'submit':
      void handleSubmit(row)
      break
    case 'push':
      void openPushOutbound(row)
      break
    case 'change':
      goOrderChange(row)
      break
    case 'unaudit':
      void handleUnaudit(row)
      break
    case 'close':
      void handleClose(row)
      break
    case 'reopen':
      void handleReopen(row)
      break
    case 'trace':
      openTrace(row)
      break
    case 'delete':
      void handleDelete(row)
      break
  }
}

function handleMoreCommand(row: SalOrder, cmd: string | number | Record<string, unknown>) {
  triggerRowAction(row, cmd as RowActionKey)
}

function openDetail(row: SalOrder) {
  router.push({ path: '/sal/order/edit', query: { id: row.id, mode: 'view' } })
}

async function handleSubmit(row: SalOrder) {
  await ElMessageBox.confirm(
    t('sal.order.submitConfirm', { billNo: row.billNo }),
    t('sal.common.confirmSubmitTitle'),
  )
  const res = await submitOrder(row.id)
  ElMessage.success(res.docStatus === 'pending' ? t('sal.common.submittedWaitMsg') : t('sal.common.approvedDirectMsg'))
  refresh()
}

async function handleUnaudit(row: SalOrder) {
  await ElMessageBox.confirm(t('sal.order.unauditConfirm', { billNo: row.billNo }), t('sal.common.confirmUnauditTitle'))
  await unauditOrder(row.id)
  ElMessage.success(t('sal.common.unauditedMsg'))
  refresh()
}

async function handleClose(row: SalOrder) {
  const { value } = await ElMessageBox.prompt(t('sal.order.closePromptMsg'), t('sal.order.closePromptTitle', { billNo: row.billNo }), {
    inputPlaceholder: t('sal.order.closePromptPlaceholder'),
  })
  await closeOrder(row.id, value || '')
  ElMessage.success(t('sal.order.closedMsg'))
  refresh()
}

async function handleReopen(row: SalOrder) {
  await reopenOrder(row.id)
  ElMessage.success(t('sal.order.reopenedMsg'))
  refresh()
}

async function handleDelete(row: SalOrder) {
  await ElMessageBox.confirm(t('sal.order.deleteConfirm', { billNo: row.billNo }), t('sal.common.confirmDeleteTitle'), { type: 'warning' })
  await deleteOrder(row.id)
  ElMessage.success(t('sal.common.deletedMsg'))
  refresh()
}

// ==================== 下推销售出库单 ====================

const pushDialogVisible = ref(false)
const pushOrderRow = ref<SalOrder | null>(null)
const pushForm = reactive({ warehouseId: '', billDate: todayStr(), remark: '' })
const pushing = ref(false)

async function openPushOutbound(row: SalOrder) {
  const whs = await ensureWarehouses()
  pushOrderRow.value = row
  pushForm.warehouseId = row.warehouseId || pickSalesWarehouse(whs)?.id || ''
  pushForm.billDate = todayStr()
  pushForm.remark = t('sal.order.pushRemarkTemplate', { billNo: row.billNo })
  pushDialogVisible.value = true
}

async function confirmPushOutbound() {
  if (!pushOrderRow.value) return
  if (!pushForm.warehouseId) {
    ElMessage.warning(t('sal.order.selectShippingWhWarning'))
    return
  }
  pushing.value = true
  try {
    const ob = await pushOrderToOutbound(pushOrderRow.value.id, pushForm.warehouseId)
    ElMessage.success(t('sal.order.pushSuccessDraft', { billNo: ob.billNo }))
    pushDialogVisible.value = false
    refresh()
    router.push({ path: '/sal/outbound/edit', query: { id: ob.id } })
  } finally {
    pushing.value = false
  }
}

// ==================== 追溯与导入导出 ====================

const traceVisible = ref(false)
const traceBillId = ref('')
function openTrace(row: SalOrder) {
  traceBillId.value = row.id
  traceVisible.value = true
}

function goOrderChange(row: SalOrder) {
  router.push({ path: '/sal/order-change/edit', query: { orderId: row.id } })
}

const selectedOrders = ref<SalOrder[]>([])
const salTableRef = ref<any>(null)
const wbVisible = ref(false)
const wbSourceLines = ref<WorkbenchSourceLine[]>([])
const wbSubmitting = ref(false)
const batchResultVisible = ref(false)
const batchResultBills = ref<Array<{ id: string; billNo: string; lineCount: number; totalQty: string | number }>>([])

const wbWarehouseOptions = computed(() =>
  warehouses.value.map((w) => ({ id: w.id, label: w.whName })),
)

function isSalRowSelectable(row: SalOrder): boolean {
  return canPushOutbound(row)
}

function onSalSelectionChange(list: SalOrder[]) {
  selectedOrders.value = list
}

function clearSalSelection() {
  salTableRef.value?.clearSelection?.()
  selectedOrders.value = []
}

async function openSalWorkbench(sourceOrders: SalOrder[]) {
  if (!sourceOrders.length) return
  const [whs, details] = await Promise.all([
    ensureWarehouses(),
    Promise.all(sourceOrders.map((o) => getOrder(o.id))),
  ])
  const whMap = new Map(whs.map((w) => [w.id, w.whName]))
  const lines: WorkbenchSourceLine[] = []
  for (const d of details) {
    for (const it of d.items || []) {
      const rem = Number(it.qty || 0) - Number(it.linkedQty || 0)
      if (!it.id || it.closed || rem <= 1e-9) continue
      const whId = it.warehouseId || d.warehouseId || pickSalesWarehouse(whs)?.id || undefined
      lines.push({
        srcId: d.id,
        srcBillNo: d.billNo,
        srcLineId: it.id,
        lineNo: it.lineNo ?? 0,
        itemId: it.itemId,
        itemCode: it.itemCode,
        itemName: it.itemName || it.itemCode || it.itemId,
        unitId: it.unitId || '',
        unitName: it.unitName,
        partnerId: d.customerId,
        partnerName: d.customerName,
        warehouseId: whId,
        warehouseName: whId ? whMap.get(whId) : undefined,
        remainQty: Number(rem.toFixed(6)),
        price: Number(it.price || 0),
        priceWithTax: Number(it.priceWithTax || 0),
        taxRate: Number(it.taxRate || 0),
        remark: it.remark || '',
      })
    }
  }
  if (lines.length === 0) {
    ElMessage.warning(t('erpKit.workbench.noPushableLines'))
    return
  }
  wbSourceLines.value = lines
  wbVisible.value = true
}

async function handleSalWorkbenchSubmit(targets: WorkbenchTargetPayload[]) {
  wbSubmitting.value = true
  try {
    const res = await batchPushOrdersToOutbounds({
      targets: targets.map((t) => ({
        warehouseId: t.warehouseId || undefined,
        remark: t.remark || undefined,
        items: t.items.map((it) => ({
          itemId: it.itemId,
          unitId: it.unitId,
          qty: String(it.qty),
          price: String(it.price),
          priceWithTax: String(it.priceWithTax),
          taxRate: String(it.taxRate),
          warehouseId: it.warehouseId || undefined,
          batchNo: it.batchNo || undefined,
          remark: it.remark || undefined,
          sources: it.sources.map((s) => ({
            srcId: s.srcId,
            srcLineId: s.srcLineId,
            qty: String(s.qty),
          })),
        })),
      })),
    })
    wbVisible.value = false
    clearSalSelection()
    await refresh()
    if (res.bills.length === 1) {
      ElMessage.success(t('erpKit.workbench.draftCreated', { billNo: res.bills[0].billNo }))
      router.push({ path: '/sal/outbound/edit', query: { id: res.bills[0].id } })
    } else if (res.bills.length > 1) {
      batchResultBills.value = res.bills
      batchResultVisible.value = true
    }
  } finally {
    wbSubmitting.value = false
  }
}

function getCompactSalRowActions(row: SalOrder): {
  primary: TableRowActionItem | null
  primaryMenu: TableRowActionItem[]
  more: TableRowActionItem[]
} {
  const editable = row.status === 'draft' || row.status === 'rejected'
  if (editable) {
    const more: TableRowActionItem[] = []
    if (hasPerm('sal:order:submit')) more.push({ key: 'submit', label: t('sal.common.submitApproval') })
    if (hasPerm('sal:order:remove')) more.push({ key: 'delete', label: t('sal.common.delete'), danger: true, divided: more.length > 0 })
    return {
      primary: hasPerm('sal:order:edit') ? { key: 'edit', label: t('sal.common.edit') } : { key: 'trace', label: t('sal.common.trace') },
      primaryMenu: [],
      more,
    }
  }
  if (row.status === 'closed') {
    const canReopen = hasPerm('sal:order:reopen')
    return {
      primary: canReopen ? { key: 'reopen', label: t('sal.common.reopen') } : { key: 'trace', label: t('sal.common.trace') },
      primaryMenu: [],
      more: canReopen ? [{ key: 'trace', label: t('sal.common.trace') }] : [],
    }
  }
  if (canPushOutbound(row) && hasPerm('sal:order:push')) {
    const more: TableRowActionItem[] = [{ key: 'trace', label: t('sal.common.trace') }]
    if (canContinueOrder(row) && hasPerm('sal:order:close')) more.push({ key: 'close', label: t('sal.common.close') })
    return {
      primary: { key: 'push', label: t('erpKit.actions.push') },
      primaryMenu: [
        { key: 'push', label: t('sal.order.actionPushOutbound') },
        { key: 'workbenchOutbound', label: t('sal.workbench.actSplitOutbound'), divided: true },
      ],
      more,
    }
  }
  if (canContinueOrder(row) && hasPerm('sal:order:close')) {
    return {
      primary: { key: 'trace', label: t('sal.common.trace') },
      primaryMenu: [],
      more: [{ key: 'close', label: t('sal.common.close') }],
    }
  }
  return {
    primary: { key: 'trace', label: t('sal.common.trace') },
    primaryMenu: [],
    more: [],
  }
}

function handleCompactSalRowAction(row: SalOrder, key: string) {
  if (key === 'workbenchOutbound') {
    void openSalWorkbench([row])
    return
  }
  triggerRowAction(row, key as RowActionKey)
}

const importVisible = ref(false)
async function handleExport() {
  await exportProvider('sal.order', {})
  ElMessage.success(t('sal.common.exportDoneMsg'))
}

const allOrderListColumns: ColumnDef[] = [
  { key: 'billNo', get label() { return t('sal.order.colBillNo') }, locked: true },
  { key: 'billDate', get label() { return t('sal.order.colBillDate') } },
  { key: 'customerName', get label() { return t('sal.common.customer') } },
  { key: 'deptName', get label() { return t('sal.common.salesDept') } },
  { key: 'warehouseName', get label() { return t('sal.order.colWarehouse') } },
  { key: 'currencyCode', get label() { return t('sal.common.currency') } },
  { key: 'totalQty', get label() { return t('sal.common.totalQty') } },
  { key: 'totalAmountWithTax', get label() { return t('sal.common.totalAmountWithTax') } },
  { key: 'profit', get label() { return t('sal.order.colProfit') } },
  { key: 'risk', get label() { return t('sal.order.colRisk') } },
  { key: 'status', get label() { return t('sal.common.status') } },
  { key: 'changed', get label() { return t('sal.order.colChanged') } },
]

const listColumnDefs = computed<ColumnDef[]>(() =>
  allOrderListColumns.filter((c) => {
    if (c.key === 'totalAmountWithTax' && !canViewSalPrice.value) return false
    if (c.key === 'profit' && !canViewMargin.value) return false
    return true
  }),
)

const {
  visibleKeys: listVisibleKeys,
  isVisible: isListColVisible,
  resetColumns: resetListColumns,
} = useColumnConfig('sal.order.list', allOrderListColumns)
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
        <el-form-item :label="t('sal.order.colBillNo')">
          <el-input v-model="query.billNo" placeholder="SO..." clearable style="width: 170px" @keyup.enter="search" />
        </el-form-item>
        <el-form-item :label="t('sal.common.customer')">
          <div style="width: 180px">
            <RemoteSelect
              v-model="query.customerId"
              :fetcher="fetchCustomerPage"
              :page-size="10"
              :label-formatter="(c: SalCustomerOption) => c.customerName"
              :placeholder="t('sal.common.allCustomers')"
              clearable
            />
          </div>
        </el-form-item>
        <el-form-item :label="t('sal.common.salesDept')">
          <el-select
            v-model="query.deptId"
            :placeholder="t('sal.common.allDepts')"
            clearable
            filterable
            :loading="deptsLoading"
            style="width: 145px"
            @visible-change="ensureDeptsLoaded"
          >
            <el-option v-for="d in orgDepts" :key="d.id" :label="d.name" :value="d.id" />
          </el-select>
        </el-form-item>
        <el-form-item :label="t('sal.common.salesOwner')">
          <el-select
            v-model="query.ownerId"
            :placeholder="t('sal.common.allOwners')"
            clearable
            filterable
            :loading="usersLoading"
            style="width: 145px"
            @visible-change="ensureUsersLoaded"
          >
            <el-option v-for="u in orgUsers" :key="u.id" :label="u.nickname || u.username" :value="u.id" />
          </el-select>
        </el-form-item>
        <el-form-item :label="t('sal.common.status')">
          <el-select v-model="query.status" :placeholder="t('sal.common.all')" clearable style="width: 130px">
            <el-option v-for="o in UNIFIED_STATUS_OPTIONS" :key="o.value" :label="o.label" :value="o.value" />
          </el-select>
        </el-form-item>
        <el-form-item>
          <el-button type="primary" :icon="Search" @click="search">{{ t('sal.common.search') }}</el-button>
          <el-button :icon="Refresh" @click="reset">{{ t('sal.common.reset') }}</el-button>
        </el-form-item>
      </el-form>
    </template>

    <template #toolbar>
      <template v-if="selectedOrders.length > 0">
        <span class="mr-2 text-xs font-medium text-slate-600">{{ t('erpKit.actions.selectedCount', { count: selectedOrders.length }) }}</span>
        <el-button v-perm="'sal:order:push'" type="primary" @click="openSalWorkbench(selectedOrders)">
          {{ t('sal.workbench.actWorkbenchOutbound') }}
        </el-button>
        <el-button @click="clearSalSelection">{{ t('erpKit.actions.clearSelection') }}</el-button>
      </template>
      <template v-else>
        <el-button v-perm="'sal:order:add'" type="primary" :icon="Plus" @click="openCreate">{{ t('sal.order.createBtn') }}</el-button>
        <el-button v-perm="'sal:order:import'" :icon="Upload" @click="importVisible = true">{{ t('sal.common.import') }}</el-button>
        <el-button v-perm="'sal:order:export'" :icon="Download" @click="handleExport">{{ t('sal.common.export') }}</el-button>
      </template>
    </template>

    <el-table ref="salTableRef" v-loading="loading" :data="rows" height="100%" border stripe @selection-change="onSalSelectionChange">
      <el-table-column v-if="hasPerm('sal:order:push')" type="selection" width="44" fixed="left" :selectable="isSalRowSelectable" />
      <el-table-column v-if="isListColVisible('billNo')" prop="billNo" :label="t('sal.order.colBillNo')" width="170" fixed="left" sortable>
        <template #default="{ row }">
          <el-link type="primary" @click="openDetail(row)">{{ row.billNo }}</el-link>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('billDate')" prop="billDate" :label="t('sal.order.colBillDate')" width="110" sortable>
        <template #default="{ row }">{{ formatDate(row.billDate) }}</template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('customerName')" prop="customerName" :label="t('sal.common.customer')" min-width="160" show-overflow-tooltip sortable />
      <el-table-column v-if="isListColVisible('deptName')" prop="deptName" :label="t('sal.common.salesDept')" min-width="120" show-overflow-tooltip sortable>
        <template #default="{ row }">{{ row.deptName || '-' }}</template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('warehouseName')" prop="warehouseName" :label="t('sal.order.colWarehouse')" min-width="120" show-overflow-tooltip sortable>
        <template #default="{ row }">{{ row.warehouseName || '-' }}</template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('currencyCode')" prop="currencyCode" :label="t('sal.common.currency')" width="70" align="center" sortable />
      <el-table-column v-if="isListColVisible('totalQty')" prop="totalQty" :label="t('sal.common.totalQty')" width="95" align="right" sortable :sort-method="sortNumeric('totalQty')">
        <template #default="{ row }">{{ formatQty(row.totalQty) }}</template>
      </el-table-column>
      <el-table-column v-if="canViewSalPrice && isListColVisible('totalAmountWithTax')" prop="totalAmountWithTax" :label="t('sal.common.totalAmountWithTax')" width="135" align="right" sortable :sort-method="sortNumeric('totalAmountWithTax')">
        <template #default="{ row }">
          <span class="font-medium tabular-nums">¥{{ formatMoney(row.totalAmountWithTax) }}</span>
        </template>
      </el-table-column>
      <el-table-column v-if="canViewMargin && isListColVisible('profit')" prop="estProfit" :label="t('sal.order.colProfit')" width="185" align="right" sortable :sort-method="sortNumeric('estProfit')">
        <template #default="{ row }">
          <div class="tabular-nums">{{ t('sal.order.profitEstShort') }}: ¥{{ formatMoney(row.estProfit) }} ({{ Number(row.estMarginRate || 0).toFixed(1) }}%)</div>
          <div class="text-xs tabular-nums text-emerald-700">{{ t('sal.order.profitActualShort') }}: ¥{{ formatMoney(row.actualNetProfit) }}</div>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('risk')" prop="belowFloorPrice" :label="t('sal.order.colRisk')" width="150" sortable>
        <template #default="{ row }">
          <el-tag v-if="row.belowFloorPrice" type="danger" size="small" class="mr-1">{{ t('sal.order.riskBelowFloor') }}</el-tag>
          <el-tag v-if="row.lowMargin" type="warning" size="small" class="mr-1">{{ t('sal.order.riskLowMargin') }}</el-tag>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('status')" prop="status" :label="t('sal.common.status')" width="105" align="center" sortable>
        <template #default="{ row }">
          <el-tag :type="unifiedStatusMeta(row.status, row.statusLabel, row.statusTag).tagType" size="small">
            {{ unifiedStatusMeta(row.status, row.statusLabel, row.statusTag).label }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('changed')" prop="changed" :label="t('sal.order.colChanged')" width="95" align="center" sortable>
        <template #default="{ row }">
          <el-tooltip v-if="row.changed" :content="t('sal.order.lastChangeTooltip', { billNo: row.lastChangeBillNo || '-' })" placement="top">
            <el-tag type="warning" size="small">{{ t('sal.order.changedTag') }}</el-tag>
          </el-tooltip>
          <span v-else class="text-gray-400">-</span>
        </template>
      </el-table-column>
      <el-table-column :label="t('sal.common.action')" width="135" fixed="right" align="center">
        <template #default="{ row }">
          <TableRowActions
            biz-type="sal.order"
            :biz-id="row.id"
            :primary="getCompactSalRowActions(row).primary"
            :primary-menu="getCompactSalRowActions(row).primaryMenu"
            :more="getCompactSalRowActions(row).more"
            :more-label="t('sal.common.more')"
            @action="(k) => handleCompactSalRowAction(row, k)"
            @detail="openDetail(row)"
          />
        </template>
      </el-table-column>
    </el-table>

    <template #extra>
      <el-dialog v-model="pushDialogVisible" :title="t('sal.order.pushDialogTitle')" width="460px">
        <el-form label-width="90px">
          <el-form-item :label="t('sal.order.sourceOrderLabel')">
            <el-input :model-value="pushOrderRow?.billNo" disabled />
          </el-form-item>
          <el-form-item :label="t('sal.order.shippingWarehouse')" required>
            <el-select v-model="pushForm.warehouseId" filterable style="width: 100%">
              <el-option v-for="w in warehouses" :key="w.id" :label="w.whName" :value="w.id" />
            </el-select>
          </el-form-item>
          <el-form-item :label="t('sal.common.remark')">
            <el-input v-model="pushForm.remark" disabled />
          </el-form-item>
        </el-form>
        <template #footer>
          <el-button @click="pushDialogVisible = false">{{ t('sal.common.cancel') }}</el-button>
          <el-button type="primary" :loading="pushing" @click="confirmPushOutbound">{{ t('sal.order.pushConfirmBtn') }}</el-button>
        </template>
      </el-dialog>

      <SplitMergeWorkbench
        v-model="wbVisible"
        :title="t('sal.workbench.titleOrderToOutbound')"
        :target-label="t('sal.workbench.targetOutbound')"
        :partner-label="t('sal.workbench.customerLabel')"
        :require-partner="true"
        :editable-partner="false"
        :require-warehouse="true"
        :warehouse-options="wbWarehouseOptions"
        :source-lines="wbSourceLines"
        :submitting="wbSubmitting"
        @submit="handleSalWorkbenchSubmit"
      />

      <el-dialog v-model="batchResultVisible" :title="t('erpKit.workbench.batchResultTitle')" width="520px">
        <el-table :data="batchResultBills" border size="small">
          <el-table-column prop="billNo" :label="t('erpKit.workbench.colBillNo')" min-width="150" />
          <el-table-column prop="lineCount" :label="t('erpKit.workbench.colLineCount')" width="70" align="center" />
          <el-table-column prop="totalQty" :label="t('erpKit.workbench.colTotalQty')" width="90" align="right" />
          <el-table-column :label="t('erpKit.workbench.colActions')" width="90" align="center">
            <template #default="{ row }">
              <el-button
                link
                type="primary"
                size="small"
                @click="
                  batchResultVisible = false;
                  router.push({ path: '/sal/outbound/edit', query: { id: row.id } })
                "
              >
                {{ t('erpKit.workbench.goEdit') }}
              </el-button>
            </template>
          </el-table-column>
        </el-table>
        <template #footer>
          <el-button type="primary" @click="batchResultVisible = false">{{ t('erpKit.workbench.close') }}</el-button>
        </template>
      </el-dialog>

      <DocTraceDrawer v-model="traceVisible" bill-type="sal_order" :bill-id="traceBillId" />
      <ImpExpDialog v-model="importVisible" provider-key="sal.order" :title="t('sal.order.importTitle')" @imported="refresh" />
    </template>
  </ListPageLayout>
</template>
