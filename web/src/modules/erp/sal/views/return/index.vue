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
  listReturns,
  metaOf,
  pageSalCustomerOptions,
  RETURN_TYPE_OPTIONS,
  unauditReturn,
  type SalCustomerOption,
  type SalReturn,
} from '@/modules/erp/sal/api'

const { t } = useI18n()
const router = useRouter()
const STATUS_OPTIONS = computed(() =>
  buildUnifiedStatusOptions({ done: t('sal.return.statusApproved') }, ['draft', 'done']),
)
const { canViewSalPrice, canViewInvCost } = useFieldPerm()
const { list: rows, total, loading, page, pageSize, query, load: refresh, search, reset } =
  useTable<SalReturn>(listReturns, { billNo: '', customerId: '', returnType: '', status: '' })

function fetchCustomerPage(params: { keyword: string; page: number; pageSize: number }) {
  return pageSalCustomerOptions(params)
}

function openCreate() {
  router.push('/sal/return/edit')
}

function goEdit(row: SalReturn) {
  router.push({ path: '/sal/return/edit', query: { id: row.id } })
}

function openDetail(row: SalReturn) {
  router.push({ path: '/sal/return/edit', query: { id: row.id, mode: 'view' } })
}

async function handleAudit(row: SalReturn) {
  await ElMessageBox.confirm(
    t('sal.return.auditConfirm', { billNo: row.billNo }),
    t('sal.common.confirmAuditPostShort'),
  )
  await auditReturn(row.id)
  ElMessage.success(t('sal.return.auditSuccessMsg'))
  refresh()
}

async function handleUnaudit(row: SalReturn) {
  await ElMessageBox.confirm(t('sal.return.unauditConfirm', { billNo: row.billNo }), t('sal.common.confirmUnauditTitle'))
  await unauditReturn(row.id)
  ElMessage.success(t('sal.common.unauditedMsg'))
  refresh()
}

async function handleDelete(row: SalReturn) {
  await ElMessageBox.confirm(t('sal.return.deleteConfirm', { billNo: row.billNo }), t('sal.common.confirmDeleteTitle'), { type: 'warning' })
  await deleteReturn(row.id)
  ElMessage.success(t('sal.common.deletedMsg'))
  refresh()
}

const traceVisible = ref(false)
const traceBillId = ref('')
function openTrace(row: SalReturn) {
  traceBillId.value = row.id
  traceVisible.value = true
}

useBillNoQuery(query, search)

const allListColumns: ColumnDef[] = [
  { key: 'billNo', get label() { return t('sal.return.colBillNo') }, locked: true },
  { key: 'billDate', get label() { return t('sal.return.colBillDate') } },
  { key: 'customerName', get label() { return t('sal.common.customer') } },
  { key: 'warehouseName', get label() { return t('sal.return.colWarehouse') } },
  { key: 'returnType', get label() { return t('sal.return.colReturnType') } },
  { key: 'totalQty', get label() { return t('sal.common.qty') } },
  { key: 'totalAmountWithTax', get label() { return t('sal.common.amountWithTax') } },
  { key: 'totalCostAmount', get label() { return t('sal.return.colCostAmount') } },
  { key: 'isQualityIssue', get label() { return t('sal.return.colQualityIssue') } },
  { key: 'docStatus', get label() { return t('sal.common.approvalStatus') } },
]

const listColumnDefs = computed<ColumnDef[]>(() =>
  allListColumns.filter((c) => {
    if (c.key === 'totalAmountWithTax' && !canViewSalPrice.value) return false
    if (c.key === 'totalCostAmount' && !canViewInvCost.value) return false
    return true
  }),
)

const {
  visibleKeys: listVisibleKeys,
  isVisible: isListColVisible,
  resetColumns: resetListColumns,
} = useColumnConfig('sal.return.list', allListColumns)

type RowActionKey = 'edit' | 'audit' | 'unaudit' | 'trace' | 'delete'

interface RowActionItem {
  key: RowActionKey
  label: string
  type?: 'primary' | 'success' | 'warning' | 'danger' | 'info'
  danger?: boolean
  divided?: boolean
}

