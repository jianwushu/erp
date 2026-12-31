<script setup lang="ts">
import { computed, onActivated, onMounted, reactive, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { ElMessage, ElMessageBox } from 'element-plus'
import { ArrowDown, Download, Plus, Refresh, Search, Upload } from '@element-plus/icons-vue'
import { hasPerm } from '@/kernel/directives/perm'
import { useTable } from '@/kernel/composables/useTable'
import {
  buildUnifiedStatusOptions,
  DocTraceDrawer,
  ImpExpDialog,
  ListPageLayout,
  RemoteSelect,
  sortNumeric,
  SplitMergeWorkbench,
  TableRowActions,
  unifiedStatusMeta,
  useColumnConfig,
  useFieldPerm,
  type ColumnDef,
  type TableRowActionItem,
  type WorkbenchSourceLine,
  type WorkbenchTargetPayload,
} from '@/erp-kit'
import { useBillNoQuery } from '../../../composables/useBillNoQuery'
import { pickDefaultWarehouse } from '@/modules/erp/mdm/api'
import { exportProvider } from '@/modules/platform/api'
import {
  batchPushOrdersToReceipts,
  batchPushOrdersToReceives,
  closeOrder,
  deleteOrder,
  formatDate,
  formatMoney,
  formatQty,
  getOrder,
  listOrders,
  listPurOrgOptions,
  pagePurSuppliers,
  pushOrderToReceive,
  pushOrderToReceipt,
  reopenOrder,
  submitOrder,
  todayStr,
  unauditOrder,
  type PurOrder,
  type PurOrgDept,
  type PurSupplierOption,
  type PurWarehouseOption,
} from '@/modules/erp/pur/api'

const router = useRouter()
const { t } = useI18n()
const { canViewPurPrice } = useFieldPerm()

const warehouses = ref<PurWarehouseOption[]>([])
const orgDepts = ref<PurOrgDept[]>([])
const deptsLoaded = ref(false)
const deptsLoading = ref(false)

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
} = useTable<PurOrder>(listOrders, {
  billNo: '',
  supplierId: '',
  requesterDeptId: '',
  requesterKeyword: '',
  status: '',
})

async function ensureWarehouses(): Promise<PurWarehouseOption[]> {
  if (warehouses.value.length > 0) return warehouses.value
  const orgRes = await listPurOrgOptions(['warehouses']).catch(() => ({ warehouses: [] as PurWarehouseOption[] }))
  warehouses.value = orgRes?.warehouses || []
  return warehouses.value
}

async function ensureDeptsLoaded(visible: boolean) {
  if (!visible || deptsLoaded.value || deptsLoading.value) return
  deptsLoading.value = true
  try {
    const orgRes = await listPurOrgOptions(['depts']).catch(() => ({ depts: [] as PurOrgDept[] }))
    orgDepts.value = orgRes?.depts || []
    deptsLoaded.value = true
  } finally {
    deptsLoading.value = false
  }
}

function fetchSupplierPage(params: { keyword: string; page: number; pageSize: number }) {
  return pagePurSuppliers(params)
}

useBillNoQuery(query, search)

const route = useRoute()
let firstActivation = true
onMounted(() => {
  if (typeof route.query.id === 'string' && route.query.id) {
    router.replace({ path: '/pur/order/edit', query: { id: route.query.id, mode: 'view' } })
    return
  }
  refresh()
})

onActivated(() => {
  if (firstActivation) {
    firstActivation = false
    return
  }
  refresh()
})

const ORDER_STATUS_OPTIONS = computed(() =>
  buildUnifiedStatusOptions({
    approved: t('pur.order.statusApproved'),
    in_progress: t('pur.order.statusInProgress'),
    done: t('pur.order.statusDone'),
  }),
)

/** 已审核、未关闭且未执行完毕（待收货/部分收货）的采购订单才允许发起变更或手工关闭。 */
function canContinueOrder(order?: PurOrder | null): boolean {
  return Boolean(order && (order.status === 'approved' || order.status === 'in_progress'))
}

/** 已审核、未关闭且仍有剩余可收料数量的采购订单允许下推收料。 */
function canPushOrder(order?: PurOrder | null): boolean {
  return Boolean(
    order && (order.status === 'approved' || order.status === 'in_progress') && Number(order.remainQty || 0) > 0,
  )
}

