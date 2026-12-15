<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import { ArrowDown, Download, Plus, Refresh, Search, Upload } from '@element-plus/icons-vue'
import { useAuthStore } from '@/kernel/stores/auth'
import { hasPerm } from '@/kernel/directives/perm'
import { useTable } from '@/kernel/composables/useTable'
import {
  calcDocPricing,
  DocColumnSelector,
  DocFormDrawer,
  DocTraceDrawer,
  ImpExpDialog,
  ListPageLayout,
  useColumnConfig,
  useFieldPerm,
  useRowActionColWidth,
  type ColumnDef,
  type DocTabItem,
  type DocTotalItem,
} from '@/erp-kit'
import LineChangeDrawer from '../../components/LineChangeDrawer.vue'
import { useBillNoQuery } from '../../../components/useBillNoQuery'
import {
  listCurrencies,
  listCustomers,
  listItems,
  listPaymentTerms,
  listTaxRates,
  listWarehouses,
  unwrapList,
  type MdmCurrency,
  type MdmCustomer,
  type MdmItem,
  type MdmPaymentTerm,
  type MdmTaxRate,
  type MdmWarehouse,
} from '@/modules/mdm/api'
import { exportProvider } from '@/modules/impexp/api'
import {
  addDaysStr,
  auditOrder,
  closeOrder,
  createOrder,
  deleteOrder,
  DOC_STATUS_OPTIONS,
  EXEC_STATUS_OPTIONS,
  formatDate,
  formatMoney,
  formatPrice,
  formatQty,
  getHistoryPrices,
  getOrder,
  getQuotation,
  listOrderChanges,
  listOrders,
  listSalOrgOptions,
  lookupOrderStock,
  lookupSalesPrice,
  metaOf,
  PRICE_SOURCE_OPTIONS,
  pushOrderToOutbound,
  reopenOrder,
  SOURCE_CHANNEL_OPTIONS,
  submitOrder,
  todayStr,
  unauditOrder,
  updateOrder,
  type SalHistoryPriceItem,
  type SalOrder,
  type SalOrderChange,
  type SalOrderStock,
  type SalOrgDept,
  type SalOrgUser,
} from '../../api'

const router = useRouter()
const authStore = useAuthStore()
const { canViewSalPrice, canViewInvCost, canViewMargin } = useFieldPerm()

const customers = ref<MdmCustomer[]>([])
const warehouses = ref<MdmWarehouse[]>([])
const items = ref<MdmItem[]>([])
const currencies = ref<MdmCurrency[]>([])
const taxRates = ref<MdmTaxRate[]>([])
const orgUsers = ref<SalOrgUser[]>([])
const orgDepts = ref<SalOrgDept[]>([])
const paymentTerms = ref<MdmPaymentTerm[]>([])
const sourceQuoteNo = ref('')

const itemMap = computed(() => {
  const m = new Map<string, MdmItem>()
  for (const it of items.value) m.set(it.id, it)
  return m
})

// 销售订单默认发货仓优先选成品仓，避免误取“原料仓”
function pickSalesWarehouse(list: MdmWarehouse[] | null | undefined): MdmWarehouse | undefined {
  const whs = list || []
  const active = whs.filter((w) => !w.status || w.status === 'active')
  const pool = active.length ? active : whs
  const normal = pool.filter((w) => (w.whType || 'normal') === 'normal')
  const base = normal.length ? normal : pool
  const isRaw = (w: MdmWarehouse) => /原料|raw/i.test(`${w.whName || ''}${w.whCode || ''}`)
  return (
    base.find((w) => /成品|finished/i.test(`${w.whName || ''}${w.whCode || ''}`)) ||
    base.find((w) => !isRaw(w)) ||
    base[0]
  )
}

const defaultTaxRate = computed(() => {
  const found = taxRates.value.find((t) => t.isDefault)
  return found ? String(found.rate) : '13'
})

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
} = useTable<SalOrder>(listOrders, {
  billNo: '',
  customerId: '',
  ownerId: '',
  deptId: '',
  docStatus: '',
  execStatus: '',
})

async function loadRefs() {
  const [cRes, whRes, itemRes, curRes, trRes, orgRes, ptRes] = await Promise.all([
    listCustomers({ page: 1, pageSize: 500 }),
    listWarehouses(),
    listItems({ page: 1, pageSize: 500 }),
    listCurrencies(),
    listTaxRates(),
    listSalOrgOptions().catch(() => ({ users: [], depts: [] })),
    listPaymentTerms().catch(() => [] as MdmPaymentTerm[]),
  ])
  customers.value = unwrapList<MdmCustomer>(cRes)
  warehouses.value = unwrapList<MdmWarehouse>(whRes)
  items.value = unwrapList<MdmItem>(itemRes)
  currencies.value = unwrapList<MdmCurrency>(curRes)
  taxRates.value = unwrapList<MdmTaxRate>(trRes)
  orgUsers.value = orgRes?.users || []
  orgDepts.value = orgRes?.depts || []
  paymentTerms.value = unwrapList<MdmPaymentTerm>(ptRes)
}

useBillNoQuery(query, search)

onMounted(() => {
  loadRefs()
  refresh()
})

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
  'sal_order_lines',
  [
    { key: 'item', label: '物料编码/名称', group: '核心字段', locked: true },
    { key: 'spec', label: '规格', group: '核心字段', defaultVisible: false },
    { key: 'unit', label: '单位', group: '核心字段', defaultVisible: false },
    { key: 'qty', label: '销售数量', group: '核心字段', locked: true },
    { key: 'executedQty', label: '已出库/待出库', group: '执行与交付', defaultVisible: true },
    { key: 'reservedQty', label: '已锁库', group: '执行与交付', defaultVisible: true },
    { key: 'warehouse', label: '发货仓', group: '执行与交付', defaultVisible: false },
    { key: 'expectedDate', label: '承诺交期', group: '执行与交付', defaultVisible: true },
    { key: 'price', label: '未税单价', group: '价税财务', defaultVisible: true },
    { key: 'priceWithTax', label: '含税单价', group: '价税财务', defaultVisible: true },
    { key: 'taxRate', label: '税率(%)', group: '价税财务', defaultVisible: true },
    { key: 'discountRate', label: '折扣(%)', group: '价税财务', defaultVisible: false },
    { key: 'amount', label: '未税金额', group: '价税财务', defaultVisible: true },
    { key: 'taxAmount', label: '税额', group: '价税财务', defaultVisible: false },
    { key: 'amountWithTax', label: '含税金额', group: '价税财务', defaultVisible: true },
    { key: 'remark', label: '行备注', group: '其他信息', defaultVisible: false },
  ],
  [
    { key: 'all', label: '全部', keys: '*' },
    { key: 'compact', label: '精简', keys: ['item', 'qty', 'executedQty', 'priceWithTax', 'amountWithTax'] },
    {
      key: 'finance',
      label: '价税财务',
      keys: ['item', 'qty', 'price', 'priceWithTax', 'taxRate', 'discountRate', 'amount', 'taxAmount', 'amountWithTax'],
    },
    { key: 'delivery', label: '交付执行', keys: ['item', 'qty', 'executedQty', 'reservedQty', 'expectedDate', 'remark'] },
  ],
)

// ==================== 6 段式编辑 / 详情抽屉 ====================

