<script setup lang="ts">
import { computed, onActivated, onMounted, reactive, ref } from 'vue'
import { useRouter } from 'vue-router'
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
} from '../../api'

const STATUS_OPTIONS = buildUnifiedStatusOptions({ done: '已审核' }, ['draft', 'done'])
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
    `确认审核销售出库单「${row.billNo}」？审核将调用库存过账核销锁库并结转实际出库成本。`,
    '审核过账',
  )
  await auditOutbound(row.id)
  ElMessage.success('出库审核过账成功（已核销锁库并结转实际成本）')
  refresh()
}

async function handleUnaudit(row: SalOutbound) {
  await ElMessageBox.confirm(`确认反审核销售出库单「${row.billNo}」？反审核将冲销出库流水。`, '反审核确认')
  await unauditOutbound(row.id)
  ElMessage.success('已反审核并冲销出库流水')
  refresh()
}

function canPushReturn(doc?: SalOutbound | null): boolean {
  return Boolean(doc && doc.docStatus === 'approved' && Number(doc.remainQty || 0) > 0)
}

async function handlePushReturn(row: SalOutbound) {
  const ret = await pushOutboundToReturn(row.id, { returnType: 'good', warehouseId: row.warehouseId })
  ElMessage.success(`已生成销售退货单草稿：${ret.billNo}`)
  refresh()
  router.push({ path: '/sal/return/edit', query: { id: ret.id } })
}

async function handleDelete(row: SalOutbound) {
  await ElMessageBox.confirm(`确认删除草稿销售出库单「${row.billNo}」？`, '删除确认', { type: 'warning' })
  await deleteOutbound(row.id)
  ElMessage.success('已删除')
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
  shipForm.remark = `关联出库单 ${row.billNo}`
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
    ElMessage.success('发运单已创建并关联')
    shipDialogVisible.value = false
  } finally {
    shipSaving.value = false
  }
}

useBillNoQuery(query, search)

