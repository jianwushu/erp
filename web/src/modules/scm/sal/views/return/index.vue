<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import { ArrowDown, Plus, Refresh, Search } from '@element-plus/icons-vue'
import { hasPerm } from '@/kernel/directives/perm'
import { useTable } from '@/kernel/composables/useTable'
import {
  buildUnifiedStatusOptions,
  calcDocPricing,
  syncPricesOnTaxModeChange,
  TaxModeSwitch,
  DocColumnSelector,
  DocFormDrawer,
  DocTraceDrawer,
  ListPageLayout,
  unifiedStatusMeta,
  useColumnConfig,
  useFieldPerm,
  useRowActionColWidth,
  type ColumnDef,
  type DocSourceRef,
  type DocTotalItem,
} from '@/erp-kit'
import {
  listItems,
  pickDefaultWarehouse,
  unwrapList,
  type MdmItem,
} from '@/modules/mdm/api'
import BatchSerialInput from '../../../components/BatchSerialInput.vue'
import { useBillNoQuery } from '../../../components/useBillNoQuery'
import {
  formatLocationLabel,
  normalizeLocationId,
  toPayloadLocationId,
} from '../../../components/useWarehouseLocations'
import {
  auditReturn,
  createReturn,
  deleteReturn,
  formatDate,
  formatMoney,
  formatPrice,
  formatQty,
  getReturn,
  listReturns,
  listSalOrgOptions,
  metaOf,
  RETURN_TYPE_OPTIONS,
  SOURCE_CHANNEL_OPTIONS,
  todayStr,
  unauditReturn,
  updateReturn,
  type SalCustomerOption,
  type SalLocationOption,
  type SalReturn,
  type SalWarehouseOption,
} from '../../api'

const STATUS_OPTIONS = buildUnifiedStatusOptions({ done: '已审核' }, ['draft', 'done'])
const { canViewSalPrice, canViewInvCost } = useFieldPerm()
const customers = ref<SalCustomerOption[]>([])
const warehouses = ref<SalWarehouseOption[]>([])
const locations = ref<SalLocationOption[]>([])
const items = ref<MdmItem[]>([])
const itemMap = computed(() => new Map(items.value.map((it) => [it.id, it])))
const warehouseMap = computed(() => new Map(warehouses.value.map((w) => [w.id, w])))
const locationMap = computed(() => new Map(locations.value.map((l) => [l.id, l])))

function isLocationEnabled(warehouseId?: string | null): boolean {
  if (!warehouseId) return false
  return !!warehouseMap.value.get(warehouseId)?.enableLocation
}

function getWarehouseLocations(warehouseId?: string | null): SalLocationOption[] {
  if (!warehouseId) return []
  return locations.value.filter((l) => l.warehouseId === warehouseId)
}

function formatLocation(locationId?: string | null, locCode?: string, locName?: string): string {
  if (locCode && locName) return `${locCode} ${locName}`
  if (locCode || locName) return locCode || locName || '-'
  const id = normalizeLocationId(locationId)
  if (!id) return '-'
  const found = locationMap.value.get(id)
  if (found) return formatLocationLabel(found)
  return id.slice(0, 8)
}

const formLocEnabled = computed(() => isLocationEnabled(form.warehouseId))
const formLocations = computed(() => getWarehouseLocations(form.warehouseId))

function handleFormWhChange() {
  const validIds = new Set(getWarehouseLocations(form.warehouseId).map((l) => l.id))
  for (const row of form.items) {
    row.warehouseId = form.warehouseId
    if (row.locationId && !validIds.has(row.locationId)) {
      row.locationId = ''
    }
  }
}

function itemTrackMode(itemId: string): string {
  return itemMap.value.get(itemId)?.trackMode || ''
}

function toSerialList(raw: unknown): string[] {
  if (Array.isArray(raw)) return raw.map((x) => String(x).trim()).filter(Boolean)
  if (typeof raw === 'string') return raw.split(/[,，;；\n]/).map((s) => s.trim()).filter(Boolean)
  return []
}

