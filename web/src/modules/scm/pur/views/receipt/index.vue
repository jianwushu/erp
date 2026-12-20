<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import { ArrowDown, Plus, Refresh, Search } from '@element-plus/icons-vue'
import { hasPerm } from '@/kernel/directives/perm'
import { useTable } from '@/kernel/composables/useTable'
import {
  calcDocPricing,
  DocColumnSelector,
  DocFormDrawer,
  DocTraceDrawer,
  ERP_FIELD_PERMS,
  ListPageLayout,
  syncPricesOnTaxModeChange,
  TaxModeSwitch,
  useColumnConfig,
  useFieldPerm,
  useRowActionColWidth,
  type ColumnDef,
  type DocBadgeItem,
  type DocSourceRef,
  type DocTotalItem,
  buildUnifiedStatusOptions,
  unifiedStatusMeta,
} from '@/erp-kit'
import {
  pickDefaultWarehouse,
} from '@/modules/mdm/api'
import BatchSerialInput from '../../../components/BatchSerialInput.vue'
import { useBillNoQuery } from '../../../components/useBillNoQuery'
import {
  formatLocationLabel,
  normalizeLocationId,
  toPayloadLocationId,
  useWarehouseLocations,
} from '../../../components/useWarehouseLocations'
import {
  auditReceipt,
  createReceipt,
  deleteReceipt,
  DOC_STATUS_OPTIONS,
  formatDate,
  formatMoney,
  formatPrice,
  formatQty,
  getReceipt,
  listPurOrgOptions,
  listReceipts,
  metaOf,
  pushReceiptToReturn,
  todayStr,
  unauditReceipt,
  updateReceipt,
  type PurItemOption,
  type PurReceipt,
  type PurSupplierOption,
  type PurWarehouseOption,
} from '../../api'

const { canViewPurPrice, canViewInvCost } = useFieldPerm()

const suppliers = ref<PurSupplierOption[]>([])
const warehouses = ref<PurWarehouseOption[]>([])
const items = ref<PurItemOption[]>([])
const {
  loadLocations,
  isLocationEnabled,
  getWarehouseLocations,
  formatLocation,
} = useWarehouseLocations(warehouses)

const anyLineLocEnabled = computed(() => form.items.some((r) => isLocationEnabled(r.warehouseId)))

function warehouseNameOf(whId?: string): string {
  if (!whId) return '-'
  return warehouses.value.find((w) => w.id === whId)?.whName || '-'
}

function formatDocWarehouses(row: { warehouseName?: string; warehouseNames?: string[] }): { text: string; tip: string } {
  const names = (row.warehouseNames || []).filter(Boolean)
  if (names.length > 1) {
    return { text: `${names[0]} 等 ${names.length} 仓`, tip: names.join('、') }
  }
  const single = names[0] || row.warehouseName || '-'
  return { text: single, tip: single }
}

function handleFormWhChange() {
  if (!form.warehouseId) return
  for (const row of form.items) {
    if (!row.warehouseId) {
      row.warehouseId = form.warehouseId
    }
  }
}

function applyDefaultWhToAllLines() {
  if (!form.warehouseId) return
  for (const row of form.items) {
    if (row.warehouseId !== form.warehouseId) {
      row.warehouseId = form.warehouseId
      handleLineWhChange(row)
    }
  }
  ElMessage.success('已将默认收货仓应用到全部明细行')
}

function handleLineWhChange(row: ReceiptFormLine) {
  const validIds = new Set(getWarehouseLocations(row.warehouseId).map((l) => l.id))
  if (row.locationId && !validIds.has(row.locationId)) {
    row.locationId = ''
  }
}

const itemMap = computed(() => {
  const m = new Map<string, PurItemOption>()
  for (const it of items.value) m.set(it.id, it)
  return m
})

function itemTrackMode(itemId: string): string {
  return itemMap.value.get(itemId)?.trackMode || ''
}

function toSerialList(raw: unknown): string[] {
  if (Array.isArray(raw)) return raw.map((x) => String(x).trim()).filter(Boolean)
  if (typeof raw === 'string') return raw.split(/[,，;；\n]/).map((s) => s.trim()).filter(Boolean)
  return []
}

const RECEIPT_STATUS_OPTIONS = buildUnifiedStatusOptions(
  { done: '已审核' },
  ['draft', 'pending', 'rejected', 'done', 'voided'],
)

const { list: rows, total, loading, page, pageSize, query, load: refresh, search, reset } = useTable<PurReceipt>(
  listReceipts,
  {
    billNo: '',
    supplierId: '',
    warehouseId: '',
    status: '',
  },
)

async function loadRefs() {
  const [orgRes] = await Promise.all([
    listPurOrgOptions().catch(() => ({ suppliers: [], warehouses: [], items: [] })),
    loadLocations(),
  ])
  suppliers.value = orgRes?.suppliers || []
  warehouses.value = orgRes?.warehouses || []
  items.value = orgRes?.items || []
}

useBillNoQuery(query, search)

onMounted(() => {
  loadRefs()
  refresh()
})

