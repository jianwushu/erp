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
  ListPageLayout,
  unifiedStatusMeta,
  useColumnConfig,
  useFieldPerm,
  useRowActionColWidth,
  type ColumnDef,
} from '@/erp-kit'
import { useBillNoQuery } from '../../../composables/useBillNoQuery'
import {
  closeQuotation,
  deleteQuotation,
  formatDate,
  formatMoney,
  formatQty,
  listQuotations,
  listSalOrgOptions,
  pushQuotationToOrder,
  reopenQuotation,
  submitQuotation,
  unauditQuotation,
  type SalCustomerOption,
  type SalQuotation,
} from '@/modules/scm/sal/api'

const { t } = useI18n()
const STATUS_OPTIONS = computed(() =>
  buildUnifiedStatusOptions(
    {
      approved: t('sal.quote.statusApproved'),
      in_progress: t('sal.quote.statusInProgress'),
      done: t('sal.quote.statusDone'),
    },
    ['draft', 'pending', 'rejected', 'approved', 'in_progress', 'done', 'closed'],
  ),
)

const router = useRouter()
const { canViewSalPrice, canViewMargin } = useFieldPerm()

const customers = ref<SalCustomerOption[]>([])

const { list: rows, total, loading, page, pageSize, query, load: refresh, search, reset } =
  useTable<SalQuotation>(listQuotations, { billNo: '', customerId: '', status: '' })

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
}

function openDetail(row: SalQuotation) {
  router.push({ path: '/sal/quotation/edit', query: { id: row.id, mode: 'view' } })
}

async function handleSubmit(row: SalQuotation) {
  await ElMessageBox.confirm(t('sal.quote.submitConfirm', { billNo: row.billNo }), t('sal.common.confirmSubmitTitle'))
  const res = await submitQuotation(row.id)
  ElMessage.success(res.docStatus === 'pending' ? t('sal.common.submittedMsg') : t('sal.common.approvedDirectMsg'))
  refresh()
}

async function handleUnaudit(row: SalQuotation) {
  await ElMessageBox.confirm(t('sal.quote.unauditConfirm', { billNo: row.billNo }), t('sal.common.confirmUnauditTitle'))
  await unauditQuotation(row.id)
  ElMessage.success(t('sal.common.unauditedMsg'))
  refresh()
}

async function handleClose(row: SalQuotation) {
  const { value } = await ElMessageBox.prompt(t('sal.quote.closePromptMsg'), t('sal.quote.closePromptTitle', { billNo: row.billNo }), { inputPlaceholder: t('sal.quote.closePromptPlaceholder') })
  await closeQuotation(row.id, value || '')
  ElMessage.success(t('sal.quote.closedMsg'))
  refresh()
}

async function handleReopen(row: SalQuotation) {
  await reopenQuotation(row.id)
  ElMessage.success(t('sal.quote.reopenedMsg'))
  refresh()
}

function canPushQuotation(row?: SalQuotation | null): boolean {
  return Boolean(row && row.docStatus === 'approved' && !row.closed && Number(row.remainQty || 0) > 0)
}

async function handlePushOrder(row: SalQuotation) {
  const so = await pushQuotationToOrder(row.id)
  ElMessage.success(t('sal.quote.pushOrderSuccess', { billNo: so.billNo }))
  refresh()
  router.push(so?.id ? { path: '/sal/order/edit', query: { id: so.id } } : { path: '/sal/order' })
}

async function handleDelete(row: SalQuotation) {
  await ElMessageBox.confirm(t('sal.quote.deleteConfirm', { billNo: row.billNo }), t('sal.common.confirmDeleteTitle'), { type: 'warning' })
  await deleteQuotation(row.id)
  ElMessage.success(t('sal.common.deletedMsg'))
  refresh()
}

const traceVisible = ref(false)
const traceBillId = ref('')
function openTrace(row: SalQuotation) {
  traceBillId.value = row.id
  traceVisible.value = true
}

useBillNoQuery(query, search)