const allListColumns: ColumnDef[] = [
  { key: 'billNo', label: '出库单号', locked: true },
  { key: 'billDate', label: '出库日期' },
  { key: 'customerName', label: '客户' },
  { key: 'warehouseName', label: '发货仓库' },
  { key: 'totalQty', label: '数量' },
  { key: 'totalAmountWithTax', label: '含税总额' },
  { key: 'totalCostAmount', label: '结转成本(未税)' },
  { key: 'actualProfit', label: '实际毛利(未税)' },
  { key: 'docStatus', label: '审批状态' },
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
    candidates.push({ key: 'edit', label: '编辑', type: 'primary' })
  }
  if (row.docStatus === 'draft' && hasPerm('sal:outbound:audit')) {
    candidates.push({ key: 'audit', label: '审核过账', type: 'success' })
  }
  if (row.docStatus === 'approved' && hasPerm('sal:shipment:add')) {
    candidates.push({ key: 'shipment', label: '创建发运', type: 'primary' })
  }
  if (canPushReturn(row) && hasPerm('sal:outbound:push')) {
    candidates.push({ key: 'pushReturn', label: '下推退货', type: 'success' })
  }
  if (row.docStatus === 'approved' && hasPerm('sal:outbound:unaudit')) {
    candidates.push({ key: 'unaudit', label: '反审核', type: 'warning' })
  }
  candidates.push({ key: 'trace', label: '追溯', type: 'primary' })
  if (row.docStatus === 'draft' && hasPerm('sal:outbound:remove')) {
    candidates.push({ key: 'delete', label: '删除', type: 'danger', danger: true, divided: true })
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
        <el-form-item label="出库单号">
          <el-input v-model="query.billNo" placeholder="SOT 单号" clearable style="width: 170px" @keyup.enter="search" />
        </el-form-item>
        <el-form-item label="客户">
          <el-select v-model="query.customerId" clearable filterable placeholder="全部" style="width: 170px">
            <el-option v-for="c in customers" :key="c.id" :label="c.customerName" :value="c.id" />
          </el-select>
        </el-form-item>
        <el-form-item label="仓库">
          <el-select v-model="query.warehouseId" clearable filterable placeholder="全部" style="width: 150px">
            <el-option v-for="w in warehouses" :key="w.id" :label="w.whName" :value="w.id" />
          </el-select>
        </el-form-item>
        <el-form-item label="状态">
          <el-select v-model="query.status" clearable placeholder="全部" style="width: 110px">
            <el-option v-for="o in STATUS_OPTIONS" :key="o.value" :label="o.label" :value="o.value" />
          </el-select>
        </el-form-item>
        <el-form-item>
          <el-button type="primary" :icon="Search" @click="search">查询</el-button>
          <el-button :icon="Refresh" @click="reset">重置</el-button>
        </el-form-item>
      </el-form>
    </template>

    <template #toolbar>
      <el-button v-perm="'sal:outbound:add'" type="primary" :icon="Plus" @click="openCreate">新建销售出库</el-button>
    </template>

    <el-table v-loading="loading" :data="rows" height="100%" border stripe>
      <el-table-column v-if="isListColVisible('billNo')" prop="billNo" label="出库单号" width="170" fixed="left">
        <template #default="{ row }">
          <el-link type="primary" @click="openDetail(row)">{{ row.billNo }}</el-link>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('billDate')" label="出库日期" width="105">
        <template #default="{ row }">{{ formatDate(row.billDate) }}</template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('customerName')" prop="customerName" label="客户" min-width="160" show-overflow-tooltip />
      <el-table-column v-if="isListColVisible('warehouseName')" prop="warehouseName" label="发货仓库" min-width="130" show-overflow-tooltip />
      <el-table-column v-if="isListColVisible('totalQty')" label="数量" width="90" align="right">
        <template #default="{ row }">{{ formatQty(row.totalQty) }}</template>
      </el-table-column>
      <el-table-column v-if="canViewSalPrice && isListColVisible('totalAmountWithTax')" label="含税总额" width="130" align="right">
        <template #default="{ row }"><span class="font-medium tabular-nums">¥{{ formatMoney(row.totalAmountWithTax) }}</span></template>
      </el-table-column>
      <el-table-column v-if="canViewInvCost && isListColVisible('totalCostAmount')" label="结转成本" width="120" align="right">
        <template #default="{ row }">{{ formatMoney(row.totalCostAmount) }}</template>
      </el-table-column>
      <el-table-column v-if="canViewMargin && isListColVisible('actualProfit')" label="实际毛利(未税)" min-width="150" align="right">
        <template #default="{ row }">
          <div class="tabular-nums text-emerald-700">¥{{ formatMoney(row.actualProfit) }}</div>
          <div class="text-xs text-gray-500">{{ Number(row.actualMarginRate || 0).toFixed(2) }}%</div>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('docStatus')" label="状态" width="95" align="center">
        <template #default="{ row }">
          <el-tag :type="unifiedStatusMeta(row.status, row.statusLabel, row.statusTag).tagType" size="small">
            {{ unifiedStatusMeta(row.status, row.statusLabel, row.statusTag).label }}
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
      <el-dialog v-model="shipDialogVisible" title="快捷创建发运单" width="520px" destroy-on-close>
        <el-form :model="shipForm" label-width="90px">
          <el-form-item label="承运商"><el-input v-model="shipForm.carrier" placeholder="如：顺丰 / 德邦 / 自提" /></el-form-item>
          <el-form-item label="运单号"><el-input v-model="shipForm.trackingNo" placeholder="物流单号" /></el-form-item>
          <el-form-item label="收货人"><el-input v-model="shipForm.receiverName" /></el-form-item>
          <el-form-item label="联系电话"><el-input v-model="shipForm.receiverPhone" /></el-form-item>
          <el-form-item label="收货地址"><el-input v-model="shipForm.shippingAddress" /></el-form-item>
          <el-form-item label="运费"><el-input v-model="shipForm.freightAmount" /></el-form-item>
          <el-form-item label="备注"><el-input v-model="shipForm.remark" /></el-form-item>
        </el-form>
        <template #footer>
          <el-button @click="shipDialogVisible = false">取消</el-button>
          <el-button type="primary" :loading="shipSaving" @click="submitQuickShipment">创建发运单</el-button>
        </template>
      </el-dialog>

      <DocTraceDrawer v-model="traceVisible" bill-type="sal_outbound" :bill-id="traceBillId" />
    </template>
  </ListPageLayout>
</template>