/** 已审核且仍有可退数量的入库单允许下推退料。 */
function canPushReceipt(doc?: PurReceipt | null): boolean {
  return Boolean(doc && doc.docStatus === 'approved' && Number(doc.remainQty || 0) > 0)
}

// ==================== 明细列筛选配置 ====================

const {
  columns: lineColumns,
  presets: linePresets,
  visibleKeys: lineVisibleKeys,
  activePresetKey: lineActivePreset,
  isVisible: isColVisible,
  applyPreset: applyLinePreset,
  resetColumns: resetLineColumns,
} = useColumnConfig(
  'pur_receipt_lines',
  [
    { key: 'item', label: '物料编码/名称', group: '核心字段', locked: true },
    { key: 'qty', label: '实收数量', group: '核心字段', locked: true },
    { key: 'batchNo', label: '批次号', group: '仓储与追溯', defaultVisible: true },
    { key: 'expiryDate', label: '有效期至', group: '仓储与追溯', defaultVisible: true },
    { key: 'serialNos', label: '序列号', group: '仓储与追溯', defaultVisible: true },
    { key: 'price', label: '未税单价', group: '价税成本', defaultVisible: true, perm: ERP_FIELD_PERMS.PUR_PRICE },
    { key: 'priceWithTax', label: '含税单价', group: '价税成本', defaultVisible: true, perm: ERP_FIELD_PERMS.PUR_PRICE },
    { key: 'taxRate', label: '税率(%)', group: '价税成本', defaultVisible: true, perm: ERP_FIELD_PERMS.PUR_PRICE },
    { key: 'amount', label: '未税金额', group: '价税成本', defaultVisible: true, perm: ERP_FIELD_PERMS.PUR_PRICE },
    { key: 'taxAmount', label: '税额', group: '价税成本', defaultVisible: false, perm: ERP_FIELD_PERMS.PUR_PRICE },
    { key: 'amountWithTax', label: '含税金额', group: '价税成本', defaultVisible: true, perm: ERP_FIELD_PERMS.PUR_PRICE },
    { key: 'invUnitCost', label: '入库成本单价(未税)', group: '价税成本', defaultVisible: true, perm: ERP_FIELD_PERMS.INV_COST },
    { key: 'remark', label: '行备注', group: '其他信息', defaultVisible: false },
  ],
  [
    { key: 'all', label: '全部', keys: '*' },
    { key: 'warehouse', label: '仓储批次', keys: ['item', 'qty', 'batchNo', 'expiryDate', 'serialNos', 'remark'] },
    {
      key: 'finance',
      label: '价税成本',
      keys: ['item', 'qty', 'price', 'priceWithTax', 'taxRate', 'amount', 'taxAmount', 'amountWithTax', 'invUnitCost'],
    },
  ],
)

// ==================== 6 段式抽屉状态 ====================

interface ReceiptFormLine {
  poId?: string | null
  poItemId?: string | null
  itemId: string
  unitId: string
  warehouseId: string
  locationId: string
  qty: string
  batchNo: string
  prodDate: string
  expiryDate: string
  serialNos: string[]
  serialPoolId: string | null
  serialCount: number
  serialPreview: string[]
  price: string
  taxRate: string
  priceWithTax: string
  remark: string
}

const router = useRouter()
const drawerVisible = ref(false)
const drawerLoading = ref(false)
const drawerMode = ref<'create' | 'edit' | 'view'>('create')
const saving = ref(false)
const editingId = ref('')
const currentDoc = ref<PurReceipt | null>(null)

const form = reactive({
  billDate: todayStr(),
  supplierId: '',
  warehouseId: '',
  orderId: '',
  currencyCode: 'CNY',
  exchangeRate: '1',
  taxIncluded: true,
  remark: '',
  items: [] as ReceiptFormLine[],
})


const docBadges = computed<DocBadgeItem[]>(() => {
  const arr: DocBadgeItem[] = []
  if (currentDoc.value?.onTimeDelivery === true) {
    arr.push({ label: '准时交货', type: 'success' })
  } else if (currentDoc.value?.onTimeDelivery === false) {
    arr.push({ label: '逾期交货', type: 'danger' })
  }
  return arr
})

// 退料不是入库单的必经流程：execStatus=none 只表示尚未发生退料，不展示标签，避免"未执行"被误解为待办
const RECEIPT_RETURN_STATUS_META: Record<string, { label: string; tagType: 'warning' | 'success' }> = {
  partial: { label: '部分退料', tagType: 'warning' },
  done: { label: '已退料', tagType: 'success' },
}

function receiptReturnMeta(status?: string) {
  return RECEIPT_RETURN_STATUS_META[status || ''] || null
}

const execStatusMeta = computed(() => {
  if (!currentDoc.value) return { label: '', tagType: 'info' as const }
  const m = receiptReturnMeta(currentDoc.value.execStatus)
  return m
    ? { label: `退料：${m.label}`, tagType: m.tagType as 'warning' | 'success' | 'info' }
    : { label: '', tagType: 'info' as const }
})

