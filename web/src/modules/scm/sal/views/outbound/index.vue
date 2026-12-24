<script setup lang="ts">
import { computed, onActivated, onMounted, reactive, ref } from 'vue'
import { useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { ElMessage, ElMessageBox } from 'element-plus'
import { ArrowDown, Plus, Refresh, Search } from '@element-plus/icons-vue'
import { hasPerm } from '@/kernel/directives/perm'
import { useTable } from '@/kernel/composables/useTable'
import {
  buildUnifiedStatusOptions,
  DocTraceDrawer,
  ListPageLayout,
  unifiedStatusMeta,
  useColumnConfig,
  useFieldPerm,
  useRowActionColWidth,
  type ColumnDef,
} from '@/erp-kit'
import { useBillNoQuery } from '../../../composables/useBillNoQuery'
import {
  auditOutbound,
  createShipment,
  deleteOutbound,
  formatDate,
  formatMoney,
  formatQty,
  listOutbounds,
  listSalOrgOptions,
  pushOutboundToReturn,
  unauditOutbound,
  type SalCustomerOption,
  type SalOutbound,
  type SalWarehouseOption,
} from '@/modules/scm/sal/api'

const { t } = useI18n()
const STATUS_OPTIONS = computed(() =>
  buildUnifiedStatusOptions({ done: t('sal.outbound.statusApproved') }, ['draft', 'done']),
)
const { canViewSalPrice, canViewInvCost, canViewMargin } = useFieldPerm()
const customers = ref<SalCustomerOption[]>([])
const warehouses = ref<SalWarehouseOption[]>([])

const { list: rows, total, loading, page, pageSize, query, load: refresh, search, reset } =
  useTable<SalOutbound>(listOutbounds, { billNo: '', customerId: '', warehouseId: '', status: '' })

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
  customers.value = orgRes?.customers || []
  warehouses.value = orgRes?.warehouses || []
}

const router = useRouter()

function openCreate() {
  router.push('/sal/outbound/edit')
}

function goEdit(row: SalOutbound) {
  router.push({ path: '/sal/outbound/edit', query: { id: row.id } })
}

function openDetail(row: SalOutbound) {
  router.push({ path: '/sal/outbound/edit', query: { id: row.id, mode: 'view' } })
}

async function handleAudit(row: SalOutbound) {
  await ElMessageBox.confirm(
    t('sal.outbound.auditConfirm', { billNo: row.billNo }),
    t('sal.common.confirmAuditPostShort'),
  )
  await auditOutbound(row.id)
  ElMessage.success(t('sal.outbound.auditSuccessMsg'))
  refresh()
}

async function handleUnaudit(row: SalOutbound) {
  await ElMessageBox.confirm(t('sal.outbound.unauditConfirm', { billNo: row.billNo }), t('sal.common.confirmUnauditTitle'))
  await unauditOutbound(row.id)
  ElMessage.success(t('sal.outbound.unauditSuccessMsg'))
  refresh()
}

function canPushReturn(doc?: SalOutbound | null): boolean {
  return Boolean(doc && doc.docStatus === 'approved' && Number(doc.remainQty || 0) > 0)
}

async function handlePushReturn(row: SalOutbound) {
  const ret = await pushOutboundToReturn(row.id, { returnType: 'good', warehouseId: row.warehouseId })
  ElMessage.success(t('sal.outbound.pushReturnSuccessDraft', { billNo: ret.billNo }))
  refresh()
  router.push({ path: '/sal/return/edit', query: { id: ret.id } })
}

async function handleDelete(row: SalOutbound) {
  await ElMessageBox.confirm(t('sal.outbound.deleteConfirm', { billNo: row.billNo }), t('sal.common.confirmDeleteTitle'), { type: 'warning' })
  await deleteOutbound(row.id)
  ElMessage.success(t('sal.common.deletedMsg'))
  refresh()
}

