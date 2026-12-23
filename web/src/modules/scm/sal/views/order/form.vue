<script setup lang="ts">
import { hasPerm } from '@/kernel/directives/perm'
/**
 * 销售订单表单主体（新建 / 编辑共用，专属页面 edit/index.vue 使用）。
 * 通过 defineExpose 暴露 save/submit/isDirty；保存成功后 emit('saved', order) 由页面跳转回列表。
 */
import { computed, onActivated, onMounted, reactive, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import { Refresh } from '@element-plus/icons-vue'
import { useAuthStore } from '@/kernel/stores/auth'
import {
  calcDocPricing,
  syncPricesOnTaxModeChange,
  TaxModeSwitch,
  DocAuditInfo,
  DocColumnSelector,
  DocAttachmentsPanel,
  DocTraceGraph,
  DocLogsPanel,
  useColumnConfig,
  useFieldPerm,
  type DocSourceRef,
  type DocTotalItem,
} from '@/erp-kit'
import LineChangeDrawer from '../../components/LineChangeDrawer.vue'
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
  'sal_order_form_lines',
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
    { key: 'compact', label: '精简', keys: ['item', 'qty', 'priceWithTax', 'amountWithTax'] },
    {
      key: 'finance',
      label: '价税财务',
      keys: ['item', 'qty', 'price', 'priceWithTax', 'taxRate', 'discountRate', 'amount', 'taxAmount', 'amountWithTax'],
    },
    { key: 'delivery', label: '交付执行', keys: ['item', 'qty', 'expectedDate', 'remark'] },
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

const sourceRef = computed<DocSourceRef | null>(() => {
  if (!currentOrder.value?.sourceQuoteId) return null
  return {
    label: '销售报价',
    billNo: sourceQuoteNo.value || currentOrder.value.sourceQuoteId,
  }
})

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
  emit('loaded', null)
  resetStockMap()
  initialSnapshot = snapshot()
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
    if (detail.sourceQuoteId && hasPerm('sal:quotation:list')) {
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
    initialSnapshot = snapshot()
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

function lineShortageQty(line: FormLine): number {
  const stock = lineStock(line)?.data
  if (!stock) return 0
  const avail = Number(stock.availableQty || 0)
  const qty = Number(line.qty || 0)
  return qty > avail ? qty - avail : 0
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
const activeTab = ref('items')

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
  if (!props.orderId || !currentOrder.value) return false
  await ElMessageBox.confirm(
    `确认提交销售订单「${currentOrder.value.billNo}」审批？提交后将按审批流规则流转给对应审批人。`,
    '提交审批',
  )
  const res = await save()
  if (!res) return false
  const submitRes = await submitOrder(props.orderId)
  ElMessage.success(submitRes.docStatus === 'pending' ? '已提交审批，等待审批人处理' : '无审批流，已直接审核通过')
  emit('saved', res)
  return true
}

function isDirty(): boolean {
  if (props.readonly) return false
  return snapshot() !== initialSnapshot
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

defineExpose({ handleSave, handleSubmit, isDirty, saving })
</script>

<template>
  <div v-loading="loading" class="space-y-3">
    <div class="rounded-lg border border-gray-200 bg-white px-4 pt-3.5 pb-3">
    <el-form :model="form" label-width="84px" size="small" :disabled="readonly">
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
        <el-form-item label="币种">
          <el-select v-model="form.currencyCode" style="width: 100%" @change="onCurrencyChange">
            <el-option v-for="c in currencies" :key="c.currencyCode" :label="`${c.currencyCode} ${c.currencyName}`" :value="c.currencyCode" />
            <el-option v-if="!currencies.length" label="CNY 人民币" value="CNY" />
          </el-select>
        </el-form-item>
        <el-form-item label="汇率">
          <el-input v-model="form.exchangeRate" />
        </el-form-item>
        <el-form-item label="整单备注" class="md:col-span-2">
          <el-input v-model="form.remark" placeholder="备注说明" />
        </el-form-item>
      </div>
    </el-form>
      <div v-if="sourceRef || currentOrder" class="mt-1.5 flex flex-wrap items-center gap-x-4 gap-y-1 border-t border-gray-100 pt-2.5 text-xs text-gray-500">
        <span v-if="sourceRef">源单：<span class="font-mono text-gray-700">{{ sourceRef.label }} {{ sourceRef.billNo }}</span></span>
        <span v-if="currentOrder">来源：<b class="font-medium text-gray-700">{{ metaOf(SOURCE_CHANNEL_OPTIONS, currentOrder.sourceChannel || 'manual').label }}</b></span>
      </div>
    </div>

    <div class="rounded-lg border border-gray-200 bg-white px-4 py-3">
      <el-tabs v-model="activeTab" class="erp-doc-body-tabs">
        <el-tab-pane label="单据明细" name="items">
    <div class="flex flex-wrap items-center justify-between gap-2">
      <div class="flex flex-wrap items-center gap-2">
        <el-button
          v-if="!readonly && !currentOrder?.sourceQuoteId && !form.items.some((l) => Boolean(l.srcId || l.srcLineId))"
          size="small"
          type="primary"
          plain
          @click="form.items.push(emptyLine())"
        >
          + 添加明细行
        </el-button>
        <span v-if="!readonly && (currentOrder?.sourceQuoteId || form.items.some((l) => Boolean(l.srcId || l.srcLineId)))" class="text-xs text-amber-600">
          关联销售报价单：已锁定明细物料，禁止追加无源行
        </span>
        <el-button size="small" plain @click="openStockPicker()">库存查询</el-button>
        <el-button size="small" plain :icon="Refresh" :loading="stockRefreshing" @click="refreshAllStocks(true)">
          刷新库存
        </el-button>
        <TaxModeSwitch
          v-model="form.taxIncluded"
          :disabled="readonly"
          @change="(_, prev) => syncPricesOnTaxModeChange(form.items, prev, undefined, form.exchangeRate)"
        />
        <span class="text-xs text-gray-400">· 币种 {{ form.currencyCode }}</span>
      </div>
      <DocColumnSelector
        v-model="lineVisibleKeys"
        :columns="lineColumns"
        :presets="linePresets"
        :active-preset="lineActivePreset"
        @apply-preset="applyLinePreset"
        @reset="resetLineColumns"
      />
    </div>

    <el-table :data="form.items" border stripe size="small">
      <el-table-column type="index" label="#" width="45" align="center" />
      <el-table-column label="物料" min-width="210">
        <template #default="{ row }">
          <template v-if="readonly">
            <div class="text-sm">{{ itemInfoOf(row.itemId) ? `${itemInfoOf(row.itemId)!.itemCode} ${itemInfoOf(row.itemId)!.itemName}` : row.itemId }}</div>
            <div v-if="itemSubLabel(row.itemId)" class="text-xs text-gray-400">{{ itemSubLabel(row.itemId) }}</div>
          </template>
          <el-select
            v-else
            v-model="row.itemId"
            filterable
            :disabled="Boolean(row.srcLineId)"
            :title="row.srcLineId ? '关联上游报价单行，禁止更换物料' : undefined"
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
              <el-button link type="primary" size="small" @click="openStockPicker(row)">明细</el-button>
            </div>
            <div v-if="hasStockDiff(row)" class="text-[11px] leading-none text-gray-400">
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
      <el-table-column v-if="readonly && currentOrder" label="变更状态" width="100" align="center">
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
          <span v-if="readonly" class="tabular-nums font-medium">{{ formatQty(row.qty) }}</span>
          <el-input v-else v-model="row.qty" size="small" @change="onQtyChange(row)" />
        </template>
      </el-table-column>
      <el-table-column v-if="readonly && currentOrder && isColVisible('executedQty')" label="已出库 / 待出库" width="130" align="right">
        <template #default="{ $index }">
          <span class="tabular-nums text-emerald-700">{{ formatQty(currentOrder?.items?.[$index]?.executedQty) }}</span>
          <span class="mx-1 text-gray-400">/</span>
          <span class="tabular-nums text-amber-700">
            {{ formatQty(Math.max(0, Number(currentOrder?.items?.[$index]?.qty || 0) - Number(currentOrder?.items?.[$index]?.executedQty || 0))) }}
          </span>
        </template>
      </el-table-column>
      <el-table-column v-if="readonly && currentOrder && isColVisible('reservedQty')" label="已锁库" width="95" align="right">
        <template #default="{ $index }">
          <span class="tabular-nums text-blue-700">{{ formatQty(currentOrder?.items?.[$index]?.reservedQty) }}</span>
        </template>
      </el-table-column>
      <el-table-column v-if="isColVisible('warehouse')" label="发货仓" width="125" show-overflow-tooltip>
        <template #default="{ row }">{{ warehouseNameOf(lineWarehouseId(row)) }}</template>
      </el-table-column>
      <el-table-column v-if="isColVisible('expectedDate')" label="承诺交期" width="135">
        <template #default="{ row }">
          <span v-if="readonly" class="tabular-nums">{{ row.expectedDate || '-' }}</span>
          <el-date-picker
            v-else
            v-model="row.expectedDate"
            type="date"
            value-format="YYYY-MM-DD"
            size="small"
            style="width: 100%"
          />
        </template>
      </el-table-column>
      <el-table-column v-if="canViewSalPrice" label="底价(未税)" width="95" align="right">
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
            v-if="!readonly && !form.taxIncluded"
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
            v-if="!readonly && form.taxIncluded"
            v-model="row.priceWithTax"
            size="small"
            @input="row.priceSource = 'manual'"
          />
          <span v-else class="tabular-nums">{{ formatPrice(localPricing?.lines[$index]?.priceWithTax ?? row.priceWithTax) }}</span>
        </template>
      </el-table-column>
      <el-table-column v-if="isColVisible('taxRate')" label="税率%" width="80" align="right">
        <template #default="{ row }">
          <span v-if="readonly" class="tabular-nums">{{ row.taxRate }}%</span>
          <el-input v-else v-model="row.taxRate" size="small" />
        </template>
      </el-table-column>
      <el-table-column v-if="isColVisible('discountRate')" label="折扣%" width="75" align="right">
        <template #default="{ row }">
          <span v-if="readonly" class="tabular-nums">{{ row.discountRate || 0 }}%</span>
          <el-input v-else v-model="row.discountRate" size="small" />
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
          <span v-if="readonly">{{ row.remark || '-' }}</span>
          <el-input v-else v-model="row.remark" size="small" placeholder="备注" />
        </template>
      </el-table-column>
      <el-table-column v-if="!readonly" label="" width="55" align="center" fixed="right">
        <template #default="{ $index }">
          <el-button link type="danger" :disabled="form.items.length <= 1" @click="form.items.splice($index, 1)">删</el-button>
        </template>
      </el-table-column>
    </el-table>

    <div class="mt-3 flex flex-wrap items-center justify-between gap-4 rounded-md border border-slate-200/80 bg-slate-50 px-4 py-2.5 text-sm">
      <div class="flex flex-wrap items-center gap-3 text-xs text-gray-500">
        <template v-if="canViewMargin && currentOrder && currentOrder.estProfit !== undefined">
          <span>
            预估毛利(未税)：
            <b class="tabular-nums font-semibold" :class="Number(currentOrder.estProfit || 0) >= 0 ? 'text-emerald-700' : 'text-red-600'">
              ¥{{ formatMoney(currentOrder.estProfit) }}
            </b>
            <span class="ml-1 tabular-nums text-gray-600">({{ Number(currentOrder.estMarginRate || 0).toFixed(2) }}%)</span>
          </span>
          <span v-if="canViewInvCost && currentOrder.estCost !== undefined" class="tabular-nums text-gray-400">
            · 预估成本 ¥{{ formatMoney(currentOrder.estCost) }}
          </span>
          <span v-if="!readonly" class="text-gray-400">（保存后按最新成本重算，审核时固化快照）</span>
        </template>
      </div>
      <div class="flex flex-wrap items-center gap-6">
        <div
          v-for="(item, idx) in totalBarItems"
          :key="idx"
          :class="item.highlight ? 'text-base text-blue-700' : item.muted ? 'text-gray-500' : 'text-gray-700'"
        >
          <span>{{ item.label }}：</span>
          <span class="tabular-nums" :class="item.highlight ? 'font-bold' : 'font-semibold'">{{ item.value }}</span>
        </div>
      </div>
    </div>
          <DocAuditInfo v-if="currentOrder" :doc="currentOrder" />
        </el-tab-pane>
        <el-tab-pane v-if="currentOrder && canViewMargin" label="预估 vs 实际毛利" name="variance">
          <div class="grid grid-cols-2 gap-4 rounded-lg border border-gray-100 bg-gray-50 p-4 text-sm md:grid-cols-4">
            <div>
              <div class="text-xs text-gray-500">预估收入(未税)</div>
              <div class="mt-1 text-base font-bold tabular-nums">¥{{ formatMoney(currentOrder.estRevenue) }}</div>
            </div>
            <div>
              <div class="text-xs text-gray-500">预估成本(未税) / 预估毛利(未税)</div>
              <div class="mt-1 text-base font-semibold tabular-nums text-blue-700">
                ¥{{ formatMoney(currentOrder.estCost) }} / ¥{{ formatMoney(currentOrder.estProfit) }}
              </div>
              <div class="text-xs text-gray-400">毛利率 {{ Number(currentOrder.estMarginRate || 0).toFixed(2) }}%</div>
            </div>
            <div>
              <div class="text-xs text-gray-500">实际净收入(未税) / 实际成本(未税)</div>
              <div class="mt-1 text-base font-semibold tabular-nums text-amber-700">
                ¥{{ formatMoney(currentOrder.actualNetRevenue) }} / ¥{{ formatMoney(currentOrder.actualNetCost) }}
              </div>
            </div>
            <div>
              <div class="text-xs text-gray-500">实际净毛利(未税) / 较预估偏差</div>
              <div class="mt-1 text-base font-bold tabular-nums text-emerald-700">
                ¥{{ formatMoney(currentOrder.actualNetProfit) }}
                <span class="ml-1 text-xs">({{ Number(currentOrder.profitVariance || 0) >= 0 ? '+' : '' }}{{ formatMoney(currentOrder.profitVariance) }})</span>
              </div>
            </div>
          </div>
        </el-tab-pane>
        <el-tab-pane v-if="currentOrder" :label="`变更记录${orderChanges.length ? ` (${orderChanges.length})` : ''}`" name="changes">
          <div class="mb-2 flex items-center justify-between">
            <span class="text-xs text-gray-500">共关联 {{ orderChanges.length }} 张销售订单变更单</span>
            <el-button
              v-if="canContinueOrder(currentOrder)"
              v-perm="'sal:order_change:add'"
              size="small"
              type="warning"
              plain
              @click="goOrderChange(currentOrder)"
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
        </el-tab-pane>
        <el-tab-pane v-if="currentOrder" label="凭证附件" name="attachments">
          <DocAttachmentsPanel
            v-if="activeTab === 'attachments'"
            bill-type="sal_order"
            :bill-id="currentOrder.id"
            :bill-no="currentOrder.billNo"
            :readonly="readonly"
          />
        </el-tab-pane>
        <el-tab-pane v-if="currentOrder" label="关联追溯" name="trace">
          <DocTraceGraph v-if="activeTab === 'trace'" bill-type="sal_order" :bill-id="currentOrder.id" embedded />
        </el-tab-pane>
        <el-tab-pane v-if="currentOrder" label="操作日志" name="logs">
          <DocLogsPanel v-if="activeTab === 'logs'" bill-type="sal_order" :bill-id="currentOrder.id" />
        </el-tab-pane>
      </el-tabs>
    </div>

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

<style scoped>
.erp-doc-body-tabs :deep(.el-tabs__header) {
  margin-bottom: 12px;
}
</style>