function emptyLine(): ReceiptFormLine {
  return {
    itemId: '',
    unitId: '',
    warehouseId: form.warehouseId || '',
    locationId: '',
    qty: '1',
    batchNo: '',
    prodDate: '',
    expiryDate: '',
    serialNos: [],
    serialPoolId: null,
    serialCount: 0,
    serialPreview: [],
    price: '0',
    taxRate: '13',
    priceWithTax: '0',
    remark: '',
  }
}

function openCreate() {
  drawerMode.value = 'create'
  editingId.value = ''
  currentDoc.value = null
  Object.assign(form, {
    billDate: todayStr(),
    supplierId: '',
    warehouseId: pickDefaultWarehouse(warehouses.value)?.id || '',
    orderId: '',
    currencyCode: 'CNY',
    exchangeRate: '1',
    taxIncluded: true,
    remark: '',
    items: [emptyLine()],
  })
  drawerVisible.value = true
}

async function openDetail(row: PurReceipt, mode: 'edit' | 'view') {
  drawerMode.value = mode
  editingId.value = row.id
  drawerVisible.value = true
  drawerLoading.value = true
  try {
    const detail = await getReceipt(row.id)
    currentDoc.value = detail
    Object.assign(form, {
      billDate: formatDate(detail.billDate),
      supplierId: detail.supplierId,
      warehouseId: detail.warehouseId,
      orderId: detail.orderId || '',
      currencyCode: detail.currencyCode || 'CNY',
      exchangeRate: String(detail.exchangeRate || '1'),
      taxIncluded: detail.taxIncluded,
      remark: detail.remark || '',
      items: (detail.items || []).map((it) => ({
        poId: it.poId,
        poItemId: it.poItemId,
        itemId: it.itemId,
        unitId: it.unitId || '',
        warehouseId: it.warehouseId || detail.warehouseId || '',
        locationId: normalizeLocationId(it.locationId),
        qty: String(it.qty || '1'),
        batchNo: it.batchNo || '',
        prodDate: it.prodDate ? formatDate(it.prodDate) : '',
        expiryDate: it.expiryDate ? formatDate(it.expiryDate) : '',
        serialNos: toSerialList(it.serialNos),
        serialPoolId: it.serialPoolId || null,
        serialCount: Number(it.serialCount ?? toSerialList(it.serialNos).length),
        serialPreview: it.serialPreview || toSerialList(it.serialNos).slice(0, 3),
        price: String(it.price ?? '0'),
        taxRate: String(it.taxRate ?? '13'),
        priceWithTax: String(it.priceWithTax ?? '0'),
        remark: it.remark || '',
      })),
    })
    if (!form.items.length) form.items.push(emptyLine())
  } finally {
    drawerLoading.value = false
  }
}

async function reloadCurrentIfOpen(id: string) {
  if (drawerVisible.value && currentDoc.value?.id === id) {
    await openDetail(currentDoc.value, 'view')
  }
}

function onItemChange(line: ReceiptFormLine) {
  const info = itemMap.value.get(line.itemId)
  if (!info) return
  line.unitId = info.baseUnitId || ''
  // 策略 A：物料默认仓优先于表头默认仓
  const nextWh = info.defaultWhId || form.warehouseId || line.warehouseId || ''
  if (nextWh && nextWh !== line.warehouseId) {
    line.warehouseId = nextWh
    handleLineWhChange(line)
  }
}

const localPricing = computed(() => {
  try {
    return calcDocPricing({
      taxIncluded: form.taxIncluded,
      exchangeRate: form.exchangeRate || '1',
      lines: form.items.map((l) => ({
        qty: l.qty || '0',
        price: l.price || '0',
        priceWithTax: l.priceWithTax || '0',
        taxRate: l.taxRate || '0',
        discountRate: '0',
      })),
    })
  } catch {
    return null
  }
})

const totalQty = computed(() => form.items.reduce((acc, l) => acc + (Number(l.qty) || 0), 0))

const sourceRef = computed<DocSourceRef | null>(() => {
  const poNo = currentDoc.value?.orderBillNo
  if (!poNo) return null
  return {
    label: '采购订单',
    billNo: poNo,
    onClick: () => {
      drawerVisible.value = false
      router.push({ path: '/pur/order', query: { billNo: poNo } })
    },
  }
})

const totalBarItems = computed<DocTotalItem[]>(() => {
  const arr: DocTotalItem[] = [
    { label: '明细行数', value: form.items.length },
    { label: '实收总量', value: formatQty(totalQty.value) },
  ]
  if (canViewPurPrice.value && localPricing.value) {
    arr.push(
      { label: '未税金额', value: `¥${formatMoney(localPricing.value.amount)}` },
      { label: '税额', value: `¥${formatMoney(localPricing.value.taxAmount)}`, muted: true },
      { label: '价税合计', value: `¥${formatMoney(localPricing.value.amountWithTax)}`, highlight: true },
    )
  }
  return arr
})

