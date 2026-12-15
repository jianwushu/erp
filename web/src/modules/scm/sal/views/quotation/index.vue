<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import { ArrowDown, Plus, Refresh, Search } from '@element-plus/icons-vue'
import { hasPerm } from '@/kernel/directives/perm'
import { useAuthStore } from '@/kernel/stores/auth'
import { useTable } from '@/kernel/composables/useTable'
import {
  calcDocPricing,
  DocColumnSelector,
  DocFormDrawer,
  DocTraceDrawer,
  ListPageLayout,
  useColumnConfig,
  useFieldPerm,
  useRowActionColWidth,
  type ColumnDef,
  type DocTabItem,
  type DocTotalItem,
} from '@/erp-kit'
import { useBillNoQuery } from '../../../components/useBillNoQuery'
import {
  listCurrencies,
  listCustomers,
  listItems,
  listTaxRates,
  unwrapList,
  type MdmCurrency,
  type MdmCustomer,
  type MdmItem,
  type MdmTaxRate,
} from '@/modules/mdm/api'
import {
  addDaysStr,
  auditQuotation,
  closeQuotation,
  createQuotation,
  deleteQuotation,
  DOC_STATUS_OPTIONS,
  EXEC_STATUS_OPTIONS,
  formatDate,
  formatMoney,
  formatPrice,
  formatQty,
  getQuotation,
  listQuotations,
  listSalOrgOptions,
  lookupSalesPrice,
  metaOf,
  PRICE_SOURCE_OPTIONS,
  pushQuotationToOrder,
  SOURCE_CHANNEL_OPTIONS,
  submitQuotation,
  todayStr,
  unauditQuotation,
  updateQuotation,
  type SalOrgDept,
  type SalOrgUser,
  type SalQuotation,
} from '../../api'

const router = useRouter()
const authStore = useAuthStore()
const { canViewSalPrice, canViewMargin } = useFieldPerm()

const customers = ref<MdmCustomer[]>([])
const items = ref<MdmItem[]>([])
const currencies = ref<MdmCurrency[]>([])
const taxRates = ref<MdmTaxRate[]>([])
const orgUsers = ref<SalOrgUser[]>([])
const orgDepts = ref<SalOrgDept[]>([])
const itemMap = computed(() => new Map(items.value.map((it) => [it.id, it])))

const { list: rows, total, loading, page, pageSize, query, load: refresh, search, reset } =
  useTable<SalQuotation>(listQuotations, { billNo: '', customerId: '', docStatus: '' })

async function loadRefs() {
  const [cRes, iRes, curRes, trRes, orgRes] = await Promise.all([
    listCustomers({ page: 1, pageSize: 500 }),
    listItems({ page: 1, pageSize: 500 }),
    listCurrencies(),
    listTaxRates(),
    listSalOrgOptions().catch(() => ({ users: [], depts: [] })),
  ])
  customers.value = unwrapList<MdmCustomer>(cRes)
  items.value = unwrapList<MdmItem>(iRes)
  currencies.value = unwrapList<MdmCurrency>(curRes)
  taxRates.value = unwrapList<MdmTaxRate>(trRes)
  orgUsers.value = orgRes?.users || []
  orgDepts.value = orgRes?.depts || []
}

const defaultTaxRate = computed(() => {
  const found = taxRates.value.find((t) => t.isDefault)
  return found ? String(found.rate) : '13'
})

