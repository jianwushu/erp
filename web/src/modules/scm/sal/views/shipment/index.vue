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
  formatDate,
  formatMoney,
  listOutbounds,
  listSalOrgOptions,
  listShipments,
  updateShipment,
  type SalCustomerOption,
  type SalOutbound,
  type SalShipment,
} from '../../api'

const STATUS_OPTIONS = buildUnifiedStatusOptions({ approved: '待发运', in_progress: '在途', done: '已签收', voided: '已取消' }, ['approved', 'in_progress', 'done', 'voided'])
const { canViewPartnerContact } = useFieldPerm()
const customers = ref<SalCustomerOption[]>([])
const outbounds = ref<SalOutbound[]>([])

const { list: rows, total, loading, page, pageSize, query, load: refresh, search, reset } =
  useTable<SalShipment>(listShipments, { keyword: '', customerId: '', status: '' })

async function loadRefs() {
  const [orgRes, obRes] = await Promise.all([
    listSalOrgOptions().catch(() => ({ users: [], depts: [], customers: [], taxRates: [], currencies: [], paymentTerms: [] })),
    listOutbounds({ page: 1, pageSize: 200, status: 'done' }),
  ])
  customers.value = orgRes?.customers || []
  outbounds.value = obRes.list || []
}

const drawerVisible = ref(false)
const drawerMode = ref<'create' | 'edit' | 'view'>('create')
const saving = ref(false)
const editingId = ref('')
const currentDetail = ref<SalShipment | null>(null)

const form = reactive({
  customerId: '',
  outboundIds: [] as string[],
  carrier: '',
  trackingNo: '',
  receiverName: '',
  receiverPhone: '',
  shippingAddress: '',
  freightAmount: '0',
  remark: '',
})

function openCreate() {
  drawerMode.value = 'create'
  editingId.value = ''
  currentDetail.value = null
  Object.assign(form, {
    customerId: '',
    outboundIds: [],
    carrier: '',
    trackingNo: '',
    receiverName: '',
    receiverPhone: '',
    shippingAddress: '',
    freightAmount: '0',
    remark: '',
  })
  drawerVisible.value = true
}

function openEdit(row: SalShipment) {
  drawerMode.value = 'edit'
  editingId.value = row.id
  currentDetail.value = row
  Object.assign(form, {
    customerId: row.customerId,
    outboundIds: row.outboundIds || [],
    carrier: row.carrier || '',
    trackingNo: row.trackingNo || '',
    receiverName: row.receiverName || '',
    receiverPhone: row.receiverPhone || '',
    shippingAddress: row.shippingAddress || '',
    freightAmount: String(row.freightAmount || '0'),
    remark: row.remark || '',
  })
  drawerVisible.value = true
}

function openDetail(row: SalShipment) {
  drawerMode.value = 'view'
  editingId.value = row.id
  currentDetail.value = row
  Object.assign(form, {
    customerId: row.customerId,
    outboundIds: row.outboundIds || [],
    carrier: row.carrier || '',
    trackingNo: row.trackingNo || '',
    receiverName: row.receiverName || '',
    receiverPhone: row.receiverPhone || '',
    shippingAddress: row.shippingAddress || '',
    freightAmount: String(row.freightAmount || '0'),
    remark: row.remark || '',
  })
  drawerVisible.value = true
}

async function handleSave() {
  if (!form.customerId) {
    ElMessage.warning('请选择客户')
    return
  }
  saving.value = true
  try {
    if (drawerMode.value === 'edit' && editingId.value) {
      await updateShipment(editingId.value, form)
      ElMessage.success('发运记录已更新')
    } else {
      await createShipment(form)
      ElMessage.success('发运记录创建成功')
    }
    drawerVisible.value = false
    refresh()
  } finally {
    saving.value = false
  }
}

async function handleDispatch(row: SalShipment) {
  await ElMessageBox.confirm(`确认发运单「${row.shipmentNo}」标记发货在途？`, '发运确认')
  await dispatchShipment(row.id)
  ElMessage.success('已标记发运在途')
  refresh()
}

async function handleDeliver(row: SalShipment) {
  const { value } = await ElMessageBox.prompt('请输入签收回执备注（可选）', '确认签收', { inputValue: '客户已正常签收' })
  await deliverShipment(row.id, value || '')
  ElMessage.success('已签收')
  refresh()
}