async function handleSave() {
  if (!form.supplierId) {
    ElMessage.warning('请选择供应商')
    return
  }
  const validLines = form.items.filter((l) => l.itemId && Number(l.qty) > 0)
  if (!validLines.length) {
    ElMessage.warning('请至少录入一条有效入库明细')
    return
  }
  for (let i = 0; i < validLines.length; i += 1) {
    const line = validLines[i]
    if (!line.warehouseId) {
      ElMessage.warning(`第 ${i + 1} 行：请选择收货仓库`)
      return
    }
    if (isLocationEnabled(line.warehouseId) && !normalizeLocationId(line.locationId)) {
      ElMessage.warning(`第 ${i + 1} 行：所选仓库已启用库位管理，请选择入库库位`)
      return
    }
    const mode = itemTrackMode(line.itemId)
    const qty = Number(line.qty)
    const serialCnt = line.serialPoolId ? line.serialCount : line.serialNos.length
    if (mode === 'batch' && !String(line.batchNo || '').trim()) {
      ElMessage.warning(`第 ${i + 1} 行物料为批次管理，请填写批次号`)
      return
    }
    if (mode === 'serial') {
      if (!serialCnt) {
        ElMessage.warning(`第 ${i + 1} 行物料为序列号管理，请录入序列号`)
        return
      }
      if (serialCnt !== qty) {
        ElMessage.warning(`第 ${i + 1} 行序列号数量（${serialCnt}）与数量（${qty}）不一致`)
        return
      }
    } else if (serialCnt && serialCnt !== qty) {
      ElMessage.warning(`第 ${i + 1} 行序列号数量（${serialCnt}）与数量（${qty}）不一致`)
      return
    }
  }
  saving.value = true
  try {
    const payload = {
      billDate: `${form.billDate}T00:00:00Z`,
      supplierId: form.supplierId,
      warehouseId: form.warehouseId || validLines[0].warehouseId,
      orderId: form.orderId || null,
      currencyCode: form.currencyCode,
      exchangeRate: form.exchangeRate || '1',
      taxIncluded: form.taxIncluded,
      remark: form.remark,
      items: validLines.map((l) => ({
        poId: l.poId || null,
        poItemId: l.poItemId || null,
        itemId: l.itemId,
        unitId: l.unitId || undefined,
        warehouseId: l.warehouseId,
        locationId: toPayloadLocationId(l.locationId),
        qty: l.qty,
        batchNo: l.batchNo,
        prodDate: l.prodDate ? `${l.prodDate}T00:00:00Z` : null,
        expiryDate: l.expiryDate ? `${l.expiryDate}T00:00:00Z` : null,
        serialPoolId: l.serialPoolId || null,
        serialNos: !l.serialPoolId && l.serialNos.length ? l.serialNos : undefined,
        price: l.price || '0',
        taxRate: l.taxRate || '0',
        priceWithTax: l.priceWithTax || '0',
        remark: l.remark,
      })),
    }
    if (drawerMode.value === 'create') {
      await createReceipt(payload)
      ElMessage.success('采购入库单创建成功')
    } else {
      await updateReceipt(editingId.value, payload)
      ElMessage.success('采购入库单已更新')
    }
    drawerVisible.value = false
    refresh()
  } finally {
    saving.value = false
  }
}

async function handleAudit(row: PurReceipt) {
  await ElMessageBox.confirm(`确认审核采购入库单「${row.billNo}」？审核将立即过账增加库存并反写采购订单。`, '审核过账确认')
  await auditReceipt(row.id)
  ElMessage.success('审核过账成功')
  refresh()
  await reloadCurrentIfOpen(row.id)
}

async function handleUnaudit(row: PurReceipt) {
  await ElMessageBox.confirm(`确认反审核采购入库单「${row.billNo}」？将自动红字冲销库存流水。`, '反审核确认', { type: 'warning' })
  await unauditReceipt(row.id)
  ElMessage.success('已反审核冲销')
  refresh()
  await reloadCurrentIfOpen(row.id)
}

async function handleDelete(row: PurReceipt) {
  await ElMessageBox.confirm(`确认删除采购入库单草稿「${row.billNo}」？`, '删除确认', { type: 'warning' })
  await deleteReceipt(row.id)
  ElMessage.success('已删除')
  if (drawerVisible.value && currentDoc.value?.id === row.id) {
    drawerVisible.value = false
  }
  refresh()
}

// ==================== 下推采购退料单 ====================

const retDialogVisible = ref(false)
const retSourceRow = ref<PurReceipt | null>(null)
const retForm = reactive({
  billDate: todayStr(),
  returnReason: '',
  isQualityIssue: false,
})
const pushingRet = ref(false)

function openPushReturn(row: PurReceipt) {
  retSourceRow.value = row
  retForm.billDate = todayStr()
  retForm.returnReason = ''
  retForm.isQualityIssue = false
  retDialogVisible.value = true
}

async function confirmPushReturn() {
  if (!retSourceRow.value) return
  pushingRet.value = true
  try {
    const prt = await pushReceiptToReturn(retSourceRow.value.id, {
      billDate: `${retForm.billDate}T00:00:00Z`,
      returnReason: retForm.returnReason,
      isQualityIssue: retForm.isQualityIssue,
    })
    ElMessage.success(`已生成采购退料单草稿：${prt.billNo}`)
    retDialogVisible.value = false
    refresh()
    await reloadCurrentIfOpen(retSourceRow.value.id)
  } finally {
    pushingRet.value = false
  }
}