const allListColumns: ColumnDef[] = [
  { key: 'billNo', get label() { return t('sal.quote.colBillNo') }, locked: true },
  { key: 'customerName', get label() { return t('sal.common.customer') } },
  { key: 'billDate', get label() { return t('sal.quote.colBillDate') } },
  { key: 'validRange', get label() { return t('sal.quote.colValidRange') } },
  { key: 'totalQty', get label() { return t('sal.common.qty') } },
  { key: 'totalAmountWithTax', get label() { return t('sal.common.totalAmountWithTax') } },
  { key: 'estProfit', get label() { return t('sal.quote.colEstProfit') } },
  { key: 'risk', get label() { return t('sal.quote.colRisk') } },
  { key: 'status', get label() { return t('sal.common.status') } },
]

const listColumnDefs = computed<ColumnDef[]>(() =>
  allListColumns.filter((c) => {
    if (c.key === 'totalAmountWithTax' && !canViewSalPrice.value) return false
    if (c.key === 'estProfit' && !canViewMargin.value) return false
    return true
  }),
)

const {
  visibleKeys: listVisibleKeys,
  isVisible: isListColVisible,
  resetColumns: resetListColumns,
} = useColumnConfig('sal.quotation.list', allListColumns)

type RowActionKey = 'edit' | 'submit' | 'pushOrder' | 'unaudit' | 'close' | 'reopen' | 'trace' | 'delete'

interface RowActionItem {
  key: RowActionKey
  label: string
  type?: 'primary' | 'success' | 'warning' | 'danger' | 'info'
  danger?: boolean
  divided?: boolean
}