const {
  columns: lineColumns,
  presets: linePresets,
  visibleKeys: lineVisibleKeys,
  activePresetKey: lineActivePreset,
  isVisible: isColVisible,
  applyPreset: applyLinePreset,
  resetColumns: resetLineColumns,
} = useColumnConfig(
  'sal_quotation_lines',
  [
    { key: 'item', label: '物料编码/名称', group: '核心字段', locked: true },
    { key: 'qty', label: '报价数量', group: '核心字段', locked: true },
    { key: 'price', label: '未税单价', group: '价税财务', defaultVisible: true },
    { key: 'priceWithTax', label: '含税单价', group: '价税财务', defaultVisible: true },
    { key: 'taxRate', label: '税率(%)', group: '价税财务', defaultVisible: true },
    { key: 'discountRate', label: '折扣(%)', group: '价税财务', defaultVisible: false },
    { key: 'amount', label: '未税金额', group: '价税财务', defaultVisible: true },
    { key: 'taxAmount', label: '税额', group: '价税财务', defaultVisible: false },
    { key: 'amountWithTax', label: '含税金额', group: '价税财务', defaultVisible: true },
    { key: 'deliveryDate', label: '交货日期', group: '交付', defaultVisible: true },
    { key: 'remark', label: '行备注', group: '其他信息', defaultVisible: false },
  ],
  [
    { key: 'all', label: '全部', keys: '*' },
    { key: 'compact', label: '精简', keys: ['item', 'qty', 'priceWithTax', 'amountWithTax'] },
    { key: 'finance', label: '价税财务', keys: ['item', 'qty', 'price', 'priceWithTax', 'taxRate', 'discountRate', 'amount', 'taxAmount', 'amountWithTax'] },
  ],
)

interface FormLine {
  itemId: string
  unitId: string
  qty: string
  price: string
  taxRate: string
  priceWithTax: string
  discountRate: string
  priceSource: string
  floorPrice?: string
  belowFloor?: boolean
  deliveryDate: string
  remark: string
}

const drawerVisible = ref(false)
const drawerLoading = ref(false)
const drawerMode = ref<'create' | 'edit' | 'view'>('create')
const saving = ref(false)
const editingId = ref('')
const currentDetail = ref<SalQuotation | null>(null)

const form = reactive({
  billDate: todayStr(),
  customerId: '',
  ownerId: '',
  deptId: '',
  validFrom: todayStr(),
  validTo: addDaysStr(30),
  currencyCode: 'CNY',
  exchangeRate: '1',
  taxIncluded: true,
  remark: '',
  items: [] as FormLine[],
})

const headerTabs: DocTabItem[] = [
  { name: 'finance', label: '财务与币种' },
  { name: 'extra', label: '备注与状态信息' },
]

function emptyLine(): FormLine {
  return {
    itemId: '',
    unitId: '',
    qty: '1',
    price: '0',
    taxRate: defaultTaxRate.value,
    priceWithTax: '0',
    discountRate: '0',
    priceSource: 'manual',
    deliveryDate: form.validTo || addDaysStr(30),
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
    ownerId: authStore.user?.id || '',
    deptId: '',
    validFrom: todayStr(),
    validTo: addDaysStr(30),
    currencyCode: 'CNY',
    exchangeRate: '1',
    taxIncluded: true,
    remark: '',
    items: [emptyLine()],
  })
  drawerVisible.value = true
}

async function openDetail(row: SalQuotation, mode: 'edit' | 'view') {
  drawerMode.value = mode
  editingId.value = row.id
  drawerVisible.value = true
  drawerLoading.value = true
  try {
    const detail = await getQuotation(row.id)
    currentDetail.value = detail
    Object.assign(form, {
      billDate: formatDate(detail.billDate),
      customerId: detail.customerId,
      ownerId: detail.ownerId || '',
      deptId: detail.deptId || '',
      validFrom: formatDate(detail.validFrom),
      validTo: formatDate(detail.validTo),
      currencyCode: detail.currencyCode || 'CNY',
      exchangeRate: String(detail.exchangeRate || '1'),
      taxIncluded: detail.taxIncluded,
      remark: detail.remark || '',
      items: (detail.items || []).map((it) => ({
        itemId: it.itemId,
        unitId: it.unitId,
        qty: String(it.qty || '1'),
        price: String(it.price ?? '0'),
        taxRate: String(it.taxRate ?? defaultTaxRate.value),
        priceWithTax: String(it.priceWithTax ?? '0'),
        discountRate: String(it.discountRate ?? '0'),
        priceSource: it.priceSource || 'manual',
        floorPrice: it.floorPrice,
        belowFloor: it.belowFloor,
        deliveryDate: it.deliveryDate ? formatDate(it.deliveryDate) : '',
        remark: it.remark || '',
      })),
    })
    if (!form.items.length) form.items.push(emptyLine())
  } finally {
    drawerLoading.value = false
  }
}

