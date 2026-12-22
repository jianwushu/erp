<script setup lang="ts">
import { computed, onActivated, onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import { ArrowDown, Plus, Refresh, Search } from '@element-plus/icons-vue'
import { hasPerm } from '@/kernel/directives/perm'
import { useTable } from '@/kernel/composables/useTable'
import {
  buildUnifiedStatusOptions,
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
  deleteShipment,
  deliverShipment,
  dispatchShipment,
  listPurOrgOptions,
  listShipments,
  type PurShipment,
  type PurSupplierOption,
} from '../../api'

const router = useRouter()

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

const { canViewPurPrice } = useFieldPerm()
const suppliers = ref<PurSupplierOption[]>([])

const { list: rows, total, loading, page, pageSize, query, load: refresh, search, reset } =
  useTable<PurShipment>(listShipments, { keyword: '', supplierId: '', status: '' })

async function loadRefs() {
  const orgRes = await listPurOrgOptions().catch(() => ({ users: [], depts: [], suppliers: [], taxRates: [], currencies: [] }))
  suppliers.value = orgRes?.suppliers || []
}

function openCreate() {
  router.push('/logistics/pur-shipment/edit')
}

function openEdit(row: PurShipment) {
  router.push({ path: '/logistics/pur-shipment/edit', query: { id: row.id } })
}

function openDetail(row: PurShipment) {
  router.push({ path: '/logistics/pur-shipment/edit', query: { id: row.id, mode: 'view' } })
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
  { key: 'freightAmount', label: '运费', perm: 'erp:field:pur_price' },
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
      <el-table-column v-if="canViewPurPrice && isListColVisible('freightAmount')" label="运费" width="135" align="right">
        <template #default="{ row }">
          <span v-if="row.freightAmount !== null && row.freightAmount !== undefined">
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

    <template #extra>
      <DocTraceDrawer v-model="traceVisible" bill-type="pur_shipment" :bill-id="traceBillId" />
    </template>
  </ListPageLayout>
</template>
