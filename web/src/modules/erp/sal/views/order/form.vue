<script setup lang="ts">
import { hasPerm } from '@/kernel/directives/perm'
/**
 * 销售订单表单主体（新建 / 编辑共用，专属页面 edit/index.vue 使用）。
 * 通过 defineExpose 暴露 save/submit/isDirty；保存成功后 emit('saved', order) 由页面跳转回列表。
 */
import { computed, onActivated, onMounted, reactive, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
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
  ERP_FIELD_PERMS,
  RemoteSelect,
  useColumnConfig,
  useFieldPerm,
  type DocBodyTabDef,
  type DocTotalItem,
  type RemoteSelectFallback,
} from '@/erp-kit'
import LineChangeDrawer from '../../../components/LineChangeDrawer.vue'
import StockPickerDialog, {
  type StockPickLine,
  type StockPickQuery,
} from '../../../components/StockPickerDialog.vue'
import LineStockCell from '../../../components/LineStockCell.vue'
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
  pageSalCustomerOptions,
  pageSalItemOptions,
  PRICE_SOURCE_OPTIONS,
  SOURCE_CHANNEL_OPTIONS,
  submitOrder,
  todayStr,
  updateOrder,
  type SalCurrencyOption,
  type SalCustomerOption,
  type SalHistoryPriceItem,
  type SalItemOption,
  type SalOrder,
  type SalOrderChange,
  type SalOrderStock,
  type SalOrgDept,
  type SalOrgUser,
  type SalPaymentTermOption,
  type SalTaxRateOption,
  type SalWarehouseOption,
} from '@/modules/erp/sal/api'

const props = withDefaults(
  defineProps<{
    /** 空表示新建，否则为编辑/查看的订单 ID */
    orderId?: string
    /** 复制来源单据 ID（仅新建态有效） */
    copyFromId?: string
    /** 是否只读查看模式 */
    readonly?: boolean
  }>(),
  { orderId: '', copyFromId: '', readonly: false },
)

const emit = defineEmits<{
  (e: 'saved', order: SalOrder): void
  (e: 'loaded', order: SalOrder | null): void
  (e: 'loading', v: boolean): void
  (e: 'dirtyChange', dirty: boolean): void
  (e: 'sourceQuoteNo', billNo: string): void
}>()

const { t } = useI18n()
const router = useRouter()
const authStore = useAuthStore()
const { canViewSalPrice, canViewInvCost, canViewMargin } = useFieldPerm()

const loading = ref(false)
const saving = ref(false)

interface ItemDisplayMeta {
  id: string
  itemCode: string
  itemName: string
  spec?: string
  baseUnitId?: string
  baseUnitName?: string
  refSalPrice?: string | number | null
}

const warehouses = ref<SalWarehouseOption[]>([])
const currencies = ref<SalCurrencyOption[]>([])
const taxRates = ref<SalTaxRateOption[]>([])
const orgUsers = ref<SalOrgUser[]>([])
const orgDepts = ref<SalOrgDept[]>([])
const paymentTerms = ref<SalPaymentTermOption[]>([])
const selectedCustomerMeta = ref<SalCustomerOption | null>(null)
const itemCacheMap = reactive<Record<string, ItemDisplayMeta>>({})
const coreRefsLoaded = ref(false)
const deptsLoaded = ref(false)
const deptsLoading = ref(false)
const usersLoaded = ref(false)
const usersLoading = ref(false)
const paymentTermsLoaded = ref(false)
const paymentTermsLoading = ref(false)

const sourceQuoteNo = ref('')
const currentOrder = ref<SalOrder | null>(null)
const orderChanges = ref<SalOrderChange[]>([])
const activeTab = ref('items')
const lineStatusFilter = ref<'all' | 'open' | 'done' | 'changed'>('all')

function cacheItemMeta(meta: Partial<ItemDisplayMeta> & { id?: string }) {
  if (!meta?.id) return
  const prev = itemCacheMap[meta.id]
  itemCacheMap[meta.id] = {
    id: meta.id,
    itemCode: meta.itemCode || prev?.itemCode || '',
    itemName: meta.itemName || prev?.itemName || '',
    spec: meta.spec ?? prev?.spec,
    baseUnitId: meta.baseUnitId || prev?.baseUnitId,
    baseUnitName: meta.baseUnitName || prev?.baseUnitName,
    refSalPrice: meta.refSalPrice ?? prev?.refSalPrice,
  }
}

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
    { key: 'item', get label() { return t('sal.common.itemCodeName') }, get group() { return t('sal.common.colGroup.core') }, locked: true },
    { key: 'spec', get label() { return t('sal.common.spec') }, get group() { return t('sal.common.colGroup.core') }, defaultVisible: false },
    { key: 'unit', get label() { return t('sal.common.unit') }, get group() { return t('sal.common.colGroup.core') }, defaultVisible: false },
    { key: 'qty', get label() { return t('sal.order.salesQty') }, get group() { return t('sal.common.colGroup.core') }, locked: true },
    { key: 'executedQty', get label() { return t('sal.order.executedQty') }, get group() { return t('sal.common.colGroup.execution') }, defaultVisible: true },
    { key: 'warehouse', get label() { return t('sal.order.colWarehouse') }, get group() { return t('sal.common.colGroup.execution') }, defaultVisible: false },
    { key: 'expectedDate', get label() { return t('sal.order.expectedDate') }, get group() { return t('sal.common.colGroup.execution') }, defaultVisible: true },
    { key: 'price', get label() { return t('sal.common.price') }, get group() { return t('sal.common.colGroup.finance') }, defaultVisible: false, perm: ERP_FIELD_PERMS.SAL_PRICE },
    { key: 'priceWithTax', get label() { return t('sal.common.priceWithTax') }, get group() { return t('sal.common.colGroup.finance') }, defaultVisible: true, perm: ERP_FIELD_PERMS.SAL_PRICE },
    { key: 'floorPrice', get label() { return t('sal.common.floorPrice') }, get group() { return t('sal.common.colGroup.finance') }, defaultVisible: false, perm: ERP_FIELD_PERMS.SAL_PRICE },
    { key: 'priceSource', get label() { return t('sal.common.priceSource') }, get group() { return t('sal.common.colGroup.finance') }, defaultVisible: false, perm: ERP_FIELD_PERMS.SAL_PRICE },
    { key: 'taxRate', get label() { return t('sal.common.taxRatePct') }, get group() { return t('sal.common.colGroup.finance') }, defaultVisible: true },
    { key: 'discountRate', get label() { return t('sal.common.discountRatePct') }, get group() { return t('sal.common.colGroup.finance') }, defaultVisible: false, perm: ERP_FIELD_PERMS.SAL_PRICE },
    { key: 'amount', get label() { return t('sal.common.amount') }, get group() { return t('sal.common.colGroup.finance') }, defaultVisible: false, perm: ERP_FIELD_PERMS.SAL_PRICE },
    { key: 'taxAmount', get label() { return t('sal.common.taxAmount') }, get group() { return t('sal.common.colGroup.finance') }, defaultVisible: false, perm: ERP_FIELD_PERMS.SAL_PRICE },
    { key: 'amountWithTax', get label() { return t('sal.common.amountWithTax') }, get group() { return t('sal.common.colGroup.finance') }, defaultVisible: true, perm: ERP_FIELD_PERMS.SAL_PRICE },
    { key: 'historyPrice', get label() { return t('sal.order.historyPrice') }, get group() { return t('sal.common.colGroup.other') }, defaultVisible: false, perm: ERP_FIELD_PERMS.SAL_PRICE },
    { key: 'remark', get label() { return t('sal.common.lineRemark') }, get group() { return t('sal.common.colGroup.other') }, defaultVisible: false },
  ],
  [
    { key: 'all', get label() { return t('sal.common.preset.all') }, keys: '*' },
    { key: 'compact', get label() { return t('sal.common.preset.compact') }, keys: ['item', 'qty', 'executedQty', 'expectedDate', 'priceWithTax', 'taxRate', 'amountWithTax'] },
    {
      key: 'finance',
      get label() { return t('sal.common.preset.finance') },
      keys: ['item', 'qty', 'price', 'priceWithTax', 'floorPrice', 'priceSource', 'taxRate', 'discountRate', 'amount', 'taxAmount', 'amountWithTax'],
    },
    { key: 'delivery', get label() { return t('sal.common.preset.delivery') }, keys: ['item', 'qty', 'executedQty', 'warehouse', 'expectedDate', 'remark'] },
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
  selectedCustomerMeta.value = null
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
    sourceQuoteNo.value = detail.sourceQuoteNo || ''
    emit('sourceQuoteNo', sourceQuoteNo.value)
    if (detail.sourceQuoteId && !sourceQuoteNo.value && hasPerm('sal:quotation:list')) {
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
      items: (detail.items || []).map((it) => {
        cacheItemMeta({
          id: it.itemId,
          itemCode: it.itemCode,
          itemName: it.itemName,
          spec: it.spec,
          baseUnitId: it.unitId,
          baseUnitName: it.unitName,
        })
        return {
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
        }
      }),
    })
    if (detail.customerId && (detail.customerName || detail.customerCode)) {
      selectedCustomerMeta.value = {
        id: detail.customerId,
        customerCode: detail.customerCode || '',
        customerName: detail.customerName || '',
      }
    }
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

