<script setup lang="ts">
import { computed, onActivated, onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { ElMessage, ElMessageBox } from 'element-plus'
import { ArrowDown, Download, Plus, Refresh, Search, Upload } from '@element-plus/icons-vue'
import { hasPerm } from '@/kernel/directives/perm'
import { useTable } from '@/kernel/composables/useTable'
import {
  buildUnifiedStatusOptions,
  ImpExpDialog,
  ListPageLayout,
  unifiedStatusMeta,
  useColumnConfig,
  useRowActionColWidth,
  type ColumnDef,
} from '@/erp-kit'
import { exportProvider } from '@/modules/platform/api'
import {
  closePriceList,
  deletePriceList,
  formatDate,
  listPriceLists,
  listSalOrgOptions,
  submitPriceList,
  type SalCustomerOption,
  type SalPriceList,
} from '@/modules/scm/sal/api'

const { t } = useI18n()
const STATUS_OPTIONS = computed(() =>
  buildUnifiedStatusOptions(
    { approved: t('sal.priceList.statusEffective'), closed: t('sal.priceList.statusClosed') },
    ['draft', 'pending', 'rejected', 'approved', 'closed'],
  ),
)
const router = useRouter()
const customers = ref<SalCustomerOption[]>([])

const { list: rows, total, loading, page, pageSize, query, load: refresh, search, reset } =
  useTable<SalPriceList>(listPriceLists, { billNo: '', customerId: '', priceLevel: '', status: '' })

async function loadRefs() {
  const orgRes = await listSalOrgOptions().catch(() => ({
    users: [],
    depts: [],
    customers: [],
    taxRates: [],
    currencies: [],
    paymentTerms: [],
    items: [],
    warehouses: [],
    locations: [],
  }))
  customers.value = orgRes?.customers || []
}

const impexpVisible = ref(false)

function openDetail(row: SalPriceList) {
  router.push({ path: '/sal/price-list/edit', query: { id: row.id, mode: 'view' } })
}

async function handleSubmit(row: SalPriceList) {
  await ElMessageBox.confirm(t('sal.priceList.submitConfirm', { billNo: row.billNo }), t('sal.common.confirmSubmitTitle'))
  const res = await submitPriceList(row.id)
  ElMessage.success(res.docStatus === 'pending' ? t('sal.common.submittedMsg') : t('sal.common.approvedDirectMsg'))
  refresh()
}

async function handleClose(row: SalPriceList) {
  const { value } = await ElMessageBox.prompt(
    t('sal.priceList.closePromptMsg'),
    t('sal.priceList.closePromptTitle', { billNo: row.billNo }),
    { inputPlaceholder: t('sal.priceList.closeReasonPlaceholder') },
  )
  await closePriceList(row.id, value || '')
  ElMessage.success(t('sal.priceList.closedMsg'))
  refresh()
}

function goPriceChange(row: SalPriceList) {
  router.push({ path: '/sal/price-change/edit', query: { priceListId: row.id } })
}

async function handleDelete(row: SalPriceList) {
  await ElMessageBox.confirm(t('sal.priceList.deleteConfirm', { billNo: row.billNo }), t('sal.common.confirmDeleteTitle'), { type: 'warning' })
  await deletePriceList(row.id)
  ElMessage.success(t('sal.common.deletedMsg'))
  refresh()
}

async function handleExport() {
  await exportProvider('sal.price_list', { status: query.status || '' })
  ElMessage.success(t('sal.common.exportDoneMsg'))
}

const listColumnDefs: ColumnDef[] = [
  { key: 'billNo', get label() { return t('sal.priceList.colBillNo') }, locked: true },
  { key: 'name', get label() { return t('sal.priceList.colName') } },
  { key: 'target', get label() { return t('sal.priceList.colTarget') } },
  { key: 'currencyCode', get label() { return t('sal.common.currency') } },
  { key: 'taxIncluded', get label() { return t('sal.common.taxMode') } },
  { key: 'effectiveRange', get label() { return t('sal.priceList.colEffectiveRange') } },
  { key: 'status', get label() { return t('sal.common.status') } },
]

const {
  visibleKeys: listVisibleKeys,
  isVisible: isListColVisible,
  resetColumns: resetListColumns,
} = useColumnConfig('sal.price_list.list', listColumnDefs)

type RowActionKey = 'edit' | 'submit' | 'change' | 'close' | 'delete'

interface RowActionItem {
  key: RowActionKey
  label: string
  type?: 'primary' | 'success' | 'warning' | 'danger' | 'info'
  danger?: boolean
  divided?: boolean
}

function getRowActionLayout(row: SalPriceList): {
  primary: RowActionItem | null
  inlineExtra: RowActionItem | null
  more: RowActionItem[]
} {
  const candidates: RowActionItem[] = []
  if (row.docStatus === 'draft' && hasPerm('sal:price_list:edit')) {
    candidates.push({ key: 'edit', label: t('sal.common.edit'), type: 'primary' })
  }
  if ((row.docStatus === 'draft' || row.docStatus === 'rejected') && hasPerm('sal:price_list:submit')) {
    candidates.push({ key: 'submit', label: t('sal.common.submitApproval'), type: 'primary' })
  }
  if (row.docStatus === 'approved' && !row.closed && hasPerm('sal:price_change:add')) {
    candidates.push({ key: 'change', label: t('sal.priceList.actionChange'), type: 'primary' })
  }
  if (row.docStatus === 'approved' && !row.closed && hasPerm('sal:price_list:close')) {
    candidates.push({ key: 'close', label: t('sal.priceList.actionClose'), type: 'warning' })
  }
  if (row.docStatus === 'draft' && hasPerm('sal:price_list:remove')) {
    candidates.push({ key: 'delete', label: t('sal.common.delete'), type: 'danger', danger: true, divided: true })
  }

  const primaryOrder: RowActionKey[] = ['edit', 'submit', 'change', 'close']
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

function rowActionsOf(row: SalPriceList) {
  return rowActionMap.value.get(row.id) ?? getRowActionLayout(row)
}

const actionColWidth = useRowActionColWidth(rows, rowActionsOf)

function openCreate() {
  router.push('/sal/price-list/edit')
}

function goEdit(row: SalPriceList) {
  router.push({ path: '/sal/price-list/edit', query: { id: row.id } })
}

function triggerRowAction(row: SalPriceList, key: RowActionKey) {
  switch (key) {
    case 'edit':
      goEdit(row)
      break
    case 'submit':
      void handleSubmit(row)
      break
    case 'change':
      goPriceChange(row)
      break
    case 'close':
      void handleClose(row)
      break
    case 'delete':
      void handleDelete(row)
      break
  }
}

function handleMoreCommand(row: SalPriceList, cmd: string | number | Record<string, unknown>) {
  triggerRowAction(row, cmd as RowActionKey)
}

let firstActivation = true
onMounted(() => {
  loadRefs()
  refresh()
})

// 从专属编辑页保存返回或切回列表页签时刷新列表（首次激活跳过，避免与 onMounted 重复请求）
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
        <el-form-item :label="t('sal.priceList.billNoOrName')">
          <el-input v-model="query.billNo" :placeholder="t('sal.priceList.billNoOrNamePlaceholder')" clearable style="width: 170px" @keyup.enter="search" />
        </el-form-item>
        <el-form-item :label="t('sal.common.customer')">
          <el-select v-model="query.customerId" clearable filterable :placeholder="t('sal.common.all')" style="width: 170px">
            <el-option v-for="c in customers" :key="c.id" :label="c.customerName" :value="c.id" />
          </el-select>
        </el-form-item>
        <el-form-item :label="t('sal.priceList.priceLevel')">
          <el-input v-model="query.priceLevel" :placeholder="t('sal.priceList.priceLevelPlaceholder')" clearable style="width: 110px" @keyup.enter="search" />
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
      <el-button v-perm="'sal:price_list:add'" type="primary" :icon="Plus" @click="openCreate">{{ t('sal.priceList.createBtn') }}</el-button>
      <el-button v-perm="'sal:price_list:import'" :icon="Upload" @click="impexpVisible = true">{{ t('sal.common.import') }}</el-button>
      <el-button v-perm="'sal:price_list:export'" :icon="Download" @click="handleExport">{{ t('sal.common.export') }}</el-button>
    </template>

    <el-table v-loading="loading" :data="rows" height="100%" border stripe>
      <el-table-column v-if="isListColVisible('billNo')" prop="billNo" :label="t('sal.priceList.colBillNo')" width="170" fixed="left">
        <template #default="{ row }">
          <el-link type="primary" @click="openDetail(row)">{{ row.billNo }}</el-link>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('name')" prop="name" :label="t('sal.priceList.colName')" min-width="160" show-overflow-tooltip />
      <el-table-column v-if="isListColVisible('target')" :label="t('sal.priceList.colTarget')" min-width="170" show-overflow-tooltip>
        <template #default="{ row }">
          <span v-if="row.customerName">{{ t('sal.priceList.targetCustomerPrefix') }}{{ row.customerName }}</span>
          <el-tag v-else size="small" type="primary">{{ t('sal.priceList.targetLevelPrefix') }}{{ row.priceLevel }}</el-tag>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('currencyCode')" prop="currencyCode" :label="t('sal.common.currency')" width="80" align="center" />
      <el-table-column v-if="isListColVisible('taxIncluded')" :label="t('sal.common.taxMode')" width="90" align="center">
        <template #default="{ row }">
          <el-tag size="small" :type="row.taxIncluded ? 'success' : 'info'">{{ row.taxIncluded ? t('sal.common.taxIncluded') : t('sal.common.taxExcluded') }}</el-tag>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('effectiveRange')" :label="t('sal.priceList.colEffectiveRange')" min-width="195">
        <template #default="{ row }">
          {{ formatDate(row.effectiveFrom) }} ~ {{ row.effectiveTo ? formatDate(row.effectiveTo) : t('sal.priceList.longTerm') }}
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('status')" :label="t('sal.common.status')" width="95" align="center">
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
      <ImpExpDialog v-model="impexpVisible" provider-key="sal.price_list" :title="t('sal.priceList.importTitle')" @imported="refresh" />
    </template>
  </ListPageLayout>
</template>
