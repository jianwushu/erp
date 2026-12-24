<script setup lang="ts">
import { computed, onActivated, onMounted, reactive, ref } from 'vue'
import { useRouter } from 'vue-router'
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
  unifiedStatusMeta,
  useColumnConfig,
  useFieldPerm,
  useRowActionColWidth,
  type ColumnDef,
} from '@/erp-kit'
import { useBillNoQuery } from '../../../composables/useBillNoQuery'
import { pickDefaultWarehouse } from '@/modules/mdm/api'
import { exportProvider } from '@/modules/platform/api'
import {
  closeOrder,
  deleteOrder,
  formatDate,
  formatMoney,
  formatQty,
  listOrders,
  listPurOrgOptions,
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
} from '@/modules/scm/pur/api'

const router = useRouter()
const { t } = useI18n()
const { canViewPurPrice } = useFieldPerm()

const suppliers = ref<PurSupplierOption[]>([])
const warehouses = ref<PurWarehouseOption[]>([])
const orgDepts = ref<PurOrgDept[]>([])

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

async function loadRefs() {
  const orgRes = await listPurOrgOptions().catch(() => ({
    users: [],
    depts: [],
    suppliers: [],
    taxRates: [],
    currencies: [],
    items: [],
    warehouses: [],
    locations: [],
  }))
  suppliers.value = orgRes?.suppliers || []
  warehouses.value = orgRes?.warehouses || []
  orgDepts.value = orgRes?.depts || []
}

useBillNoQuery(query, search)

