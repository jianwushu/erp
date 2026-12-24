<script setup lang="ts">
import { computed, onActivated, onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { ElMessage, ElMessageBox } from 'element-plus'
import { ArrowDown, Download, Plus, Refresh, Search, Upload } from '@element-plus/icons-vue'
import { hasPerm } from '@/kernel/directives/perm'
import { useTable } from '@/kernel/composables/useTable'
import {
  DocTraceDrawer,
  ImpExpDialog,
  ListPageLayout,
  UNIFIED_STATUS_OPTIONS,
  unifiedStatusMeta,
  useColumnConfig,
  useRowActionColWidth,
  type ColumnDef,
} from '@/erp-kit'
import { useBillNoQuery } from '../../../composables/useBillNoQuery'
import { exportProvider } from '@/modules/platform/api'
import {
  applyMfgSubstitute,
  auditMfgOrder,
  closeMfgOrder,
  createSubOrderFromShortage,
  deleteMfgOrder,
  getMfgOrder,
  listMfgOrders,
  listMfgOrgOptions,
  listMfgSubstitutes,
  pushPickFromOrder,
  reReserveMfgOrder,
  releaseMfgOrder,
  submitMfgOrder,
  triggerShortagePr,
  unauditMfgOrder,
  type MfgItemOption,
  type MfgOrderBomView,
  type MfgOrderDetailResp,
  type MfgOrderStockLine,
  type MfgOrderView,
  type SubstituteCandidate,
} from '@/modules/scm/mfg/api'

const router = useRouter()
const { t } = useI18n()

// ==================== 格式化与状态映射 ====================

const fmtQty = (v?: string | number | null) => {
  if (v === null || v === undefined || v === '') return '0'
  const n = Number(v)
  if (!Number.isFinite(n)) return String(v)
  return String(Math.round(n * 1e6) / 1e6)
}
const fmtDate = (v?: string | null) => (v ? String(v).slice(0, 10) : '-')

const supplyTypeLabel = (type?: string) =>
  ({
    make: t('mfg.common.supplyType.make'),
    buy: t('mfg.common.supplyType.buy'),
    outsource: t('mfg.common.supplyType.outsource'),
  })[type || ''] || t('mfg.common.supplyType.buy')
const supplyTypeTag = (type?: string): any => ({ make: 'warning', buy: 'success', outsource: 'info' }[type || ''] || 'info')
const docTypeLabel = (type: string) =>
  type === 'mfg_order' ? t('mfg.common.docType.mfgOrder') : t('mfg.common.docType.purRequisition')
const docStatusLabel = (s: string) =>
  ({
    draft: t('mfg.common.docStatus.draft'),
    pending: t('mfg.common.docStatus.pending'),
    approved: t('mfg.common.docStatus.approved'),
    rejected: t('mfg.common.docStatus.rejected'),
    voided: t('mfg.common.docStatus.voided'),
    deleted: t('mfg.common.docStatus.deleted'),
  })[s] || s
const docTagType = (doc: { docType: string; docStatus: string }): any =>
  doc.docStatus === 'approved' ? (doc.docType === 'mfg_order' ? 'warning' : 'success') : 'info'

// ==================== 库存准备状态（前台实时计算） ====================

interface StockSummary {
  total: number
  ready: number
  shortageCount: number
  shortageQty: number
}

function summaryFromStockLines(lines: MfgOrderStockLine[]): StockSummary {
  let ready = 0
  let shortageCount = 0
  let shortageQty = 0
  for (const l of lines) {
    const need = Math.max(0, Number(l.needQty || 0))
    const cover = Math.max(0, Number(l.availableQty || 0)) + Math.max(0, Number(l.reservedQty || 0))
    const sh = Math.max(0, need - cover)
    if (sh > 1e-9) {
      shortageCount++
      shortageQty += sh
    } else {
      ready++
    }
  }
  return { total: lines.length, ready, shortageCount, shortageQty }
}

function orderStockSummary(row?: MfgOrderView | null): StockSummary {
  if (!row) return { total: 0, ready: 0, shortageCount: 0, shortageQty: 0 }
  const lines = row.stockLines || []
  if (lines.length) return summaryFromStockLines(lines)
  return { total: 0, ready: 0, shortageCount: 0, shortageQty: 0 }
}

function stockStatusMetaOf(summary: StockSummary) {
  if (!summary.total) return { label: '—', tag: 'info' as any, detail: t('mfg.order.stockStatus.notExpanded') }
  if (summary.shortageCount === 0) {
    return {
      label: t('mfg.order.stockStatus.ready'),
      tag: 'success' as any,
      detail: t('mfg.order.stockStatus.readyDetail', { ready: summary.ready, total: summary.total }),
    }
  }
  if (summary.ready === 0) {
    return {
      label: t('mfg.order.stockStatus.shortage'),
      tag: 'danger' as any,
      detail: t('mfg.order.stockStatus.shortageDetail', { shortage: summary.shortageCount, total: summary.total }),
    }
  }
  return {
    label: t('mfg.order.stockStatus.partial'),
    tag: 'warning' as any,
    detail: t('mfg.order.stockStatus.partialDetail', {
      ready: summary.ready,
      total: summary.total,
      shortage: summary.shortageCount,
    }),
  }
}

const hasStockShortage = (row?: MfgOrderView | null) => Boolean(row) && orderStockSummary(row).shortageCount > 0

// ==================== 列表查询 ====================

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
} = useTable<MfgOrderView>(listMfgOrders, {
  billNo: '',
  itemId: '',
  planTrackNo: '',
  status: '',
})