/** 已审核、未关闭且仍有剩余「需入库物料」数量的采购订单才允许直接下推入库。 */
function canPushOrderToReceipt(order?: PurOrder | null): boolean {
  if (!order || (order.status !== 'approved' && order.status !== 'in_progress')) return false
  const stockRem = order.remainStockQty !== undefined ? Number(order.remainStockQty) : Number(order.remainQty || 0)
  return stockRem > 0
}

function formatDocWarehouses(row: { warehouseName?: string; warehouseNames?: string[] }): { text: string; tip: string } {
  const names = (row.warehouseNames || []).filter(Boolean)
  if (names.length > 1) {
    return { text: t('pur.order.multiWarehouseText', { first: names[0], count: names.length }), tip: names.join(', ') }
  }
  const single = names[0] || row.warehouseName || '-'
  return { text: single, tip: single }
}

function openCreate() {
  router.push('/pur/order/edit')
}

function openDetail(row: PurOrder, mode: 'edit' | 'view') {
  router.push({
    path: '/pur/order/edit',
    query: mode === 'view' ? { id: row.id, mode: 'view' } : { id: row.id },
  })
}

async function handleSubmit(row: PurOrder) {
  await ElMessageBox.confirm(
    t('pur.order.submitConfirm', { billNo: row.billNo }),
    t('pur.common.messages.submitConfirmTitle'),
  )
  const res = await submitOrder(row.id)
  ElMessage.success(t(res.docStatus === 'pending' ? 'pur.common.messages.submitPending' : 'pur.common.messages.submitAutoApproved'))
  refresh()
}

async function handleUnaudit(row: PurOrder) {
  await ElMessageBox.confirm(t('pur.order.unauditConfirm', { billNo: row.billNo }), t('pur.common.messages.unauditConfirmTitle'))
  await unauditOrder(row.id)
  ElMessage.success(t('pur.common.messages.unauditSuccess'))
  refresh()
}

async function handleClose(row: PurOrder) {
  const { value } = await ElMessageBox.prompt(
    t('pur.order.closePromptText'),
    t('pur.order.closePromptTitle', { billNo: row.billNo }),
    { inputPlaceholder: t('pur.order.closePromptPlaceholder') },
  )
  await closeOrder(row.id, { reason: value || '' })
  ElMessage.success(t('pur.order.closedSuccess'))
  refresh()
}

async function handleReopen(row: PurOrder) {
  await ElMessageBox.confirm(t('pur.order.reopenConfirm', { billNo: row.billNo }), t('pur.common.messages.reopenConfirmTitle'), {
    type: 'warning',
  })
  await reopenOrder(row.id)
  ElMessage.success(t('pur.order.reopenedSuccess'))
  refresh()
}

async function handleDelete(row: PurOrder) {
  await ElMessageBox.confirm(t('pur.order.deleteConfirm', { billNo: row.billNo }), t('pur.common.messages.deleteConfirmTitle'), { type: 'warning' })
  await deleteOrder(row.id)
  ElMessage.success(t('pur.common.messages.deleteSuccess'))
  refresh()
}

// ==================== 下推采购入库单 ====================

const pushDialogVisible = ref(false)
const pushOrderRow = ref<PurOrder | null>(null)
const pushForm = reactive({
  warehouseId: '',
  billDate: todayStr(),
  remark: '',
})
const pushing = ref(false)

async function handlePushReceive(row: PurOrder) {
  const rec = await pushOrderToReceive(row.id, {
    billDate: `${todayStr()}T00:00:00Z`,
    remark: t('pur.order.pushReceiveRemark', { billNo: row.billNo }),
  })
  ElMessage.success(t('pur.order.pushedReceiveSuccess', { billNo: rec.billNo }))
  router.push({ path: '/pur/receive/edit', query: { id: rec.id } })
}

async function openPushReceipt(row: PurOrder) {
  pushOrderRow.value = row
  const whs = await ensureWarehouses()
  pushForm.warehouseId = row.warehouseId || pickDefaultWarehouse(whs)?.id || ''
  pushForm.billDate = todayStr()
  pushForm.remark = t('pur.order.pushReceiptRemark', { billNo: row.billNo })
  pushDialogVisible.value = true
}

