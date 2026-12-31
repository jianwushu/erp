<script setup lang="ts">
import { computed, onActivated, onMounted, reactive, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { ElMessage, ElMessageBox } from 'element-plus'
import { ArrowDown, Plus, Refresh, Search } from '@element-plus/icons-vue'
import { hasPerm } from '@/kernel/directives/perm'
import { useTable } from '@/kernel/composables/useTable'
import {
  DocTraceDrawer,
  ListPageLayout,
  sortNumeric,
  SplitMergeWorkbench,
  TableRowActions,
  toRfc3339Date,
  buildUnifiedStatusOptions,
  unifiedStatusMeta,
  useColumnConfig,
  useFieldPerm,
  type ColumnDef,
  type TableRowActionItem,
  type WorkbenchSourceLine,
  type WorkbenchTargetPayload,
} from '@/erp-kit'
import { useBillNoQuery } from '../../../composables/useBillNoQuery'
import {
  addDaysStr,
  batchPushRequisitionsToOrders,
  closeRequisition,
  deleteRequisition,
  formatDate,
  formatDateTime,
  formatMoney,
  formatQty,
  getRequisition,
  listPurOrgOptions,
  listRequisitions,
  metaOf,
  pushRequisitionToOrder,
  pushRequisitionToRFQ,
  reopenRequisition,
  SOURCE_CHANNEL_OPTIONS,
  submitRequisition,
  toNumber,
  unauditRequisition,
  type PurOrgDept,
  type PurRequisition,
  type PurSupplierOption,
} from '@/modules/erp/pur/api'

const route = useRoute()
const router = useRouter()
const { t } = useI18n()
const { canViewPurEstPrice } = useFieldPerm()

const suppliers = ref<PurSupplierOption[]>([])
const orgDepts = ref<PurOrgDept[]>([])

const { loading, list, total, page, pageSize, query, load, search, reset } = useTable<
  PurRequisition,
  {
    billNo: string
    deptId: string
    applicantKeyword: string
    status: string
  }
>(listRequisitions, {
  billNo: '',
  deptId: '',
  applicantKeyword: '',
  status: '',
})

const REQUISITION_STATUS_OPTIONS = computed(() =>
  buildUnifiedStatusOptions({
    approved: t('pur.requisition.statusApproved'),
    in_progress: t('pur.requisition.statusInProgress'),
    done: t('pur.requisition.statusDone'),
  }),
)

/** 仍有剩余可下推量且处于待下单/部分转单的申请单允许下推采购订单。 */
function canPushRequisition(req?: PurRequisition | null): boolean {
  return Boolean(
    req &&
      (req.status === 'approved' || req.status === 'in_progress') &&
      toNumber(req.remainQty) > 0,
  )
}

/** 尚未全部转单且未关闭的申请单允许手工关闭（待下单、部分转单）。 */
function canCloseRequisition(req?: PurRequisition | null): boolean {
  return Boolean(req && (req.status === 'approved' || req.status === 'in_progress'))
}

function openCreate() {
  void router.push('/pur/requisition/edit')
}

function openDetail(row: PurRequisition, readonly: boolean) {
  void router.push({
    path: '/pur/requisition/edit',
    query: readonly ? { id: row.id, mode: 'view' } : { id: row.id },
  })
}

async function handleSubmit(row: PurRequisition) {
  await ElMessageBox.confirm(
    t('pur.requisition.submitConfirm', { billNo: row.billNo }),
    t('pur.common.messages.submitConfirmTitle'),
    { type: 'warning' },
  )
  const res = await submitRequisition(row.id)
  ElMessage.success(t(res.docStatus === 'pending' ? 'pur.common.messages.submitPending' : 'pur.common.messages.submitAutoApproved'))
  await load()
}

async function handleUnaudit(row: PurRequisition) {
  await ElMessageBox.confirm(t('pur.requisition.unauditConfirm', { billNo: row.billNo }), t('pur.common.messages.unauditConfirmTitle'), {
    type: 'warning',
  })
  await unauditRequisition(row.id)
  ElMessage.success(t('pur.requisition.unauditSuccess'))
  await load()
}

async function handleClose(row: PurRequisition) {
  const { value } = await ElMessageBox.prompt(
    t('pur.requisition.closeConfirm', { billNo: row.billNo }),
    t('pur.requisition.closeConfirmTitle'),
    {
      inputPlaceholder: t('pur.requisition.closeReasonPlaceholder'),
      confirmButtonText: t('pur.requisition.confirmCloseBtn'),
      cancelButtonText: t('pur.common.actions.cancel'),
      type: 'warning',
    },
  )
  await closeRequisition(row.id, { reason: value || '' })
  ElMessage.success(t('pur.requisition.closedSuccess'))
  await load()
}

async function handleReopen(row: PurRequisition) {
  await ElMessageBox.confirm(
    t('pur.requisition.reopenConfirm', { billNo: row.billNo }),
    t('pur.common.messages.reopenConfirmTitle'),
    { confirmButtonText: t('pur.common.actions.reopen'), cancelButtonText: t('pur.common.actions.cancel'), type: 'warning' },
  )
  await reopenRequisition(row.id)
  ElMessage.success(t('pur.requisition.reopenedSuccess'))
  await load()
}

async function handleDelete(row: PurRequisition) {
  await ElMessageBox.confirm(t('pur.requisition.deleteConfirm', { billNo: row.billNo }), t('pur.common.messages.deleteConfirmTitle'), {
    type: 'warning',
  })
  await deleteRequisition(row.id)
  ElMessage.success(t('pur.common.messages.deleteSuccess'))
  await load()
}

// ==================== 一键下推采购订单 ====================
const pushVisible = ref(false)
const pushing = ref(false)
const pushTargetRow = ref<PurRequisition | null>(null)
const pushForm = reactive({
  supplierId: '',
  expectedDate: addDaysStr(7),
  remark: '',
})

async function openPushOrder(row: PurRequisition) {
  pushTargetRow.value = row
  const sups = await ensureSuppliers()
  pushForm.supplierId = sups[0]?.id || ''
  pushForm.expectedDate = addDaysStr(7)
  pushForm.remark = t('pur.requisition.pushPoRemark', { billNo: row.billNo })
  pushVisible.value = true
}

async function handlePushOrder() {
  if (!pushTargetRow.value) return
  if (!pushForm.supplierId) {
    ElMessage.warning(t('pur.requisition.selectSupplierRequired'))
    return
  }
  pushing.value = true
  try {
    const po = await pushRequisitionToOrder(pushTargetRow.value.id, {
      supplierId: pushForm.supplierId,
      expectedDate: toRfc3339Date(pushForm.expectedDate),
      remark: pushForm.remark,
    })
    pushVisible.value = false
    await load()
    ElMessage.success(t('pur.requisition.pushedPoSuccess', { billNo: po?.billNo || '' }))
    router.push(po?.id ? { path: '/pur/order/edit', query: { id: po.id } } : { path: '/pur/order' })
  } finally {
    pushing.value = false
  }
}

// ==================== 追溯 ====================
const traceVisible = ref(false)
const traceBillId = ref('')
function openTrace(row: PurRequisition) {
  traceBillId.value = row.id
  traceVisible.value = true
}

const deptsLoaded = ref(false)
const deptsLoading = ref(false)

async function ensureDeptsLoaded(visible: boolean) {
  if (!visible || deptsLoaded.value || deptsLoading.value) return
  deptsLoading.value = true
  try {
    const orgRes = await listPurOrgOptions(['depts']).catch(() => ({ depts: [] as PurOrgDept[] }))
    orgDepts.value = orgRes?.depts || []
    deptsLoaded.value = true
  } finally {
    deptsLoading.value = false
  }
}

async function ensureSuppliers(): Promise<PurSupplierOption[]> {
  if (suppliers.value.length > 0) return suppliers.value
  const orgRes = await listPurOrgOptions(['suppliers']).catch(() => ({ suppliers: [] as PurSupplierOption[] }))
  suppliers.value = orgRes?.suppliers || []
  return suppliers.value
}

useBillNoQuery(query, search)

const allListColumns: ColumnDef[] = [
  { key: 'billNo', get label() { return t('pur.requisition.colBillNo') }, locked: true },
  { key: 'billDate', get label() { return t('pur.requisition.colBillDate') } },
  { key: 'deptName', get label() { return t('pur.requisition.colDeptName') } },
  { key: 'applicantName', get label() { return t('pur.requisition.colApplicantName') } },
  { key: 'totalQty', get label() { return t('pur.requisition.colTotalQty') } },
  { key: 'estAmountWithTax', get label() { return t('pur.requisition.colEstAmountWithTax') }, perm: 'erp:field:pur_est_price' },
  { key: 'requiredDate', get label() { return t('pur.requisition.colRequiredDate') } },
  { key: 'sourceChannel', get label() { return t('pur.requisition.colSourceChannel') } },
  { key: 'status', get label() { return t('pur.common.fields.status') } },
  { key: 'changed', get label() { return t('pur.requisition.colChanged') } },
  { key: 'approvedAt', get label() { return t('pur.common.fields.approvedAt') } },
  { key: 'remark', get label() { return t('pur.requisition.colRemark') } },
]

const listColumnDefs = allListColumns

const {
  visibleKeys: listVisibleKeys,
  isVisible: isListColVisible,
  resetColumns: resetListColumns,
} = useColumnConfig('pur.requisition.list', allListColumns)

async function handlePushRFQ(row: PurRequisition) {
  const rfq = await pushRequisitionToRFQ(row.id, { title: t('pur.requisition.pushRfqTitle', { billNo: row.billNo }) })
  ElMessage.success(t('pur.requisition.pushedRfqSuccess', { billNo: rfq?.billNo || '' }))
  router.push(rfq?.id ? { path: '/pur/rfq/edit', query: { id: rfq.id } } : { path: '/pur/rfq' })
}

type RowActionKey = 'edit' | 'submit' | 'push' | 'pushRfq' | 'unaudit' | 'close' | 'reopen' | 'trace' | 'delete'

interface RowActionItem {
  key: RowActionKey
  label: string
  type?: 'primary' | 'success' | 'warning' | 'danger' | 'info'
  danger?: boolean
  divided?: boolean
}

function getRowActionLayout(row: PurRequisition): {
  primary: RowActionItem | null
  inlineExtra: RowActionItem | null
  more: RowActionItem[]
} {
  const candidates: RowActionItem[] = []
  const editable = row.status === 'draft' || row.status === 'rejected'
  if (editable && hasPerm('pur:requisition:edit')) {
    candidates.push({ key: 'edit', label: t('pur.common.actions.edit'), type: 'primary' })
  }
  if (editable && hasPerm('pur:requisition:submit')) {
    candidates.push({ key: 'submit', label: t('pur.common.actions.submit'), type: 'primary' })
  }
  if (canPushRequisition(row) && hasPerm('pur:requisition:push')) {
    candidates.push({ key: 'push', label: t('pur.requisition.actPushOrder'), type: 'success' })
  }
  if (canPushRequisition(row) && hasPerm('pur:rfq:add')) {
    candidates.push({ key: 'pushRfq', label: t('pur.requisition.actPushRfq'), type: 'primary' })
  }
  if (row.status === 'approved' && (row.execStatus || 'none') === 'none' && hasPerm('pur:requisition:unaudit')) {
    candidates.push({ key: 'unaudit', label: t('pur.common.actions.unaudit'), type: 'warning' })
  }
  if (canCloseRequisition(row) && hasPerm('pur:requisition:close')) {
    candidates.push({ key: 'close', label: t('pur.common.actions.close'), type: 'warning' })
  }
  if (row.status === 'closed' && hasPerm('pur:requisition:reopen')) {
    candidates.push({ key: 'reopen', label: t('pur.common.actions.reopen'), type: 'primary' })
  }
  candidates.push({ key: 'trace', label: t('pur.requisition.actTrace'), type: 'primary' })
  if ((row.status === 'draft' || row.status === 'rejected') && hasPerm('pur:requisition:remove')) {
    candidates.push({ key: 'delete', label: t('pur.common.actions.delete'), type: 'danger', danger: true, divided: true })
  }

  const primaryOrder: RowActionKey[] = ['edit', 'submit', 'push', 'reopen']
  const primaryIdx = candidates.findIndex((item) => primaryOrder.includes(item.key))
  const primary = primaryIdx >= 0 ? candidates.splice(primaryIdx, 1)[0] : null

  if (candidates.length === 1) {
    return { primary, inlineExtra: candidates[0], more: [] }
  }
  return { primary, inlineExtra: null, more: candidates }
}

const selectedReqs = ref<PurRequisition[]>([])
const reqTableRef = ref<any>(null)
const wbVisible = ref(false)
const wbSourceLines = ref<WorkbenchSourceLine[]>([])
const wbSubmitting = ref(false)
const batchResultVisible = ref(false)
const batchResultBills = ref<Array<{ id: string; billNo: string; lineCount: number; totalQty: string | number }>>([])

const wbPartnerOptions = computed(() =>
  suppliers.value.map((s) => ({ id: s.id, label: `${s.supplierCode} ${s.supplierName}` })),
)

function isReqSelectable(row: PurRequisition): boolean {
  return canPushRequisition(row)
}

function onReqSelectionChange(rows: PurRequisition[]) {
  selectedReqs.value = rows
}

function clearReqSelection() {
  reqTableRef.value?.clearSelection?.()
  selectedReqs.value = []
}

async function openReqWorkbench(sourceReqs: PurRequisition[]) {
  if (!sourceReqs.length) return
  const [sups, details] = await Promise.all([
    ensureSuppliers(),
    Promise.all(sourceReqs.map((r) => getRequisition(r.id))),
  ])
  const supMap = new Map(sups.map((s) => [s.id, s.supplierName]))
  const lines: WorkbenchSourceLine[] = []
  for (const d of details) {
    for (const it of d.items || []) {
      const rem = Number(it.qty || 0) - Number(it.linkedQty || 0)
      if (!it.id || it.closed || rem <= 1e-9) continue
      const supId = it.suggestedSupplierId || it.suggestSupplierId || undefined
      const supName = it.suggestSupplierName || (supId ? supMap.get(supId) : undefined)
      lines.push({
        srcId: d.id,
        srcBillNo: d.billNo,
        srcLineId: it.id,
        lineNo: it.lineNo ?? 0,
        itemId: it.itemId,
        itemCode: it.itemCode,
        itemName: it.itemName || it.itemCode || it.itemId,
        unitId: it.unitId || '',
        unitName: it.unitName,
        partnerId: supId,
        partnerName: supName,
        remainQty: Number(rem.toFixed(6)),
        price: Number(it.estPrice || 0),
        priceWithTax: Number(it.estPriceWithTax || 0),
        taxRate: Number(it.taxRate || 0),
        expectedDate: it.requiredDate || undefined,
        remark: it.remark || '',
      })
    }
  }
  if (lines.length === 0) {
    ElMessage.warning(t('erpKit.workbench.noPushableLines'))
    return
  }
  wbSourceLines.value = lines
  wbVisible.value = true
}

async function handleReqWorkbenchSubmit(targets: WorkbenchTargetPayload[]) {
  wbSubmitting.value = true
  try {
    const res = await batchPushRequisitionsToOrders({
      targets: targets.map((t) => ({
        supplierId: t.partnerId || undefined,
        warehouseId: t.warehouseId || undefined,
        remark: t.remark || undefined,
        items: t.items.map((it) => ({
          itemId: it.itemId,
          unitId: it.unitId,
          qty: String(it.qty),
          price: String(it.price),
          priceWithTax: String(it.priceWithTax),
          taxRate: String(it.taxRate),
          remark: it.remark || undefined,
          sources: it.sources.map((s) => ({
            srcId: s.srcId,
            srcLineId: s.srcLineId,
            qty: String(s.qty),
          })),
        })),
      })),
    })
    wbVisible.value = false
    clearReqSelection()
    await load()
    if (res.bills.length === 1) {
      ElMessage.success(t('erpKit.workbench.draftCreated', { billNo: res.bills[0].billNo }))
      router.push({ path: '/pur/order/edit', query: { id: res.bills[0].id } })
    } else if (res.bills.length > 1) {
      batchResultBills.value = res.bills
      batchResultVisible.value = true
    }
  } finally {
    wbSubmitting.value = false
  }
}

function getCompactReqRowActions(row: PurRequisition): {
  primary: TableRowActionItem | null
  primaryMenu: TableRowActionItem[]
  more: TableRowActionItem[]
} {
  const editable = row.status === 'draft' || row.status === 'rejected'
  if (editable) {
    const more: TableRowActionItem[] = []
    if (hasPerm('pur:requisition:submit')) more.push({ key: 'submit', label: t('pur.common.actions.submit') })
    if (hasPerm('pur:requisition:remove')) more.push({ key: 'delete', label: t('pur.common.actions.delete'), danger: true, divided: more.length > 0 })
    return {
      primary: hasPerm('pur:requisition:edit') ? { key: 'edit', label: t('pur.common.actions.edit') } : { key: 'trace', label: t('pur.requisition.actTrace') },
      primaryMenu: [],
      more,
    }
  }
  if (row.status === 'closed') {
    const canReopen = hasPerm('pur:requisition:reopen')
    return {
      primary: canReopen ? { key: 'reopen', label: t('pur.common.actions.reopen') } : { key: 'trace', label: t('pur.requisition.actTrace') },
      primaryMenu: [],
      more: canReopen ? [{ key: 'trace', label: t('pur.requisition.actTrace') }] : [],
    }
  }
  if (canPushRequisition(row)) {
    const pushMenu: TableRowActionItem[] = []
    if (hasPerm('pur:requisition:push')) {
      pushMenu.push({ key: 'push', label: t('pur.requisition.actPushOrder') })
    }
    if (hasPerm('pur:rfq:add')) {
      pushMenu.push({ key: 'pushRfq', label: t('pur.requisition.actPushRfq') })
    }
    if (hasPerm('pur:requisition:push')) {
      pushMenu.push({ key: 'workbenchPo', label: t('pur.workbench.actSplitPo'), divided: pushMenu.length > 0 })
    }
    const more: TableRowActionItem[] = [{ key: 'trace', label: t('pur.requisition.actTrace') }]
    if (canCloseRequisition(row) && hasPerm('pur:requisition:close')) {
      more.push({ key: 'close', label: t('pur.common.actions.close') })
    }
    if (pushMenu.length > 0) {
      return {
        primary: { key: pushMenu[0].key, label: t('erpKit.actions.push') },
        primaryMenu: pushMenu,
        more,
      }
    }
  }
  return {
    primary: { key: 'trace', label: t('pur.requisition.actTrace') },
    primaryMenu: [],
    more: [],
  }
}

function handleCompactReqRowAction(row: PurRequisition, key: string) {
  if (key === 'workbenchPo') {
    void openReqWorkbench([row])
    return
  }
  triggerRowAction(row, key as RowActionKey)
}

function triggerRowAction(row: PurRequisition, key: RowActionKey) {
  switch (key) {
    case 'edit':
      openDetail(row, false)
      break
    case 'submit':
      void handleSubmit(row)
      break
    case 'push':
      openPushOrder(row)
      break
    case 'pushRfq':
      void handlePushRFQ(row)
      break
    case 'unaudit':
      void handleUnaudit(row)
      break
    case 'close':
      void handleClose(row)
      break
    case 'reopen':
      void handleReopen(row)
      break
    case 'trace':
      openTrace(row)
      break
    case 'delete':
      void handleDelete(row)
      break
  }
}

function handleMoreCommand(row: PurRequisition, cmd: string | number | Record<string, unknown>) {
  triggerRowAction(row, cmd as RowActionKey)
}

let mountedDone = false
onMounted(async () => {
  if (typeof route.query.id === 'string' && route.query.id) {
    void router.replace({ path: '/pur/requisition/edit', query: { id: route.query.id, mode: 'view' } })
    return
  }
  await load()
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
      <el-form :inline="true" :model="query" @submit.prevent="search">
        <el-form-item :label="t('pur.requisition.colBillNo')">
          <el-input
            v-model="query.billNo"
            clearable
            :placeholder="t('pur.requisition.billNoPlaceholder')"
            style="width: 150px"
            @keyup.enter="search"
          />
        </el-form-item>
        <el-form-item :label="t('pur.requisition.colDeptName')">
          <el-select
            v-model="query.deptId"
            clearable
            filterable
            :loading="deptsLoading"
            :placeholder="t('pur.requisition.allDeptsPlaceholder')"
            style="width: 140px"
            @visible-change="ensureDeptsLoaded"
          >
            <el-option v-for="d in orgDepts" :key="d.id" :label="d.name" :value="d.id" />
          </el-select>
        </el-form-item>
        <el-form-item :label="t('pur.requisition.colApplicantName')">
          <el-input
            v-model="query.applicantKeyword"
            clearable
            :placeholder="t('pur.requisition.applicantPlaceholder')"
            style="width: 130px"
            @keyup.enter="search"
          />
        </el-form-item>
        <el-form-item :label="t('pur.common.fields.status')">
          <el-select v-model="query.status" clearable :placeholder="t('pur.priceList.allPlaceholder')" style="width: 130px">
            <el-option v-for="opt in REQUISITION_STATUS_OPTIONS" :key="opt.value" :label="opt.label" :value="opt.value" />
          </el-select>
        </el-form-item>
        <el-form-item>
          <el-button type="primary" :icon="Search" @click="search">{{ t('pur.common.actions.search') }}</el-button>
          <el-button :icon="Refresh" @click="reset">{{ t('pur.common.actions.reset') }}</el-button>
        </el-form-item>
      </el-form>
    </template>

    <template #toolbar>
      <template v-if="selectedReqs.length > 0">
        <span class="mr-2 text-xs font-medium text-slate-600">{{ t('erpKit.actions.selectedCount', { count: selectedReqs.length }) }}</span>
        <el-button v-perm="'pur:requisition:push'" type="primary" @click="openReqWorkbench(selectedReqs)">
          {{ t('pur.workbench.actWorkbenchPo') }}
        </el-button>
        <el-button @click="clearReqSelection">{{ t('erpKit.actions.clearSelection') }}</el-button>
      </template>
      <template v-else>
        <el-button v-perm="'pur:requisition:add'" type="primary" :icon="Plus" @click="openCreate">
          {{ t('pur.requisition.createBtn') }}
        </el-button>
      </template>
    </template>

    <el-table ref="reqTableRef" v-loading="loading" :data="list" height="100%" border stripe @selection-change="onReqSelectionChange">
      <el-table-column v-if="hasPerm('pur:requisition:push')" type="selection" width="44" fixed="left" :selectable="isReqSelectable" />
      <el-table-column v-if="isListColVisible('billNo')" prop="billNo" :label="t('pur.requisition.colBillNo')" width="165" fixed="left" sortable>
        <template #default="{ row }">
          <el-link type="primary" @click="openDetail(row, true)">{{ row.billNo }}</el-link>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('billDate')" prop="billDate" :label="t('pur.requisition.colBillDate')" width="110" align="center" sortable>
        <template #default="{ row }">{{ formatDate(row.billDate || row.bizDate) }}</template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('deptName')" prop="deptName" :label="t('pur.requisition.colDeptName')" min-width="120" show-overflow-tooltip sortable>
        <template #default="{ row }">{{ row.deptName || '-' }}</template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('applicantName')" prop="applicantName" :label="t('pur.requisition.colApplicantName')" min-width="110" show-overflow-tooltip sortable>
        <template #default="{ row }">{{ row.applicantName || '-' }}</template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('totalQty')" prop="totalQty" :label="t('pur.requisition.colTotalQty')" width="105" align="right" sortable :sort-method="sortNumeric('totalQty')">
        <template #default="{ row }">
          <span class="tabular-nums font-medium">{{ formatQty(row.totalQty) }}</span>
        </template>
      </el-table-column>
      <el-table-column
        v-if="canViewPurEstPrice && isListColVisible('estAmountWithTax')"
        prop="estAmountWithTax"
        :label="t('pur.requisition.colEstAmountWithTax')"
        width="130"
        align="right"
        sortable
        :sort-method="sortNumeric('estAmountWithTax')"
      >
        <template #default="{ row }">
          <span class="tabular-nums font-medium">{{ row.estAmountWithTax !== null && row.estAmountWithTax !== undefined ? `¥${formatMoney(row.estAmountWithTax)}` : '-' }}</span>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('requiredDate')" prop="requiredDate" :label="t('pur.requisition.colRequiredDate')" width="110" align="center" sortable>
        <template #default="{ row }">{{ formatDate(row.requiredDate) }}</template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('sourceChannel')" prop="sourceChannel" :label="t('pur.requisition.colSourceChannel')" width="95" align="center" sortable>
        <template #default="{ row }">
          <el-tag :type="metaOf(SOURCE_CHANNEL_OPTIONS, row.sourceChannel || 'manual').tagType" size="small">
            {{ metaOf(SOURCE_CHANNEL_OPTIONS, row.sourceChannel || 'manual').label }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('status')" prop="status" :label="t('pur.common.fields.status')" width="110" align="center" sortable>
        <template #default="{ row }">
          <el-tooltip
            :content="t('pur.requisition.statusTooltip', { total: formatQty(row.totalQty), linked: formatQty(row.linkedQty), remain: formatQty(row.remainQty) })"
            placement="top"
          >
            <el-tag
              :type="unifiedStatusMeta(row.status, row.statusLabel, row.statusTag).tagType"
              size="small"
            >
              {{ unifiedStatusMeta(row.status, row.statusLabel, row.statusTag).label }}
            </el-tag>
          </el-tooltip>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('changed')" prop="changed" :label="t('pur.requisition.colChanged')" width="90" align="center" sortable>
        <template #default="{ row }">
          <el-tooltip
            v-if="row.changed"
            :content="t('pur.requisition.lastChangeTooltip', { billNo: row.lastChangeBillNo || '-' })"
            placement="top"
          >
            <el-tag type="warning" size="small">{{ t('pur.common.messages.changedTag') }}</el-tag>
          </el-tooltip>
          <span v-else class="text-gray-400">-</span>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('approvedAt')" prop="approvedAt" :label="t('pur.common.fields.approvedAt')" width="155" sortable>
        <template #default="{ row }">{{ formatDateTime(row.approvedAt) }}</template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('remark')" prop="remark" :label="t('pur.requisition.colRemark')" min-width="150" show-overflow-tooltip />
      <el-table-column :label="t('pur.common.fields.operation')" width="135" fixed="right" align="center">
        <template #default="{ row }">
          <TableRowActions
            biz-type="pur.requisition"
            :biz-id="row.id"
            :primary="getCompactReqRowActions(row).primary"
            :primary-menu="getCompactReqRowActions(row).primaryMenu"
            :more="getCompactReqRowActions(row).more"
            :more-label="t('pur.common.actions.more')"
            @action="(k) => handleCompactReqRowAction(row, k)"
            @detail="openDetail(row, true)"
          />
        </template>
      </el-table-column>
    </el-table>

    <template #extra>
      <!-- 一键下推采购订单弹窗 -->
      <el-dialog v-model="pushVisible" :title="t('pur.requisition.pushPoDialogTitle')" width="500px" destroy-on-close>
        <el-form :model="pushForm" label-width="95px">
          <el-form-item :label="t('pur.requisition.sourceReqLabel')">
            <el-input :model-value="pushTargetRow?.billNo" disabled />
          </el-form-item>
          <el-form-item :label="t('pur.requisition.requesterInfoLabel')">
            <el-input
              :model-value="`${pushTargetRow?.deptName || t('pur.requisition.unspecifiedDept')} / ${pushTargetRow?.applicantName || t('pur.requisition.unspecifiedApplicant')}`"
              disabled
            />
            <div class="mt-0.5 text-xs text-gray-400">{{ t('pur.requisition.pushPoCarryHint') }}</div>
          </el-form-item>
          <el-form-item :label="t('pur.common.fields.supplier')" required>
            <el-select v-model="pushForm.supplierId" filterable :placeholder="t('pur.priceList.selectSupplierPlaceholder')" style="width: 100%">
              <el-option v-for="s in suppliers" :key="s.id" :label="`${s.supplierCode} ${s.supplierName}`" :value="s.id" />
            </el-select>
          </el-form-item>
          <el-form-item :label="t('pur.requisition.expectedDateLabel')">
            <el-date-picker v-model="pushForm.expectedDate" type="date" value-format="YYYY-MM-DD" style="width: 100%" />
          </el-form-item>
          <el-form-item :label="t('pur.common.fields.remark')">
            <el-input v-model="pushForm.remark" type="textarea" :rows="2" />
          </el-form-item>
        </el-form>
        <template #footer>
          <el-button @click="pushVisible = false">{{ t('pur.common.actions.cancel') }}</el-button>
          <el-button type="primary" :loading="pushing" @click="handlePushOrder">{{ t('pur.requisition.confirmPushPoBtn') }}</el-button>
        </template>
      </el-dialog>

      <SplitMergeWorkbench
        v-model="wbVisible"
        :title="t('pur.workbench.titleReqToPo')"
        :target-label="t('pur.workbench.targetPo')"
        :partner-label="t('pur.workbench.supplierLabel')"
        :require-partner="true"
        :editable-partner="true"
        :require-warehouse="false"
        :partner-options="wbPartnerOptions"
        :source-lines="wbSourceLines"
        :submitting="wbSubmitting"
        @submit="handleReqWorkbenchSubmit"
      />

      <el-dialog v-model="batchResultVisible" :title="t('erpKit.workbench.batchResultTitle')" width="520px">
        <el-table :data="batchResultBills" border size="small">
          <el-table-column prop="billNo" :label="t('erpKit.workbench.colBillNo')" min-width="150" />
          <el-table-column prop="lineCount" :label="t('erpKit.workbench.colLineCount')" width="70" align="center" />
          <el-table-column prop="totalQty" :label="t('erpKit.workbench.colTotalQty')" width="90" align="right" />
          <el-table-column :label="t('erpKit.workbench.colActions')" width="90" align="center">
            <template #default="{ row }">
              <el-button
                link
                type="primary"
                size="small"
                @click="
                  batchResultVisible = false;
                  router.push({ path: '/pur/order/edit', query: { id: row.id } })
                "
              >
                {{ t('erpKit.workbench.goEdit') }}
              </el-button>
            </template>
          </el-table-column>
        </el-table>
        <template #footer>
          <el-button type="primary" @click="batchResultVisible = false">{{ t('erpKit.workbench.close') }}</el-button>
        </template>
      </el-dialog>

      <DocTraceDrawer v-model="traceVisible" bill-type="pur_requisition" :bill-id="traceBillId" />
    </template>
  </ListPageLayout>
</template>
