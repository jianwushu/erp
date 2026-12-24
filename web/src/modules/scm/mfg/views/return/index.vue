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
  auditMfgReturn,
  deleteMfgReturn,
  DOC_STATUS_OPTIONS,
  formatDate,
  formatMoney,
  formatQty,
  listMfgReturns,
  metaOf,
  RETURN_TYPE_OPTIONS,
  unauditMfgReturn,
  type MfgReturnView,
} from '@/modules/scm/mfg/api'

const router = useRouter()
const { t } = useI18n()
const { canViewInvCost } = useFieldPerm()

const { list: rows, total, loading, page, pageSize, query, load: refresh, search, reset } = useTable<MfgReturnView>(
  listMfgReturns,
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
  router.push('/mfg/return/edit')
}

function openDetail(row: MfgReturnView, mode: 'edit' | 'view') {
  router.push({
    path: '/mfg/return/edit',
    query: mode === 'view' ? { id: row.id, mode: 'view' } : { id: row.id },
  })
}

async function handleAudit(row: MfgReturnView) {
  await ElMessageBox.confirm(
    t('mfg.return.confirm.audit', { billNo: row.billNo }),
    t('mfg.common.confirm.auditPostTitle'),
  )
  await auditMfgReturn(row.id)
  ElMessage.success(t('mfg.return.messages.audited'))
  refresh()
}

async function handleUnaudit(row: MfgReturnView) {
  await ElMessageBox.confirm(
    t('mfg.return.confirm.unaudit', { billNo: row.billNo }),
    t('mfg.common.confirm.unauditTitle'),
    { type: 'warning' },
  )
  await unauditMfgReturn(row.id)
  ElMessage.success(t('mfg.common.messages.unauditedReversal'))
  refresh()
}

async function handleDelete(row: MfgReturnView) {
  await ElMessageBox.confirm(
    t('mfg.return.confirm.delete', { billNo: row.billNo }),
    t('mfg.common.confirm.deleteTitle'),
    { type: 'warning' },
  )
  await deleteMfgReturn(row.id)
  ElMessage.success(t('mfg.common.messages.deleted'))
  refresh()
}

const traceVisible = ref(false)
const traceBillId = ref('')
function openTrace(row: MfgReturnView) {
  traceBillId.value = row.id
  traceVisible.value = true
}

const allListColumns: ColumnDef[] = [
  { key: 'billNo', get label() { return t('mfg.return.columns.billNo') }, locked: true },
  { key: 'billDate', get label() { return t('mfg.return.columns.billDate') } },
  { key: 'orderBillNo', get label() { return t('mfg.common.fields.orderBillNo') } },
  { key: 'returnType', get label() { return t('mfg.return.columns.returnType') } },
  { key: 'totalQty', get label() { return t('mfg.return.columns.totalQty') } },
  { key: 'totalCostAmount', get label() { return t('mfg.return.columns.totalCostAmount') } },
  { key: 'returnReason', get label() { return t('mfg.return.columns.returnReason') } },
  { key: 'docStatus', get label() { return t('mfg.common.fields.status') } },
]

const listColumnDefs = computed<ColumnDef[]>(() =>
  allListColumns.filter((c) => !(c.key === 'totalCostAmount' && !canViewInvCost.value)),
)

const {
  visibleKeys: listVisibleKeys,
  isVisible: isListColVisible,
  resetColumns: resetListColumns,
} = useColumnConfig('mfg.return.list', allListColumns)

type RowActionKey = 'edit' | 'audit' | 'unaudit' | 'trace' | 'delete'

interface RowActionItem {
  key: RowActionKey
  label: string
  type?: 'primary' | 'success' | 'warning' | 'danger' | 'info'
  danger?: boolean
  divided?: boolean
}

