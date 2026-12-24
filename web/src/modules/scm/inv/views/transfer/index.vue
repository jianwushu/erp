<script setup lang="ts">
import { computed, onActivated, onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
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
} from '@/modules/scm/inv/api'

const { t } = useI18n()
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
      ? t('inv.transfer.auditTwoStepConfirm', { billNo: row.billNo })
      : t('inv.transfer.auditOneStepConfirm', { billNo: row.billNo })
  await ElMessageBox.confirm(tip, t('inv.common.auditConfirmTitle'), { type: 'warning' })
  await auditTransfer(row.id)
  ElMessage.success(t('inv.common.auditPostSuccess'))
  await load()
}

async function handleReceive(row: InvTransferDoc) {
  await ElMessageBox.confirm(t('inv.transfer.receiveConfirmMsg', { billNo: row.billNo }), t('inv.transfer.receiveConfirmTitle'), {
    type: 'warning',
  })
  await receiveTransfer(row.id)
  ElMessage.success(t('inv.transfer.receiveSuccess'))
  await load()
}

async function handleUnaudit(row: InvTransferDoc) {
  await ElMessageBox.confirm(t('inv.transfer.unauditConfirmMsg', { billNo: row.billNo }), t('inv.common.unauditConfirmTitle'), {
    type: 'warning',
  })
  await unauditTransfer(row.id)
  ElMessage.success(t('inv.common.unauditSuccess'))
  await load()
}

