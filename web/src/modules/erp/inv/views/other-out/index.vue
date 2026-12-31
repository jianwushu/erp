<script setup lang="ts">
import { computed, onActivated, onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { ElMessage, ElMessageBox } from 'element-plus'
import { ArrowDown, Plus, Refresh, Search } from '@element-plus/icons-vue'
import { hasPerm } from '@/kernel/directives/perm'
import { useTable } from '@/kernel/composables/useTable'
import {
  compactRowActions,
  ListPageLayout,
  sortNumeric,
  TableRowActions,
  useActionColWidth,
  useColumnConfig,
  useFieldPerm,
  type ActionLabelInput,
  type ColumnDef,
} from '@/erp-kit'
import {
  auditOtherOutDoc,
  deleteOtherOutDoc,
  DOC_STATUS_OPTIONS,
  formatDate,
  formatMoney,
  formatQty,
  getInvOptions,
  listOtherOutDocs,
  metaOf,
  OTHER_OUT_REASON_OPTIONS,
  unauditOtherOutDoc,
  type InvOtherOutDoc,
  type InvWarehouseOption,
} from '@/modules/erp/inv/api'

const { t } = useI18n()
const router = useRouter()
const { canViewInvCost } = useFieldPerm()

const warehouses = ref<InvWarehouseOption[]>([])
const warehousesLoaded = ref(false)
let initialized = false

async function ensureWarehouses() {
  if (warehousesLoaded.value) return
  const opt = await getInvOptions({ include: ['warehouses'] })
  warehouses.value = opt.warehouses || []
  warehousesLoaded.value = true
}

const whMap = computed(() => {
  const m = new Map<string, string>()
  for (const w of warehouses.value) m.set(w.id, w.whName)
  return m
})

const { loading, list, total, page, pageSize, query, load, search, reset } = useTable<
  InvOtherOutDoc,
  { warehouseId: string; billNo: string; reasonCode: string; docStatus: string }
>(listOtherOutDocs, {
  warehouseId: '',
  billNo: '',
  reasonCode: '',
  docStatus: '',
})

function openCreate() {
  router.push('/inv/other-out/edit')
}

function openEdit(row: InvOtherOutDoc) {
  router.push({ path: '/inv/other-out/edit', query: { id: row.id } })
}

function openView(row: InvOtherOutDoc) {
  router.push({ path: '/inv/other-out/edit', query: { id: row.id, mode: 'view' } })
}

async function handleAudit(row: InvOtherOutDoc) {
  await ElMessageBox.confirm(t('inv.otherOut.auditConfirmMsg', { billNo: row.billNo }), t('inv.common.auditConfirmTitle'), {
    type: 'warning',
  })
  await auditOtherOutDoc(row.id)
  ElMessage.success(t('inv.common.auditPostSuccess'))
  await load()
}

async function handleUnaudit(row: InvOtherOutDoc) {
  await ElMessageBox.confirm(t('inv.otherOut.unauditConfirmMsg', { billNo: row.billNo }), t('inv.common.unauditConfirmTitle'), {
    type: 'warning',
  })
  await unauditOtherOutDoc(row.id)
  ElMessage.success(t('inv.common.unauditSuccess'))
  await load()
}

async function handleDelete(row: InvOtherOutDoc) {
  await ElMessageBox.confirm(t('inv.otherOut.deleteConfirmMsg', { billNo: row.billNo }), t('inv.common.deleteConfirmTitle'), { type: 'warning' })
  await deleteOtherOutDoc(row.id)
  ElMessage.success(t('inv.common.deleted'))
  await load()
}

onMounted(async () => {
  await load()
  initialized = true
})

onActivated(() => {
  if (initialized) void load()
})

// ==================== 列显隐配置 ====================

const allListColumns: ColumnDef[] = [
  { key: 'billNo', get label() { return t('inv.common.billNo') }, locked: true },
  { key: 'warehouse', get label() { return t('inv.otherOut.outWarehouse') } },
  { key: 'reasonCode', get label() { return t('inv.otherOut.reason') } },
  { key: 'bizDate', get label() { return t('inv.common.bizDate') } },
  { key: 'docStatus', get label() { return t('inv.common.status') } },
  { key: 'totalQty', get label() { return t('inv.common.totalQty') } },
  { key: 'totalAmount', get label() { return t('inv.otherOut.totalAmountCol') } },
  { key: 'remark', get label() { return t('inv.common.remark') } },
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
} = useColumnConfig('inv.other_out.list', allListColumns)

// ==================== 行操作排版 ====================

type RowActionKey = 'edit' | 'audit' | 'unaudit' | 'delete'
interface RowActionItem {
  key: RowActionKey
  label: string
  type?: 'primary' | 'success' | 'warning' | 'danger' | 'info'
  danger?: boolean
  divided?: boolean
}

function getRowActions(row: InvOtherOutDoc): { inline: RowActionItem[]; more: RowActionItem[] } {
  const candidates: RowActionItem[] = []
  if ((row.docStatus === 'draft' || row.docStatus === 'rejected') && hasPerm('inv:other_out:edit')) {
    candidates.push({ key: 'edit', label: t('inv.common.edit'), type: 'primary' })
  }
  if ((row.docStatus === 'draft' || row.docStatus === 'pending') && hasPerm('inv:other_out:audit')) {
    candidates.push({ key: 'audit', label: t('inv.common.auditPost'), type: 'success' })
  }
  if (row.docStatus === 'approved' && hasPerm('inv:other_out:unaudit')) {
    candidates.push({ key: 'unaudit', label: t('inv.common.unaudit'), type: 'warning' })
  }
  if (row.docStatus === 'draft' && hasPerm('inv:other_out:remove')) {
    candidates.push({ key: 'delete', label: t('inv.common.delete'), type: 'danger', danger: true, divided: true })
  }
  if (candidates.length <= 2) {
    return { inline: candidates, more: [] }
  }
  return { inline: candidates.slice(0, 1), more: candidates.slice(1) }
}

function triggerRowAction(row: InvOtherOutDoc, key: RowActionKey) {
  if (key === 'edit') openEdit(row)
  else if (key === 'audit') void handleAudit(row)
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
        <el-form-item :label="t('inv.common.warehouse')">
          <el-select
            v-model="query.warehouseId"
            clearable
            filterable
            :placeholder="t('inv.common.allWarehouses')"
            style="width: 170px"
            @visible-change="(v: boolean) => v && ensureWarehouses()"
          >
            <el-option
              v-for="w in warehouses"
              :key="w.id"
              :label="`${w.whCode} ${w.whName}`"
              :value="w.id"
            />
          </el-select>
        </el-form-item>
        <el-form-item :label="t('inv.otherOut.reason')">
          <el-select v-model="query.reasonCode" clearable :placeholder="t('inv.common.allReasons')" style="width: 140px">
            <el-option
              v-for="opt in OTHER_OUT_REASON_OPTIONS"
              :key="opt.value"
              :label="opt.label"
              :value="opt.value"
            />
          </el-select>
        </el-form-item>
        <el-form-item :label="t('inv.common.billNo')">
          <el-input
            v-model="query.billNo"
            clearable
            :placeholder="t('inv.common.billNoKeyword')"
            style="width: 150px"
            @keyup.enter="search"
          />
        </el-form-item>
        <el-form-item :label="t('inv.common.status')">
          <el-select v-model="query.docStatus" clearable :placeholder="t('inv.common.allStatuses')" style="width: 120px">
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
      <el-button v-perm="'inv:other_out:add'" type="primary" :icon="Plus" @click="openCreate">
        {{ t('inv.otherOut.createBtn') }}
      </el-button>
    </template>

    <el-table v-loading="loading" :data="list" height="100%" border stripe>
      <el-table-column v-if="isListColVisible('billNo')" prop="billNo" sortable :label="t('inv.common.billNo')" width="170" fixed="left" show-overflow-tooltip>
        <template #default="{ row }">
          <el-link type="primary" @click="openView(row)">{{ row.billNo }}</el-link>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('warehouse')" prop="whName" sortable :label="t('inv.otherOut.outWarehouse')" min-width="150" show-overflow-tooltip>
        <template #default="{ row }">
          {{ row.whName || whMap.get(row.warehouseId) || row.warehouseId }}
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('reasonCode')" prop="reasonCode" sortable :label="t('inv.otherOut.reason')" width="120">
        <template #default="{ row }">
          {{ metaOf(OTHER_OUT_REASON_OPTIONS, row.reasonCode).label }}
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('bizDate')" prop="billDate" sortable :label="t('inv.common.bizDate')" width="115" align="center">
        <template #default="{ row }">{{ formatDate(row.billDate || row.bizDate) }}</template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('docStatus')" prop="docStatus" sortable :label="t('inv.common.status')" width="95" align="center">
        <template #default="{ row }">
          <el-tag :type="metaOf(DOC_STATUS_OPTIONS, row.docStatus).tagType" size="small">
            {{ metaOf(DOC_STATUS_OPTIONS, row.docStatus).label }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('totalQty')" prop="totalQty" sortable :sort-method="sortNumeric('totalQty')" :label="t('inv.common.totalQty')" width="100" align="right">
        <template #default="{ row }">
          <span class="tabular-nums font-medium">{{ formatQty(row.totalQty) }}</span>
        </template>
      </el-table-column>
      <el-table-column v-if="canViewInvCost && isListColVisible('totalAmount')" prop="totalAmount" sortable :sort-method="sortNumeric('totalAmount')" :label="t('inv.otherOut.totalAmountCol')" width="125" align="right">
        <template #default="{ row }">
          <span class="tabular-nums">{{ formatMoney(row.totalAmount) }}</span>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('remark')" prop="remark" :label="t('inv.common.remark')" min-width="160" show-overflow-tooltip />
      <el-table-column :label="t('inv.common.actions')" :width="actionColWidth" fixed="right" align="center">
        <template #default="{ row }">
          <TableRowActions
            biz-type="inv.other_out"
            :biz-id="row.id"
            :primary="compactRowActions({ primary: getRowActions(row).inline[0], more: [...getRowActions(row).inline.slice(1), ...getRowActions(row).more] }).primary"
            :more="compactRowActions({ primary: getRowActions(row).inline[0], more: [...getRowActions(row).inline.slice(1), ...getRowActions(row).more] }).more"
            :more-label="t('inv.common.more')"
            @action="(k) => triggerRowAction(row, k as RowActionKey)"
            @detail="openView(row)"
          />
        </template>
      </el-table-column>
    </el-table>
  </ListPageLayout>
</template>