async function fillLinePrice(line: FormLine, force = false) {
  if (!form.customerId || !line.itemId) return
  if (!force && Number(line.price || 0) !== 0 && line.priceSource === 'manual') return
  try {
    const hit = await lookupSalesPrice({ customerId: form.customerId, itemId: line.itemId, qty: line.qty || '1' })
    if (hit.price !== null && hit.price !== undefined) line.price = String(hit.price)
    if (hit.priceWithTax !== null && hit.priceWithTax !== undefined) line.priceWithTax = String(hit.priceWithTax)
    line.taxRate = String(hit.taxRate ?? line.taxRate ?? '13')
    line.priceSource = hit.priceSource || 'manual'
    line.floorPrice = hit.floorPrice
    line.belowFloor = hit.floorPrice ? Number(hit.floorPrice) > Number(hit.price || 0) : false
  } catch {
    if (force) line.priceSource = 'manual'
  }
}

function onItemChange(line: FormLine) {
  const it = itemMap.value.get(line.itemId)
  if (it) line.unitId = it.baseUnitId || ''
  void fillLinePrice(line, true)
}

function onCustomerChange() {
  for (const l of form.items) if (l.itemId) void fillLinePrice(l, true)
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
        discountRate: l.discountRate || '0',
      })),
    })
  } catch {
    return null
  }
})

const totalBarItems = computed<DocTotalItem[]>(() => {
  const arr: DocTotalItem[] = [
    { label: '明细行数', value: form.items.length },
    { label: '报价总数量', value: formatQty(form.items.reduce((a, l) => a + (Number(l.qty) || 0), 0)) },
  ]
  if (canViewSalPrice.value && localPricing.value) {
    arr.push(
      { label: '未税金额', value: `¥${formatMoney(localPricing.value.amount)}` },
      { label: '税额', value: `¥${formatMoney(localPricing.value.taxAmount)}`, muted: true },
      { label: '价税合计', value: `¥${formatMoney(localPricing.value.amountWithTax)}`, highlight: true },
    )
  }
  return arr
})

