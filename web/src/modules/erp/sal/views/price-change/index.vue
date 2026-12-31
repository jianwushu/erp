<script setup lang="ts">
import { computed, onActivated, onMounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { ElMessage, ElMessageBox } from 'element-plus'
import { Plus, Refresh, Search } from '@element-plus/icons-vue'
import { useTable } from '@/kernel/composables/useTable'
import {
  buildUnifiedStatusOptions,
  compactRowActions,
  DocTraceDrawer,
  ListPageLayout,
  TableRowActions,
  unifiedStatusMeta,
  useColumnConfig,
  type ColumnDef,
} from '@/erp-kit'
import { hasPerm } from '@/kernel/directives/perm'
import {
  deletePriceChange,
  listPriceChanges,
  submitPriceChange,
  type SalPriceChange,
} from '@/modules/erp/sal/api'

const { t } = useI18n()
const STATUS_OPTIONS = computed(() =>
  buildUnifiedStatusOptions({ done: t('sal.priceChange.statusEffective') }, ['draft', 'pending', 'rejected', 'done']),
)
const route = useRoute()
const router = useRouter()

const { list: rows, total, loading, page, pageSize, query, load: refresh, search, reset } =
  useTable<SalPriceChange>(listPriceChanges, { priceListBillNo: '', status: '' })

function openCreate(prefillPriceListId = '') {
  router.push({
    path: '/sal/price-change/edit',
    query: prefillPriceListId ? { priceListId: prefillPriceListId } : undefined,
  })
}

type RowActionKey = 'edit' | 'submit' | 'trace' | 'delete'

function getRowActionSpec(row: SalPriceChange) {
  const actions: Array<{ key: RowActionKey; label: string; type?: 'primary' | 'danger'; danger?: boolean }> = []
  if ((row.docStatus === 'draft' || row.docStatus === 'rejected') && hasPerm('sal:price_change:submit')) {
    actions.push({ key: 'submit', label: t('sal.common.submitApproval'), type: 'primary' })
  }
  if ((row.docStatus === 'draft' || row.docStatus === 'rejected') && hasPerm('sal:price_change:edit')) {
    actions.push({ key: 'edit', label: t('sal.common.edit') })
  }
  actions.push({ key: 'trace', label: t('sal.common.trace') })
  if (row.docStatus === 'draft' && hasPerm('sal:price_change:remove')) {
    actions.push({ key: 'delete', label: t('sal.common.delete'), danger: true })
  }
  return compactRowActions({ primary: actions[0], more: actions.slice(1) })
}

function triggerRowAction(row: SalPriceChange, key: string) {
  if (key === 'submit') void handleSubmit(row)
  else if (key === 'edit') openDetail(row, 'edit')
  else if (key === 'trace') openTrace(row)
  else if (key === 'delete') void handleDelete(row)
}

function openDetail(row: SalPriceChange, mode: 'view' | 'edit' = 'view') {
  router.push({
    path: '/sal/price-change/edit',
    query: mode === 'view' ? { id: row.id, mode: 'view' } : { id: row.id },
  })
}

async function handleSubmit(row: SalPriceChange) {
  await ElMessageBox.confirm(t('sal.priceChange.submitConfirm', { billNo: row.billNo }), t('sal.common.confirmSubmitApprovalTitle'))
  await submitPriceChange(row.id)
  ElMessage.success(t('sal.common.submittedMsg'))
  refresh()
}

async function handleDelete(row: SalPriceChange) {
  await ElMessageBox.confirm(t('sal.priceChange.deleteConfirm', { billNo: row.billNo }), t('sal.common.confirmDeleteTitle'), { type: 'warning' })
  await deletePriceChange(row.id)
  ElMessage.success(t('sal.common.deletedMsg'))
  refresh()
}

const traceVisible = ref(false)
const traceBillId = ref('')
function openTrace(row: SalPriceChange) {
  traceBillId.value = row.id
  traceVisible.value = true
}

const listColumnDefs: ColumnDef[] = [
  { key: 'billNo', get label() { return t('sal.priceChange.colBillNo') }, locked: true },
  { key: 'priceListBillNo', get label() { return t('sal.priceChange.colPriceListBillNo') } },
  { key: 'changeSeq', get label() { return t('sal.priceChange.colChangeSeq') } },
  { key: 'target', get label() { return t('sal.priceList.colTarget') } },
  { key: 'changeReason', get label() { return t('sal.priceChange.colChangeReason') } },
  { key: 'status', get label() { return t('sal.common.status') } },
]

const {
  visibleKeys: listVisibleKeys,
  isVisible: isListColVisible,
  resetColumns: resetListColumns,
} = useColumnConfig('sal.price_change.list', listColumnDefs)

let firstActivation = true
onMounted(() => {
  const plId = typeof route.query.priceListId === 'string' ? route.query.priceListId : ''
  if (plId) {
    router.replace({ path: '/sal/price-change/edit', query: { priceListId: plId } })
    return
  }
  refresh()
})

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
          <el-input v-model="query.priceListBillNo" :placeholder="t('sal.priceChange.searchBillPlaceholder')" clearable style="width: 200px" @keyup.enter="search" />
        </el-form-item>
        <el-form-item :label="t('sal.common.status')">
          <el-select v-model="query.status" clearable :placeholder="t('sal.common.all')" style="width: 120px">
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
      <el-button v-perm="'sal:price_change:add'" type="primary" :icon="Plus" @click="openCreate()">{{ t('sal.priceChange.createBtn') }}</el-button>
    </template>

    <el-table v-loading="loading" :data="rows" height="100%" border stripe>
      <el-table-column v-if="isListColVisible('billNo')" prop="billNo" :label="t('sal.priceChange.colBillNo')" width="170" fixed="left" sortable>
        <template #default="{ row }">
          <el-link type="primary" @click="openDetail(row, 'view')">{{ row.billNo }}</el-link>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('priceListBillNo')" prop="priceListBillNo" :label="t('sal.priceChange.colPriceListBillNo')" width="160" sortable>
        <template #default="{ row }">
          <el-link type="primary" @click="router.push({ path: '/sal/price-list', query: { billNo: row.priceListBillNo } })">{{ row.priceListBillNo }}</el-link>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('changeSeq')" prop="changeSeq" :label="t('sal.priceChange.colSeqShort')" width="80" align="center" sortable>
        <template #default="{ row }">{{ t('sal.common.changeSeqValue', { seq: row.changeSeq }) }}</template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('target')" prop="customerName" :label="t('sal.priceList.colTarget')" min-width="160" show-overflow-tooltip sortable>
        <template #default="{ row }">
          <span v-if="row.customerName">{{ t('sal.priceList.targetCustomerPrefix') }}{{ row.customerName }}</span>
          <el-tag v-else size="small" type="primary">{{ t('sal.priceList.targetLevelPrefix') }}{{ row.priceLevel }}</el-tag>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('changeReason')" prop="changeReason" :label="t('sal.priceChange.colChangeReason')" min-width="180" show-overflow-tooltip />
      <el-table-column v-if="isListColVisible('status')" prop="status" :label="t('sal.common.status')" width="100" align="center" sortable>
        <template #default="{ row }">
          <el-tag :type="unifiedStatusMeta(row.status, row.statusLabel, row.statusTag).tagType" size="small">
            {{ unifiedStatusMeta(row.status, row.statusLabel, row.statusTag).label }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column :label="t('sal.common.action')" width="135" fixed="right" align="center">
        <template #default="{ row }">
          <TableRowActions
            biz-type="sal.price_change"
            :biz-id="row.id"
            :primary="getRowActionSpec(row).primary"
            :more="getRowActionSpec(row).more"
            :more-label="t('sal.common.more')"
            @action="(k) => triggerRowAction(row, k)"
            @detail="openDetail(row, 'view')"
          />
        </template>
      </el-table-column>
    </el-table>

    <template #extra>
      <DocTraceDrawer v-model="traceVisible" bill-type="sal_price_change" :bill-id="traceBillId" />
    </template>
  </ListPageLayout>
</template>