function getRowActionLayout(row: SalReturn): {
  primary: RowActionItem | null
  inlineExtra: RowActionItem | null
  more: RowActionItem[]
} {
  const candidates: RowActionItem[] = []
  if (row.docStatus === 'draft' && hasPerm('sal:return:edit')) {
    candidates.push({ key: 'edit', label: t('sal.common.edit'), type: 'primary' })
  }
  if (row.docStatus === 'draft' && hasPerm('sal:return:audit')) {
    candidates.push({ key: 'audit', label: t('sal.common.auditPost'), type: 'success' })
  }
  if (row.docStatus === 'approved' && hasPerm('sal:return:unaudit')) {
    candidates.push({ key: 'unaudit', label: t('sal.common.unaudit'), type: 'warning' })
  }
  candidates.push({ key: 'trace', label: t('sal.common.trace'), type: 'primary' })
  if (row.docStatus === 'draft' && hasPerm('sal:return:remove')) {
    candidates.push({ key: 'delete', label: t('sal.common.delete'), type: 'danger', danger: true, divided: true })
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

function rowActionsOf(row: SalReturn) {
  return rowActionMap.value.get(row.id) ?? getRowActionLayout(row)
}


function triggerRowAction(row: SalReturn, key: RowActionKey) {
  switch (key) {
    case 'edit':
      goEdit(row)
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

function handleMoreCommand(row: SalReturn, cmd: string | number | Record<string, unknown>) {
  triggerRowAction(row, cmd as RowActionKey)
}

let firstActivation = true
onMounted(() => {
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
        <el-form-item :label="t('sal.return.colBillNo')">
          <el-input v-model="query.billNo" :placeholder="t('sal.return.billNoPlaceholder')" clearable style="width: 170px" @keyup.enter="search" />
        </el-form-item>
        <el-form-item :label="t('sal.common.customer')">
          <div style="width: 170px">
            <RemoteSelect
              v-model="query.customerId"
              :fetcher="fetchCustomerPage"
              :page-size="10"
              :label-formatter="(c: SalCustomerOption) => c.customerName"
              :placeholder="t('sal.common.all')"
              clearable
            />
          </div>
        </el-form-item>
        <el-form-item :label="t('sal.return.colReturnType')">
          <el-select v-model="query.returnType" clearable :placeholder="t('sal.common.all')" style="width: 160px">
            <el-option v-for="o in RETURN_TYPE_OPTIONS" :key="o.value" :label="o.label" :value="o.value" />
          </el-select>
        </el-form-item>
        <el-form-item :label="t('sal.common.status')">
          <el-select v-model="query.status" clearable :placeholder="t('sal.common.all')" style="width: 110px">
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
      <el-button v-perm="'sal:return:add'" type="primary" :icon="Plus" @click="openCreate">{{ t('sal.return.createBtn') }}</el-button>
    </template>

    <el-table v-loading="loading" :data="rows" height="100%" border stripe>
      <el-table-column v-if="isListColVisible('billNo')" prop="billNo" :label="t('sal.return.colBillNo')" width="170" fixed="left" sortable>
        <template #default="{ row }">
          <el-link type="primary" @click="openDetail(row)">{{ row.billNo }}</el-link>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('billDate')" prop="billDate" :label="t('sal.return.colBillDate')" width="105" sortable>
        <template #default="{ row }">{{ formatDate(row.billDate) }}</template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('customerName')" prop="customerName" :label="t('sal.common.customer')" min-width="160" show-overflow-tooltip sortable />
      <el-table-column v-if="isListColVisible('warehouseName')" prop="warehouseName" :label="t('sal.return.colWarehouse')" min-width="130" show-overflow-tooltip sortable />
      <el-table-column v-if="isListColVisible('returnType')" prop="returnType" :label="t('sal.return.colReturnType')" min-width="125" sortable>
        <template #default="{ row }">
          <el-tag :type="metaOf(RETURN_TYPE_OPTIONS, row.returnType).type" size="small">
            {{ metaOf(RETURN_TYPE_OPTIONS, row.returnType).label }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('totalQty')" prop="totalQty" :label="t('sal.common.qty')" width="90" align="right" sortable :sort-method="sortNumeric('totalQty')">
        <template #default="{ row }">{{ formatQty(row.totalQty) }}</template>
      </el-table-column>
      <el-table-column v-if="canViewSalPrice && isListColVisible('totalAmountWithTax')" prop="totalAmountWithTax" :label="t('sal.common.amountWithTax')" width="130" align="right" sortable :sort-method="sortNumeric('totalAmountWithTax')">
        <template #default="{ row }"><span class="font-medium tabular-nums">¥{{ formatMoney(row.totalAmountWithTax) }}</span></template>
      </el-table-column>
      <el-table-column v-if="canViewInvCost && isListColVisible('totalCostAmount')" prop="totalCostAmount" :label="t('sal.return.colCostAmount')" width="120" align="right" sortable :sort-method="sortNumeric('totalCostAmount')">
        <template #default="{ row }">{{ formatMoney(row.totalCostAmount) }}</template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('isQualityIssue')" prop="isQualityIssue" :label="t('sal.return.colQualityIssue')" width="90" align="center" sortable>
        <template #default="{ row }">
          <el-tag v-if="row.isQualityIssue" type="danger" size="small">{{ t('sal.return.qualityTag') }}</el-tag>
          <span v-else class="text-gray-400">-</span>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('docStatus')" prop="status" :label="t('sal.common.status')" width="95" align="center" sortable>
        <template #default="{ row }">
          <el-tag :type="unifiedStatusMeta(row.status, row.statusLabel, row.statusTag).tagType" size="small">
            {{ unifiedStatusMeta(row.status, row.statusLabel, row.statusTag).label }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column :label="t('sal.common.action')" width="135" fixed="right" align="center">
        <template #default="{ row }">
          <TableRowActions
            biz-type="sal.return"
            :biz-id="row.id"
            :primary="compactRowActions(rowActionsOf(row)).primary"
            :more="compactRowActions(rowActionsOf(row)).more"
            :more-label="t('sal.common.more')"
            @action="(k) => triggerRowAction(row, k as RowActionKey)"
            @detail="openDetail(row)"
          />
        </template>
      </el-table-column>
    </el-table>

    <template #extra>
      <DocTraceDrawer v-model="traceVisible" bill-type="sal_return" :bill-id="traceBillId" />
    </template>
  </ListPageLayout>
</template>
