<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { ArrowDown, Plus, Refresh, Search } from '@element-plus/icons-vue'
import { hasPerm } from '@/kernel/directives/perm'
import { useTable } from '@/kernel/composables/useTable'
import {
  buildUnifiedStatusOptions,
  DocFormDrawer,
  DocTraceDrawer,
  formatDate,
  ListPageLayout,
  unifiedStatusMeta,
  useColumnConfig,
  useFieldPerm,
  useRowActionColWidth,
  type ColumnDef,
} from '@/erp-kit'
import {
  createShipment,
  deleteShipment,
  deliverShipment,
  dispatchShipment,
  listOrders,
  listPurOrgOptions,
  listReceipts,
  listShipments,
  updateShipment,
  type PurOrder,
  type PurReceipt,
  type PurShipment,
  type PurSupplierOption,
} from '../../api'

const STATUS_OPTIONS = buildUnifiedStatusOptions(
  { approved: '待发运', in_progress: '在途', done: '已签收', voided: '已取消' },
  ['approved', 'in_progress', 'done', 'voided'],
)

const FREIGHT_PAYER_MAP: Record<string, string> = {
  supplier: '供方承担',
  buyer: '我方承担',
}

function formatMoney(v?: string | number | null): string {
  if (v === undefined || v === null || v === '') return '0.00'
  const n = Number(v)
  return Number.isFinite(n) ? n.toLocaleString('zh-CN', { minimumFractionDigits: 2, maximumFractionDigits: 2 }) : String(v)
}

const { canViewPartnerContact, canViewPurPrice } = useFieldPerm()
const suppliers = ref<PurSupplierOption[]>([])
const orders = ref<PurOrder[]>([])
const receipts = ref<PurReceipt[]>([])

const { list: rows, total, loading, page, pageSize, query, load: refresh, search, reset } =
  useTable<PurShipment>(listShipments, { keyword: '', supplierId: '', status: '' })

async function loadRefs() {
  const [orgRes, orderRes, receiptRes] = await Promise.all([
    listPurOrgOptions().catch(() => ({ users: [], depts: [], suppliers: [], taxRates: [], currencies: [] })),
    listOrders({ page: 1, pageSize: 200, docStatus: 'approved' }).catch(() => ({ list: [], total: 0 })),
    listReceipts({ page: 1, pageSize: 200 }).catch(() => ({ list: [], total: 0 })),
  ])
  suppliers.value = orgRes?.suppliers || []
  orders.value = orderRes.list || []
  receipts.value = receiptRes.list || []
}

const filteredOrders = computed(() => {
  if (!form.supplierId) return orders.value
  return orders.value.filter((o) => o.supplierId === form.supplierId)
})

const filteredReceipts = computed(() => {
  if (!form.supplierId) return receipts.value
  return receipts.value.filter((r) => r.supplierId === form.supplierId)
})

const drawerVisible = ref(false)
const drawerMode = ref<'create' | 'edit' | 'view'>('create')
const saving = ref(false)
const editingId = ref('')
const currentDetail = ref<PurShipment | null>(null)

const form = reactive({
  supplierId: '',
  orderIds: [] as string[],
  receiptIds: [] as string[],
  carrier: '',
  trackingNo: '',
  expectedArrivalAt: '' as string | null,
  senderName: '',
  senderPhone: '',
  shippingAddress: '',
  freightAmount: '0',
  freightPayer: 'supplier',
  remark: '',
})

function resetForm() {
  Object.assign(form, {
    supplierId: '',
    orderIds: [],
    receiptIds: [],
    carrier: '',
    trackingNo: '',
    expectedArrivalAt: null,
    senderName: '',
    senderPhone: '',
    shippingAddress: '',
    freightAmount: '0',
    freightPayer: 'supplier',
    remark: '',
  })
}

function fillForm(row: PurShipment) {
  Object.assign(form, {
    supplierId: row.supplierId,
    orderIds: row.orderIds || [],
    receiptIds: row.receiptIds || [],
    carrier: row.carrier || '',
    trackingNo: row.trackingNo || '',
    expectedArrivalAt: row.expectedArrivalAt ? formatDate(row.expectedArrivalAt) : null,
    senderName: row.senderName || '',
    senderPhone: row.senderPhone || '',
    shippingAddress: row.shippingAddress || '',
    freightAmount: row.freightAmount !== undefined && row.freightAmount !== null ? String(row.freightAmount) : '0',
    freightPayer: row.freightPayer || 'supplier',
    remark: row.remark || '',
  })
}

function openCreate() {
  drawerMode.value = 'create'
  editingId.value = ''
  currentDetail.value = null
  resetForm()
  drawerVisible.value = true
}

function openEdit(row: PurShipment) {
  drawerMode.value = 'edit'
  editingId.value = row.id
  currentDetail.value = row
  fillForm(row)
  drawerVisible.value = true
}