async function confirmPushReceipt() {
  if (!pushOrderRow.value) return
  pushing.value = true
  try {
    const grn = await pushOrderToReceipt(pushOrderRow.value.id, {
      warehouseId: pushForm.warehouseId || undefined,
      billDate: `${pushForm.billDate}T00:00:00Z`,
      remark: pushForm.remark,
    })
    ElMessage.success(t('pur.order.pushedReceiptSuccess', { billNo: grn.billNo }))
    pushDialogVisible.value = false
    refresh()
    router.push({ path: '/pur/receipt/edit', query: { id: grn.id } })
  } finally {
    pushing.value = false
  }
}

// ==================== 追溯与导入导出 ====================

const traceVisible = ref(false)
const traceBillId = ref('')
function openTrace(row: PurOrder) {
  traceBillId.value = row.id
  traceVisible.value = true
}

function goOrderChange(row: PurOrder) {
  router.push({ path: '/pur/order-change/edit', query: { orderId: row.id } })
}

function goPushShipment(row: PurOrder) {
  router.push({
    path: '/logistics/pur-shipment/edit',
    query: { supplierId: row.supplierId, orderId: row.id },
  })
}

const importVisible = ref(false)
async function handleExport() {
  await exportProvider('pur.order', {})
  ElMessage.success(t('pur.common.messages.exportDone'))
}

const allListColumns: ColumnDef[] = [
  { key: 'billNo', get label() { return t('pur.order.colBillNo') }, locked: true },
  { key: 'billDate', get label() { return t('pur.order.colBillDate') } },
  { key: 'supplierName', get label() { return t('pur.common.fields.supplier') } },
  { key: 'requesterDeptName', get label() { return t('pur.requisition.colDeptName') } },
  { key: 'requesterName', get label() { return t('pur.requisition.colApplicantName') } },
  { key: 'buyerName', get label() { return t('pur.common.fields.buyer') } },
  { key: 'warehouseName', get label() { return t('pur.order.colWarehouse') } },
  { key: 'currencyCode', get label() { return t('pur.order.colCurrency') } },
  { key: 'totalQty', get label() { return t('pur.order.colTotalQty') } },
  { key: 'estAmountWithTax', get label() { return t('pur.order.colEstAmountWithTax') } },
  { key: 'actualNetSpendWithTax', get label() { return t('pur.order.colActualNetSpendWithTax') } },
  { key: 'status', get label() { return t('pur.common.fields.status') } },
  { key: 'changed', get label() { return t('pur.requisition.colChanged') } },
]

const listColumnDefs = computed<ColumnDef[]>(() =>
  allListColumns.filter((c) => {
    if ((c.key === 'estAmountWithTax' || c.key === 'actualNetSpendWithTax') && !canViewPurPrice.value) return false
    return true
  }),
)

const {
  visibleKeys: listVisibleKeys,
  isVisible: isListColVisible,
  resetColumns: resetListColumns,
} = useColumnConfig('pur.order.list', allListColumns)

type RowActionKey =
  | 'edit'
  | 'submit'
  | 'pushReceive'
  | 'push'
  | 'pushShipment'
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

const selectedRows = ref<PurOrder[]>([])
const tableRef = ref<any>(null)

function isRowSelectable(row: PurOrder): boolean {
  return canPushOrder(row)
}

function onSelectionChange(list: PurOrder[]) {
  selectedRows.value = list
}

function clearSelection() {
  tableRef.value?.clearSelection?.()
  selectedRows.value = []
}

// 前台手动拆合单工作台（支持 1 对 1 / 拆单 / 同供应商合单）
const wbVisible = ref(false)
const wbMode = ref<'receive' | 'receipt'>('receive')
const wbSourceLines = ref<WorkbenchSourceLine[]>([])
const wbSubmitting = ref(false)
const batchResultVisible = ref(false)
const batchResultBills = ref<Array<{ id: string; billNo: string; lineCount: number; totalQty: string | number }>>([])

const wbWarehouseOptions = computed(() =>
  warehouses.value.map((w) => ({ id: w.id, label: w.whName })),
)