async function handleDelete(row: SalShipment) {
  await ElMessageBox.confirm(`确认删除发运记录「${row.shipmentNo}」？`, '删除确认', { type: 'warning' })
  await deleteShipment(row.id)
  ElMessage.success('已删除')
  refresh()
}

const traceVisible = ref(false)
const traceBillId = ref('')
function openTrace(row: SalShipment) {
  traceBillId.value = row.id
  traceVisible.value = true
}

const listColumnDefs: ColumnDef[] = [
  { key: 'shipmentNo', label: '发运单号', locked: true },
  { key: 'customerName', label: '客户' },
  { key: 'outboundNos', label: '关联出库单' },
  { key: 'carrier', label: '承运商' },
  { key: 'trackingNo', label: '运单号' },
  { key: 'freightAmount', label: '运费(含税)' },
  { key: 'shipStatus', label: '物流状态' },
  { key: 'shipDate', label: '发运/签收日' },
]

const {
  visibleKeys: listVisibleKeys,
  isVisible: isListColVisible,
  resetColumns: resetListColumns,
} = useColumnConfig('sal.shipment.list', listColumnDefs)

type RowActionKey = 'edit' | 'dispatch' | 'deliver' | 'trace' | 'delete'

interface RowActionItem {
  key: RowActionKey
  label: string
  type?: 'primary' | 'success' | 'warning' | 'danger' | 'info'
  danger?: boolean
  divided?: boolean
}

