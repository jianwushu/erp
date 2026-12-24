<script setup lang="ts">
import { computed, onActivated, onMounted, reactive, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { ElMessage, ElMessageBox } from 'element-plus'
import { ArrowDown, Plus, Refresh, Search } from '@element-plus/icons-vue'
import { hasPerm } from '@/kernel/directives/perm'
import {
  closeRFQ,
  deleteRFQ,
  formatDate,
  getRFQ,
  listPurOrgOptions,
  listRFQs,
  pushRFQToOrder,
  pushRFQToPriceList,
  reopenRFQ,
  submitRFQ,
  type PurCurrencyOption,
  type PurRFQ,
  type PurSupplierOption,
  type PurTaxRateOption,
} from '@/modules/scm/pur/api'
import { listItems, unwrapList, type MdmItem } from '@/modules/mdm/api'
import {
  DocTraceDrawer,
  ListPageLayout,
  buildUnifiedStatusOptions,
  unifiedStatusMeta,
  useColumnConfig,
  useRowActionColWidth,
  type ColumnDef,
} from '@/erp-kit'
import QuickQuoteDrawer from '../../components/QuickQuoteDrawer.vue'
import CompareDrawer from './CompareDrawer.vue'

const route = useRoute()
const router = useRouter()
const { t } = useI18n()

const loading = ref(false)
const rows = ref<PurRFQ[]>([])
const total = ref(0)
const page = ref(1)
const pageSize = ref(20)

const RFQ_UNIFIED_STATUS_OPTIONS = computed(() =>
  buildUnifiedStatusOptions({
    pending: t('pur.rfq.statusPending'),
    rejected: t('pur.rfq.statusRejected'),
    approved: t('pur.rfq.statusApproved'),
    in_progress: t('pur.rfq.statusInProgress'),
    done: t('pur.rfq.statusDone'),
    closed: t('pur.rfq.statusClosed'),
  }),
)

const query = reactive({
  billNo: '',
  status: '',
})

const items = ref<MdmItem[]>([])
const suppliers = ref<PurSupplierOption[]>([])
const currencies = ref<PurCurrencyOption[]>([])
const taxRates = ref<PurTaxRateOption[]>([])

// ==================== 页内快速报价抽屉 ====================
const quickQuoteVisible = ref(false)
const quickQuoteRFQ = ref<PurRFQ | null>(null)
const quickQuoteSupplierId = ref<string | undefined>(undefined)
const quickQuoteId = ref<string | undefined>(undefined)

// ==================== 比价定标抽屉 ====================
const compareVisible = ref(false)
const compareRfqId = ref('')
const compareRef = ref<InstanceType<typeof CompareDrawer> | null>(null)

// ==================== 追溯 ====================
const traceVisible = ref(false)
const traceBillId = ref('')
const traceBillNo = ref('')

async function loadMaster() {
  const orgRes = await listPurOrgOptions()
  items.value = (orgRes.items || []) as unknown as MdmItem[]
  suppliers.value = orgRes.suppliers || []
  currencies.value = orgRes.currencies || []
  taxRates.value = orgRes.taxRates || []
}

async function load() {
  loading.value = true
  try {
    const res = await listRFQs({
      billNo: query.billNo || undefined,
      status: query.status || undefined,
      page: page.value,
      pageSize: pageSize.value,
    })
    rows.value = res.list || []
    total.value = res.total || 0
  } finally {
    loading.value = false
  }
}

function resetQuery() {
  query.billNo = ''
  query.status = ''
  page.value = 1
  load()
}

function openCreate() {
  void router.push('/pur/rfq/edit')
}

function openDetailById(id: string, edit = false) {
  void router.push({
    path: '/pur/rfq/edit',
    query: edit ? { id } : { id, mode: 'view' },
  })
}

async function handleSubmit(row: PurRFQ) {
  await ElMessageBox.confirm(t('pur.rfq.publishConfirm', { billNo: row.billNo }), t('pur.rfq.publishTitle'))
  await submitRFQ(row.id)
  ElMessage.success(t('pur.rfq.publishedSuccess'))
  await load()
}

async function handleClose(row: PurRFQ) {
  const awarded = row.rfqStatus === 'awarded'
  const actionLabel = t(awarded ? 'pur.rfq.closeActionFinish' : 'pur.rfq.closeActionTerminate')
  const message = t(awarded ? 'pur.rfq.closeFinishConfirm' : 'pur.rfq.closeTerminateConfirm', { billNo: row.billNo })
  const { value } = await ElMessageBox.prompt(message, t('pur.rfq.closePromptTitle', { action: actionLabel, billNo: row.billNo }), {
    inputPlaceholder: t('pur.rfq.closeReasonPlaceholder'),
    confirmButtonText: t('pur.rfq.confirmCloseAction', { action: actionLabel }),
    cancelButtonText: t('pur.common.actions.cancel'),
  })
  await closeRFQ(row.id, value || '')
  ElMessage.success(t(awarded ? 'pur.rfq.finishedSuccess' : 'pur.rfq.terminatedSuccess'))
  await load()
}

async function handleReopen(row: PurRFQ) {
  await ElMessageBox.confirm(t('pur.rfq.reopenConfirm', { billNo: row.billNo }), t('pur.common.messages.reopenConfirmTitle'), {
    confirmButtonText: t('pur.common.actions.reopen'),
    cancelButtonText: t('pur.common.actions.cancel'),
    type: 'warning',
  })
  await reopenRFQ(row.id)
  ElMessage.success(t('pur.rfq.reopenedSuccess'))
  await load()
}

async function handleDelete(row: PurRFQ) {
  await ElMessageBox.confirm(t('pur.rfq.deleteConfirm', { billNo: row.billNo }), t('pur.common.messages.deleteConfirmTitle'), { type: 'warning' })
  await deleteRFQ(row.id)
  ElMessage.success(t('pur.common.messages.deleteSuccess'))
  await load()
}

async function openQuickQuote(rfqId: string, supplierId?: string, quoteId?: string) {
  const detail = await getRFQ(rfqId)
  quickQuoteRFQ.value = detail
  quickQuoteSupplierId.value = supplierId
  quickQuoteId.value = quoteId
  quickQuoteVisible.value = true
}

async function onQuickQuoteSaved(rfqId: string) {
  await load()
  const refreshed = await getRFQ(rfqId)
  quickQuoteRFQ.value = refreshed
  if (compareVisible.value && compareRfqId.value === rfqId) {
    await compareRef.value?.refresh(rfqId)
  }
}

function openCompareById(rfqId: string) {
  compareRfqId.value = rfqId
  compareVisible.value = true
}

function openCompare(row: PurRFQ) {
  openCompareById(row.id)
}

async function handlePushPriceListById(rfqId: string, mode: 'new' | 'change' = 'new') {
  const modeLabel = t(mode === 'change' ? 'pur.rfq.pushPriceModeChange' : 'pur.rfq.pushPriceModeNew')
  await ElMessageBox.confirm(t('pur.rfq.pushPriceConfirm', { mode: modeLabel }), t('pur.rfq.pushPriceTitle'))
  const res = await pushRFQToPriceList(rfqId, { mode })
  ElMessage.success(t('pur.rfq.generatedSuccess', { billNos: res.createdBillNos.join(', ') }))
  await load()
}

async function handlePushOrderById(rfqId: string, billNo?: string) {
  await ElMessageBox.confirm(
    t('pur.rfq.pushOrderConfirm', { billNo: billNo || '' }),
    t('pur.rfq.pushOrderTitle'),
    { confirmButtonText: t('pur.rfq.confirmPushBtn'), cancelButtonText: t('pur.common.actions.cancel') },
  )
  const res = await pushRFQToOrder(rfqId)
  ElMessage.success(t('pur.rfq.pushedOrdersSuccess', { billNos: res.createdBillNos.join(', ') }))
  await load()
}

function goOrderList(billNo?: string) {
  void router.push({ path: '/pur/order', query: billNo ? { billNo } : undefined })
}

function openTrace(row: PurRFQ) {
  traceBillId.value = row.id
  traceBillNo.value = row.billNo
  traceVisible.value = true
}

const listColumnDefs: ColumnDef[] = [
  { key: 'billNo', get label() { return t('pur.rfq.colBillNo') }, locked: true },
  { key: 'title', get label() { return t('pur.rfq.colTitle') } },
  { key: 'billDate', get label() { return t('pur.rfq.colBillDate') } },
  { key: 'deadlineAt', get label() { return t('pur.rfq.colDeadlineAt') } },
  { key: 'progress', get label() { return t('pur.rfq.colProgress') } },
  { key: 'status', get label() { return t('pur.common.fields.status') } },
  { key: 'pushedOrders', get label() { return t('pur.rfq.colPushedOrders') } },
  { key: 'itemCount', get label() { return t('pur.rfq.colItemCount') } },
]

const {
  visibleKeys: listVisibleKeys,
  isVisible: isListColVisible,
  resetColumns: resetListColumns,
} = useColumnConfig('pur.rfq.list', listColumnDefs)

type RowActionKey = 'edit' | 'submit' | 'compare' | 'quote' | 'pushOrder' | 'pushPriceList' | 'trace' | 'close' | 'reopen' | 'delete'

interface RowActionItem {
  key: RowActionKey
  label: string
  type?: 'primary' | 'success' | 'warning' | 'danger' | 'info'
  danger?: boolean
  divided?: boolean
}

function getRowActionLayout(row: PurRFQ) {
  const candidates: RowActionItem[] = []
  const editable = (row.docStatus === 'draft' || row.docStatus === 'rejected') && !row.closed
  const published = row.docStatus === 'approved'
  const awarded = row.rfqStatus === 'awarded'
  const awardPending = !awarded && row.awardStatus === 'pending'
  const awardRejected = !awarded && row.awardStatus === 'rejected'
  const hasPushedOrder = Boolean(row.pushedOrderNos && row.pushedOrderNos.length > 0)

  if (editable && hasPerm('pur:rfq:edit')) candidates.push({ key: 'edit', label: t('pur.common.actions.edit'), type: 'primary' })
  if (editable && hasPerm('pur:rfq:submit')) candidates.push({ key: 'submit', label: t('pur.rfq.publishTitle'), type: 'primary' })

  if (published && !row.closed && !awarded && !awardPending && hasPerm('pur:quote:add')) {
    candidates.push({ key: 'quote', label: t('pur.rfq.actQuote'), type: 'primary' })
  }
  if (published && hasPerm('pur:rfq:award')) {
    candidates.push({
      key: 'compare',
      label: t(awarded ? 'pur.rfq.actCompareResult' : awardPending ? 'pur.rfq.statusPending' : awardRejected ? 'pur.rfq.actReaward' : 'pur.rfq.actCompare'),
      type: awarded ? 'info' : awardRejected ? 'danger' : 'warning',
    })
  }
  if (awarded && !row.closed && !hasPushedOrder && hasPerm('pur:order:add')) {
    candidates.push({ key: 'pushOrder', label: t('pur.requisition.actPushOrder'), type: 'success' })
  }
  if (awarded && hasPerm('pur:price_list:add')) {
    candidates.push({ key: 'pushPriceList', label: t('pur.rfq.pushPriceTitle'), type: 'primary' })
  }

  candidates.push({ key: 'trace', label: t('pur.requisition.actTrace'), type: 'info' })
  if (published && !row.closed && !awardPending && hasPerm('pur:rfq:close')) {
    candidates.push({
      key: 'close',
      label: t(awarded ? 'pur.rfq.closeActionFinish' : 'pur.rfq.closeActionTerminate'),
      type: awarded ? 'success' : 'danger',
      danger: !awarded,
    })
  }
  if (row.closed && published && hasPerm('pur:rfq:reopen') && (!awarded || !hasPushedOrder)) {
    candidates.push({ key: 'reopen', label: t('pur.common.actions.reopen'), type: 'primary' })
  }
  if (editable && hasPerm('pur:rfq:remove')) candidates.push({ key: 'delete', label: t('pur.common.actions.delete'), type: 'danger', danger: true, divided: true })

  let primaryOrder: RowActionKey[] = ['edit', 'submit']
  if (row.closed) {
    primaryOrder = ['reopen', 'compare', 'pushPriceList']
  } else if (awarded) {
    primaryOrder = ['pushOrder', 'pushPriceList', 'compare']
  } else if (published) {
    primaryOrder = (row.quotedCount || 0) > 0 ? ['compare', 'quote'] : ['quote', 'compare']
  }
  const idx = candidates.findIndex((c) => primaryOrder.includes(c.key))
  const primary = idx >= 0 ? candidates.splice(idx, 1)[0] : null
  if (candidates.length === 1) return { primary, inlineExtra: candidates[0], more: [] }
  return { primary, inlineExtra: null, more: candidates }
}

const rowActionMap = computed(() => {
  const m = new Map<string, ReturnType<typeof getRowActionLayout>>()
  for (const r of rows.value) m.set(r.id, getRowActionLayout(r))
  return m
})

function rowActionsOf(row: PurRFQ) {
  return rowActionMap.value.get(row.id) ?? getRowActionLayout(row)
}

const actionColWidth = useRowActionColWidth(rows, rowActionsOf)

function triggerRowAction(row: PurRFQ, key: RowActionKey) {
  switch (key) {
    case 'edit':
      openDetailById(row.id, true)
      break
    case 'submit':
      void handleSubmit(row)
      break
    case 'quote':
      void openQuickQuote(row.id)
      break
    case 'compare':
      openCompare(row)
      break
    case 'pushOrder':
      void handlePushOrderById(row.id, row.billNo)
      break
    case 'pushPriceList':
      void handlePushPriceListById(row.id, 'new')
      break
    case 'trace':
      openTrace(row)
      break
    case 'close':
      void handleClose(row)
      break
    case 'reopen':
      void handleReopen(row)
      break
    case 'delete':
      void handleDelete(row)
      break
  }
}

let mountedDone = false
onMounted(async () => {
  if (typeof route.query.id === 'string' && route.query.id) {
    void router.replace({ path: '/pur/rfq/edit', query: { id: route.query.id, mode: 'view' } })
    return
  }
  await Promise.all([loadMaster(), load()])
  mountedDone = true
})

onActivated(() => {
  if (mountedDone) void load()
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
      <el-form :inline="true" :model="query" @submit.prevent="load">
        <el-form-item :label="t('pur.rfq.billNoOrTitleLabel')">
          <el-input v-model="query.billNo" clearable :placeholder="t('pur.rfq.billNoOrTitlePlaceholder')" style="width: 200px" @keyup.enter="load" @clear="load" />
        </el-form-item>
        <el-form-item :label="t('pur.common.fields.status')">
          <el-select v-model="query.status" clearable :placeholder="t('pur.priceList.allPlaceholder')" style="width: 125px" @change="load">
            <el-option v-for="o in RFQ_UNIFIED_STATUS_OPTIONS" :key="o.value" :label="o.label" :value="o.value" />
          </el-select>
        </el-form-item>
        <el-form-item>
          <el-button type="primary" :icon="Search" @click="load">{{ t('pur.common.actions.search') }}</el-button>
          <el-button :icon="Refresh" @click="resetQuery">{{ t('pur.common.actions.reset') }}</el-button>
        </el-form-item>
      </el-form>
    </template>

    <template #toolbar>
      <el-button v-perm="'pur:rfq:add'" type="primary" :icon="Plus" @click="openCreate">{{ t('pur.rfq.createBtn') }}</el-button>
    </template>

    <el-table v-loading="loading" :data="rows" height="100%" border stripe>
      <el-table-column v-if="isListColVisible('billNo')" prop="billNo" :label="t('pur.rfq.colBillNo')" width="180" fixed="left">
        <template #default="{ row }">
          <el-link type="primary" underline="never" @click="openDetailById(row.id)">{{ row.billNo }}</el-link>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('title')" prop="title" :label="t('pur.rfq.colTitle')" min-width="200" show-overflow-tooltip>
        <template #default="{ row }">
          <span class="font-medium">{{ row.title || '-' }}</span>
          <div v-if="row.sourcePrNo" class="text-xs text-gray-400">{{ t('pur.rfq.sourcePrPrefix', { billNo: row.sourcePrNo }) }}</div>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('billDate')" :label="t('pur.rfq.colBillDate')" width="110" align="center">
        <template #default="{ row }">{{ formatDate(row.billDate) }}</template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('deadlineAt')" :label="t('pur.rfq.colDeadlineAt')" width="140" align="center">
        <template #default="{ row }">{{ row.deadlineAt ? row.deadlineAt.slice(0, 16).replace('T', ' ') : '-' }}</template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('progress')" :label="t('pur.rfq.colProgress')" width="105" align="center">
        <template #default="{ row }">
          <el-tag :type="(row.quotedCount || 0) >= (row.supplierCount || 0) && (row.supplierCount || 0) > 0 ? 'success' : 'info'" size="small">
            {{ t('pur.rfq.quotedSuppliersCount', { quoted: row.quotedCount || 0, total: row.supplierCount || 0 }) }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('status')" :label="t('pur.common.fields.status')" width="95" align="center">
        <template #default="{ row }">
          <el-tag :type="unifiedStatusMeta(row.status, row.statusLabel, row.statusTag).tagType" size="small">
            {{ unifiedStatusMeta(row.status, row.statusLabel, row.statusTag).label }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('pushedOrders')" :label="t('pur.rfq.colPushedOrders')" min-width="150">
        <template #default="{ row }">
          <div v-if="row.pushedOrderNos?.length" class="flex flex-wrap gap-1">
            <el-link
              v-for="no in row.pushedOrderNos"
              :key="no"
              type="success"
              underline="never"
              class="text-xs"
              @click="goOrderList(no)"
            >
              {{ no }}
            </el-link>
          </div>
          <span v-else class="text-xs text-gray-400">-</span>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('itemCount')" prop="itemCount" :label="t('pur.rfq.colItemCount')" width="85" align="center" />
      <el-table-column :label="t('pur.common.fields.operation')" :width="actionColWidth" fixed="right">
        <template #default="{ row }">
          <div class="erp-row-actions">
            <el-button link type="primary" @click="openDetailById(row.id)">{{ t('pur.priceList.actDetail') }}</el-button>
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
            <el-dropdown v-if="rowActionsOf(row).more.length" trigger="click" @command="triggerRowAction(row, $event)">
              <el-button link type="primary">{{ t('pur.common.actions.more') }}<el-icon class="el-icon--right"><ArrowDown /></el-icon></el-button>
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
      <!-- 页内快速报价抽屉（零跳转） -->
      <QuickQuoteDrawer
        v-model="quickQuoteVisible"
        :rfq="quickQuoteRFQ"
        :initial-supplier-id="quickQuoteSupplierId"
        :quote-id="quickQuoteId"
        :items="items"
        :suppliers="suppliers"
        :currencies="currencies"
        :tax-rates="taxRates"
        @saved="onQuickQuoteSaved"
        @go-compare="openCompareById"
      />

      <!-- 比价定标抽屉 -->
      <CompareDrawer
        ref="compareRef"
        v-model="compareVisible"
        :rfq-id="compareRfqId"
        @open-quote="(id) => openQuickQuote(id)"
        @changed="load"
      />

      <DocTraceDrawer v-model="traceVisible" bill-type="pur_rfq" :bill-id="traceBillId" :bill-no="traceBillNo" />
    </template>
  </ListPageLayout>
</template>
