<script setup lang="ts">
import { computed, onActivated, onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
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
} from '../../api'

const router = useRouter()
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
    `确认审核生产领料单「${row.billNo}」？审核将立即按发料仓扣减库存、核销工单预扣并累加材料成本。`,
    '审核过账确认',
  )
  await auditMfgPick(row.id)
  ElMessage.success('领料过账成功，已核销预扣并累加材料成本')
  refresh()
}

async function handleUnaudit(row: MfgPickView) {
  await ElMessageBox.confirm(`确认反审核生产领料单「${row.billNo}」？将自动红字冲销库存流水与材料成本。`, '反审核确认', {
    type: 'warning',
  })
  await unauditMfgPick(row.id)
  ElMessage.success('已反审核冲销')
  refresh()
}

async function handleDelete(row: MfgPickView) {
  await ElMessageBox.confirm(`确认删除生产领料单草稿「${row.billNo}」？`, '删除确认', { type: 'warning' })
  await deleteMfgPick(row.id)
  ElMessage.success('已删除')
  refresh()
}

const canPushReturn = (row: MfgPickView) => row.docStatus === 'approved' && Number(row.remainReturnQty || 0) > 0
const canPushReceipt = (row: MfgPickView) => row.docStatus === 'approved' && Number(row.remainReceiptQty || 0) > 0
const canUnaudit = (row: MfgPickView) => row.docStatus === 'approved' && row.canUnaudit !== false

async function handlePushReturn(row: MfgPickView) {
  const res = await pushReturnFromPick(row.id)
  ElMessage.success(`已生成生产退料单草稿：${res.billNo}`)
  refresh()
  router.push({ path: '/mfg/return/edit', query: { id: res.id } })
}

async function handlePushReceipt(row: MfgPickView) {
  const res = await pushReceiptFromPick(row.id)
  ElMessage.success(`已生成完工入库单草稿：${res.billNo}`)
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
  { key: 'billNo', label: '领料单号', locked: true },
  { key: 'billDate', label: '领料日期' },
  { key: 'orderBillNo', label: '生产单号' },
  { key: 'pickType', label: '领料类型' },
  { key: 'totalQty', label: '领料总量' },
  { key: 'totalCostAmount', label: '材料成本金额(未税)' },
  { key: 'docStatus', label: '状态' },
  { key: 'overReason', label: '超领原因/备注' },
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
    candidates.push({ key: 'edit', label: '编辑', type: 'primary' })
  }
  if (row.docStatus === 'draft' && hasPerm('mfg:pick:audit')) {
    candidates.push({ key: 'audit', label: '审核过账', type: 'success' })
  }
  if (canPushReturn(row) && hasPerm('mfg:return:add')) {
    candidates.push({ key: 'pushReturn', label: '下推退料', type: 'warning' })
  }
  if (canPushReceipt(row) && hasPerm('mfg:receipt:add')) {
    candidates.push({ key: 'pushReceipt', label: '下推入库', type: 'success' })
  }
  if (canUnaudit(row) && hasPerm('mfg:pick:unaudit')) {
    candidates.push({ key: 'unaudit', label: '反审核', type: 'warning' })
  }
  candidates.push({ key: 'trace', label: '追溯', type: 'primary' })
  if (row.docStatus === 'draft' && hasPerm('mfg:pick:remove')) {
    candidates.push({ key: 'delete', label: '删除', type: 'danger', danger: true, divided: true })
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
        <el-form-item label="领料单号">
          <el-input v-model="query.billNo" placeholder="MPK 单号 / 生产单号" clearable style="width: 200px" @keyup.enter="search" />
        </el-form-item>
        <el-form-item label="状态">
          <el-select v-model="query.docStatus" placeholder="全部" clearable style="width: 120px">
            <el-option v-for="o in DOC_STATUS_OPTIONS" :key="o.value" :label="o.label" :value="o.value" />
          </el-select>
        </el-form-item>
        <el-form-item>
          <el-button type="primary" :icon="Search" @click="search">查询</el-button>
          <el-button :icon="Refresh" @click="reset">重置</el-button>
        </el-form-item>
      </el-form>
    </template>

    <template #toolbar>
      <el-button v-perm="'mfg:pick:add'" type="primary" :icon="Plus" @click="openCreate">新建生产领料</el-button>
    </template>

    <el-table v-loading="loading" :data="rows" height="100%" border stripe>
      <el-table-column v-if="isListColVisible('billNo')" prop="billNo" label="领料单号" width="170" fixed="left">
        <template #default="{ row }">
          <el-link type="primary" @click="openDetail(row, 'view')">{{ row.billNo }}</el-link>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('billDate')" label="领料日期" width="110">
        <template #default="{ row }">{{ formatDate(row.billDate) }}</template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('orderBillNo')" prop="orderBillNo" label="生产单号" min-width="160" show-overflow-tooltip />
      <el-table-column v-if="isListColVisible('pickType')" label="领料类型" width="105" align="center">
        <template #default="{ row }">
          <el-tag :type="row.isOverPick ? 'danger' : metaOf(PICK_TYPE_OPTIONS, row.pickType).tagType" size="small">
            {{ row.isOverPick ? '超领' : metaOf(PICK_TYPE_OPTIONS, row.pickType).label }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('totalQty')" label="领料总量" width="105" align="right">
        <template #default="{ row }">{{ formatQty(row.totalQty) }}</template>
      </el-table-column>
      <el-table-column v-if="canViewInvCost && isListColVisible('totalCostAmount')" label="材料成本金额(未税)" width="125" align="right">
        <template #default="{ row }">¥{{ formatMoney(row.totalCostAmount) }}</template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('docStatus')" label="状态" width="95" align="center">
        <template #default="{ row }">
          <el-tag :type="metaOf(DOC_STATUS_OPTIONS, row.docStatus).tagType" size="small">
            {{ metaOf(DOC_STATUS_OPTIONS, row.docStatus).label }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('overReason')" label="超领原因/备注" min-width="170" show-overflow-tooltip>
        <template #default="{ row }">{{ row.overReason || row.remark || '-' }}</template>
      </el-table-column>
      <el-table-column label="操作" :width="actionColWidth" fixed="right">
        <template #default="{ row }">
          <div class="erp-row-actions">
            <el-button link type="primary" @click="openDetail(row, 'view')">详情</el-button>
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
      <DocTraceDrawer v-model="traceVisible" bill-type="mfg_pick" :bill-id="traceBillId" />
    </template>
  </ListPageLayout>
</template>