let firstActivation = true
onMounted(() => {
  loadRefs()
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

function openPushReceipt(row: PurOrder) {
  pushOrderRow.value = row
  pushForm.warehouseId = row.warehouseId || pickDefaultWarehouse(warehouses.value)?.id || ''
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

function getRowActionLayout(row: PurOrder): {
  primary: RowActionItem | null
  inlineExtra: RowActionItem | null
  more: RowActionItem[]
} {
  const candidates: RowActionItem[] = []
  const editable = row.status === 'draft' || row.status === 'rejected'
  if (editable && hasPerm('pur:order:edit')) {
    candidates.push({ key: 'edit', label: t('pur.common.actions.edit'), type: 'primary' })
  }
  if (editable && hasPerm('pur:order:submit')) {
    candidates.push({ key: 'submit', label: t('pur.common.actions.submit'), type: 'primary' })
  }
  if (canPushOrder(row) && hasPerm('pur:order:push')) {
    candidates.push({ key: 'pushReceive', label: t('pur.order.actPushReceive'), type: 'primary' })
  }
  if (canPushOrderToReceipt(row) && hasPerm('pur:order:push')) {
    candidates.push({ key: 'push', label: t('pur.order.actPushReceipt'), type: 'primary' })
  }
  if (canContinueOrder(row) && hasPerm('pur:shipment:add')) {
    candidates.push({ key: 'pushShipment', label: t('pur.order.actPushShipment'), type: 'primary' })
  }
  if (canContinueOrder(row) && hasPerm('pur:order_change:add')) {
    candidates.push({ key: 'change', label: t('pur.order.actLaunchChange'), type: 'warning' })
  }
  if (row.status === 'approved' && hasPerm('pur:order:unaudit')) {
    candidates.push({ key: 'unaudit', label: t('pur.common.actions.unaudit'), type: 'warning' })
  }
  if (canContinueOrder(row) && hasPerm('pur:order:close')) {
    candidates.push({ key: 'close', label: t('pur.common.actions.close'), type: 'info' })
  }
  if (row.status === 'closed' && hasPerm('pur:order:reopen')) {
    candidates.push({ key: 'reopen', label: t('pur.common.actions.reopen'), type: 'primary' })
  }
  candidates.push({ key: 'trace', label: t('pur.requisition.actTrace'), type: 'primary' })
  if (editable && hasPerm('pur:order:remove')) {
    candidates.push({ key: 'delete', label: t('pur.common.actions.delete'), type: 'danger', danger: true, divided: true })
  }

  const primaryOrder: RowActionKey[] = ['edit', 'submit', 'pushReceive', 'push', 'reopen']
  const primaryIdx = candidates.findIndex((item) => primaryOrder.includes(item.key))
  const primary = primaryIdx >= 0 ? candidates.splice(primaryIdx, 1)[0] : null

  // 下推收料与下推入库同时可用时，行内并排显示，避免用户忽略更多里的下推入口
  if (primary?.key === 'pushReceive') {
    const pushIdx = candidates.findIndex((item) => item.key === 'push')
    if (pushIdx >= 0) {
      const inlineExtra = candidates.splice(pushIdx, 1)[0]
      return { primary, inlineExtra, more: candidates }
    }
  }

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

function rowActionsOf(row: PurOrder) {
  return rowActionMap.value.get(row.id) ?? getRowActionLayout(row)
}

const actionColWidth = useRowActionColWidth(rows, rowActionsOf)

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
          <el-select v-model="query.supplierId" :placeholder="t('pur.priceList.allSuppliersPlaceholder')" clearable filterable style="width: 180px">
            <el-option v-for="s in suppliers" :key="s.id" :label="`${s.supplierCode} ${s.supplierName}`" :value="s.id" />
          </el-select>
        </el-form-item>
        <el-form-item :label="t('pur.requisition.colDeptName')">
          <el-select v-model="query.requesterDeptId" :placeholder="t('pur.requisition.allDeptsPlaceholder')" clearable filterable style="width: 145px">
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
      <el-button v-perm="'pur:order:add'" type="primary" :icon="Plus" @click="openCreate">{{ t('pur.order.createBtn') }}</el-button>
      <el-button v-perm="'pur:order:import'" :icon="Upload" @click="importVisible = true">{{ t('pur.order.importBtn') }}</el-button>
      <el-button v-perm="'pur:order:export'" :icon="Download" @click="handleExport">{{ t('pur.order.exportBtn') }}</el-button>
    </template>

    <el-table v-loading="loading" :data="rows" height="100%" border stripe>
      <el-table-column v-if="isListColVisible('billNo')" prop="billNo" :label="t('pur.order.colBillNo')" width="170" fixed="left">
        <template #default="{ row }">
          <el-link type="primary" @click="openDetail(row, 'view')">{{ row.billNo }}</el-link>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('billDate')" :label="t('pur.order.colBillDate')" width="110">
        <template #default="{ row }">{{ formatDate(row.billDate) }}</template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('supplierName')" prop="supplierName" :label="t('pur.common.fields.supplier')" min-width="160" show-overflow-tooltip />
      <el-table-column v-if="isListColVisible('requesterDeptName')" prop="requesterDeptName" :label="t('pur.requisition.colDeptName')" min-width="120" show-overflow-tooltip>
        <template #default="{ row }">{{ row.requesterDeptName || '-' }}</template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('requesterName')" prop="requesterName" :label="t('pur.requisition.colApplicantName')" min-width="105" show-overflow-tooltip>
        <template #default="{ row }">{{ row.requesterName || '-' }}</template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('buyerName')" prop="buyerName" :label="t('pur.common.fields.buyer')" min-width="105" show-overflow-tooltip>
        <template #default="{ row }">{{ row.buyerName || '-' }}</template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('warehouseName')" :label="t('pur.order.colWarehouse')" min-width="135">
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
      <el-table-column v-if="isListColVisible('currencyCode')" prop="currencyCode" :label="t('pur.order.colCurrency')" width="70" align="center" />
      <el-table-column v-if="isListColVisible('totalQty')" :label="t('pur.order.colTotalQty')" width="95" align="right">
        <template #default="{ row }">{{ formatQty(row.totalQty) }}</template>
      </el-table-column>
      <el-table-column v-if="canViewPurPrice && isListColVisible('estAmountWithTax')" :label="t('pur.order.colEstAmountWithTax')" width="145" align="right">
        <template #default="{ row }">
          <span class="font-medium tabular-nums">¥{{ formatMoney(row.estAmountWithTax || row.baseAmountWithTax) }}</span>
        </template>
      </el-table-column>
      <el-table-column v-if="canViewPurPrice && isListColVisible('actualNetSpendWithTax')" :label="t('pur.order.colActualNetSpendWithTax')" width="145" align="right">
        <template #default="{ row }">
          <span class="tabular-nums text-emerald-700">¥{{ formatMoney(row.actualNetSpendWithTax) }}</span>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('status')" :label="t('pur.common.fields.status')" width="105" align="center">
        <template #default="{ row }">
          <el-tag :type="unifiedStatusMeta(row.status, row.statusLabel, row.statusTag).tagType" size="small">
            {{ unifiedStatusMeta(row.status, row.statusLabel, row.statusTag).label }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('changed')" :label="t('pur.requisition.colChanged')" width="90" align="center">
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
      <el-table-column :label="t('pur.common.fields.operation')" :width="actionColWidth" fixed="right">
        <template #default="{ row }">
          <div class="erp-row-actions">
            <el-button link type="primary" @click="openDetail(row, 'view')">{{ t('pur.priceList.actDetail') }}</el-button>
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
                {{ t('pur.common.actions.more') }}<el-icon class="el-icon--right"><ArrowDown /></el-icon>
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

      <DocTraceDrawer v-model="traceVisible" bill-type="pur_order" :bill-id="traceBillId" />
      <ImpExpDialog v-model="importVisible" provider-key="pur.order" :title="t('pur.order.importDialogTitle')" @imported="refresh" />
    </template>
  </ListPageLayout>
</template>