const { list: rows, total, loading, page, pageSize, query, load: refresh, search, reset } =
  useTable<SalReturn>(listReturns, { billNo: '', customerId: '', returnType: '', status: '' })

async function loadRefs() {
  const [iRes, orgRes] = await Promise.all([
    listItems({ page: 1, pageSize: 500 }),
    listSalOrgOptions().catch(() => ({
      users: [],
      depts: [],
      customers: [],
      taxRates: [],
      currencies: [],
      paymentTerms: [],
      items: [],
      warehouses: [],
      locations: [],
    })),
  ])
  customers.value = orgRes?.customers || []
  warehouses.value = orgRes?.warehouses || []
  locations.value = orgRes?.locations || []
  items.value = unwrapList<MdmItem>(iRes)
}

const {
  columns: lineColumns,
  presets: linePresets,
  visibleKeys: lineVisibleKeys,
  activePresetKey: lineActivePreset,
  isVisible: isColVisible,
  applyPreset: applyLinePreset,
  resetColumns: resetLineColumns,
} = useColumnConfig(
  'sal_return_lines',
  [
    { key: 'item', label: '物料编码/名称', group: '核心字段', locked: true },
    { key: 'qty', label: '退货数量', group: '核心字段', locked: true },
    { key: 'batchNo', label: '批次号', group: '执行与交付', defaultVisible: true },
    { key: 'serialNos', label: '序列号', group: '执行与交付', defaultVisible: true },
    { key: 'price', label: '未税单价', group: '价税财务', defaultVisible: true },
    { key: 'priceWithTax', label: '含税单价', group: '价税财务', defaultVisible: true },
    { key: 'taxRate', label: '税率(%)', group: '价税财务', defaultVisible: true },
    { key: 'amountWithTax', label: '含税金额', group: '价税财务', defaultVisible: true },
    { key: 'costUnitPrice', label: '原出库成本价', group: '成本毛利', defaultVisible: true },
    { key: 'costAmount', label: '冲回成本(未税)', group: '成本毛利', defaultVisible: true },
    { key: 'remark', label: '行备注', group: '其他信息', defaultVisible: false },
  ],
  [
    { key: 'all', label: '全部', keys: '*' },
    { key: 'compact', label: '精简', keys: ['item', 'qty', 'priceWithTax', 'amountWithTax'] },
    { key: 'finance', label: '价税财务', keys: ['item', 'qty', 'price', 'priceWithTax', 'taxRate', 'amountWithTax'] },
    { key: 'cost', label: '成本冲回', keys: ['item', 'qty', 'priceWithTax', 'costUnitPrice', 'costAmount'] },
  ],
)

interface FormLine {
  outboundId?: string | null
  outboundItemId?: string | null
  soId?: string | null
  soItemId?: string | null
  itemId: string
  unitId: string
  qty: string
  warehouseId: string
  locationId: string
  batchNo: string
  serialNos: string[]
  serialPoolId?: string | null
  serialCount?: number
  serialPreview?: string[]
  price: string
  priceWithTax: string
  taxRate: string
  costUnitPrice: string
  remark: string
}

const router = useRouter()
const drawerVisible = ref(false)
const drawerLoading = ref(false)
const drawerMode = ref<'create' | 'edit' | 'view'>('create')
const saving = ref(false)
const editingId = ref('')
const currentDetail = ref<SalReturn | null>(null)

const form = reactive({
  billDate: todayStr(),
  customerId: '',
  warehouseId: '',
  returnType: 'good',
  currencyCode: 'CNY',
  exchangeRate: '1',
  taxIncluded: true,
  returnReason: '',
  isQualityIssue: false,
  remark: '',
  items: [] as FormLine[],
})

