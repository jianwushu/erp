<script setup lang="ts">
import { computed, onActivated, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import { ArrowDown, Plus, Refresh, Search } from '@element-plus/icons-vue'
import { hasPerm } from '@/kernel/directives/perm'
import { currentLocale } from '@/kernel/i18n'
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
} from '@/modules/scm/pur/api'

const { t } = useI18n()
const router = useRouter()

const STATUS_OPTIONS = computed(() =>
  buildUnifiedStatusOptions(
    {
      approved: t('pur.shipment.statusApproved'),
      in_progress: t('pur.shipment.statusInProgress'),
      done: t('pur.shipment.statusDone'),
      voided: t('pur.shipment.statusVoided'),
    },
    ['approved', 'in_progress', 'done', 'voided'],
  ),
)

function freightPayerLabel(payer?: string): string {
  return payer === 'buyer' ? t('pur.shipment.payerBuyer') : t('pur.shipment.payerSupplier')
}

function formatMoney(v?: string | number | null): string {
  if (v === undefined || v === null || v === '') return '0.00'
  const n = Number(v)
  return Number.isFinite(n) ? n.toLocaleString(currentLocale.value, { minimumFractionDigits: 2, maximumFractionDigits: 2 }) : String(v)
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
  await ElMessageBox.confirm(t('pur.shipment.dispatchConfirm', { billNo: row.shipmentNo }), t('pur.shipment.actDispatch'))
  await dispatchShipment(row.id)
  ElMessage.success(t('pur.shipment.dispatchedSuccess'))
  refresh()
}

async function handleDeliver(row: PurShipment) {
  const { value } = await ElMessageBox.prompt(t('pur.shipment.deliverPrompt'), t('pur.shipment.deliverTitle'), {
    inputValue: t('pur.shipment.deliverDefaultNote'),
  })
  await deliverShipment(row.id, value || '')
  ElMessage.success(t('pur.shipment.deliveredSuccess'))
  refresh()
}

async function handleDelete(row: PurShipment) {
  await ElMessageBox.confirm(t('pur.shipment.deleteConfirm', { billNo: row.shipmentNo }), t('pur.common.messages.deleteConfirmTitle'), { type: 'warning' })
  await deleteShipment(row.id)
  ElMessage.success(t('pur.common.messages.deleteSuccess'))
  refresh()
}

const traceVisible = ref(false)
const traceBillId = ref('')
function openTrace(row: PurShipment) {
  traceBillId.value = row.id
  traceVisible.value = true
}

const listColumnDefs = computed<ColumnDef[]>(() => [
  { key: 'shipmentNo', label: t('pur.shipment.colShipmentNo'), locked: true },
  { key: 'supplierName', label: t('pur.common.fields.supplier') },
  { key: 'orderNos', label: t('pur.shipment.colOrderNos') },
  { key: 'receiptNos', label: t('pur.shipment.colReceiptNos') },
  { key: 'carrier', label: t('pur.shipment.colCarrier') },
  { key: 'trackingNo', label: t('pur.shipment.colTrackingNo') },
  { key: 'expectedArrivalAt', label: t('pur.shipment.colExpectedArrivalAt') },
  { key: 'freightAmount', label: t('pur.shipment.colFreightAmount'), perm: 'erp:field:pur_price' },
  { key: 'shipStatus', label: t('pur.shipment.colShipStatus') },
  { key: 'shipDate', label: t('pur.shipment.colShipDate') },
])