function openDetail(row: PurShipment) {
  drawerMode.value = 'view'
  editingId.value = row.id
  currentDetail.value = row
  fillForm(row)
  drawerVisible.value = true
}

async function handleSave() {
  if (!form.supplierId) {
    ElMessage.warning('请选择供应商')
    return
  }
  saving.value = true
  try {
    const payload = {
      supplierId: form.supplierId,
      orderIds: form.orderIds,
      receiptIds: form.receiptIds,
      carrier: form.carrier,
      trackingNo: form.trackingNo,
      expectedArrivalAt: form.expectedArrivalAt ? `${form.expectedArrivalAt}T00:00:00Z` : null,
      senderName: form.senderName,
      senderPhone: form.senderPhone,
      shippingAddress: form.shippingAddress,
      freightAmount: form.freightAmount || '0',
      freightPayer: form.freightPayer || 'supplier',
      remark: form.remark,
    }
    if (drawerMode.value === 'edit' && editingId.value) {
      await updateShipment(editingId.value, payload)
      ElMessage.success('采购发运记录已更新')
    } else {
      await createShipment(payload)
      ElMessage.success('采购发运记录创建成功')
    }
    drawerVisible.value = false
    refresh()
  } finally {
    saving.value = false
  }
}

async function handleDispatch(row: PurShipment) {
  await ElMessageBox.confirm(`确认将采购发运单「${row.shipmentNo}」标记为供应商已发货（在途）？`, '发运确认')
  await dispatchShipment(row.id)
  ElMessage.success('已标记发运在途')
  refresh()
}

async function handleDeliver(row: PurShipment) {
  const { value } = await ElMessageBox.prompt('请输入到货签收回执备注（可选）', '确认到货签收', {
    inputValue: '仓库已清点签收',
  })
  await deliverShipment(row.id, value || '')
  ElMessage.success('已确认签收')
  refresh()
}

async function handleDelete(row: PurShipment) {
  await ElMessageBox.confirm(`确认删除采购发运记录「${row.shipmentNo}」？`, '删除确认', { type: 'warning' })
  await deleteShipment(row.id)
  ElMessage.success('已删除')
  refresh()
}

const traceVisible = ref(false)
const traceBillId = ref('')
function openTrace(row: PurShipment) {
  traceBillId.value = row.id
  traceVisible.value = true
}

const listColumnDefs: ColumnDef[] = [
  { key: 'shipmentNo', label: '发运单号', locked: true },
  { key: 'supplierName', label: '供应商' },
  { key: 'orderNos', label: '关联采购订单' },
  { key: 'receiptNos', label: '关联入库单' },
  { key: 'carrier', label: '承运商' },
  { key: 'trackingNo', label: '运单号' },
  { key: 'expectedArrivalAt', label: '预计到货日' },
  { key: 'freightAmount', label: '运费' },
  { key: 'shipStatus', label: '物流状态' },
  { key: 'shipDate', label: '发运/签收日' },
]

const {
  visibleKeys: listVisibleKeys,
  isVisible: isListColVisible,
  resetColumns: resetListColumns,
} = useColumnConfig('pur.shipment.list', listColumnDefs)

type RowActionKey = 'edit' | 'dispatch' | 'deliver' | 'trace' | 'delete'

interface RowActionItem {
  key: RowActionKey
  label: string
  type?: 'primary' | 'success' | 'warning' | 'danger' | 'info'
  danger?: boolean
  divided?: boolean
}