function emptyLine(): FormLine {
  return {
    itemId: '',
    unitId: '',
    qty: '1',
    warehouseId: form.warehouseId,
    locationId: '',
    batchNo: '',
    serialNos: [],
    serialPoolId: null,
    serialCount: 0,
    serialPreview: [],
    price: '0',
    priceWithTax: '0',
    taxRate: '13',
    costUnitPrice: '0',
    remark: '',
  }
}

function openCreate() {
  drawerMode.value = 'create'
  editingId.value = ''
  currentDetail.value = null
  Object.assign(form, {
    billDate: todayStr(),
    customerId: '',
    warehouseId: pickDefaultWarehouse(warehouses.value)?.id || '',
    returnType: 'good',
    currencyCode: 'CNY',
    exchangeRate: '1',
    taxIncluded: true,
    returnReason: '',
    isQualityIssue: false,
    remark: '',
    items: [],
  })
  form.items = [emptyLine()]
  drawerVisible.value = true
}

async function openDetail(row: SalReturn, mode: 'edit' | 'view') {
  drawerMode.value = mode
  editingId.value = row.id
  drawerVisible.value = true
  drawerLoading.value = true
  try {
    const detail = await getReturn(row.id)
    currentDetail.value = detail
    Object.assign(form, {
      billDate: formatDate(detail.billDate),
      customerId: detail.customerId,
      warehouseId: detail.warehouseId,
      returnType: detail.returnType || 'good',
      currencyCode: detail.currencyCode || 'CNY',
      exchangeRate: String(detail.exchangeRate || '1'),
      taxIncluded: detail.taxIncluded,
      returnReason: detail.returnReason || '',
      isQualityIssue: detail.isQualityIssue,
      remark: detail.remark || '',
      items: (detail.items || []).map((it) => ({
        outboundId: it.outboundId || null,
        outboundItemId: it.outboundItemId || null,
        soId: it.soId || null,
        soItemId: it.soItemId || null,
        itemId: it.itemId,
        unitId: it.unitId,
        qty: String(it.qty || '1'),
        warehouseId: it.warehouseId || detail.warehouseId,
        locationId: normalizeLocationId(it.locationId),
        batchNo: it.batchNo || '',
        serialNos: toSerialList(it.serialNos),
        serialPoolId: it.serialPoolId || null,
        serialCount: it.serialCount || 0,
        serialPreview: it.serialPreview || [],
        price: String(it.price ?? '0'),
        priceWithTax: String(it.priceWithTax ?? '0'),
        taxRate: String(it.taxRate ?? '13'),
        costUnitPrice: String(it.costUnitPrice ?? '0'),
        remark: it.remark || '',
      })),
    })
    if (!form.items.length) form.items.push(emptyLine())
  } finally {
    drawerLoading.value = false
  }
}