async function handleSave() {
  if (!form.customerId) {
    ElMessage.warning('请选择客户')
    return
  }
  const validLines = form.items.filter((l) => l.itemId && Number(l.qty) > 0)
  if (!validLines.length) {
    ElMessage.warning('请至少录入一条有效报价明细')
    return
  }
  saving.value = true
  try {
    const payload = {
      billDate: `${form.billDate}T00:00:00Z`,
      customerId: form.customerId,
      ownerId: form.ownerId || null,
      deptId: form.deptId || null,
      validFrom: `${form.validFrom}T00:00:00Z`,
      validTo: `${form.validTo}T00:00:00Z`,
      currencyCode: form.currencyCode,
      exchangeRate: form.exchangeRate || '1',
      taxIncluded: form.taxIncluded,
      remark: form.remark,
      items: validLines.map((l) => ({
        itemId: l.itemId,
        unitId: l.unitId || undefined,
        qty: l.qty,
        price: l.price || '0',
        taxRate: l.taxRate || '0',
        priceWithTax: l.priceWithTax || '0',
        discountRate: l.discountRate || '0',
        priceSource: l.priceSource || 'manual',
        deliveryDate: l.deliveryDate ? `${l.deliveryDate}T00:00:00Z` : null,
        remark: l.remark,
      })),
    }
    if (drawerMode.value === 'create') {
      await createQuotation(payload)
      ElMessage.success('销售报价单创建成功')
    } else {
      await updateQuotation(editingId.value, payload)
      ElMessage.success('销售报价单已更新')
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

async function handleSubmit(row: SalQuotation) {
  await ElMessageBox.confirm(`确认提交销售报价单「${row.billNo}」审批？`, '提交审批')
  const res = await submitQuotation(row.id)
  ElMessage.success(res.docStatus === 'pending' ? '已提交审批' : '无审批流，已直接审核通过')
  refresh()
  await reloadCurrentIfOpen(row.id)
}

async function handleAudit(row: SalQuotation) {
  await ElMessageBox.confirm(`确认直接审核销售报价单「${row.billNo}」？`, '审核确认')
  await auditQuotation(row.id)
  ElMessage.success('审核成功')
  refresh()
  await reloadCurrentIfOpen(row.id)
}

async function handleUnaudit(row: SalQuotation) {
  await ElMessageBox.confirm(`确认反审核销售报价单「${row.billNo}」？`, '反审核确认')
  await unauditQuotation(row.id)
  ElMessage.success('已反审核')
  refresh()
  await reloadCurrentIfOpen(row.id)
}

async function handleClose(row: SalQuotation) {
  const { value } = await ElMessageBox.prompt('请输入关闭原因（选填）', `关闭销售报价单 ${row.billNo}`, { inputPlaceholder: '例如：客户未接受报价' })
  await closeQuotation(row.id, value || '')
  ElMessage.success('报价单已关闭')
  refresh()
  await reloadCurrentIfOpen(row.id)
}

function canPushQuotation(row?: SalQuotation | null): boolean {
  return Boolean(row && row.docStatus === 'approved' && !row.closed && Number(row.remainQty || 0) > 0)
}

async function handlePushOrder(row: SalQuotation) {
  const so = await pushQuotationToOrder(row.id)
  ElMessage.success(`已下推生成销售订单草稿 ${so.billNo}`)
  drawerVisible.value = false
  refresh()
  router.push({ path: '/sal/order', query: { billNo: so.billNo } })
}

async function handleDelete(row: SalQuotation) {
  await ElMessageBox.confirm(`确认删除草稿报价单「${row.billNo}」？`, '删除确认', { type: 'warning' })
  await deleteQuotation(row.id)
  ElMessage.success('已删除')
  if (drawerVisible.value && currentDetail.value?.id === row.id) drawerVisible.value = false
  refresh()
}

const traceVisible = ref(false)
const traceBillId = ref('')
function openTrace(row: SalQuotation) {
  traceBillId.value = row.id
  traceVisible.value = true
}

useBillNoQuery(query, search)

const allListColumns: ColumnDef[] = [
  { key: 'billNo', label: '报价单号', locked: true },
  { key: 'customerName', label: '客户' },
  { key: 'billDate', label: '报价日期' },
  { key: 'validRange', label: '有效期' },
  { key: 'totalQty', label: '数量' },
  { key: 'totalAmountWithTax', label: '含税总额' },
  { key: 'estProfit', label: '预估毛利(率)' },
  { key: 'risk', label: '风控' },
  { key: 'docStatus', label: '审批状态' },
  { key: 'execStatus', label: '执行状态' },
]

const listColumnDefs = computed<ColumnDef[]>(() =>
  allListColumns.filter((c) => {
    if (c.key === 'totalAmountWithTax' && !canViewSalPrice.value) return false
    if (c.key === 'estProfit' && !canViewMargin.value) return false
    return true
  }),
)

const {
  visibleKeys: listVisibleKeys,
  isVisible: isListColVisible,
  resetColumns: resetListColumns,
} = useColumnConfig('sal.quotation.list', allListColumns)

type RowActionKey = 'edit' | 'submit' | 'audit' | 'pushOrder' | 'unaudit' | 'close' | 'trace' | 'delete'

interface RowActionItem {
  key: RowActionKey
  label: string
  type?: 'primary' | 'success' | 'warning' | 'danger' | 'info'
  danger?: boolean
  divided?: boolean
}

function getRowActionLayout(row: SalQuotation): {
  primary: RowActionItem | null
  inlineExtra: RowActionItem | null
  more: RowActionItem[]
} {
  const candidates: RowActionItem[] = []
  if (row.docStatus === 'draft' && hasPerm('sal:quotation:edit')) {
    candidates.push({ key: 'edit', label: '编辑', type: 'primary' })
  }
  if ((row.docStatus === 'draft' || row.docStatus === 'rejected') && hasPerm('sal:quotation:submit')) {
    candidates.push({ key: 'submit', label: '提交审批', type: 'primary' })
  }
  if ((row.docStatus === 'draft' || row.docStatus === 'rejected') && hasPerm('sal:quotation:audit')) {
    candidates.push({ key: 'audit', label: '直审', type: 'success' })
  }
  if (canPushQuotation(row) && hasPerm('sal:quotation:push')) {
    candidates.push({ key: 'pushOrder', label: '下推订单', type: 'primary' })
  }
  if (row.docStatus === 'approved' && row.execStatus === 'none' && hasPerm('sal:quotation:unaudit')) {
    candidates.push({ key: 'unaudit', label: '反审核', type: 'warning' })
  }
  if (row.docStatus === 'approved' && !row.closed && hasPerm('sal:quotation:close')) {
    candidates.push({ key: 'close', label: '关闭', type: 'info' })
  }
  candidates.push({ key: 'trace', label: '追溯', type: 'primary' })
  if (row.docStatus === 'draft' && hasPerm('sal:quotation:remove')) {
    candidates.push({ key: 'delete', label: '删除', type: 'danger', danger: true, divided: true })
  }

  const primaryOrder: RowActionKey[] = ['edit', 'submit', 'pushOrder']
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

function rowActionsOf(row: SalQuotation) {
  return rowActionMap.value.get(row.id) ?? getRowActionLayout(row)
}

const actionColWidth = useRowActionColWidth(rows, rowActionsOf)

function triggerRowAction(row: SalQuotation, key: RowActionKey) {
  switch (key) {
    case 'edit':
      void openDetail(row, 'edit')
      break
    case 'submit':
      void handleSubmit(row)
      break
    case 'audit':
      void handleAudit(row)
      break
    case 'pushOrder':
      void handlePushOrder(row)
      break
    case 'unaudit':
      void handleUnaudit(row)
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

function handleMoreCommand(row: SalQuotation, cmd: string | number | Record<string, unknown>) {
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
        <el-form-item label="报价单号">
          <el-input v-model="query.billNo" placeholder="SQ..." clearable style="width: 170px" @keyup.enter="search" />
        </el-form-item>
        <el-form-item label="客户">
          <el-select v-model="query.customerId" clearable filterable placeholder="全部客户" style="width: 180px">
            <el-option v-for="c in customers" :key="c.id" :label="c.customerName" :value="c.id" />
          </el-select>
        </el-form-item>
        <el-form-item label="审批状态">
          <el-select v-model="query.docStatus" clearable placeholder="全部" style="width: 120px">
            <el-option v-for="o in DOC_STATUS_OPTIONS" :key="o.value" :label="o.label" :value="o.value" />
          </el-select>
        </el-form-item>
        <el-form-item>
          <el-button type="primary" :icon="Search" @click="search">查询</el-button>
          <el-button :icon="Refresh" @click="reset">重置</el-button>
        </el-form-item>
      </el-form>
    </template>

    <template #toolbar>
      <el-button v-perm="'sal:quotation:add'" type="primary" :icon="Plus" @click="openCreate">新建销售报价</el-button>
    </template>

    <el-table v-loading="loading" :data="rows" height="100%" border stripe>
      <el-table-column v-if="isListColVisible('billNo')" prop="billNo" label="报价单号" width="170" fixed="left">
        <template #default="{ row }">
          <el-link type="primary" @click="openDetail(row, 'view')">{{ row.billNo }}</el-link>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('customerName')" prop="customerName" label="客户" min-width="160" show-overflow-tooltip />
      <el-table-column v-if="isListColVisible('billDate')" label="报价日期" width="105">
        <template #default="{ row }">{{ formatDate(row.billDate) }}</template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('validRange')" label="有效期" min-width="190">
        <template #default="{ row }">{{ formatDate(row.validFrom) }} ~ {{ formatDate(row.validTo) }}</template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('totalQty')" label="数量" width="90" align="right">
        <template #default="{ row }">{{ formatQty(row.totalQty) }}</template>
      </el-table-column>
      <el-table-column v-if="canViewSalPrice && isListColVisible('totalAmountWithTax')" label="含税总额" width="135" align="right">
        <template #default="{ row }"><span class="font-medium tabular-nums">¥{{ formatMoney(row.totalAmountWithTax) }}</span></template>
      </el-table-column>
      <el-table-column v-if="canViewMargin && isListColVisible('estProfit')" label="预估毛利(率)" min-width="150" align="right">
        <template #default="{ row }">
          ¥{{ formatMoney(row.estProfit) }} ({{ Number(row.estMarginRate || 0).toFixed(1) }}%)
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('risk')" label="风控" width="110">
        <template #default="{ row }">
          <el-tag v-if="row.belowFloorPrice" type="danger" size="small" class="mr-1">破底价</el-tag>
          <el-tag v-if="row.lowMargin" type="warning" size="small">低毛利</el-tag>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('docStatus')" label="审批状态" width="95" align="center">
        <template #default="{ row }">
          <el-tag :type="metaOf(DOC_STATUS_OPTIONS, row.docStatus).type" size="small">
            {{ metaOf(DOC_STATUS_OPTIONS, row.docStatus).label }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('execStatus')" label="执行状态" width="95" align="center">
        <template #default="{ row }">
          <el-tag v-if="row.closed" type="info" size="small">已关闭</el-tag>
          <el-tag v-else :type="metaOf(EXEC_STATUS_OPTIONS, row.execStatus).type" size="small">
            {{ metaOf(EXEC_STATUS_OPTIONS, row.execStatus).label }}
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
      title="销售报价单"
      :mode="drawerMode"
      :loading="drawerLoading"
      bill-type="sal_quotation"
      :bill-id="currentDetail?.id || ''"
      :bill-no="currentDetail?.billNo || ''"
      :doc-status="currentDetail?.docStatus || ''"
      :closed="Boolean(currentDetail?.closed)"
      :header-tabs="headerTabs"
      :totals="totalBarItems"
      :audit-doc="currentDetail"
      size="92%"
    >
      <template #toolbar>
        <template v-if="drawerMode !== 'view'">
          <el-button size="small" type="primary" :loading="saving" @click="handleSave">保存</el-button>
        </template>
        <template v-else-if="currentDetail">
          <el-button v-if="currentDetail.docStatus === 'draft'" v-perm="'sal:quotation:edit'" size="small" type="primary" plain @click="drawerMode = 'edit'">编辑</el-button>
          <el-button
            v-if="currentDetail.docStatus === 'draft' || currentDetail.docStatus === 'rejected'"
            v-perm="'sal:quotation:submit'"
            size="small"
            type="primary"
            @click="handleSubmit(currentDetail)"
          >
            提交审批
          </el-button>
          <el-button
            v-if="currentDetail.docStatus === 'draft' || currentDetail.docStatus === 'rejected'"
            v-perm="'sal:quotation:audit'"
            size="small"
            type="success"
            @click="handleAudit(currentDetail)"
          >
            直审
          </el-button>
          <el-button
            v-if="canPushQuotation(currentDetail)"
            v-perm="'sal:quotation:push'"
            size="small"
            type="primary"
            @click="handlePushOrder(currentDetail)"
          >
            下推订单
          </el-button>
          <el-button
            v-if="currentDetail.docStatus === 'approved' && currentDetail.execStatus === 'none'"
            v-perm="'sal:quotation:unaudit'"
            size="small"
            type="warning"
            plain
            @click="handleUnaudit(currentDetail)"
          >
            反审核
          </el-button>
          <el-button v-if="currentDetail.docStatus === 'approved' && !currentDetail.closed" v-perm="'sal:quotation:close'" size="small" type="info" plain @click="handleClose(currentDetail)">
            关闭报价
          </el-button>
          <el-button v-if="currentDetail.docStatus === 'draft'" v-perm="'sal:quotation:remove'" size="small" type="danger" plain @click="handleDelete(currentDetail)">
            删除
          </el-button>
        </template>
      </template>

      <template #header>
        <el-form :model="form" label-width="86px" size="small" :disabled="drawerMode === 'view'">
          <div class="grid grid-cols-1 gap-x-4 md:grid-cols-4">
            <el-form-item label="客户" required>
              <el-select v-model="form.customerId" filterable placeholder="选择客户" style="width: 100%" @change="onCustomerChange">
                <el-option v-for="c in customers" :key="c.id" :label="`${c.customerCode} ${c.customerName}`" :value="c.id" />
              </el-select>
            </el-form-item>
            <el-form-item label="报价日期">
              <el-date-picker v-model="form.billDate" type="date" value-format="YYYY-MM-DD" style="width: 100%" />
            </el-form-item>
            <el-form-item label="有效期从">
              <el-date-picker v-model="form.validFrom" type="date" value-format="YYYY-MM-DD" style="width: 100%" />
            </el-form-item>
            <el-form-item label="有效期至">
              <el-date-picker v-model="form.validTo" type="date" value-format="YYYY-MM-DD" style="width: 100%" />
            </el-form-item>
          </div>
          <div class="mt-0.5 border-t border-dashed border-gray-100 pt-3">
            <div class="grid grid-cols-1 gap-x-4 md:grid-cols-4">
              <el-form-item label="销售部门">
                <el-select v-model="form.deptId" filterable clearable placeholder="选择销售部门" style="width: 100%">
                  <el-option v-for="d in orgDepts" :key="d.id" :label="d.name" :value="d.id" />
                </el-select>
              </el-form-item>
              <el-form-item label="销售员">
                <el-select v-model="form.ownerId" filterable clearable placeholder="默认当前用户" style="width: 100%">
                  <el-option v-for="u in orgUsers" :key="u.id" :label="u.nickname || u.username" :value="u.id" />
                </el-select>
              </el-form-item>
              <el-form-item label="风控标记">
                <el-tag v-if="currentDetail?.belowFloorPrice" type="danger" size="small" class="mr-1">破底价</el-tag>
                <el-tag v-if="currentDetail?.lowMargin" type="warning" size="small" class="mr-1">低毛利</el-tag>
                <span v-if="!currentDetail" class="text-xs text-gray-400">保存后生效</span>
              </el-form-item>
              <el-form-item label="来源渠道">
                <el-tag size="small" :type="metaOf(SOURCE_CHANNEL_OPTIONS, currentDetail?.sourceChannel || 'manual').type">
                  {{ metaOf(SOURCE_CHANNEL_OPTIONS, currentDetail?.sourceChannel || 'manual').label }}
                </el-tag>
              </el-form-item>
            </div>
          </div>
        </el-form>
      </template>

      <template #header-tab-finance>
        <el-form :model="form" label-width="86px" size="small" :disabled="drawerMode === 'view'">
          <div class="grid grid-cols-1 gap-x-4 md:grid-cols-4">
            <el-form-item label="币种">
              <el-select v-model="form.currencyCode" style="width: 100%">
                <el-option v-for="c in currencies" :key="c.currencyCode" :label="`${c.currencyCode} ${c.currencyName}`" :value="c.currencyCode" />
                <el-option v-if="!currencies.length" label="CNY 人民币" value="CNY" />
              </el-select>
            </el-form-item>
            <el-form-item label="汇率"><el-input v-model="form.exchangeRate" /></el-form-item>
            <el-form-item label="计价口径"><el-switch v-model="form.taxIncluded" active-text="含税" inactive-text="未税" /></el-form-item>
            <el-form-item label="预估毛利">
              <span class="text-xs text-gray-600">
                成本 ¥{{ formatMoney(currentDetail?.estCost) }} / 毛利 ¥{{ formatMoney(currentDetail?.estProfit) }} ({{ Number(currentDetail?.estMarginRate || 0).toFixed(2) }}%)
              </span>
            </el-form-item>
          </div>
        </el-form>
      </template>

      <template #header-tab-extra>
        <el-form :model="form" label-width="86px" size="small" :disabled="drawerMode === 'view'">
          <div class="grid grid-cols-1 gap-x-4 md:grid-cols-3">
            <el-form-item v-if="currentDetail?.closed" label="关闭原因" class="md:col-span-2">
              <span class="text-xs text-gray-600">{{ currentDetail.closeReason || '无' }}</span>
            </el-form-item>
            <el-form-item label="整单备注" class="md:col-span-3">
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
          <span class="text-xs text-gray-500">选料自动按 4 级销售取价带出单价与底价</span>
        </div>
        <DocColumnSelector
          v-model="lineVisibleKeys"
          :columns="lineColumns"
          :presets="linePresets"
          :active-preset="lineActivePreset"
          @apply-preset="applyLinePreset"
          @reset="resetLineColumns"
        />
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
        <el-table-column label="数量" width="100" align="right">
          <template #default="{ row }">
            <el-input v-if="drawerMode !== 'view'" v-model="row.qty" size="small" />
            <span v-else class="tabular-nums font-medium">{{ formatQty(row.qty) }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="isColVisible('deliveryDate')" label="交货日期" width="135">
          <template #default="{ row }">
            <el-date-picker v-if="drawerMode !== 'view'" v-model="row.deliveryDate" type="date" value-format="YYYY-MM-DD" size="small" style="width: 100%" />
            <span v-else class="tabular-nums">{{ row.deliveryDate || '-' }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="canViewSalPrice" label="底价" width="95" align="right">
          <template #default="{ row }">
            <span class="font-mono text-gray-400">{{ row.floorPrice && Number(row.floorPrice) > 0 ? formatPrice(row.floorPrice) : '-' }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="canViewSalPrice" label="价格来源" width="115" align="center">
          <template #default="{ row }">
            <el-tag :type="metaOf(PRICE_SOURCE_OPTIONS, row.priceSource || 'manual').type" size="small" effect="plain">
              {{ metaOf(PRICE_SOURCE_OPTIONS, row.priceSource || 'manual').label }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column v-if="canViewSalPrice && isColVisible('price')" label="未税单价" width="115" align="right">
          <template #default="{ row, $index }">
            <el-input v-if="!form.taxIncluded && drawerMode !== 'view'" v-model="row.price" size="small" @input="row.priceSource = 'manual'" />
            <span v-else class="tabular-nums">{{ formatPrice(localPricing?.lines[$index]?.price ?? row.price) }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="canViewSalPrice && isColVisible('priceWithTax')" label="含税单价" width="115" align="right">
          <template #default="{ row, $index }">
            <el-input v-if="form.taxIncluded && drawerMode !== 'view'" v-model="row.priceWithTax" size="small" @input="row.priceSource = 'manual'" />
            <span v-else class="tabular-nums">{{ formatPrice(localPricing?.lines[$index]?.priceWithTax ?? row.priceWithTax) }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="isColVisible('taxRate')" label="税率%" width="80" align="right">
          <template #default="{ row }">
            <el-input v-if="drawerMode !== 'view'" v-model="row.taxRate" size="small" />
            <span v-else class="tabular-nums">{{ row.taxRate }}%</span>
          </template>
        </el-table-column>
        <el-table-column v-if="isColVisible('discountRate')" label="折扣%" width="75" align="right">
          <template #default="{ row }">
            <el-input v-if="drawerMode !== 'view'" v-model="row.discountRate" size="small" />
            <span v-else class="tabular-nums">{{ row.discountRate || 0 }}%</span>
          </template>
        </el-table-column>
        <el-table-column v-if="canViewSalPrice && isColVisible('amount')" label="未税金额" width="110" align="right">
          <template #default="{ $index }"><span class="tabular-nums">{{ formatMoney(localPricing?.lines[$index]?.amount) }}</span></template>
        </el-table-column>
        <el-table-column v-if="canViewSalPrice && isColVisible('taxAmount')" label="税额" width="95" align="right">
          <template #default="{ $index }"><span class="tabular-nums text-gray-500">{{ formatMoney(localPricing?.lines[$index]?.taxAmount) }}</span></template>
        </el-table-column>
        <el-table-column v-if="canViewSalPrice && isColVisible('amountWithTax')" label="含税金额" width="115" align="right">
          <template #default="{ $index }"><span class="font-medium tabular-nums">{{ formatMoney(localPricing?.lines[$index]?.amountWithTax) }}</span></template>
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

    <DocTraceDrawer v-model="traceVisible" bill-type="sal_quotation" :bill-id="traceBillId" />
    </template>
  </ListPageLayout>
</template>