useBillNoQuery(query, search)

const items = ref<MfgItemOption[]>([])

async function loadRefs() {
  const orgRes = await listMfgOrgOptions().catch(() => ({
    users: [],
    depts: [],
    items: [],
    warehouses: [],
    locations: [],
  }))
  items.value = orgRes?.items || []
}

onMounted(() => {
  loadRefs()
  refresh()
})

onActivated(() => {
  refresh()
})

// ==================== 状态动作可用性 ====================

function canSubmitDoc(row?: MfgOrderView | null) {
  return !!row && (row.status === 'draft' || row.status === 'rejected')
}
function canEditDoc(row?: MfgOrderView | null) {
  return canSubmitDoc(row)
}
function canUnauditOrder(row?: MfgOrderView | null) {
  return (
    !!row &&
    (row.status === 'approved' || (row.status === 'in_progress' && row.mfgStatus === 'released'))
  )
}
function canReleaseOrder(row?: MfgOrderView | null) {
  return !!row && row.status === 'approved' && row.mfgStatus === 'planned'
}
function canPushPick(row?: MfgOrderView | null) {
  return !!row && row.status === 'in_progress' && Number(row.remainPickQty || 0) > 0
}
function canContinueOrder(row?: MfgOrderView | null) {
  return !!row && (row.status === 'approved' || row.status === 'in_progress')
}
function canOpenShortage(row?: MfgOrderView | null) {
  return !!row && row.status === 'in_progress' && hasStockShortage(row)
}
function canReReserve(row?: MfgOrderView | null) {
  return !!row && !row.closed && row.mfgStatus === 'released' && hasStockShortage(row)
}
function canSubstitute(row?: MfgOrderView | null) {
  return canReReserve(row)
}
function canCloseOrder(row?: MfgOrderView | null) {
  return !!row && (row.status === 'approved' || row.status === 'in_progress' || row.status === 'done')
}

// ==================== 路由跳转 ====================

function openCreate() {
  router.push('/mfg/order/edit')
}

function openDetail(row: MfgOrderView, mode: 'edit' | 'view') {
  router.push({
    path: '/mfg/order/edit',
    query: mode === 'view' ? { id: row.id, mode: 'view' } : { id: row.id },
  })
}

function goOrderChange(id: string) {
  router.push({ path: '/mfg/order-change/edit', query: { orderId: id } })
}

// ==================== 列表行动作 ====================