const traceVisible = ref(false)
const traceBillId = ref('')
function openTrace(row: SalOutbound) {
  traceBillId.value = row.id
  traceVisible.value = true
}

// ==================== 快捷创建发运单 ====================

const shipDialogVisible = ref(false)
const shipSaving = ref(false)
const shipForm = reactive({
  outboundId: '',
  customerId: '',
  carrier: '',
  trackingNo: '',
  receiverName: '',
  receiverPhone: '',
  shippingAddress: '',
  freightAmount: '0',
  remark: '',
})

function openQuickShipment(row: SalOutbound) {
  shipForm.outboundId = row.id
  shipForm.customerId = row.customerId
  shipForm.carrier = ''
  shipForm.trackingNo = ''
  shipForm.receiverName = ''
  shipForm.receiverPhone = ''
  shipForm.shippingAddress = ''
  shipForm.freightAmount = '0'
  shipForm.remark = t('sal.outbound.shipRemarkTemplate', { billNo: row.billNo })
  shipDialogVisible.value = true
}

async function submitQuickShipment() {
  if (!shipForm.outboundId || !shipForm.customerId) return
  shipSaving.value = true
  try {
    await createShipment({
      customerId: shipForm.customerId,
      outboundIds: [shipForm.outboundId],
      carrier: shipForm.carrier,
      trackingNo: shipForm.trackingNo,
      receiverName: shipForm.receiverName,
      receiverPhone: shipForm.receiverPhone,
      shippingAddress: shipForm.shippingAddress,
      freightAmount: shipForm.freightAmount || '0',
      remark: shipForm.remark,
    })
    ElMessage.success(t('sal.outbound.shipCreatedMsg'))
    shipDialogVisible.value = false
  } finally {
    shipSaving.value = false
  }
}

useBillNoQuery(query, search)

const allListColumns: ColumnDef[] = [
  { key: 'billNo', get label() { return t('sal.outbound.colBillNo') }, locked: true },
  { key: 'billDate', get label() { return t('sal.outbound.colBillDate') } },
  { key: 'customerName', get label() { return t('sal.common.customer') } },
  { key: 'warehouseName', get label() { return t('sal.outbound.colWarehouse') } },
  { key: 'totalQty', get label() { return t('sal.common.qty') } },
  { key: 'totalAmountWithTax', get label() { return t('sal.common.totalAmountWithTax') } },
  { key: 'totalCostAmount', get label() { return t('sal.outbound.colCostAmount') } },
  { key: 'actualProfit', get label() { return t('sal.outbound.colActualProfit') } },
  { key: 'docStatus', get label() { return t('sal.common.approvalStatus') } },
]

const listColumnDefs = computed<ColumnDef[]>(() =>
  allListColumns.filter((c) => {
    if (c.key === 'totalAmountWithTax' && !canViewSalPrice.value) return false
    if (c.key === 'totalCostAmount' && !canViewInvCost.value) return false
    if (c.key === 'actualProfit' && !canViewMargin.value) return false
    return true
  }),
)

const {
  visibleKeys: listVisibleKeys,
  isVisible: isListColVisible,
  resetColumns: resetListColumns,
} = useColumnConfig('sal.outbound.list', allListColumns)

type RowActionKey = 'edit' | 'audit' | 'shipment' | 'pushReturn' | 'unaudit' | 'trace' | 'delete'

interface RowActionItem {
  key: RowActionKey
  label: string
  type?: 'primary' | 'success' | 'warning' | 'danger' | 'info'
  danger?: boolean
  divided?: boolean
}

