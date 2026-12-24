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
  auditMfgPick,
  deleteMfgPick,
  DOC_STATUS_OPTIONS,
  formatDate,
  formatMoney,
  formatQty,
  listMfgPicks,
  metaOf,
  PICK_TYPE_OPTIONS,
  pushReceiptFromPick,
  pushReturnFromPick,
  unauditMfgPick,
  type MfgPickView,
} from '@/modules/scm/mfg/api'

const router = useRouter()
const { t } = useI18n()
const { canViewInvCost } = useFieldPerm()

const { list: rows, total, loading, page, pageSize, query, load: refresh, search, reset } = useTable<MfgPickView>(
  listMfgPicks,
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
  router.push('/mfg/pick/edit')
}

function openDetail(row: MfgPickView, mode: 'edit' | 'view') {
  router.push({
    path: '/mfg/pick/edit',
    query: mode === 'view' ? { id: row.id, mode: 'view' } : { id: row.id },
  })
}

async function handleAudit(row: MfgPickView) {
  await ElMessageBox.confirm(
    t('mfg.pick.confirm.audit', { billNo: row.billNo }),
    t('mfg.common.confirm.auditPostTitle'),
  )
  await auditMfgPick(row.id)
  ElMessage.success(t('mfg.pick.messages.audited'))
  refresh()
}

async function handleUnaudit(row: MfgPickView) {
  await ElMessageBox.confirm(
    t('mfg.pick.confirm.unaudit', { billNo: row.billNo }),
    t('mfg.common.confirm.unauditTitle'),
    { type: 'warning' },
  )
  await unauditMfgPick(row.id)
  ElMessage.success(t('mfg.common.messages.unauditedReversal'))
  refresh()
}

async function handleDelete(row: MfgPickView) {
  await ElMessageBox.confirm(
    t('mfg.pick.confirm.delete', { billNo: row.billNo }),
    t('mfg.common.confirm.deleteTitle'),
    { type: 'warning' },
  )
  await deleteMfgPick(row.id)
  ElMessage.success(t('mfg.common.messages.deleted'))
  refresh()
}

const canPushReturn = (row: MfgPickView) => row.docStatus === 'approved' && Number(row.remainReturnQty || 0) > 0
const canPushReceipt = (row: MfgPickView) => row.docStatus === 'approved' && Number(row.remainReceiptQty || 0) > 0
const canUnaudit = (row: MfgPickView) => row.docStatus === 'approved' && row.canUnaudit !== false

async function handlePushReturn(row: MfgPickView) {
  const res = await pushReturnFromPick(row.id)
  ElMessage.success(t('mfg.pick.messages.pushReturnSuccess', { billNo: res.billNo }))
  refresh()
  router.push({ path: '/mfg/return/edit', query: { id: res.id } })
}

async function handlePushReceipt(row: MfgPickView) {
  const res = await pushReceiptFromPick(row.id)
  ElMessage.success(t('mfg.pick.messages.pushReceiptSuccess', { billNo: res.billNo }))
  refresh()
  router.push({ path: '/mfg/receipt/edit', query: { id: res.id } })
}

const traceVisible = ref(false)
const traceBillId = ref('')
function openTrace(row: MfgPickView) {
  traceBillId.value = row.id
  traceVisible.value = true
}

const allListColumns: ColumnDef[] = [
  { key: 'billNo', get label() { return t('mfg.pick.columns.billNo') }, locked: true },
  { key: 'billDate', get label() { return t('mfg.pick.columns.billDate') } },
  { key: 'orderBillNo', get label() { return t('mfg.common.fields.orderBillNo') } },
  { key: 'pickType', get label() { return t('mfg.pick.columns.pickType') } },
  { key: 'totalQty', get label() { return t('mfg.pick.columns.totalQty') } },
  { key: 'totalCostAmount', get label() { return t('mfg.pick.columns.totalCostAmount') } },
  { key: 'docStatus', get label() { return t('mfg.common.fields.status') } },
  { key: 'overReason', get label() { return t('mfg.pick.columns.overReasonRemark') } },
]

const listColumnDefs = computed<ColumnDef[]>(() =>
  allListColumns.filter((c) => !(c.key === 'totalCostAmount' && !canViewInvCost.value)),
)

const {
  visibleKeys: listVisibleKeys,
  isVisible: isListColVisible,
  resetColumns: resetListColumns,
} = useColumnConfig('mfg.pick.list', allListColumns)

type RowActionKey = 'edit' | 'audit' | 'pushReturn' | 'pushReceipt' | 'unaudit' | 'trace' | 'delete'

interface RowActionItem {
  key: RowActionKey
  label: string
  type?: 'primary' | 'success' | 'warning' | 'danger' | 'info'
  danger?: boolean
  divided?: boolean
}