async function handleSubmit(row: MfgOrderView) {
  await ElMessageBox.confirm(t('mfg.order.confirm.submit', { billNo: row.billNo }), t('mfg.common.confirm.submitTitle'))
  try {
    const res = await submitMfgOrder(row.id)
    ElMessage.success(
      res.docStatus === 'pending'
        ? t('mfg.order.messages.submittedPending')
        : t('mfg.order.messages.submittedDirectApproved'),
    )
  } finally {
    await refresh()
  }
}

async function handleAudit(row: MfgOrderView) {
  await ElMessageBox.confirm(t('mfg.order.confirm.audit', { billNo: row.billNo }), t('mfg.common.confirm.auditTitle'))
  try {
    await auditMfgOrder(row.id)
    ElMessage.success(t('mfg.order.messages.audited'))
  } finally {
    await refresh()
  }
}

async function handleUnaudit(row: MfgOrderView) {
  await ElMessageBox.confirm(
    t('mfg.order.confirm.unaudit', { billNo: row.billNo }),
    t('mfg.common.confirm.unauditTitle'),
    { type: 'warning' },
  )
  await unauditMfgOrder(row.id)
  ElMessage.success(t('mfg.order.messages.unaudited'))
  await refresh()
}

async function handleRelease(row: MfgOrderView) {
  try {
    const res = await releaseMfgOrder(row.id)
    const shortageCount = res?.shortages?.length || 0
    ElMessage.success(
      shortageCount > 0
        ? t('mfg.order.messages.releasedWithShortage', { count: shortageCount })
        : t('mfg.order.messages.releasedSuccess'),
    )
  } finally {
    await refresh()
  }
}

async function handleReReserve(row: MfgOrderView) {
  await reReserveMfgOrder(row.id)
  ElMessage.success(t('mfg.order.messages.reReserved'))
  await refresh()
}

async function handlePushPick(row: MfgOrderView) {
  const res = await pushPickFromOrder(row.id)
  ElMessage.success(t('mfg.order.messages.pushPickSuccess', { billNo: res.billNo }))
  await refresh()
  router.push({ path: '/mfg/pick/edit', query: { id: res.id } })
}

async function handleClose(row: MfgOrderView) {
  const { value } = await ElMessageBox.prompt(
    t('mfg.order.confirm.closePrompt'),
    t('mfg.order.confirm.closeTitle', { billNo: row.billNo }),
    {
      inputPlaceholder: t('mfg.order.confirm.closePlaceholder'),
      type: 'warning',
    },
  )
  await closeMfgOrder(row.id, { reason: value || '' })
  ElMessage.success(t('mfg.order.messages.closed'))
  await refresh()
}

async function handleDelete(row: MfgOrderView) {
  await ElMessageBox.confirm(t('mfg.order.confirm.delete', { billNo: row.billNo }), t('mfg.common.confirm.deleteTitle'), {
    type: 'warning',
  })
  await deleteMfgOrder(row.id)
  ElMessage.success(t('mfg.common.messages.deleted'))
  await refresh()
}

const traceVisible = ref(false)
const traceBillId = ref('')
function openTrace(row: { id: string }) {
  traceBillId.value = row.id
  traceVisible.value = true
}

// ==================== 列表行操作排版 ====================

type RowActionKey =
  | 'edit'
  | 'submit'
  | 'audit'
  | 'release'
  | 'pushPick'
  | 'unaudit'
  | 'change'
  | 'shortage'
  | 'rereserve'
  | 'substitute'
  | 'close'
  | 'trace'
  | 'delete'

interface RowActionItem {
  key: RowActionKey
  label: string
  type?: 'primary' | 'success' | 'warning' | 'danger' | 'info'
  danger?: boolean
  divided?: boolean
}

