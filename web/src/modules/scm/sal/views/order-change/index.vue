<script setup lang="ts">
import { computed, onActivated, onMounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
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
import {
  deleteOrderChange,
  formatMoney,
  formatQty,
  listOrderChanges,
  submitOrderChange,
  type SalOrderChange,
} from '@/modules/scm/sal/api'

const { t } = useI18n()
const STATUS_OPTIONS = computed(() =>
  buildUnifiedStatusOptions({ done: t('sal.orderChange.statusEffective') }, ['draft', 'pending', 'rejected', 'done']),
)

const route = useRoute()
const router = useRouter()
const { canViewSalPrice } = useFieldPerm()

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
} = useTable<SalOrderChange>(listOrderChanges, {
  orderBillNo: '',
  status: '',
})

function openCreate() {
  router.push('/sal/order-change/edit')
}

function openDetail(row: SalOrderChange) {
  router.push({ path: '/sal/order-change/edit', query: { id: row.id, mode: 'view' } })
}

async function handleSubmit(row: SalOrderChange) {
  await ElMessageBox.confirm(t('sal.orderChange.submitConfirm', { billNo: row.billNo }), t('sal.common.confirmSubmitTitle'))
  const res = await submitOrderChange(row.id)
  ElMessage.success(res.docStatus === 'pending' ? t('sal.common.submittedMsg') : t('sal.orderChange.effectiveDirectMsg'))
  refresh()
}

async function handleDelete(row: SalOrderChange) {
  await ElMessageBox.confirm(t('sal.orderChange.deleteConfirm', { billNo: row.billNo }), t('sal.common.confirmDeleteTitle'), { type: 'warning' })
  await deleteOrderChange(row.id)
  ElMessage.success(t('sal.common.deletedMsg'))
  refresh()
}

const traceVisible = ref(false)
const traceBillId = ref('')
function openTrace(row: SalOrderChange) {
  traceBillId.value = row.id
  traceVisible.value = true
}

const allListColumns: ColumnDef[] = [
  { key: 'billNo', get label() { return t('sal.orderChange.colBillNo') }, locked: true },
  { key: 'orderBillNo', get label() { return t('sal.orderChange.colOrderBillNo') } },
  { key: 'changeSeq', get label() { return t('sal.orderChange.colChangeSeq') } },
  { key: 'customerName', get label() { return t('sal.common.customer') } },
  { key: 'qtyChange', get label() { return t('sal.orderChange.colQtyChange') } },
  { key: 'amountChange', get label() { return t('sal.orderChange.colAmountChange') } },
  { key: 'changeReason', get label() { return t('sal.orderChange.colChangeReason') } },
  { key: 'docStatus', get label() { return t('sal.common.approvalStatus') } },
]

const listColumnDefs = computed<ColumnDef[]>(() =>
  allListColumns.filter((c) => {
    if (c.key === 'amountChange' && !canViewSalPrice.value) return false
    return true
  }),
)

const {
  visibleKeys: listVisibleKeys,
  isVisible: isListColVisible,
  resetColumns: resetListColumns,
} = useColumnConfig('sal.order_change.list', allListColumns)

type RowActionKey = 'submit' | 'trace' | 'delete'

interface RowActionItem {
  key: RowActionKey
  label: string
  type?: 'primary' | 'success' | 'warning' | 'danger' | 'info'
  danger?: boolean
  divided?: boolean
}