/** 仅加载新建/编辑首屏必需的极小字典（仓库/币种/税率），不拉客户/物料/库位/部门/人员。 */
async function ensureCoreRefs() {
  if (coreRefsLoaded.value) return
  const orgRes = await listSalOrgOptions(['warehouses', 'currencies', 'taxRates']).catch(() => ({
    warehouses: [] as SalWarehouseOption[],
    currencies: [] as SalCurrencyOption[],
    taxRates: [] as SalTaxRateOption[],
  }))
  warehouses.value = orgRes?.warehouses || []
  currencies.value = orgRes?.currencies || []
  taxRates.value = orgRes?.taxRates || []
  coreRefsLoaded.value = true
}

async function ensureDeptsLoaded(visible: boolean) {
  if (!visible || deptsLoaded.value || deptsLoading.value) return
  deptsLoading.value = true
  try {
    const res = await listSalOrgOptions(['depts']).catch(() => ({ depts: [] as SalOrgDept[] }))
    orgDepts.value = res?.depts || []
    deptsLoaded.value = true
  } finally {
    deptsLoading.value = false
  }
}

async function ensureUsersLoaded(visible: boolean) {
  if (!visible || usersLoaded.value || usersLoading.value) return
  usersLoading.value = true
  try {
    const res = await listSalOrgOptions(['users']).catch(() => ({ users: [] as SalOrgUser[] }))
    orgUsers.value = res?.users || []
    usersLoaded.value = true
  } finally {
    usersLoading.value = false
  }
}

async function ensurePaymentTermsLoaded(visible: boolean) {
  if (!visible || paymentTermsLoaded.value || paymentTermsLoading.value) return
  paymentTermsLoading.value = true
  try {
    const res = await listSalOrgOptions(['paymentTerms']).catch(() => ({ paymentTerms: [] as SalPaymentTermOption[] }))
    paymentTerms.value = res?.paymentTerms || []
    paymentTermsLoaded.value = true
  } finally {
    paymentTermsLoading.value = false
  }
}

function fetchCustomerPage(params: { keyword: string; page: number; pageSize: number }) {
  return pageSalCustomerOptions(params)
}

function fetchItemPage(params: { keyword: string; page: number; pageSize: number }) {
  return pageSalItemOptions(params)
}

async function loadCopyFrom(id: string) {
  loading.value = true
  emit('loading', true)
  try {
    const detail = await getOrder(id)
    currentOrder.value = null
    orderChanges.value = []
    sourceQuoteNo.value = ''
    emit('sourceQuoteNo', '')
    emit('loaded', null)
    Object.assign(form, {
      billDate: todayStr(),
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
      items: (detail.items || []).map((it) => {
        cacheItemMeta({
          id: it.itemId,
          itemCode: it.itemCode,
          itemName: it.itemName,
          spec: it.spec,
          baseUnitId: it.unitId,
          baseUnitName: it.unitName,
        })
        return {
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
          warehouseId: detail.warehouseId || it.warehouseId || '',
          srcType: '',
          srcId: null,
          srcLineId: null,
          remark: it.remark || '',
        }
      }),
    })
    if (detail.customerId && (detail.customerName || detail.customerCode)) {
      selectedCustomerMeta.value = {
        id: detail.customerId,
        customerCode: detail.customerCode || '',
        customerName: detail.customerName || '',
      }
    }
    if (!form.items.length) form.items.push(emptyLine())
    resetStockMap()
    refreshAllStocks()
    initialSnapshot = snapshot()
    emit('dirtyChange', true)
  } finally {
    loading.value = false
    emit('loading', false)
  }
}

