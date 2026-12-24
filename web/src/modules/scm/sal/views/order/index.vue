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
  UNIFIED_STATUS_OPTIONS,
  unifiedStatusMeta,
  useColumnConfig,
  useFieldPerm,
  useRowActionColWidth,
  type ColumnDef,
} from '@/erp-kit'
import { useBillNoQuery } from '../../../composables/useBillNoQuery'
import { exportProvider } from '@/modules/platform/api'
import {
  closeOrder,
  deleteOrder,
  formatDate,
  formatMoney,
  formatQty,
  listOrders,
  listSalOrgOptions,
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
} from '@/modules/scm/sal/api'

const { t } = useI18n()
const router = useRouter()
const { canViewSalPrice, canViewMargin } = useFieldPerm()

const customers = ref<SalCustomerOption[]>([])
const warehouses = ref<SalWarehouseOption[]>([])
const orgUsers = ref<SalOrgUser[]>([])
const orgDepts = ref<SalOrgDept[]>([])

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

async function loadRefs() {
  const orgRes = await listSalOrgOptions().catch(() => ({
    users: [],
    depts: [],
    customers: [],
    taxRates: [],
    currencies: [],
    paymentTerms: [],
    items: [],
    warehouses: [],
    locations: [],
  }))
  warehouses.value = orgRes?.warehouses || []
  customers.value = orgRes?.customers || []
  orgUsers.value = orgRes?.users || []
  orgDepts.value = orgRes?.depts || []
}

useBillNoQuery(query, search)

