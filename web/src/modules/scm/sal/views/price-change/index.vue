<script setup lang="ts">
import { computed, onActivated, onMounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { ElMessage, ElMessageBox } from 'element-plus'
import { Plus, Refresh, Search } from '@element-plus/icons-vue'
import { useTable } from '@/kernel/composables/useTable'
import {
  buildUnifiedStatusOptions,
  DocTraceDrawer,
  ListPageLayout,
  unifiedStatusMeta,
  useColumnConfig,
  type ColumnDef,
} from '@/erp-kit'
import {
  deletePriceChange,
  listPriceChanges,
  submitPriceChange,
  type SalPriceChange,
} from '@/modules/scm/sal/api'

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
      <el-table-column v-if="isListColVisible('billNo')" prop="billNo" :label="t('sal.priceChange.colBillNo')" width="170" fixed="left">
        <template #default="{ row }">
          <el-link type="primary" @click="openDetail(row, 'view')">{{ row.billNo }}</el-link>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('priceListBillNo')" prop="priceListBillNo" :label="t('sal.priceChange.colPriceListBillNo')" width="160">
        <template #default="{ row }">
          <el-link type="primary" @click="router.push({ path: '/sal/price-list', query: { billNo: row.priceListBillNo } })">{{ row.priceListBillNo }}</el-link>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('changeSeq')" prop="changeSeq" :label="t('sal.priceChange.colSeqShort')" width="80" align="center">
        <template #default="{ row }">{{ t('sal.common.changeSeqValue', { seq: row.changeSeq }) }}</template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('target')" :label="t('sal.priceList.colTarget')" min-width="160" show-overflow-tooltip>
        <template #default="{ row }">
          <span v-if="row.customerName">{{ t('sal.priceList.targetCustomerPrefix') }}{{ row.customerName }}</span>
          <el-tag v-else size="small" type="primary">{{ t('sal.priceList.targetLevelPrefix') }}{{ row.priceLevel }}</el-tag>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('changeReason')" prop="changeReason" :label="t('sal.priceChange.colChangeReason')" min-width="180" show-overflow-tooltip />
      <el-table-column v-if="isListColVisible('status')" :label="t('sal.common.status')" width="100" align="center">
        <template #default="{ row }">
          <el-tag :type="unifiedStatusMeta(row.status, row.statusLabel, row.statusTag).tagType" size="small">
            {{ unifiedStatusMeta(row.status, row.statusLabel, row.statusTag).label }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column :label="t('sal.common.action')" width="220" fixed="right">
        <template #default="{ row }">
          <el-button link type="primary" @click="openDetail(row, 'view')">{{ t('sal.common.detail') }}</el-button>
          <el-button v-if="row.docStatus === 'draft'" v-perm="'sal:price_change:edit'" link type="primary" @click="openDetail(row, 'edit')">{{ t('sal.common.edit') }}</el-button>
          <el-button v-if="row.docStatus === 'draft' || row.docStatus === 'rejected'" v-perm="'sal:price_change:submit'" link type="primary" @click="handleSubmit(row)">{{ t('sal.common.submitApproval') }}</el-button>
          <el-button link type="primary" @click="openTrace(row)">{{ t('sal.common.trace') }}</el-button>
          <el-button v-if="row.docStatus === 'draft'" v-perm="'sal:price_change:remove'" link type="danger" @click="handleDelete(row)">{{ t('sal.common.delete') }}</el-button>
        </template>
      </el-table-column>
    </el-table>

    <template #extra>
      <DocTraceDrawer v-model="traceVisible" bill-type="sal_price_change" :bill-id="traceBillId" />
    </template>
  </ListPageLayout>
</template>
