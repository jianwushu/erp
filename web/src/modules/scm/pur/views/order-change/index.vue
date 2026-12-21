<script setup lang="ts">
import { computed, onActivated, onMounted, ref } from 'vue'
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
} from '../../api'

const route = useRoute()
const router = useRouter()
const { canViewPurPrice } = useFieldPerm()

const ORDER_CHANGE_STATUS_OPTIONS = buildUnifiedStatusOptions(
  { done: '已生效' },
  ['draft', 'pending', 'rejected', 'done', 'voided'],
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
    `确认提交采购订单变更单「${row.billNo}」审批？提交后将按审批流规则流转给采购经理。`,
    '提交审批',
    { type: 'warning' },
  )
  const res = await submitOrderChange(row.id)
  ElMessage.success(res.docStatus === 'pending' ? '已提交审批，等待审批人处理' : '无审批流，变更已直接生效')
  refresh()
}

async function handleDelete(row: PurOrderChange) {
  await ElMessageBox.confirm(`确认删除草稿变更单「${row.billNo}」？`, '删除确认', { type: 'warning' })
  await deleteOrderChange(row.id)
  ElMessage.success('已删除')
  refresh()
}

// ==================== 追溯 ====================

const traceVisible = ref(false)
const traceBillId = ref('')
function openTrace(row: PurOrderChange) {
  traceBillId.value = row.id
  traceVisible.value = true
}

const allListColumns: ColumnDef[] = [
  { key: 'billNo', label: '变更单号', locked: true },
  { key: 'orderBillNo', label: '原采购订单' },
  { key: 'changeSeq', label: '变更次序' },
  { key: 'supplierName', label: '供应商' },
  { key: 'qtyChange', label: '数量变化' },
  { key: 'amountChange', label: '含税总额变化' },
  { key: 'changeReason', label: '变更原因' },
  { key: 'docStatus', label: '审批状态' },
]

const listColumnDefs = computed<ColumnDef[]>(() =>
  allListColumns.filter((c) => {
    if (c.key === 'amountChange' && !canViewPurPrice.value) return false
    return true
  }),
)

const {
  visibleKeys: listVisibleKeys,
  isVisible: isListColVisible,
  resetColumns: resetListColumns,
} = useColumnConfig('pur.order_change.list', allListColumns)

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
    candidates.push({ key: 'submit', label: '提交审批', type: 'primary' })
  }
  candidates.push({ key: 'trace', label: '追溯', type: 'primary' })
  if (row.docStatus === 'draft' && hasPerm('pur:order_change:remove')) {
    candidates.push({ key: 'delete', label: '删除', type: 'danger', danger: true, divided: true })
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
        <el-form-item label="单号">
          <el-input v-model="query.orderBillNo" placeholder="变更单号 / 原订单号" clearable style="width: 200px" @keyup.enter="search" />
        </el-form-item>
        <el-form-item label="状态">
          <el-select v-model="query.status" placeholder="全部" clearable style="width: 120px">
            <el-option v-for="o in ORDER_CHANGE_STATUS_OPTIONS" :key="o.value" :label="o.label" :value="o.value" />
          </el-select>
        </el-form-item>
        <el-form-item>
          <el-button type="primary" :icon="Search" @click="search">查询</el-button>
          <el-button :icon="Refresh" @click="reset">重置</el-button>
        </el-form-item>
      </el-form>
    </template>

    <template #toolbar>
      <el-button v-perm="'pur:order_change:add'" type="primary" :icon="Plus" @click="openCreate">发起采购订单变更</el-button>
    </template>

    <el-table v-loading="loading" :data="rows" height="100%" border stripe>
      <el-table-column v-if="isListColVisible('billNo')" prop="billNo" label="变更单号" width="170" fixed="left">
        <template #default="{ row }">
          <el-link type="primary" @click="openDetail(row)">{{ row.billNo }}</el-link>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('orderBillNo')" prop="orderBillNo" label="原采购订单" min-width="160" show-overflow-tooltip>
        <template #default="{ row }">
          <el-link type="info" @click="router.push({ path: '/pur/order', query: { billNo: row.orderBillNo } })">
            {{ row.orderBillNo }}
          </el-link>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('changeSeq')" prop="changeSeq" label="变更次序" width="85" align="center">
        <template #default="{ row }">第 {{ row.changeSeq }} 次</template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('supplierName')" prop="supplierName" label="供应商" min-width="150" show-overflow-tooltip />
      <el-table-column v-if="isListColVisible('qtyChange')" label="数量变化" width="145" align="right">
        <template #default="{ row }">
          <span class="tabular-nums">{{ formatQty(row.oldTotalQty) }} → {{ formatQty(row.newTotalQty) }}</span>
        </template>
      </el-table-column>
      <el-table-column v-if="canViewPurPrice && isListColVisible('amountChange')" label="含税总额变化" width="185" align="right">
        <template #default="{ row }">
          <span class="tabular-nums">¥{{ formatMoney(row.oldAmountWithTax) }} → ¥{{ formatMoney(row.newAmountWithTax) }}</span>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('changeReason')" prop="changeReason" label="变更原因" min-width="160" show-overflow-tooltip />
      <el-table-column v-if="isListColVisible('docStatus')" label="状态" width="95" align="center">
        <template #default="{ row }">
          <el-tag :type="unifiedStatusMeta(row.status, row.statusLabel, row.statusTag).tagType" size="small">
            {{ unifiedStatusMeta(row.status, row.statusLabel, row.statusTag).label }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column label="操作" :width="actionColWidth" fixed="right">
        <template #default="{ row }">
          <div class="erp-row-actions">
            <el-button link type="primary" @click="openDetail(row)">详情</el-button>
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
                更多<el-icon class="el-icon--right"><ArrowDown /></el-icon>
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
