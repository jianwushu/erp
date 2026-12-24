<script setup lang="ts">
import { computed, onActivated, onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { ElMessage, ElMessageBox } from 'element-plus'
import { ArrowDown, Plus, Refresh, Search } from '@element-plus/icons-vue'
import { hasPerm } from '@/kernel/directives/perm'
import { useTable } from '@/kernel/composables/useTable'
import {
  buildUnifiedStatusOptions,
  DocTraceDrawer,
  ERP_FIELD_PERMS,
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
  formatDate,
  formatMoney,
  listSalOrgOptions,
  listShipments,
  type SalCustomerOption,
  type SalShipment,
} from '@/modules/scm/sal/api'

const { t } = useI18n()
const router = useRouter()
const STATUS_OPTIONS = computed(() =>
  buildUnifiedStatusOptions(
    {
      approved: t('sal.shipment.statusPending'),
      in_progress: t('sal.shipment.statusShipped'),
      done: t('sal.shipment.statusDelivered'),
      voided: t('sal.shipment.statusCancelled'),
    },
    ['approved', 'in_progress', 'done', 'voided'],
  ),
)
const customers = ref<SalCustomerOption[]>([])

const { list: rows, total, loading, page, pageSize, query, load: refresh, search, reset } =
  useTable<SalShipment>(listShipments, { keyword: '', customerId: '', status: '' })

async function loadRefs() {
  const orgRes = await listSalOrgOptions().catch(() => ({ users: [], depts: [], customers: [], taxRates: [], currencies: [], paymentTerms: [] }))
  customers.value = orgRes?.customers || []
}

function openDetail(row: SalShipment) {
  router.push({ path: '/logistics/sal-shipment/edit', query: { id: row.id, mode: 'view' } })
}

function openCreate() {
  router.push('/logistics/sal-shipment/edit')
}

function goEdit(row: SalShipment) {
  router.push({ path: '/logistics/sal-shipment/edit', query: { id: row.id } })
}

async function handleDispatch(row: SalShipment) {
  await ElMessageBox.confirm(t('sal.shipment.dispatchConfirm', { shipmentNo: row.shipmentNo }), t('sal.shipment.dispatchConfirmTitle'))
  await dispatchShipment(row.id)
  ElMessage.success(t('sal.shipment.dispatchedMsg'))
  refresh()
}

async function handleDeliver(row: SalShipment) {
  const { value } = await ElMessageBox.prompt(t('sal.shipment.deliverPromptMsg'), t('sal.shipment.actionConfirmDeliver'), { inputValue: t('sal.shipment.deliverDefaultNote') })
  await deliverShipment(row.id, value || '')
  ElMessage.success(t('sal.shipment.deliveredMsg'))
  refresh()
}

async function handleDelete(row: SalShipment) {
  await ElMessageBox.confirm(t('sal.shipment.deleteConfirm', { shipmentNo: row.shipmentNo }), t('sal.common.confirmDeleteTitle'), { type: 'warning' })
  await deleteShipment(row.id)
  ElMessage.success(t('sal.common.deletedMsg'))
  refresh()
}

const traceVisible = ref(false)
const traceBillId = ref('')
function openTrace(row: SalShipment) {
  traceBillId.value = row.id
  traceVisible.value = true
}

const { canViewSalPrice } = useFieldPerm()

const listColumnDefs: ColumnDef[] = [
  { key: 'shipmentNo', get label() { return t('sal.shipment.colShipmentNo') }, locked: true },
  { key: 'customerName', get label() { return t('sal.common.customer') } },
  { key: 'outboundNos', get label() { return t('sal.shipment.colOutboundNos') } },
  { key: 'carrier', get label() { return t('sal.shipment.colCarrier') } },
  { key: 'trackingNo', get label() { return t('sal.shipment.colTrackingNo') } },
  { key: 'freightAmount', get label() { return t('sal.shipment.colFreight') }, perm: ERP_FIELD_PERMS.SAL_PRICE },
  { key: 'shipStatus', get label() { return t('sal.shipment.colShipStatus') } },
  { key: 'shipDate', get label() { return t('sal.shipment.colShipDate') } },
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
    candidates.push({ key: 'edit', label: t('sal.common.edit'), type: 'primary' })
  }
  if (row.shipStatus === 'pending' && hasPerm('sal:shipment:deliver')) {
    candidates.push({ key: 'dispatch', label: t('sal.shipment.actionDispatch'), type: 'primary' })
  }
  if (row.shipStatus === 'shipped' && hasPerm('sal:shipment:deliver')) {
    candidates.push({ key: 'deliver', label: t('sal.shipment.actionDeliver'), type: 'success' })
  }
  candidates.push({ key: 'trace', label: t('sal.common.trace'), type: 'primary' })
  if (row.shipStatus === 'pending' && hasPerm('sal:shipment:remove')) {
    candidates.push({ key: 'delete', label: t('sal.common.delete'), type: 'danger', danger: true, divided: true })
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
      goEdit(row)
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

let firstActivation = true
onMounted(() => {
  loadRefs()
  refresh()
})

// 从专属编辑页保存返回或切回列表页签时刷新列表（首次激活跳过）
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
        <el-form-item :label="t('sal.shipment.keyword')">
          <el-input v-model="query.keyword" :placeholder="t('sal.shipment.keywordPlaceholder')" clearable style="width: 200px" @keyup.enter="search" />
        </el-form-item>
        <el-form-item :label="t('sal.common.customer')">
          <el-select v-model="query.customerId" clearable filterable :placeholder="t('sal.common.allCustomers')" style="width: 170px">
            <el-option v-for="c in customers" :key="c.id" :label="c.customerName" :value="c.id" />
          </el-select>
        </el-form-item>
        <el-form-item :label="t('sal.common.status')">
          <el-select v-model="query.status" clearable :placeholder="t('sal.common.all')" style="width: 120px">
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
      <el-button v-perm="'sal:shipment:add'" type="primary" :icon="Plus" @click="openCreate">{{ t('sal.shipment.createBtn') }}</el-button>
    </template>

    <el-table v-loading="loading" :data="rows" height="100%" border stripe>
      <el-table-column v-if="isListColVisible('shipmentNo')" prop="shipmentNo" :label="t('sal.shipment.colShipmentNo')" width="170" fixed="left">
        <template #default="{ row }">
          <el-link type="primary" @click="openDetail(row)">{{ row.shipmentNo }}</el-link>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('customerName')" prop="customerName" :label="t('sal.common.customer')" min-width="150" show-overflow-tooltip />
      <el-table-column v-if="isListColVisible('outboundNos')" prop="outboundNos" :label="t('sal.shipment.colOutboundNos')" min-width="180" show-overflow-tooltip />
      <el-table-column v-if="isListColVisible('carrier')" prop="carrier" :label="t('sal.shipment.colCarrier')" min-width="110" show-overflow-tooltip />
      <el-table-column v-if="isListColVisible('trackingNo')" prop="trackingNo" :label="t('sal.shipment.colTrackingNo')" min-width="140" show-overflow-tooltip />
      <el-table-column v-if="canViewSalPrice && isListColVisible('freightAmount')" :label="t('sal.shipment.colFreight')" width="100" align="right">
        <template #default="{ row }">¥{{ formatMoney(row.freightAmount) }}</template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('shipStatus')" :label="t('sal.common.status')" width="95" align="center">
        <template #default="{ row }">
          <el-tag :type="unifiedStatusMeta(row.status, row.statusLabel, row.statusTag).tagType" size="small">
            {{ unifiedStatusMeta(row.status, row.statusLabel, row.statusTag).label }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('shipDate')" :label="t('sal.shipment.colShipDate')" width="115">
        <template #default="{ row }">{{ formatDate(row.deliveredAt || row.shippedAt) }}</template>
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
      <DocTraceDrawer v-model="traceVisible" bill-type="sal_shipment" :bill-id="traceBillId" />
    </template>
  </ListPageLayout>
</template>