function getRowActionLayout(row: PurShipment): {
  primary: RowActionItem | null
  inlineExtra: RowActionItem | null
  more: RowActionItem[]
} {
  const candidates: RowActionItem[] = []
  if (row.shipStatus !== 'delivered' && hasPerm('pur:shipment:edit')) {
    candidates.push({ key: 'edit', label: '编辑', type: 'primary' })
  }
  if (row.shipStatus === 'pending' && hasPerm('pur:shipment:dispatch')) {
    candidates.push({ key: 'dispatch', label: '确认发货', type: 'primary' })
  }
  if ((row.shipStatus === 'shipped' || row.shipStatus === 'pending') && hasPerm('pur:shipment:deliver')) {
    candidates.push({ key: 'deliver', label: '到货签收', type: 'success' })
  }
  candidates.push({ key: 'trace', label: '追溯', type: 'primary' })
  if (row.shipStatus === 'pending' && hasPerm('pur:shipment:remove')) {
    candidates.push({ key: 'delete', label: '删除', type: 'danger', danger: true, divided: true })
  }

  const primaryOrder: RowActionKey[] = ['dispatch', 'deliver', 'edit']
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

function rowActionsOf(row: PurShipment) {
  return rowActionMap.value.get(row.id) ?? getRowActionLayout(row)
}

const actionColWidth = useRowActionColWidth(rows, rowActionsOf)

function triggerRowAction(row: PurShipment, key: RowActionKey) {
  switch (key) {
    case 'edit':
      openEdit(row)
      break
    case 'dispatch':
      void handleDispatch(row)
      break
    case 'deliver':
      void handleDeliver(row)
      break
    case 'trace':
      openTrace(row)
      break
    case 'delete':
      void handleDelete(row)
      break
  }
}

function handleMoreCommand(row: PurShipment, cmd: string | number | Record<string, unknown>) {
  triggerRowAction(row, cmd as RowActionKey)
}

onMounted(() => {
  loadRefs()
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
        <el-form-item label="关键词">
          <el-input
            v-model="query.keyword"
            placeholder="发运单/运单号/承运商/采购订单"
            clearable
            style="width: 220px"
            @keyup.enter="search"
          />
        </el-form-item>
        <el-form-item label="供应商">
          <el-select v-model="query.supplierId" clearable filterable placeholder="全部供应商" style="width: 180px">
            <el-option v-for="s in suppliers" :key="s.id" :label="s.supplierName" :value="s.id" />
          </el-select>
        </el-form-item>
        <el-form-item label="状态">
          <el-select v-model="query.status" clearable placeholder="全部" style="width: 120px">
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
      <el-button v-perm="'pur:shipment:add'" type="primary" :icon="Plus" @click="openCreate">新增发运</el-button>
    </template>

    <el-table v-loading="loading" :data="rows" height="100%" border stripe>
      <el-table-column v-if="isListColVisible('shipmentNo')" prop="shipmentNo" label="发运单号" width="170" fixed="left">
        <template #default="{ row }">
          <el-link type="primary" @click="openDetail(row)">{{ row.shipmentNo }}</el-link>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('supplierName')" prop="supplierName" label="供应商" min-width="150" show-overflow-tooltip />
      <el-table-column v-if="isListColVisible('orderNos')" prop="orderNos" label="关联采购订单" min-width="180" show-overflow-tooltip>
        <template #default="{ row }">{{ row.orderNos || '-' }}</template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('receiptNos')" prop="receiptNos" label="关联入库单" min-width="160" show-overflow-tooltip>
        <template #default="{ row }">{{ row.receiptNos || '-' }}</template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('carrier')" prop="carrier" label="承运商" min-width="110" show-overflow-tooltip />
      <el-table-column v-if="isListColVisible('trackingNo')" prop="trackingNo" label="运单号" min-width="140" show-overflow-tooltip />
      <el-table-column v-if="isListColVisible('expectedArrivalAt')" label="预计到货日" width="110">
        <template #default="{ row }">{{ row.expectedArrivalAt ? formatDate(row.expectedArrivalAt) : '-' }}</template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('freightAmount')" label="运费" width="135" align="right">
        <template #default="{ row }">
          <span v-if="canViewPurPrice && row.freightAmount !== null && row.freightAmount !== undefined">
            ¥{{ formatMoney(row.freightAmount) }}
            <span class="ml-1 text-[11px] text-gray-400">({{ FREIGHT_PAYER_MAP[row.freightPayer] || '供方' }})</span>
          </span>
          <span v-else>-</span>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('shipStatus')" label="状态" width="95" align="center">
        <template #default="{ row }">
          <el-tag :type="unifiedStatusMeta(row.status, row.statusLabel, row.statusTag).tagType" size="small">
            {{ unifiedStatusMeta(row.status, row.statusLabel, row.statusTag).label }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('shipDate')" label="发运/签收日" width="115">
        <template #default="{ row }">{{ formatDate(row.deliveredAt || row.shippedAt) }}</template>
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
                    v-for="item in rowActionsOf(row).more"
                    :key="item.key"
                    :command="item.key"
                    :divided="item.divided"
                    :class="item.danger ? '!text-red-500' : ''"
                  >
                    {{ item.label }}
                  </el-dropdown-item>
                </el-dropdown-menu>
              </template>
            </el-dropdown>
          </div>
        </template>
      </el-table-column>
    </el-table>
  </ListPageLayout>

  <DocFormDrawer
    v-model="drawerVisible"
    :title="drawerMode === 'create' ? '新建采购发运' : drawerMode === 'edit' ? '编辑采购发运' : '采购发运详情'"
    :mode="drawerMode"
    size="78%"
    bill-type="pur_shipment"
    :bill-id="editingId"
    :bill-no="currentDetail?.shipmentNo"
    :exec-label="currentDetail ? unifiedStatusMeta(currentDetail.status, currentDetail.statusLabel, currentDetail.statusTag).label : ''"
    :exec-tag-type="currentDetail ? unifiedStatusMeta(currentDetail.status, currentDetail.statusLabel, currentDetail.statusTag).tagType : 'info'"
    detail-tab-label="物流与收发货信息"
  >
    <template #toolbar>
      <template v-if="drawerMode !== 'view'">
        <el-button size="small" type="primary" :loading="saving" @click="handleSave">保存</el-button>
      </template>
      <template v-else-if="currentDetail">
        <el-button
          v-if="currentDetail.shipStatus !== 'delivered' && hasPerm('pur:shipment:edit')"
          size="small"
          type="primary"
          @click="drawerMode = 'edit'"
        >
          编辑
        </el-button>
        <el-button
          v-if="currentDetail.shipStatus === 'pending' && hasPerm('pur:shipment:dispatch')"
          size="small"
          type="primary"
          @click="handleDispatch(currentDetail)"
        >
          确认发货
        </el-button>
        <el-button
          v-if="currentDetail.shipStatus !== 'delivered' && hasPerm('pur:shipment:deliver')"
          size="small"
          type="success"
          @click="handleDeliver(currentDetail)"
        >
          到货签收
        </el-button>
      </template>
    </template>

    <el-form :model="form" :disabled="drawerMode === 'view'" label-width="108px" size="small">
      <div class="grid grid-cols-1 gap-x-4 md:grid-cols-2">
        <el-form-item label="供应商" required>
          <el-select v-model="form.supplierId" filterable placeholder="选择供应商" class="w-full">
            <el-option v-for="s in suppliers" :key="s.id" :label="s.supplierName" :value="s.id" />
          </el-select>
        </el-form-item>
        <el-form-item label="预计到货日">
          <el-date-picker
            v-model="form.expectedArrivalAt"
            type="date"
            value-format="YYYY-MM-DD"
            placeholder="选择预计到货日"
            class="!w-full"
          />
        </el-form-item>

        <el-form-item label="关联采购订单" class="md:col-span-2">
          <el-select
            v-model="form.orderIds"
            multiple
            filterable
            collapse-tags
            collapse-tags-tooltip
            placeholder="可多选采购订单（同一订单支持登记多个物流单号）"
            class="w-full"
          >
            <el-option
              v-for="o in filteredOrders"
              :key="o.id"
              :label="`${o.billNo}${o.supplierName ? ' · ' + o.supplierName : ''}`"
              :value="o.id"
            />
          </el-select>
        </el-form-item>

        <el-form-item label="关联采购入库" class="md:col-span-2">
          <el-select
            v-model="form.receiptIds"
            multiple
            filterable
            collapse-tags
            collapse-tags-tooltip
            placeholder="选填，可关联对应的采购入库单"
            class="w-full"
          >
            <el-option
              v-for="r in filteredReceipts"
              :key="r.id"
              :label="`${r.billNo}${r.supplierName ? ' · ' + r.supplierName : ''}`"
              :value="r.id"
            />
          </el-select>
        </el-form-item>

        <el-form-item label="承运商">
          <el-input v-model="form.carrier" placeholder="如 顺丰 / 德邦 / 专车物流" />
        </el-form-item>
        <el-form-item label="运单号">
          <el-input v-model="form.trackingNo" placeholder="物流运单号 / 快递单号" />
        </el-form-item>

        <el-form-item label="运费(含税)">
          <el-input v-model="form.freightAmount" :disabled="drawerMode === 'view' || !canViewPurPrice" />
        </el-form-item>
        <el-form-item label="运费承担方">
          <el-radio-group v-model="form.freightPayer">
            <el-radio value="supplier">供方承担</el-radio>
            <el-radio value="buyer">我方承担</el-radio>
          </el-radio-group>
        </el-form-item>

        <el-form-item label="供方发货人">
          <el-input v-model="form.senderName" placeholder="选填" />
        </el-form-item>
        <el-form-item label="发货人电话">
          <el-input
            v-model="form.senderPhone"
            :disabled="drawerMode === 'view' || !canViewPartnerContact"
            :placeholder="canViewPartnerContact ? '选填' : '无权查看'"
          />
        </el-form-item>

        <el-form-item label="收货地址" class="md:col-span-2">
          <el-input v-model="form.shippingAddress" placeholder="收货仓库地址或交货地点" />
        </el-form-item>

        <el-form-item v-if="currentDetail?.receiptNote" label="签收回执备注" class="md:col-span-2">
          <el-input :model-value="currentDetail.receiptNote" disabled />
        </el-form-item>

        <el-form-item label="备注" class="md:col-span-2">
          <el-input v-model="form.remark" type="textarea" :rows="2" />
        </el-form-item>
      </div>
    </el-form>
  </DocFormDrawer>

  <DocTraceDrawer v-model="traceVisible" bill-type="pur_shipment" :bill-id="traceBillId" />
</template>
