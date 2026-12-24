<script setup lang="ts">
import { computed, onActivated, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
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
import {
  deleteOrderChange,
  formatMoney,
  formatQty,
  listOrderChanges,
  submitOrderChange,
  type PurOrderChange,
} from '@/modules/scm/pur/api'

const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const { canViewPurPrice } = useFieldPerm()

const ORDER_CHANGE_STATUS_OPTIONS = computed(() =>
  buildUnifiedStatusOptions(
    { done: t('pur.orderChange.statusDone') },
    ['draft', 'pending', 'rejected', 'done', 'voided'],
  ),
)

const {
  list: rows,
  total,
  loading,
  page,
  pageSize,
  query,
  load: refresh,
  search,
  reset,
} = useTable<PurOrderChange>(listOrderChanges, {
  orderBillNo: '',
  status: '',
})

let firstActivation = true
onMounted(() => {
  const prefillOrderId = typeof route.query.orderId === 'string' ? route.query.orderId : ''
  if (prefillOrderId) {
    router.replace({ path: '/pur/order-change/edit', query: { orderId: prefillOrderId } })
    return
  }
  const qBillNo = typeof route.query.billNo === 'string' ? route.query.billNo : ''
  if (qBillNo) query.orderBillNo = qBillNo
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
  router.push('/pur/order-change/edit')
}

function openDetail(row: PurOrderChange) {
  router.push({ path: '/pur/order-change/edit', query: { id: row.id, mode: 'view' } })
}

async function handleSubmit(row: PurOrderChange) {
  await ElMessageBox.confirm(
    t('pur.orderChange.submitConfirm', { billNo: row.billNo }),
    t('pur.common.messages.submitConfirmTitle'),
    { type: 'warning' },
  )
  const res = await submitOrderChange(row.id)
  ElMessage.success(res.docStatus === 'pending' ? t('pur.common.messages.submitPending') : t('pur.orderChange.submitAutoEffective'))
  refresh()
}

async function handleDelete(row: PurOrderChange) {
  await ElMessageBox.confirm(t('pur.orderChange.deleteConfirm', { billNo: row.billNo }), t('pur.common.messages.deleteConfirmTitle'), { type: 'warning' })
  await deleteOrderChange(row.id)
  ElMessage.success(t('pur.common.messages.deleteSuccess'))
  refresh()
}

// ==================== 追溯 ====================

const traceVisible = ref(false)
const traceBillId = ref('')
function openTrace(row: PurOrderChange) {
  traceBillId.value = row.id
  traceVisible.value = true
}

const allListColumns = computed<ColumnDef[]>(() => [
  { key: 'billNo', label: t('pur.orderChange.colBillNo'), locked: true },
  { key: 'orderBillNo', label: t('pur.orderChange.colOrderBillNo') },
  { key: 'changeSeq', label: t('pur.orderChange.colChangeSeq') },
  { key: 'supplierName', label: t('pur.common.fields.supplier') },
  { key: 'qtyChange', label: t('pur.orderChange.colQtyChange') },
  { key: 'amountChange', label: t('pur.orderChange.colAmountChange') },
  { key: 'changeReason', label: t('pur.orderChange.colChangeReason') },
  { key: 'docStatus', label: t('pur.orderChange.colDocStatus') },
])

const listColumnDefs = computed<ColumnDef[]>(() =>
  allListColumns.value.filter((c) => {
    if (c.key === 'amountChange' && !canViewPurPrice.value) return false
    return true
  }),
)

const {
  visibleKeys: listVisibleKeys,
  isVisible: isListColVisible,
  resetColumns: resetListColumns,
} = useColumnConfig('pur.order_change.list', allListColumns.value)

type RowActionKey = 'submit' | 'trace' | 'delete'

interface RowActionItem {
  key: RowActionKey
  label: string
  type?: 'primary' | 'success' | 'warning' | 'danger' | 'info'
  danger?: boolean
  divided?: boolean
}

function getRowActionLayout(row: PurOrderChange): {
  primary: RowActionItem | null
  inlineExtra: RowActionItem | null
  more: RowActionItem[]
} {
  const candidates: RowActionItem[] = []
  if ((row.docStatus === 'draft' || row.docStatus === 'rejected') && hasPerm('pur:order_change:submit')) {
    candidates.push({ key: 'submit', label: t('pur.common.actions.submit'), type: 'primary' })
  }
  candidates.push({ key: 'trace', label: t('pur.orderChange.traceBtn'), type: 'primary' })
  if (row.docStatus === 'draft' && hasPerm('pur:order_change:remove')) {
    candidates.push({ key: 'delete', label: t('pur.common.actions.delete'), type: 'danger', danger: true, divided: true })
  }

  const primaryOrder: RowActionKey[] = ['submit', 'trace']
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

function rowActionsOf(row: PurOrderChange) {
  return rowActionMap.value.get(row.id) ?? getRowActionLayout(row)
}

const actionColWidth = useRowActionColWidth(rows, rowActionsOf)

function triggerRowAction(row: PurOrderChange, key: RowActionKey) {
  switch (key) {
    case 'submit':
      void handleSubmit(row)
      break
    case 'trace':
      openTrace(row)
      break
    case 'delete':
      void handleDelete(row)
      break
  }
}

function handleMoreCommand(row: PurOrderChange, cmd: string | number | Record<string, unknown>) {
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
        <el-form-item :label="t('pur.orderChange.searchBillNoLabel')">
          <el-input v-model="query.orderBillNo" :placeholder="t('pur.orderChange.searchBillNoPlaceholder')" clearable style="width: 200px" @keyup.enter="search" />
        </el-form-item>
        <el-form-item :label="t('pur.common.fields.status')">
          <el-select v-model="query.status" :placeholder="t('pur.orderChange.allStatusPlaceholder')" clearable style="width: 120px">
            <el-option v-for="o in ORDER_CHANGE_STATUS_OPTIONS" :key="o.value" :label="o.label" :value="o.value" />
          </el-select>
        </el-form-item>
        <el-form-item>
          <el-button type="primary" :icon="Search" @click="search">{{ t('pur.common.actions.search') }}</el-button>
          <el-button :icon="Refresh" @click="reset">{{ t('pur.common.actions.reset') }}</el-button>
        </el-form-item>
      </el-form>
    </template>

    <template #toolbar>
      <el-button v-perm="'pur:order_change:add'" type="primary" :icon="Plus" @click="openCreate">{{ t('pur.orderChange.createBtn') }}</el-button>
    </template>

    <el-table v-loading="loading" :data="rows" height="100%" border stripe>
      <el-table-column v-if="isListColVisible('billNo')" prop="billNo" :label="t('pur.orderChange.colBillNo')" width="170" fixed="left">
        <template #default="{ row }">
          <el-link type="primary" @click="openDetail(row)">{{ row.billNo }}</el-link>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('orderBillNo')" prop="orderBillNo" :label="t('pur.orderChange.colOrderBillNo')" min-width="160" show-overflow-tooltip>
        <template #default="{ row }">
          <el-link type="info" @click="router.push({ path: '/pur/order', query: { billNo: row.orderBillNo } })">
            {{ row.orderBillNo }}
          </el-link>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('changeSeq')" prop="changeSeq" :label="t('pur.orderChange.colChangeSeq')" width="85" align="center">
        <template #default="{ row }">{{ t('pur.orderChange.changeSeqText', { seq: row.changeSeq }) }}</template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('supplierName')" prop="supplierName" :label="t('pur.common.fields.supplier')" min-width="150" show-overflow-tooltip />
      <el-table-column v-if="isListColVisible('qtyChange')" :label="t('pur.orderChange.colQtyChange')" width="145" align="right">
        <template #default="{ row }">
          <span class="tabular-nums">{{ formatQty(row.oldTotalQty) }} → {{ formatQty(row.newTotalQty) }}</span>
        </template>
      </el-table-column>
      <el-table-column v-if="canViewPurPrice && isListColVisible('amountChange')" :label="t('pur.orderChange.colAmountChange')" width="185" align="right">
        <template #default="{ row }">
          <span class="tabular-nums">¥{{ formatMoney(row.oldAmountWithTax) }} → ¥{{ formatMoney(row.newAmountWithTax) }}</span>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('changeReason')" prop="changeReason" :label="t('pur.orderChange.colChangeReason')" min-width="160" show-overflow-tooltip />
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
      <DocTraceDrawer v-model="traceVisible" bill-type="pur_order_change" :bill-id="traceBillId" />
    </template>
  </ListPageLayout>
</template>