const traceVisible = ref(false)
const traceBillId = ref('')
function openTrace(row: PurReceipt) {
  traceBillId.value = row.id
  traceVisible.value = true
}

const allListColumns: ColumnDef[] = [
  { key: 'billNo', label: '入库单号', locked: true },
  { key: 'billDate', label: '入库日期' },
  { key: 'supplierName', label: '供应商' },
  { key: 'warehouseName', label: '收货仓库' },
  { key: 'totalQty', label: '实收总量' },
  { key: 'baseAmountWithTax', label: '含税总额(本位币)' },
  { key: 'onTimeDelivery', label: '准时交货' },
  { key: 'docStatus', label: '状态' },
  { key: 'execStatus', label: '退料状态' },
]

const listColumnDefs = computed<ColumnDef[]>(() =>
  allListColumns.filter((c) => {
    if (c.key === 'baseAmountWithTax' && !canViewPurPrice.value) return false
    return true
  }),
)

const {
  visibleKeys: listVisibleKeys,
  isVisible: isListColVisible,
  resetColumns: resetListColumns,
} = useColumnConfig('pur.receipt.list', allListColumns)

type RowActionKey = 'edit' | 'audit' | 'pushReturn' | 'unaudit' | 'trace' | 'delete'

interface RowActionItem {
  key: RowActionKey
  label: string
  type?: 'primary' | 'success' | 'warning' | 'danger' | 'info'
  danger?: boolean
  divided?: boolean
}