function getRowActionLayout(row: SalShipment): {
  primary: RowActionItem | null
  inlineExtra: RowActionItem | null
  more: RowActionItem[]
} {
  const candidates: RowActionItem[] = []
  if (row.shipStatus !== 'delivered' && hasPerm('sal:shipment:edit')) {
    candidates.push({ key: 'edit', label: '编辑', type: 'primary' })
  }
  if (row.shipStatus === 'pending' && hasPerm('sal:shipment:deliver')) {
    candidates.push({ key: 'dispatch', label: '发货', type: 'primary' })
  }
  if (row.shipStatus === 'shipped' && hasPerm('sal:shipment:deliver')) {
    candidates.push({ key: 'deliver', label: '签收', type: 'success' })
  }
  candidates.push({ key: 'trace', label: '追溯', type: 'primary' })
  if (row.shipStatus === 'pending' && hasPerm('sal:shipment:remove')) {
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

function rowActionsOf(row: SalShipment) {
  return rowActionMap.value.get(row.id) ?? getRowActionLayout(row)
}

const actionColWidth = useRowActionColWidth(rows, rowActionsOf)

function triggerRowAction(row: SalShipment, key: RowActionKey) {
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

function handleMoreCommand(row: SalShipment, cmd: string | number | Record<string, unknown>) {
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
          <el-input v-model="query.keyword" placeholder="发运单/运单号/承运商" clearable style="width: 200px" @keyup.enter="search" />
        </el-form-item>
        <el-form-item label="客户">
          <el-select v-model="query.customerId" clearable filterable placeholder="全部客户" style="width: 170px">
            <el-option v-for="c in customers" :key="c.id" :label="c.customerName" :value="c.id" />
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
      <el-button v-perm="'sal:shipment:add'" type="primary" :icon="Plus" @click="openCreate">新增发运</el-button>
    </template>

    <el-table v-loading="loading" :data="rows" height="100%" border stripe>
      <el-table-column v-if="isListColVisible('shipmentNo')" prop="shipmentNo" label="发运单号" width="170" fixed="left">
        <template #default="{ row }">
          <el-link type="primary" @click="openDetail(row)">{{ row.shipmentNo }}</el-link>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('customerName')" prop="customerName" label="客户" min-width="150" show-overflow-tooltip />
      <el-table-column v-if="isListColVisible('outboundNos')" prop="outboundNos" label="关联出库单" min-width="180" show-overflow-tooltip />
      <el-table-column v-if="isListColVisible('carrier')" prop="carrier" label="承运商" min-width="110" show-overflow-tooltip />
      <el-table-column v-if="isListColVisible('trackingNo')" prop="trackingNo" label="运单号" min-width="140" show-overflow-tooltip />
      <el-table-column v-if="isListColVisible('freightAmount')" label="运费(含税)" width="100" align="right">
        <template #default="{ row }">¥{{ formatMoney(row.freightAmount) }}</template>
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
    <DocFormDrawer
      v-model="drawerVisible"
      title="发运记录"
      :mode="drawerMode"
      :loading="false"
      bill-type="sal_shipment"
      :bill-id="currentDetail?.id || ''"
      :bill-no="currentDetail?.shipmentNo || ''"
      size="720px"
    >
      <template #toolbar>
        <template v-if="drawerMode !== 'view'">
          <el-button size="small" type="primary" :loading="saving" @click="handleSave">保存</el-button>
        </template>
        <template v-else-if="currentDetail">
          <el-button v-if="currentDetail.shipStatus !== 'delivered'" v-perm="'sal:shipment:edit'" size="small" type="primary" plain @click="drawerMode = 'edit'">编辑</el-button>
          <el-button v-if="currentDetail.shipStatus === 'pending'" v-perm="'sal:shipment:deliver'" size="small" type="primary" @click="handleDispatch(currentDetail)">标记发货</el-button>
          <el-button v-if="currentDetail.shipStatus === 'shipped'" v-perm="'sal:shipment:deliver'" size="small" type="success" @click="handleDeliver(currentDetail)">确认签收</el-button>
        </template>
      </template>

      <template #header>
        <el-form :model="form" label-width="84px" size="small" :disabled="drawerMode === 'view'">
          <div class="grid grid-cols-1 gap-x-4 md:grid-cols-2">
            <el-form-item label="客户" required>
              <el-select v-model="form.customerId" filterable style="width: 100%">
                <el-option v-for="c in customers" :key="c.id" :label="c.customerName" :value="c.id" />
              </el-select>
            </el-form-item>
            <el-form-item label="物流状态">
              <el-tag v-if="currentDetail" :type="unifiedStatusMeta(currentDetail.status, currentDetail.statusLabel, currentDetail.statusTag).tagType" size="small">
                {{ unifiedStatusMeta(currentDetail.status, currentDetail.statusLabel, currentDetail.statusTag).label }}
              </el-tag>
              <span v-else class="text-xs text-gray-400">保存后为待发运</span>
            </el-form-item>
            <el-form-item label="关联出库单" class="md:col-span-2">
              <el-select v-model="form.outboundIds" multiple filterable placeholder="选择已审核销售出库单（支持分批发货）" style="width: 100%">
                <el-option v-for="ob in outbounds" :key="ob.id" :label="`${ob.billNo} (${ob.customerName || ''})`" :value="ob.id" />
              </el-select>
            </el-form-item>
            <el-form-item label="承运商"><el-input v-model="form.carrier" placeholder="如：顺丰 / 德邦 / 自提" /></el-form-item>
            <el-form-item label="运单号"><el-input v-model="form.trackingNo" placeholder="物流单号" /></el-form-item>
            <el-form-item label="收货人"><el-input v-model="form.receiverName" /></el-form-item>
            <el-form-item v-if="canViewPartnerContact || drawerMode !== 'view'" label="联系电话"><el-input v-model="form.receiverPhone" /></el-form-item>
            <el-form-item label="运费(含税)"><el-input v-model="form.freightAmount" /></el-form-item>
            <el-form-item label="收货地址"><el-input v-model="form.shippingAddress" /></el-form-item>
            <el-form-item label="备注" class="md:col-span-2"><el-input v-model="form.remark" type="textarea" :rows="2" /></el-form-item>
            <template v-if="drawerMode === 'view' && currentDetail">
              <el-form-item label="发货时间"><span class="text-xs">{{ formatDate(currentDetail.shippedAt) }}</span></el-form-item>
              <el-form-item label="签收时间"><span class="text-xs">{{ formatDate(currentDetail.deliveredAt) }}</span></el-form-item>
              <el-form-item label="签收回执" class="md:col-span-2"><span class="text-xs">{{ currentDetail.receiptNote || '-' }}</span></el-form-item>
            </template>
          </div>
        </el-form>
      </template>
    </DocFormDrawer>

    <DocTraceDrawer v-model="traceVisible" bill-type="sal_shipment" :bill-id="traceBillId" />
    </template>
  </ListPageLayout>
</template>