function getRowActionLayout(row: MfgOrderView): {
  primary: RowActionItem | null
  inlineExtra: RowActionItem | null
  more: RowActionItem[]
} {
  const candidates: RowActionItem[] = []
  if (canEditDoc(row) && hasPerm('mfg:order:edit')) {
    candidates.push({ key: 'edit', label: t('mfg.common.actions.edit'), type: 'primary' })
  }
  if (canSubmitDoc(row) && hasPerm('mfg:order:submit')) {
    candidates.push({ key: 'submit', label: t('mfg.common.actions.submitApproval'), type: 'primary' })
  }
  if (canSubmitDoc(row) && hasPerm('mfg:order:audit')) {
    candidates.push({ key: 'audit', label: t('mfg.common.actions.directAudit'), type: 'success' })
  }
  if (canReleaseOrder(row) && hasPerm('mfg:order:release')) {
    candidates.push({ key: 'release', label: t('mfg.order.actions.release'), type: 'warning' })
  }
  if (canPushPick(row) && hasPerm('mfg:pick:add')) {
    candidates.push({ key: 'pushPick', label: t('mfg.order.actions.pushPick'), type: 'primary' })
  }
  if (canUnauditOrder(row) && hasPerm('mfg:order:unaudit')) {
    candidates.push({ key: 'unaudit', label: t('mfg.common.actions.unaudit'), type: 'warning' })
  }
  if (canContinueOrder(row)) {
    candidates.push({ key: 'change', label: t('mfg.order.actions.change') })
  }
  if (canOpenShortage(row)) {
    candidates.push({ key: 'shortage', label: t('mfg.order.actions.shortage') })
  }
  if (canReReserve(row)) {
    candidates.push({ key: 'rereserve', label: t('mfg.order.actions.reReserve') })
  }
  if (canSubstitute(row)) {
    candidates.push({ key: 'substitute', label: t('mfg.order.actions.substitute') })
  }
  if (canCloseOrder(row)) {
    candidates.push({ key: 'close', label: t('mfg.order.actions.close') })
  }
  candidates.push({ key: 'trace', label: t('mfg.common.actions.trace') })
  if (canSubmitDoc(row) && hasPerm('mfg:order:remove')) {
    candidates.push({ key: 'delete', label: t('mfg.common.actions.delete'), type: 'danger', danger: true, divided: true })
  }

  const primaryOrder: RowActionKey[] = ['edit', 'submit', 'release', 'pushPick']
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

function rowActionsOf(row: MfgOrderView) {
  return rowActionMap.value.get(row.id) ?? getRowActionLayout(row)
}

const actionColWidth = useRowActionColWidth(rows, rowActionsOf)

function triggerRowAction(row: MfgOrderView, key: RowActionKey) {
  switch (key) {
    case 'edit':
      openDetail(row, 'edit')
      break
    case 'submit':
      void handleSubmit(row)
      break
    case 'audit':
      void handleAudit(row)
      break
    case 'release':
      void handleRelease(row)
      break
    case 'pushPick':
      void handlePushPick(row)
      break
    case 'unaudit':
      void handleUnaudit(row)
      break
    case 'change':
      goOrderChange(row.id)
      break
    case 'shortage':
      void openShortage(row.id)
      break
    case 'rereserve':
      void handleReReserve(row)
      break
    case 'substitute':
      void openSubstitutes(row.id)
      break
    case 'close':
      void handleClose(row)
      break
    case 'trace':
      openTrace(row)
      break
    case 'delete':
      void handleDelete(row)
      break
  }
}

// ==================== 缺料补料处理（列表快捷弹窗） ====================

const shortageVisible = ref(false)
const shortageDetail = ref<MfgOrderDetailResp | null>(null)
const shortageTableRef = ref<any>()
const selectedPurchaseBoms = ref<MfgOrderBomView[]>([])
const mergingPr = ref(false)
const pendingBomId = ref('')

const shortageLines = computed(() => (shortageDetail.value?.boms || []).filter((b) => Number(b.shortageQty) > 0))
const shortageActionable = computed(() => {
  const d = shortageDetail.value
  return !!d && !d.closed && (d.mfgStatus === 'released' || d.mfgStatus === 'started')
})
const pendingOf = (row: MfgOrderBomView) => Number(row.pendingQty || 0)
const canLinePurchase = (row: MfgOrderBomView) =>
  shortageActionable.value && row.supplyType !== 'make' && pendingOf(row) > 0
const canLineMake = (row: MfgOrderBomView) =>
  shortageActionable.value && row.supplyType === 'make' && pendingOf(row) > 0

const selectedPurchaseShortage = computed(() =>
  selectedPurchaseBoms.value.reduce((sum, row) => sum + Number(row.pendingQty || 0), 0).toFixed(2),
)

function onShortageSelect(rows: MfgOrderBomView[]) {
  selectedPurchaseBoms.value = rows.filter(canLinePurchase)
}

function selectAllPurchasable() {
  shortageLines.value.filter(canLinePurchase).forEach((row) => shortageTableRef.value?.toggleRowSelection(row, true))
}

async function openShortage(id: string) {
  selectedPurchaseBoms.value = []
  shortageDetail.value = await getMfgOrder(id)
  shortageVisible.value = true
}

async function reloadShortage() {
  const id = shortageDetail.value?.id
  if (!id) return
  shortageDetail.value = await getMfgOrder(id)
  await refresh()
}

async function handleMergePurchase() {
  if (!shortageDetail.value || !selectedPurchaseBoms.value.length) {
    return ElMessage.warning(t('mfg.order.messages.selectShortageLine'))
  }
  mergingPr.value = true
  try {
    const res = await triggerShortagePr(
      shortageDetail.value.id,
      selectedPurchaseBoms.value.map((row) => row.id),
    )
    ElMessage.success(
      res.generatedPrNo
        ? t('mfg.order.messages.mergedPrSuccess', {
            billNo: res.generatedPrNo,
            count: res.shortageCount || selectedPurchaseBoms.value.length,
          })
        : res.message || t('mfg.order.messages.noNewShortageNotified'),
    )
    await reloadShortage()
  } finally {
    mergingPr.value = false
  }
}

async function handleLinePurchase(row: MfgOrderBomView) {
  if (!shortageDetail.value) return
  pendingBomId.value = row.id
  try {
    const res = await triggerShortagePr(shortageDetail.value.id, [row.id])
    ElMessage.success(
      res.generatedPrNo
        ? t('mfg.order.messages.linePrSuccess', { billNo: res.generatedPrNo })
        : t('mfg.order.messages.noNewShortageNotified'),
    )
    await reloadShortage()
  } finally {
    pendingBomId.value = ''
  }
}

async function handleLineMake(row: MfgOrderBomView) {
  if (!shortageDetail.value) return
  pendingBomId.value = row.id
  try {
    const res = await createSubOrderFromShortage(shortageDetail.value.id, row.id)
    ElMessage.success(t('mfg.order.messages.subOrderSuccess', { billNo: res.billNo }))
    await reloadShortage()
  } finally {
    pendingBomId.value = ''
  }
}

function jumpRelatedDoc(doc: { docType: string; billNo: string }) {
  shortageVisible.value = false
  const path =
    doc.docType === 'mfg_order'
      ? { path: '/mfg/order', query: { billNo: doc.billNo } }
      : { path: '/pur/requisition', query: { billNo: doc.billNo } }
  router.push(path)
}

// ==================== 替代料（列表快捷弹窗） ====================

const subVisible = ref(false)
const subOrderId = ref('')
const substitutes = ref<SubstituteCandidate[]>([])

async function openSubstitutes(id: string) {
  subOrderId.value = id
  substitutes.value = (await listMfgSubstitutes(id)) || []
  if (!substitutes.value.length) {
    ElMessage.info(t('mfg.order.messages.noSubstitutes'))
    return
  }
  subVisible.value = true
}

async function handleApplySub(row: SubstituteCandidate) {
  await applyMfgSubstitute(subOrderId.value, { orderBomId: row.orderBomId, subItemId: row.subItemId })
  ElMessage.success(t('mfg.order.messages.substituteApplied', { code: row.subItemCode }))
  subVisible.value = false
  await refresh()
}

// ==================== 导入导出 ====================

const importVisible = ref(false)
async function handleExport() {
  await exportProvider('mfg.order', {})
  ElMessage.success(t('mfg.common.messages.exportDone'))
}

// ==================== 列表列显隐配置 ====================

const listColumnDefs: ColumnDef[] = [
  { key: 'billNo', get label() { return t('mfg.order.columns.billNo') }, locked: true },
  { key: 'billDate', get label() { return t('mfg.order.columns.billDate') } },
  { key: 'item', get label() { return t('mfg.order.columns.item') } },
  { key: 'bomVersion', get label() { return t('mfg.order.columns.bomVersion') } },
  { key: 'qty', get label() { return t('mfg.order.columns.qty') } },
  { key: 'stockStatus', get label() { return t('mfg.order.columns.stockStatus') } },
  { key: 'status', get label() { return t('mfg.order.columns.status') } },
]

const {
  visibleKeys: listVisibleKeys,
  isVisible: isListColVisible,
  resetColumns: resetListColumns,
} = useColumnConfig('mfg.order.list', listColumnDefs)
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
        <el-form-item :label="t('mfg.order.search.billNo')">
          <el-input v-model="query.billNo" :placeholder="t('mfg.order.search.billNoPlaceholder')" clearable style="width: 170px" @keyup.enter="search" />
        </el-form-item>
        <el-form-item :label="t('mfg.order.search.item')">
          <el-select v-model="query.itemId" :placeholder="t('mfg.order.search.itemPlaceholder')" clearable filterable style="width: 180px">
            <el-option v-for="it in items" :key="it.id" :label="`${it.itemCode} ${it.itemName}`" :value="it.id" />
          </el-select>
        </el-form-item>
        <el-form-item :label="t('mfg.order.search.trackNo')">
          <el-input v-model="query.planTrackNo" :placeholder="t('mfg.order.search.trackNoPlaceholder')" clearable style="width: 140px" @keyup.enter="search" />
        </el-form-item>
        <el-form-item :label="t('mfg.order.search.status')">
          <el-select v-model="query.status" :placeholder="t('mfg.common.placeholders.all')" clearable style="width: 130px">
            <el-option v-for="o in UNIFIED_STATUS_OPTIONS" :key="o.value" :label="o.label" :value="o.value" />
          </el-select>
        </el-form-item>
        <el-form-item>
          <el-button type="primary" :icon="Search" @click="search">{{ t('mfg.common.actions.search') }}</el-button>
          <el-button :icon="Refresh" @click="reset">{{ t('mfg.common.actions.reset') }}</el-button>
        </el-form-item>
      </el-form>
    </template>

    <template #toolbar>
      <el-button v-perm="'mfg:order:add'" type="primary" :icon="Plus" @click="openCreate">{{ t('mfg.order.createBtn') }}</el-button>
      <el-button v-perm="'mfg:order:import'" :icon="Upload" @click="importVisible = true">{{ t('mfg.common.actions.import') }}</el-button>
      <el-button v-perm="'mfg:order:export'" :icon="Download" @click="handleExport">{{ t('mfg.common.actions.export') }}</el-button>
    </template>

    <el-table v-loading="loading" :data="rows" height="100%" border stripe>
      <el-table-column v-if="isListColVisible('billNo')" prop="billNo" :label="t('mfg.order.columns.billNo')" width="165" fixed="left" show-overflow-tooltip>
        <template #default="{ row }">
          <el-link type="primary" @click="openDetail(row, 'view')">{{ row.billNo }}</el-link>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('billDate')" :label="t('mfg.order.columns.billDate')" width="110">
        <template #default="{ row }">{{ fmtDate(row.billDate) }}</template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('item')" :label="t('mfg.order.columns.item')" min-width="200" show-overflow-tooltip>
        <template #default="{ row }">
          <div>{{ row.itemCode }} {{ row.itemName }}</div>
          <div v-if="row.spec" class="text-xs text-gray-400">{{ row.spec }}</div>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('bomVersion')" prop="bomVersion" :label="t('mfg.order.columns.bomVersion')" width="90" align="center" />
      <el-table-column v-if="isListColVisible('qty')" :label="t('mfg.order.columns.qty')" width="130" align="right">
        <template #default="{ row }">
          <span class="tabular-nums font-medium">{{ fmtQty(row.planQty) }}</span>
          <span class="mx-1 text-gray-400">/</span>
          <span class="tabular-nums text-emerald-700">{{ fmtQty(row.completedQty) }}</span>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('stockStatus')" :label="t('mfg.order.columns.stockStatus')" min-width="165" align="center">
        <template #default="{ row }">
          <template v-if="orderStockSummary(row).total > 0">
            <el-tag :type="stockStatusMetaOf(orderStockSummary(row)).tag" size="small">
              {{ stockStatusMetaOf(orderStockSummary(row)).label }}
            </el-tag>
            <div class="mt-0.5 text-[11px] leading-none text-gray-400">
              {{ stockStatusMetaOf(orderStockSummary(row)).detail }}
            </div>
          </template>
          <span v-else class="text-gray-400">—</span>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('status')" :label="t('mfg.order.columns.status')" width="105" align="center">
        <template #default="{ row }">
          <el-tag :type="unifiedStatusMeta(row.status, row.statusLabel, row.statusTag).tagType" size="small">
            {{ unifiedStatusMeta(row.status, row.statusLabel, row.statusTag).label }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column :label="t('mfg.common.fields.operation')" :width="actionColWidth" fixed="right">
        <template #default="{ row }">
          <div class="erp-row-actions">
            <el-button link type="primary" @click="openDetail(row, 'view')">{{ t('mfg.common.actions.detail') }}</el-button>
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
              @command="(cmd: RowActionKey) => triggerRowAction(row, cmd)"
            >
              <el-button link type="primary">
                {{ t('mfg.common.actions.more') }}<el-icon class="el-icon--right"><ArrowDown /></el-icon>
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
      <!-- 缺料补料处理：外购走采购申请、自制走下级生产订单 -->
      <el-dialog v-model="shortageVisible" :title="t('mfg.order.shortageDialog.title')" width="1040px" @opened="selectAllPurchasable">
        <div class="mb-2 text-xs text-gray-500">
          {{ t('mfg.order.shortageDialog.hint') }}
        </div>
        <div class="mb-2 flex flex-wrap items-center gap-2">
          <el-button
            v-perm="'mfg:shortage:trigger'"
            type="primary"
            size="small"
            :disabled="!selectedPurchaseBoms.length"
            :loading="mergingPr"
            @click="handleMergePurchase"
          >
            {{ t('mfg.order.shortageDialog.mergePrBtn', { count: selectedPurchaseBoms.length }) }}
          </el-button>
          <span class="text-xs text-gray-500">
            {{ t('mfg.order.shortageDialog.mergeSummary', { qty: selectedPurchaseShortage }) }}
          </span>
        </div>
        <el-table
          ref="shortageTableRef"
          :data="shortageLines"
          border
          stripe
          size="small"
          :empty-text="t('mfg.order.shortageDialog.emptyText')"
          @selection-change="onShortageSelect"
        >
          <el-table-column type="selection" width="46" :selectable="canLinePurchase" />
          <el-table-column prop="lineNo" label="#" width="50" />
          <el-table-column :label="t('mfg.common.fields.childItem')" min-width="190">
            <template #default="{ row }">{{ row.itemCode }} {{ row.itemName }}</template>
          </el-table-column>
          <el-table-column :label="t('mfg.order.columns.supplyType')" width="90" align="center">
            <template #default="{ row }">
              <el-tag size="small" :type="supplyTypeTag(row.supplyType)">
                {{ supplyTypeLabel(row.supplyType) }}
              </el-tag>
            </template>
          </el-table-column>
          <el-table-column prop="shortageQty" :label="t('mfg.order.shortageDialog.shortageQty')" width="85" align="right" />
          <el-table-column prop="pendingQty" :label="t('mfg.order.shortageDialog.pendingQty')" width="85" align="right" />
          <el-table-column :label="t('mfg.order.shortageDialog.relatedDocs')" min-width="240">
            <template #default="{ row }">
              <template v-if="row.relatedDocs && row.relatedDocs.length">
                <el-tag
                  v-for="doc in row.relatedDocs"
                  :key="doc.docType + doc.docId"
                  size="small"
                  class="mr-1 cursor-pointer"
                  :type="doc.active ? docTagType(doc) : 'info'"
                  @click="jumpRelatedDoc(doc)"
                >
                  {{ docTypeLabel(doc.docType) }} {{ doc.billNo }}
                  <span v-if="!doc.active">({{ docStatusLabel(doc.docStatus) }})</span>
                </el-tag>
              </template>
              <span v-else class="text-xs text-gray-400">{{ t('mfg.order.body.notTriggered') }}</span>
            </template>
          </el-table-column>
          <el-table-column :label="t('mfg.common.fields.operation')" width="120" align="center">
            <template #default="{ row }">
              <el-button
                v-if="canLinePurchase(row)"
                v-perm="'mfg:shortage:trigger'"
                type="primary"
                size="small"
                :loading="pendingBomId === row.id"
                @click="handleLinePurchase(row)"
              >
                {{ t('mfg.order.shortageDialog.purchaseAction') }}
              </el-button>
              <el-button
                v-else-if="canLineMake(row)"
                v-perm="'mfg:shortage:sub-mo'"
                type="warning"
                size="small"
                :loading="pendingBomId === row.id"
                @click="handleLineMake(row)"
              >
                {{ t('mfg.order.shortageDialog.makeAction') }}
              </el-button>
              <span v-else class="text-xs text-gray-400">{{ t('mfg.order.shortageDialog.arranged') }}</span>
            </template>
          </el-table-column>
        </el-table>
        <template #footer>
          <el-button @click="shortageVisible = false">{{ t('mfg.common.actions.close') }}</el-button>
        </template>
      </el-dialog>

      <!-- 替代料一键替换弹窗 -->
      <el-dialog v-model="subVisible" :title="t('mfg.order.substituteDialog.title')" width="700px">
        <div class="mb-2 text-xs text-gray-500">
          {{ t('mfg.order.substituteDialog.hint') }}
        </div>
        <el-table :data="substitutes" border stripe size="small">
          <el-table-column :label="t('mfg.order.substituteDialog.mainItem')" min-width="140">
            <template #default="{ row }">
              {{ row.mainItemCode }} {{ row.mainItemName }} {{ t('mfg.order.substituteDialog.mainItemShortage', { qty: row.shortageQty }) }}
            </template>
          </el-table-column>
          <el-table-column :label="t('mfg.order.substituteDialog.subItem')" min-width="150">
            <template #default="{ row }">{{ row.subItemCode }} {{ row.subItemName }}</template>
          </el-table-column>
          <el-table-column prop="conversionRate" :label="t('mfg.order.substituteDialog.conversionRate')" width="75" align="right" />
          <el-table-column prop="subRequiredQty" :label="t('mfg.order.substituteDialog.subRequiredQty')" width="90" align="right" />
          <el-table-column prop="subAvailable" :label="t('mfg.order.substituteDialog.subAvailable')" width="95" align="right" />
          <el-table-column :label="t('mfg.common.fields.operation')" width="100" align="center">
            <template #default="{ row }">
              <el-button type="primary" size="small" @click="handleApplySub(row)">{{ t('mfg.order.substituteDialog.applyBtn') }}</el-button>
            </template>
          </el-table-column>
        </el-table>
      </el-dialog>

      <DocTraceDrawer v-model="traceVisible" bill-type="mfg_order" :bill-id="traceBillId" />
      <ImpExpDialog v-model="importVisible" provider-key="mfg.order" :title="t('mfg.order.importDialogTitle')" @imported="refresh" />
    </template>
  </ListPageLayout>
</template>