function getRowActionLayout(row: MfgReturnView): {
  primary: RowActionItem | null
  inlineExtra: RowActionItem | null
  more: RowActionItem[]
} {
  const candidates: RowActionItem[] = []
  if ((row.docStatus === 'draft' || row.docStatus === 'rejected') && hasPerm('mfg:return:edit')) {
    candidates.push({ key: 'edit', label: t('mfg.common.actions.edit'), type: 'primary' })
  }
  if (row.docStatus === 'draft' && hasPerm('mfg:return:audit')) {
    candidates.push({ key: 'audit', label: t('mfg.common.actions.auditPost'), type: 'success' })
  }
  if (row.docStatus === 'approved' && row.canUnaudit !== false && hasPerm('mfg:return:unaudit')) {
    candidates.push({ key: 'unaudit', label: t('mfg.common.actions.unaudit'), type: 'warning' })
  }
  candidates.push({ key: 'trace', label: t('mfg.common.actions.trace'), type: 'primary' })
  if (row.docStatus === 'draft' && hasPerm('mfg:return:remove')) {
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

function rowActionsOf(row: MfgReturnView) {
  return rowActionMap.value.get(row.id) ?? getRowActionLayout(row)
}

const actionColWidth = useRowActionColWidth(rows, rowActionsOf)

function triggerRowAction(row: MfgReturnView, key: RowActionKey) {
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

function handleMoreCommand(row: MfgReturnView, cmd: string | number | Record<string, unknown>) {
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
        <el-form-item :label="t('mfg.return.search.billNo')">
          <el-input v-model="query.billNo" :placeholder="t('mfg.return.search.billNoPlaceholder')" clearable style="width: 200px" @keyup.enter="search" />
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
      <el-button v-perm="'mfg:return:add'" type="primary" :icon="Plus" @click="openCreate">{{ t('mfg.return.createBtn') }}</el-button>
    </template>

    <el-table v-loading="loading" :data="rows" height="100%" border stripe>
      <el-table-column v-if="isListColVisible('billNo')" prop="billNo" :label="t('mfg.return.columns.billNo')" width="170" fixed="left">
        <template #default="{ row }">
          <el-link type="primary" @click="openDetail(row, 'view')">{{ row.billNo }}</el-link>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('billDate')" :label="t('mfg.return.columns.billDate')" width="110">
        <template #default="{ row }">{{ formatDate(row.billDate) }}</template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('orderBillNo')" prop="orderBillNo" :label="t('mfg.common.fields.orderBillNo')" min-width="160" show-overflow-tooltip />
      <el-table-column v-if="isListColVisible('returnType')" :label="t('mfg.return.columns.returnType')" width="120" align="center">
        <template #default="{ row }">
          <el-tag :type="metaOf(RETURN_TYPE_OPTIONS, row.returnType || 'surplus').tagType" size="small">
            {{ metaOf(RETURN_TYPE_OPTIONS, row.returnType || 'surplus').label }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('totalQty')" :label="t('mfg.return.columns.totalQty')" width="105" align="right">
        <template #default="{ row }">{{ formatQty(row.totalQty) }}</template>
      </el-table-column>
      <el-table-column v-if="canViewInvCost && isListColVisible('totalCostAmount')" :label="t('mfg.return.columns.totalCostAmount')" width="125" align="right">
        <template #default="{ row }">¥{{ formatMoney(row.totalCostAmount) }}</template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('returnReason')" prop="returnReason" :label="t('mfg.return.columns.returnReason')" min-width="160" show-overflow-tooltip />
      <el-table-column v-if="isListColVisible('docStatus')" :label="t('mfg.common.fields.status')" width="95" align="center">
        <template #default="{ row }">
          <el-tag :type="metaOf(DOC_STATUS_OPTIONS, row.docStatus).tagType" size="small">
            {{ metaOf(DOC_STATUS_OPTIONS, row.docStatus).label }}
          </el-tag>
        </template>
      </el-table-column>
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
      <DocTraceDrawer v-model="traceVisible" bill-type="mfg_return" :bill-id="traceBillId" />
    </template>
  </ListPageLayout>
</template>
