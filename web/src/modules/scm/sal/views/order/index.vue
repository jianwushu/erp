<script setup lang="ts">
import { computed, onActivated, onMounted, reactive, ref } from 'vue'
import { useRouter } from 'vue-router'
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
} from '../../api'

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
    candidates.push({ key: 'edit', label: '编辑', type: 'primary' })
  }
  if (editable && hasPerm('sal:order:submit')) {
    candidates.push({ key: 'submit', label: '提交审批', type: 'primary' })
  }
  if (canPushOutbound(row) && hasPerm('sal:order:push')) {
    candidates.push({ key: 'push', label: '下推出库', type: 'primary' })
  }
  if (canContinueOrder(row) && hasPerm('sal:order_change:add')) {
    candidates.push({ key: 'change', label: '发起变更', type: 'warning' })
  }
  if (row.status === 'approved' && hasPerm('sal:order:unaudit')) {
    candidates.push({ key: 'unaudit', label: '反审核', type: 'warning' })
  }
  if (canContinueOrder(row) && hasPerm('sal:order:close')) {
    candidates.push({ key: 'close', label: '关闭', type: 'info' })
  }
  if (row.status === 'closed' && hasPerm('sal:order:reopen')) {
    candidates.push({ key: 'reopen', label: '反关闭', type: 'primary' })
  }
  candidates.push({ key: 'trace', label: '追溯', type: 'primary' })
  if (row.status === 'draft' && hasPerm('sal:order:remove')) {
    candidates.push({ key: 'delete', label: '删除', type: 'danger', danger: true, divided: true })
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
    `确认提交销售订单「${row.billNo}」审批？提交后将按审批流规则流转给对应审批人。`,
    '提交审批',
  )
  const res = await submitOrder(row.id)
  ElMessage.success(res.docStatus === 'pending' ? '已提交审批，等待审批人处理' : '无审批流，已直接审核通过')
  refresh()
}

async function handleUnaudit(row: SalOrder) {
  await ElMessageBox.confirm(`确认反审核销售订单「${row.billNo}」？反审核将释放全部锁库。`, '反审核确认')
  await unauditOrder(row.id)
  ElMessage.success('已反审核')
  refresh()
}

async function handleClose(row: SalOrder) {
  const { value } = await ElMessageBox.prompt('请输入关闭原因（选填）', `关闭销售订单 ${row.billNo}`, {
    inputPlaceholder: '例如：客户取消剩余交货',
  })
  await closeOrder(row.id, value || '')
  ElMessage.success('订单已关闭')
  refresh()
}

async function handleReopen(row: SalOrder) {
  await reopenOrder(row.id)
  ElMessage.success('订单已重新打开')
  refresh()
}

async function handleDelete(row: SalOrder) {
  await ElMessageBox.confirm(`确认删除草稿销售订单「${row.billNo}」？`, '删除确认', { type: 'warning' })
  await deleteOrder(row.id)
  ElMessage.success('已删除')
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
  pushForm.remark = `由销售订单 ${row.billNo} 下推出库`
  pushDialogVisible.value = true
}