const {
  visibleKeys: listVisibleKeys,
  isVisible: isListColVisible,
  resetColumns: resetListColumns,
} = useColumnConfig('pur.shipment.list', listColumnDefs.value)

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
    candidates.push({ key: 'edit', label: t('pur.common.actions.edit'), type: 'primary' })
  }
  if (row.shipStatus === 'pending' && hasPerm('pur:shipment:dispatch')) {
    candidates.push({ key: 'dispatch', label: t('pur.shipment.actDispatch'), type: 'primary' })
  }
  if ((row.shipStatus === 'shipped' || row.shipStatus === 'pending') && hasPerm('pur:shipment:deliver')) {
    candidates.push({ key: 'deliver', label: t('pur.shipment.actDeliver'), type: 'success' })
  }
  candidates.push({ key: 'trace', label: t('pur.shipment.actTrace'), type: 'primary' })
  if (row.shipStatus === 'pending' && hasPerm('pur:shipment:remove')) {
    candidates.push({ key: 'delete', label: t('pur.common.actions.delete'), type: 'danger', danger: true, divided: true })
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
        <el-form-item :label="t('pur.shipment.keywordLabel')">
          <el-input
            v-model="query.keyword"
            :placeholder="t('pur.shipment.keywordPlaceholder')"
            clearable
            style="width: 220px"
            @keyup.enter="search"
          />
        </el-form-item>
        <el-form-item :label="t('pur.common.fields.supplier')">
          <el-select v-model="query.supplierId" clearable filterable :placeholder="t('pur.shipment.allSuppliersPlaceholder')" style="width: 180px">
            <el-option v-for="s in suppliers" :key="s.id" :label="s.supplierName" :value="s.id" />
          </el-select>
        </el-form-item>
        <el-form-item :label="t('pur.common.fields.status')">
          <el-select v-model="query.status" clearable :placeholder="t('pur.shipment.allPlaceholder')" style="width: 120px">
            <el-option v-for="o in STATUS_OPTIONS" :key="o.value" :label="o.label" :value="o.value" />
          </el-select>
        </el-form-item>
        <el-form-item>
          <el-button type="primary" :icon="Search" @click="search">{{ t('pur.common.actions.search') }}</el-button>
          <el-button :icon="Refresh" @click="reset">{{ t('pur.common.actions.reset') }}</el-button>
        </el-form-item>
      </el-form>
    </template>

    <template #toolbar>
      <el-button v-perm="'pur:shipment:add'" type="primary" :icon="Plus" @click="openCreate">{{ t('pur.shipment.createBtn') }}</el-button>
    </template>

    <el-table v-loading="loading" :data="rows" height="100%" border stripe>
      <el-table-column v-if="isListColVisible('shipmentNo')" prop="shipmentNo" :label="t('pur.shipment.colShipmentNo')" width="170" fixed="left">
        <template #default="{ row }">
          <el-link type="primary" @click="openDetail(row)">{{ row.shipmentNo }}</el-link>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('supplierName')" prop="supplierName" :label="t('pur.common.fields.supplier')" min-width="150" show-overflow-tooltip />
      <el-table-column v-if="isListColVisible('orderNos')" prop="orderNos" :label="t('pur.shipment.colOrderNos')" min-width="180" show-overflow-tooltip>
        <template #default="{ row }">{{ row.orderNos || '-' }}</template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('receiptNos')" prop="receiptNos" :label="t('pur.shipment.colReceiptNos')" min-width="160" show-overflow-tooltip>
        <template #default="{ row }">{{ row.receiptNos || '-' }}</template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('carrier')" prop="carrier" :label="t('pur.shipment.colCarrier')" min-width="110" show-overflow-tooltip />
      <el-table-column v-if="isListColVisible('trackingNo')" prop="trackingNo" :label="t('pur.shipment.colTrackingNo')" min-width="140" show-overflow-tooltip />
      <el-table-column v-if="isListColVisible('expectedArrivalAt')" :label="t('pur.shipment.colExpectedArrivalAt')" width="110">
        <template #default="{ row }">{{ row.expectedArrivalAt ? formatDate(row.expectedArrivalAt) : '-' }}</template>
      </el-table-column>
      <el-table-column v-if="canViewPurPrice && isListColVisible('freightAmount')" :label="t('pur.shipment.colFreightAmount')" width="135" align="right">
        <template #default="{ row }">
          <span v-if="row.freightAmount !== null && row.freightAmount !== undefined">
            ¥{{ formatMoney(row.freightAmount) }}
            <span class="ml-1 text-[11px] text-gray-400">({{ freightPayerLabel(row.freightPayer) }})</span>
          </span>
          <span v-else>-</span>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('shipStatus')" :label="t('pur.common.fields.status')" width="95" align="center">
        <template #default="{ row }">
          <el-tag :type="unifiedStatusMeta(row.status, row.statusLabel, row.statusTag).tagType" size="small">
            {{ unifiedStatusMeta(row.status, row.statusLabel, row.statusTag).label }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('shipDate')" :label="t('pur.shipment.colShipDate')" width="115">
        <template #default="{ row }">{{ formatDate(row.deliveredAt || row.shippedAt) }}</template>
      </el-table-column>
      <el-table-column :label="t('pur.common.fields.operation')" :width="actionColWidth" fixed="right">
        <template #default="{ row }">
          <div class="erp-row-actions">
            <el-button link type="primary" @click="openDetail(row)">{{ t('erpKit.actions.detail') }}</el-button>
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