function getRowActionLayout(row: SalOrderChange): {
  primary: RowActionItem | null
  inlineExtra: RowActionItem | null
  more: RowActionItem[]
} {
  const candidates: RowActionItem[] = []
  if ((row.docStatus === 'draft' || row.docStatus === 'rejected') && hasPerm('sal:order_change:submit')) {
    candidates.push({ key: 'submit', label: t('sal.common.submitApproval'), type: 'primary' })
  }
  candidates.push({ key: 'trace', label: t('sal.common.trace'), type: 'primary' })
  if (row.docStatus === 'draft' && hasPerm('sal:order_change:remove')) {
    candidates.push({ key: 'delete', label: t('sal.common.delete'), type: 'danger', danger: true, divided: true })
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

function rowActionsOf(row: SalOrderChange) {
  return rowActionMap.value.get(row.id) ?? getRowActionLayout(row)
}

const actionColWidth = useRowActionColWidth(rows, rowActionsOf)

function triggerRowAction(row: SalOrderChange, key: RowActionKey) {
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

function handleMoreCommand(row: SalOrderChange, cmd: string | number | Record<string, unknown>) {
  triggerRowAction(row, cmd as RowActionKey)
}

let firstActivation = true
onMounted(() => {
  const prefillOrderId = typeof route.query.orderId === 'string' ? route.query.orderId : ''
  if (prefillOrderId) {
    router.replace({ path: '/sal/order-change/edit', query: { orderId: prefillOrderId } })
  } else {
    const prefillBillNo = typeof route.query.billNo === 'string' ? route.query.billNo : ''
    if (prefillBillNo) query.orderBillNo = prefillBillNo
  }
  refresh()
})

// 从专属编辑页保存返回或切回列表页签时刷新列表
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
        <el-form-item :label="t('sal.common.billNo')">
          <el-input v-model="query.orderBillNo" :placeholder="t('sal.orderChange.searchBillPlaceholder')" clearable style="width: 200px" @keyup.enter="search" />
        </el-form-item>
        <el-form-item :label="t('sal.common.status')">
          <el-select v-model="query.status" :placeholder="t('sal.common.all')" clearable style="width: 120px">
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
      <el-button v-perm="'sal:order_change:add'" type="primary" :icon="Plus" @click="openCreate">{{ t('sal.orderChange.createBtn') }}</el-button>
    </template>

    <el-table v-loading="loading" :data="rows" height="100%" border stripe>
      <el-table-column v-if="isListColVisible('billNo')" prop="billNo" :label="t('sal.orderChange.colBillNo')" width="170" fixed="left">
        <template #default="{ row }">
          <el-link type="primary" @click="openDetail(row)">{{ row.billNo }}</el-link>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('orderBillNo')" prop="orderBillNo" :label="t('sal.orderChange.colOrderBillNo')" min-width="160" show-overflow-tooltip />
      <el-table-column v-if="isListColVisible('changeSeq')" prop="changeSeq" :label="t('sal.orderChange.colChangeSeq')" width="85" align="center">
        <template #default="{ row }">{{ t('sal.common.changeSeqValue', { seq: row.changeSeq }) }}</template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('customerName')" prop="customerName" :label="t('sal.common.customer')" min-width="150" show-overflow-tooltip />
      <el-table-column v-if="isListColVisible('qtyChange')" :label="t('sal.orderChange.colQtyChange')" width="145" align="right">
        <template #default="{ row }">
          <span class="tabular-nums">{{ formatQty(row.oldTotalQty) }} → {{ formatQty(row.newTotalQty) }}</span>
        </template>
      </el-table-column>
      <el-table-column v-if="canViewSalPrice && isListColVisible('amountChange')" :label="t('sal.orderChange.colAmountChange')" width="185" align="right">
        <template #default="{ row }">
          <span class="tabular-nums">¥{{ formatMoney(row.oldAmountWithTax) }} → ¥{{ formatMoney(row.newAmountWithTax) }}</span>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('changeReason')" prop="changeReason" :label="t('sal.orderChange.colChangeReason')" min-width="160" show-overflow-tooltip />
      <el-table-column v-if="isListColVisible('docStatus')" :label="t('sal.common.status')" width="95" align="center">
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
      <DocTraceDrawer v-model="traceVisible" bill-type="sal_order_change" :bill-id="traceBillId" />
    </template>
  </ListPageLayout>
</template>