async function confirmPushOutbound() {
  if (!pushOrderRow.value) return
  if (!pushForm.warehouseId) {
    ElMessage.warning('请选择发货仓库')
    return
  }
  pushing.value = true
  try {
    const ob = await pushOrderToOutbound(pushOrderRow.value.id, pushForm.warehouseId)
    ElMessage.success(`已生成销售出库单草稿：${ob.billNo}`)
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
  ElMessage.success('导出任务已完成')
}

const allOrderListColumns: ColumnDef[] = [
  { key: 'billNo', label: '订单号', locked: true },
  { key: 'billDate', label: '订单日期' },
  { key: 'customerName', label: '客户' },
  { key: 'deptName', label: '销售部门' },
  { key: 'warehouseName', label: '发货仓' },
  { key: 'currencyCode', label: '币种' },
  { key: 'totalQty', label: '总数量' },
  { key: 'totalAmountWithTax', label: '含税总额' },
  { key: 'profit', label: '预估 / 实际毛利(未税)' },
  { key: 'risk', label: '风控' },
  { key: 'status', label: '状态' },
  { key: 'changed', label: '变更' },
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
        <el-form-item label="订单号">
          <el-input v-model="query.billNo" placeholder="SO..." clearable style="width: 170px" @keyup.enter="search" />
        </el-form-item>
        <el-form-item label="客户">
          <el-select v-model="query.customerId" placeholder="全部客户" clearable filterable style="width: 180px">
            <el-option v-for="c in customers" :key="c.id" :label="c.customerName" :value="c.id" />
          </el-select>
        </el-form-item>
        <el-form-item label="销售部门">
          <el-select v-model="query.deptId" placeholder="全部部门" clearable filterable style="width: 145px">
            <el-option v-for="d in orgDepts" :key="d.id" :label="d.name" :value="d.id" />
          </el-select>
        </el-form-item>
        <el-form-item label="销售员">
          <el-select v-model="query.ownerId" placeholder="全部销售员" clearable filterable style="width: 145px">
            <el-option v-for="u in orgUsers" :key="u.id" :label="u.nickname || u.username" :value="u.id" />
          </el-select>
        </el-form-item>
        <el-form-item label="状态">
          <el-select v-model="query.status" placeholder="全部" clearable style="width: 130px">
            <el-option v-for="o in UNIFIED_STATUS_OPTIONS" :key="o.value" :label="o.label" :value="o.value" />
          </el-select>
        </el-form-item>
        <el-form-item>
          <el-button type="primary" :icon="Search" @click="search">查询</el-button>
          <el-button :icon="Refresh" @click="reset">重置</el-button>
        </el-form-item>
      </el-form>
    </template>

    <template #toolbar>
      <el-button v-perm="'sal:order:add'" type="primary" :icon="Plus" @click="openCreate">新建销售订单</el-button>
      <el-button v-perm="'sal:order:import'" :icon="Upload" @click="importVisible = true">导入</el-button>
      <el-button v-perm="'sal:order:export'" :icon="Download" @click="handleExport">导出</el-button>
    </template>

    <el-table v-loading="loading" :data="rows" height="100%" border stripe>
      <el-table-column v-if="isListColVisible('billNo')" prop="billNo" label="订单号" width="170" fixed="left">
        <template #default="{ row }">
          <el-link type="primary" @click="openDetail(row)">{{ row.billNo }}</el-link>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('billDate')" label="订单日期" width="110">
        <template #default="{ row }">{{ formatDate(row.billDate) }}</template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('customerName')" prop="customerName" label="客户" min-width="160" show-overflow-tooltip />
      <el-table-column v-if="isListColVisible('deptName')" prop="deptName" label="销售部门" min-width="120" show-overflow-tooltip>
        <template #default="{ row }">{{ row.deptName || '-' }}</template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('warehouseName')" prop="warehouseName" label="发货仓" min-width="120" show-overflow-tooltip>
        <template #default="{ row }">{{ row.warehouseName || '-' }}</template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('currencyCode')" prop="currencyCode" label="币种" width="70" align="center" />
      <el-table-column v-if="isListColVisible('totalQty')" label="总数量" width="95" align="right">
        <template #default="{ row }">{{ formatQty(row.totalQty) }}</template>
      </el-table-column>
      <el-table-column v-if="canViewSalPrice && isListColVisible('totalAmountWithTax')" label="含税总额" width="135" align="right">
        <template #default="{ row }">
          <span class="font-medium tabular-nums">¥{{ formatMoney(row.totalAmountWithTax) }}</span>
        </template>
      </el-table-column>
      <el-table-column v-if="canViewMargin && isListColVisible('profit')" label="预估 / 实际毛利(未税)" width="185" align="right">
        <template #default="{ row }">
          <div class="tabular-nums">预: ¥{{ formatMoney(row.estProfit) }} ({{ Number(row.estMarginRate || 0).toFixed(1) }}%)</div>
          <div class="text-xs tabular-nums text-emerald-700">实: ¥{{ formatMoney(row.actualNetProfit) }}</div>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('risk')" label="风控" width="150">
        <template #default="{ row }">
          <el-tag v-if="row.creditExceeded" type="danger" size="small" class="mr-1">超信用</el-tag>
          <el-tag v-if="row.belowFloorPrice" type="danger" size="small" class="mr-1">破底价</el-tag>
          <el-tag v-if="row.lowMargin" type="warning" size="small" class="mr-1">低毛利</el-tag>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('status')" label="状态" width="105" align="center">
        <template #default="{ row }">
          <el-tag :type="unifiedStatusMeta(row.status, row.statusLabel, row.statusTag).tagType" size="small">
            {{ unifiedStatusMeta(row.status, row.statusLabel, row.statusTag).label }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('changed')" label="变更" width="95" align="center">
        <template #default="{ row }">
          <el-tooltip v-if="row.changed" :content="`最近变更单：${row.lastChangeBillNo || '-'}`" placement="top">
            <el-tag type="warning" size="small">已变更</el-tag>
          </el-tooltip>
          <span v-else class="text-gray-400">-</span>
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
      <el-dialog v-model="pushDialogVisible" title="下推生成销售出库单" width="460px">
        <el-form label-width="90px">
          <el-form-item label="源销售订单">
            <el-input :model-value="pushOrderRow?.billNo" disabled />
          </el-form-item>
          <el-form-item label="发货仓库" required>
            <el-select v-model="pushForm.warehouseId" filterable style="width: 100%">
              <el-option v-for="w in warehouses" :key="w.id" :label="w.whName" :value="w.id" />
            </el-select>
          </el-form-item>
          <el-form-item label="备注">
            <el-input v-model="pushForm.remark" disabled />
          </el-form-item>
        </el-form>
        <template #footer>
          <el-button @click="pushDialogVisible = false">取消</el-button>
          <el-button type="primary" :loading="pushing" @click="confirmPushOutbound">生成出库单草稿</el-button>
        </template>
      </el-dialog>

      <DocTraceDrawer v-model="traceVisible" bill-type="sal_order" :bill-id="traceBillId" />
      <ImpExpDialog v-model="importVisible" provider-key="sal.order" title="导入销售订单" @imported="refresh" />
    </template>
  </ListPageLayout>
</template>