async function handleDelete(row: InvTransferDoc) {
  await ElMessageBox.confirm(t('inv.transfer.deleteConfirmMsg', { billNo: row.billNo }), t('inv.common.deleteConfirmTitle'), { type: 'warning' })
  await deleteTransfer(row.id)
  ElMessage.success(t('inv.common.deleted'))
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
  { key: 'billNo', get label() { return t('inv.common.billNo') }, locked: true },
  { key: 'transferMode', get label() { return t('inv.transfer.transferMode') } },
  { key: 'warehouses', get label() { return t('inv.transfer.warehousesCol') } },
  { key: 'bizDate', get label() { return t('inv.common.bizDate') } },
  { key: 'docStatus', get label() { return t('inv.common.docStatus') } },
  { key: 'execStatus', get label() { return t('inv.transfer.execStatusCol') } },
  { key: 'totalQty', get label() { return t('inv.common.totalQty') } },
  { key: 'totalAmount', get label() { return t('inv.transfer.totalAmountCol') } },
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
    candidates.push({ key: 'edit', label: t('inv.common.edit'), type: 'primary' })
  }
  if ((row.docStatus === 'draft' || row.docStatus === 'pending') && hasPerm('inv:transfer:audit')) {
    candidates.push({ key: 'audit', label: t('inv.common.auditPost'), type: 'success' })
  }
  if (
    row.transferMode === 'two_step' &&
    row.docStatus === 'approved' &&
    (row.inStatus || row.execStatus) !== 'received' &&
    (row.inStatus || row.execStatus) !== 'done' &&
    hasPerm('inv:transfer:receive')
  ) {
    candidates.push({ key: 'receive', label: t('inv.transfer.receiveAction'), type: 'primary' })
  }
  if (row.docStatus === 'approved' && hasPerm('inv:transfer:unaudit')) {
    candidates.push({ key: 'unaudit', label: t('inv.common.unaudit'), type: 'warning' })
  }
  if (row.docStatus === 'draft' && hasPerm('inv:transfer:remove')) {
    candidates.push({ key: 'delete', label: t('inv.common.delete'), type: 'danger', danger: true, divided: true })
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
  const labels: ActionLabelInput[] = [t('inv.common.view'), ...inline.map((a) => a.label)]
  if (more.length) labels.push({ label: t('inv.common.more'), hasDropdown: true })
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
        <el-form-item :label="t('inv.transfer.fromWhShort')">
          <el-select
            v-model="query.fromWarehouseId"
            clearable
            filterable
            :placeholder="t('inv.common.all')"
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
        <el-form-item :label="t('inv.transfer.toWhShort')">
          <el-select
            v-model="query.toWarehouseId"
            clearable
            filterable
            :placeholder="t('inv.common.all')"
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
        <el-form-item :label="t('inv.transfer.transferMode')">
          <el-select v-model="query.transferMode" clearable :placeholder="t('inv.common.all')" style="width: 135px">
            <el-option
              v-for="opt in TRANSFER_MODE_OPTIONS"
              :key="opt.value"
              :label="opt.label"
              :value="opt.value"
            />
          </el-select>
        </el-form-item>
        <el-form-item :label="t('inv.common.billNoShort')">
          <el-input
            v-model="query.billNo"
            clearable
            :placeholder="t('inv.common.billNoKeyword')"
            style="width: 145px"
            @keyup.enter="search"
          />
        </el-form-item>
        <el-form-item :label="t('inv.common.status')">
          <el-select v-model="query.docStatus" clearable :placeholder="t('inv.common.all')" style="width: 115px">
            <el-option
              v-for="opt in DOC_STATUS_OPTIONS"
              :key="opt.value"
              :label="opt.label"
              :value="opt.value"
            />
          </el-select>
        </el-form-item>
        <el-form-item>
          <el-button type="primary" :icon="Search" @click="search">{{ t('inv.common.search') }}</el-button>
          <el-button :icon="Refresh" @click="reset">{{ t('inv.common.reset') }}</el-button>
        </el-form-item>
      </el-form>
    </template>

    <template #toolbar>
      <el-button v-perm="'inv:transfer:add'" type="primary" :icon="Plus" @click="openCreate">
        {{ t('inv.transfer.createBtn') }}
      </el-button>
    </template>

    <el-table v-loading="loading" :data="list" height="100%" border stripe>
      <el-table-column v-if="isListColVisible('billNo')" prop="billNo" :label="t('inv.common.billNo')" min-width="165" fixed="left" show-overflow-tooltip>
        <template #default="{ row }">
          <el-link type="primary" @click="openView(row)">{{ row.billNo }}</el-link>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('transferMode')" :label="t('inv.transfer.transferMode')" width="120" align="center">
        <template #default="{ row }">
          <el-tag :type="metaOf(TRANSFER_MODE_OPTIONS, row.transferMode).tagType" size="small">
            {{ metaOf(TRANSFER_MODE_OPTIONS, row.transferMode).label }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('warehouses')" :label="t('inv.transfer.warehousesCol')" min-width="220" show-overflow-tooltip>
        <template #default="{ row }">
          <span>{{ row.fromWhName || whMap.get(row.fromWhId || row.fromWarehouseId || '') || row.fromWhId || row.fromWarehouseId }}</span>
          <span class="mx-1.5 text-gray-400">→</span>
          <span class="font-medium">{{ row.toWhName || whMap.get(row.toWhId || row.toWarehouseId || '') || row.toWhId || row.toWarehouseId }}</span>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('bizDate')" :label="t('inv.common.bizDate')" width="115" align="center">
        <template #default="{ row }">{{ formatDate(row.billDate || row.bizDate) }}</template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('docStatus')" :label="t('inv.common.docStatus')" width="95" align="center">
        <template #default="{ row }">
          <el-tag :type="metaOf(DOC_STATUS_OPTIONS, row.docStatus).tagType" size="small">
            {{ metaOf(DOC_STATUS_OPTIONS, row.docStatus).label }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('execStatus')" :label="t('inv.transfer.execStatusCol')" width="100" align="center">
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
      <el-table-column v-if="isListColVisible('totalQty')" :label="t('inv.common.totalQty')" width="100" align="right">
        <template #default="{ row }">
          <span class="tabular-nums font-medium">{{ formatQty(row.totalQty) }}</span>
        </template>
      </el-table-column>
      <el-table-column v-if="canViewInvCost && isListColVisible('totalAmount')" :label="t('inv.transfer.totalAmountCol')" width="120" align="right">
        <template #default="{ row }">
          <span class="tabular-nums">{{ formatMoney(row.totalAmount) }}</span>
        </template>
      </el-table-column>
      <el-table-column :label="t('inv.common.actions')" :width="actionColWidth" fixed="right" align="center">
        <template #default="{ row }">
          <div class="erp-row-actions">
            <el-button link type="primary" @click="openView(row)">{{ t('inv.common.view') }}</el-button>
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
                {{ t('inv.common.more') }}<el-icon class="el-icon--right"><ArrowDown /></el-icon>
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