function getRowActionLayout(row: PurReceipt): {
  primary: RowActionItem | null
  inlineExtra: RowActionItem | null
  more: RowActionItem[]
} {
  const candidates: RowActionItem[] = []
  if (row.docStatus === 'draft' && hasPerm('pur:receipt:edit')) {
    candidates.push({ key: 'edit', label: '编辑', type: 'primary' })
  }
  if (row.docStatus === 'draft' && hasPerm('pur:receipt:audit')) {
    candidates.push({ key: 'audit', label: '审核过账', type: 'success' })
  }
  if (canPushReceipt(row) && hasPerm('pur:receipt:push')) {
    candidates.push({ key: 'pushReturn', label: '下推退料', type: 'primary' })
  }
  if (row.docStatus === 'approved' && row.execStatus === 'none' && hasPerm('pur:receipt:unaudit')) {
    candidates.push({ key: 'unaudit', label: '反审核', type: 'warning' })
  }
  candidates.push({ key: 'trace', label: '追溯', type: 'primary' })
  if (row.docStatus === 'draft' && hasPerm('pur:receipt:remove')) {
    candidates.push({ key: 'delete', label: '删除', type: 'danger', danger: true, divided: true })
  }

  const primaryOrder: RowActionKey[] = ['edit', 'audit', 'pushReturn']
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

function rowActionsOf(row: PurReceipt) {
  return rowActionMap.value.get(row.id) ?? getRowActionLayout(row)
}

const actionColWidth = useRowActionColWidth(rows, rowActionsOf)

function triggerRowAction(row: PurReceipt, key: RowActionKey) {
  switch (key) {
    case 'edit':
      void openDetail(row, 'edit')
      break
    case 'audit':
      void handleAudit(row)
      break
    case 'pushReturn':
      openPushReturn(row)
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

function handleMoreCommand(row: PurReceipt, cmd: string | number | Record<string, unknown>) {
  triggerRowAction(row, cmd as RowActionKey)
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
        <el-form-item label="入库单号">
          <el-input v-model="query.billNo" placeholder="GRN..." clearable style="width: 170px" @keyup.enter="search" />
        </el-form-item>
        <el-form-item label="供应商">
          <el-select v-model="query.supplierId" placeholder="全部" clearable filterable style="width: 180px">
            <el-option v-for="s in suppliers" :key="s.id" :label="`${s.supplierCode} ${s.supplierName}`" :value="s.id" />
          </el-select>
        </el-form-item>
        <el-form-item label="仓库">
          <el-select v-model="query.warehouseId" placeholder="全部" clearable filterable style="width: 150px">
            <el-option v-for="w in warehouses" :key="w.id" :label="w.whName" :value="w.id" />
          </el-select>
        </el-form-item>
        <el-form-item label="状态">
          <el-select v-model="query.status" placeholder="全部" clearable style="width: 120px">
            <el-option v-for="o in RECEIPT_STATUS_OPTIONS" :key="o.value" :label="o.label" :value="o.value" />
          </el-select>
        </el-form-item>
        <el-form-item>
          <el-button type="primary" :icon="Search" @click="search">查询</el-button>
          <el-button :icon="Refresh" @click="reset">重置</el-button>
        </el-form-item>
      </el-form>
    </template>

    <template #toolbar>
      <el-button v-perm="'pur:receipt:add'" type="primary" :icon="Plus" @click="openCreate">新建采购入库</el-button>
    </template>

    <el-table v-loading="loading" :data="rows" height="100%" border stripe>
      <el-table-column v-if="isListColVisible('billNo')" prop="billNo" label="入库单号" width="170" fixed="left">
        <template #default="{ row }">
          <el-link type="primary" @click="openDetail(row, 'view')">{{ row.billNo }}</el-link>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('billDate')" label="入库日期" width="110">
        <template #default="{ row }">{{ formatDate(row.billDate) }}</template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('supplierName')" prop="supplierName" label="供应商" min-width="160" show-overflow-tooltip />
      <el-table-column v-if="isListColVisible('warehouseName')" label="收货仓库" min-width="140">
        <template #default="{ row }">
          <el-tooltip
            v-if="(row.warehouseNames?.length || 0) > 1"
            :content="formatDocWarehouses(row).tip"
            placement="top"
          >
            <span class="cursor-help">{{ formatDocWarehouses(row).text }}</span>
          </el-tooltip>
          <span v-else>{{ formatDocWarehouses(row).text }}</span>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('totalQty')" label="实收总量" width="100" align="right">
        <template #default="{ row }">{{ formatQty(row.totalQty) }}</template>
      </el-table-column>
      <el-table-column v-if="canViewPurPrice && isListColVisible('baseAmountWithTax')" label="含税总额(本位币)" min-width="140" align="right">
        <template #default="{ row }">¥{{ formatMoney(row.baseAmountWithTax) }}</template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('onTimeDelivery')" label="准时交货" width="95" align="center">
        <template #default="{ row }">
          <el-tag v-if="row.onTimeDelivery === true" type="success" size="small">准时</el-tag>
          <el-tag v-else-if="row.onTimeDelivery === false" type="danger" size="small">逾期</el-tag>
          <span v-else class="text-gray-400">-</span>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('docStatus')" label="状态" width="95" align="center">
        <template #default="{ row }">
          <el-tag :type="unifiedStatusMeta(row.status, row.statusLabel, row.statusTag).tagType" size="small">
            {{ unifiedStatusMeta(row.status, row.statusLabel, row.statusTag).label }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('execStatus')" label="退料状态" width="95" align="center">
        <template #default="{ row }">
          <el-tag v-if="receiptReturnMeta(row.execStatus)" :type="receiptReturnMeta(row.execStatus)!.tagType" size="small">
            {{ receiptReturnMeta(row.execStatus)!.label }}
          </el-tag>
          <span v-else class="text-gray-400">-</span>
        </template>
      </el-table-column>
      <el-table-column label="操作" :width="actionColWidth" fixed="right">
        <template #default="{ row }">
          <div class="erp-row-actions">
            <el-button link type="primary" @click="openDetail(row, 'view')">详情</el-button>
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
                更多<el-icon class="el-icon--right"><ArrowDown /></el-icon>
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
    <!-- 6 段式采购入库单表单抽屉 -->
    <DocFormDrawer
      v-model="drawerVisible"
      title="采购入库单"
      :mode="drawerMode"
      :loading="drawerLoading"
      bill-type="pur_receipt"
      :bill-id="currentDoc?.id || ''"
      :bill-no="currentDoc?.billNo || ''"
      :doc-status="currentDoc?.docStatus || ''"
      :exec-label="currentDoc ? execStatusMeta.label : ''"
      :exec-tag-type="execStatusMeta.tagType"
      :badges="docBadges"
      detail-tab-label="入库明细"
      :totals="totalBarItems"
      :totals-note-perm="[ERP_FIELD_PERMS.PUR_PRICE, ERP_FIELD_PERMS.INV_COST]"
      :audit-doc="currentDoc"
      :source-ref="sourceRef"
      size="90%"
    >
      <template #toolbar>
        <template v-if="drawerMode !== 'view'">
          <el-button size="small" type="primary" :loading="saving" @click="handleSave">保存</el-button>
        </template>
        <template v-else-if="currentDoc">
          <el-button
            v-if="currentDoc.docStatus === 'draft'"
            v-perm="'pur:receipt:edit'"
            size="small"
            type="primary"
            plain
            @click="drawerMode = 'edit'"
          >
            编辑
          </el-button>
          <el-button
            v-if="currentDoc.docStatus === 'draft'"
            v-perm="'pur:receipt:audit'"
            size="small"
            type="success"
            @click="handleAudit(currentDoc)"
          >
            审核过账
          </el-button>
          <el-button
            v-if="canPushReceipt(currentDoc)"
            v-perm="'pur:receipt:push'"
            size="small"
            type="primary"
            @click="openPushReturn(currentDoc)"
          >
            下推退料
          </el-button>
          <el-button
            v-if="currentDoc.docStatus === 'approved' && currentDoc.execStatus === 'none'"
            v-perm="'pur:receipt:unaudit'"
            size="small"
            type="warning"
            plain
            @click="handleUnaudit(currentDoc)"
          >
            反审核
          </el-button>
          <el-button
            v-if="currentDoc.docStatus === 'draft'"
            v-perm="'pur:receipt:remove'"
            size="small"
            type="danger"
            plain
            @click="handleDelete(currentDoc)"
          >
            删除
          </el-button>
        </template>
      </template>

      <template #header>
        <el-form :model="form" label-width="84px" size="small" :disabled="drawerMode === 'view'">
          <div class="grid grid-cols-1 gap-x-4 md:grid-cols-4">
            <el-form-item label="供应商" required>
              <el-select v-model="form.supplierId" filterable style="width: 100%">
                <el-option v-for="s in suppliers" :key="s.id" :label="`${s.supplierCode} ${s.supplierName}`" :value="s.id" />
              </el-select>
            </el-form-item>
            <el-form-item label="默认收货仓">
              <div class="flex w-full items-center gap-1">
                <el-select v-model="form.warehouseId" filterable clearable placeholder="可选，作空行兜底" style="flex: 1" @change="handleFormWhChange">
                  <el-option v-for="w in warehouses" :key="w.id" :label="w.whName" :value="w.id" />
                </el-select>
                <el-button
                  v-if="drawerMode !== 'view' && form.warehouseId && form.items.length"
                  link
                  type="primary"
                  size="small"
                  @click="applyDefaultWhToAllLines"
                >
                  应用全行
                </el-button>
              </div>
            </el-form-item>
            <el-form-item label="入库日期">
              <el-date-picker v-model="form.billDate" type="date" value-format="YYYY-MM-DD" style="width: 100%" />
            </el-form-item>
            <el-form-item v-if="canViewPurPrice || canViewInvCost" label="币种 / 汇率">
              <span class="text-xs text-gray-600">{{ form.currencyCode }} · {{ form.exchangeRate }}</span>
            </el-form-item>
            <el-form-item label="整单备注" class="md:col-span-4">
              <el-input v-model="form.remark" placeholder="整单备注" />
            </el-form-item>
          </div>
        </el-form>
      </template>

      <template #detail-toolbar>
        <div class="flex items-center gap-2">
          <el-button
            v-if="drawerMode !== 'view'"
            size="small"
            type="primary"
            plain
            @click="form.items.push(emptyLine())"
          >
            + 添加明细行
          </el-button>
          <span class="text-xs text-gray-500">支持批次 / 效期 / 序列号管理</span>
        </div>
        <div class="flex items-center gap-2">
          <TaxModeSwitch
            v-model="form.taxIncluded"
            :perm="ERP_FIELD_PERMS.PUR_PRICE"
            :disabled="drawerMode === 'view'"
            @change="(_, prev) => syncPricesOnTaxModeChange(form.items, prev, undefined, form.exchangeRate)"
          />
          <DocColumnSelector
            v-model="lineVisibleKeys"
            :columns="lineColumns"
            :presets="linePresets"
            :active-preset="lineActivePreset"
            @apply-preset="applyLinePreset"
            @reset="resetLineColumns"
          />
        </div>
      </template>

      <el-table :data="form.items" border stripe size="small">
        <el-table-column type="index" label="#" width="45" align="center" />
        <el-table-column label="物料" min-width="190">
          <template #default="{ row }">
            <el-select v-model="row.itemId" filterable :disabled="drawerMode === 'view'" style="width: 100%" @change="onItemChange(row)">
              <el-option v-for="it in items" :key="it.id" :label="`${it.itemCode} ${it.itemName}`" :value="it.id" />
            </el-select>
          </template>
        </el-table-column>
        <el-table-column label="收货仓库" width="150">
          <template #default="{ row }">
            <span v-if="drawerMode === 'view'">{{ warehouseNameOf(row.warehouseId) }}</span>
            <el-select
              v-else
              v-model="row.warehouseId"
              filterable
              placeholder="选择仓库"
              size="small"
              style="width: 100%"
              @change="handleLineWhChange(row)"
            >
              <el-option v-for="w in warehouses" :key="w.id" :label="w.whName" :value="w.id" />
            </el-select>
          </template>
        </el-table-column>
        <el-table-column v-if="anyLineLocEnabled || drawerMode === 'view'" label="库位" width="165">
          <template #default="{ row }">
            <span v-if="drawerMode === 'view'">{{ formatLocation(row.locationId) }}</span>
            <el-select
              v-else-if="isLocationEnabled(row.warehouseId)"
              v-model="row.locationId"
              filterable
              clearable
              placeholder="选择库位"
              size="small"
              style="width: 100%"
            >
              <el-option
                v-for="loc in getWarehouseLocations(row.warehouseId)"
                :key="loc.id"
                :label="formatLocationLabel(loc)"
                :value="loc.id"
              />
            </el-select>
            <span v-else class="text-xs text-gray-400">-</span>
          </template>
        </el-table-column>
        <el-table-column label="实收数量" width="95" align="right">
          <template #default="{ row }">
            <el-input v-if="drawerMode !== 'view'" v-model="row.qty" size="small" />
            <span v-else class="tabular-nums font-medium">{{ formatQty(row.qty) }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="isColVisible('batchNo')" label="批次号" width="180">
          <template #default="{ row }">
            <BatchSerialInput
              field="batch"
              v-model="row.batchNo"
              :item-id="row.itemId"
              :warehouse-id="row.warehouseId || form.warehouseId"
              :track-mode="itemTrackMode(row.itemId)"
              :qty="row.qty"
              direction="in"
              :disabled="drawerMode === 'view'"
            />
          </template>
        </el-table-column>
        <el-table-column v-if="isColVisible('expiryDate')" label="有效期至" width="135">
          <template #default="{ row }">
            <el-date-picker
              v-if="drawerMode !== 'view'"
              v-model="row.expiryDate"
              type="date"
              value-format="YYYY-MM-DD"
              size="small"
              style="width: 100%"
            />
            <span v-else class="tabular-nums">{{ row.expiryDate || '-' }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="isColVisible('serialNos')" label="序列号" min-width="200">
          <template #default="{ row }">
            <BatchSerialInput
              field="serial"
              v-model="row.serialNos"
              v-model:pool-id="row.serialPoolId"
              v-model:serial-count="row.serialCount"
              v-model:serial-preview="row.serialPreview"
              pool-mode
              :item-id="row.itemId"
              :warehouse-id="row.warehouseId || form.warehouseId"
              :track-mode="itemTrackMode(row.itemId)"
              :qty="row.qty"
              direction="in"
              :disabled="drawerMode === 'view'"
            />
          </template>
        </el-table-column>
        <el-table-column v-if="canViewPurPrice && isColVisible('price')" label="未税单价" width="110" align="right">
          <template #default="{ row, $index }">
            <el-input v-if="!form.taxIncluded && drawerMode !== 'view'" v-model="row.price" size="small" />
            <span v-else class="tabular-nums">{{ formatPrice(localPricing?.lines[$index]?.price ?? row.price) }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="canViewPurPrice && isColVisible('priceWithTax')" label="含税单价" width="110" align="right">
          <template #default="{ row, $index }">
            <el-input v-if="form.taxIncluded && drawerMode !== 'view'" v-model="row.priceWithTax" size="small" />
            <span v-else class="tabular-nums">{{ formatPrice(localPricing?.lines[$index]?.priceWithTax ?? row.priceWithTax) }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="isColVisible('taxRate')" label="税率%" width="75" align="right">
          <template #default="{ row }">
            <el-input v-if="drawerMode !== 'view'" v-model="row.taxRate" size="small" />
            <span v-else class="tabular-nums">{{ row.taxRate }}%</span>
          </template>
        </el-table-column>
        <el-table-column v-if="canViewPurPrice && isColVisible('amount')" label="未税金额" width="105" align="right">
          <template #default="{ $index }"><span class="tabular-nums">{{ formatMoney(localPricing?.lines[$index]?.amount) }}</span></template>
        </el-table-column>
        <el-table-column v-if="canViewPurPrice && isColVisible('taxAmount')" label="税额" width="90" align="right">
          <template #default="{ $index }"><span class="tabular-nums text-gray-500">{{ formatMoney(localPricing?.lines[$index]?.taxAmount) }}</span></template>
        </el-table-column>
        <el-table-column v-if="canViewPurPrice && isColVisible('amountWithTax')" label="含税金额" width="105" align="right">
          <template #default="{ $index }"><span class="font-medium tabular-nums">{{ formatMoney(localPricing?.lines[$index]?.amountWithTax) }}</span></template>
        </el-table-column>
        <el-table-column v-if="drawerMode === 'view' && canViewInvCost && isColVisible('invUnitCost')" label="入库成本单价(未税)" width="110" align="right">
          <template #default="{ $index }">{{ formatPrice(currentDoc?.items?.[$index]?.invUnitCost) }}</template>
        </el-table-column>
        <el-table-column v-if="isColVisible('remark')" label="行备注" min-width="110">
          <template #default="{ row }">
            <el-input v-if="drawerMode !== 'view'" v-model="row.remark" size="small" />
            <span v-else>{{ row.remark || '-' }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="drawerMode !== 'view'" label="" width="55" align="center" fixed="right">
          <template #default="{ $index }">
            <el-button link type="danger" :disabled="form.items.length <= 1" @click="form.items.splice($index, 1)">删</el-button>
          </template>
        </el-table-column>
      </el-table>

      <template #totals-note>
        注：库存入账成本默认按未税金额核算（可在「业务参数 → pur.tax.deductible」调整）
      </template>
    </DocFormDrawer>

    <!-- 下推采购退料单弹窗 -->
    <el-dialog v-model="retDialogVisible" title="下推生成采购退料单" width="460px">
      <el-form label-width="95px">
        <el-form-item label="源采购入库单">
          <el-input :model-value="retSourceRow?.billNo" disabled />
        </el-form-item>
        <el-form-item label="退料日期">
          <el-date-picker v-model="retForm.billDate" type="date" value-format="YYYY-MM-DD" style="width: 100%" />
        </el-form-item>
        <el-form-item label="质量问题退货">
          <el-switch v-model="retForm.isQualityIssue" active-text="是" inactive-text="否" />
        </el-form-item>
        <el-form-item label="退料原因">
          <el-input v-model="retForm.returnReason" placeholder="如：来料质检不合格" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="retDialogVisible = false">取消</el-button>
        <el-button type="primary" :loading="pushingRet" @click="confirmPushReturn">生成退料单草稿</el-button>
      </template>
    </el-dialog>

    <DocTraceDrawer v-model="traceVisible" bill-type="pur_receipt" :bill-id="traceBillId" />
    </template>
  </ListPageLayout>
</template>