interface FormLine {
  id?: string
  changeStatus?: string
  changeBillNo?: string
  changeCount?: number
  itemId: string
  unitId: string
  qty: string
  price: string
  taxRate: string
  priceWithTax: string
  discountRate: string
  priceSource?: string
  floorPrice?: string
  belowFloor?: boolean
  expectedDate: string
  warehouseId?: string
  srcType?: string
  srcId?: string | null
  srcLineId?: string | null
  remark: string
}

const drawerVisible = ref(false)
const drawerLoading = ref(false)
const drawerMode = ref<'create' | 'edit' | 'view'>('create')
const saving = ref(false)
const editingId = ref('')
const currentOrder = ref<SalOrder | null>(null)
const orderChanges = ref<SalOrderChange[]>([])

const form = reactive({
  billDate: todayStr(),
  customerId: '',
  ownerId: '',
  deptId: '',
  warehouseId: '',
  currencyCode: 'CNY',
  exchangeRate: '1',
  taxIncluded: true,
  paymentTermId: '',
  expectedDate: addDaysStr(7),
  planTrackNo: '',
  remark: '',
  items: [] as FormLine[],
})

const headerTabs: DocTabItem[] = [
  { name: 'finance', label: '财务与币种' },
  { name: 'extra', label: '备注与状态信息' },
]

const bodyTabs = computed<DocTabItem[]>(() => {
  if (drawerMode.value === 'create' || !currentOrder.value) return []
  const tabs: DocTabItem[] = []
  if (canViewMargin.value) tabs.push({ name: 'variance', label: '预估 vs 实际毛利' })
  tabs.push({ name: 'changes', label: '变更记录', badge: orderChanges.value.length || undefined })
  return tabs
})

const changeStatusMeta = computed(() => {
  if (!orderChanges.value.length) return { label: '', type: 'info' as const }
  const pending = orderChanges.value.find((c) => c.docStatus === 'pending' || c.docStatus === 'draft')
  const approvedCount = orderChanges.value.filter((c) => c.docStatus === 'approved').length
  if (pending) {
    return {
      label: pending.docStatus === 'pending' ? '变更审批中' : '有草稿变更',
      type: 'warning' as const,
    }
  }
  if (approvedCount > 0) return { label: `已变更 ${approvedCount} 次`, type: 'warning' as const }
  return { label: '', type: 'info' as const }
})

const execStatusMeta = computed(() => {
  if (!currentOrder.value) return { label: '', tagType: 'info' as const }
  const m = metaOf(EXEC_STATUS_OPTIONS, currentOrder.value.execStatus)
  return { label: `出库：${m.label}`, tagType: m.type || ('info' as const) }
})

function canContinueOrder(order?: SalOrder | null): boolean {
  return Boolean(order && order.docStatus === 'approved' && !order.closed && order.execStatus !== 'done')
}

function canPushOutbound(order?: SalOrder | null): boolean {
  return Boolean(order && order.docStatus === 'approved' && !order.closed && Number(order.remainQty || 0) > 0)
}

type RowActionKey =
  | 'edit'
  | 'submit'
  | 'audit'
  | 'push'
  | 'change'
  | 'unaudit'
  | 'close'
  | 'reopen'
  | 'trace'
  | 'delete'

interface RowActionItem {
  key: RowActionKey
  label: string
  type?: 'primary' | 'success' | 'warning' | 'danger' | 'info'
  danger?: boolean
  divided?: boolean
}

function getRowActionLayout(row: SalOrder): {
  primary: RowActionItem | null
  inlineExtra: RowActionItem | null
  more: RowActionItem[]
} {
  const candidates: RowActionItem[] = []
  if (row.docStatus === 'draft' && hasPerm('sal:order:edit')) {
    candidates.push({ key: 'edit', label: '编辑', type: 'primary' })
  }
  if ((row.docStatus === 'draft' || row.docStatus === 'rejected') && hasPerm('sal:order:submit')) {
    candidates.push({ key: 'submit', label: '提交审批', type: 'primary' })
  }
  if ((row.docStatus === 'draft' || row.docStatus === 'rejected') && hasPerm('sal:order:audit')) {
    candidates.push({ key: 'audit', label: '直审', type: 'success' })
  }
  if (canPushOutbound(row) && hasPerm('sal:order:push')) {
    candidates.push({ key: 'push', label: '下推出库', type: 'primary' })
  }
  if (canContinueOrder(row) && hasPerm('sal:order_change:add')) {
    candidates.push({ key: 'change', label: '发起变更', type: 'warning' })
  }
  if (row.docStatus === 'approved' && row.execStatus === 'none' && hasPerm('sal:order:unaudit')) {
    candidates.push({ key: 'unaudit', label: '反审核', type: 'warning' })
  }
  if (canContinueOrder(row) && hasPerm('sal:order:close')) {
    candidates.push({ key: 'close', label: '关闭', type: 'info' })
  }
  if (row.closed && hasPerm('sal:order:close')) {
    candidates.push({ key: 'reopen', label: '反关闭', type: 'primary' })
  }
  candidates.push({ key: 'trace', label: '追溯', type: 'primary' })
  if (row.docStatus === 'draft' && hasPerm('sal:order:remove')) {
    candidates.push({ key: 'delete', label: '删除', type: 'danger', danger: true, divided: true })
  }

  // 主操作按流转优先级择一外露，其余次要操作超过 1 项时收进「更多」下拉
  const primaryOrder: RowActionKey[] = ['edit', 'submit', 'push', 'reopen']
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

function rowActionsOf(row: SalOrder) {
  return rowActionMap.value.get(row.id) ?? getRowActionLayout(row)
}

const actionColWidth = useRowActionColWidth(rows, rowActionsOf)

function triggerRowAction(row: SalOrder, key: RowActionKey) {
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
    case 'push':
      openPushOutbound(row)
      break
    case 'change':
      goOrderChange(row)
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

function handleMoreCommand(row: SalOrder, cmd: string | number | Record<string, unknown>) {
  triggerRowAction(row, cmd as RowActionKey)
}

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
    expectedDate: form.expectedDate || addDaysStr(7),
    remark: '',
  }
}

function openCreate() {
  drawerMode.value = 'create'
  editingId.value = ''
  currentOrder.value = null
  orderChanges.value = []
  sourceQuoteNo.value = ''
  Object.assign(form, {
    billDate: todayStr(),
    customerId: '',
    ownerId: authStore.user?.id || '',
    deptId: '',
    warehouseId: pickSalesWarehouse(warehouses.value)?.id || '',
    currencyCode: 'CNY',
    exchangeRate: '1',
    taxIncluded: true,
    paymentTermId: '',
    expectedDate: addDaysStr(7),
    planTrackNo: '',
    remark: '',
    items: [emptyLine()],
  })
  resetStockMap()
  drawerVisible.value = true
}