function getRowActionLayout(row: MfgPickView): {
  primary: RowActionItem | null
  inlineExtra: RowActionItem | null
  more: RowActionItem[]
} {
  const candidates: RowActionItem[] = []
  if ((row.docStatus === 'draft' || row.docStatus === 'rejected') && hasPerm('mfg:pick:edit')) {
    candidates.push({ key: 'edit', label: t('mfg.common.actions.edit'), type: 'primary' })
  }
  if (row.docStatus === 'draft' && hasPerm('mfg:pick:audit')) {
    candidates.push({ key: 'audit', label: t('mfg.common.actions.auditPost'), type: 'success' })
  }
  if (canPushReturn(row) && hasPerm('mfg:return:add')) {
    candidates.push({ key: 'pushReturn', label: t('mfg.pick.actions.pushReturn'), type: 'warning' })
  }
  if (canPushReceipt(row) && hasPerm('mfg:receipt:add')) {
    candidates.push({ key: 'pushReceipt', label: t('mfg.pick.actions.pushReceipt'), type: 'success' })
  }
  if (canUnaudit(row) && hasPerm('mfg:pick:unaudit')) {
    candidates.push({ key: 'unaudit', label: t('mfg.common.actions.unaudit'), type: 'warning' })
  }
  candidates.push({ key: 'trace', label: t('mfg.common.actions.trace'), type: 'primary' })
  if (row.docStatus === 'draft' && hasPerm('mfg:pick:remove')) {
    candidates.push({ key: 'delete', label: t('mfg.common.actions.delete'), type: 'danger', danger: true, divided: true })
  }

  const primaryOrder: RowActionKey[] = ['edit', 'audit', 'pushReturn', 'pushReceipt']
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

function rowActionsOf(row: MfgPickView) {
  return rowActionMap.value.get(row.id) ?? getRowActionLayout(row)
}

const actionColWidth = useRowActionColWidth(rows, rowActionsOf)

function triggerRowAction(row: MfgPickView, key: RowActionKey) {
  switch (key) {
    case 'edit':
      openDetail(row, 'edit')
      break
    case 'audit':
      void handleAudit(row)
      break
    case 'pushReturn':
      void handlePushReturn(row)
      break
    case 'pushReceipt':
      void handlePushReceipt(row)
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

function handleMoreCommand(row: MfgPickView, cmd: string | number | Record<string, unknown>) {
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
        <el-form-item :label="t('mfg.pick.search.billNo')">
          <el-input v-model="query.billNo" :placeholder="t('mfg.pick.search.billNoPlaceholder')" clearable style="width: 200px" @keyup.enter="search" />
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
      <el-button v-perm="'mfg:pick:add'" type="primary" :icon="Plus" @click="openCreate">{{ t('mfg.pick.createBtn') }}</el-button>
    </template>

    <el-table v-loading="loading" :data="rows" height="100%" border stripe>
      <el-table-column v-if="isListColVisible('billNo')" prop="billNo" :label="t('mfg.pick.columns.billNo')" width="170" fixed="left">
        <template #default="{ row }">
          <el-link type="primary" @click="openDetail(row, 'view')">{{ row.billNo }}</el-link>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('billDate')" :label="t('mfg.pick.columns.billDate')" width="110">
        <template #default="{ row }">{{ formatDate(row.billDate) }}</template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('orderBillNo')" prop="orderBillNo" :label="t('mfg.common.fields.orderBillNo')" min-width="160" show-overflow-tooltip />
      <el-table-column v-if="isListColVisible('pickType')" :label="t('mfg.pick.columns.pickType')" width="105" align="center">
        <template #default="{ row }">
          <el-tag :type="row.isOverPick ? 'danger' : metaOf(PICK_TYPE_OPTIONS, row.pickType).tagType" size="small">
            {{ row.isOverPick ? t('mfg.common.pickType.over') : metaOf(PICK_TYPE_OPTIONS, row.pickType).label }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('totalQty')" :label="t('mfg.pick.columns.totalQty')" width="105" align="right">
        <template #default="{ row }">{{ formatQty(row.totalQty) }}</template>
      </el-table-column>
      <el-table-column v-if="canViewInvCost && isListColVisible('totalCostAmount')" :label="t('mfg.pick.columns.totalCostAmount')" width="125" align="right">
        <template #default="{ row }">¥{{ formatMoney(row.totalCostAmount) }}</template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('docStatus')" :label="t('mfg.common.fields.status')" width="95" align="center">
        <template #default="{ row }">
          <el-tag :type="metaOf(DOC_STATUS_OPTIONS, row.docStatus).tagType" size="small">
            {{ metaOf(DOC_STATUS_OPTIONS, row.docStatus).label }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('overReason')" :label="t('mfg.pick.columns.overReasonRemark')" min-width="170" show-overflow-tooltip>
        <template #default="{ row }">{{ row.overReason || row.remark || '-' }}</template>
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
      <DocTraceDrawer v-model="traceVisible" bill-type="mfg_pick" :bill-id="traceBillId" />
    </template>
  </ListPageLayout>
</template>
