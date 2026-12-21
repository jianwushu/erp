<script setup lang="ts">
import { computed, onActivated, onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import { ArrowDown, Plus, Refresh, Search } from '@element-plus/icons-vue'
import { hasPerm } from '@/kernel/directives/perm'
import { useTable } from '@/kernel/composables/useTable'
import {
  ListPageLayout,
  useActionColWidth,
  useColumnConfig,
  useFieldPerm,
  type ActionLabelInput,
  type ColumnDef,
} from '@/erp-kit'
import {
  auditTransfer,
  deleteTransfer,
  DOC_STATUS_OPTIONS,
  formatDate,
  formatMoney,
  formatQty,
  getInvOptions,
  listTransfers,
  metaOf,
  receiveTransfer,
  TRANSFER_EXEC_OPTIONS,
  TRANSFER_MODE_OPTIONS,
  unauditTransfer,
  type InvTransferDoc,
  type InvWarehouseOption,
} from '../../api'

const router = useRouter()
const { canViewInvCost } = useFieldPerm()

const warehouses = ref<InvWarehouseOption[]>([])
let initialized = false

const whMap = computed(() => {
  const m = new Map<string, string>()
  for (const w of warehouses.value) m.set(w.id, w.whName)
  return m
})

const { loading, list, total, page, pageSize, query, load, search, reset } = useTable<
  InvTransferDoc,
  {
    fromWarehouseId: string
    toWarehouseId: string
    transferMode: string
    billNo: string
    docStatus: string
  }
>(listTransfers, {
  fromWarehouseId: '',
  toWarehouseId: '',
  transferMode: '',
  billNo: '',
  docStatus: '',
})

function openCreate() {
  router.push('/inv/transfer/edit')
}

function openEdit(row: InvTransferDoc) {
  router.push({ path: '/inv/transfer/edit', query: { id: row.id } })
}

function openView(row: InvTransferDoc) {
  router.push({ path: '/inv/transfer/edit', query: { id: row.id, mode: 'view' } })
}

async function handleAudit(row: InvTransferDoc) {
  const tip =
    row.transferMode === 'two_step'
      ? `确认审核两步调拨单「${row.billNo}」？将从调出仓出库并转入在途。`
      : `确认审核一步调拨单「${row.billNo}」？将同事务完成调出与调入。`
  await ElMessageBox.confirm(tip, '审核确认', { type: 'warning' })
  await auditTransfer(row.id)
  ElMessage.success('审核过账成功')
  await load()
}

async function handleReceive(row: InvTransferDoc) {
  await ElMessageBox.confirm(`确认接收在途调拨单「${row.billNo}」并入调入仓库？`, '调入确认', {
    type: 'warning',
  })
  await receiveTransfer(row.id)
  ElMessage.success('调入确认成功')
  await load()
}

async function handleUnaudit(row: InvTransferDoc) {
  await ElMessageBox.confirm(`确认反审核调拨单「${row.billNo}」？`, '反审核确认', {
    type: 'warning',
  })
  await unauditTransfer(row.id)
  ElMessage.success('反审核成功')
  await load()
}

async function handleDelete(row: InvTransferDoc) {
  await ElMessageBox.confirm(`确认删除调拨单「${row.billNo}」？`, '删除确认', { type: 'warning' })
  await deleteTransfer(row.id)
  ElMessage.success('已删除')
  await load()
}

async function loadOptions() {
  const opt = await getInvOptions()
  warehouses.value = opt.warehouses || []
}

onMounted(async () => {
  await loadOptions()
  await load()
  initialized = true
})

onActivated(() => {
  if (initialized) void load()
})

// ==================== 列显隐配置 ====================

const allListColumns: ColumnDef[] = [
  { key: 'billNo', label: '单据编号', locked: true },
  { key: 'transferMode', label: '调拨模式' },
  { key: 'warehouses', label: '调出仓 → 调入仓' },
  { key: 'bizDate', label: '业务日期' },
  { key: 'docStatus', label: '单据状态' },
  { key: 'execStatus', label: '在途/接收' },
  { key: 'totalQty', label: '总数量' },
  { key: 'totalAmount', label: '调拨金额(未税成本)' },
]

const listColumnDefs = computed<ColumnDef[]>(() =>
  allListColumns.filter((c) => {
    if (c.key === 'totalAmount' && !canViewInvCost.value) return false
    return true
  }),
)

const {
  visibleKeys: listVisibleKeys,
  isVisible: isListColVisible,
  resetColumns: resetListColumns,
} = useColumnConfig('inv.transfer.list', allListColumns)

// ==================== 行操作排版 ====================

type RowActionKey = 'edit' | 'audit' | 'receive' | 'unaudit' | 'delete'
interface RowActionItem {
  key: RowActionKey
  label: string
  type?: 'primary' | 'success' | 'warning' | 'danger' | 'info'
  danger?: boolean
  divided?: boolean
}

function getRowActions(row: InvTransferDoc): { inline: RowActionItem[]; more: RowActionItem[] } {
  const candidates: RowActionItem[] = []
  if ((row.docStatus === 'draft' || row.docStatus === 'rejected') && hasPerm('inv:transfer:edit')) {
    candidates.push({ key: 'edit', label: '编辑', type: 'primary' })
  }
  if ((row.docStatus === 'draft' || row.docStatus === 'pending') && hasPerm('inv:transfer:audit')) {
    candidates.push({ key: 'audit', label: '审核过账', type: 'success' })
  }
  if (
    row.transferMode === 'two_step' &&
    row.docStatus === 'approved' &&
    (row.inStatus || row.execStatus) !== 'received' &&
    (row.inStatus || row.execStatus) !== 'done' &&
    hasPerm('inv:transfer:receive')
  ) {
    candidates.push({ key: 'receive', label: '调入确认', type: 'primary' })
  }
  if (row.docStatus === 'approved' && hasPerm('inv:transfer:unaudit')) {
    candidates.push({ key: 'unaudit', label: '反审核', type: 'warning' })
  }
  if (row.docStatus === 'draft' && hasPerm('inv:transfer:remove')) {
    candidates.push({ key: 'delete', label: '删除', type: 'danger', danger: true, divided: true })
  }
  if (candidates.length <= 2) {
    return { inline: candidates, more: [] }
  }
  return { inline: candidates.slice(0, 1), more: candidates.slice(1) }
}

function triggerRowAction(row: InvTransferDoc, key: RowActionKey) {
  if (key === 'edit') openEdit(row)
  else if (key === 'audit') void handleAudit(row)
  else if (key === 'receive') void handleReceive(row)
  else if (key === 'unaudit') void handleUnaudit(row)
  else if (key === 'delete') void handleDelete(row)
}

const actionColWidth = useActionColWidth(list, (row) => {
  const { inline, more } = getRowActions(row)
  const labels: ActionLabelInput[] = ['查看', ...inline.map((a) => a.label)]
  if (more.length) labels.push({ label: '更多', hasDropdown: true })
  return labels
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
    @refresh="load"
    @page-change="load"
    @reset-columns="resetListColumns"
  >
    <template #search>
      <el-form :inline="true" :model="query" @submit.prevent="search">
        <el-form-item label="调出仓">
          <el-select
            v-model="query.fromWarehouseId"
            clearable
            filterable
            placeholder="全部"
            style="width: 155px"
          >
            <el-option
              v-for="w in warehouses"
              :key="w.id"
              :label="`${w.whCode} ${w.whName}`"
              :value="w.id"
            />
          </el-select>
        </el-form-item>
        <el-form-item label="调入仓">
          <el-select
            v-model="query.toWarehouseId"
            clearable
            filterable
            placeholder="全部"
            style="width: 155px"
          >
            <el-option
              v-for="w in warehouses"
              :key="w.id"
              :label="`${w.whCode} ${w.whName}`"
              :value="w.id"
            />
          </el-select>
        </el-form-item>
        <el-form-item label="调拨模式">
          <el-select v-model="query.transferMode" clearable placeholder="全部" style="width: 135px">
            <el-option
              v-for="opt in TRANSFER_MODE_OPTIONS"
              :key="opt.value"
              :label="opt.label"
              :value="opt.value"
            />
          </el-select>
        </el-form-item>
        <el-form-item label="单号">
          <el-input
            v-model="query.billNo"
            clearable
            placeholder="单号关键字"
            style="width: 145px"
            @keyup.enter="search"
          />
        </el-form-item>
        <el-form-item label="状态">
          <el-select v-model="query.docStatus" clearable placeholder="全部" style="width: 115px">
            <el-option
              v-for="opt in DOC_STATUS_OPTIONS"
              :key="opt.value"
              :label="opt.label"
              :value="opt.value"
            />
          </el-select>
        </el-form-item>
        <el-form-item>
          <el-button type="primary" :icon="Search" @click="search">查询</el-button>
          <el-button :icon="Refresh" @click="reset">重置</el-button>
        </el-form-item>
      </el-form>
    </template>

    <template #toolbar>
      <el-button v-perm="'inv:transfer:add'" type="primary" :icon="Plus" @click="openCreate">
        新增库存调拨单
      </el-button>
    </template>

    <el-table v-loading="loading" :data="list" height="100%" border stripe>
      <el-table-column v-if="isListColVisible('billNo')" prop="billNo" label="单据编号" min-width="165" fixed="left" show-overflow-tooltip>
        <template #default="{ row }">
          <el-link type="primary" @click="openView(row)">{{ row.billNo }}</el-link>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('transferMode')" label="调拨模式" width="120" align="center">
        <template #default="{ row }">
          <el-tag :type="metaOf(TRANSFER_MODE_OPTIONS, row.transferMode).tagType" size="small">
            {{ metaOf(TRANSFER_MODE_OPTIONS, row.transferMode).label }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('warehouses')" label="调出仓 → 调入仓" min-width="220" show-overflow-tooltip>
        <template #default="{ row }">
          <span>{{ row.fromWhName || whMap.get(row.fromWhId || row.fromWarehouseId || '') || row.fromWhId || row.fromWarehouseId }}</span>
          <span class="mx-1.5 text-gray-400">→</span>
          <span class="font-medium">{{ row.toWhName || whMap.get(row.toWhId || row.toWarehouseId || '') || row.toWhId || row.toWarehouseId }}</span>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('bizDate')" label="业务日期" width="115" align="center">
        <template #default="{ row }">{{ formatDate(row.billDate || row.bizDate) }}</template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('docStatus')" label="单据状态" width="95" align="center">
        <template #default="{ row }">
          <el-tag :type="metaOf(DOC_STATUS_OPTIONS, row.docStatus).tagType" size="small">
            {{ metaOf(DOC_STATUS_OPTIONS, row.docStatus).label }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('execStatus')" label="在途/接收" width="100" align="center">
        <template #default="{ row }">
          <el-tag
            v-if="row.inStatus || row.execStatus"
            :type="metaOf(TRANSFER_EXEC_OPTIONS, row.inStatus || row.execStatus).tagType"
            size="small"
          >
            {{ metaOf(TRANSFER_EXEC_OPTIONS, row.inStatus || row.execStatus).label }}
          </el-tag>
          <span v-else class="text-gray-400">-</span>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('totalQty')" label="总数量" width="100" align="right">
        <template #default="{ row }">
          <span class="tabular-nums font-medium">{{ formatQty(row.totalQty) }}</span>
        </template>
      </el-table-column>
      <el-table-column v-if="canViewInvCost && isListColVisible('totalAmount')" label="调拨金额(未税成本)" width="120" align="right">
        <template #default="{ row }">
          <span class="tabular-nums">{{ formatMoney(row.totalAmount) }}</span>
        </template>
      </el-table-column>
      <el-table-column label="操作" :width="actionColWidth" fixed="right" align="center">
        <template #default="{ row }">
          <div class="erp-row-actions">
            <el-button link type="primary" @click="openView(row)">查看</el-button>
            <el-button
              v-for="act in getRowActions(row).inline"
              :key="act.key"
              link
              :type="act.type"
              @click="triggerRowAction(row, act.key)"
            >
              {{ act.label }}
            </el-button>
            <el-dropdown
              v-if="getRowActions(row).more.length"
              trigger="click"
              @command="(cmd: RowActionKey) => triggerRowAction(row, cmd)"
            >
              <el-button link type="primary">
                更多<el-icon class="el-icon--right"><ArrowDown /></el-icon>
              </el-button>
              <template #dropdown>
                <el-dropdown-menu>
                  <el-dropdown-item
                    v-for="act in getRowActions(row).more"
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
  </ListPageLayout>
</template>
