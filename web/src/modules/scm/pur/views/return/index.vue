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
  auditReturn,
  deleteReturn,
  formatDate,
  formatMoney,
  formatQty,
  listPurOrgOptions,
  listReturns,
  unauditReturn,
  type PurReturn,
  type PurSupplierOption,
  type PurWarehouseOption,
} from '@/modules/scm/pur/api'

const { t } = useI18n()
const router = useRouter()
const { canViewPurPrice } = useFieldPerm()

const suppliers = ref<PurSupplierOption[]>([])
const warehouses = ref<PurWarehouseOption[]>([])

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

async function loadRefs() {
  const orgRes = await listPurOrgOptions().catch(() => ({ suppliers: [], warehouses: [], items: [] }))
  suppliers.value = orgRes?.suppliers || []
  warehouses.value = orgRes?.warehouses || []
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

const actionColWidth = useRowActionColWidth(rows, rowActionsOf)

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
          <el-select v-model="query.supplierId" :placeholder="t('pur.return.allPlaceholder')" clearable filterable style="width: 180px">
            <el-option v-for="s in suppliers" :key="s.id" :label="`${s.supplierCode} ${s.supplierName}`" :value="s.id" />
          </el-select>
        </el-form-item>
        <el-form-item :label="t('pur.common.fields.warehouse')">
          <el-select v-model="query.warehouseId" :placeholder="t('pur.return.allPlaceholder')" clearable filterable style="width: 150px">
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
      <el-table-column v-if="isListColVisible('billNo')" prop="billNo" :label="t('pur.return.colBillNo')" width="170" fixed="left">
        <template #default="{ row }">
          <el-link type="primary" @click="openDetail(row, 'view')">{{ row.billNo }}</el-link>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('billDate')" :label="t('pur.return.colBillDate')" width="110">
        <template #default="{ row }">{{ formatDate(row.billDate) }}</template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('supplierName')" prop="supplierName" :label="t('pur.common.fields.supplier')" min-width="160" show-overflow-tooltip />
      <el-table-column v-if="isListColVisible('warehouseName')" :label="t('pur.return.colWarehouse')" min-width="140">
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
      <el-table-column v-if="isListColVisible('totalQty')" :label="t('pur.return.colTotalQty')" width="100" align="right">
        <template #default="{ row }">{{ formatQty(row.totalQty) }}</template>
      </el-table-column>
      <el-table-column v-if="canViewPurPrice && isListColVisible('baseAmountWithTax')" :label="t('pur.return.colBaseAmountWithTax')" width="145" align="right">
        <template #default="{ row }">¥{{ formatMoney(row.baseAmountWithTax) }}</template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('isQualityIssue')" :label="t('pur.return.colIsQualityIssue')" width="90" align="center">
        <template #default="{ row }">
          <el-tag v-if="row.isQualityIssue" type="danger" size="small">{{ t('pur.return.qualityIssueTag') }}</el-tag>
          <el-tag v-else type="info" size="small">{{ t('pur.return.normalReturnTag') }}</el-tag>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('returnReason')" prop="returnReason" :label="t('pur.return.colReturnReason')" min-width="150" show-overflow-tooltip />
      <el-table-column v-if="isListColVisible('docStatus')" :label="t('pur.common.fields.status')" width="95" align="center">
        <template #default="{ row }">
          <el-tag :type="unifiedStatusMeta(row.status, row.statusLabel, row.statusTag).tagType" size="small">
            {{ unifiedStatusMeta(row.status, row.statusLabel, row.statusTag).label }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column :label="t('pur.common.fields.operation')" :width="actionColWidth" fixed="right">
        <template #default="{ row }">
          <div class="erp-row-actions">
            <el-button link type="primary" @click="openDetail(row, 'view')">{{ t('erpKit.actions.detail') }}</el-button>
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
      <DocTraceDrawer v-model="traceVisible" bill-type="pur_return" :bill-id="traceBillId" />
    </template>
  </ListPageLayout>
</template>