function getRowActionLayout(row: SalOutbound): {
  primary: RowActionItem | null
  inlineExtra: RowActionItem | null
  more: RowActionItem[]
} {
  const candidates: RowActionItem[] = []
  if (row.docStatus === 'draft' && hasPerm('sal:outbound:edit')) {
    candidates.push({ key: 'edit', label: t('sal.common.edit'), type: 'primary' })
  }
  if (row.docStatus === 'draft' && hasPerm('sal:outbound:audit')) {
    candidates.push({ key: 'audit', label: t('sal.common.auditPost'), type: 'success' })
  }
  if (row.docStatus === 'approved' && hasPerm('sal:shipment:add')) {
    candidates.push({ key: 'shipment', label: t('sal.outbound.actionCreateShipment'), type: 'primary' })
  }
  if (canPushReturn(row) && hasPerm('sal:outbound:push')) {
    candidates.push({ key: 'pushReturn', label: t('sal.outbound.actionPushReturn'), type: 'success' })
  }
  if (row.docStatus === 'approved' && hasPerm('sal:outbound:unaudit')) {
    candidates.push({ key: 'unaudit', label: t('sal.common.unaudit'), type: 'warning' })
  }
  candidates.push({ key: 'trace', label: t('sal.common.trace'), type: 'primary' })
  if (row.docStatus === 'draft' && hasPerm('sal:outbound:remove')) {
    candidates.push({ key: 'delete', label: t('sal.common.delete'), type: 'danger', danger: true, divided: true })
  }

  const primaryOrder: RowActionKey[] = ['edit', 'audit', 'shipment', 'pushReturn']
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

function rowActionsOf(row: SalOutbound) {
  return rowActionMap.value.get(row.id) ?? getRowActionLayout(row)
}

const actionColWidth = useRowActionColWidth(rows, rowActionsOf)

function triggerRowAction(row: SalOutbound, key: RowActionKey) {
  switch (key) {
    case 'edit':
      goEdit(row)
      break
    case 'audit':
      void handleAudit(row)
      break
    case 'shipment':
      openQuickShipment(row)
      break
    case 'pushReturn':
      void handlePushReturn(row)
      break
    case 'unaudit':
      void handleUnaudit(row)
      break
    case 'trace':
      openTrace(row)
      break
    case 'delete':
      void handleDelete(row)
      break
  }
}

function handleMoreCommand(row: SalOutbound, cmd: string | number | Record<string, unknown>) {
  triggerRowAction(row, cmd as RowActionKey)
}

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
        <el-form-item :label="t('sal.outbound.colBillNo')">
          <el-input v-model="query.billNo" :placeholder="t('sal.outbound.billNoPlaceholder')" clearable style="width: 170px" @keyup.enter="search" />
        </el-form-item>
        <el-form-item :label="t('sal.common.customer')">
          <el-select v-model="query.customerId" clearable filterable :placeholder="t('sal.common.all')" style="width: 170px">
            <el-option v-for="c in customers" :key="c.id" :label="c.customerName" :value="c.id" />
          </el-select>
        </el-form-item>
        <el-form-item :label="t('sal.common.warehouse')">
          <el-select v-model="query.warehouseId" clearable filterable :placeholder="t('sal.common.all')" style="width: 150px">
            <el-option v-for="w in warehouses" :key="w.id" :label="w.whName" :value="w.id" />
          </el-select>
        </el-form-item>
        <el-form-item :label="t('sal.common.status')">
          <el-select v-model="query.status" clearable :placeholder="t('sal.common.all')" style="width: 110px">
            <el-option v-for="o in STATUS_OPTIONS" :key="o.value" :label="o.label" :value="o.value" />
          </el-select>
        </el-form-item>
        <el-form-item>
          <el-button type="primary" :icon="Search" @click="search">{{ t('sal.common.search') }}</el-button>
          <el-button :icon="Refresh" @click="reset">{{ t('sal.common.reset') }}</el-button>
        </el-form-item>
      </el-form>
    </template>

    <template #toolbar>
      <el-button v-perm="'sal:outbound:add'" type="primary" :icon="Plus" @click="openCreate">{{ t('sal.outbound.createBtn') }}</el-button>
    </template>

    <el-table v-loading="loading" :data="rows" height="100%" border stripe>
      <el-table-column v-if="isListColVisible('billNo')" prop="billNo" :label="t('sal.outbound.colBillNo')" width="170" fixed="left">
        <template #default="{ row }">
          <el-link type="primary" @click="openDetail(row)">{{ row.billNo }}</el-link>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('billDate')" :label="t('sal.outbound.colBillDate')" width="105">
        <template #default="{ row }">{{ formatDate(row.billDate) }}</template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('customerName')" prop="customerName" :label="t('sal.common.customer')" min-width="160" show-overflow-tooltip />
      <el-table-column v-if="isListColVisible('warehouseName')" prop="warehouseName" :label="t('sal.outbound.colWarehouse')" min-width="130" show-overflow-tooltip />
      <el-table-column v-if="isListColVisible('totalQty')" :label="t('sal.common.qty')" width="90" align="right">
        <template #default="{ row }">{{ formatQty(row.totalQty) }}</template>
      </el-table-column>
      <el-table-column v-if="canViewSalPrice && isListColVisible('totalAmountWithTax')" :label="t('sal.common.totalAmountWithTax')" width="130" align="right">
        <template #default="{ row }"><span class="font-medium tabular-nums">¥{{ formatMoney(row.totalAmountWithTax) }}</span></template>
      </el-table-column>
      <el-table-column v-if="canViewInvCost && isListColVisible('totalCostAmount')" :label="t('sal.outbound.colCostAmountShort')" width="120" align="right">
        <template #default="{ row }">{{ formatMoney(row.totalCostAmount) }}</template>
      </el-table-column>
      <el-table-column v-if="canViewMargin && isListColVisible('actualProfit')" :label="t('sal.outbound.colActualProfit')" min-width="150" align="right">
        <template #default="{ row }">
          <div class="tabular-nums text-emerald-700">¥{{ formatMoney(row.actualProfit) }}</div>
          <div class="text-xs text-gray-500">{{ Number(row.actualMarginRate || 0).toFixed(2) }}%</div>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('docStatus')" :label="t('sal.common.status')" width="95" align="center">
        <template #default="{ row }">
          <el-tag :type="unifiedStatusMeta(row.status, row.statusLabel, row.statusTag).tagType" size="small">
            {{ unifiedStatusMeta(row.status, row.statusLabel, row.statusTag).label }}
          </el-tag>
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
      <el-dialog v-model="shipDialogVisible" :title="t('sal.outbound.quickShipTitle')" width="520px" destroy-on-close>
        <el-form :model="shipForm" label-width="90px">
          <el-form-item :label="t('sal.outbound.carrier')"><el-input v-model="shipForm.carrier" :placeholder="t('sal.outbound.carrierPlaceholder')" /></el-form-item>
          <el-form-item :label="t('sal.outbound.trackingNo')"><el-input v-model="shipForm.trackingNo" :placeholder="t('sal.outbound.trackingNoPlaceholder')" /></el-form-item>
          <el-form-item :label="t('sal.outbound.receiverName')"><el-input v-model="shipForm.receiverName" /></el-form-item>
          <el-form-item :label="t('sal.outbound.receiverPhone')"><el-input v-model="shipForm.receiverPhone" /></el-form-item>
          <el-form-item :label="t('sal.outbound.shippingAddress')"><el-input v-model="shipForm.shippingAddress" /></el-form-item>
          <el-form-item :label="t('sal.outbound.freightAmount')"><el-input v-model="shipForm.freightAmount" /></el-form-item>
          <el-form-item :label="t('sal.common.remark')"><el-input v-model="shipForm.remark" /></el-form-item>
        </el-form>
        <template #footer>
          <el-button @click="shipDialogVisible = false">{{ t('sal.common.cancel') }}</el-button>
          <el-button type="primary" :loading="shipSaving" @click="submitQuickShipment">{{ t('sal.outbound.createShipBtn') }}</el-button>
        </template>
      </el-dialog>

      <DocTraceDrawer v-model="traceVisible" bill-type="sal_outbound" :bill-id="traceBillId" />
    </template>
  </ListPageLayout>
</template>
