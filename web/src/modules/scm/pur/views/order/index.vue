<script setup lang="ts">
import { computed, onActivated, onMounted, reactive, ref } from 'vue'
import { useRouter } from 'vue-router'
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
} from '../../api'

const router = useRouter()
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

const ORDER_STATUS_OPTIONS = buildUnifiedStatusOptions({
  approved: '待收货',
  in_progress: '部分收货',
  done: '已收货',
})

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
    return { text: `${names[0]} 等 ${names.length} 仓`, tip: names.join('、') }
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
    `确认提交采购订单「${row.billNo}」审批？提交后将按审批流规则流转给对应审批人。`,
    '提交审批',
  )
  const res = await submitOrder(row.id)
  ElMessage.success(res.docStatus === 'pending' ? '已提交审批，等待审批人处理' : '无审批流，已直接审核通过')
  refresh()
}

async function handleUnaudit(row: PurOrder) {
  await ElMessageBox.confirm(`确认反审核采购订单「${row.billNo}」？`, '反审核确认')
  await unauditOrder(row.id)
  ElMessage.success('已反审核')
  refresh()
}

async function handleClose(row: PurOrder) {
  const { value } = await ElMessageBox.prompt(
    `请输入关闭原因（选填）。关闭后剩余未收货数量将不再接收，之后可重新打开。`,
    `关闭采购订单 ${row.billNo}`,
    { inputPlaceholder: '例如：供应商尾料不再交货' },
  )
  await closeOrder(row.id, { reason: value || '' })
  ElMessage.success('订单已关闭')
  refresh()
}

async function handleReopen(row: PurOrder) {
  await ElMessageBox.confirm(`确认重新打开采购订单「${row.billNo}」？重新打开后剩余未收货数量可继续入库。`, '重新打开确认', {
    type: 'warning',
  })
  await reopenOrder(row.id)
  ElMessage.success('订单已重新打开')
  refresh()
}

async function handleDelete(row: PurOrder) {
  await ElMessageBox.confirm(`确认删除草稿采购订单「${row.billNo}」？`, '删除确认', { type: 'warning' })
  await deleteOrder(row.id)
  ElMessage.success('已删除')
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
    remark: `由采购订单 ${row.billNo} 下推收料`,
  })
  ElMessage.success(`已生成采购收料单草稿：${rec.billNo}`)
  router.push({ path: '/pur/receive/edit', query: { id: rec.id } })
}

function openPushReceipt(row: PurOrder) {
  pushOrderRow.value = row
  pushForm.warehouseId = row.warehouseId || pickDefaultWarehouse(warehouses.value)?.id || ''
  pushForm.billDate = todayStr()
  pushForm.remark = `由采购订单 ${row.billNo} 下推入库`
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
    ElMessage.success(`已生成采购入库单草稿：${grn.billNo}`)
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
  ElMessage.success('导出任务已完成')
}