function onItemChange(line: FormLine) {
  const it = itemMap.value.get(line.itemId)
  if (it) {
    line.unitId = it.baseUnitId
    if (!Number(line.priceWithTax) && it.refSalPrice) line.priceWithTax = String(it.refSalPrice)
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

const sourceRef = computed<DocSourceRef | null>(() => {
  const obNo = currentDetail.value?.outboundBillNo
  if (obNo) {
    return {
      label: '销售出库单',
      billNo: obNo,
      onClick: () => {
        drawerVisible.value = false
        router.push({ path: '/sal/outbound', query: { billNo: obNo } })
      },
    }
  }
  const soNo = currentDetail.value?.orderBillNo
  if (soNo) {
    return {
      label: '销售订单',
      billNo: soNo,
      onClick: () => {
        drawerVisible.value = false
        router.push({ path: '/sal/order', query: { billNo: soNo } })
      },
    }
  }
  return null
})

const totalBarItems = computed<DocTotalItem[]>(() => {
  const arr: DocTotalItem[] = [
    { label: '明细行数', value: form.items.length },
    { label: '退货总数量', value: formatQty(form.items.reduce((a, l) => a + (Number(l.qty) || 0), 0)) },
  ]
  if (canViewSalPrice.value && localPricing.value) {
    arr.push(
      { label: '未税金额', value: `¥${formatMoney(localPricing.value.amount)}` },
      { label: '税额', value: `¥${formatMoney(localPricing.value.taxAmount)}`, muted: true },
      { label: '价税合计(含税)', value: `¥${formatMoney(localPricing.value.amountWithTax)}`, highlight: true },
    )
  }
  return arr
})

async function handleSave() {
  if (!form.customerId || !form.warehouseId) {
    ElMessage.warning('请选择客户与入库仓库')
    return
  }
  const validLines = form.items.filter((l) => l.itemId && Number(l.qty) > 0)
  if (!validLines.length) {
    ElMessage.warning('请至少录入一条有效退货明细')
    return
  }
  for (let i = 0; i < validLines.length; i += 1) {
    const line = validLines[i]
    if (formLocEnabled.value && !normalizeLocationId(line.locationId)) {
      ElMessage.warning(`第 ${i + 1} 行：当前仓库已启用库位管理，请选择退货入库库位`)
      return
    }
    const mode = itemTrackMode(line.itemId)
    const qty = Number(line.qty)
    if (mode === 'batch' && !String(line.batchNo || '').trim()) {
      ElMessage.warning(`第 ${i + 1} 行物料为批次管理，请填写批次号`)
      return
    }
    const serialCnt = line.serialPoolId ? (line.serialCount || 0) : line.serialNos.length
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
      customerId: form.customerId,
      warehouseId: form.warehouseId,
      returnType: form.returnType,
      currencyCode: form.currencyCode,
      exchangeRate: form.exchangeRate || '1',
      taxIncluded: form.taxIncluded,
      returnReason: form.returnReason,
      isQualityIssue: form.isQualityIssue,
      remark: form.remark,
      items: validLines.map((l) => ({
        outboundId: l.outboundId || null,
        outboundItemId: l.outboundItemId || null,
        soId: l.soId || null,
        soItemId: l.soItemId || null,
        itemId: l.itemId,
        unitId: l.unitId || undefined,
        qty: l.qty,
        warehouseId: l.warehouseId || form.warehouseId,
        locationId: toPayloadLocationId(l.locationId),
        batchNo: l.batchNo,
        serialNos: l.serialPoolId ? undefined : (l.serialNos.length ? l.serialNos.join(',') : undefined),
        serialPoolId: l.serialPoolId || undefined,
        price: l.price || '0',
        taxRate: l.taxRate || '0',
        priceWithTax: l.priceWithTax || '0',
        costUnitPrice: l.costUnitPrice || '0',
        remark: l.remark,
      })),
    }
    if (drawerMode.value === 'create') {
      await createReturn(payload)
      ElMessage.success('销售退货单创建成功')
    } else {
      await updateReturn(editingId.value, payload)
      ElMessage.success('销售退货单已更新')
    }
    drawerVisible.value = false
    refresh()
  } finally {
    saving.value = false
  }
}

async function reloadCurrentIfOpen(id: string) {
  if (drawerVisible.value && currentDetail.value?.id === id) {
    await openDetail(currentDetail.value, 'view')
  }
}

async function handleAudit(row: SalReturn) {
  await ElMessageBox.confirm(
    `确认审核销售退货单「${row.billNo}」？审核将按原出库成本冲回库存并重算订单实际毛利。`,
    '审核过账',
  )
  await auditReturn(row.id)
  ElMessage.success('销售退货审核过账成功')
  refresh()
  await reloadCurrentIfOpen(row.id)
}

async function handleUnaudit(row: SalReturn) {
  await ElMessageBox.confirm(`确认反审核销售退货单「${row.billNo}」？反审核将冲销退货入库流水。`, '反审核确认')
  await unauditReturn(row.id)
  ElMessage.success('已反审核')
  refresh()
  await reloadCurrentIfOpen(row.id)
}

async function handleDelete(row: SalReturn) {
  await ElMessageBox.confirm(`确认删除草稿销售退货单「${row.billNo}」？`, '删除确认', { type: 'warning' })
  await deleteReturn(row.id)
  ElMessage.success('已删除')
  if (drawerVisible.value && currentDetail.value?.id === row.id) drawerVisible.value = false
  refresh()
}

const traceVisible = ref(false)
const traceBillId = ref('')
function openTrace(row: SalReturn) {
  traceBillId.value = row.id
  traceVisible.value = true
}

useBillNoQuery(query, search)

const allListColumns: ColumnDef[] = [
  { key: 'billNo', label: '退货单号', locked: true },
  { key: 'billDate', label: '退货日期' },
  { key: 'customerName', label: '客户' },
  { key: 'warehouseName', label: '入库仓库' },
  { key: 'returnType', label: '退货类型' },
  { key: 'totalQty', label: '数量' },
  { key: 'totalAmountWithTax', label: '含税金额' },
  { key: 'totalCostAmount', label: '冲回成本(未税)' },
  { key: 'isQualityIssue', label: '质量退货' },
  { key: 'docStatus', label: '审批状态' },
]

const listColumnDefs = computed<ColumnDef[]>(() =>
  allListColumns.filter((c) => {
    if (c.key === 'totalAmountWithTax' && !canViewSalPrice.value) return false
    if (c.key === 'totalCostAmount' && !canViewInvCost.value) return false
    return true
  }),
)

const {
  visibleKeys: listVisibleKeys,
  isVisible: isListColVisible,
  resetColumns: resetListColumns,
} = useColumnConfig('sal.return.list', allListColumns)

type RowActionKey = 'edit' | 'audit' | 'unaudit' | 'trace' | 'delete'

interface RowActionItem {
  key: RowActionKey
  label: string
  type?: 'primary' | 'success' | 'warning' | 'danger' | 'info'
  danger?: boolean
  divided?: boolean
}

function getRowActionLayout(row: SalReturn): {
  primary: RowActionItem | null
  inlineExtra: RowActionItem | null
  more: RowActionItem[]
} {
  const candidates: RowActionItem[] = []
  if (row.docStatus === 'draft' && hasPerm('sal:return:edit')) {
    candidates.push({ key: 'edit', label: '编辑', type: 'primary' })
  }
  if (row.docStatus === 'draft' && hasPerm('sal:return:audit')) {
    candidates.push({ key: 'audit', label: '审核过账', type: 'success' })
  }
  if (row.docStatus === 'approved' && hasPerm('sal:return:unaudit')) {
    candidates.push({ key: 'unaudit', label: '反审核', type: 'warning' })
  }
  candidates.push({ key: 'trace', label: '追溯', type: 'primary' })
  if (row.docStatus === 'draft' && hasPerm('sal:return:remove')) {
    candidates.push({ key: 'delete', label: '删除', type: 'danger', danger: true, divided: true })
  }

  const primaryOrder: RowActionKey[] = ['edit', 'audit', 'unaudit']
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

function rowActionsOf(row: SalReturn) {
  return rowActionMap.value.get(row.id) ?? getRowActionLayout(row)
}

const actionColWidth = useRowActionColWidth(rows, rowActionsOf)

function triggerRowAction(row: SalReturn, key: RowActionKey) {
  switch (key) {
    case 'edit':
      void openDetail(row, 'edit')
      break
    case 'audit':
      void handleAudit(row)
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

function handleMoreCommand(row: SalReturn, cmd: string | number | Record<string, unknown>) {
  triggerRowAction(row, cmd as RowActionKey)
}

onMounted(() => {
  loadRefs()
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
        <el-form-item label="退货单号">
          <el-input v-model="query.billNo" placeholder="SRT 单号" clearable style="width: 170px" @keyup.enter="search" />
        </el-form-item>
        <el-form-item label="客户">
          <el-select v-model="query.customerId" clearable filterable placeholder="全部" style="width: 170px">
            <el-option v-for="c in customers" :key="c.id" :label="c.customerName" :value="c.id" />
          </el-select>
        </el-form-item>
        <el-form-item label="退货类型">
          <el-select v-model="query.returnType" clearable placeholder="全部" style="width: 160px">
            <el-option v-for="o in RETURN_TYPE_OPTIONS" :key="o.value" :label="o.label" :value="o.value" />
          </el-select>
        </el-form-item>
        <el-form-item label="状态">
          <el-select v-model="query.status" clearable placeholder="全部" style="width: 110px">
            <el-option v-for="o in STATUS_OPTIONS" :key="o.value" :label="o.label" :value="o.value" />
          </el-select>
        </el-form-item>
        <el-form-item>
          <el-button type="primary" :icon="Search" @click="search">查询</el-button>
          <el-button :icon="Refresh" @click="reset">重置</el-button>
        </el-form-item>
      </el-form>
    </template>

    <template #toolbar>
      <el-button v-perm="'sal:return:add'" type="primary" :icon="Plus" @click="openCreate">新建销售退货</el-button>
    </template>

    <el-table v-loading="loading" :data="rows" height="100%" border stripe>
      <el-table-column v-if="isListColVisible('billNo')" prop="billNo" label="退货单号" width="170" fixed="left">
        <template #default="{ row }">
          <el-link type="primary" @click="openDetail(row, 'view')">{{ row.billNo }}</el-link>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('billDate')" label="退货日期" width="105">
        <template #default="{ row }">{{ formatDate(row.billDate) }}</template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('customerName')" prop="customerName" label="客户" min-width="160" show-overflow-tooltip />
      <el-table-column v-if="isListColVisible('warehouseName')" prop="warehouseName" label="入库仓库" min-width="130" show-overflow-tooltip />
      <el-table-column v-if="isListColVisible('returnType')" label="退货类型" min-width="125">
        <template #default="{ row }">
          <el-tag :type="metaOf(RETURN_TYPE_OPTIONS, row.returnType).type" size="small">
            {{ metaOf(RETURN_TYPE_OPTIONS, row.returnType).label }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('totalQty')" label="数量" width="90" align="right">
        <template #default="{ row }">{{ formatQty(row.totalQty) }}</template>
      </el-table-column>
      <el-table-column v-if="canViewSalPrice && isListColVisible('totalAmountWithTax')" label="含税金额" width="130" align="right">
        <template #default="{ row }"><span class="font-medium tabular-nums">¥{{ formatMoney(row.totalAmountWithTax) }}</span></template>
      </el-table-column>
      <el-table-column v-if="canViewInvCost && isListColVisible('totalCostAmount')" label="冲回成本(未税)" width="120" align="right">
        <template #default="{ row }">{{ formatMoney(row.totalCostAmount) }}</template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('isQualityIssue')" label="质量退货" width="90" align="center">
        <template #default="{ row }">
          <el-tag v-if="row.isQualityIssue" type="danger" size="small">质量</el-tag>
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
    <DocFormDrawer
      v-model="drawerVisible"
      title="销售退货单"
      :mode="drawerMode"
      :loading="drawerLoading"
      bill-type="sal_return"
      :bill-id="currentDetail?.id || ''"
      :bill-no="currentDetail?.billNo || ''"
      :doc-status="currentDetail?.docStatus || ''"
      :totals="totalBarItems"
      :audit-doc="currentDetail"
      :source-ref="sourceRef"
      size="92%"
    >
      <template #toolbar>
        <template v-if="drawerMode !== 'view'">
          <el-button size="small" type="primary" :loading="saving" @click="handleSave">保存</el-button>
        </template>
        <template v-else-if="currentDetail">
          <el-button v-if="currentDetail.docStatus === 'draft'" v-perm="'sal:return:edit'" size="small" type="primary" plain @click="drawerMode = 'edit'">编辑</el-button>
          <el-button v-if="currentDetail.docStatus === 'draft'" v-perm="'sal:return:audit'" size="small" type="success" @click="handleAudit(currentDetail)">
            审核过账
          </el-button>
          <el-button v-if="currentDetail.docStatus === 'approved'" v-perm="'sal:return:unaudit'" size="small" type="warning" plain @click="handleUnaudit(currentDetail)">
            反审核
          </el-button>
          <el-button v-if="currentDetail.docStatus === 'draft'" v-perm="'sal:return:remove'" size="small" type="danger" plain @click="handleDelete(currentDetail)">
            删除
          </el-button>
        </template>
      </template>

      <template #header>
        <el-form :model="form" label-width="84px" size="small" :disabled="drawerMode === 'view'">
          <div class="grid grid-cols-1 gap-x-4 md:grid-cols-4">
            <el-form-item label="客户" required>
              <el-select v-model="form.customerId" filterable placeholder="选择客户" style="width: 100%">
                <el-option v-for="c in customers" :key="c.id" :label="`${c.customerCode} ${c.customerName}`" :value="c.id" />
              </el-select>
            </el-form-item>
            <el-form-item label="入库仓库" required>
              <el-select v-model="form.warehouseId" filterable placeholder="选择仓库" style="width: 100%" @change="handleFormWhChange">
                <el-option v-for="w in warehouses" :key="w.id" :label="w.whName" :value="w.id" />
              </el-select>
            </el-form-item>
            <el-form-item label="退货类型">
              <el-select v-model="form.returnType" style="width: 100%">
                <el-option v-for="o in RETURN_TYPE_OPTIONS" :key="o.value" :label="o.label" :value="o.value" />
              </el-select>
            </el-form-item>
            <el-form-item label="退货日期">
              <el-date-picker v-model="form.billDate" type="date" value-format="YYYY-MM-DD" style="width: 100%" />
            </el-form-item>
            <el-form-item label="质量退货">
              <el-switch v-model="form.isQualityIssue" active-text="是" inactive-text="否" />
            </el-form-item>
            <el-form-item label="退货原因">
              <el-input v-model="form.returnReason" placeholder="如：外观不良 / 客户取消订单" />
            </el-form-item>
            <el-form-item label="整单备注" class="md:col-span-2">
              <el-input v-model="form.remark" placeholder="备注说明" />
            </el-form-item>
          </div>
        </el-form>
      </template>

      <template #detail-toolbar>
        <div class="flex items-center gap-2">
          <el-button v-if="drawerMode !== 'view'" size="small" type="primary" plain @click="form.items.push(emptyLine())">
            + 添加明细行
          </el-button>
          <span class="text-xs text-gray-500">良品退普通仓 / 不良品退不良仓；审核按原出库成本冲回库存</span>
        </div>
        <div class="flex items-center gap-2">
          <TaxModeSwitch
            v-model="form.taxIncluded"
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
        <el-table-column label="物料" min-width="200">
          <template #default="{ row }">
            <el-select v-model="row.itemId" filterable placeholder="选择物料" :disabled="drawerMode === 'view'" style="width: 100%" @change="onItemChange(row)">
              <el-option v-for="it in items" :key="it.id" :label="`${it.itemCode} ${it.itemName}`" :value="it.id" />
            </el-select>
          </template>
        </el-table-column>
        <el-table-column v-if="formLocEnabled || drawerMode === 'view'" label="库位" width="165">
          <template #default="{ row }">
            <span v-if="drawerMode === 'view'">{{ formatLocation(row.locationId) }}</span>
            <el-select
              v-else
              v-model="row.locationId"
              filterable
              clearable
              placeholder="选择库位"
              size="small"
              style="width: 100%"
            >
              <el-option
                v-for="loc in formLocations"
                :key="loc.id"
                :label="formatLocationLabel(loc)"
                :value="loc.id"
              />
            </el-select>
          </template>
        </el-table-column>
        <el-table-column label="退货数量" width="100" align="right">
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
        <el-table-column v-if="isColVisible('serialNos')" label="序列号" min-width="240">
          <template #default="{ row }">
            <BatchSerialInput
              field="serial"
              pool-mode
              v-model="row.serialNos"
              v-model:pool-id="row.serialPoolId"
              v-model:serial-count="row.serialCount"
              v-model:serial-preview="row.serialPreview"
              :item-id="row.itemId"
              :warehouse-id="row.warehouseId || form.warehouseId"
              :track-mode="itemTrackMode(row.itemId)"
              :qty="row.qty"
              direction="in"
              :disabled="drawerMode === 'view'"
            />
          </template>
        </el-table-column>
        <el-table-column v-if="canViewSalPrice && isColVisible('price')" label="未税单价" width="115" align="right">
          <template #default="{ row, $index }">
            <el-input v-if="!form.taxIncluded && drawerMode !== 'view'" v-model="row.price" size="small" />
            <span v-else class="tabular-nums">{{ formatPrice(localPricing?.lines[$index]?.price ?? row.price) }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="canViewSalPrice && isColVisible('priceWithTax')" label="含税单价" width="115" align="right">
          <template #default="{ row, $index }">
            <el-input v-if="form.taxIncluded && drawerMode !== 'view'" v-model="row.priceWithTax" size="small" />
            <span v-else class="tabular-nums">{{ formatPrice(localPricing?.lines[$index]?.priceWithTax ?? row.priceWithTax) }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="isColVisible('taxRate')" label="税率%" width="80" align="right">
          <template #default="{ row }">
            <el-input v-if="drawerMode !== 'view'" v-model="row.taxRate" size="small" />
            <span v-else class="tabular-nums">{{ row.taxRate }}%</span>
          </template>
        </el-table-column>
        <el-table-column v-if="canViewSalPrice" label="未税金额" width="110" align="right">
          <template #default="{ $index }"><span class="tabular-nums">{{ formatMoney(localPricing?.lines[$index]?.amount) }}</span></template>
        </el-table-column>
        <el-table-column v-if="canViewSalPrice" label="税额" width="95" align="right">
          <template #default="{ $index }"><span class="tabular-nums text-gray-500">{{ formatMoney(localPricing?.lines[$index]?.taxAmount) }}</span></template>
        </el-table-column>
        <el-table-column v-if="canViewSalPrice && isColVisible('amountWithTax')" label="含税金额" width="115" align="right">
          <template #default="{ $index }"><span class="font-medium tabular-nums">{{ formatMoney(localPricing?.lines[$index]?.amountWithTax) }}</span></template>
        </el-table-column>
        <el-table-column v-if="canViewInvCost && isColVisible('costUnitPrice')" label="原出库成本价(未税)" width="138" align="right">
          <template #default="{ row, $index }">
            <span class="tabular-nums text-amber-700">
              {{ formatPrice(drawerMode === 'view' ? currentDetail?.items?.[$index]?.costUnitPrice : row.costUnitPrice) }}
            </span>
          </template>
        </el-table-column>
        <el-table-column v-if="canViewInvCost && isColVisible('costAmount')" label="冲回成本(未税)" width="115" align="right">
          <template #default="{ $index }">
            <span class="tabular-nums">{{ formatMoney(currentDetail?.items?.[$index]?.costAmount ?? 0) }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="isColVisible('remark')" label="行备注" min-width="130">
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
    </DocFormDrawer>

    <DocTraceDrawer v-model="traceVisible" bill-type="sal_return" :bill-id="traceBillId" />
    </template>
  </ListPageLayout>
</template>
