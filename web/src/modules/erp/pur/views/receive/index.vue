<script setup lang="ts">
import { computed, onActivated, onMounted, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import { ArrowDown, Plus, Refresh, Search } from '@element-plus/icons-vue'
import { hasPerm } from '@/kernel/directives/perm'
import { useTable } from '@/kernel/composables/useTable'
import {
  buildUnifiedStatusOptions,
  DocTraceDrawer,
  ListPageLayout,
  RemoteSelect,
  sortNumeric,
  SplitMergeWorkbench,
  TableRowActions,
  unifiedStatusMeta,
  useColumnConfig,
  useFieldPerm,
  type ColumnDef,
  type TableRowActionItem,
  type WorkbenchSourceLine,
  type WorkbenchTargetPayload,
} from '@/erp-kit'
import { pickDefaultWarehouse } from '@/modules/erp/mdm/api'
import { useBillNoQuery } from '../../../composables/useBillNoQuery'
import {
  auditReceive,
  batchPushReceivesToReceipts,
  deleteReceive,
  formatDate,
  formatMoney,
  formatQty,
  getReceive,
  listPurOrgOptions,
  listReceives,
  pagePurSuppliers,
  PLATFORM_TYPE_OPTIONS,
  platformTypeLabel,
  PURCHASE_MODE_OPTIONS,
  purchaseModeMeta,
  pushReceiveToReceipt,
  todayStr,
  unauditReceive,
  type PurReceive,
  type PurSupplierOption,
  type PurWarehouseOption,
} from '@/modules/erp/pur/api'

const { t } = useI18n()
const router = useRouter()
const { canViewPurPrice } = useFieldPerm()

const warehouses = ref<PurWarehouseOption[]>([])

const RECEIVE_STATUS_OPTIONS = computed(() =>
  buildUnifiedStatusOptions(
    {
      approved: t('pur.receive.statusApproved'),
      in_progress: t('pur.receive.statusInProgress'),
      done: t('pur.receive.statusDone'),
    },
    ['draft', 'approved', 'in_progress', 'done', 'voided'],
  ),
)

const { list: rows, total, loading, page, pageSize, query, load: refresh, search, reset } = useTable<PurReceive>(
  listReceives,
  {
    billNo: '',
    purchaseMode: '',
    platformType: '',
    extOrderNo: '',
    supplierId: '',
    needStock: '',
    status: '',
  },
)

async function ensureWarehouses(): Promise<PurWarehouseOption[]> {
  if (warehouses.value.length > 0) return warehouses.value
  const orgRes = await listPurOrgOptions(['warehouses']).catch(() => ({ warehouses: [] as PurWarehouseOption[] }))
  warehouses.value = orgRes?.warehouses || []
  return warehouses.value
}

function fetchSupplierPage(params: { keyword: string; page: number; pageSize: number }) {
  return pagePurSuppliers(params)
}

useBillNoQuery(query, search)

let firstActivation = true
onMounted(() => {
  refresh()
})

onActivated(() => {
  if (firstActivation) {
    firstActivation = false
    return
  }
  refresh()
})

/** 已审核且仍有剩余待入库数量的收料单允许下推入库单。 */
function canPushToReceipt(doc?: PurReceive | null): boolean {
  return Boolean(doc && doc.docStatus === 'approved' && Number(doc.remainStockQty || 0) > 0)
}

function openCreate() {
  router.push('/pur/receive/edit')
}

function openDetail(row: PurReceive, mode: 'edit' | 'view') {
  router.push({
    path: '/pur/receive/edit',
    query: mode === 'view' ? { id: row.id, mode: 'view' } : { id: row.id },
  })
}

async function handleAudit(row: PurReceive) {
  const nonStockOnly = Number(row.stockQty || 0) <= 0
  const msg = nonStockOnly
    ? t('pur.receive.auditConfirmNonStock', { billNo: row.billNo })
    : t('pur.receive.auditConfirmStock', { billNo: row.billNo })
  await ElMessageBox.confirm(msg, t('pur.receive.actAudit'))
  await auditReceive(row.id)
  ElMessage.success(t('pur.receive.auditSuccess'))
  refresh()
}

async function handleUnaudit(row: PurReceive) {
  await ElMessageBox.confirm(t('pur.receive.unauditConfirm', { billNo: row.billNo }), t('pur.common.messages.unauditConfirmTitle'), {
    type: 'warning',
  })
  await unauditReceive(row.id)
  ElMessage.success(t('pur.common.messages.unauditSuccess'))
  refresh()
}

async function handleDelete(row: PurReceive) {
  await ElMessageBox.confirm(t('pur.receive.deleteConfirm', { billNo: row.billNo }), t('pur.common.messages.deleteConfirmTitle'), { type: 'warning' })
  await deleteReceive(row.id)
  ElMessage.success(t('pur.common.messages.deleteSuccess'))
  refresh()
}

// ==================== 下推采购入库单 ====================

const pushDialogVisible = ref(false)
const pushSourceRow = ref<PurReceive | null>(null)
const pushForm = reactive({
  billDate: todayStr(),
  warehouseId: '',
  remark: '',
})
const pushingReceipt = ref(false)

async function openPushReceipt(row: PurReceive) {
  pushSourceRow.value = row
  const whs = await ensureWarehouses()
  pushForm.billDate = todayStr()
  pushForm.warehouseId = row.warehouseId || pickDefaultWarehouse(whs)?.id || ''
  pushForm.remark = t('pur.receive.pushReceiptRemark', { billNo: row.billNo })
  pushDialogVisible.value = true
}

async function confirmPushReceipt() {
  if (!pushSourceRow.value) return
  pushingReceipt.value = true
  try {
    const grn = await pushReceiveToReceipt(pushSourceRow.value.id, {
      billDate: `${pushForm.billDate}T00:00:00Z`,
      warehouseId: pushForm.warehouseId || undefined,
      remark: pushForm.remark,
    })
    ElMessage.success(t('pur.receive.pushedReceiptSuccess', { billNo: grn.billNo }))
    pushDialogVisible.value = false
    router.push({ path: '/pur/receipt/edit', query: { id: grn.id } })
  } finally {
    pushingReceipt.value = false
  }
}

// ==================== 追溯 ====================

const traceVisible = ref(false)
const traceBillId = ref('')
function openTrace(row: PurReceive) {
  traceBillId.value = row.id
  traceVisible.value = true
}

const allListColumns = computed<ColumnDef[]>(() => [
  { key: 'billNo', label: t('pur.receive.colBillNo'), locked: true },
  { key: 'purchaseMode', label: t('pur.receive.colPurchaseMode') },
  { key: 'billDate', label: t('pur.receive.colBillDate') },
  { key: 'supplierName', label: t('pur.receive.colSupplierOrChannel') },
  { key: 'orderBillNo', label: t('pur.receive.colOrderBillNo') },
  { key: 'stockQty', label: t('pur.receive.colStockSplit') },
  { key: 'receiveDeptName', label: t('pur.receive.colReceiveDeptReceiver') },
  { key: 'totalAmountWithTax', label: t('pur.receive.colTotalAmountWithTax') },
  { key: 'status', label: t('pur.common.fields.status') },
])

const listColumnDefs = computed<ColumnDef[]>(() =>
  allListColumns.value.filter((c) => {
    if (c.key === 'totalAmountWithTax' && !canViewPurPrice.value) return false
    return true
  }),
)

const {
  visibleKeys: listVisibleKeys,
  isVisible: isListColVisible,
  resetColumns: resetListColumns,
} = useColumnConfig('pur.receive.list', allListColumns.value)

type RowActionKey = 'edit' | 'audit' | 'pushReceipt' | 'unaudit' | 'trace' | 'delete'

interface RowActionItem {
  key: RowActionKey
  label: string
  type?: 'primary' | 'success' | 'warning' | 'danger' | 'info'
  danger?: boolean
  divided?: boolean
}

function getRowActionLayout(row: PurReceive): {
  primary: RowActionItem | null
  inlineExtra: RowActionItem | null
  more: RowActionItem[]
} {
  const candidates: RowActionItem[] = []
  const editable = row.status === 'draft' || row.status === 'rejected'
  if (editable && hasPerm('pur:receive:edit')) {
    candidates.push({ key: 'edit', label: t('pur.common.actions.edit'), type: 'primary' })
  }
  if (editable && hasPerm('pur:receive:audit')) {
    candidates.push({ key: 'audit', label: t('pur.receive.actAudit'), type: 'success' })
  }
  if (canPushToReceipt(row) && hasPerm('pur:receive:push')) {
    candidates.push({ key: 'pushReceipt', label: t('pur.receive.actPushReceipt'), type: 'primary' })
  }
  if (row.docStatus === 'approved' && hasPerm('pur:receive:unaudit')) {
    candidates.push({ key: 'unaudit', label: t('pur.common.actions.unaudit'), type: 'warning' })
  }
  candidates.push({ key: 'trace', label: t('pur.receive.actTrace'), type: 'primary' })
  if (editable && hasPerm('pur:receive:remove')) {
    candidates.push({ key: 'delete', label: t('pur.common.actions.delete'), type: 'danger', danger: true, divided: true })
  }

  const primaryOrder: RowActionKey[] = ['edit', 'audit', 'pushReceipt']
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

const selectedReceives = ref<PurReceive[]>([])
const recvTableRef = ref<any>(null)
const wbVisible = ref(false)
const wbSourceLines = ref<WorkbenchSourceLine[]>([])
const wbSubmitting = ref(false)
const batchResultVisible = ref(false)
const batchResultBills = ref<Array<{ id: string; billNo: string; lineCount: number; totalQty: string | number }>>([])

const wbWarehouseOptions = computed(() =>
  warehouses.value.map((w) => ({ id: w.id, label: w.whName })),
)

function isReceiveSelectable(row: PurReceive): boolean {
  return canPushToReceipt(row)
}

function onReceiveSelectionChange(list: PurReceive[]) {
  selectedReceives.value = list
}

function clearReceiveSelection() {
  recvTableRef.value?.clearSelection?.()
  selectedReceives.value = []
}

async function openReceiveWorkbench(sourceReceives: PurReceive[]) {
  if (!sourceReceives.length) return
  const [whs, details] = await Promise.all([
    ensureWarehouses(),
    Promise.all(sourceReceives.map((r) => getReceive(r.id))),
  ])
  const whMap = new Map(whs.map((w) => [w.id, w.whName]))
  const lines: WorkbenchSourceLine[] = []
  for (const d of details) {
    for (const it of d.items || []) {
      const rem = Number(it.qty || 0) - Number(it.linkedQty || 0)
      if (!it.id || !it.needStock || rem <= 1e-9) continue
      const whId = it.warehouseId || d.warehouseId || pickDefaultWarehouse(warehouses.value)?.id || undefined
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
        partnerId: d.supplierId || undefined,
        partnerName: d.supplierName || undefined,
        warehouseId: whId,
        warehouseName: whId ? whMap.get(whId) : undefined,
        remainQty: Number(rem.toFixed(6)),
        price: Number(it.price || 0),
        priceWithTax: Number(it.priceWithTax || 0),
        taxRate: Number(it.taxRate || 0),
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

async function handleReceiveWorkbenchSubmit(targets: WorkbenchTargetPayload[]) {
  wbSubmitting.value = true
  try {
    const res = await batchPushReceivesToReceipts({
      targets: targets.map((t) => ({
        warehouseId: t.warehouseId || undefined,
        remark: t.remark || undefined,
        items: t.items.map((it) => ({
          itemId: it.itemId,
          unitId: it.unitId,
          qty: String(it.qty),
          price: String(it.price),
          priceWithTax: String(it.priceWithTax),
          taxRate: String(it.taxRate),
          warehouseId: it.warehouseId || undefined,
          batchNo: it.batchNo || undefined,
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
    clearReceiveSelection()
    await refresh()
    if (res.bills.length === 1) {
      ElMessage.success(t('erpKit.workbench.draftCreated', { billNo: res.bills[0].billNo }))
      router.push({ path: '/pur/receipt/edit', query: { id: res.bills[0].id } })
    } else if (res.bills.length > 1) {
      batchResultBills.value = res.bills
      batchResultVisible.value = true
    }
  } finally {
    wbSubmitting.value = false
  }
}

function getCompactReceiveRowActions(row: PurReceive): {
  primary: TableRowActionItem | null
  primaryMenu: TableRowActionItem[]
  more: TableRowActionItem[]
} {
  const editable = row.docStatus === 'draft' || row.docStatus === 'rejected'
  if (editable) {
    const more: TableRowActionItem[] = []
    if (hasPerm('pur:receive:audit')) more.push({ key: 'audit', label: t('erpKit.actions.directAudit') })
    if (hasPerm('pur:receive:remove')) more.push({ key: 'delete', label: t('pur.common.actions.delete'), danger: true, divided: more.length > 0 })
    return {
      primary: hasPerm('pur:receive:edit') ? { key: 'edit', label: t('pur.common.actions.edit') } : { key: 'trace', label: t('erpKit.actions.trace') },
      primaryMenu: [],
      more,
    }
  }
  if (canPushToReceipt(row) && hasPerm('pur:receive:push')) {
    return {
      primary: { key: 'pushReceipt', label: t('erpKit.actions.push') },
      primaryMenu: [
        { key: 'pushReceipt', label: t('pur.receive.actPushReceipt') },
        { key: 'workbenchReceipt', label: t('pur.workbench.actWorkbenchReceipt'), divided: true },
      ],
      more: [{ key: 'trace', label: t('erpKit.actions.trace') }],
    }
  }
  return {
    primary: { key: 'trace', label: t('erpKit.actions.trace') },
    primaryMenu: [],
    more: [],
  }
}

function handleCompactReceiveRowAction(row: PurReceive, key: string) {
  if (key === 'workbenchReceipt') {
    void openReceiveWorkbench([row])
    return
  }
  triggerRowAction(row, key as RowActionKey)
}

function triggerRowAction(row: PurReceive, key: RowActionKey) {
  switch (key) {
    case 'edit':
      openDetail(row, 'edit')
      break
    case 'audit':
      void handleAudit(row)
      break
    case 'pushReceipt':
      openPushReceipt(row)
      break
    case 'unaudit':
      void handleUnaudit(row)
      break
    case 'trace':
      openTrace(row)
      break
    case 'delete':
      void handleDelete(row)
      break
  }
}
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
        <el-form-item :label="t('pur.receive.colBillNo')">
          <el-input v-model="query.billNo" :placeholder="t('pur.common.fields.billNo')" clearable style="width: 150px" @keyup.enter="search" />
        </el-form-item>
        <el-form-item :label="t('pur.receive.colPurchaseMode')">
          <el-select v-model="query.purchaseMode" :placeholder="t('pur.receive.allPlaceholder')" clearable style="width: 110px">
            <el-option v-for="o in PURCHASE_MODE_OPTIONS" :key="o.value" :label="o.label" :value="o.value" />
          </el-select>
        </el-form-item>
        <el-form-item :label="t('pur.receive.searchPlatformLabel')">
          <el-select v-model="query.platformType" :placeholder="t('pur.receive.allPlaceholder')" clearable style="width: 115px">
            <el-option v-for="o in PLATFORM_TYPE_OPTIONS" :key="o.value" :label="o.label" :value="o.value" />
          </el-select>
        </el-form-item>
        <el-form-item :label="t('pur.receive.searchExtOrderNoLabel')">
          <el-input v-model="query.extOrderNo" :placeholder="t('pur.receive.searchExtOrderPlaceholder')" clearable style="width: 145px" @keyup.enter="search" />
        </el-form-item>
        <el-form-item :label="t('pur.common.fields.supplier')">
          <div style="width: 165px">
            <RemoteSelect
              v-model="query.supplierId"
              :fetcher="fetchSupplierPage"
              :page-size="10"
              :label-formatter="(s: PurSupplierOption) => `${s.supplierCode} ${s.supplierName}`"
              :placeholder="t('pur.receive.allSuppliersPlaceholder')"
              clearable
            />
          </div>
        </el-form-item>
        <el-form-item :label="t('pur.receive.searchItemTypeLabel')">
          <el-select v-model="query.needStock" :placeholder="t('pur.receive.allPlaceholder')" clearable style="width: 115px">
            <el-option :label="t('pur.receive.filterNeedStockTrue')" value="true" />
            <el-option :label="t('pur.receive.filterNeedStockFalse')" value="false" />
          </el-select>
        </el-form-item>
        <el-form-item :label="t('pur.common.fields.status')">
          <el-select v-model="query.status" :placeholder="t('pur.receive.allPlaceholder')" clearable style="width: 115px">
            <el-option v-for="o in RECEIVE_STATUS_OPTIONS" :key="o.value" :label="o.label" :value="o.value" />
          </el-select>
        </el-form-item>
        <el-form-item>
          <el-button type="primary" :icon="Search" @click="search">{{ t('pur.common.actions.search') }}</el-button>
          <el-button :icon="Refresh" @click="reset">{{ t('pur.common.actions.reset') }}</el-button>
        </el-form-item>
      </el-form>
    </template>

    <template #toolbar>
      <template v-if="selectedReceives.length > 0">
        <span class="mr-2 text-xs font-medium text-slate-600">{{ t('erpKit.actions.selectedCount', { count: selectedReceives.length }) }}</span>
        <el-button v-perm="'pur:receive:push'" type="primary" @click="openReceiveWorkbench(selectedReceives)">
          {{ t('pur.workbench.actWorkbenchReceiptFull') }}
        </el-button>
        <el-button @click="clearReceiveSelection">{{ t('erpKit.actions.clearSelection') }}</el-button>
      </template>
      <template v-else>
        <el-button v-perm="'pur:receive:add'" type="primary" :icon="Plus" @click="openCreate">{{ t('pur.receive.createBtn') }}</el-button>
      </template>
    </template>

    <el-table ref="recvTableRef" :data="rows" v-loading="loading" border stripe height="100%" @selection-change="onReceiveSelectionChange" @row-dblclick="(r: PurReceive) => openDetail(r, 'view')">
      <el-table-column v-if="hasPerm('pur:receive:push')" type="selection" width="44" fixed="left" :selectable="isReceiveSelectable" />
      <el-table-column v-if="isListColVisible('billNo')" prop="billNo" :label="t('pur.receive.colBillNo')" min-width="155" show-overflow-tooltip sortable>
        <template #default="{ row }">
          <el-link type="primary" underline="never" @click="openDetail(row, 'view')">{{ row.billNo }}</el-link>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('purchaseMode')" prop="purchaseMode" :label="t('pur.receive.colPurchaseMode')" width="90" align="center" sortable>
        <template #default="{ row }">
          <el-tag size="small" :type="purchaseModeMeta(row.purchaseMode).tagType" effect="light">
            {{ purchaseModeMeta(row.purchaseMode).label }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('billDate')" prop="billDate" :label="t('pur.receive.colBillDate')" width="110" sortable>
        <template #default="{ row }">{{ formatDate(row.billDate) }}</template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('supplierName')" prop="supplierName" :label="t('pur.receive.colSupplierOrChannel')" min-width="180" show-overflow-tooltip sortable>
        <template #default="{ row }">
          <template v-if="row.supplierName">{{ row.supplierName }}</template>
          <template v-else-if="row.purchaseMode === 'sporadic'">
            <span class="text-amber-700">
              {{ [platformTypeLabel(row.platformType), row.shopName].filter(Boolean).join(' · ') || t('pur.receive.sporadicFallback') }}
            </span>
          </template>
          <template v-else>-</template>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('orderBillNo')" prop="orderBillNo" :label="t('pur.receive.colOrderBillNo')" min-width="135" show-overflow-tooltip sortable>
        <template #default="{ row }">{{ row.orderBillNo || '-' }}</template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('stockQty')" prop="stockQty" :label="t('pur.receive.colStockSplit')" min-width="150" align="right" sortable :sort-method="sortNumeric('stockQty')">
        <template #default="{ row }">
          <div class="text-xs leading-5">
            <span class="text-blue-600">{{ t('pur.receive.stockPrefix') }} {{ formatQty(row.stockQty) }}</span>
            <span class="mx-1 text-gray-300">/</span>
            <span class="text-gray-600">{{ t('pur.receive.nonStockPrefix') }} {{ formatQty(row.nonStockQty) }}</span>
          </div>
          <div v-if="Number(row.remainStockQty || 0) > 0 && row.docStatus === 'approved'" class="text-[11px] text-amber-600">
            {{ t('pur.receive.pendingStockPrefix') }} {{ formatQty(row.remainStockQty) }}
          </div>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('receiveDeptName')" prop="receiveDeptName" :label="t('pur.receive.colReceiveDeptReceiver')" min-width="130" show-overflow-tooltip sortable>
        <template #default="{ row }">
          {{ [row.receiveDeptName, row.receiverName].filter(Boolean).join(' / ') || '-' }}
        </template>
      </el-table-column>
      <el-table-column v-if="canViewPurPrice && isListColVisible('totalAmountWithTax')" prop="totalAmountWithTax" :label="t('pur.receive.colTotalAmountWithTax')" width="120" align="right" sortable :sort-method="sortNumeric('totalAmountWithTax')">
        <template #default="{ row }">{{ formatMoney(row.totalAmountWithTax) }}</template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('status')" prop="status" :label="t('pur.common.fields.status')" width="105" align="center" sortable>
        <template #default="{ row }">
          <el-tag size="small" :type="unifiedStatusMeta(row.status, row.statusLabel, row.statusTag).tagType" effect="light">
            {{ unifiedStatusMeta(row.status, row.statusLabel, row.statusTag).label }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column :label="t('pur.common.fields.operation')" width="135" fixed="right" align="center">
        <template #default="{ row }">
          <TableRowActions
            biz-type="pur.receive"
            :biz-id="row.id"
            :primary="getCompactReceiveRowActions(row).primary"
            :primary-menu="getCompactReceiveRowActions(row).primaryMenu"
            :more="getCompactReceiveRowActions(row).more"
            :more-label="t('pur.common.actions.more')"
            @action="(k) => handleCompactReceiveRowAction(row, k)"
            @detail="openDetail(row, 'view')"
          />
        </template>
      </el-table-column>
    </el-table>

    <template #extra>
      <!-- 下推采购入库弹窗 -->
      <el-dialog v-model="pushDialogVisible" :title="t('pur.receive.pushDialogTitle')" width="460px" destroy-on-close>
        <el-form :model="pushForm" label-width="92px" size="small">
          <el-form-item :label="t('pur.receive.sourceReceiveLabel')">
            <span class="font-mono text-sm">{{ pushSourceRow?.billNo }}</span>
            <span class="ml-2 text-xs text-amber-600">{{ t('pur.receive.pendingStockPrefix') }} {{ formatQty(pushSourceRow?.remainStockQty) }}</span>
          </el-form-item>
          <el-form-item :label="t('pur.receive.warehouseLabel')" required>
            <el-select v-model="pushForm.warehouseId" filterable :placeholder="t('pur.receive.selectWarehousePlaceholder')" style="width: 100%">
              <el-option v-for="w in warehouses" :key="w.id" :label="`${w.whCode} ${w.whName}`" :value="w.id" />
            </el-select>
          </el-form-item>
          <el-form-item :label="t('pur.receive.receiptDateLabel')">
            <el-date-picker v-model="pushForm.billDate" type="date" value-format="YYYY-MM-DD" style="width: 100%" />
          </el-form-item>
          <el-form-item :label="t('pur.common.fields.remark')">
            <el-input v-model="pushForm.remark" :placeholder="t('pur.receive.remarkPlaceholder')" />
          </el-form-item>
        </el-form>
        <template #footer>
          <el-button @click="pushDialogVisible = false">{{ t('pur.common.actions.cancel') }}</el-button>
          <el-button type="primary" :loading="pushingReceipt" @click="confirmPushReceipt">{{ t('pur.receive.generateDraftBtn') }}</el-button>
        </template>
      </el-dialog>

      <SplitMergeWorkbench
        v-model="wbVisible"
        :title="t('pur.workbench.titleReceiveToReceipt')"
        :target-label="t('pur.workbench.targetReceipt')"
        :partner-label="t('pur.workbench.supplierLabel')"
        :require-partner="true"
        :editable-partner="false"
        :require-warehouse="true"
        :warehouse-options="wbWarehouseOptions"
        :source-lines="wbSourceLines"
        :submitting="wbSubmitting"
        @submit="handleReceiveWorkbenchSubmit"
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
                  router.push({ path: '/pur/receipt/edit', query: { id: row.id } })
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

      <DocTraceDrawer v-model="traceVisible" bill-type="pur_receive" :bill-id="traceBillId" />
    </template>
  </ListPageLayout>
</template>