async function openDetail(row: SalOrder, mode: 'edit' | 'view') {
  drawerMode.value = mode
  editingId.value = row.id
  drawerVisible.value = true
  drawerLoading.value = true
  try {
    const [detail, chgRes] = await Promise.all([
      getOrder(row.id),
      listOrderChanges({ orderBillNo: row.billNo, page: 1, pageSize: 50 }).catch(() => ({ list: [] as SalOrderChange[] })),
    ])
    currentOrder.value = detail
    orderChanges.value = (chgRes.list || []).filter((c) => c.orderId === detail.id)
    sourceQuoteNo.value = ''
    if (detail.sourceQuoteId) {
      getQuotation(detail.sourceQuoteId)
        .then((q) => { if (currentOrder.value?.id === detail.id) sourceQuoteNo.value = q?.billNo || '' })
        .catch(() => {})
    }
    Object.assign(form, {
      billDate: formatDate(detail.billDate),
      customerId: detail.customerId,
      ownerId: detail.ownerId || '',
      deptId: detail.deptId || '',
      warehouseId: detail.warehouseId || '',
      currencyCode: detail.currencyCode || 'CNY',
      exchangeRate: String(detail.exchangeRate || '1'),
      taxIncluded: detail.taxIncluded,
      paymentTermId: detail.paymentTermId || '',
      expectedDate: detail.expectedDate ? formatDate(detail.expectedDate) : '',
      planTrackNo: detail.planTrackNo || '',
      remark: detail.remark || '',
      items: (detail.items || []).map((it) => ({
        id: it.id,
        changeStatus: it.changeStatus || 'none',
        changeBillNo: it.changeBillNo,
        changeCount: it.changeCount || 0,
        itemId: it.itemId,
        unitId: it.unitId || '',
        qty: String(it.qty || '1'),
        price: String(it.price ?? '0'),
        taxRate: String(it.taxRate ?? defaultTaxRate.value),
        priceWithTax: String(it.priceWithTax ?? '0'),
        discountRate: String(it.discountRate ?? '0'),
        priceSource: it.priceSource || 'manual',
        floorPrice: it.floorPrice,
        belowFloor: it.belowFloor,
        expectedDate: it.expectedDate ? formatDate(it.expectedDate) : '',
        // 表头默认发货仓为本界面唯一仓库口径，行仓库跟随表头，避免历史行残留仓库导致查错库存
        warehouseId: detail.warehouseId || it.warehouseId || '',
        srcType: it.srcType || '',
        srcId: it.srcId || null,
        srcLineId: it.srcLineId || null,
        remark: it.remark || '',
      })),
    })
    if (!form.items.length) form.items.push(emptyLine())
    resetStockMap()
    refreshAllStocks()
  } finally {
    drawerLoading.value = false
  }
}

function onCurrencyChange(code: string) {
  const cur = currencies.value.find((c) => c.currencyCode === code)
  form.exchangeRate = cur ? String(cur.exchangeRate) : '1'
}