let firstActivation = true
onMounted(() => {
  loadRefs()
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

const rowActionMap = computed(() => {
  const map = new Map<string, ReturnType<typeof getRowActionLayout>>()
  for (const r of rows.value) {
    map.set(r.id, getRowActionLayout(r))
  }
  return map
})

function rowActionsOf(row: SalOrder) {
  return rowActionMap.value.get(row.id) ?? getRowActionLayout(row)
}

const actionColWidth = useRowActionColWidth(rows, rowActionsOf)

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
      openPushOutbound(row)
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

function openPushOutbound(row: SalOrder) {
  pushOrderRow.value = row
  pushForm.warehouseId = row.warehouseId || pickSalesWarehouse(warehouses.value)?.id || ''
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
          <el-select v-model="query.customerId" :placeholder="t('sal.common.allCustomers')" clearable filterable style="width: 180px">
            <el-option v-for="c in customers" :key="c.id" :label="c.customerName" :value="c.id" />
          </el-select>
        </el-form-item>
        <el-form-item :label="t('sal.common.salesDept')">
          <el-select v-model="query.deptId" :placeholder="t('sal.common.allDepts')" clearable filterable style="width: 145px">
            <el-option v-for="d in orgDepts" :key="d.id" :label="d.name" :value="d.id" />
          </el-select>
        </el-form-item>
        <el-form-item :label="t('sal.common.salesOwner')">
          <el-select v-model="query.ownerId" :placeholder="t('sal.common.allOwners')" clearable filterable style="width: 145px">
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
      <el-button v-perm="'sal:order:add'" type="primary" :icon="Plus" @click="openCreate">{{ t('sal.order.createBtn') }}</el-button>
      <el-button v-perm="'sal:order:import'" :icon="Upload" @click="importVisible = true">{{ t('sal.common.import') }}</el-button>
      <el-button v-perm="'sal:order:export'" :icon="Download" @click="handleExport">{{ t('sal.common.export') }}</el-button>
    </template>

    <el-table v-loading="loading" :data="rows" height="100%" border stripe>
      <el-table-column v-if="isListColVisible('billNo')" prop="billNo" :label="t('sal.order.colBillNo')" width="170" fixed="left">
        <template #default="{ row }">
          <el-link type="primary" @click="openDetail(row)">{{ row.billNo }}</el-link>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('billDate')" :label="t('sal.order.colBillDate')" width="110">
        <template #default="{ row }">{{ formatDate(row.billDate) }}</template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('customerName')" prop="customerName" :label="t('sal.common.customer')" min-width="160" show-overflow-tooltip />
      <el-table-column v-if="isListColVisible('deptName')" prop="deptName" :label="t('sal.common.salesDept')" min-width="120" show-overflow-tooltip>
        <template #default="{ row }">{{ row.deptName || '-' }}</template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('warehouseName')" prop="warehouseName" :label="t('sal.order.colWarehouse')" min-width="120" show-overflow-tooltip>
        <template #default="{ row }">{{ row.warehouseName || '-' }}</template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('currencyCode')" prop="currencyCode" :label="t('sal.common.currency')" width="70" align="center" />
      <el-table-column v-if="isListColVisible('totalQty')" :label="t('sal.common.totalQty')" width="95" align="right">
        <template #default="{ row }">{{ formatQty(row.totalQty) }}</template>
      </el-table-column>
      <el-table-column v-if="canViewSalPrice && isListColVisible('totalAmountWithTax')" :label="t('sal.common.totalAmountWithTax')" width="135" align="right">
        <template #default="{ row }">
          <span class="font-medium tabular-nums">¥{{ formatMoney(row.totalAmountWithTax) }}</span>
        </template>
      </el-table-column>
      <el-table-column v-if="canViewMargin && isListColVisible('profit')" :label="t('sal.order.colProfit')" width="185" align="right">
        <template #default="{ row }">
          <div class="tabular-nums">{{ t('sal.order.profitEstShort') }}: ¥{{ formatMoney(row.estProfit) }} ({{ Number(row.estMarginRate || 0).toFixed(1) }}%)</div>
          <div class="text-xs tabular-nums text-emerald-700">{{ t('sal.order.profitActualShort') }}: ¥{{ formatMoney(row.actualNetProfit) }}</div>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('risk')" :label="t('sal.order.colRisk')" width="150">
        <template #default="{ row }">
          <el-tag v-if="row.creditExceeded" type="danger" size="small" class="mr-1">{{ t('sal.order.riskCredit') }}</el-tag>
          <el-tag v-if="row.belowFloorPrice" type="danger" size="small" class="mr-1">{{ t('sal.order.riskBelowFloor') }}</el-tag>
          <el-tag v-if="row.lowMargin" type="warning" size="small" class="mr-1">{{ t('sal.order.riskLowMargin') }}</el-tag>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('status')" :label="t('sal.common.status')" width="105" align="center">
        <template #default="{ row }">
          <el-tag :type="unifiedStatusMeta(row.status, row.statusLabel, row.statusTag).tagType" size="small">
            {{ unifiedStatusMeta(row.status, row.statusLabel, row.statusTag).label }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('changed')" :label="t('sal.order.colChanged')" width="95" align="center">
        <template #default="{ row }">
          <el-tooltip v-if="row.changed" :content="t('sal.order.lastChangeTooltip', { billNo: row.lastChangeBillNo || '-' })" placement="top">
            <el-tag type="warning" size="small">{{ t('sal.order.changedTag') }}</el-tag>
          </el-tooltip>
          <span v-else class="text-gray-400">-</span>
        </template>
      </el-table-column>
      <el-table-column :label="t('sal.common.action')" :width="actionColWidth" fixed="right">
        <template #default="{ row }">
          <div class="erp-row-actions">
            <el-button link type="primary" @click="openDetail(row)">{{ t('sal.common.detail') }}</el-button>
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
                {{ t('sal.common.more') }}<el-icon class="el-icon--right"><ArrowDown /></el-icon>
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

      <DocTraceDrawer v-model="traceVisible" bill-type="sal_order" :bill-id="traceBillId" />
      <ImpExpDialog v-model="importVisible" provider-key="sal.order" :title="t('sal.order.importTitle')" @imported="refresh" />
    </template>
  </ListPageLayout>
</template>
