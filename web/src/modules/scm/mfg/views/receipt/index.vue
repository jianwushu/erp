<script setup lang="ts">
import { computed, onActivated, onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { ElMessage, ElMessageBox } from 'element-plus'
import { ArrowDown, Plus, Refresh, Search } from '@element-plus/icons-vue'
import { hasPerm } from '@/kernel/directives/perm'
import { useTable } from '@/kernel/composables/useTable'
import {
  DocTraceDrawer,
  ListPageLayout,
  useColumnConfig,
  useFieldPerm,
  useRowActionColWidth,
  type ColumnDef,
} from '@/erp-kit'
import { useBillNoQuery } from '../../../composables/useBillNoQuery'
import {
  auditMfgReceipt,
  deleteMfgReceipt,
  DOC_STATUS_OPTIONS,
  formatDate,
  formatMoney,
  formatQty,
  listMfgReceipts,
  metaOf,
  unauditMfgReceipt,
  type MfgReceiptView,
} from '@/modules/scm/mfg/api'

const router = useRouter()
const { t } = useI18n()
const { canViewInvCost } = useFieldPerm()

const { list: rows, total, loading, page, pageSize, query, load: refresh, search, reset } = useTable<MfgReceiptView>(
  listMfgReceipts,
  { billNo: '', docStatus: '' },
)

useBillNoQuery(query, search)

onMounted(() => {
  refresh()
})

onActivated(() => {
  refresh()
})

function openCreate() {
  router.push('/mfg/receipt/edit')
}

function openDetail(row: MfgReceiptView, mode: 'edit' | 'view') {
  router.push({
    path: '/mfg/receipt/edit',
    query: mode === 'view' ? { id: row.id, mode: 'view' } : { id: row.id },
  })
}

async function handleAudit(row: MfgReceiptView) {
  await ElMessageBox.confirm(
    t('mfg.receipt.confirm.audit', { billNo: row.billNo }),
    t('mfg.common.confirm.auditPostTitle'),
  )
  await auditMfgReceipt(row.id)
  ElMessage.success(t('mfg.receipt.messages.audited'))
  refresh()
}

async function handleUnaudit(row: MfgReceiptView) {
  await ElMessageBox.confirm(
    t('mfg.receipt.confirm.unaudit', { billNo: row.billNo }),
    t('mfg.common.confirm.unauditTitle'),
    { type: 'warning' },
  )
  await unauditMfgReceipt(row.id)
  ElMessage.success(t('mfg.common.messages.unauditedReversal'))
  refresh()
}

async function handleDelete(row: MfgReceiptView) {
  await ElMessageBox.confirm(
    t('mfg.receipt.confirm.delete', { billNo: row.billNo }),
    t('mfg.common.confirm.deleteTitle'),
    { type: 'warning' },
  )
  await deleteMfgReceipt(row.id)
  ElMessage.success(t('mfg.common.messages.deleted'))
  refresh()
}

const traceVisible = ref(false)
const traceBillId = ref('')
function openTrace(row: MfgReceiptView) {
  traceBillId.value = row.id
  traceVisible.value = true
}

const allListColumns: ColumnDef[] = [
  { key: 'billNo', get label() { return t('mfg.receipt.columns.billNo') }, locked: true },
  { key: 'billDate', get label() { return t('mfg.receipt.columns.billDate') } },
  { key: 'orderBillNo', get label() { return t('mfg.common.fields.orderBillNo') } },
  { key: 'totalGoodQty', get label() { return t('mfg.receipt.columns.totalGoodQty') } },
  { key: 'totalScrapQty', get label() { return t('mfg.receipt.columns.totalScrapQty') } },
  { key: 'totalCostAmount', get label() { return t('mfg.receipt.columns.totalCostAmount') } },
  { key: 'docStatus', get label() { return t('mfg.common.fields.status') } },
  { key: 'remark', get label() { return t('mfg.common.fields.remark') } },
]

const listColumnDefs = computed<ColumnDef[]>(() =>
  allListColumns.filter((c) => !(c.key === 'totalCostAmount' && !canViewInvCost.value)),
)

const {
  visibleKeys: listVisibleKeys,
  isVisible: isListColVisible,
  resetColumns: resetListColumns,
} = useColumnConfig('mfg.receipt.list', allListColumns)

type RowActionKey = 'edit' | 'audit' | 'unaudit' | 'trace' | 'delete'

interface RowActionItem {
  key: RowActionKey
  label: string
  type?: 'primary' | 'success' | 'warning' | 'danger' | 'info'
  danger?: boolean
  divided?: boolean
}

function getRowActionLayout(row: MfgReceiptView): {
  primary: RowActionItem | null
  inlineExtra: RowActionItem | null
  more: RowActionItem[]
} {
  const candidates: RowActionItem[] = []
  if ((row.docStatus === 'draft' || row.docStatus === 'rejected') && hasPerm('mfg:receipt:edit')) {
    candidates.push({ key: 'edit', label: t('mfg.common.actions.edit'), type: 'primary' })
  }
  if (row.docStatus === 'draft' && hasPerm('mfg:receipt:audit')) {
    candidates.push({ key: 'audit', label: t('mfg.common.actions.auditPost'), type: 'success' })
  }
  if (row.docStatus === 'approved' && row.canUnaudit !== false && hasPerm('mfg:receipt:unaudit')) {
    candidates.push({ key: 'unaudit', label: t('mfg.common.actions.unaudit'), type: 'warning' })
  }
  candidates.push({ key: 'trace', label: t('mfg.common.actions.trace'), type: 'primary' })
  if (row.docStatus === 'draft' && hasPerm('mfg:receipt:remove')) {
    candidates.push({ key: 'delete', label: t('mfg.common.actions.delete'), type: 'danger', danger: true, divided: true })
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
  for (const r of rows.value) map.set(r.id, getRowActionLayout(r))
  return map
})

function rowActionsOf(row: MfgReceiptView) {
  return rowActionMap.value.get(row.id) ?? getRowActionLayout(row)
}

const actionColWidth = useRowActionColWidth(rows, rowActionsOf)

function triggerRowAction(row: MfgReceiptView, key: RowActionKey) {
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

function handleMoreCommand(row: MfgReceiptView, cmd: string | number | Record<string, unknown>) {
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
        <el-form-item :label="t('mfg.receipt.search.billNo')">
          <el-input v-model="query.billNo" :placeholder="t('mfg.receipt.search.billNoPlaceholder')" clearable style="width: 200px" @keyup.enter="search" />
        </el-form-item>
        <el-form-item :label="t('mfg.common.fields.status')">
          <el-select v-model="query.docStatus" :placeholder="t('mfg.common.placeholders.all')" clearable style="width: 120px">
            <el-option v-for="o in DOC_STATUS_OPTIONS" :key="o.value" :label="o.label" :value="o.value" />
          </el-select>
        </el-form-item>
        <el-form-item>
          <el-button type="primary" :icon="Search" @click="search">{{ t('mfg.common.actions.search') }}</el-button>
          <el-button :icon="Refresh" @click="reset">{{ t('mfg.common.actions.reset') }}</el-button>
        </el-form-item>
      </el-form>
    </template>

    <template #toolbar>
      <el-button v-perm="'mfg:receipt:add'" type="primary" :icon="Plus" @click="openCreate">{{ t('mfg.receipt.createBtn') }}</el-button>
    </template>

    <el-table v-loading="loading" :data="rows" height="100%" border stripe>
      <el-table-column v-if="isListColVisible('billNo')" prop="billNo" :label="t('mfg.receipt.columns.billNo')" width="170" fixed="left">
        <template #default="{ row }">
          <el-link type="primary" @click="openDetail(row, 'view')">{{ row.billNo }}</el-link>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('billDate')" :label="t('mfg.receipt.columns.billDate')" width="110">
        <template #default="{ row }">{{ formatDate(row.billDate) }}</template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('orderBillNo')" prop="orderBillNo" :label="t('mfg.common.fields.orderBillNo')" min-width="160" show-overflow-tooltip />
      <el-table-column v-if="isListColVisible('totalGoodQty')" :label="t('mfg.receipt.columns.totalGoodQty')" width="110" align="right">
        <template #default="{ row }">{{ formatQty(row.totalGoodQty) }}</template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('totalScrapQty')" :label="t('mfg.receipt.columns.totalScrapQty')" width="110" align="right">
        <template #default="{ row }">{{ formatQty(row.totalScrapQty) }}</template>
      </el-table-column>
      <el-table-column v-if="canViewInvCost && isListColVisible('totalCostAmount')" :label="t('mfg.receipt.columns.totalCostAmount')" width="125" align="right">
        <template #default="{ row }">¥{{ formatMoney(row.totalCostAmount) }}</template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('docStatus')" :label="t('mfg.common.fields.status')" width="95" align="center">
        <template #default="{ row }">
          <el-tag :type="metaOf(DOC_STATUS_OPTIONS, row.docStatus).tagType" size="small">
            {{ metaOf(DOC_STATUS_OPTIONS, row.docStatus).label }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('remark')" prop="remark" :label="t('mfg.common.fields.remark')" min-width="160" show-overflow-tooltip />
      <el-table-column :label="t('mfg.common.fields.operation')" :width="actionColWidth" fixed="right">
        <template #default="{ row }">
          <div class="erp-row-actions">
            <el-button link type="primary" @click="openDetail(row, 'view')">{{ t('mfg.common.actions.detail') }}</el-button>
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
                {{ t('mfg.common.actions.more') }}<el-icon class="el-icon--right"><ArrowDown /></el-icon>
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
      <DocTraceDrawer v-model="traceVisible" bill-type="mfg_receipt" :bill-id="traceBillId" />
    </template>
  </ListPageLayout>
</template>
