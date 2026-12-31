<script setup lang="ts">
import { computed, onActivated, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import { ArrowDown, Plus, Refresh, Search } from '@element-plus/icons-vue'
import { hasPerm } from '@/kernel/directives/perm'
import { useTable } from '@/kernel/composables/useTable'
import {
  buildUnifiedStatusOptions,
  compactRowActions,
  DocTraceDrawer,
  ListPageLayout,
  RemoteSelect,
  sortNumeric,
  TableRowActions,
  unifiedStatusMeta,
  useColumnConfig,
  useFieldPerm,
  type ColumnDef,
} from '@/erp-kit'
import { useBillNoQuery } from '../../../composables/useBillNoQuery'
import {
  auditReturn,
  deleteReturn,
  formatDate,
  formatMoney,
  formatQty,
  listPurOrgOptions,
  listReturns,
  pagePurSuppliers,
  unauditReturn,
  type PurReturn,
  type PurSupplierOption,
  type PurWarehouseOption,
} from '@/modules/erp/pur/api'

const { t } = useI18n()
const router = useRouter()
const { canViewPurPrice } = useFieldPerm()

const warehouses = ref<PurWarehouseOption[]>([])
const warehousesLoaded = ref(false)
const warehousesLoading = ref(false)

function formatDocWarehouses(row: { warehouseName?: string; warehouseNames?: string[] }): { text: string; tip: string } {
  const names = (row.warehouseNames || []).filter(Boolean)
  if (names.length > 1) {
    return { text: t('pur.return.multiWarehouseText', { first: names[0], count: names.length }), tip: names.join(', ') }
  }
  const single = names[0] || row.warehouseName || '-'
  return { text: single, tip: single }
}

const RETURN_STATUS_OPTIONS = computed(() =>
  buildUnifiedStatusOptions(
    { done: t('pur.return.statusDone') },
    ['draft', 'pending', 'rejected', 'done', 'voided'],
  ),
)

const { list: rows, total, loading, page, pageSize, query, load: refresh, search, reset } = useTable<PurReturn>(
  listReturns,
  {
    billNo: '',
    supplierId: '',
    warehouseId: '',
    status: '',
  },
)

async function ensureWarehousesLoaded(visible: boolean) {
  if (!visible || warehousesLoaded.value || warehousesLoading.value) return
  warehousesLoading.value = true
  try {
    const orgRes = await listPurOrgOptions(['warehouses']).catch(() => ({ warehouses: [] as PurWarehouseOption[] }))
    warehouses.value = orgRes?.warehouses || []
    warehousesLoaded.value = true
  } finally {
    warehousesLoading.value = false
  }
}

function fetchSupplierPage(params: { keyword: string; page: number; pageSize: number }) {
  return pagePurSuppliers(params)
}

useBillNoQuery(query, search)

let firstActivation = true
onMounted(() => {
  refresh()
})

onActivated(() => {
  if (firstActivation) {
    firstActivation = false
    return
  }
  refresh()
})

function openCreate() {
  router.push('/pur/return/edit')
}

function openDetail(row: PurReturn, mode: 'edit' | 'view') {
  router.push({
    path: '/pur/return/edit',
    query: mode === 'view' ? { id: row.id, mode: 'view' } : { id: row.id },
  })
}

async function handleAudit(row: PurReturn) {
  await ElMessageBox.confirm(t('pur.return.auditConfirm', { billNo: row.billNo }), t('pur.return.actPostAudit'))
  await auditReturn(row.id)
  ElMessage.success(t('pur.return.auditSuccess'))
  refresh()
}

async function handleUnaudit(row: PurReturn) {
  await ElMessageBox.confirm(t('pur.return.unauditConfirm', { billNo: row.billNo }), t('pur.common.messages.unauditConfirmTitle'), { type: 'warning' })
  await unauditReturn(row.id)
  ElMessage.success(t('pur.return.unauditSuccess'))
  refresh()
}

async function handleDelete(row: PurReturn) {
  await ElMessageBox.confirm(t('pur.return.deleteConfirm', { billNo: row.billNo }), t('pur.common.messages.deleteConfirmTitle'), { type: 'warning' })
  await deleteReturn(row.id)
  ElMessage.success(t('pur.common.messages.deleteSuccess'))
  refresh()
}

const traceVisible = ref(false)
const traceBillId = ref('')
function openTrace(row: PurReturn) {
  traceBillId.value = row.id
  traceVisible.value = true
}

const allListColumns = computed<ColumnDef[]>(() => [
  { key: 'billNo', label: t('pur.return.colBillNo'), locked: true },
  { key: 'billDate', label: t('pur.return.colBillDate') },
  { key: 'supplierName', label: t('pur.common.fields.supplier') },
  { key: 'warehouseName', label: t('pur.return.colWarehouse') },
  { key: 'totalQty', label: t('pur.return.colTotalQty') },
  { key: 'baseAmountWithTax', label: t('pur.return.colBaseAmountWithTax') },
  { key: 'isQualityIssue', label: t('pur.return.colIsQualityIssue') },
  { key: 'returnReason', label: t('pur.return.colReturnReason') },
  { key: 'docStatus', label: t('pur.common.fields.status') },
])

const listColumnDefs = computed<ColumnDef[]>(() =>
  allListColumns.value.filter((c) => {
    if (c.key === 'baseAmountWithTax' && !canViewPurPrice.value) return false
    return true
  }),
)

const {
  visibleKeys: listVisibleKeys,
  isVisible: isListColVisible,
  resetColumns: resetListColumns,
} = useColumnConfig('pur.return.list', allListColumns.value)

type RowActionKey = 'edit' | 'audit' | 'unaudit' | 'trace' | 'delete'

interface RowActionItem {
  key: RowActionKey
  label: string
  type?: 'primary' | 'success' | 'warning' | 'danger' | 'info'
  danger?: boolean
  divided?: boolean
}

function getRowActionLayout(row: PurReturn): {
  primary: RowActionItem | null
  inlineExtra: RowActionItem | null
  more: RowActionItem[]
} {
  const candidates: RowActionItem[] = []
  if (row.docStatus === 'draft' && hasPerm('pur:return:edit')) {
    candidates.push({ key: 'edit', label: t('pur.common.actions.edit'), type: 'primary' })
  }
  if (row.docStatus === 'draft' && hasPerm('pur:return:audit')) {
    candidates.push({ key: 'audit', label: t('pur.return.actPostAudit'), type: 'success' })
  }
  if (row.docStatus === 'approved' && hasPerm('pur:return:unaudit')) {
    candidates.push({ key: 'unaudit', label: t('pur.common.actions.unaudit'), type: 'warning' })
  }
  candidates.push({ key: 'trace', label: t('pur.return.actTrace'), type: 'primary' })
  if (row.docStatus === 'draft' && hasPerm('pur:return:remove')) {
    candidates.push({ key: 'delete', label: t('pur.common.actions.delete'), type: 'danger', danger: true, divided: true })
  }

  const primaryOrder: RowActionKey[] = ['edit', 'audit', 'unaudit']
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

function rowActionsOf(row: PurReturn) {
  return rowActionMap.value.get(row.id) ?? getRowActionLayout(row)
}


function triggerRowAction(row: PurReturn, key: RowActionKey) {
  switch (key) {
    case 'edit':
      openDetail(row, 'edit')
      break
    case 'audit':
      void handleAudit(row)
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

function handleMoreCommand(row: PurReturn, cmd: string | number | Record<string, unknown>) {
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
        <el-form-item :label="t('pur.return.colBillNo')">
          <el-input v-model="query.billNo" :placeholder="t('pur.return.billNoPlaceholder')" clearable style="width: 170px" @keyup.enter="search" />
        </el-form-item>
        <el-form-item :label="t('pur.common.fields.supplier')">
          <div style="width: 180px">
            <RemoteSelect
              v-model="query.supplierId"
              :fetcher="fetchSupplierPage"
              :page-size="10"
              :label-formatter="(s: PurSupplierOption) => `${s.supplierCode} ${s.supplierName}`"
              :placeholder="t('pur.return.allPlaceholder')"
              clearable
            />
          </div>
        </el-form-item>
        <el-form-item :label="t('pur.common.fields.warehouse')">
          <el-select
            v-model="query.warehouseId"
            :placeholder="t('pur.return.allPlaceholder')"
            clearable
            filterable
            :loading="warehousesLoading"
            style="width: 150px"
            @visible-change="ensureWarehousesLoaded"
          >
            <el-option v-for="w in warehouses" :key="w.id" :label="w.whName" :value="w.id" />
          </el-select>
        </el-form-item>
        <el-form-item :label="t('pur.common.fields.status')">
          <el-select v-model="query.status" :placeholder="t('pur.return.allPlaceholder')" clearable style="width: 120px">
            <el-option v-for="o in RETURN_STATUS_OPTIONS" :key="o.value" :label="o.label" :value="o.value" />
          </el-select>
        </el-form-item>
        <el-form-item>
          <el-button type="primary" :icon="Search" @click="search">{{ t('pur.common.actions.search') }}</el-button>
          <el-button :icon="Refresh" @click="reset">{{ t('pur.common.actions.reset') }}</el-button>
        </el-form-item>
      </el-form>
    </template>

    <template #toolbar>
      <el-button v-perm="'pur:return:add'" type="primary" :icon="Plus" @click="openCreate">{{ t('pur.return.createBtn') }}</el-button>
    </template>

    <el-table v-loading="loading" :data="rows" height="100%" border stripe>
      <el-table-column v-if="isListColVisible('billNo')" prop="billNo" :label="t('pur.return.colBillNo')" width="170" fixed="left" sortable>
        <template #default="{ row }">
          <el-link type="primary" @click="openDetail(row, 'view')">{{ row.billNo }}</el-link>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('billDate')" prop="billDate" :label="t('pur.return.colBillDate')" width="110" sortable>
        <template #default="{ row }">{{ formatDate(row.billDate) }}</template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('supplierName')" prop="supplierName" :label="t('pur.common.fields.supplier')" min-width="160" show-overflow-tooltip sortable />
      <el-table-column v-if="isListColVisible('warehouseName')" prop="warehouseName" :label="t('pur.return.colWarehouse')" min-width="140" sortable>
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
      <el-table-column v-if="isListColVisible('totalQty')" prop="totalQty" :label="t('pur.return.colTotalQty')" width="100" align="right" sortable :sort-method="sortNumeric('totalQty')">
        <template #default="{ row }">{{ formatQty(row.totalQty) }}</template>
      </el-table-column>
      <el-table-column v-if="canViewPurPrice && isListColVisible('baseAmountWithTax')" prop="baseAmountWithTax" :label="t('pur.return.colBaseAmountWithTax')" width="145" align="right" sortable :sort-method="sortNumeric('baseAmountWithTax')">
        <template #default="{ row }">¥{{ formatMoney(row.baseAmountWithTax) }}</template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('isQualityIssue')" prop="isQualityIssue" :label="t('pur.return.colIsQualityIssue')" width="90" align="center" sortable>
        <template #default="{ row }">
          <el-tag v-if="row.isQualityIssue" type="danger" size="small">{{ t('pur.return.qualityIssueTag') }}</el-tag>
          <el-tag v-else type="info" size="small">{{ t('pur.return.normalReturnTag') }}</el-tag>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('returnReason')" prop="returnReason" :label="t('pur.return.colReturnReason')" min-width="150" show-overflow-tooltip />
      <el-table-column v-if="isListColVisible('docStatus')" prop="status" :label="t('pur.common.fields.status')" width="95" align="center" sortable>
        <template #default="{ row }">
          <el-tag :type="unifiedStatusMeta(row.status, row.statusLabel, row.statusTag).tagType" size="small">
            {{ unifiedStatusMeta(row.status, row.statusLabel, row.statusTag).label }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column :label="t('pur.common.fields.operation')" width="135" fixed="right" align="center">
        <template #default="{ row }">
          <TableRowActions
            biz-type="pur.return"
            :biz-id="row.id"
            :primary="compactRowActions(rowActionsOf(row)).primary"
            :more="compactRowActions(rowActionsOf(row)).more"
            :more-label="t('pur.common.actions.more')"
            @action="(k) => triggerRowAction(row, k as RowActionKey)"
            @detail="openDetail(row, 'view')"
          />
        </template>
      </el-table-column>
    </el-table>

    <template #extra>
      <DocTraceDrawer v-model="traceVisible" bill-type="pur_return" :bill-id="traceBillId" />
    </template>
  </ListPageLayout>
</template>