let firstActivation = true
let mountedReady = false
onMounted(async () => {
  if (props.orderId) {
    // 只读查看态不请求任何 org-options；编辑态并行拉取核心小字典（仓库/币种/税率）与订单详情
    if (props.readonly) {
      await loadOrder(props.orderId)
    } else {
      await Promise.all([ensureCoreRefs(), loadOrder(props.orderId)])
    }
  } else if (props.copyFromId) {
    await Promise.all([ensureCoreRefs(), loadCopyFrom(props.copyFromId)])
  } else {
    await ensureCoreRefs()
    resetForCreate()
  }
  mountedReady = true
})

watch(
  () => props.readonly,
  (isReadonly) => {
    if (!isReadonly) {
      void ensureCoreRefs()
    }
  },
)

watch(
  () => [props.orderId, props.copyFromId] as const,
  async ([id, copyId], [oldId, oldCopy]) => {
    if (!mountedReady || (id === oldId && copyId === oldCopy)) return
    if (id) {
      if (props.readonly) {
        await loadOrder(id)
      } else {
        await Promise.all([ensureCoreRefs(), loadOrder(id)])
      }
    } else if (copyId) {
      await Promise.all([ensureCoreRefs(), loadCopyFrom(copyId)])
    } else {
      await ensureCoreRefs()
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

function onCustomerChange(_val?: string, item?: SalCustomerOption) {
  if (item) {
    selectedCustomerMeta.value = item
  }
  for (const line of form.items) {
    if (!line.itemId) continue
    if (Number(line.price || 0) === 0 || line.priceSource !== 'manual') {
      void fillOrderLinePrice(line, true)
    }
  }
}

function onItemChange(line: FormLine, selected?: SalItemOption) {
  if (selected) {
    cacheItemMeta({
      id: selected.id,
      itemCode: selected.itemCode,
      itemName: selected.itemName,
      spec: selected.spec,
      baseUnitId: selected.baseUnitId,
      baseUnitName: selected.baseUnitName,
      refSalPrice: selected.refSalPrice,
    })
  }
  void refreshLineStock(line)
  const info = itemInfoOf(line.itemId)
  if (!info) return
  if (info.baseUnitId) line.unitId = info.baseUnitId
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
    stockMap[key] = { loading: false, error: e?.message || t('sal.order.stockQueryFailed') }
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
      stockMap[p.key] = data ? { loading: false, data } : { loading: false, error: t('sal.order.stockNoData') }
    }
  } catch (e: any) {
    const msg = e?.message || t('sal.order.stockQueryFailed')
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
  if (currentOrder.value?.warehouseId === id && currentOrder.value?.warehouseName) {
    return currentOrder.value.warehouseName
  }
  return warehouses.value.find((w) => w.id === id)?.whName || '-'
}

function itemInfoOf(itemId?: string): ItemDisplayMeta | undefined {
  return itemId ? itemCacheMap[itemId] : undefined
}

function itemFallbackOf(itemId?: string): RemoteSelectFallback | null {
  const info = itemInfoOf(itemId)
  if (!itemId || !info || (!info.itemCode && !info.itemName)) return null
  return {
    value: itemId,
    label: [info.itemCode, info.itemName].filter(Boolean).join(' '),
  }
}

function itemSubLabel(itemId?: string): string {
  const info = itemInfoOf(itemId)
  if (!info) return ''
  return [info.spec, info.baseUnitName].filter(Boolean).join(' · ')
}

function canContinueOrder(order?: SalOrder | null): boolean {
  return Boolean(order && (order.status === 'approved' || order.status === 'in_progress'))
}

function changeTypeLabel(tpe?: string): string {
  if (tpe === 'add') return t('sal.order.changeTypeAdd')
  if (tpe === 'cancel') return t('sal.order.changeTypeCancel')
  if (tpe === 'modify') return t('sal.order.changeTypeModify')
  return t('sal.order.changeTypeOriginal')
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
  const info = itemInfoOf(line.itemId)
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
      label: ref > 0 ? t('sal.order.refPriceLabelWithTax', { label: meta.label, price: formatPrice(ref) }) : meta.label,
      tip: ref > 0
        ? t('sal.order.refPriceTipWithTax', { price: formatPrice(ref) })
        : t('sal.order.refPriceTipPlain'),
    }
  }
  const tips: Record<string, string> = {
    customer_price_list: t('sal.order.priceSourceTips.customer_price_list'),
    level_price_list: t('sal.order.priceSourceTips.level_price_list'),
    history_so: t('sal.order.priceSourceTips.history_so'),
    manual: t('sal.order.priceSourceTips.manual'),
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
  return {
    selfReserved,
    needExtra,
    avail,
    onHand,
    totalReserved,
    inTransit,
    shortage,
    isDone,
  }
}

// ==================== 库存查询弹窗（快速查询 + 批量加入明细） ====================

const stockPickerVisible = ref(false)
const stockPickerItemId = ref('')
const stockPickerItemLabel = ref('')

function fetchStockOptions(params: StockPickQuery) {
  return listOrderStockOptions(params)
}

async function openStockPicker(line?: FormLine) {
  if (!warehouses.value.length) {
    await ensureCoreRefs()
  }
  stockPickerItemId.value = line?.itemId || ''
  const info = itemInfoOf(line?.itemId)
  stockPickerItemLabel.value = info ? `${info.itemCode} ${info.itemName}`.trim() : ''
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
    const info = itemInfoOf(p.itemId)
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
    ElMessage.success(t('sal.order.stockPickMergedMsg', { added, merged }))
  } else if (added > 0) {
    ElMessage.success(t('sal.order.stockPickAddedMsg', { added }))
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
    { label: t('sal.common.lineCount'), value: form.items.length },
    { label: t('sal.common.totalQty'), value: formatQty(totalQty.value) },
  ]
  if (canViewSalPrice.value && localPricing.value) {
    arr.push(
      { label: t('sal.common.amount'), value: `¥${formatMoney(localPricing.value.amount)}` },
      { label: t('sal.common.taxAmount'), value: `¥${formatMoney(localPricing.value.taxAmount)}`, muted: true },
      { label: t('sal.common.grandTotal'), value: `¥${formatMoney(localPricing.value.amountWithTax)}`, highlight: true },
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
    ElMessage.warning(t('sal.common.selectCustomerWarning'))
    return null
  }
  const validLines = form.items.filter((l) => l.itemId && Number(l.qty) > 0)
  if (!validLines.length) {
    ElMessage.warning(t('sal.order.itemsRequiredWarning'))
    return null
  }
  saving.value = true
  try {
    const payload = buildPayload()
    let res: SalOrder
    if (!props.orderId) {
      res = await createOrder(payload)
      ElMessage.success(t('sal.order.createdMsg'))
    } else {
      res = await updateOrder(props.orderId, payload)
      ElMessage.success(t('sal.order.updatedMsg'))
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
    ? t('sal.order.submitConfirm', { billNo: currentOrder.value.billNo })
    : t('sal.order.submitCreateConfirm')
  await ElMessageBox.confirm(actionTip, t('sal.common.confirmSubmitTitle'))
  const res = await save()
  if (!res) return false
  const submitRes = await submitOrder(res.id)
  ElMessage.success(submitRes.docStatus === 'pending' ? t('sal.common.submittedWaitMsg') : t('sal.common.approvedDirectMsg'))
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
    subs.push({ key: 'open', label: t('sal.order.filterOpen'), count: lineFilterStats.value.open, dotClass: 'is-teal' })
  }
  if (lineFilterStats.value.done > 0) {
    subs.push({ key: 'done', label: t('sal.order.filterDone'), count: lineFilterStats.value.done, dotClass: 'is-green' })
  }
  if (lineFilterStats.value.changed > 0) {
    subs.push({ key: 'changed', label: t('sal.order.filterChanged'), count: lineFilterStats.value.changed, dotClass: 'is-amber' })
  }
  if (subs.length < 2) return []
  return [{ key: 'all' as const, label: t('sal.common.all'), count: lineFilterStats.value.all }, ...subs]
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
    const qty = Number(it.qty || 0)
    const execQty = Number(it.executedQty || 0)
    const rawRes = Number(it.reservedQty || 0)
    total += qty
    executed += execQty
    // 部分出库后剩余仍在库锁定的数量 = max(0, 行锁库量 - 已出库量) 或不超过剩余未出量
    reserved += Math.min(Math.max(0, qty - execQty), Math.max(0, rawRes - execQty))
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
  { name: 'variance', label: t('sal.order.tabVariance'), visible: Boolean(currentOrder.value && canViewMargin.value) },
  {
    name: 'changes',
    label: t('sal.order.tabChanges'),
    count: orderChanges.value.length || undefined,
    visible: Boolean(currentOrder.value),
  },
])

const customerFallback = computed<RemoteSelectFallback | null>(() => {
  if (!form.customerId) return null
  if (selectedCustomerMeta.value && selectedCustomerMeta.value.id === form.customerId) {
    const label = [selectedCustomerMeta.value.customerCode, selectedCustomerMeta.value.customerName].filter(Boolean).join(' ')
    if (label) return { value: form.customerId, label }
  }
  if (currentOrder.value?.customerId === form.customerId && currentOrder.value?.customerName) {
    const label = [currentOrder.value.customerCode, currentOrder.value.customerName].filter(Boolean).join(' ')
    return { value: form.customerId, label }
  }
  return null
})

const customerViewLabel = computed(() => {
  if (currentOrder.value?.customerId === form.customerId && currentOrder.value?.customerName) {
    return currentOrder.value.customerName
  }
  if (selectedCustomerMeta.value?.id === form.customerId) {
    return [selectedCustomerMeta.value.customerCode, selectedCustomerMeta.value.customerName].filter(Boolean).join(' ')
  }
  return ''
})

const warehouseViewLabel = computed(() => {
  if (currentOrder.value?.warehouseId === form.warehouseId && currentOrder.value?.warehouseName) {
    return currentOrder.value.warehouseName
  }
  return warehouses.value.find((w) => w.id === form.warehouseId)?.whName || ''
})

const deptViewLabel = computed(() => {
  const found = orgDepts.value.find((d) => d.id === form.deptId)
  if (found) return found.name
  if (currentOrder.value?.deptId === form.deptId && currentOrder.value?.deptName) {
    return currentOrder.value.deptName
  }
  return ''
})

const ownerViewLabel = computed(() => {
  const u = orgUsers.value.find((x) => x.id === form.ownerId)
  if (u) return `${u.nickname || u.username}${u.deptName ? `（${u.deptName}）` : ''}`
  if (currentOrder.value?.ownerId === form.ownerId && currentOrder.value?.ownerName) {
    return `${currentOrder.value.ownerName}${currentOrder.value.ownerDeptName ? `（${currentOrder.value.ownerDeptName}）` : ''}`
  }
  if (!props.orderId && form.ownerId && authStore.user?.id === form.ownerId) {
    return authStore.user.nickname || authStore.user.username || ''
  }
  return ''
})

const paymentTermViewLabel = computed(() => {
  const pt = paymentTerms.value.find((x) => x.id === form.paymentTermId)
  if (pt) return `${pt.termCode} ${pt.termName}`
  if (currentOrder.value?.paymentTermId === form.paymentTermId && currentOrder.value?.paymentTermName) {
    return [currentOrder.value.paymentTermCode, currentOrder.value.paymentTermName].filter(Boolean).join(' ')
  }
  return ''
})

const deptFallbackOption = computed(() => {
  if (!form.deptId || orgDepts.value.some((d) => d.id === form.deptId)) return null
  return deptViewLabel.value ? { id: form.deptId, name: deptViewLabel.value } : null
})

const ownerFallbackOption = computed(() => {
  if (!form.ownerId || orgUsers.value.some((u) => u.id === form.ownerId)) return null
  return ownerViewLabel.value ? { id: form.ownerId, label: ownerViewLabel.value } : null
})

const paymentTermFallbackOption = computed(() => {
  if (!form.paymentTermId || paymentTerms.value.some((pt) => pt.id === form.paymentTermId)) return null
  return paymentTermViewLabel.value ? { id: form.paymentTermId, label: paymentTermViewLabel.value } : null
})

const sourceChannelLabel = computed(() => {
  if (!currentOrder.value) return t('sal.common.sourceChannelMap.manual')
  return metaOf(SOURCE_CHANNEL_OPTIONS, currentOrder.value.sourceChannel || 'manual').label
})

const auditDoc = computed(() => currentOrder.value)

// ==================== 历史售价弹窗 ====================

const historyVisible = ref(false)
const historyList = ref<SalHistoryPriceItem[]>([])
async function openHistoryPrice(line: FormLine) {
  if (!form.customerId || !line.itemId) {
    ElMessage.warning(t('sal.order.selectCustomerAndItemWarning'))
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
      :progress-label="t('sal.order.progressLabel')"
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
              ? t('sal.order.reservedFullBadge', { reserved: formatQty(execProgress.reserved), unfulfilled: formatQty(execProgress.unfulfilled) })
              : t('sal.order.reservedPartialBadge', { reserved: formatQty(execProgress.reserved), unfulfilled: formatQty(execProgress.unfulfilled) })
          }}
        </span>
      </template>

      <DocKvField
        :label="t('sal.common.customer')"
        required
        :readonly="readonly"
        :locked="!readonly && Boolean(currentOrder?.sourceQuoteId)"
        :value="customerViewLabel"
      >
        <RemoteSelect
          v-model="form.customerId"
          :fetcher="fetchCustomerPage"
          :page-size="10"
          :fallback-option="customerFallback"
          :label-formatter="(c: SalCustomerOption) => `${c.customerCode} ${c.customerName}`"
          :disabled="Boolean(currentOrder?.sourceQuoteId)"
          :placeholder="t('sal.common.selectCustomer')"
          @change="onCustomerChange"
        />
      </DocKvField>
      <DocKvField :label="t('sal.order.colBillDate')" :readonly="readonly" mono :value="form.billDate">
        <el-date-picker v-model="form.billDate" type="date" value-format="YYYY-MM-DD" style="width: 100%" />
      </DocKvField>
      <DocKvField :label="t('sal.order.defaultShippingWarehouse')" :readonly="readonly" :value="warehouseViewLabel">
        <el-select
          v-model="form.warehouseId"
          filterable
          clearable
          :placeholder="t('sal.common.selectWarehouse')"
          style="width: 100%"
          @change="onWarehouseChange"
        >
          <el-option v-for="w in warehouses" :key="w.id" :label="w.whName" :value="w.id" />
        </el-select>
      </DocKvField>
      <DocKvField :label="t('sal.order.expectedDate')" :readonly="readonly" mono :value="form.expectedDate">
        <el-date-picker v-model="form.expectedDate" type="date" value-format="YYYY-MM-DD" style="width: 100%" />
      </DocKvField>

      <DocKvField :label="t('sal.common.salesDept')" :readonly="readonly" :value="deptViewLabel">
        <el-select
          v-model="form.deptId"
          filterable
          clearable
          :loading="deptsLoading"
          :placeholder="t('sal.common.selectSalesDept')"
          style="width: 100%"
          @visible-change="ensureDeptsLoaded"
        >
          <el-option v-if="deptFallbackOption" :key="`__fb_${deptFallbackOption.id}`" :label="deptFallbackOption.name" :value="deptFallbackOption.id" />
          <el-option v-for="d in orgDepts" :key="d.id" :label="d.name" :value="d.id" />
        </el-select>
      </DocKvField>
      <DocKvField :label="t('sal.common.salesOwner')" :readonly="readonly" :value="ownerViewLabel">
        <el-select
          v-model="form.ownerId"
          filterable
          clearable
          :loading="usersLoading"
          :placeholder="t('sal.common.defaultCurrentUser')"
          style="width: 100%"
          @visible-change="ensureUsersLoaded"
        >
          <el-option v-if="ownerFallbackOption" :key="`__fb_${ownerFallbackOption.id}`" :label="ownerFallbackOption.label" :value="ownerFallbackOption.id" />
          <el-option
            v-for="u in orgUsers"
            :key="u.id"
            :label="`${u.nickname || u.username}${u.deptName ? '（' + u.deptName + '）' : ''}`"
            :value="u.id"
          />
        </el-select>
      </DocKvField>
      <DocKvField :label="t('sal.order.planTrackNo')" :readonly="readonly" mono :value="form.planTrackNo">
        <el-input v-model="form.planTrackNo" :placeholder="t('sal.order.planTrackNoPlaceholder')" />
      </DocKvField>
      <DocKvField :label="t('sal.order.paymentTerm')" :readonly="readonly" :value="paymentTermViewLabel">
        <el-select
          v-model="form.paymentTermId"
          clearable
          filterable
          :loading="paymentTermsLoading"
          :placeholder="t('sal.order.selectPaymentTerm')"
          style="width: 100%"
          @visible-change="ensurePaymentTermsLoaded"
        >
          <el-option
            v-if="paymentTermFallbackOption"
            :key="`__fb_${paymentTermFallbackOption.id}`"
            :label="paymentTermFallbackOption.label"
            :value="paymentTermFallbackOption.id"
          />
          <el-option
            v-for="pt in paymentTerms"
            :key="pt.id"
            :label="`${pt.termCode} ${pt.termName}${pt.creditDays ? t('sal.order.creditDaysSuffix', { days: pt.creditDays }) : ''}`"
            :value="pt.id"
          />
        </el-select>
      </DocKvField>

      <DocKvField
        :label="t('sal.common.currencyAndRate')"
        :hint="t('sal.common.currencyAndRateHint')"
        :readonly="readonly"
        mono
        :value="t('sal.common.currencyRateDisplay', { code: form.currencyCode, rate: form.exchangeRate })"
      >
        <div class="flex w-full items-center gap-1.5">
          <el-select v-model="form.currencyCode" class="min-w-0 flex-1" @change="onCurrencyChange">
            <el-option v-for="c in currencies" :key="c.currencyCode" :label="`${c.currencyCode} ${c.currencyName}`" :value="c.currencyCode" />
            <el-option v-if="!currencies.length" :label="t('sal.common.currencyCny')" value="CNY" />
          </el-select>
          <el-input v-model="form.exchangeRate" class="!w-20 shrink-0" :placeholder="t('sal.common.exchangeRate')" />
        </div>
      </DocKvField>
      <DocKvField :label="t('sal.common.sourceChannel')" readonly locked :value="sourceChannelLabel" />
      <DocKvField :label="t('sal.common.headerRemark')" :span="2" :readonly="readonly" :value="form.remark">
        <el-input v-model="form.remark" :placeholder="t('sal.common.remarkPlaceholder')" />
      </DocKvField>
    </DocHeaderCard>

    <DocBodyCard
      v-model="activeTab"
      bill-type="sal_order"
      :bill-id="currentOrder?.id"
      :bill-no="currentOrder?.billNo"
      :readonly="readonly"
      :items-label="t('sal.order.itemsLabel')"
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
          <span v-if="canViewSalPrice" class="text-xs text-slate-400">{{ t('sal.common.currencyPrefix', { code: form.currencyCode }) }}</span>
          <span class="h-4 w-px bg-slate-200" />
          <el-button size="small" plain @click="openStockPicker()">{{ t('sal.order.stockQueryBtn') }}</el-button>
          <el-button size="small" plain :icon="Refresh" :loading="stockRefreshing" @click="refreshAllStocks(true)">
            {{ t('sal.order.stockRefreshBtn') }}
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
            {{ t('sal.common.addLinePlain') }}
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
        <el-table-column :label="t('sal.common.item')" min-width="230" fixed="left">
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
            <RemoteSelect
              v-else
              v-model="row.itemId"
              :fetcher="fetchItemPage"
              :page-size="10"
              :fallback-option="itemFallbackOf(row.itemId)"
              :label-formatter="(it: SalItemOption) => `${it.itemCode} ${it.itemName}`"
              size="small"
              :placeholder="t('sal.common.selectItem')"
              class="erp-cell-select w-full"
              @change="(_val, item) => onItemChange(row, item)"
            />
          </template>
        </el-table-column>
        <el-table-column :label="t('sal.common.unit')" width="56" align="center">
          <template #default="{ row }">
            <span class="text-slate-500">{{ itemInfoOf(row.itemId)?.baseUnitName || '—' }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="readonly && currentOrder && lineFilterStats.changed > 0" :label="t('sal.order.changeStatusCol')" width="96" align="center">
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
        <el-table-column :label="t('sal.order.stockCol')" width="160" align="right">
          <template #default="{ row }">
            <LineStockCell
              :item-id="row.itemId"
              :placeholder="row.itemId && !lineWarehouseId(row) ? t('sal.order.selectWhFirst') : ''"
              :loading="Boolean(lineStock(row)?.loading)"
              :error="lineStock(row)?.error"
              :detail="
                lineStock(row)?.data
                  ? {
                      availableQty: lineStockSummary(row).avail,
                      onHandQty: lineStockSummary(row).onHand,
                      reservedQty: lineStockSummary(row).totalReserved,
                      inTransitQty: lineStockSummary(row).inTransit,
                      expectedInQty: Number((lineStock(row)?.data as any)?.expectedInQty || 0),
                    }
                  : null
              "
              :req-qty="lineStockSummary(row).needExtra"
              :done="lineStockSummary(row).isDone"
              :done-text="t('sal.order.stockDone')"
              :self-reserved="lineStockSummary(row).selfReserved"
              :shortage="lineStockSummary(row).shortage"
              :show-detail-link="Boolean(row.itemId && lineWarehouseId(row))"
              :detail-label="t('sal.order.stockDetailBtn')"
              mode="out"
              @detail="openStockPicker(row)"
            />
          </template>
        </el-table-column>
        <el-table-column v-if="isColVisible('warehouse')" :label="t('sal.order.colWarehouse')" width="124" show-overflow-tooltip>
          <template #default="{ row }">{{ warehouseNameOf(lineWarehouseId(row)) }}</template>
        </el-table-column>
        <el-table-column :label="t('sal.order.orderQty')" width="100" align="right">
          <template #default="{ row }">
            <strong v-if="readonly" class="erp-num font-semibold text-slate-900">{{ formatQty(row.qty) }}</strong>
            <el-input v-else v-model="row.qty" size="small" class="erp-cell-input is-num" @change="onQtyChange(row)" />
          </template>
        </el-table-column>
        <el-table-column v-if="canViewSalPrice && (isColVisible('price') || (!readonly && !form.taxIncluded))" :label="t('sal.common.price')" width="112" align="right">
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
              <el-tooltip v-if="row.belowFloor" :content="t('sal.order.belowFloorTooltip', { price: formatPrice(row.floorPrice) })">
                <el-tag type="danger" size="small" effect="plain" class="!h-4 !px-1 !text-[10px]">{{ t('sal.order.belowFloorShort') }}</el-tag>
              </el-tooltip>
            </div>
          </template>
        </el-table-column>
        <el-table-column v-if="canViewSalPrice && (isColVisible('priceWithTax') || (!readonly && form.taxIncluded))" :label="t('sal.common.priceWithTax')" width="112" align="right">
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
              <el-tooltip v-if="row.belowFloor" :content="t('sal.order.belowFloorTooltip', { price: formatPrice(row.floorPrice) })">
                <el-tag type="danger" size="small" effect="plain" class="!h-4 !px-1 !text-[10px]">{{ t('sal.order.belowFloorShort') }}</el-tag>
              </el-tooltip>
            </div>
          </template>
        </el-table-column>
        <el-table-column v-if="canViewSalPrice && isColVisible('taxRate')" :label="t('sal.common.taxRate')" width="76" align="right">
          <template #default="{ row }">
            <span v-if="readonly" class="erp-num text-slate-500">{{ row.taxRate }}%</span>
            <el-input v-else v-model="row.taxRate" size="small" class="erp-cell-input is-num" />
          </template>
        </el-table-column>
        <el-table-column v-if="canViewSalPrice && isColVisible('discountRate')" :label="t('sal.common.discountRate')" width="74" align="right">
          <template #default="{ row }">
            <span v-if="readonly" class="erp-num text-slate-500">{{ row.discountRate || 0 }}%</span>
            <el-input v-else v-model="row.discountRate" size="small" class="erp-cell-input is-num" />
          </template>
        </el-table-column>
        <el-table-column v-if="canViewSalPrice && isColVisible('floorPrice')" :label="t('sal.common.floorPrice')" width="96" align="right">
          <template #default="{ row }">
            <span class="font-mono text-slate-400">{{ row.floorPrice && Number(row.floorPrice) > 0 ? formatPrice(row.floorPrice) : '—' }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="canViewSalPrice && isColVisible('priceSource')" :label="t('sal.common.priceSource')" width="120" align="center">
          <template #default="{ row }">
            <el-tooltip :content="priceSourceDisplay(row).tip" placement="top">
              <span class="cursor-help text-xs text-slate-600">{{ priceSourceDisplay(row).label }}</span>
            </el-tooltip>
          </template>
        </el-table-column>
        <el-table-column v-if="canViewSalPrice && isColVisible('amount')" :label="t('sal.common.amount')" width="110" align="right">
          <template #default="{ row }">
            <span class="erp-num">{{ formatMoney(localPricing?.lines[findOrigIndex(row)]?.amount) }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="canViewSalPrice && isColVisible('taxAmount')" :label="t('sal.common.taxAmount')" width="95" align="right">
          <template #default="{ row }">
            <span class="erp-num text-slate-500">{{ formatMoney(localPricing?.lines[findOrigIndex(row)]?.taxAmount) }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="canViewSalPrice && isColVisible('amountWithTax')" :label="t('sal.common.amountWithTax')" width="120" align="right">
          <template #default="{ row }">
            <strong class="erp-num font-semibold text-slate-900">{{ formatMoney(localPricing?.lines[findOrigIndex(row)]?.amountWithTax) }}</strong>
          </template>
        </el-table-column>
        <el-table-column v-if="readonly && currentOrder && isColVisible('executedQty')" :label="t('sal.order.executedQty')" width="152">
          <template #default="{ row }">
            <DocProgressCell
              :current="currentOrder?.items?.[findOrigIndex(row)]?.executedQty || 0"
              :total="row.qty"
            />
          </template>
        </el-table-column>
        <el-table-column v-if="isColVisible('expectedDate')" :label="t('sal.order.expectedDate')" width="126">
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
        <el-table-column v-if="canViewSalPrice && (isColVisible('historyPrice') || !readonly)" :label="t('sal.order.historyPrice')" width="68" align="center">
          <template #default="{ row }">
            <el-button link type="primary" size="small" @click="openHistoryPrice(row)">{{ t('sal.common.search') }}</el-button>
          </template>
        </el-table-column>
        <el-table-column v-if="isColVisible('remark')" :label="t('sal.common.lineRemark')" min-width="120">
          <template #default="{ row }">
            <span v-if="readonly" class="text-slate-600">{{ row.remark || '—' }}</span>
            <el-input v-else v-model="row.remark" size="small" :placeholder="t('sal.common.remark')" class="erp-cell-input" />
          </template>
        </el-table-column>
        <el-table-column v-if="!readonly" :label="t('sal.common.action')" width="76" align="center" fixed="right">
          <template #default="{ row }">
            <div class="inline-flex items-center gap-0.5">
              <el-button
                v-if="!currentOrder?.sourceQuoteId && !row.srcLineId"
                link
                size="small"
                :icon="CopyDocument"
                :title="t('sal.common.copyLineTitle')"
                class="!text-slate-500 hover:!text-slate-900"
                @click="copyLine(row)"
              />
              <el-button
                link
                size="small"
                :icon="Delete"
                :title="t('sal.common.deleteLineTitle')"
                :disabled="form.items.length <= 1"
                class="!text-slate-500 hover:!text-red-600"
                @click="form.items.splice(findOrigIndex(row), 1)"
              />
            </div>
          </template>
        </el-table-column>
      </el-table>

      <template #footer-left>
        <span>{{ t('sal.common.footerLinesPrefix') }} <strong class="font-semibold text-slate-900">{{ form.items.length }}</strong> {{ t('sal.common.footerLinesSuffix') }}</span>
        <template v-if="lineStatusFilter !== 'all'">
          <span class="text-slate-300">·</span>
          <span>{{ t('sal.order.footerFilterNote', { count: filteredItems.length }) }}</span>
        </template>
        <template v-if="canViewMargin && currentOrder && currentOrder.estProfit !== undefined">
          <span class="mx-2 text-slate-300">|</span>
          <button
            type="button"
            class="inline-flex items-center gap-1 rounded px-1 py-0.5 text-xs transition hover:bg-slate-100"
            :title="t('sal.order.footerEstProfitTitle')"
            @click="activeTab = 'variance'"
          >
            <span class="text-slate-500">{{ t('sal.order.footerEstProfit') }}</span>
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
          {{ t('sal.common.amount') }}<strong>¥{{ formatMoney(localPricing.amount) }}</strong>
        </span>
        <span class="erp-summary-item">
          {{ t('sal.common.taxAmount') }}<strong>¥{{ formatMoney(localPricing.taxAmount) }}</strong>
        </span>
        <span class="erp-summary-item is-total">
          {{ t('sal.common.grandTotal') }}<strong>¥{{ formatMoney(localPricing.amountWithTax) }}</strong>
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
              <span>{{ t('sal.order.varianceNoOutHint') }}</span>
            </div>
            <div
              v-else-if="profitMetrics.hasReturn"
              class="flex flex-1 items-center gap-2 rounded-lg border border-amber-200 bg-amber-50/70 px-3 py-2 text-xs text-amber-800"
            >
              <span class="h-1.5 w-1.5 shrink-0 rounded-full bg-amber-500" />
              <span>{{ t('sal.order.varianceHasReturnHint') }}</span>
            </div>
            <div
              v-if="currentOrder.lowMargin || currentOrder.belowFloorPrice"
              class="flex items-center gap-1.5 rounded-lg border border-red-200 bg-red-50/70 px-3 py-2 text-xs text-red-700"
            >
              <el-tag v-if="currentOrder.belowFloorPrice" type="danger" size="small">{{ t('sal.order.riskBelowFloorFull') }}</el-tag>
              <el-tag v-if="currentOrder.lowMargin" type="warning" size="small">{{ t('sal.order.riskLowMarginWarning') }}</el-tag>
            </div>
          </div>

          <!-- 第二层：4 张核心对比 KPI 卡（一卡一主指标） -->
          <div class="erp-kpi-grid">
            <div class="erp-kpi-card">
              <div class="erp-kpi-card__label">{{ t('sal.order.kpiEstProfit') }}</div>
              <div
                class="erp-kpi-card__value tabular-nums"
                :class="profitMetrics.estProfit >= 0 ? 'text-slate-900' : 'text-red-600'"
              >
                ¥{{ formatMoney(profitMetrics.estProfit) }}
              </div>
              <div class="erp-kpi-card__sub tabular-nums">
                {{ t('sal.order.kpiEstMarginRate') }} <b class="font-medium text-slate-700">{{ profitMetrics.estMarginRate.toFixed(2) }}%</b>
              </div>
            </div>

            <div class="erp-kpi-card">
              <div class="erp-kpi-card__label">{{ t('sal.order.kpiActualNetProfit') }}</div>
              <div
                class="erp-kpi-card__value tabular-nums"
                :class="!profitMetrics.hasActualOut ? 'text-slate-400' : profitMetrics.netProfit >= 0 ? 'text-emerald-700' : 'text-red-600'"
              >
                {{ profitMetrics.hasActualOut ? `¥${formatMoney(profitMetrics.netProfit)}` : '—' }}
              </div>
              <div class="erp-kpi-card__sub tabular-nums">
                <template v-if="profitMetrics.hasActualOut">
                  {{ t('sal.order.kpiActualMarginRate') }}
                  <b class="font-medium text-slate-700">
                    {{ profitMetrics.netMarginRate !== null ? `${profitMetrics.netMarginRate.toFixed(2)}%` : '—' }}
                  </b>
                </template>
                <template v-else>{{ t('sal.order.kpiWaitOutbound') }}</template>
              </div>
            </div>

            <div class="erp-kpi-card">
              <div class="erp-kpi-card__label">{{ t('sal.order.kpiProfitVariance') }}</div>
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
                  {{ t('sal.order.kpiMarginRateDiff') }}
                  <b
                    class="font-medium"
                    :class="profitMetrics.marginRateDiff >= 0 ? 'text-emerald-700' : 'text-red-600'"
                  >
                    {{ formatSignedPp(profitMetrics.marginRateDiff) }}
                  </b>
                </template>
                <template v-else>{{ t('sal.order.kpiNoVariance') }}</template>
              </div>
            </div>

            <div class="erp-kpi-card">
              <div class="erp-kpi-card__label">{{ t('sal.order.kpiFulfillPct') }}</div>
              <div class="flex items-baseline justify-between gap-2">
                <div class="erp-kpi-card__value tabular-nums text-blue-700">{{ profitMetrics.fulfillPct }}%</div>
                <span class="tabular-nums text-xs text-slate-400">
                  {{ t('sal.order.kpiOutboundProgress', { executed: formatQty(execProgress.executed), total: formatQty(execProgress.total) }) }}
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
                  <th class="px-4 py-2.5">{{ t('sal.order.pnlItemHeader') }}</th>
                  <th class="px-4 py-2.5 text-right">{{ t('sal.order.pnlEstHeader') }}</th>
                  <th class="px-4 py-2.5 text-right">{{ t('sal.order.pnlActualOutHeader') }}</th>
                  <th class="px-4 py-2.5 text-right">{{ t('sal.order.pnlReturnHeader') }}</th>
                  <th class="px-4 py-2.5 text-right">{{ t('sal.order.pnlActualNetHeader') }}</th>
                  <th class="px-4 py-2.5 text-right">{{ t('sal.order.pnlVarianceHeader') }}</th>
                </tr>
              </thead>
              <tbody class="divide-y divide-slate-100 bg-white">
                <tr class="hover:bg-slate-50/70">
                  <td class="px-4 py-2.5 font-medium text-slate-700">{{ t('sal.order.pnlRevenue') }}</td>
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
                  <td class="px-4 py-2.5 font-medium text-slate-700">{{ t('sal.order.pnlCost') }}</td>
                  <td class="px-4 py-2.5 text-right tabular-nums text-slate-900">¥{{ formatMoney(profitMetrics.estCost) }}</td>
                  <td class="px-4 py-2.5 text-right tabular-nums text-slate-700">
                    {{ profitMetrics.hasActualOut ? `¥${formatMoney(profitMetrics.outCost)}` : '—' }}
                  </td>
                  <td class="px-4 py-2.5 text-right tabular-nums text-slate-500">
                    {{ profitMetrics.hasReturn ? `-¥${formatMoney(Math.abs(profitMetrics.retCost))}` : '—' }}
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
                  <td class="px-4 py-2.5 text-slate-900">{{ t('sal.order.pnlProfit') }}</td>
                  <td class="px-4 py-2.5 text-right tabular-nums text-slate-900">¥{{ formatMoney(profitMetrics.estProfit) }}</td>
                  <td class="px-4 py-2.5 text-right tabular-nums text-slate-800">
                    {{ profitMetrics.hasActualOut ? `¥${formatMoney(profitMetrics.outProfit)}` : '—' }}
                  </td>
                  <td class="px-4 py-2.5 text-right tabular-nums text-slate-500">
                    {{ profitMetrics.hasReturn ? formatSignedMoney(-profitMetrics.retProfit) : '—' }}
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
                  <td class="px-4 py-2.5 font-medium text-slate-700">{{ t('sal.order.pnlMarginRate') }}</td>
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
            <span>{{ t('sal.order.changesSummary', { count: orderChanges.length }) }}</span>
            <el-button
              v-if="canContinueOrder(currentOrder)"
              v-perm="'sal:order_change:add'"
              size="small"
              class="!border-dashed"
              :icon="Plus"
              @click="goOrderChange(currentOrder)"
            >
              {{ t('sal.order.newChangeBtn') }}
            </el-button>
          </div>
          <el-empty v-if="!orderChanges.length" :description="t('sal.order.noChangesEmpty')" :image-size="60" />
          <div v-else class="overflow-hidden rounded-[10px] border border-slate-200">
            <el-table :data="orderChanges" class="erp-bill-table" size="small">
              <el-table-column prop="changeSeq" :label="t('sal.priceChange.colSeqShort')" width="76" align="center">
                <template #default="{ row }">
                  <span class="text-slate-500">{{ t('sal.common.changeSeqValue', { seq: row.changeSeq }) }}</span>
                </template>
              </el-table-column>
              <el-table-column prop="billNo" :label="t('sal.orderChange.colBillNo')" width="170">
                <template #default="{ row }">
                  <el-link type="primary" class="font-mono text-xs" @click="viewChangeBill(row)">{{ row.billNo }}</el-link>
                </template>
              </el-table-column>
              <el-table-column :label="t('sal.orderChange.changeDate')" width="110">
                <template #default="{ row }">
                  <span class="erp-num">{{ formatDate(row.billDate) }}</span>
                </template>
              </el-table-column>
              <el-table-column :label="t('sal.orderChange.colQtyChange')" width="150" align="right">
                <template #default="{ row }">
                  <span class="erp-num">{{ formatQty(row.oldTotalQty) }} → {{ formatQty(row.newTotalQty) }}</span>
                </template>
              </el-table-column>
              <el-table-column v-if="canViewSalPrice" :label="t('sal.orderChange.colAmountChange')" width="190" align="right">
                <template #default="{ row }">
                  <span class="erp-num">¥{{ formatMoney(row.oldAmountWithTax) }} → ¥{{ formatMoney(row.newAmountWithTax) }}</span>
                </template>
              </el-table-column>
              <el-table-column prop="changeReason" :label="t('sal.orderChange.colChangeReason')" min-width="150" show-overflow-tooltip />
              <el-table-column :label="t('sal.common.status')" width="96" align="center">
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

    <el-dialog v-model="historyVisible" :title="t('sal.order.historyDialogTitle')" width="680px">
      <el-table :data="historyList" border size="small">
        <el-table-column prop="billNo" :label="t('sal.order.colBillNo')" width="160" />
        <el-table-column prop="billDate" :label="t('sal.common.date')" width="110" />
        <el-table-column :label="t('sal.common.qty')" width="90" align="right"><template #default="{ row }">{{ formatQty(row.qty) }}</template></el-table-column>
        <el-table-column v-if="canViewSalPrice" :label="t('sal.common.price')" width="110" align="right"><template #default="{ row }">{{ formatPrice(row.price) }}</template></el-table-column>
        <el-table-column v-if="canViewSalPrice" :label="t('sal.common.priceWithTax')" width="110" align="right"><template #default="{ row }">{{ formatPrice(row.priceWithTax) }}</template></el-table-column>
        <el-table-column v-if="canViewInvCost" prop="currencyCode" :label="t('sal.common.currency')" width="70" />
      </el-table>
    </el-dialog>
  </div>
</template>