async function openWorkbench(targetMode: 'receive' | 'receipt', sourceOrders: PurOrder[]) {
  if (!sourceOrders.length) return
  wbMode.value = targetMode
  const [whs, details] = await Promise.all([
    ensureWarehouses(),
    Promise.all(sourceOrders.map((o) => getOrder(o.id))),
  ])
  const lines: WorkbenchSourceLine[] = []
  const whMap = new Map(whs.map((w) => [w.id, w.whName]))
  for (const d of details) {
    for (const it of d.items || []) {
      const rem = Number(it.qty || 0) - Number(it.linkedQty || 0)
      if (!it.id || it.closed || rem <= 1e-9) continue
      const whId = it.warehouseId || d.warehouseId || undefined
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
        partnerId: d.supplierId,
        partnerName: d.supplierName,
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

async function handleWorkbenchSubmit(targets: WorkbenchTargetPayload[]) {
  wbSubmitting.value = true
  try {
    const payload = {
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
    }
    const res =
      wbMode.value === 'receive'
        ? await batchPushOrdersToReceives(payload)
        : await batchPushOrdersToReceipts(payload)
    wbVisible.value = false
    clearSelection()
    await refresh()
    const targetPath = wbMode.value === 'receive' ? '/pur/receive/edit' : '/pur/receipt/edit'
    if (res.bills.length === 1) {
      ElMessage.success(t('erpKit.workbench.draftCreated', { billNo: res.bills[0].billNo }))
      router.push({ path: targetPath, query: { id: res.bills[0].id } })
    } else if (res.bills.length > 1) {
      batchResultBills.value = res.bills
      batchResultVisible.value = true
    }
  } finally {
    wbSubmitting.value = false
  }
}

function getCompactRowActions(row: PurOrder): {
  primary: TableRowActionItem | null
  primaryMenu: TableRowActionItem[]
  more: TableRowActionItem[]
} {
  const editable = row.status === 'draft' || row.status === 'rejected'
  if (editable) {
    const more: TableRowActionItem[] = []
    if (hasPerm('pur:order:submit')) more.push({ key: 'submit', label: t('pur.common.actions.submit') })
    if (hasPerm('pur:order:remove')) more.push({ key: 'delete', label: t('pur.common.actions.delete'), danger: true, divided: more.length > 0 })
    return {
      primary: hasPerm('pur:order:edit') ? { key: 'edit', label: t('pur.common.actions.edit') } : { key: 'trace', label: t('pur.requisition.actTrace') },
      primaryMenu: [],
      more,
    }
  }
  if (row.status === 'closed') {
    const canReopen = hasPerm('pur:order:reopen')
    return {
      primary: canReopen ? { key: 'reopen', label: t('pur.common.actions.reopen') } : { key: 'trace', label: t('pur.requisition.actTrace') },
      primaryMenu: [],
      more: canReopen ? [{ key: 'trace', label: t('pur.requisition.actTrace') }] : [],
    }
  }
  if (canContinueOrder(row)) {
    const pushMenu: TableRowActionItem[] = []
    if (canPushOrder(row) && hasPerm('pur:order:push')) {
      pushMenu.push({ key: 'pushReceive', label: t('pur.order.actPushReceive') })
      if (canPushOrderToReceipt(row)) {
        pushMenu.push({ key: 'push', label: t('pur.order.actPushReceipt') })
      }
      if (hasPerm('pur:shipment:add')) {
        pushMenu.push({ key: 'pushShipment', label: t('pur.order.actPushShipment') })
      }
      pushMenu.push({ key: 'workbenchReceive', label: t('pur.workbench.actWorkbenchReceive'), divided: true })
      if (canPushOrderToReceipt(row)) {
        pushMenu.push({ key: 'workbenchReceipt', label: t('pur.workbench.actWorkbenchReceipt') })
      }
    } else if (hasPerm('pur:shipment:add')) {
      pushMenu.push({ key: 'pushShipment', label: t('pur.order.actPushShipment') })
    }
    const more: TableRowActionItem[] = [{ key: 'trace', label: t('pur.requisition.actTrace') }]
    if (hasPerm('pur:order:close')) {
      more.push({ key: 'close', label: t('pur.common.actions.close') })
    }
    if (pushMenu.length > 0) {
      return {
        primary: pushMenu.length === 1 ? pushMenu[0] : { key: pushMenu[0].key, label: t('erpKit.actions.push') },
        primaryMenu: pushMenu.length === 1 ? [] : pushMenu,
        more,
      }
    }
    if (hasPerm('pur:order:close')) {
      return {
        primary: { key: 'trace', label: t('pur.requisition.actTrace') },
        primaryMenu: [],
        more: [{ key: 'close', label: t('pur.common.actions.close') }],
      }
    }
  }
  return {
    primary: { key: 'trace', label: t('pur.requisition.actTrace') },
    primaryMenu: [],
    more: [],
  }
}

function handleCompactRowAction(row: PurOrder, key: string) {
  if (key === 'workbenchReceive') {
    void openWorkbench('receive', [row])
    return
  }
  if (key === 'workbenchReceipt') {
    void openWorkbench('receipt', [row])
    return
  }
  triggerRowAction(row, key as RowActionKey)
}

function triggerRowAction(row: PurOrder, key: RowActionKey) {
  switch (key) {
    case 'edit':
      openDetail(row, 'edit')
      break
    case 'submit':
      void handleSubmit(row)
      break
    case 'pushReceive':
      void handlePushReceive(row)
      break
    case 'push':
      openPushReceipt(row)
      break
    case 'pushShipment':
      goPushShipment(row)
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

function handleMoreCommand(row: PurOrder, cmd: string | number | Record<string, unknown>) {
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
        <el-form-item :label="t('pur.order.colBillNo')">
          <el-input v-model="query.billNo" placeholder="PO..." clearable style="width: 170px" @keyup.enter="search" />
        </el-form-item>
        <el-form-item :label="t('pur.common.fields.supplier')">
          <div style="width: 180px">
            <RemoteSelect
              v-model="query.supplierId"
              :fetcher="fetchSupplierPage"
              :page-size="10"
              :label-formatter="(s: PurSupplierOption) => `${s.supplierCode} ${s.supplierName}`"
              :placeholder="t('pur.priceList.allSuppliersPlaceholder')"
              clearable
            />
          </div>
        </el-form-item>
        <el-form-item :label="t('pur.requisition.colDeptName')">
          <el-select
            v-model="query.requesterDeptId"
            :placeholder="t('pur.requisition.allDeptsPlaceholder')"
            clearable
            filterable
            :loading="deptsLoading"
            style="width: 145px"
            @visible-change="ensureDeptsLoaded"
          >
            <el-option v-for="d in orgDepts" :key="d.id" :label="d.name" :value="d.id" />
          </el-select>
        </el-form-item>
        <el-form-item :label="t('pur.requisition.colApplicantName')">
          <el-input
            v-model="query.requesterKeyword"
            :placeholder="t('pur.requisition.applicantPlaceholder')"
            clearable
            style="width: 135px"
            @keyup.enter="search"
          />
        </el-form-item>
        <el-form-item :label="t('pur.common.fields.status')">
          <el-select v-model="query.status" :placeholder="t('pur.priceList.allPlaceholder')" clearable style="width: 130px">
            <el-option v-for="o in ORDER_STATUS_OPTIONS" :key="o.value" :label="o.label" :value="o.value" />
          </el-select>
        </el-form-item>
        <el-form-item>
          <el-button type="primary" :icon="Search" @click="search">{{ t('pur.common.actions.search') }}</el-button>
          <el-button :icon="Refresh" @click="reset">{{ t('pur.common.actions.reset') }}</el-button>
        </el-form-item>
      </el-form>
    </template>

    <template #toolbar>
      <template v-if="selectedRows.length > 0">
        <span class="mr-2 text-xs font-medium text-slate-600">{{ t('erpKit.actions.selectedCount', { count: selectedRows.length }) }}</span>
        <el-dropdown
          v-perm="'pur:order:push'"
          trigger="click"
          @command="(cmd: string) => openWorkbench(cmd as 'receive' | 'receipt', selectedRows)"
        >
          <el-button type="primary">
            {{ t('erpKit.actions.splitMergePush') }} <el-icon class="el-icon--right"><ArrowDown /></el-icon>
          </el-button>
          <template #dropdown>
            <el-dropdown-menu>
              <el-dropdown-item command="receive">{{ t('pur.workbench.actWorkbenchReceiveFull') }}</el-dropdown-item>
              <el-dropdown-item command="receipt">{{ t('pur.workbench.actWorkbenchReceiptFull') }}</el-dropdown-item>
            </el-dropdown-menu>
          </template>
        </el-dropdown>
        <el-button @click="clearSelection">{{ t('erpKit.actions.clearSelection') }}</el-button>
      </template>
      <template v-else>
        <el-button v-perm="'pur:order:add'" type="primary" :icon="Plus" @click="openCreate">{{ t('pur.order.createBtn') }}</el-button>
        <el-button v-perm="'pur:order:import'" :icon="Upload" @click="importVisible = true">{{ t('pur.order.importBtn') }}</el-button>
        <el-button v-perm="'pur:order:export'" :icon="Download" @click="handleExport">{{ t('pur.order.exportBtn') }}</el-button>
      </template>
    </template>

    <el-table ref="tableRef" v-loading="loading" :data="rows" height="100%" border stripe @selection-change="onSelectionChange">
      <el-table-column v-if="hasPerm('pur:order:push')" type="selection" width="44" fixed="left" :selectable="isRowSelectable" />
      <el-table-column v-if="isListColVisible('billNo')" prop="billNo" :label="t('pur.order.colBillNo')" width="170" fixed="left" sortable>
        <template #default="{ row }">
          <el-link type="primary" @click="openDetail(row, 'view')">{{ row.billNo }}</el-link>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('billDate')" prop="billDate" :label="t('pur.order.colBillDate')" width="110" sortable>
        <template #default="{ row }">{{ formatDate(row.billDate) }}</template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('supplierName')" prop="supplierName" :label="t('pur.common.fields.supplier')" min-width="160" show-overflow-tooltip sortable />
      <el-table-column v-if="isListColVisible('requesterDeptName')" prop="requesterDeptName" :label="t('pur.requisition.colDeptName')" min-width="120" show-overflow-tooltip sortable>
        <template #default="{ row }">{{ row.requesterDeptName || '-' }}</template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('requesterName')" prop="requesterName" :label="t('pur.requisition.colApplicantName')" min-width="105" show-overflow-tooltip sortable>
        <template #default="{ row }">{{ row.requesterName || '-' }}</template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('buyerName')" prop="buyerName" :label="t('pur.common.fields.buyer')" min-width="105" show-overflow-tooltip sortable>
        <template #default="{ row }">{{ row.buyerName || '-' }}</template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('warehouseName')" prop="warehouseName" :label="t('pur.order.colWarehouse')" min-width="135" sortable>
        <template #default="{ row }">
          <el-tooltip
            v-if="(row.warehouseNames?.length || 0) > 1"
            :content="formatDocWarehouses(row).tip"
            placement="top"
          >
            <span class="cursor-help">{{ formatDocWarehouses(row).text }}</span>
          </el-tooltip>
          <span v-else>{{ formatDocWarehouses(row).text }}</span>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('currencyCode')" prop="currencyCode" :label="t('pur.order.colCurrency')" width="70" align="center" sortable />
      <el-table-column v-if="isListColVisible('totalQty')" prop="totalQty" :label="t('pur.order.colTotalQty')" width="95" align="right" sortable :sort-method="sortNumeric('totalQty')">
        <template #default="{ row }">{{ formatQty(row.totalQty) }}</template>
      </el-table-column>
      <el-table-column v-if="canViewPurPrice && isListColVisible('estAmountWithTax')" prop="estAmountWithTax" :label="t('pur.order.colEstAmountWithTax')" width="145" align="right" sortable :sort-method="sortNumeric('estAmountWithTax')">
        <template #default="{ row }">
          <span class="font-medium tabular-nums">¥{{ formatMoney(row.estAmountWithTax || row.baseAmountWithTax) }}</span>
        </template>
      </el-table-column>
      <el-table-column v-if="canViewPurPrice && isListColVisible('actualNetSpendWithTax')" prop="actualNetSpendWithTax" :label="t('pur.order.colActualNetSpendWithTax')" width="145" align="right" sortable :sort-method="sortNumeric('actualNetSpendWithTax')">
        <template #default="{ row }">
          <span class="tabular-nums text-emerald-700">¥{{ formatMoney(row.actualNetSpendWithTax) }}</span>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('status')" prop="status" :label="t('pur.common.fields.status')" width="105" align="center" sortable>
        <template #default="{ row }">
          <el-tag :type="unifiedStatusMeta(row.status, row.statusLabel, row.statusTag).tagType" size="small">
            {{ unifiedStatusMeta(row.status, row.statusLabel, row.statusTag).label }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('changed')" prop="changed" :label="t('pur.requisition.colChanged')" width="90" align="center" sortable>
        <template #default="{ row }">
          <el-tooltip
            v-if="row.changed"
            :content="t('pur.requisition.lastChangeTooltip', { billNo: row.lastChangeBillNo || '-' })"
            placement="top"
          >
            <el-tag type="warning" size="small">{{ t('pur.common.messages.changedTag') }}</el-tag>
          </el-tooltip>
          <span v-else class="text-gray-400">-</span>
        </template>
      </el-table-column>
      <el-table-column :label="t('pur.common.fields.operation')" width="135" fixed="right" align="center">
        <template #default="{ row }">
          <TableRowActions
            biz-type="pur.order"
            :biz-id="row.id"
            :primary="getCompactRowActions(row).primary"
            :primary-menu="getCompactRowActions(row).primaryMenu"
            :more="getCompactRowActions(row).more"
            :more-label="t('pur.common.actions.more')"
            @action="(k) => handleCompactRowAction(row, k)"
            @detail="openDetail(row, 'view')"
          />
        </template>
      </el-table-column>
    </el-table>

    <template #extra>
      <!-- 下推采购入库弹窗 -->
      <el-dialog v-model="pushDialogVisible" :title="t('pur.order.pushReceiptDialogTitle')" width="460px">
        <el-alert
          v-if="pushOrderRow && Number(pushOrderRow.remainQty || 0) > Number(pushOrderRow.remainStockQty || 0)"
          type="info"
          :closable="false"
          show-icon
          class="mb-3"
          :title="t('pur.order.nonStockPushTip')"
        />
        <el-form label-width="90px">
          <el-form-item :label="t('pur.order.sourceOrderLabel')">
            <el-input :model-value="pushOrderRow?.billNo" disabled />
          </el-form-item>
          <el-form-item :label="t('pur.order.defaultWarehouseLabel')">
            <el-select v-model="pushForm.warehouseId" filterable clearable :placeholder="t('pur.order.warehousePlaceholderAuto')" style="width: 100%">
              <el-option v-for="w in warehouses" :key="w.id" :label="w.whName" :value="w.id" />
            </el-select>
          </el-form-item>
          <el-form-item :label="t('pur.order.receiptDateLabel')">
            <el-date-picker v-model="pushForm.billDate" type="date" value-format="YYYY-MM-DD" style="width: 100%" />
          </el-form-item>
          <el-form-item :label="t('pur.common.fields.remark')">
            <el-input v-model="pushForm.remark" />
          </el-form-item>
        </el-form>
        <template #footer>
          <el-button @click="pushDialogVisible = false">{{ t('pur.common.actions.cancel') }}</el-button>
          <el-button type="primary" :loading="pushing" @click="confirmPushReceipt">{{ t('pur.order.generateReceiptDraftBtn') }}</el-button>
        </template>
      </el-dialog>

      <SplitMergeWorkbench
        v-model="wbVisible"
        :title="wbMode === 'receive' ? t('pur.workbench.titleOrderToReceive') : t('pur.workbench.titleOrderToReceipt')"
        :target-label="wbMode === 'receive' ? t('pur.workbench.targetReceive') : t('pur.workbench.targetReceipt')"
        :partner-label="t('pur.workbench.supplierLabel')"
        :require-partner="true"
        :editable-partner="false"
        :require-warehouse="wbMode === 'receipt'"
        :warehouse-options="wbWarehouseOptions"
        :source-lines="wbSourceLines"
        :submitting="wbSubmitting"
        @submit="handleWorkbenchSubmit"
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
                  router.push({ path: wbMode === 'receive' ? '/pur/receive/edit' : '/pur/receipt/edit', query: { id: row.id } })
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

      <DocTraceDrawer v-model="traceVisible" bill-type="pur_order" :bill-id="traceBillId" />
      <ImpExpDialog v-model="importVisible" provider-key="pur.order" :title="t('pur.order.importDialogTitle')" @imported="refresh" />
    </template>
  </ListPageLayout>
</template>