function getRowActionLayout(row: SalQuotation): {
  primary: RowActionItem | null
  inlineExtra: RowActionItem | null
  more: RowActionItem[]
} {
  const candidates: RowActionItem[] = []
  if (row.docStatus === 'draft' && hasPerm('sal:quotation:edit')) {
    candidates.push({ key: 'edit', label: t('sal.common.edit'), type: 'primary' })
  }
  if ((row.docStatus === 'draft' || row.docStatus === 'rejected') && hasPerm('sal:quotation:submit')) {
    candidates.push({ key: 'submit', label: t('sal.common.submitApproval'), type: 'primary' })
  }
  if (canPushQuotation(row) && hasPerm('sal:quotation:push')) {
    candidates.push({ key: 'pushOrder', label: t('sal.quote.actionPushOrder'), type: 'primary' })
  }
  if (row.docStatus === 'approved' && !row.closed && row.execStatus === 'none' && hasPerm('sal:quotation:unaudit')) {
    candidates.push({ key: 'unaudit', label: t('sal.common.unaudit'), type: 'warning' })
  }
  if (row.docStatus === 'approved' && !row.closed && Number(row.remainQty || 0) > 0 && hasPerm('sal:quotation:close')) {
    candidates.push({ key: 'close', label: t('sal.common.close'), type: 'info' })
  }
  if (row.closed && hasPerm('sal:quotation:reopen')) {
    candidates.push({ key: 'reopen', label: t('sal.common.reopen'), type: 'primary' })
  }
  candidates.push({ key: 'trace', label: t('sal.common.trace'), type: 'primary' })
  if (row.docStatus === 'draft' && hasPerm('sal:quotation:remove')) {
    candidates.push({ key: 'delete', label: t('sal.common.delete'), type: 'danger', danger: true, divided: true })
  }

  const primaryOrder: RowActionKey[] = ['edit', 'submit', 'pushOrder', 'reopen']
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

function rowActionsOf(row: SalQuotation) {
  return rowActionMap.value.get(row.id) ?? getRowActionLayout(row)
}

const actionColWidth = useRowActionColWidth(rows, rowActionsOf)

function openCreate() {
  router.push('/sal/quotation/edit')
}

function goEdit(row: SalQuotation) {
  router.push({ path: '/sal/quotation/edit', query: { id: row.id } })
}

function triggerRowAction(row: SalQuotation, key: RowActionKey) {
  switch (key) {
    case 'edit':
      goEdit(row)
      break
    case 'submit':
      void handleSubmit(row)
      break
    case 'pushOrder':
      void handlePushOrder(row)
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

function handleMoreCommand(row: SalQuotation, cmd: string | number | Record<string, unknown>) {
  triggerRowAction(row, cmd as RowActionKey)
}

let firstActivation = true
onMounted(() => {
  loadRefs()
  refresh()
})

// 从专属编辑页保存返回或切回列表页签时刷新列表（首次激活跳过，避免与 onMounted 重复请求）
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
        <el-form-item :label="t('sal.quote.colBillNo')">
          <el-input v-model="query.billNo" placeholder="SQ..." clearable style="width: 170px" @keyup.enter="search" />
        </el-form-item>
        <el-form-item :label="t('sal.common.customer')">
          <el-select v-model="query.customerId" clearable filterable :placeholder="t('sal.common.allCustomers')" style="width: 180px">
            <el-option v-for="c in customers" :key="c.id" :label="c.customerName" :value="c.id" />
          </el-select>
        </el-form-item>
        <el-form-item :label="t('sal.common.status')">
          <el-select v-model="query.status" clearable :placeholder="t('sal.common.all')" style="width: 130px">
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
      <el-button v-perm="'sal:quotation:add'" type="primary" :icon="Plus" @click="openCreate">{{ t('sal.quote.createBtn') }}</el-button>
    </template>

    <el-table v-loading="loading" :data="rows" height="100%" border stripe>
      <el-table-column v-if="isListColVisible('billNo')" prop="billNo" :label="t('sal.quote.colBillNo')" width="170" fixed="left">
        <template #default="{ row }">
          <el-link type="primary" @click="openDetail(row)">{{ row.billNo }}</el-link>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('customerName')" prop="customerName" :label="t('sal.common.customer')" min-width="160" show-overflow-tooltip />
      <el-table-column v-if="isListColVisible('billDate')" :label="t('sal.quote.colBillDate')" width="105">
        <template #default="{ row }">{{ formatDate(row.billDate) }}</template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('validRange')" :label="t('sal.quote.colValidRange')" min-width="190">
        <template #default="{ row }">{{ formatDate(row.validFrom) }} ~ {{ formatDate(row.validTo) }}</template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('totalQty')" :label="t('sal.common.qty')" width="90" align="right">
        <template #default="{ row }">{{ formatQty(row.totalQty) }}</template>
      </el-table-column>
      <el-table-column v-if="canViewSalPrice && isListColVisible('totalAmountWithTax')" :label="t('sal.common.totalAmountWithTax')" width="135" align="right">
        <template #default="{ row }"><span class="font-medium tabular-nums">¥{{ formatMoney(row.totalAmountWithTax) }}</span></template>
      </el-table-column>
      <el-table-column v-if="canViewMargin && isListColVisible('estProfit')" :label="t('sal.quote.colEstProfit')" min-width="150" align="right">
        <template #default="{ row }">
          ¥{{ formatMoney(row.estProfit) }} ({{ Number(row.estMarginRate || 0).toFixed(1) }}%)
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('risk')" :label="t('sal.quote.colRisk')" width="110">
        <template #default="{ row }">
          <el-tag v-if="row.belowFloorPrice" type="danger" size="small" class="mr-1">{{ t('sal.quote.riskBelowFloor') }}</el-tag>
          <el-tag v-if="row.lowMargin" type="warning" size="small">{{ t('sal.quote.riskLowMargin') }}</el-tag>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('status')" :label="t('sal.common.status')" width="110" align="center">
        <template #default="{ row }">
          <el-tag :type="unifiedStatusMeta(row.status, row.statusLabel, row.statusTag).tagType" size="small">
            {{ unifiedStatusMeta(row.status, row.statusLabel, row.statusTag).label }}
          </el-tag>
        </template>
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
      <DocTraceDrawer v-model="traceVisible" bill-type="sal_quotation" :bill-id="traceBillId" />
    </template>
  </ListPageLayout>
</template>