async function fillOrderLinePrice(line: FormLine, force = false) {
  if (!form.customerId || !line.itemId) return
  if (!force && Number(line.price || 0) !== 0 && line.priceSource === 'manual') return
  const targetItem = line.itemId
  const targetCustomer = form.customerId
  try {
    const hit = await lookupSalesPrice({ customerId: targetCustomer, itemId: targetItem, qty: line.qty || '1' })
    if (line.itemId !== targetItem || form.customerId !== targetCustomer) return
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

function onCustomerChange() {
  for (const line of form.items) {
    if (!line.itemId) continue
    if (Number(line.price || 0) === 0 || line.priceSource !== 'manual') {
      void fillOrderLinePrice(line, true)
    }
  }
}

function onItemChange(line: FormLine) {
  void refreshLineStock(line)
  const info = itemMap.value.get(line.itemId)
  if (!info) return
  line.unitId = info.baseUnitId || ''
  if (Number(line.price || 0) === 0 && Number(line.priceWithTax || 0) === 0) {
    line.priceSource = 'manual'
    void fillOrderLinePrice(line, true)
  }
}

// ==================== 可用库存自动带出（只读查询 inv 库存核心） ====================

interface LineStockState {
  loading: boolean
  data?: SalOrderStock
  error?: string
}

const stockMap = reactive<Record<string, LineStockState>>({})
const canViewStockDetail = computed(() => hasPerm('inv:stock:list'))

function lineWarehouseId(line: FormLine): string {
  return line.warehouseId || form.warehouseId || ''
}

function stockKeyOf(line: FormLine): string {
  const wh = lineWarehouseId(line)
  if (!wh || !line.itemId) return ''
  return `${wh}:${line.itemId}`
}

function lineStock(line: FormLine): LineStockState | undefined {
  const key = stockKeyOf(line)
  return key ? stockMap[key] : undefined
}

function resetStockMap() {
  for (const k of Object.keys(stockMap)) delete stockMap[k]
}

async function refreshLineStock(line: FormLine, force = false) {
  const key = stockKeyOf(line)
  if (!key) return
  const cached = stockMap[key]
  if (cached && (cached.loading || (cached.data && !force))) return
  const warehouseId = lineWarehouseId(line)
  const itemId = line.itemId
  stockMap[key] = { loading: true }
  try {
    const data = await lookupOrderStock({ itemId, warehouseId })
    stockMap[key] = { loading: false, data }
  } catch (e: any) {
    stockMap[key] = { loading: false, error: e?.message || '库存查询失败' }
  }
}

function refreshAllStocks(force = false) {
  for (const line of form.items) void refreshLineStock(line, force)
}

// 表头默认发货仓变更时同步所有行仓库并强制刷新可用量
function onWarehouseChange() {
  for (const line of form.items) line.warehouseId = form.warehouseId || ''
  refreshAllStocks(true)
}

function warehouseNameOf(id?: string | null): string {
  if (!id) return '-'
  return warehouses.value.find((w) => w.id === id)?.whName || '-'
}

function itemInfoOf(itemId?: string): MdmItem | undefined {
  return itemId ? itemMap.value.get(itemId) : undefined
}

function itemSubLabel(itemId?: string): string {
  const info = itemInfoOf(itemId)
  if (!info) return ''
  return [info.spec, info.baseUnitName].filter(Boolean).join(' · ')
}

function priceSourceDisplay(row: FormLine): { label: string; tip: string } {
  const src = row.priceSource || 'manual'
  const meta = metaOf(PRICE_SOURCE_OPTIONS, src)
  if (src === 'ref_price') {
    const ref = Number(itemInfoOf(row.itemId)?.refSalPrice || 0)
    return {
      label: ref > 0 ? `${meta.label}（含税 ${formatPrice(ref)}）` : meta.label,
      tip: ref > 0
        ? `取自物料档案销售参考价（含税 ${formatPrice(ref)}），按默认税率换算未税价`
        : '取自物料档案销售参考价',
    }
  }
  const tips: Record<string, string> = {
    customer_price_list: '按客户专属价目表有效期内匹配的单价',
    level_price_list: '按客户等级价目表有效期内匹配的单价',
    history_so: '取该客户最近一张已审核销售订单的同物料成交价',
    manual: '人工录入价格（手工改价后自动标记）',
  }
  return { label: meta.label, tip: tips[src] || meta.label }
}

function lineShortageQty(line: FormLine): number {
  const stock = lineStock(line)?.data
  if (!stock) return 0
  const avail = Number(stock.availableQty || 0)
  const qty = Number(line.qty || 0)
  return qty > avail ? qty - avail : 0
}

function openStockPage(line?: FormLine) {
  const wh = line ? lineWarehouseId(line) : form.warehouseId
  const query: Record<string, string> = {}
  if (wh) query.warehouseId = wh
  if (line?.itemId) query.itemId = line.itemId
  router.push({ path: '/inv/stock', query })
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

const totalQty = computed(() => form.items.reduce((acc, l) => acc + (Number(l.qty) || 0), 0))

const totalBarItems = computed<DocTotalItem[]>(() => {
  const arr: DocTotalItem[] = [
    { label: '明细行数', value: form.items.length },
    { label: '总数量', value: formatQty(totalQty.value) },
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
    ElMessage.warning('请至少录入一条有效销售明细')
    return
  }
  saving.value = true
  try {
    const payload = {
      billDate: `${form.billDate}T00:00:00Z`,
      customerId: form.customerId,
      ownerId: form.ownerId || null,
      deptId: form.deptId || null,
      warehouseId: form.warehouseId || null,
      currencyCode: form.currencyCode,
      exchangeRate: form.exchangeRate || '1',
      taxIncluded: form.taxIncluded,
      paymentTermId: form.paymentTermId || null,
      expectedDate: form.expectedDate ? `${form.expectedDate}T00:00:00Z` : null,
      planTrackNo: form.planTrackNo,
      remark: form.remark,
      items: validLines.map((l) => ({
        itemId: l.itemId,
        unitId: l.unitId || undefined,
        qty: l.qty,
        price: l.price || '0',
        taxRate: l.taxRate || '0',
        priceWithTax: l.priceWithTax || '0',
        discountRate: l.discountRate || '0',
        priceSource: l.priceSource || undefined,
        expectedDate: l.expectedDate ? `${l.expectedDate}T00:00:00Z` : null,
        warehouseId: form.warehouseId || l.warehouseId || null,
        srcType: l.srcType || undefined,
        srcId: l.srcId || null,
        srcLineId: l.srcLineId || null,
        remark: l.remark,
      })),
    }
    if (drawerMode.value === 'create') {
      await createOrder(payload)
      ElMessage.success('销售订单创建成功')
    } else {
      await updateOrder(editingId.value, payload)
      ElMessage.success('销售订单已更新')
    }
    drawerVisible.value = false
    refresh()
  } finally {
    saving.value = false
  }
}

async function reloadCurrentIfOpen(id: string) {
  if (drawerVisible.value && currentOrder.value?.id === id) {
    await openDetail(currentOrder.value, 'view')
  }
}

async function handleSubmit(row: SalOrder) {
  await ElMessageBox.confirm(
    `确认提交销售订单「${row.billNo}」审批？提交后将按审批流规则流转给对应审批人。`,
    '提交审批',
  )
  const res = await submitOrder(row.id)
  ElMessage.success(res.docStatus === 'pending' ? '已提交审批，等待审批人处理' : '无审批流，已直接审核通过')
  refresh()
  await reloadCurrentIfOpen(row.id)
}

async function handleAudit(row: SalOrder) {
  await ElMessageBox.confirm(`确认直接审核销售订单「${row.billNo}」？审核后将按参数执行库存锁库。`, '审核确认')
  await auditOrder(row.id)
  ElMessage.success('审核成功')
  refresh()
  await reloadCurrentIfOpen(row.id)
}

async function handleUnaudit(row: SalOrder) {
  await ElMessageBox.confirm(`确认反审核销售订单「${row.billNo}」？反审核将释放全部锁库。`, '反审核确认')
  await unauditOrder(row.id)
  ElMessage.success('已反审核')
  refresh()
  await reloadCurrentIfOpen(row.id)
}

async function handleClose(row: SalOrder) {
  const { value } = await ElMessageBox.prompt('请输入关闭原因（选填）', `关闭销售订单 ${row.billNo}`, {
    inputPlaceholder: '例如：客户取消剩余交货',
  })
  await closeOrder(row.id, value || '')
  ElMessage.success('订单已关闭')
  refresh()
  await reloadCurrentIfOpen(row.id)
}

async function handleReopen(row: SalOrder) {
  await reopenOrder(row.id)
  ElMessage.success('订单已重新打开')
  refresh()
  await reloadCurrentIfOpen(row.id)
}

async function handleDelete(row: SalOrder) {
  await ElMessageBox.confirm(`确认删除草稿销售订单「${row.billNo}」？`, '删除确认', { type: 'warning' })
  await deleteOrder(row.id)
  ElMessage.success('已删除')
  if (drawerVisible.value && currentOrder.value?.id === row.id) drawerVisible.value = false
  refresh()
}

// ==================== 下推销售出库单 ====================

const pushDialogVisible = ref(false)
const pushOrderRow = ref<SalOrder | null>(null)
const pushForm = reactive({ warehouseId: '', billDate: todayStr(), remark: '' })
const pushing = ref(false)

function openPushOutbound(row: SalOrder) {
  pushOrderRow.value = row
  pushForm.warehouseId = row.warehouseId || pickSalesWarehouse(warehouses.value)?.id || ''
  pushForm.billDate = todayStr()
  pushForm.remark = `由销售订单 ${row.billNo} 下推出库`
  pushDialogVisible.value = true
}

async function confirmPushOutbound() {
  if (!pushOrderRow.value) return
  if (!pushForm.warehouseId) {
    ElMessage.warning('请选择发货仓库')
    return
  }
  pushing.value = true
  try {
    const ob = await pushOrderToOutbound(pushOrderRow.value.id, pushForm.warehouseId)
    ElMessage.success(`已生成销售出库单草稿：${ob.billNo}`)
    pushDialogVisible.value = false
    refresh()
    await reloadCurrentIfOpen(pushOrderRow.value.id)
  } finally {
    pushing.value = false
  }
}

// ==================== 历史售价弹窗 ====================

const historyVisible = ref(false)
const historyList = ref<SalHistoryPriceItem[]>([])
async function openHistoryPrice(line: FormLine) {
  if (!form.customerId || !line.itemId) {
    ElMessage.warning('请先选择客户与物料')
    return
  }
  historyList.value = await getHistoryPrices({ customerId: form.customerId, itemId: line.itemId, limit: 20 })
  historyVisible.value = true
}

// ==================== 行级变更状态（下钻变更明细） ====================

function changeTypeLabel(t?: string): string {
  if (t === 'add') return '新增'
  if (t === 'cancel') return '取消'
  if (t === 'modify') return '变更'
  return '原始'
}

function changeTypeTag(t?: string): 'success' | 'warning' | 'danger' | 'info' {
  if (t === 'add') return 'success'
  if (t === 'cancel') return 'danger'
  if (t === 'modify') return 'warning'
  return 'info'
}

const lineChangeVisible = ref(false)
const lineChangeLineId = ref('')
const lineChangeLabel = ref('')

function openLineChange(line: FormLine) {
  if (!line.id) return
  const info = itemMap.value.get(line.itemId)
  lineChangeLineId.value = line.id
  lineChangeLabel.value = info ? `${info.itemCode} ${info.itemName}` : ''
  lineChangeVisible.value = true
}

// ==================== 追溯与导入导出 ====================

const traceVisible = ref(false)
const traceBillId = ref('')
function openTrace(row: SalOrder) {
  traceBillId.value = row.id
  traceVisible.value = true
}

function goOrderChange(row: SalOrder) {
  router.push({ path: '/sal/order-change', query: { orderId: row.id } })
}

function viewChangeBill(chg: SalOrderChange) {
  drawerVisible.value = false
  router.push({ path: '/sal/order-change', query: { billNo: chg.billNo } })
}

const importVisible = ref(false)
async function handleExport() {
  await exportProvider('sal.order', { docStatus: query.docStatus || '' })
  ElMessage.success('导出任务已完成')
}
const allOrderListColumns: ColumnDef[] = [
  { key: 'billNo', label: '订单号', locked: true },
  { key: 'billDate', label: '订单日期' },
  { key: 'customerName', label: '客户' },
  { key: 'deptName', label: '销售部门' },
  { key: 'warehouseName', label: '发货仓' },
  { key: 'currencyCode', label: '币种' },
  { key: 'totalQty', label: '总数量' },
  { key: 'totalAmountWithTax', label: '含税总额' },
  { key: 'profit', label: '预估 / 实际毛利' },
  { key: 'risk', label: '风控' },
  { key: 'docStatus', label: '审批状态' },
  { key: 'execStatus', label: '出库进度' },
  { key: 'changed', label: '变更' },
]

const listColumnDefs = computed<ColumnDef[]>(() =>
  allOrderListColumns.filter((c) => {
    if (c.key === 'totalAmountWithTax' && !canViewSalPrice.value) return false
    if (c.key === 'profit' && !canViewMargin.value) return false
    return true
  }),
)

const {
  visibleKeys: listVisibleKeys,
  isVisible: isListColVisible,
  resetColumns: resetListColumns,
} = useColumnConfig('sal.order.list', allOrderListColumns)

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
        <el-form-item label="订单号">
          <el-input v-model="query.billNo" placeholder="SO..." clearable style="width: 170px" @keyup.enter="search" />
        </el-form-item>
        <el-form-item label="客户">
          <el-select v-model="query.customerId" placeholder="全部客户" clearable filterable style="width: 180px">
            <el-option v-for="c in customers" :key="c.id" :label="c.customerName" :value="c.id" />
          </el-select>
        </el-form-item>
        <el-form-item label="销售部门">
          <el-select v-model="query.deptId" placeholder="全部部门" clearable filterable style="width: 145px">
            <el-option v-for="d in orgDepts" :key="d.id" :label="d.name" :value="d.id" />
          </el-select>
        </el-form-item>
        <el-form-item label="销售员">
          <el-select v-model="query.ownerId" placeholder="全部销售员" clearable filterable style="width: 145px">
            <el-option v-for="u in orgUsers" :key="u.id" :label="u.nickname || u.username" :value="u.id" />
          </el-select>
        </el-form-item>
        <el-form-item label="审批状态">
          <el-select v-model="query.docStatus" placeholder="全部" clearable style="width: 120px">
            <el-option v-for="o in DOC_STATUS_OPTIONS" :key="o.value" :label="o.label" :value="o.value" />
          </el-select>
        </el-form-item>
        <el-form-item label="执行状态">
          <el-select v-model="query.execStatus" placeholder="全部" clearable style="width: 120px">
            <el-option v-for="o in EXEC_STATUS_OPTIONS" :key="o.value" :label="o.label" :value="o.value" />
          </el-select>
        </el-form-item>
        <el-form-item>
          <el-button type="primary" :icon="Search" @click="search">查询</el-button>
          <el-button :icon="Refresh" @click="reset">重置</el-button>
        </el-form-item>
      </el-form>
    </template>

    <template #toolbar>
      <el-button v-perm="'sal:order:add'" type="primary" :icon="Plus" @click="openCreate">新建销售订单</el-button>
      <el-button v-perm="'sal:order:import'" :icon="Upload" @click="importVisible = true">导入</el-button>
      <el-button v-perm="'sal:order:export'" :icon="Download" @click="handleExport">导出</el-button>
    </template>

    <el-table v-loading="loading" :data="rows" height="100%" border stripe>
      <el-table-column v-if="isListColVisible('billNo')" prop="billNo" label="订单号" width="170" fixed="left">
        <template #default="{ row }">
          <el-link type="primary" @click="openDetail(row, 'view')">{{ row.billNo }}</el-link>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('billDate')" label="订单日期" width="110">
        <template #default="{ row }">{{ formatDate(row.billDate) }}</template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('customerName')" prop="customerName" label="客户" min-width="160" show-overflow-tooltip />
      <el-table-column v-if="isListColVisible('deptName')" prop="deptName" label="销售部门" min-width="120" show-overflow-tooltip>
        <template #default="{ row }">{{ row.deptName || '-' }}</template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('warehouseName')" prop="warehouseName" label="发货仓" min-width="120" show-overflow-tooltip>
        <template #default="{ row }">{{ row.warehouseName || '-' }}</template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('currencyCode')" prop="currencyCode" label="币种" width="70" align="center" />
      <el-table-column v-if="isListColVisible('totalQty')" label="总数量" width="95" align="right">
        <template #default="{ row }">{{ formatQty(row.totalQty) }}</template>
      </el-table-column>
      <el-table-column v-if="canViewSalPrice && isListColVisible('totalAmountWithTax')" label="含税总额" width="135" align="right">
        <template #default="{ row }">
          <span class="font-medium tabular-nums">¥{{ formatMoney(row.totalAmountWithTax) }}</span>
        </template>
      </el-table-column>
      <el-table-column v-if="canViewMargin && isListColVisible('profit')" label="预估 / 实际毛利" width="185" align="right">
        <template #default="{ row }">
          <div class="tabular-nums">预: ¥{{ formatMoney(row.estProfit) }} ({{ Number(row.estMarginRate || 0).toFixed(1) }}%)</div>
          <div class="text-xs tabular-nums text-emerald-700">实: ¥{{ formatMoney(row.actualNetProfit) }}</div>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('risk')" label="风控" width="150">
        <template #default="{ row }">
          <el-tag v-if="row.creditExceeded" type="danger" size="small" class="mr-1">超信用</el-tag>
          <el-tag v-if="row.belowFloorPrice" type="danger" size="small" class="mr-1">破底价</el-tag>
          <el-tag v-if="row.lowMargin" type="warning" size="small" class="mr-1">低毛利</el-tag>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('docStatus')" label="审批状态" width="95" align="center">
        <template #default="{ row }">
          <el-tag :type="metaOf(DOC_STATUS_OPTIONS, row.docStatus).type" size="small">
            {{ metaOf(DOC_STATUS_OPTIONS, row.docStatus).label }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('execStatus')" label="出库进度" width="95" align="center">
        <template #default="{ row }">
          <el-tag v-if="row.closed" type="info" size="small">已关闭</el-tag>
          <el-tag v-else :type="metaOf(EXEC_STATUS_OPTIONS, row.execStatus).type" size="small">
            {{ metaOf(EXEC_STATUS_OPTIONS, row.execStatus).label }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('changed')" label="变更" width="95" align="center">
        <template #default="{ row }">
          <el-tooltip v-if="row.changed" :content="`最近变更单：${row.lastChangeBillNo || '-'}`" placement="top">
            <el-tag type="warning" size="small">已变更</el-tag>
          </el-tooltip>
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
      <DocFormDrawer
      v-model="drawerVisible"
      title="销售订单"
      :mode="drawerMode"
      :loading="drawerLoading"
      bill-type="sal_order"
      :bill-id="currentOrder?.id || ''"
      :bill-no="currentOrder?.billNo || ''"
      :doc-status="currentOrder?.docStatus || ''"
      :exec-label="currentOrder ? execStatusMeta.label : ''"
      :exec-tag-type="execStatusMeta.tagType"
      :change-label="changeStatusMeta.label"
      :change-tag-type="changeStatusMeta.type"
      :closed="Boolean(currentOrder?.closed)"
      :header-tabs="headerTabs"
      :header-tabs-default-open="true"
      :body-tabs="bodyTabs"
      :totals="totalBarItems"
      :audit-doc="currentOrder"
      size="92%"
    >
      <template #toolbar>
        <template v-if="drawerMode !== 'view'">
          <el-button size="small" type="primary" :loading="saving" @click="handleSave">保存</el-button>
        </template>
        <template v-else-if="currentOrder">
          <el-button v-if="currentOrder.docStatus === 'draft'" v-perm="'sal:order:edit'" size="small" type="primary" plain @click="drawerMode = 'edit'">编辑</el-button>
          <el-button
            v-if="currentOrder.docStatus === 'draft' || currentOrder.docStatus === 'rejected'"
            v-perm="'sal:order:submit'"
            size="small"
            type="primary"
            @click="handleSubmit(currentOrder)"
          >
            提交审批
          </el-button>
          <el-button
            v-if="currentOrder.docStatus === 'draft' || currentOrder.docStatus === 'rejected'"
            v-perm="'sal:order:audit'"
            size="small"
            type="success"
            @click="handleAudit(currentOrder)"
          >
            直审
          </el-button>
          <el-button v-if="canPushOutbound(currentOrder)" v-perm="'sal:order:push'" size="small" type="primary" @click="openPushOutbound(currentOrder)">
            下推出库
          </el-button>
          <el-button
            v-if="canContinueOrder(currentOrder)"
            v-perm="'sal:order_change:add'"
            size="small"
            type="warning"
            @click="drawerVisible = false; goOrderChange(currentOrder)"
          >
            发起变更
          </el-button>
          <el-button
            v-if="currentOrder.docStatus === 'approved' && currentOrder.execStatus === 'none'"
            v-perm="'sal:order:unaudit'"
            size="small"
            type="warning"
            plain
            @click="handleUnaudit(currentOrder)"
          >
            反审核
          </el-button>
          <el-button v-if="canContinueOrder(currentOrder)" v-perm="'sal:order:close'" size="small" type="info" plain @click="handleClose(currentOrder)">
            关闭订单
          </el-button>
          <el-button v-if="currentOrder.closed" v-perm="'sal:order:close'" size="small" type="primary" plain @click="handleReopen(currentOrder)">
            反关闭
          </el-button>
          <el-button v-if="currentOrder.docStatus === 'draft'" v-perm="'sal:order:remove'" size="small" type="danger" plain @click="handleDelete(currentOrder)">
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
            <el-form-item label="订单日期">
              <el-date-picker v-model="form.billDate" type="date" value-format="YYYY-MM-DD" style="width: 100%" />
            </el-form-item>
            <el-form-item label="默认发货仓">
              <el-select v-model="form.warehouseId" filterable clearable placeholder="选择仓库" style="width: 100%" @change="onWarehouseChange">
                <el-option v-for="w in warehouses" :key="w.id" :label="w.whName" :value="w.id" />
              </el-select>
            </el-form-item>
            <el-form-item label="承诺交期">
              <el-date-picker v-model="form.expectedDate" type="date" value-format="YYYY-MM-DD" style="width: 100%" />
            </el-form-item>
          </div>
          <div class="mt-0.5 border-t border-dashed border-gray-100 pt-3">
            <div class="mb-2 text-xs font-medium text-gray-500">销售归属与客户承诺信息</div>
            <div class="grid grid-cols-1 gap-x-4 md:grid-cols-4">
              <el-form-item label="销售部门">
                <el-select v-model="form.deptId" filterable clearable placeholder="选择销售部门" style="width: 100%">
                  <el-option v-for="d in orgDepts" :key="d.id" :label="d.name" :value="d.id" />
                </el-select>
              </el-form-item>
              <el-form-item label="销售员">
                <el-select v-model="form.ownerId" filterable clearable placeholder="默认当前用户" style="width: 100%">
                  <el-option
                    v-for="u in orgUsers"
                    :key="u.id"
                    :label="`${u.nickname || u.username}${u.deptName ? '（' + u.deptName + '）' : ''}`"
                    :value="u.id"
                  />
                </el-select>
              </el-form-item>
              <el-form-item label="计划跟踪号">
                <el-input v-model="form.planTrackNo" placeholder="留空按订单号跟踪" />
              </el-form-item>
              <el-form-item label="来源报价单">
                <span v-if="currentOrder?.sourceQuoteId" class="text-xs text-gray-600">
                  {{ sourceQuoteNo || currentOrder.sourceQuoteId }}
                </span>
                <span v-else class="text-xs text-gray-400">手工建单</span>
              </el-form-item>
            </div>
          </div>
        </el-form>
      </template>

      <template #header-tab-finance>
        <el-form :model="form" label-width="86px" size="small" :disabled="drawerMode === 'view'">
          <div class="grid grid-cols-1 gap-x-4 md:grid-cols-4">
            <el-form-item label="币种">
              <el-select v-model="form.currencyCode" style="width: 100%" @change="onCurrencyChange">
                <el-option v-for="c in currencies" :key="c.currencyCode" :label="`${c.currencyCode} ${c.currencyName}`" :value="c.currencyCode" />
                <el-option v-if="!currencies.length" label="CNY 人民币" value="CNY" />
              </el-select>
            </el-form-item>
            <el-form-item label="汇率">
              <el-input v-model="form.exchangeRate" />
            </el-form-item>
            <el-form-item label="计价口径">
              <el-switch v-model="form.taxIncluded" active-text="含税" inactive-text="未税" />
            </el-form-item>
            <el-form-item label="付款条件">
              <el-select v-model="form.paymentTermId" clearable filterable placeholder="选择付款条件" style="width: 100%">
                <el-option
                  v-for="pt in paymentTerms"
                  :key="pt.id"
                  :label="`${pt.termCode} ${pt.termName}${pt.creditDays ? '（账期 ' + pt.creditDays + ' 天）' : ''}`"
                  :value="pt.id"
                />
              </el-select>
            </el-form-item>
            <el-form-item label="风控标记">
              <el-tag v-if="currentOrder?.creditExceeded" type="danger" size="small" class="mr-1">超信用</el-tag>
              <el-tag v-if="currentOrder?.belowFloorPrice" type="danger" size="small" class="mr-1">破底价</el-tag>
              <el-tag v-if="currentOrder?.lowMargin" type="warning" size="small" class="mr-1">低毛利</el-tag>
              <el-tag v-if="currentOrder?.reserved" type="success" size="small">已锁库</el-tag>
              <span v-if="!currentOrder" class="text-xs text-gray-400">保存后生效</span>
            </el-form-item>
          </div>
        </el-form>
      </template>

      <template #header-tab-extra>
        <el-form :model="form" label-width="86px" size="small" :disabled="drawerMode === 'view'">
          <div class="grid grid-cols-1 gap-x-4 md:grid-cols-3">
            <el-form-item label="来源渠道">
              <el-tag size="small" :type="metaOf(SOURCE_CHANNEL_OPTIONS, currentOrder?.sourceChannel || 'manual').type">
                {{ metaOf(SOURCE_CHANNEL_OPTIONS, currentOrder?.sourceChannel || 'manual').label }}
              </el-tag>
            </el-form-item>
            <el-form-item v-if="currentOrder?.closed" label="关闭原因" class="md:col-span-2">
              <span class="text-xs text-gray-600">{{ currentOrder.closeReason || '无' }}</span>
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
          <el-button v-if="canViewStockDetail" size="small" plain @click="openStockPage()">
            库存查询
          </el-button>
          <span class="text-xs text-gray-500">
            计价模式：{{ form.taxIncluded ? '含税单价录入' : '未税单价录入' }} · 币种 {{ form.currencyCode }}
          </span>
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
        <el-table-column label="物料" min-width="210">
          <template #default="{ row }">
            <template v-if="drawerMode === 'view'">
              <div class="text-sm">{{ itemInfoOf(row.itemId) ? `${itemInfoOf(row.itemId)!.itemCode} ${itemInfoOf(row.itemId)!.itemName}` : row.itemId }}</div>
              <div v-if="itemSubLabel(row.itemId)" class="text-xs text-gray-400">{{ itemSubLabel(row.itemId) }}</div>
            </template>
            <el-select
              v-else
              v-model="row.itemId"
              filterable
              placeholder="选择物料"
              style="width: 100%"
              @change="onItemChange(row)"
            >
              <el-option v-for="it in items" :key="it.id" :label="`${it.itemCode} ${it.itemName}`" :value="it.id" />
            </el-select>
          </template>
        </el-table-column>
        <el-table-column v-if="isColVisible('spec')" label="规格" min-width="130" show-overflow-tooltip>
          <template #default="{ row }">{{ itemInfoOf(row.itemId)?.spec || '-' }}</template>
        </el-table-column>
        <el-table-column v-if="isColVisible('unit')" label="单位" width="75" align="center">
          <template #default="{ row }">{{ itemInfoOf(row.itemId)?.baseUnitName || '-' }}</template>
        </el-table-column>
        <el-table-column label="可用库存" width="195" align="right">
          <template #default="{ row }">
            <span v-if="!row.itemId" class="text-xs text-gray-400">—</span>
            <span v-else-if="!lineWarehouseId(row)" class="text-xs text-gray-400">先选仓库</span>
            <span v-else-if="lineStock(row)?.loading" class="text-xs text-gray-400">查询中…</span>
            <div v-else-if="lineStock(row)?.data" class="flex flex-col items-end gap-0.5">
              <div class="flex items-center justify-end gap-1">
                <el-tooltip
                  placement="top"
                  :content="`现存量 ${formatQty(lineStock(row)!.data!.onHandQty)} / 已锁定 ${formatQty(lineStock(row)!.data!.reservedQty)} / 可用 ${formatQty(lineStock(row)!.data!.availableQty)} / 在途 ${formatQty(lineStock(row)!.data!.inTransitQty)}`"
                >
                  <span
                    class="tabular-nums font-medium"
                    :class="Number(lineStock(row)!.data!.availableQty) > 0 ? 'text-emerald-700' : 'text-red-600'"
                  >
                    可用 {{ formatQty(lineStock(row)!.data!.availableQty) }}
                  </span>
                </el-tooltip>
                <el-tag v-if="lineShortageQty(row) > 0" type="danger" size="small" effect="plain">
                  缺 {{ formatQty(lineShortageQty(row)) }}
                </el-tag>
                <el-button v-if="canViewStockDetail" link type="primary" size="small" @click="openStockPage(row)">明细</el-button>
              </div>
              <div class="text-[11px] leading-none text-gray-400">
                现存 {{ formatQty(lineStock(row)!.data!.onHandQty) }}
                <span v-if="Number(lineStock(row)!.data!.reservedQty) > 0"> · 已锁定 {{ formatQty(lineStock(row)!.data!.reservedQty) }}</span>
                <span v-if="Number(lineStock(row)!.data!.inTransitQty) > 0"> · 在途 {{ formatQty(lineStock(row)!.data!.inTransitQty) }}</span>
              </div>
            </div>
            <el-tooltip v-else :content="lineStock(row)?.error || '库存查询失败'">
              <span class="text-xs text-gray-400">-</span>
            </el-tooltip>
          </template>
        </el-table-column>
        <el-table-column v-if="drawerMode === 'view'" label="变更状态" width="100" align="center">
          <template #default="{ row }">
            <el-tag
              v-if="row.changeStatus && row.changeStatus !== 'none'"
              :type="changeTypeTag(row.changeStatus)"
              size="small"
              class="cursor-pointer"
              @click="openLineChange(row)"
            >
              {{ changeTypeLabel(row.changeStatus) }}
              <span v-if="(row.changeCount || 0) > 1">({{ row.changeCount }})</span>
            </el-tag>
            <span v-else class="text-gray-400">原始</span>
          </template>
        </el-table-column>
        <el-table-column label="数量" width="100" align="right">
          <template #default="{ row }">
            <el-input v-if="drawerMode !== 'view'" v-model="row.qty" size="small" />
            <span v-else class="tabular-nums font-medium">{{ formatQty(row.qty) }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="drawerMode === 'view' && isColVisible('executedQty')" label="已出库 / 待出库" width="130" align="right">
          <template #default="{ $index }">
            <span class="tabular-nums text-emerald-700">{{ formatQty(currentOrder?.items?.[$index]?.executedQty) }}</span>
            <span class="mx-1 text-gray-400">/</span>
            <span class="tabular-nums text-amber-700">
              {{ formatQty(Math.max(0, Number(currentOrder?.items?.[$index]?.qty || 0) - Number(currentOrder?.items?.[$index]?.executedQty || 0))) }}
            </span>
          </template>
        </el-table-column>
        <el-table-column v-if="drawerMode === 'view' && isColVisible('reservedQty')" label="已锁库" width="95" align="right">
          <template #default="{ $index }">
            <span class="tabular-nums text-blue-700">{{ formatQty(currentOrder?.items?.[$index]?.reservedQty) }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="isColVisible('warehouse')" label="发货仓" width="125" show-overflow-tooltip>
          <template #default="{ row }">{{ warehouseNameOf(lineWarehouseId(row)) }}</template>
        </el-table-column>
        <el-table-column v-if="isColVisible('expectedDate')" label="承诺交期" width="135">
          <template #default="{ row }">
            <el-date-picker
              v-if="drawerMode !== 'view'"
              v-model="row.expectedDate"
              type="date"
              value-format="YYYY-MM-DD"
              size="small"
              style="width: 100%"
            />
            <span v-else class="tabular-nums">{{ row.expectedDate || '-' }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="canViewSalPrice" label="底价" width="95" align="right">
          <template #default="{ row }">
            <span class="font-mono text-gray-400">{{ row.floorPrice && Number(row.floorPrice) > 0 ? formatPrice(row.floorPrice) : '-' }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="canViewSalPrice" label="价格来源" width="170" align="center">
          <template #default="{ row }">
            <el-tooltip :content="priceSourceDisplay(row).tip" placement="top">
              <span class="cursor-help text-xs text-gray-700">{{ priceSourceDisplay(row).label }}</span>
            </el-tooltip>
          </template>
        </el-table-column>
        <el-table-column v-if="canViewSalPrice && isColVisible('price')" label="未税单价" width="115" align="right">
          <template #default="{ row, $index }">
            <el-input
              v-if="!form.taxIncluded && drawerMode !== 'view'"
              v-model="row.price"
              size="small"
              @input="row.priceSource = 'manual'"
            />
            <span v-else class="tabular-nums">{{ formatPrice(localPricing?.lines[$index]?.price ?? row.price) }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="canViewSalPrice && isColVisible('priceWithTax')" label="含税单价" width="115" align="right">
          <template #default="{ row, $index }">
            <el-input
              v-if="form.taxIncluded && drawerMode !== 'view'"
              v-model="row.priceWithTax"
              size="small"
              @input="row.priceSource = 'manual'"
            />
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
          <template #default="{ $index }">
            <span class="tabular-nums">{{ formatMoney(localPricing?.lines[$index]?.amount) }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="canViewSalPrice && isColVisible('taxAmount')" label="税额" width="95" align="right">
          <template #default="{ $index }">
            <span class="tabular-nums text-gray-500">{{ formatMoney(localPricing?.lines[$index]?.taxAmount) }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="canViewSalPrice && isColVisible('amountWithTax')" label="含税金额" width="115" align="right">
          <template #default="{ $index }">
            <span class="font-medium tabular-nums">{{ formatMoney(localPricing?.lines[$index]?.amountWithTax) }}</span>
          </template>
        </el-table-column>
        <el-table-column label="历史价" width="72" align="center">
          <template #default="{ row }">
            <el-button link type="primary" size="small" @click="openHistoryPrice(row)">查询</el-button>
          </template>
        </el-table-column>
        <el-table-column v-if="isColVisible('remark')" label="行备注" min-width="130">
          <template #default="{ row }">
            <el-input v-if="drawerMode !== 'view'" v-model="row.remark" size="small" placeholder="备注" />
            <span v-else>{{ row.remark || '-' }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="drawerMode !== 'view'" label="" width="55" align="center" fixed="right">
          <template #default="{ $index }">
            <el-button link type="danger" :disabled="form.items.length <= 1" @click="form.items.splice($index, 1)">删</el-button>
          </template>
        </el-table-column>
      </el-table>

      <template #body-tab-variance>
        <div v-if="currentOrder" class="grid grid-cols-2 gap-4 rounded-lg border border-gray-100 bg-gray-50 p-4 text-sm md:grid-cols-4">
          <div>
            <div class="text-xs text-gray-500">预估收入(未税)</div>
            <div class="mt-1 text-base font-bold tabular-nums">¥{{ formatMoney(currentOrder.estRevenue) }}</div>
          </div>
          <div>
            <div class="text-xs text-gray-500">预估成本 / 预估毛利</div>
            <div class="mt-1 text-base font-semibold tabular-nums text-blue-700">
              ¥{{ formatMoney(currentOrder.estCost) }} / ¥{{ formatMoney(currentOrder.estProfit) }}
            </div>
            <div class="text-xs text-gray-400">毛利率 {{ Number(currentOrder.estMarginRate || 0).toFixed(2) }}%</div>
          </div>
          <div>
            <div class="text-xs text-gray-500">实际净收入 / 实际成本</div>
            <div class="mt-1 text-base font-semibold tabular-nums text-amber-700">
              ¥{{ formatMoney(currentOrder.actualNetRevenue) }} / ¥{{ formatMoney(currentOrder.actualNetCost) }}
            </div>
          </div>
          <div>
            <div class="text-xs text-gray-500">实际净毛利 / 较预估偏差</div>
            <div class="mt-1 text-base font-bold tabular-nums text-emerald-700">
              ¥{{ formatMoney(currentOrder.actualNetProfit) }}
              <span class="ml-1 text-xs">({{ Number(currentOrder.profitVariance || 0) >= 0 ? '+' : '' }}{{ formatMoney(currentOrder.profitVariance) }})</span>
            </div>
          </div>
        </div>
      </template>

      <template #body-tab-changes>
        <div class="mb-2 flex items-center justify-between">
          <span class="text-xs text-gray-500">共关联 {{ orderChanges.length }} 张销售订单变更单</span>
          <el-button
            v-if="canContinueOrder(currentOrder)"
            v-perm="'sal:order_change:add'"
            size="small"
            type="warning"
            plain
            @click="drawerVisible = false; goOrderChange(currentOrder!)"
          >
            + 发起新变更
          </el-button>
        </div>
        <el-empty v-if="!orderChanges.length" description="本订单暂无变更记录" :image-size="60" />
        <el-table v-else :data="orderChanges" border size="small">
          <el-table-column prop="changeSeq" label="次序" width="75" align="center">
            <template #default="{ row }">第 {{ row.changeSeq }} 次</template>
          </el-table-column>
          <el-table-column prop="billNo" label="变更单号" width="165">
            <template #default="{ row }">
              <el-link type="primary" @click="viewChangeBill(row)">{{ row.billNo }}</el-link>
            </template>
          </el-table-column>
          <el-table-column label="变更日期" width="105">
            <template #default="{ row }">{{ formatDate(row.billDate) }}</template>
          </el-table-column>
          <el-table-column label="数量变化" width="150" align="right">
            <template #default="{ row }">
              <span class="tabular-nums">{{ formatQty(row.oldTotalQty) }} → {{ formatQty(row.newTotalQty) }}</span>
            </template>
          </el-table-column>
          <el-table-column v-if="canViewSalPrice" label="含税总额变化" width="190" align="right">
            <template #default="{ row }">
              <span class="tabular-nums">¥{{ formatMoney(row.oldAmountWithTax) }} → ¥{{ formatMoney(row.newAmountWithTax) }}</span>
            </template>
          </el-table-column>
          <el-table-column prop="changeReason" label="变更原因" min-width="150" show-overflow-tooltip />
          <el-table-column label="状态" width="90" align="center">
            <template #default="{ row }">
              <el-tag :type="metaOf(DOC_STATUS_OPTIONS, row.docStatus).type" size="small">
                {{ metaOf(DOC_STATUS_OPTIONS, row.docStatus).label }}
              </el-tag>
            </template>
          </el-table-column>
        </el-table>
      </template>
    </DocFormDrawer>

    <el-dialog v-model="pushDialogVisible" title="下推生成销售出库单" width="460px">
      <el-form label-width="90px">
        <el-form-item label="源销售订单">
          <el-input :model-value="pushOrderRow?.billNo" disabled />
        </el-form-item>
        <el-form-item label="发货仓库" required>
          <el-select v-model="pushForm.warehouseId" filterable style="width: 100%">
            <el-option v-for="w in warehouses" :key="w.id" :label="w.whName" :value="w.id" />
          </el-select>
        </el-form-item>
        <el-form-item label="备注">
          <el-input v-model="pushForm.remark" disabled />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="pushDialogVisible = false">取消</el-button>
        <el-button type="primary" :loading="pushing" @click="confirmPushOutbound">生成出库单草稿</el-button>
      </template>
    </el-dialog>

    <el-dialog v-model="historyVisible" title="客户近 12 个月历史成交价" width="680px">
      <el-table :data="historyList" border size="small">
        <el-table-column prop="billNo" label="订单号" width="160" />
        <el-table-column prop="billDate" label="日期" width="110" />
        <el-table-column label="数量" width="90" align="right"><template #default="{ row }">{{ formatQty(row.qty) }}</template></el-table-column>
        <el-table-column v-if="canViewSalPrice" label="未税单价" width="110" align="right"><template #default="{ row }">{{ formatPrice(row.price) }}</template></el-table-column>
        <el-table-column v-if="canViewSalPrice" label="含税单价" width="110" align="right"><template #default="{ row }">{{ formatPrice(row.priceWithTax) }}</template></el-table-column>
        <el-table-column v-if="canViewInvCost" prop="currencyCode" label="币种" width="70" />
      </el-table>
    </el-dialog>

    <DocTraceDrawer v-model="traceVisible" bill-type="sal_order" :bill-id="traceBillId" />
    <LineChangeDrawer
      v-model="lineChangeVisible"
      src-type="sal_order"
      :src-line-id="lineChangeLineId"
      :item-label="lineChangeLabel"
    />
    <ImpExpDialog v-model="importVisible" provider-key="sal.order" title="导入销售订单" @imported="refresh" />
    </template>
  </ListPageLayout>
</template>
