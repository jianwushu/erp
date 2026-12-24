<script setup lang="ts">
import { computed, onActivated, onMounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { ElMessage, ElMessageBox } from 'element-plus'
import { ArrowDown, Plus, Refresh, Search } from '@element-plus/icons-vue'
import { hasPerm } from '@/kernel/directives/perm'
import { useTable } from '@/kernel/composables/useTable'
import {
  DocTraceDrawer,
  ListPageLayout,
  useColumnConfig,
  useRowActionColWidth,
  type ColumnDef,
} from '@/erp-kit'
import {
  auditMfgOrderChange,
  deleteMfgOrderChange,
  DOC_STATUS_OPTIONS,
  formatDate,
  formatQty,
  listMfgOrderChanges,
  metaOf,
  type MfgOrderChange,
} from '@/modules/scm/mfg/api'

const route = useRoute()
const router = useRouter()
const { t } = useI18n()

const { list: rows, total, loading, page, pageSize, query, load: refresh, search, reset } = useTable<MfgOrderChange>(
  listMfgOrderChanges,
  { orderBillNo: '', docStatus: '' },
)

onMounted(() => {
  const prefillOrderId =
    (typeof route.query.orderId === 'string' && route.query.orderId) ||
    (typeof route.query.moId === 'string' && route.query.moId) ||
    ''
  if (prefillOrderId) {
    router.replace({ path: '/mfg/order-change/edit', query: { orderId: prefillOrderId } })
    return
  }
  const qBillNo = typeof route.query.billNo === 'string' ? route.query.billNo : ''
  if (qBillNo) query.orderBillNo = qBillNo
  refresh()
})

onActivated(() => {
  refresh()
})

function openCreate(prefillOrderId = '') {
  router.push({
    path: '/mfg/order-change/edit',
    query: prefillOrderId ? { orderId: prefillOrderId } : undefined,
  })
}

function openDetail(row: MfgOrderChange) {
  router.push({ path: '/mfg/order-change/edit', query: { id: row.id, mode: 'view' } })
}

async function handleAudit(row: MfgOrderChange) {
  await ElMessageBox.confirm(
    t('mfg.orderChange.confirm.audit', { billNo: row.billNo, orderBillNo: row.orderBillNo }),
    t('mfg.common.confirm.auditTitle'),
    { type: 'warning' },
  )
  await auditMfgOrderChange(row.id)
  ElMessage.success(t('mfg.orderChange.messages.audited'))
  refresh()
}

async function handleDelete(row: MfgOrderChange) {
  await ElMessageBox.confirm(
    t('mfg.orderChange.confirm.delete', { billNo: row.billNo }),
    t('mfg.common.confirm.deleteTitle'),
    { type: 'warning' },
  )
  await deleteMfgOrderChange(row.id)
  ElMessage.success(t('mfg.common.messages.deleted'))
  refresh()
}

// ==================== 追溯 ====================

const traceVisible = ref(false)
const traceBillId = ref('')
function openTrace(row: MfgOrderChange) {
  traceBillId.value = row.id
  traceVisible.value = true
}

const allListColumns: ColumnDef[] = [
  { key: 'billNo', get label() { return t('mfg.orderChange.columns.billNo') }, locked: true },
  { key: 'orderBillNo', get label() { return t('mfg.orderChange.columns.orderBillNo') } },
  { key: 'item', get label() { return t('mfg.orderChange.columns.item') } },
  { key: 'billDate', get label() { return t('mfg.orderChange.columns.billDate') } },
  { key: 'changeSeq', get label() { return t('mfg.orderChange.columns.changeSeq') } },
  { key: 'planQty', get label() { return t('mfg.orderChange.columns.planQtyDiff') } },
  { key: 'changeReason', get label() { return t('mfg.orderChange.columns.changeReason') } },
  { key: 'docStatus', get label() { return t('mfg.common.fields.approvalStatus') } },
]

const {
  visibleKeys: listVisibleKeys,
  isVisible: isListColVisible,
  resetColumns: resetListColumns,
} = useColumnConfig('mfg.order_change.list', allListColumns)

type RowActionKey = 'audit' | 'trace' | 'delete'

interface RowActionItem {
  key: RowActionKey
  label: string
  type?: 'primary' | 'success' | 'warning' | 'danger' | 'info'
  danger?: boolean
  divided?: boolean
}

function getRowActionLayout(row: MfgOrderChange): {
  primary: RowActionItem | null
  inlineExtra: RowActionItem | null
  more: RowActionItem[]
} {
  const candidates: RowActionItem[] = []
  if (row.docStatus === 'draft' && hasPerm('mfg:order_change:audit')) {
    candidates.push({ key: 'audit', label: t('mfg.common.actions.directAudit'), type: 'success' })
  }
  candidates.push({ key: 'trace', label: t('mfg.common.actions.trace'), type: 'primary' })
  if (row.docStatus === 'draft' && hasPerm('mfg:order_change:remove')) {
    candidates.push({ key: 'delete', label: t('mfg.common.actions.delete'), type: 'danger', danger: true, divided: true })
  }

  const primaryOrder: RowActionKey[] = ['audit', 'trace']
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

function rowActionsOf(row: MfgOrderChange) {
  return rowActionMap.value.get(row.id) ?? getRowActionLayout(row)
}

const actionColWidth = useRowActionColWidth(rows, rowActionsOf)

function triggerRowAction(row: MfgOrderChange, key: RowActionKey) {
  switch (key) {
    case 'audit':
      void handleAudit(row)
      break
    case 'trace':
      openTrace(row)
      break
    case 'delete':
      void handleDelete(row)
      break
  }
}

function handleMoreCommand(row: MfgOrderChange, cmd: string | number | Record<string, unknown>) {
  triggerRowAction(row, cmd as RowActionKey)
}
</script>

<template>
  <ListPageLayout
    v-model:visible-keys="listVisibleKeys"
    v-model:page="page"
    v-model:page-size="pageSize"
    :loading="loading"
    :columns="allListColumns"
    :total="total"
    @refresh="refresh"
    @page-change="refresh"
    @reset-columns="resetListColumns"
  >
    <template #search>
      <el-form :inline="true" :model="query" @submit.prevent="search">
        <el-form-item :label="t('mfg.common.fields.billNo')">
          <el-input v-model="query.orderBillNo" :placeholder="t('mfg.orderChange.search.billNoPlaceholder')" clearable style="width: 200px" @keyup.enter="search" />
        </el-form-item>
        <el-form-item :label="t('mfg.common.fields.approvalStatus')">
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
      <el-button v-perm="'mfg:order_change:add'" type="primary" :icon="Plus" @click="openCreate()">{{ t('mfg.orderChange.createBtn') }}</el-button>
    </template>

    <el-table v-loading="loading" :data="rows" height="100%" border stripe>
      <el-table-column v-if="isListColVisible('billNo')" prop="billNo" :label="t('mfg.orderChange.columns.billNo')" width="170" fixed="left">
        <template #default="{ row }">
          <el-link type="primary" @click="openDetail(row)">{{ row.billNo }}</el-link>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('orderBillNo')" prop="orderBillNo" :label="t('mfg.orderChange.columns.orderBillNo')" min-width="160" show-overflow-tooltip>
        <template #default="{ row }">
          <el-link type="info" @click="router.push({ path: '/mfg/order', query: { billNo: row.orderBillNo } })">
            {{ row.orderBillNo }}
          </el-link>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('item')" :label="t('mfg.orderChange.columns.item')" min-width="180" show-overflow-tooltip>
        <template #default="{ row }">{{ row.itemCode }} {{ row.itemName }}</template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('billDate')" :label="t('mfg.orderChange.columns.billDate')" width="110">
        <template #default="{ row }">{{ formatDate(row.billDate) }}</template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('changeSeq')" prop="changeSeq" :label="t('mfg.orderChange.columns.changeSeq')" width="90" align="center">
        <template #default="{ row }">{{ t('mfg.orderChange.changeSeqCell', { seq: row.changeSeq }) }}</template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('planQty')" :label="t('mfg.orderChange.columns.planQtyDiff')" width="145" align="right">
        <template #default="{ row }">
          <span class="tabular-nums">{{ formatQty(row.oldPlanQty) }} → {{ formatQty(row.newPlanQty) }}</span>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('changeReason')" prop="changeReason" :label="t('mfg.orderChange.columns.changeReason')" min-width="170" show-overflow-tooltip />
      <el-table-column v-if="isListColVisible('docStatus')" :label="t('mfg.common.fields.approvalStatus')" width="95" align="center">
        <template #default="{ row }">
          <el-tag :type="metaOf(DOC_STATUS_OPTIONS, row.docStatus).tagType" size="small">
            {{ metaOf(DOC_STATUS_OPTIONS, row.docStatus).label }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column :label="t('mfg.common.fields.operation')" :width="actionColWidth" fixed="right">
        <template #default="{ row }">
          <div class="erp-row-actions">
            <el-button link type="primary" @click="openDetail(row)">{{ t('mfg.common.actions.detail') }}</el-button>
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
      <DocTraceDrawer v-model="traceVisible" bill-type="mfg_order_change" :bill-id="traceBillId" />
    </template>
  </ListPageLayout>
</template>
