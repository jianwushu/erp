<script setup lang="ts">
import { hasPerm } from '@/kernel/directives/perm'
/**
 * 销售订单表单主体（新建 / 编辑共用，专属页面 edit/index.vue 使用）。
 * 通过 defineExpose 暴露 save/submit/isDirty；保存成功后 emit('saved', order) 由页面跳转回列表。
 */
import { computed, onActivated, onMounted, reactive, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import { CopyDocument, Delete, Plus, Refresh } from '@element-plus/icons-vue'
import { useAuthStore } from '@/kernel/stores/auth'
import {
  calcDocPricing,
  syncPricesOnTaxModeChange,
  TaxModeSwitch,
  DocHeaderCard,
  DocKvField,
  DocBodyCard,
  DocColumnSelector,
  DocProgressCell,
  useColumnConfig,
  useFieldPerm,
  type DocBodyTabDef,
  type DocTotalItem,
} from '@/erp-kit'
import LineChangeDrawer from '../../../components/LineChangeDrawer.vue'
import StockPickerDialog, {
  type StockPickLine,
  type StockPickQuery,
} from '../../../components/StockPickerDialog.vue'
import { listItems, unwrapList, type MdmItem } from '@/modules/mdm/api'
import {
  addDaysStr,
  createOrder,
  DOC_STATUS_OPTIONS,
  formatDate,
  formatMoney,
  formatPrice,
  formatQty,
  getHistoryPrices,
  getOrder,
  getQuotation,
  listOrderChanges,
  listOrderStockOptions,
  listSalOrgOptions,
  lookupOrderStock,
  lookupOrderStockBatch,
  lookupSalesPrice,
  metaOf,
  PRICE_SOURCE_OPTIONS,
  SOURCE_CHANNEL_OPTIONS,
  submitOrder,
  todayStr,
  updateOrder,
  type SalCurrencyOption,
  type SalCustomerOption,
  type SalHistoryPriceItem,
  type SalOrder,
  type SalOrderChange,
  type SalOrderStock,
  type SalOrgDept,
  type SalOrgUser,
  type SalPaymentTermOption,
  type SalTaxRateOption,
  type SalWarehouseOption,
} from '../../api'

const props = withDefaults(
  defineProps<{
    /** 空表示新建，否则为编辑/查看的订单 ID */
    orderId?: string
    /** 是否只读查看模式 */
    readonly?: boolean
  }>(),
  { orderId: '', readonly: false },
)

const emit = defineEmits<{
  (e: 'saved', order: SalOrder): void
  (e: 'loaded', order: SalOrder | null): void
  (e: 'loading', v: boolean): void
  (e: 'dirtyChange', dirty: boolean): void
  (e: 'sourceQuoteNo', billNo: string): void
}>()

const router = useRouter()
const authStore = useAuthStore()
const { canViewSalPrice, canViewInvCost, canViewMargin } = useFieldPerm()

const loading = ref(false)
const saving = ref(false)

const customers = ref<SalCustomerOption[]>([])
const warehouses = ref<SalWarehouseOption[]>([])
const items = ref<MdmItem[]>([])
const currencies = ref<SalCurrencyOption[]>([])
const taxRates = ref<SalTaxRateOption[]>([])
const orgUsers = ref<SalOrgUser[]>([])
const orgDepts = ref<SalOrgDept[]>([])
const paymentTerms = ref<SalPaymentTermOption[]>([])
const sourceQuoteNo = ref('')
const currentOrder = ref<SalOrder | null>(null)
const orderChanges = ref<SalOrderChange[]>([])
const activeTab = ref('items')
const lineStatusFilter = ref<'all' | 'open' | 'done' | 'changed'>('all')

const itemMap = computed(() => {
  const m = new Map<string, MdmItem>()
  for (const it of items.value) m.set(it.id, it)
  return m
})

// 销售订单默认发货仓优先选成品仓，避免误取“原料仓”
function pickSalesWarehouse(list: SalWarehouseOption[] | null | undefined): SalWarehouseOption | undefined {
  const whs = list || []
  const active = whs.filter((w) => !w.status || w.status === 'active')
  const pool = active.length ? active : whs
  const normal = pool.filter((w) => (w.whType || 'normal') === 'normal')
  const base = normal.length ? normal : pool
  const isRaw = (w: SalWarehouseOption) => /原料|raw/i.test(`${w.whName || ''}${w.whCode || ''}`)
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

const pickerWarehouses = computed(() => warehouses.value.map((w) => ({ id: w.id, whName: w.whName })))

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
  'sal_order_form_lines_v2',
  [
    { key: 'item', label: '物料编码/名称', group: '核心字段', locked: true },
    { key: 'spec', label: '规格', group: '核心字段', defaultVisible: false },
    { key: 'unit', label: '单位', group: '核心字段', defaultVisible: false },
    { key: 'qty', label: '销售数量', group: '核心字段', locked: true },
    { key: 'executedQty', label: '出库进度', group: '执行与交付', defaultVisible: true },
    { key: 'warehouse', label: '发货仓', group: '执行与交付', defaultVisible: false },
    { key: 'expectedDate', label: '承诺交期', group: '执行与交付', defaultVisible: true },
    { key: 'price', label: '未税单价', group: '价税财务', defaultVisible: false },
    { key: 'priceWithTax', label: '含税单价', group: '价税财务', defaultVisible: true },
    { key: 'floorPrice', label: '底价(未税)', group: '价税财务', defaultVisible: false },
    { key: 'priceSource', label: '价格来源', group: '价税财务', defaultVisible: false },
    { key: 'taxRate', label: '税率(%)', group: '价税财务', defaultVisible: true },
    { key: 'discountRate', label: '折扣(%)', group: '价税财务', defaultVisible: false },
    { key: 'amount', label: '未税金额', group: '价税财务', defaultVisible: false },
    { key: 'taxAmount', label: '税额', group: '价税财务', defaultVisible: false },
    { key: 'amountWithTax', label: '含税金额', group: '价税财务', defaultVisible: true },
    { key: 'historyPrice', label: '历史价', group: '其他信息', defaultVisible: false },
    { key: 'remark', label: '行备注', group: '其他信息', defaultVisible: false },
  ],
  [
    { key: 'all', label: '全部', keys: '*' },
    { key: 'compact', label: '精简', keys: ['item', 'qty', 'executedQty', 'expectedDate', 'priceWithTax', 'taxRate', 'amountWithTax'] },
    {
      key: 'finance',
      label: '价税财务',
      keys: ['item', 'qty', 'price', 'priceWithTax', 'floorPrice', 'priceSource', 'taxRate', 'discountRate', 'amount', 'taxAmount', 'amountWithTax'],
    },
    { key: 'delivery', label: '交付执行', keys: ['item', 'qty', 'executedQty', 'warehouse', 'expectedDate', 'remark'] },
  ],
)

// ==================== 表单状态 ====================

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

let initialSnapshot = ''

function snapshot(): string {
  return JSON.stringify(form)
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

function copyLine(row: FormLine) {
  const idx = findOrigIndex(row)
  const cloned: FormLine = {
    itemId: row.itemId,
    unitId: row.unitId,
    qty: row.qty,
    price: row.price,
    taxRate: row.taxRate,
    priceWithTax: row.priceWithTax,
    discountRate: row.discountRate,
    priceSource: row.priceSource,
    floorPrice: row.floorPrice,
    belowFloor: row.belowFloor,
    expectedDate: row.expectedDate,
    warehouseId: row.warehouseId,
    remark: row.remark,
  }
  if (idx >= 0) form.items.splice(idx + 1, 0, cloned)
  else form.items.push(cloned)
}

function resetForCreate() {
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
  currentOrder.value = null
  orderChanges.value = []
  sourceQuoteNo.value = ''
  activeTab.value = 'items'
  lineStatusFilter.value = 'all'
  emit('sourceQuoteNo', '')
  emit('loaded', null)
  resetStockMap()
  initialSnapshot = snapshot()
  emit('dirtyChange', false)
}

async function loadOrder(id: string) {
  loading.value = true
  emit('loading', true)
  try {
    const detail = await getOrder(id)
    currentOrder.value = detail
    emit('loaded', detail)
    if (hasPerm('sal:order_change:list')) {
      listOrderChanges({ orderBillNo: detail.billNo, page: 1, pageSize: 50 })
        .then((chgRes) => {
          if (currentOrder.value?.id === detail.id) {
            orderChanges.value = (chgRes.list || []).filter((c) => c.orderId === detail.id)
          }
        })
        .catch(() => {
          orderChanges.value = []
        })
    } else {
      orderChanges.value = []
    }
    sourceQuoteNo.value = ''
    emit('sourceQuoteNo', '')
    if (detail.sourceQuoteId && hasPerm('sal:quotation:list')) {
      getQuotation(detail.sourceQuoteId)
        .then((q) => {
          if (currentOrder.value?.id === detail.id) {
            sourceQuoteNo.value = q?.billNo || ''
            emit('sourceQuoteNo', sourceQuoteNo.value)
          }
        })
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
    initialSnapshot = snapshot()
    emit('dirtyChange', false)
  } finally {
    loading.value = false
    emit('loading', false)
  }
}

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
  const itemRes = (orgRes?.items || []) as unknown as MdmItem[]
  warehouses.value = orgRes?.warehouses || []
  items.value = unwrapList<MdmItem>(itemRes)
  customers.value = orgRes?.customers || []
  currencies.value = orgRes?.currencies || []
  taxRates.value = orgRes?.taxRates || []
  orgUsers.value = orgRes?.users || []
  orgDepts.value = orgRes?.depts || []
  paymentTerms.value = orgRes?.paymentTerms || []
}

let firstActivation = true
let refsLoaded = false
onMounted(async () => {
  await loadRefs()
  refsLoaded = true
  if (props.orderId) {
    await loadOrder(props.orderId)
  } else {
    resetForCreate()
  }
})

watch(
  () => props.orderId,
  async (id, oldId) => {
    if (!refsLoaded || id === oldId) return
    if (id) {
      await loadOrder(id)
    } else {
      resetForCreate()
    }
  },
)

// 切回被 keep-alive 缓存的编辑页签时，批量刷新当前明细行实时可用库存
onActivated(() => {
  if (firstActivation) {
    firstActivation = false
    return
  }
  void refreshAllStocks(true)
})

function onCurrencyChange(code: string) {
  const cur = currencies.value.find((c) => c.currencyCode === code)
  form.exchangeRate = cur ? String(cur.exchangeRate) : '1'
}

async function fillOrderLinePrice(line: FormLine, force = false) {
  if (!form.customerId || !line.itemId) return
  if (!force && Number(line.price || 0) !== 0 && line.priceSource === 'manual') return
  const targetItem = line.itemId
  const targetCustomer = form.customerId
  const targetQty = line.qty || '1'
  try {
    const hit = await lookupSalesPrice({ customerId: targetCustomer, itemId: targetItem, qty: targetQty })
    if (line.itemId !== targetItem || form.customerId !== targetCustomer || (line.qty || '1') !== targetQty) return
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
  const blank = Number(line.price || 0) === 0 && Number(line.priceWithTax || 0) === 0
  if (blank || line.priceSource !== 'manual') {
    line.priceSource = 'manual'
    void fillOrderLinePrice(line, true)
  }
}

// 数量变化后按新数量重新匹配阶梯价（人工改价的行不覆盖）
function onQtyChange(line: FormLine) {
  if (!line.itemId) return
  const blank = Number(line.price || 0) === 0 && Number(line.priceWithTax || 0) === 0
  if (blank || line.priceSource !== 'manual') {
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
const stockRefreshing = ref(false)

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

async function refreshAllStocks(force = false) {
  const seen = new Set<string>()
  const pairs: { key: string; itemId: string; warehouseId: string }[] = []
  for (const line of form.items) {
    const key = stockKeyOf(line)
    if (!key || seen.has(key)) continue
    seen.add(key)
    const cached = stockMap[key]
    if (cached && (cached.loading || (cached.data && !force))) continue
    pairs.push({ key, itemId: line.itemId, warehouseId: lineWarehouseId(line) })
  }
  if (!pairs.length) return
  stockRefreshing.value = true
  for (const p of pairs) stockMap[p.key] = { loading: true }
  try {
    const list = await lookupOrderStockBatch(pairs.map(({ itemId, warehouseId }) => ({ itemId, warehouseId })))
    const resMap = new Map<string, SalOrderStock>()
    for (const s of list || []) resMap.set(`${s.warehouseId}:${s.itemId}`, s)
    for (const p of pairs) {
      const data = resMap.get(p.key)
      stockMap[p.key] = data ? { loading: false, data } : { loading: false, error: '未返回库存数据' }
    }
  } catch (e: any) {
    const msg = e?.message || '库存查询失败'
    for (const p of pairs) stockMap[p.key] = { loading: false, error: msg }
  } finally {
    stockRefreshing.value = false
  }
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

function canContinueOrder(order?: SalOrder | null): boolean {
  return Boolean(order && (order.status === 'approved' || order.status === 'in_progress'))
}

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

function goOrderChange(order: SalOrder) {
  router.push({ path: '/sal/order-change/edit', query: { orderId: order.id } })
}

function viewChangeBill(chg: SalOrderChange) {
  router.push({ path: '/sal/order-change/edit', query: { id: chg.id, mode: 'view' } })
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

function lineOrigItem(line: FormLine) {
  const idx = findOrigIndex(line)
  return idx >= 0 ? currentOrder.value?.items?.[idx] : undefined
}

/**
 * 行级备货/库存状态汇总：
 * 扣除本行已出库量与本行已锁库量后再与仓库可用库存比对，
 * 避免本单已锁定库存导致「可用 0 / 缺 N」的误导提示。
 */
function lineStockSummary(line: FormLine) {
  const orig = lineOrigItem(line)
  const qty = Math.max(0, Number(line.qty || 0))
  const executed = Math.max(0, Number(orig?.executedQty || 0))
  const selfReserved = Math.max(0, Number(orig?.reservedQty || 0))
  const unfulfilled = Math.max(0, qty - executed)
  const needExtra = Math.max(0, unfulfilled - selfReserved)
  const stock = lineStock(line)?.data
  const avail = Math.max(0, Number(stock?.availableQty || 0))
  const onHand = Math.max(0, Number(stock?.onHandQty || 0))
  const totalReserved = Math.max(0, Number(stock?.reservedQty || 0))
  const inTransit = Math.max(0, Number(stock?.inTransitQty || 0))
  const shortage = stock ? Math.max(0, needExtra - avail) : 0
  const isDone = Boolean(props.readonly && currentOrder.value && qty > 0 && unfulfilled <= 1e-9)
  const isFullyReserved = Boolean(unfulfilled > 1e-9 && selfReserved >= unfulfilled - 1e-9)
  const isPartiallyReserved = Boolean(unfulfilled > 1e-9 && selfReserved > 1e-9 && !isFullyReserved)
  return {
    qty,
    executed,
    selfReserved,
    unfulfilled,
    needExtra,
    avail,
    onHand,
    totalReserved,
    inTransit,
    shortage,
    isDone,
    isFullyReserved,
    isPartiallyReserved,
  }
}

// 可用与现存仅在有差异（预留/在途/非正常状态库存）时展示副行，避免「可用 0 · 现存 0」重复
function hasStockDiff(line: FormLine): boolean {
  const d = lineStock(line)?.data
  if (!d) return false
  const onHand = Number(d.onHandQty || 0)
  const reserved = Number(d.reservedQty || 0)
  const avail = Number(d.availableQty || 0)
  const inTransit = Number(d.inTransitQty || 0)
  return reserved > 0 || inTransit > 0 || Math.abs(onHand - reserved - avail) > 1e-9
}

// ==================== 库存查询弹窗（快速查询 + 批量加入明细） ====================

const stockPickerVisible = ref(false)
const stockPickerItemId = ref('')
const stockPickerItemLabel = ref('')

function fetchStockOptions(params: StockPickQuery) {
  return listOrderStockOptions(params)
}

function openStockPicker(line?: FormLine) {
  stockPickerItemId.value = line?.itemId || ''
  const info = line?.itemId ? itemMap.value.get(line.itemId) : undefined
  stockPickerItemLabel.value = info ? `${info.itemCode} ${info.itemName}` : ''
  stockPickerVisible.value = true
}

function onStockPickConfirm(picked: StockPickLine[]) {
  let added = 0
  let merged = 0
  for (const p of picked) {
    const whId = p.warehouseId || form.warehouseId || ''
    if (!form.warehouseId && whId) form.warehouseId = whId
    const exist = form.items.find(
      (l) => l.itemId === p.itemId && (l.warehouseId || form.warehouseId || '') === whId,
    )
    if (exist) {
      exist.qty = String(Number(exist.qty || 0) + Number(p.qty || 0))
      merged += 1
      continue
    }
    const info = itemMap.value.get(p.itemId)
    const line: FormLine = {
      itemId: p.itemId,
      unitId: info?.baseUnitId || '',
      qty: p.qty,
      price: '0',
      taxRate: defaultTaxRate.value,
      priceWithTax: '0',
      discountRate: '0',
      priceSource: 'manual',
      expectedDate: form.expectedDate || addDaysStr(7),
      warehouseId: whId,
      remark: '',
    }
    // 首条明细为空白占位行时直接替换，避免留下空行
    const blankIdx = form.items.findIndex((l) => !l.itemId)
    if (blankIdx >= 0) {
      form.items.splice(blankIdx, 1, line)
    } else {
      form.items.push(line)
    }
    added += 1
    void fillOrderLinePrice(line, true)
  }
  if (added > 0 || merged > 0) void refreshAllStocks(true)
  if (merged > 0) {
    ElMessage.success(`已加入 ${added} 条明细，${merged} 条相同物料已累加数量`)
  } else if (added > 0) {
    ElMessage.success(`已加入 ${added} 条明细`)
  }
}

// ==================== 合计与保存 ====================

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

function buildPayload() {
  const validLines = form.items.filter((l) => l.itemId && Number(l.qty) > 0)
  return {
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
      warehouseId: l.warehouseId || form.warehouseId || null,
      srcType: l.srcType || undefined,
      srcId: l.srcId || null,
      srcLineId: l.srcLineId || null,
      remark: l.remark,
    })),
  }
}

async function save(): Promise<SalOrder | null> {
  if (!form.customerId) {
    ElMessage.warning('请选择客户')
    return null
  }
  const validLines = form.items.filter((l) => l.itemId && Number(l.qty) > 0)
  if (!validLines.length) {
    ElMessage.warning('请至少录入一条有效销售明细')
    return null
  }
  saving.value = true
  try {
    const payload = buildPayload()
    let res: SalOrder
    if (!props.orderId) {
      res = await createOrder(payload)
      ElMessage.success('销售订单创建成功')
    } else {
      res = await updateOrder(props.orderId, payload)
      ElMessage.success('销售订单已更新')
    }
    initialSnapshot = snapshot()
    emit('dirtyChange', false)
    return res
  } finally {
    saving.value = false
  }
}

async function handleSave(): Promise<boolean> {
  const res = await save()
  if (!res) return false
  emit('saved', res)
  return true
}

async function handleSubmit(): Promise<boolean> {
  const actionTip = currentOrder.value
    ? `确认提交销售订单「${currentOrder.value.billNo}」审批？提交后将按审批流规则流转给对应审批人。`
    : '确认保存并提交此销售订单审批？提交后将按审批流规则流转给对应审批人。'
  await ElMessageBox.confirm(actionTip, '提交审批')
  const res = await save()
  if (!res) return false
  const submitRes = await submitOrder(res.id)
  ElMessage.success(submitRes.docStatus === 'pending' ? '已提交审批，等待审批人处理' : '无审批流，已直接审核通过')
  emit('saved', submitRes)
  return true
}

function isDirty(): boolean {
  if (props.readonly) return false
  return snapshot() !== initialSnapshot
}

watch(
  form,
  () => {
    emit('dirtyChange', isDirty())
  },
  { deep: true },
)

async function reload() {
  if (props.orderId) {
    await loadOrder(props.orderId)
  } else {
    resetForCreate()
  }
}

// ==================== 视图辅助与过滤 ====================

function findOrigIndex(row: FormLine): number {
  const byRef = form.items.indexOf(row)
  if (byRef >= 0) return byRef
  if (row.id) return form.items.findIndex((x) => x.id === row.id)
  return -1
}

function rowClassName({ row }: { row: FormLine }): string {
  if (row.changeStatus === 'add') return 'erp-row-added'
  if (row.changeStatus && row.changeStatus !== 'none') return 'erp-row-changed'
  return ''
}

const lineFilterStats = computed(() => {
  const srcItems = currentOrder.value?.items || []
  let open = 0
  let done = 0
  let changed = 0
  form.items.forEach((row, idx) => {
    const qty = Number(row.qty || 0)
    const exec = Number(srcItems[idx]?.executedQty || 0)
    if (qty > 0 && exec >= qty) done += 1
    else open += 1
    if (row.changeStatus && row.changeStatus !== 'none') changed += 1
  })
  return { all: form.items.length, open, done, changed }
})

const lineFilterChips = computed(() => {
  if (!props.readonly || !currentOrder.value || lineFilterStats.value.all <= 1) return []
  const subs: Array<{ key: 'all' | 'open' | 'done' | 'changed'; label: string; count: number; dotClass?: string }> = []
  if (lineFilterStats.value.open > 0) {
    subs.push({ key: 'open', label: '待出库', count: lineFilterStats.value.open, dotClass: 'is-teal' })
  }
  if (lineFilterStats.value.done > 0) {
    subs.push({ key: 'done', label: '已出完', count: lineFilterStats.value.done, dotClass: 'is-green' })
  }
  if (lineFilterStats.value.changed > 0) {
    subs.push({ key: 'changed', label: '有变更', count: lineFilterStats.value.changed, dotClass: 'is-amber' })
  }
  if (subs.length < 2) return []
  return [{ key: 'all' as const, label: '全部', count: lineFilterStats.value.all }, ...subs]
})

watch(lineFilterChips, (chips) => {
  if (!chips.some((c) => c.key === lineStatusFilter.value)) lineStatusFilter.value = 'all'
})

const filteredItems = computed(() => {
  if (!props.readonly || !currentOrder.value || lineStatusFilter.value === 'all') return form.items
  const srcItems = currentOrder.value.items || []
  return form.items.filter((row, idx) => {
    const qty = Number(row.qty || 0)
    const exec = Number(srcItems[idx]?.executedQty || 0)
    if (lineStatusFilter.value === 'done') return qty > 0 && exec >= qty
    if (lineStatusFilter.value === 'open') return !(qty > 0 && exec >= qty)
    if (lineStatusFilter.value === 'changed') return Boolean(row.changeStatus && row.changeStatus !== 'none')
    return true
  })
})

const execProgress = computed(() => {
  const srcItems = currentOrder.value?.items || []
  let total = 0
  let executed = 0
  let reserved = 0
  for (const it of srcItems) {
    total += Number(it.qty || 0)
    executed += Number(it.executedQty || 0)
    reserved += Number(it.reservedQty || 0)
  }
  const unfulfilled = Math.max(0, total - executed)
  const show = Boolean(
    props.readonly &&
      currentOrder.value &&
      total > 0 &&
      (currentOrder.value.docStatus === 'approved' ||
        currentOrder.value.execStatus !== 'none' ||
        currentOrder.value.status === 'in_progress' ||
        currentOrder.value.status === 'done' ||
        currentOrder.value.status === 'closed'),
  )
  return { show, executed, total, reserved, unfulfilled }
})

const profitMetrics = computed(() => {
  const o = currentOrder.value
  if (!o) return null
  const estRev = Number(o.estRevenue || 0)
  const estCost = Number(o.estCost || 0)
  const estProfit = Number(o.estProfit || 0)
  const estMarginRate = Number(o.estMarginRate || 0)

  const outRev = Number(o.actualOutRevenue || 0)
  const outCost = Number(o.actualOutCost || 0)
  const outProfit = outRev - outCost
  const outMarginRate = outRev > 1e-9 ? (outProfit / outRev) * 100 : null

  const retRev = Number(o.actualReturnRevenue || 0)
  const retCost = Number(o.actualReturnCost || 0)
  const retProfit = retRev - retCost

  const netRev = Number(o.actualNetRevenue || 0)
  const netCost = Number(o.actualNetCost || 0)
  const netProfit = Number(o.actualNetProfit || 0)
  const netMarginRate = netRev > 1e-9 ? (netProfit / netRev) * 100 : null

  const hasActualOut = Math.abs(outRev) > 1e-9 || Math.abs(outCost) > 1e-9 || execProgress.value.executed > 0
  const hasReturn = Math.abs(retRev) > 1e-9 || Math.abs(retCost) > 1e-9

  const revVariance = netRev - estRev
  const costVariance = netCost - estCost
  const profitVariance = o.profitVariance !== undefined ? Number(o.profitVariance) : netProfit - estProfit
  const marginRateDiff = netMarginRate !== null ? netMarginRate - estMarginRate : null

  const fulfillPct =
    estRev > 1e-9
      ? Math.min(100, Math.max(0, Math.round((netRev / estRev) * 100)))
      : execProgress.value.total > 0
        ? Math.min(100, Math.round((execProgress.value.executed / execProgress.value.total) * 100))
        : 0

  return {
    estRev,
    estCost,
    estProfit,
    estMarginRate,
    outRev,
    outCost,
    outProfit,
    outMarginRate,
    retRev,
    retCost,
    retProfit,
    netRev,
    netCost,
    netProfit,
    netMarginRate,
    hasActualOut,
    hasReturn,
    revVariance,
    costVariance,
    profitVariance,
    marginRateDiff,
    fulfillPct,
  }
})

function formatSignedMoney(v: number): string {
  const prefix = v > 1e-9 ? '+' : v < -1e-9 ? '-' : ''
  return `${prefix}¥${formatMoney(Math.abs(v))}`
}

function formatSignedPp(v: number): string {
  const prefix = v > 1e-9 ? '+' : ''
  return `${prefix}${v.toFixed(2)} pp`
}

const extraTabs = computed<DocBodyTabDef[]>(() => [
  { name: 'variance', label: '预估 vs 实际毛利', visible: Boolean(currentOrder.value && canViewMargin.value) },
  {
    name: 'changes',
    label: '变更记录',
    count: orderChanges.value.length || undefined,
    visible: Boolean(currentOrder.value),
  },
])

const customerViewLabel = computed(() => {
  if (currentOrder.value?.customerName) return currentOrder.value.customerName
  const c = customers.value.find((x) => x.id === form.customerId)
  return c ? `${c.customerCode} ${c.customerName}` : ''
})

const warehouseViewLabel = computed(() => {
  if (currentOrder.value?.warehouseName) return currentOrder.value.warehouseName
  return warehouses.value.find((w) => w.id === form.warehouseId)?.whName || ''
})

const deptViewLabel = computed(() => orgDepts.value.find((d) => d.id === form.deptId)?.name || '')

const ownerViewLabel = computed(() => {
  const u = orgUsers.value.find((x) => x.id === form.ownerId)
  return u ? `${u.nickname || u.username}${u.deptName ? `（${u.deptName}）` : ''}` : ''
})

const paymentTermViewLabel = computed(() => {
  const pt = paymentTerms.value.find((x) => x.id === form.paymentTermId)
  return pt ? `${pt.termCode} ${pt.termName}` : ''
})

const sourceChannelLabel = computed(() => {
  if (!currentOrder.value) return '人工录入'
  return metaOf(SOURCE_CHANNEL_OPTIONS, currentOrder.value.sourceChannel || 'manual').label
})

const auditDoc = computed(() => currentOrder.value)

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

defineExpose({ handleSave, handleSubmit, isDirty, reload, saving })
</script>

<template>
  <div v-loading="loading" class="space-y-3">
    <DocHeaderCard
      :closed="currentOrder?.closed"
      :close-reason="currentOrder?.closeReason"
      :audit-doc="auditDoc"
      :show-progress="execProgress.show"
      progress-label="整单出库进度"
      :progress-current="execProgress.executed"
      :progress-total="execProgress.total"
    >
      <template v-if="execProgress.unfulfilled > 0 && execProgress.reserved > 0" #progress-extra>
        <span
          class="erp-status-badge"
          :class="execProgress.reserved >= execProgress.unfulfilled - 1e-9 ? 'is-primary' : 'is-warning'"
        >
          <i class="dot" />
          {{
            execProgress.reserved >= execProgress.unfulfilled - 1e-9
              ? `已足额锁库 ${formatQty(execProgress.reserved)} / ${formatQty(execProgress.unfulfilled)}`
              : `已锁库 ${formatQty(execProgress.reserved)} / ${formatQty(execProgress.unfulfilled)}`
          }}
        </span>
      </template>

      <div
        v-if="currentOrder?.creditWarning"
        class="erp-kv-item span-4 flex flex-row flex-wrap items-center gap-2 rounded-md border border-amber-200 bg-amber-50/70 px-3 py-2 text-xs text-amber-800"
      >
        <el-tag v-if="currentOrder.creditExceeded" type="danger" size="small">超信誉额度</el-tag>
        <span>{{ currentOrder.creditWarning }}</span>
      </div>

      <DocKvField
        label="客户"
        required
        :readonly="readonly"
        :locked="!readonly && Boolean(currentOrder?.sourceQuoteId)"
        :value="customerViewLabel"
      >
        <el-select
          v-model="form.customerId"
          filterable
          :disabled="Boolean(currentOrder?.sourceQuoteId)"
          placeholder="选择客户"
          style="width: 100%"
          @change="onCustomerChange"
        >
          <el-option v-for="c in customers" :key="c.id" :label="`${c.customerCode} ${c.customerName}`" :value="c.id" />
        </el-select>
      </DocKvField>
      <DocKvField label="订单日期" :readonly="readonly" mono :value="form.billDate">
        <el-date-picker v-model="form.billDate" type="date" value-format="YYYY-MM-DD" style="width: 100%" />
      </DocKvField>
      <DocKvField label="默认发货仓" :readonly="readonly" :value="warehouseViewLabel">
        <el-select
          v-model="form.warehouseId"
          filterable
          clearable
          placeholder="选择仓库"
          style="width: 100%"
          @change="onWarehouseChange"
        >
          <el-option v-for="w in warehouses" :key="w.id" :label="w.whName" :value="w.id" />
        </el-select>
      </DocKvField>
      <DocKvField label="承诺交期" :readonly="readonly" mono :value="form.expectedDate">
        <el-date-picker v-model="form.expectedDate" type="date" value-format="YYYY-MM-DD" style="width: 100%" />
      </DocKvField>

      <DocKvField label="销售部门" :readonly="readonly" :value="deptViewLabel">
        <el-select v-model="form.deptId" filterable clearable placeholder="选择销售部门" style="width: 100%">
          <el-option v-for="d in orgDepts" :key="d.id" :label="d.name" :value="d.id" />
        </el-select>
      </DocKvField>
      <DocKvField label="销售员" :readonly="readonly" :value="ownerViewLabel">
        <el-select v-model="form.ownerId" filterable clearable placeholder="默认当前用户" style="width: 100%">
          <el-option
            v-for="u in orgUsers"
            :key="u.id"
            :label="`${u.nickname || u.username}${u.deptName ? '（' + u.deptName + '）' : ''}`"
            :value="u.id"
          />
        </el-select>
      </DocKvField>
      <DocKvField label="计划跟踪号" :readonly="readonly" mono :value="form.planTrackNo">
        <el-input v-model="form.planTrackNo" placeholder="留空按订单号跟踪" />
      </DocKvField>
      <DocKvField label="付款条件" :readonly="readonly" :value="paymentTermViewLabel">
        <el-select v-model="form.paymentTermId" clearable filterable placeholder="选择付款条件" style="width: 100%">
          <el-option
            v-for="pt in paymentTerms"
            :key="pt.id"
            :label="`${pt.termCode} ${pt.termName}${pt.creditDays ? '（账期 ' + pt.creditDays + ' 天）' : ''}`"
            :value="pt.id"
          />
        </el-select>
      </DocKvField>

      <DocKvField label="币种 / 汇率" :readonly="readonly" mono :value="`${form.currencyCode} · 汇率 ${form.exchangeRate}`">
        <div class="flex w-full items-center gap-1.5">
          <el-select v-model="form.currencyCode" class="min-w-0 flex-1" @change="onCurrencyChange">
            <el-option v-for="c in currencies" :key="c.currencyCode" :label="`${c.currencyCode} ${c.currencyName}`" :value="c.currencyCode" />
            <el-option v-if="!currencies.length" label="CNY 人民币" value="CNY" />
          </el-select>
          <el-input v-model="form.exchangeRate" class="!w-20 shrink-0" placeholder="汇率" />
        </div>
      </DocKvField>
      <DocKvField label="单据来源" readonly locked :value="sourceChannelLabel" />
      <DocKvField label="整单备注" :span="2" :readonly="readonly" :value="form.remark">
        <el-input v-model="form.remark" placeholder="备注说明" />
      </DocKvField>
    </DocHeaderCard>

    <DocBodyCard
      v-model="activeTab"
      bill-type="sal_order"
      :bill-id="currentOrder?.id"
      :bill-no="currentOrder?.billNo"
      :readonly="readonly"
      items-label="订单明细"
      :items-count="form.items.length"
      :extra-tabs="extraTabs"
    >
      <template #toolbar>
        <div class="flex flex-wrap items-center gap-2.5">
          <template v-if="lineFilterChips.length">
            <div class="erp-filter-chips">
              <button
                v-for="c in lineFilterChips"
                :key="c.key"
                type="button"
                class="erp-chip"
                :class="{ 'is-active': lineStatusFilter === c.key }"
                @click="lineStatusFilter = c.key"
              >
                <i v-if="c.dotClass" class="erp-chip-dot" :class="c.dotClass" />
                <span>{{ c.label }}</span>
                <b>{{ c.count }}</b>
              </button>
            </div>
            <span class="h-4 w-px bg-slate-200" />
          </template>
          <TaxModeSwitch
            v-if="canViewSalPrice"
            v-model="form.taxIncluded"
            :disabled="readonly"
            @change="(_, prev) => syncPricesOnTaxModeChange(form.items, prev, undefined, form.exchangeRate)"
          />
          <span v-if="canViewSalPrice" class="text-xs text-slate-400">· 币种 {{ form.currencyCode }}</span>
          <span class="h-4 w-px bg-slate-200" />
          <el-button size="small" plain @click="openStockPicker()">库存查询</el-button>
          <el-button size="small" plain :icon="Refresh" :loading="stockRefreshing" @click="refreshAllStocks(true)">
            刷新库存
          </el-button>
        </div>
        <div class="ml-auto flex items-center gap-2">
          <el-button
            v-if="!readonly && !currentOrder?.sourceQuoteId && !form.items.some((l) => Boolean(l.srcId || l.srcLineId))"
            size="small"
            class="!border-dashed"
            :icon="Plus"
            @click="form.items.push(emptyLine())"
          >
            新增明细行
          </el-button>
          <DocColumnSelector
            v-model="lineVisibleKeys"
            compact
            :columns="lineColumns"
            :presets="linePresets"
            :active-preset="lineActivePreset"
            @apply-preset="applyLinePreset"
            @reset="resetLineColumns"
          />
        </div>
      </template>

      <el-table
        :data="filteredItems"
        class="erp-bill-table"
        :max-height="520"
        size="small"
        style="width: 100%"
        :row-class-name="rowClassName"
      >
        <el-table-column label="#" width="46" fixed="left" align="center">
          <template #default="{ row }">
            <span class="font-mono text-xs text-slate-500">{{ findOrigIndex(row) + 1 }}</span>
          </template>
        </el-table-column>
        <el-table-column label="物料" min-width="230" fixed="left">
          <template #default="{ row }">
            <div v-if="readonly || row.srcLineId" class="min-w-0 py-0.5">
              <div class="font-mono text-xs font-semibold leading-snug text-slate-900">
                {{ itemInfoOf(row.itemId)?.itemCode || row.itemId }}
              </div>
              <div
                class="mt-0.5 line-clamp-2 text-xs leading-snug text-slate-500"
                :title="`${itemInfoOf(row.itemId)?.itemName || ''}${itemInfoOf(row.itemId)?.spec ? ' · ' + itemInfoOf(row.itemId)?.spec : ''}`"
              >
                {{ itemInfoOf(row.itemId)?.itemName || '—' }}
                <span v-if="itemInfoOf(row.itemId)?.spec"> · {{ itemInfoOf(row.itemId)?.spec }}</span>
              </div>
            </div>
            <el-select
              v-else
              v-model="row.itemId"
              filterable
              size="small"
              placeholder="选择物料"
              class="erp-cell-select w-full"
              @change="onItemChange(row)"
            >
              <el-option v-for="it in items" :key="it.id" :label="`${it.itemCode} ${it.itemName}`" :value="it.id" />
            </el-select>
          </template>
        </el-table-column>
        <el-table-column label="单位" width="56" align="center">
          <template #default="{ row }">
            <span class="text-slate-500">{{ itemInfoOf(row.itemId)?.baseUnitName || '—' }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="readonly && currentOrder && lineFilterStats.changed > 0" label="变更状态" width="96" align="center">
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
            <span v-else class="text-xs text-slate-400">—</span>
          </template>
        </el-table-column>
        <el-table-column label="备货 / 库存" width="186" align="right">
          <template #default="{ row }">
            <span v-if="!row.itemId" class="text-xs text-slate-400">—</span>
            <span v-else-if="!lineWarehouseId(row)" class="text-xs text-slate-400">先选仓库</span>
            <span v-else-if="lineStock(row)?.loading" class="text-xs text-slate-400">查询中…</span>
            <div v-else-if="lineStock(row)?.data" class="flex flex-col items-end gap-0.5">
              <!-- 已全部出库：弱化展示，不报缺料 -->
              <template v-if="lineStockSummary(row).isDone">
                <div class="flex items-center justify-end gap-1.5">
                  <span class="text-xs text-slate-400">已出完</span>
                  <el-button link type="primary" size="small" @click="openStockPicker(row)">明细</el-button>
                </div>
                <div class="text-[11px] leading-none text-slate-400">
                  仓库可用 {{ formatQty(lineStockSummary(row).avail) }}
                </div>
              </template>
              <!-- 本单已足额锁库：主态蓝色“已锁库”，绝不标红缺料 -->
              <template v-else-if="lineStockSummary(row).isFullyReserved">
                <div class="flex items-center justify-end gap-1.5">
                  <el-tooltip
                    placement="top"
                    :content="`本单已锁库 ${formatQty(lineStockSummary(row).selfReserved)} · 仓库现存 ${formatQty(lineStockSummary(row).onHand)} / 总锁定 ${formatQty(lineStockSummary(row).totalReserved)} / 可用 ${formatQty(lineStockSummary(row).avail)}`"
                  >
                    <span class="erp-status-badge is-primary !py-0 !text-[11px]">
                      <i class="dot" />
                      已锁库 {{ formatQty(lineStockSummary(row).selfReserved) }}
                    </span>
                  </el-tooltip>
                  <el-button link type="primary" size="small" @click="openStockPicker(row)">明细</el-button>
                </div>
                <div class="text-[11px] leading-none text-slate-400">
                  可用 {{ formatQty(lineStockSummary(row).avail) }} · 现存 {{ formatQty(lineStockSummary(row).onHand) }}
                </div>
              </template>
              <!-- 本单部分锁库：展示已锁 + 净缺口/可用 -->
              <template v-else-if="lineStockSummary(row).isPartiallyReserved">
                <div class="flex items-center justify-end gap-1">
                  <el-tooltip
                    placement="top"
                    :content="`本单已锁 ${formatQty(lineStockSummary(row).selfReserved)}，待补 ${formatQty(lineStockSummary(row).needExtra)} · 仓库现存 ${formatQty(lineStockSummary(row).onHand)} / 可用 ${formatQty(lineStockSummary(row).avail)}`"
                  >
                    <span class="erp-num text-xs font-medium text-blue-700">
                      已锁 {{ formatQty(lineStockSummary(row).selfReserved) }}
                    </span>
                  </el-tooltip>
                  <el-tag
                    v-if="lineStockSummary(row).shortage > 0"
                    type="danger"
                    size="small"
                    effect="plain"
                  >
                    缺 {{ formatQty(lineStockSummary(row).shortage) }}
                  </el-tag>
                  <span v-else class="erp-num text-xs font-medium text-emerald-700">
                    可用 {{ formatQty(lineStockSummary(row).avail) }}
                  </span>
                  <el-button link type="primary" size="small" @click="openStockPicker(row)">明细</el-button>
                </div>
                <div class="text-[11px] leading-none text-slate-400">
                  现存 {{ formatQty(lineStockSummary(row).onHand) }} · 可用 {{ formatQty(lineStockSummary(row).avail) }}
                </div>
              </template>
              <!-- 未锁库（新建/草稿等）：按可用库存对比需求 -->
              <template v-else>
                <div class="flex items-center justify-end gap-1">
                  <el-tooltip
                    placement="top"
                    :content="`现存量 ${formatQty(lineStockSummary(row).onHand)} / 已锁定 ${formatQty(lineStockSummary(row).totalReserved)} / 可用 ${formatQty(lineStockSummary(row).avail)} / 在途 ${formatQty(lineStockSummary(row).inTransit)}`"
                  >
                    <span
                      class="erp-num font-medium"
                      :class="lineStockSummary(row).shortage > 0 ? 'text-red-600' : 'text-emerald-700'"
                    >
                      可用 {{ formatQty(lineStockSummary(row).avail) }}
                    </span>
                  </el-tooltip>
                  <el-tag v-if="lineStockSummary(row).shortage > 0" type="danger" size="small" effect="plain">
                    缺 {{ formatQty(lineStockSummary(row).shortage) }}
                  </el-tag>
                  <el-button link type="primary" size="small" @click="openStockPicker(row)">明细</el-button>
                </div>
                <div v-if="hasStockDiff(row)" class="text-[11px] leading-none text-slate-400">
                  现存 {{ formatQty(lineStockSummary(row).onHand) }}
                  <span v-if="lineStockSummary(row).totalReserved > 0"> · 已锁定 {{ formatQty(lineStockSummary(row).totalReserved) }}</span>
                  <span v-if="lineStockSummary(row).inTransit > 0"> · 在途 {{ formatQty(lineStockSummary(row).inTransit) }}</span>
                </div>
              </template>
            </div>
            <el-tooltip v-else :content="lineStock(row)?.error || '库存查询失败'">
              <span class="text-xs text-slate-400">-</span>
            </el-tooltip>
          </template>
        </el-table-column>
        <el-table-column v-if="isColVisible('warehouse')" label="发货仓" width="124" show-overflow-tooltip>
          <template #default="{ row }">{{ warehouseNameOf(lineWarehouseId(row)) }}</template>
        </el-table-column>
        <el-table-column label="订单数量" width="100" align="right">
          <template #default="{ row }">
            <strong v-if="readonly" class="erp-num font-semibold text-slate-900">{{ formatQty(row.qty) }}</strong>
            <el-input v-else v-model="row.qty" size="small" class="erp-cell-input is-num" @change="onQtyChange(row)" />
          </template>
        </el-table-column>
        <el-table-column v-if="canViewSalPrice && (isColVisible('price') || (!readonly && !form.taxIncluded))" label="未税单价" width="112" align="right">
          <template #default="{ row }">
            <el-input
              v-if="!readonly && !form.taxIncluded"
              v-model="row.price"
              size="small"
              class="erp-cell-input is-num"
              @input="row.priceSource = 'manual'"
            />
            <div v-else class="inline-flex items-center justify-end gap-1">
              <span class="erp-num" :class="readonly ? 'text-slate-800' : 'text-slate-400'">
                {{ formatPrice(localPricing?.lines[findOrigIndex(row)]?.price ?? row.price) }}
              </span>
              <el-tooltip v-if="row.belowFloor" :content="`低于未税底价 ¥${formatPrice(row.floorPrice)}`">
                <el-tag type="danger" size="small" effect="plain" class="!h-4 !px-1 !text-[10px]">低</el-tag>
              </el-tooltip>
            </div>
          </template>
        </el-table-column>
        <el-table-column v-if="canViewSalPrice && (isColVisible('priceWithTax') || (!readonly && form.taxIncluded))" label="含税单价" width="112" align="right">
          <template #default="{ row }">
            <el-input
              v-if="!readonly && form.taxIncluded"
              v-model="row.priceWithTax"
              size="small"
              class="erp-cell-input is-num"
              @input="row.priceSource = 'manual'"
            />
            <div v-else class="inline-flex items-center justify-end gap-1">
              <span class="erp-num" :class="readonly ? 'text-slate-800' : 'text-slate-400'">
                {{ formatPrice(localPricing?.lines[findOrigIndex(row)]?.priceWithTax ?? row.priceWithTax) }}
              </span>
              <el-tooltip v-if="row.belowFloor" :content="`低于未税底价 ¥${formatPrice(row.floorPrice)}`">
                <el-tag type="danger" size="small" effect="plain" class="!h-4 !px-1 !text-[10px]">低</el-tag>
              </el-tooltip>
            </div>
          </template>
        </el-table-column>
        <el-table-column v-if="canViewSalPrice && isColVisible('taxRate')" label="税率" width="76" align="right">
          <template #default="{ row }">
            <span v-if="readonly" class="erp-num text-slate-500">{{ row.taxRate }}%</span>
            <el-input v-else v-model="row.taxRate" size="small" class="erp-cell-input is-num" />
          </template>
        </el-table-column>
        <el-table-column v-if="canViewSalPrice && isColVisible('discountRate')" label="折扣" width="74" align="right">
          <template #default="{ row }">
            <span v-if="readonly" class="erp-num text-slate-500">{{ row.discountRate || 0 }}%</span>
            <el-input v-else v-model="row.discountRate" size="small" class="erp-cell-input is-num" />
          </template>
        </el-table-column>
        <el-table-column v-if="canViewSalPrice && isColVisible('floorPrice')" label="底价(未税)" width="96" align="right">
          <template #default="{ row }">
            <span class="font-mono text-slate-400">{{ row.floorPrice && Number(row.floorPrice) > 0 ? formatPrice(row.floorPrice) : '—' }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="canViewSalPrice && isColVisible('priceSource')" label="价格来源" width="120" align="center">
          <template #default="{ row }">
            <el-tooltip :content="priceSourceDisplay(row).tip" placement="top">
              <span class="cursor-help text-xs text-slate-600">{{ priceSourceDisplay(row).label }}</span>
            </el-tooltip>
          </template>
        </el-table-column>
        <el-table-column v-if="canViewSalPrice && isColVisible('amount')" label="未税金额" width="110" align="right">
          <template #default="{ row }">
            <span class="erp-num">{{ formatMoney(localPricing?.lines[findOrigIndex(row)]?.amount) }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="canViewSalPrice && isColVisible('taxAmount')" label="税额" width="95" align="right">
          <template #default="{ row }">
            <span class="erp-num text-slate-500">{{ formatMoney(localPricing?.lines[findOrigIndex(row)]?.taxAmount) }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="canViewSalPrice && isColVisible('amountWithTax')" label="含税金额" width="120" align="right">
          <template #default="{ row }">
            <strong class="erp-num font-semibold text-slate-900">{{ formatMoney(localPricing?.lines[findOrigIndex(row)]?.amountWithTax) }}</strong>
          </template>
        </el-table-column>
        <el-table-column v-if="readonly && currentOrder && isColVisible('executedQty')" label="出库进度" width="152">
          <template #default="{ row }">
            <DocProgressCell
              :current="currentOrder?.items?.[findOrigIndex(row)]?.executedQty || 0"
              :total="row.qty"
            />
          </template>
        </el-table-column>
        <el-table-column v-if="isColVisible('expectedDate')" label="承诺交期" width="126">
          <template #default="{ row }">
            <span v-if="readonly" class="erp-num">{{ row.expectedDate || '—' }}</span>
            <el-date-picker
              v-else
              v-model="row.expectedDate"
              type="date"
              value-format="YYYY-MM-DD"
              size="small"
              class="erp-cell-input"
              style="width: 114px"
            />
          </template>
        </el-table-column>
        <el-table-column v-if="isColVisible('historyPrice') || !readonly" label="历史价" width="68" align="center">
          <template #default="{ row }">
            <el-button link type="primary" size="small" @click="openHistoryPrice(row)">查询</el-button>
          </template>
        </el-table-column>
        <el-table-column v-if="isColVisible('remark')" label="行备注" min-width="120">
          <template #default="{ row }">
            <span v-if="readonly" class="text-slate-600">{{ row.remark || '—' }}</span>
            <el-input v-else v-model="row.remark" size="small" placeholder="备注" class="erp-cell-input" />
          </template>
        </el-table-column>
        <el-table-column v-if="!readonly" label="操作" width="76" align="center" fixed="right">
          <template #default="{ row }">
            <div class="inline-flex items-center gap-0.5">
              <el-button
                v-if="!currentOrder?.sourceQuoteId && !row.srcLineId"
                link
                size="small"
                :icon="CopyDocument"
                title="复制该行"
                class="!text-slate-500 hover:!text-slate-900"
                @click="copyLine(row)"
              />
              <el-button
                link
                size="small"
                :icon="Delete"
                title="删除该行"
                :disabled="form.items.length <= 1"
                class="!text-slate-500 hover:!text-red-600"
                @click="form.items.splice(findOrigIndex(row), 1)"
              />
            </div>
          </template>
        </el-table-column>
      </el-table>

      <template #footer-left>
        <span>共 <strong class="font-semibold text-slate-900">{{ form.items.length }}</strong> 行明细</span>
        <template v-if="lineStatusFilter !== 'all'">
          <span class="text-slate-300">·</span>
          <span>当前显示 {{ filteredItems.length }} 行，金额为整单合计</span>
        </template>
        <template v-if="canViewMargin && currentOrder && currentOrder.estProfit !== undefined">
          <span class="mx-2 text-slate-300">|</span>
          <button
            type="button"
            class="inline-flex items-center gap-1 rounded px-1 py-0.5 text-xs transition hover:bg-slate-100"
            title="点击查看预估 vs 实际毛利明细"
            @click="activeTab = 'variance'"
          >
            <span class="text-slate-500">预估毛利</span>
            <b
              class="erp-num font-semibold"
              :class="Number(currentOrder.estProfit || 0) >= 0 ? 'text-emerald-700' : 'text-red-600'"
            >
              ¥{{ formatMoney(currentOrder.estProfit) }}
            </b>
            <span class="erp-num text-slate-500">({{ Number(currentOrder.estMarginRate || 0).toFixed(2) }}%)</span>
          </button>
        </template>
      </template>

      <template v-if="canViewSalPrice && localPricing" #footer-right>
        <span class="erp-summary-item">
          未税金额<strong>¥{{ formatMoney(localPricing.amount) }}</strong>
        </span>
        <span class="erp-summary-item">
          税额<strong>¥{{ formatMoney(localPricing.taxAmount) }}</strong>
        </span>
        <span class="erp-summary-item is-total">
          价税合计<strong>¥{{ formatMoney(localPricing.amountWithTax) }}</strong>
        </span>
      </template>

      <template #tab-variance>
        <div v-if="currentOrder && profitMetrics" class="space-y-4">
          <!-- 第一层：阶段与风险状态条 -->
          <div class="flex flex-wrap items-center gap-2">
            <div
              v-if="!profitMetrics.hasActualOut"
              class="flex flex-1 items-center gap-2 rounded-lg border border-blue-100 bg-blue-50/60 px-3 py-2 text-xs text-blue-800"
            >
              <span class="h-1.5 w-1.5 shrink-0 rounded-full bg-blue-500" />
              <span>订单尚未发生出库，当前仅展示预估毛利；销售出库审核后将自动核算实际毛利与偏差。</span>
            </div>
            <div
              v-else-if="profitMetrics.hasReturn"
              class="flex flex-1 items-center gap-2 rounded-lg border border-amber-200 bg-amber-50/70 px-3 py-2 text-xs text-amber-800"
            >
              <span class="h-1.5 w-1.5 shrink-0 rounded-full bg-amber-500" />
              <span>本订单已发生销售退货，实际净收入、实际净成本与净毛利均已扣除退货冲减。</span>
            </div>
            <div
              v-if="currentOrder.lowMargin || currentOrder.belowFloorPrice"
              class="flex items-center gap-1.5 rounded-lg border border-red-200 bg-red-50/70 px-3 py-2 text-xs text-red-700"
            >
              <el-tag v-if="currentOrder.belowFloorPrice" type="danger" size="small">低于底价</el-tag>
              <el-tag v-if="currentOrder.lowMargin" type="warning" size="small">低毛利预警</el-tag>
            </div>
          </div>

          <!-- 第二层：4 张核心对比 KPI 卡（一卡一主指标） -->
          <div class="erp-kpi-grid">
            <div class="erp-kpi-card">
              <div class="erp-kpi-card__label">预估毛利（未税）</div>
              <div
                class="erp-kpi-card__value tabular-nums"
                :class="profitMetrics.estProfit >= 0 ? 'text-slate-900' : 'text-red-600'"
              >
                ¥{{ formatMoney(profitMetrics.estProfit) }}
              </div>
              <div class="erp-kpi-card__sub tabular-nums">
                预估毛利率 <b class="font-medium text-slate-700">{{ profitMetrics.estMarginRate.toFixed(2) }}%</b>
              </div>
            </div>

            <div class="erp-kpi-card">
              <div class="erp-kpi-card__label">实际净毛利（未税）</div>
              <div
                class="erp-kpi-card__value tabular-nums"
                :class="!profitMetrics.hasActualOut ? 'text-slate-400' : profitMetrics.netProfit >= 0 ? 'text-emerald-700' : 'text-red-600'"
              >
                {{ profitMetrics.hasActualOut ? `¥${formatMoney(profitMetrics.netProfit)}` : '—' }}
              </div>
              <div class="erp-kpi-card__sub tabular-nums">
                <template v-if="profitMetrics.hasActualOut">
                  实际毛利率
                  <b class="font-medium text-slate-700">
                    {{ profitMetrics.netMarginRate !== null ? `${profitMetrics.netMarginRate.toFixed(2)}%` : '—' }}
                  </b>
                </template>
                <template v-else>待销售出库审核后核算</template>
              </div>
            </div>

            <div class="erp-kpi-card">
              <div class="erp-kpi-card__label">毛利偏差（实际 − 预估）</div>
              <div
                class="erp-kpi-card__value tabular-nums"
                :class="
                  !profitMetrics.hasActualOut
                    ? 'text-slate-400'
                    : profitMetrics.profitVariance >= 0
                      ? 'text-emerald-700'
                      : 'text-red-600'
                "
              >
                {{ profitMetrics.hasActualOut ? formatSignedMoney(profitMetrics.profitVariance) : '—' }}
              </div>
              <div class="erp-kpi-card__sub tabular-nums">
                <template v-if="profitMetrics.hasActualOut && profitMetrics.marginRateDiff !== null">
                  毛利率差
                  <b
                    class="font-medium"
                    :class="profitMetrics.marginRateDiff >= 0 ? 'text-emerald-700' : 'text-red-600'"
                  >
                    {{ formatSignedPp(profitMetrics.marginRateDiff) }}
                  </b>
                </template>
                <template v-else>暂无出库核算偏差</template>
              </div>
            </div>

            <div class="erp-kpi-card">
              <div class="erp-kpi-card__label">收入兑现进度</div>
              <div class="flex items-baseline justify-between gap-2">
                <div class="erp-kpi-card__value tabular-nums text-blue-700">{{ profitMetrics.fulfillPct }}%</div>
                <span class="tabular-nums text-xs text-slate-400">
                  出库 {{ formatQty(execProgress.executed) }} / {{ formatQty(execProgress.total) }}
                </span>
              </div>
              <div class="mt-0.5 h-1.5 w-full overflow-hidden rounded-full bg-slate-100">
                <div
                  class="h-full rounded-full transition-all"
                  :class="profitMetrics.fulfillPct >= 100 ? 'bg-emerald-600' : 'bg-blue-600'"
                  :style="{ width: `${profitMetrics.fulfillPct}%` }"
                />
              </div>
            </div>
          </div>

          <!-- 第三层：结构化损益对比表 -->
          <div class="overflow-x-auto rounded-lg border border-slate-200">
            <table class="w-full border-collapse text-left text-[13px]">
              <thead>
                <tr class="border-b border-slate-200 bg-slate-50 text-xs font-medium text-slate-500">
                  <th class="px-4 py-2.5">财务科目（未税口径）</th>
                  <th class="px-4 py-2.5 text-right">预估（订单）</th>
                  <th class="px-4 py-2.5 text-right">实际出库</th>
                  <th class="px-4 py-2.5 text-right">退货冲减</th>
                  <th class="px-4 py-2.5 text-right">实际净额</th>
                  <th class="px-4 py-2.5 text-right">较预估偏差</th>
                </tr>
              </thead>
              <tbody class="divide-y divide-slate-100 bg-white">
                <tr class="hover:bg-slate-50/70">
                  <td class="px-4 py-2.5 font-medium text-slate-700">销售收入</td>
                  <td class="px-4 py-2.5 text-right tabular-nums text-slate-900">¥{{ formatMoney(profitMetrics.estRev) }}</td>
                  <td class="px-4 py-2.5 text-right tabular-nums text-slate-700">
                    {{ profitMetrics.hasActualOut ? `¥${formatMoney(profitMetrics.outRev)}` : '—' }}
                  </td>
                  <td class="px-4 py-2.5 text-right tabular-nums text-slate-500">
                    {{ profitMetrics.hasReturn ? `-¥${formatMoney(profitMetrics.retRev)}` : '—' }}
                  </td>
                  <td class="px-4 py-2.5 text-right tabular-nums font-medium text-slate-900">
                    {{ profitMetrics.hasActualOut ? `¥${formatMoney(profitMetrics.netRev)}` : '—' }}
                  </td>
                  <td
                    class="px-4 py-2.5 text-right tabular-nums"
                    :class="
                      !profitMetrics.hasActualOut
                        ? 'text-slate-400'
                        : profitMetrics.revVariance >= 0
                          ? 'text-emerald-700'
                          : 'text-red-600'
                    "
                  >
                    {{ profitMetrics.hasActualOut ? formatSignedMoney(profitMetrics.revVariance) : '—' }}
                  </td>
                </tr>

                <tr v-if="canViewInvCost" class="hover:bg-slate-50/70">
                  <td class="px-4 py-2.5 font-medium text-slate-700">销售成本</td>
                  <td class="px-4 py-2.5 text-right tabular-nums text-slate-900">¥{{ formatMoney(profitMetrics.estCost) }}</td>
                  <td class="px-4 py-2.5 text-right tabular-nums text-slate-700">
                    {{ profitMetrics.hasActualOut ? `¥${formatMoney(profitMetrics.outCost)}` : '—' }}
                  </td>
                  <td class="px-4 py-2.5 text-right tabular-nums text-slate-500">
                    {{ profitMetrics.hasReturn ? `-¥${formatMoney(profitMetrics.retCost)}` : '—' }}
                  </td>
                  <td class="px-4 py-2.5 text-right tabular-nums font-medium text-slate-900">
                    {{ profitMetrics.hasActualOut ? `¥${formatMoney(profitMetrics.netCost)}` : '—' }}
                  </td>
                  <td
                    class="px-4 py-2.5 text-right tabular-nums"
                    :class="
                      !profitMetrics.hasActualOut
                        ? 'text-slate-400'
                        : profitMetrics.costVariance <= 0
                          ? 'text-emerald-700'
                          : 'text-red-600'
                    "
                  >
                    {{ profitMetrics.hasActualOut ? formatSignedMoney(profitMetrics.costVariance) : '—' }}
                  </td>
                </tr>

                <tr class="bg-slate-50/80 font-semibold">
                  <td class="px-4 py-2.5 text-slate-900">毛利额</td>
                  <td class="px-4 py-2.5 text-right tabular-nums text-slate-900">¥{{ formatMoney(profitMetrics.estProfit) }}</td>
                  <td class="px-4 py-2.5 text-right tabular-nums text-slate-800">
                    {{ profitMetrics.hasActualOut ? `¥${formatMoney(profitMetrics.outProfit)}` : '—' }}
                  </td>
                  <td class="px-4 py-2.5 text-right tabular-nums text-slate-500">
                    {{ profitMetrics.hasReturn ? `-¥${formatMoney(profitMetrics.retProfit)}` : '—' }}
                  </td>
                  <td
                    class="px-4 py-2.5 text-right tabular-nums"
                    :class="!profitMetrics.hasActualOut ? 'text-slate-400' : profitMetrics.netProfit >= 0 ? 'text-emerald-700' : 'text-red-600'"
                  >
                    {{ profitMetrics.hasActualOut ? `¥${formatMoney(profitMetrics.netProfit)}` : '—' }}
                  </td>
                  <td
                    class="px-4 py-2.5 text-right tabular-nums"
                    :class="
                      !profitMetrics.hasActualOut
                        ? 'text-slate-400'
                        : profitMetrics.profitVariance >= 0
                          ? 'text-emerald-700'
                          : 'text-red-600'
                    "
                  >
                    {{ profitMetrics.hasActualOut ? formatSignedMoney(profitMetrics.profitVariance) : '—' }}
                  </td>
                </tr>

                <tr class="hover:bg-slate-50/70">
                  <td class="px-4 py-2.5 font-medium text-slate-700">毛利率</td>
                  <td class="px-4 py-2.5 text-right tabular-nums text-slate-900">{{ profitMetrics.estMarginRate.toFixed(2) }}%</td>
                  <td class="px-4 py-2.5 text-right tabular-nums text-slate-700">
                    {{ profitMetrics.outMarginRate !== null ? `${profitMetrics.outMarginRate.toFixed(2)}%` : '—' }}
                  </td>
                  <td class="px-4 py-2.5 text-right tabular-nums text-slate-400">—</td>
                  <td class="px-4 py-2.5 text-right tabular-nums font-medium text-slate-900">
                    {{ profitMetrics.netMarginRate !== null ? `${profitMetrics.netMarginRate.toFixed(2)}%` : '—' }}
                  </td>
                  <td
                    class="px-4 py-2.5 text-right tabular-nums"
                    :class="
                      profitMetrics.marginRateDiff === null
                        ? 'text-slate-400'
                        : profitMetrics.marginRateDiff >= 0
                          ? 'text-emerald-700'
                          : 'text-red-600'
                    "
                  >
                    {{ profitMetrics.marginRateDiff !== null ? formatSignedPp(profitMetrics.marginRateDiff) : '—' }}
                  </td>
                </tr>
              </tbody>
            </table>
          </div>
        </div>
      </template>

      <template #tab-changes>
        <template v-if="currentOrder">
          <div class="mb-3 flex items-center justify-between text-xs text-slate-500">
            <span>共关联 {{ orderChanges.length }} 张销售订单变更单</span>
            <el-button
              v-if="canContinueOrder(currentOrder)"
              v-perm="'sal:order_change:add'"
              size="small"
              class="!border-dashed"
              :icon="Plus"
              @click="goOrderChange(currentOrder)"
            >
              发起新变更
            </el-button>
          </div>
          <el-empty v-if="!orderChanges.length" description="本订单暂无变更记录" :image-size="60" />
          <div v-else class="overflow-hidden rounded-[10px] border border-slate-200">
            <el-table :data="orderChanges" class="erp-bill-table" size="small">
              <el-table-column prop="changeSeq" label="次序" width="76" align="center">
                <template #default="{ row }">
                  <span class="text-slate-500">第 {{ row.changeSeq }} 次</span>
                </template>
              </el-table-column>
              <el-table-column prop="billNo" label="变更单号" width="170">
                <template #default="{ row }">
                  <el-link type="primary" class="font-mono text-xs" @click="viewChangeBill(row)">{{ row.billNo }}</el-link>
                </template>
              </el-table-column>
              <el-table-column label="变更日期" width="110">
                <template #default="{ row }">
                  <span class="erp-num">{{ formatDate(row.billDate) }}</span>
                </template>
              </el-table-column>
              <el-table-column label="数量变化" width="150" align="right">
                <template #default="{ row }">
                  <span class="erp-num">{{ formatQty(row.oldTotalQty) }} → {{ formatQty(row.newTotalQty) }}</span>
                </template>
              </el-table-column>
              <el-table-column v-if="canViewSalPrice" label="含税总额变化" width="190" align="right">
                <template #default="{ row }">
                  <span class="erp-num">¥{{ formatMoney(row.oldAmountWithTax) }} → ¥{{ formatMoney(row.newAmountWithTax) }}</span>
                </template>
              </el-table-column>
              <el-table-column prop="changeReason" label="变更原因" min-width="150" show-overflow-tooltip />
              <el-table-column label="状态" width="96" align="center">
                <template #default="{ row }">
                  <el-tag :type="metaOf(DOC_STATUS_OPTIONS, row.docStatus).type" size="small">
                    {{ metaOf(DOC_STATUS_OPTIONS, row.docStatus).label }}
                  </el-tag>
                </template>
              </el-table-column>
            </el-table>
          </div>
        </template>
      </template>
    </DocBodyCard>

    <StockPickerDialog
      v-model="stockPickerVisible"
      :fetcher="fetchStockOptions"
      :warehouse-id="form.warehouseId"
      :warehouses="pickerWarehouses"
      :item-id="stockPickerItemId"
      :item-label="stockPickerItemLabel"
      :selectable="!readonly"
      @confirm="onStockPickConfirm"
    />

    <LineChangeDrawer
      v-model="lineChangeVisible"
      src-type="sal_order"
      :src-line-id="lineChangeLineId"
      :item-label="lineChangeLabel"
    />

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
  </div>
</template>