const allListColumns: ColumnDef[] = [
  { key: 'billNo', label: '订单号', locked: true },
  { key: 'billDate', label: '订单日期' },
  { key: 'supplierName', label: '供应商' },
  { key: 'requesterDeptName', label: '需求部门' },
  { key: 'requesterName', label: '需求人' },
  { key: 'buyerName', label: '采购员' },
  { key: 'warehouseName', label: '收货仓' },
  { key: 'currencyCode', label: '币种' },
  { key: 'totalQty', label: '总数量' },
  { key: 'estAmountWithTax', label: '预计总花费(含税)' },
  { key: 'actualNetSpendWithTax', label: '实际净花费(含税)' },
  { key: 'status', label: '状态' },
  { key: 'changed', label: '变更' },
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
    candidates.push({ key: 'edit', label: '编辑', type: 'primary' })
  }
  if (editable && hasPerm('pur:order:submit')) {
    candidates.push({ key: 'submit', label: '提交审批', type: 'primary' })
  }
  if (canPushOrder(row) && hasPerm('pur:order:push')) {
    candidates.push({ key: 'pushReceive', label: '下推收料', type: 'primary' })
  }
  if (canPushOrderToReceipt(row) && hasPerm('pur:order:push')) {
    candidates.push({ key: 'push', label: '下推入库', type: 'primary' })
  }
  if (canContinueOrder(row) && hasPerm('pur:shipment:add')) {
    candidates.push({ key: 'pushShipment', label: '下推发运', type: 'primary' })
  }
  if (canContinueOrder(row) && hasPerm('pur:order_change:add')) {
    candidates.push({ key: 'change', label: '发起变更', type: 'warning' })
  }
  if (row.status === 'approved' && hasPerm('pur:order:unaudit')) {
    candidates.push({ key: 'unaudit', label: '反审核', type: 'warning' })
  }
  if (canContinueOrder(row) && hasPerm('pur:order:close')) {
    candidates.push({ key: 'close', label: '关闭', type: 'info' })
  }
  if (row.status === 'closed' && hasPerm('pur:order:reopen')) {
    candidates.push({ key: 'reopen', label: '重新打开', type: 'primary' })
  }
  candidates.push({ key: 'trace', label: '追溯', type: 'primary' })
  if (editable && hasPerm('pur:order:remove')) {
    candidates.push({ key: 'delete', label: '删除', type: 'danger', danger: true, divided: true })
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
        <el-form-item label="订单号">
          <el-input v-model="query.billNo" placeholder="PO..." clearable style="width: 170px" @keyup.enter="search" />
        </el-form-item>
        <el-form-item label="供应商">
          <el-select v-model="query.supplierId" placeholder="全部供应商" clearable filterable style="width: 180px">
            <el-option v-for="s in suppliers" :key="s.id" :label="`${s.supplierCode} ${s.supplierName}`" :value="s.id" />
          </el-select>
        </el-form-item>
        <el-form-item label="需求部门">
          <el-select v-model="query.requesterDeptId" placeholder="全部部门" clearable filterable style="width: 145px">
            <el-option v-for="d in orgDepts" :key="d.id" :label="d.name" :value="d.id" />
          </el-select>
        </el-form-item>
        <el-form-item label="需求人">
          <el-input
            v-model="query.requesterKeyword"
            placeholder="姓名 / 账号"
            clearable
            style="width: 135px"
            @keyup.enter="search"
          />
        </el-form-item>
        <el-form-item label="状态">
          <el-select v-model="query.status" placeholder="全部" clearable style="width: 130px">
            <el-option v-for="o in ORDER_STATUS_OPTIONS" :key="o.value" :label="o.label" :value="o.value" />
          </el-select>
        </el-form-item>
        <el-form-item>
          <el-button type="primary" :icon="Search" @click="search">查询</el-button>
          <el-button :icon="Refresh" @click="reset">重置</el-button>
        </el-form-item>
      </el-form>
    </template>

    <template #toolbar>
      <el-button v-perm="'pur:order:add'" type="primary" :icon="Plus" @click="openCreate">新建采购订单</el-button>
      <el-button v-perm="'pur:order:import'" :icon="Upload" @click="importVisible = true">导入</el-button>
      <el-button v-perm="'pur:order:export'" :icon="Download" @click="handleExport">导出</el-button>
    </template>

    <el-table v-loading="loading" :data="rows" height="100%" border stripe>
      <el-table-column v-if="isListColVisible('billNo')" prop="billNo" label="订单号" width="170" fixed="left">
        <template #default="{ row }">
          <el-link type="primary" @click="openDetail(row, 'view')">{{ row.billNo }}</el-link>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('billDate')" label="订单日期" width="110">
        <template #default="{ row }">{{ formatDate(row.billDate) }}</template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('supplierName')" prop="supplierName" label="供应商" min-width="160" show-overflow-tooltip />
      <el-table-column v-if="isListColVisible('requesterDeptName')" prop="requesterDeptName" label="需求部门" min-width="120" show-overflow-tooltip>
        <template #default="{ row }">{{ row.requesterDeptName || '-' }}</template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('requesterName')" prop="requesterName" label="需求人" min-width="105" show-overflow-tooltip>
        <template #default="{ row }">{{ row.requesterName || '-' }}</template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('buyerName')" prop="buyerName" label="采购员" min-width="105" show-overflow-tooltip>
        <template #default="{ row }">{{ row.buyerName || '-' }}</template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('warehouseName')" label="收货仓" min-width="135">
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
      <el-table-column v-if="isListColVisible('currencyCode')" prop="currencyCode" label="币种" width="70" align="center" />
      <el-table-column v-if="isListColVisible('totalQty')" label="总数量" width="95" align="right">
        <template #default="{ row }">{{ formatQty(row.totalQty) }}</template>
      </el-table-column>
      <el-table-column v-if="canViewPurPrice && isListColVisible('estAmountWithTax')" label="预计总花费(含税)" width="145" align="right">
        <template #default="{ row }">
          <span class="font-medium tabular-nums">¥{{ formatMoney(row.estAmountWithTax || row.baseAmountWithTax) }}</span>
        </template>
      </el-table-column>
      <el-table-column v-if="canViewPurPrice && isListColVisible('actualNetSpendWithTax')" label="实际净花费(含税)" width="145" align="right">
        <template #default="{ row }">
          <span class="tabular-nums text-emerald-700">¥{{ formatMoney(row.actualNetSpendWithTax) }}</span>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('status')" label="状态" width="105" align="center">
        <template #default="{ row }">
          <el-tag :type="unifiedStatusMeta(row.status, row.statusLabel, row.statusTag).tagType" size="small">
            {{ unifiedStatusMeta(row.status, row.statusLabel, row.statusTag).label }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('changed')" label="变更" width="90" align="center">
        <template #default="{ row }">
          <el-tooltip
            v-if="row.changed"
            :content="`最近变更单：${row.lastChangeBillNo || '-'}`"
            placement="top"
          >
            <el-tag type="warning" size="small">已变更</el-tag>
          </el-tooltip>
          <span v-else class="text-gray-400">-</span>
        </template>
      </el-table-column>
      <el-table-column label="操作" :width="actionColWidth" fixed="right">
        <template #default="{ row }">
          <div class="erp-row-actions">
            <el-button link type="primary" @click="openDetail(row, 'view')">详情</el-button>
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
      <!-- 下推采购入库弹窗 -->
      <el-dialog v-model="pushDialogVisible" title="下推生成采购入库单" width="460px">
        <el-alert
          v-if="pushOrderRow && Number(pushOrderRow.remainQty || 0) > Number(pushOrderRow.remainStockQty || 0)"
          type="info"
          :closable="false"
          show-icon
          class="mb-3"
          title="本单包含非入库物料，下推入库仅包含需入库物料；非入库物料请使用「下推收料」。"
        />
        <el-form label-width="90px">
          <el-form-item label="源采购订单">
            <el-input :model-value="pushOrderRow?.billNo" disabled />
          </el-form-item>
          <el-form-item label="默认收货仓">
            <el-select v-model="pushForm.warehouseId" filterable clearable placeholder="留空按订单明细/物料默认仓分配" style="width: 100%">
              <el-option v-for="w in warehouses" :key="w.id" :label="w.whName" :value="w.id" />
            </el-select>
          </el-form-item>
          <el-form-item label="入库日期">
            <el-date-picker v-model="pushForm.billDate" type="date" value-format="YYYY-MM-DD" style="width: 100%" />
          </el-form-item>
          <el-form-item label="备注">
            <el-input v-model="pushForm.remark" />
          </el-form-item>
        </el-form>
        <template #footer>
          <el-button @click="pushDialogVisible = false">取消</el-button>
          <el-button type="primary" :loading="pushing" @click="confirmPushReceipt">生成入库单草稿</el-button>
        </template>
      </el-dialog>

      <DocTraceDrawer v-model="traceVisible" bill-type="pur_order" :bill-id="traceBillId" />
      <ImpExpDialog v-model="importVisible" provider-key="pur.order" title="导入采购订单" @imported="refresh" />
    </template>
  </ListPageLayout>
</template>
