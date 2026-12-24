<script setup lang="ts">
import { computed, onActivated, onMounted, reactive, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { ElMessage, ElMessageBox } from 'element-plus'
import { ArrowDown, Plus, Refresh, Search } from '@element-plus/icons-vue'
import { hasPerm } from '@/kernel/directives/perm'
import {
  confirmQuote,
  deleteQuote,
  formatDate,
  formatPrice,
  listPurOrgOptions,
  listQuotes,
  pushRFQToOrder,
  rejectQuote,
  type PurQuote,
  type PurSupplierOption,
} from '@/modules/scm/pur/api'
import {
  DocTraceDrawer,
  ListPageLayout,
  buildUnifiedStatusOptions,
  unifiedStatusMeta,
  useColumnConfig,
  useFieldPerm,
  useRowActionColWidth,
  type ColumnDef,
} from '@/erp-kit'

const route = useRoute()
const router = useRouter()
const { t } = useI18n()
const { canViewPurPrice } = useFieldPerm()

const loading = ref(false)
const rows = ref<PurQuote[]>([])
const total = ref(0)
const page = ref(1)
const pageSize = ref(20)

const QUOTE_UNIFIED_STATUS_OPTIONS = computed(() =>
  buildUnifiedStatusOptions(
    {
      approved: t('pur.quote.statusApproved'),
      done: t('pur.quote.statusDone'),
      rejected: t('pur.quote.statusRejected'),
      closed: t('pur.quote.statusClosed'),
    },
    ['draft', 'approved', 'done', 'rejected', 'closed'],
  ),
)

const query = reactive({
  billNo: '',
  supplierId: '',
  status: '',
})

const suppliers = ref<PurSupplierOption[]>([])

const traceVisible = ref(false)
const traceBillId = ref('')
const traceBillNo = ref('')

async function loadMaster() {
  const orgRes = await listPurOrgOptions().catch(() => ({ suppliers: [] }))
  suppliers.value = orgRes?.suppliers || []
}

async function load() {
  loading.value = true
  try {
    const res = await listQuotes({
      billNo: query.billNo || undefined,
      supplierId: query.supplierId || undefined,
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
  query.supplierId = ''
  query.status = ''
  page.value = 1
  load()
}

function openCreate(prefillRfqId?: string, prefillSupplierId?: string) {
  const q: Record<string, string> = {}
  if (prefillRfqId) q.rfqId = prefillRfqId
  if (prefillSupplierId) q.supplierId = prefillSupplierId
  void router.push({
    path: '/pur/quote/edit',
    query: Object.keys(q).length ? q : undefined,
  })
}

function openDetailById(id: string, edit = false) {
  void router.push({
    path: '/pur/quote/edit',
    query: edit ? { id } : { id, mode: 'view' },
  })
}

async function handlePushOrderFromQuote(row: PurQuote) {
  if (!row.rfqId) return
  await ElMessageBox.confirm(
    t('pur.quote.pushOrderConfirm', { billNo: row.rfqBillNo || '' }),
    t('pur.rfq.pushOrderTitle'),
    { confirmButtonText: t('pur.rfq.confirmPushBtn'), cancelButtonText: t('pur.common.actions.cancel') },
  )
  const res = await pushRFQToOrder(row.rfqId)
  ElMessage.success(t('pur.quote.pushedOrdersSuccess', { billNos: res.createdBillNos.join(', ') }))
}

async function handleConfirm(row: PurQuote) {
  await ElMessageBox.confirm(t('pur.quote.confirmQuotePrompt', { billNo: row.billNo }), t('pur.quickQuote.confirmQuote'))
  await confirmQuote(row.id)
  ElMessage.success(t('pur.quote.confirmedSuccess'))
  await load()
}

async function handleReject(row: PurQuote) {
  const { value } = await ElMessageBox.prompt(t('pur.quickQuote.rejectPrompt'), t('pur.quickQuote.rejectTitle', { billNo: row.billNo }))
  await rejectQuote(row.id, value || '')
  ElMessage.success(t('pur.quote.rejectedSuccess'))
  await load()
}

async function handleDelete(row: PurQuote) {
  await ElMessageBox.confirm(t('pur.quote.deleteConfirm', { billNo: row.billNo }), t('pur.common.messages.deleteConfirmTitle'), { type: 'warning' })
  await deleteQuote(row.id)
  ElMessage.success(t('pur.common.messages.deleteSuccess'))
  await load()
}

function openTrace(row: PurQuote) {
  traceBillId.value = row.id
  traceBillNo.value = row.billNo
  traceVisible.value = true
}

const listColumnDefs: ColumnDef[] = [
  { key: 'billNo', get label() { return t('pur.compare.colQuoteBillNo') }, locked: true },
  { key: 'rfqBillNo', get label() { return t('pur.quote.colRfqBillNo') } },
  { key: 'supplier', get label() { return t('pur.common.fields.supplier') } },
  { key: 'quoteDate', get label() { return t('pur.quickQuote.quoteDate') } },
  { key: 'validRange', get label() { return t('pur.quote.colValidRange') } },
  { key: 'totalAmountWithTax', get label() { return t('pur.quote.colTotalAmountWithTax') } },
  { key: 'quoteStatus', get label() { return t('pur.rfq.colQuoteStatus') } },
  { key: 'itemCount', get label() { return t('pur.priceList.colItemCount') } },
]

const {
  visibleKeys: listVisibleKeys,
  isVisible: isListColVisible,
  resetColumns: resetListColumns,
} = useColumnConfig('pur.quote.list', listColumnDefs)

type RowActionKey = 'edit' | 'confirm' | 'reject' | 'pushOrder' | 'trace' | 'delete'

interface RowActionItem {
  key: RowActionKey
  label: string
  type?: 'primary' | 'success' | 'warning' | 'danger' | 'info'
  danger?: boolean
  divided?: boolean
}

function getRowActionLayout(row: PurQuote) {
  const candidates: RowActionItem[] = []
  const editable = row.quoteStatus === 'draft' || row.quoteStatus === 'rejected'
  if (editable && hasPerm('pur:quote:edit')) candidates.push({ key: 'edit', label: t('pur.common.actions.edit'), type: 'primary' })
  if (editable && hasPerm('pur:quote:confirm')) candidates.push({ key: 'confirm', label: t('pur.quickQuote.confirmQuote'), type: 'success' })
  if (row.quoteStatus === 'confirmed' && hasPerm('pur:quote:confirm')) candidates.push({ key: 'reject', label: t('pur.quote.actReject'), type: 'warning' })
  if (row.quoteStatus === 'awarded' && row.rfqId && hasPerm('pur:order:add')) {
    candidates.push({ key: 'pushOrder', label: t('pur.requisition.actPushOrder'), type: 'success' })
  }
  candidates.push({ key: 'trace', label: t('pur.priceList.actTrace'), type: 'info' })
  if (editable && hasPerm('pur:quote:remove')) candidates.push({ key: 'delete', label: t('pur.common.actions.delete'), type: 'danger', danger: true, divided: true })

  const primaryOrder: RowActionKey[] = ['confirm', 'pushOrder', 'edit']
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

function rowActionsOf(row: PurQuote) {
  return rowActionMap.value.get(row.id) ?? getRowActionLayout(row)
}

const actionColWidth = useRowActionColWidth(rows, rowActionsOf)

function triggerRowAction(row: PurQuote, key: RowActionKey) {
  switch (key) {
    case 'edit':
      openDetailById(row.id, true)
      break
    case 'confirm':
      void handleConfirm(row)
      break
    case 'reject':
      void handleReject(row)
      break
    case 'pushOrder':
      void handlePushOrderFromQuote(row)
      break
    case 'trace':
      openTrace(row)
      break
    case 'delete':
      void handleDelete(row)
      break
  }
}

let mountedDone = false
onMounted(async () => {
  if (typeof route.query.id === 'string' && route.query.id) {
    void router.replace({ path: '/pur/quote/edit', query: { id: route.query.id, mode: 'view' } })
    return
  }
  if (typeof route.query.rfqId === 'string' && route.query.rfqId) {
    const q: Record<string, string> = { rfqId: route.query.rfqId }
    if (typeof route.query.supplierId === 'string' && route.query.supplierId) {
      q.supplierId = route.query.supplierId
    }
    void router.replace({ path: '/pur/quote/edit', query: q })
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
        <el-form-item :label="t('pur.priceChange.billNoFilterLabel')">
          <el-input v-model="query.billNo" clearable :placeholder="t('pur.quote.billNoPlaceholder')" style="width: 195px" @keyup.enter="load" @clear="load" />
        </el-form-item>
        <el-form-item :label="t('pur.common.fields.supplier')">
          <el-select v-model="query.supplierId" filterable clearable :placeholder="t('pur.priceList.allSuppliersPlaceholder')" style="width: 200px" @change="load">
            <el-option v-for="s in suppliers" :key="s.id" :label="`${s.supplierCode} ${s.supplierName}`" :value="s.id" />
          </el-select>
        </el-form-item>
        <el-form-item :label="t('pur.common.fields.status')">
          <el-select v-model="query.status" clearable :placeholder="t('pur.priceList.allPlaceholder')" style="width: 115px" @change="load">
            <el-option v-for="o in QUOTE_UNIFIED_STATUS_OPTIONS" :key="o.value" :label="o.label" :value="o.value" />
          </el-select>
        </el-form-item>
        <el-form-item>
          <el-button type="primary" :icon="Search" @click="load">{{ t('pur.common.actions.search') }}</el-button>
          <el-button :icon="Refresh" @click="resetQuery">{{ t('pur.common.actions.reset') }}</el-button>
        </el-form-item>
      </el-form>
    </template>

    <template #toolbar>
      <el-button v-perm="'pur:quote:add'" type="primary" :icon="Plus" @click="openCreate()">{{ t('pur.quote.createBtn') }}</el-button>
    </template>

    <el-table v-loading="loading" :data="rows" height="100%" border stripe>
      <el-table-column v-if="isListColVisible('billNo')" prop="billNo" :label="t('pur.compare.colQuoteBillNo')" width="180" fixed="left">
        <template #default="{ row }">
          <el-link type="primary" underline="never" @click="openDetailById(row.id)">{{ row.billNo }}</el-link>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('rfqBillNo')" :label="t('pur.quote.colRfqBillNo')" width="165">
        <template #default="{ row }">
          <el-link v-if="row.rfqId" type="primary" underline="never" @click="router.push({ path: '/pur/rfq/edit', query: { id: row.rfqId, mode: 'view' } })">
            {{ row.rfqBillNo || t('pur.quote.viewRfqLink') }}
          </el-link>
          <span v-else class="text-gray-400">{{ t('pur.quote.unsolicitedQuote') }}</span>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('supplier')" :label="t('pur.common.fields.supplier')" min-width="190" show-overflow-tooltip>
        <template #default="{ row }">{{ row.supplierCode }} {{ row.supplierName }}</template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('quoteDate')" :label="t('pur.quickQuote.quoteDate')" width="110" align="center">
        <template #default="{ row }">{{ formatDate(row.quoteDate) }}</template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('validRange')" :label="t('pur.priceList.colEffectiveRange')" min-width="180" align="center">
        <template #default="{ row }">{{ formatDate(row.validFrom) }} ~ {{ row.validTo ? formatDate(row.validTo) : t('pur.priceList.longTerm') }}</template>
      </el-table-column>
      <el-table-column v-if="canViewPurPrice && isListColVisible('totalAmountWithTax')" :label="t('pur.quote.colTotalAmountWithTax')" width="130" align="right">
        <template #default="{ row }">
          <span class="font-mono font-medium">{{ row.currencyCode }} {{ formatPrice(row.totalAmountWithTax) }}</span>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('quoteStatus')" :label="t('pur.common.fields.status')" width="95" align="center">
        <template #default="{ row }">
          <el-tag :type="unifiedStatusMeta(row.status, row.statusLabel, row.statusTag).tagType" size="small">
            {{ unifiedStatusMeta(row.status, row.statusLabel, row.statusTag).label }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('itemCount')" prop="itemCount" :label="t('pur.priceList.colItemCount')" width="65" align="center" />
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
      <DocTraceDrawer v-model="traceVisible" bill-type="pur_quote" :bill-id="traceBillId" :bill-no="traceBillNo" />
    </template>
  </ListPageLayout>
</template>
