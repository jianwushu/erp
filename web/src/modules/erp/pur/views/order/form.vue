<script setup lang="ts">
/**
 * 采购订单表单主体（新建 / 编辑 / 查看共用，风格 A+ 双卡布局）。
 * 通过 defineExpose 暴露 handleSave / handleSubmit / isDirty / setActiveTab / saving / reload。
 */
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { ElMessage, ElMessageBox } from 'element-plus'
import { CopyDocument, Delete, Plus } from '@element-plus/icons-vue'
import { hasPerm } from '@/kernel/directives/perm'
import { useAuthStore } from '@/kernel/stores/auth'
import {
  calcDocPricing,
  DocBodyCard,
  DocColumnSelector,
  DocHeaderCard,
  DocKvField,
  DocProgressCell,
  ERP_FIELD_PERMS,
  RemoteSelect,
  roundAmount,
  syncPricesOnTaxModeChange,
  TaxModeSwitch,
  toDecimal,
  unifiedStatusMeta,
  useColumnConfig,
  useFieldPerm,
  type DocBodyTabDef,
} from '@/erp-kit'
import LineChangeDrawer from '../../../components/LineChangeDrawer.vue'
import { pickDefaultWarehouse, unwrapList, type MdmItem } from '@/modules/erp/mdm/api'
import {
  addDaysStr,
  createOrder,
  DOC_STATUS_OPTIONS,
  formatDate,
  formatMoney,
  formatPrice,
  formatQty,
  getOrder,
  listOrderChanges,
  listPurOrgOptions,
  listShipments,
  lookupBestPrice,
  metaOf,
  pagePurItems,
  pagePurSuppliers,
  PRICE_SOURCE_OPTIONS,
  submitOrder,
  todayStr,
  toNumber,
  updateOrder,
  type PurCurrencyOption,
  type PurItemOption,
  type PurOrder,
  type PurOrderChange,
  type PurOrgDept,
  type PurOrgUser,
  type PurShipment,
  type PurSupplierOption,
  type PurTaxRateOption,
  type PurWarehouseOption,
} from '@/modules/erp/pur/api'

type LineFilterKey = 'all' | 'pending' | 'done' | 'changed'

interface FormLine {
  _origIndex?: number
  id?: string
  changeStatus?: string
  changeBillNo?: string
  changeCount?: number
  itemId: string
  itemCode?: string
  itemName?: string
  spec?: string
  unitId: string
  unitName?: string
  qty: string
  executedQty?: string
  price: string
  taxRate: string
  priceWithTax: string
  discountRate: string
  priceSource?: string
  expectedDate: string
  srcType?: string
  srcId?: string | null
  srcLineId?: string | null
  warehouseId: string
  closed?: boolean
  remark: string
}

const props = withDefaults(
  defineProps<{
    docId?: string
    copyFromId?: string
    readonly?: boolean
  }>(),
  { docId: '', copyFromId: '', readonly: false },
)

const emit = defineEmits<{
  (e: 'saved', doc: PurOrder): void
  (e: 'loaded', doc: PurOrder | null): void
  (e: 'loading', v: boolean): void
  (e: 'dirtyChange', dirty: boolean): void
}>()

const router = useRouter()
const { t } = useI18n()
const authStore = useAuthStore()
const { canViewPurPrice } = useFieldPerm()

const loading = ref(false)
const saving = ref(false)
const refsLoaded = ref(false)
const activeTab = ref('items')
const lineFilter = ref<LineFilterKey>('all')

const suppliers = ref<PurSupplierOption[]>([])
const warehouses = ref<PurWarehouseOption[]>([])
const items = ref<MdmItem[]>([])
const currencies = ref<PurCurrencyOption[]>([])
const taxRates = ref<PurTaxRateOption[]>([])
const orgUsers = ref<PurOrgUser[]>([])
const orgDepts = ref<PurOrgDept[]>([])
const usersLoaded = ref(false)
const usersLoading = ref(false)
const deptsLoaded = ref(false)
const deptsLoading = ref(false)
const selectedSupplierMeta = ref<{ id: string; label: string; currencyCode?: string } | null>(null)
const itemCacheMap = reactive<Record<string, PurItemOption>>({})

function cacheItemOption(opt?: PurItemOption | null) {
  if (!opt?.id) return
  itemCacheMap[opt.id] = opt
}

function fetchSupplierPage(params: { keyword: string; page: number; pageSize: number }) {
  return pagePurSuppliers(params)
}

function fetchItemPage(params: { keyword: string; page: number; pageSize: number }) {
  return pagePurItems(params).then((res) => {
    for (const it of res.list || []) cacheItemOption(it)
    return res
  })
}

async function ensureUsersLoaded(visible: boolean) {
  if (!visible || usersLoaded.value || usersLoading.value) return
  usersLoading.value = true
  try {
    const orgRes = await listPurOrgOptions(['users']).catch(() => ({ users: [] as PurOrgUser[] }))
    orgUsers.value = orgRes?.users || []
    usersLoaded.value = true
  } finally {
    usersLoading.value = false
  }
}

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

const supplierFallbackOption = computed(() => {
  if (!form.supplierId) return null
  if (selectedSupplierMeta.value?.id === form.supplierId) {
    return { value: selectedSupplierMeta.value.id, label: selectedSupplierMeta.value.label }
  }
  if (currentOrder.value?.supplierId === form.supplierId && currentOrder.value?.supplierName) {
    const code = currentOrder.value.supplierCode ? `${currentOrder.value.supplierCode} ` : ''
    return { value: form.supplierId, label: `${code}${currentOrder.value.supplierName}` }
  }
  const s = supplierMap.value.get(form.supplierId)
  if (s) return { value: s.id, label: `${s.supplierCode} ${s.supplierName}` }
  return null
})

function onSupplierPicked(opt: PurSupplierOption | null) {
  if (opt) {
    selectedSupplierMeta.value = {
      id: opt.id,
      label: `${opt.supplierCode} ${opt.supplierName}`,
      currencyCode: opt.currencyCode,
    }
    if (!suppliers.value.some((s) => s.id === opt.id)) {
      suppliers.value = [...suppliers.value, opt]
    }
  } else {
    selectedSupplierMeta.value = null
  }
  onSupplierChange()
}

function itemFallbackOption(row: FormLine) {
  if (!row.itemId) return null
  const label = `${row.itemCode || ''} ${row.itemName || ''}${row.spec ? ` (${row.spec})` : ''}`.trim()
  return label ? { value: row.itemId, label } : null
}

const currentOrder = ref<PurOrder | null>(null)
const orderChanges = ref<PurOrderChange[]>([])
const linkedShipments = ref<PurShipment[]>([])

const itemMap = computed(() => {
  const m = new Map<string, MdmItem>()
  for (const it of items.value) m.set(it.id, it)
  for (const [id, it] of Object.entries(itemCacheMap)) {
    if (!m.has(id)) m.set(id, it as unknown as MdmItem)
  }
  return m
})

const supplierMap = computed(() => {
  const m = new Map<string, PurSupplierOption>()
  for (const s of suppliers.value) m.set(s.id, s)
  return m
})

const warehouseMap = computed(() => {
  const m = new Map<string, PurWarehouseOption>()
  for (const w of warehouses.value) m.set(w.id, w)
  return m
})

const userMap = computed(() => {
  const m = new Map<string, PurOrgUser>()
  for (const u of orgUsers.value) m.set(u.id, u)
  return m
})

const deptMap = computed(() => {
  const m = new Map<string, PurOrgDept>()
  for (const d of orgDepts.value) m.set(d.id, d)
  return m
})

const defaultTaxRate = computed(() => {
  const found = taxRates.value.find((t) => t.isDefault)
  return found ? String(found.rate) : '13'
})

// ==================== 明细列设置（核心列锁定，次要列可配） ====================
const {
  columns: lineColumns,
  visibleKeys: lineVisibleKeys,
  isVisible: isColVisible,
  resetColumns: resetLineColumns,
} = useColumnConfig('pur_order_lines_v2', [
  { key: 'item', get label() { return t('pur.common.fields.item') }, get group() { return t('pur.requisition.colGroupCore') }, locked: true },
  { key: 'unit', get label() { return t('pur.common.fields.unit') }, get group() { return t('pur.requisition.colGroupCore') }, locked: true },
  { key: 'changeStatus', get label() { return t('pur.requisition.colChangeStatus') }, get group() { return t('pur.order.colGroupDelivery') }, locked: true },
  { key: 'warehouse', get label() { return t('pur.order.colWarehouseFull') }, get group() { return t('pur.order.colGroupDelivery') }, defaultVisible: true },
  { key: 'qty', get label() { return t('pur.order.colOrderQty') }, get group() { return t('pur.requisition.colGroupCore') }, locked: true },
  { key: 'price', get label() { return t('pur.common.fields.price') }, get group() { return t('pur.requisition.colGroupFinance') }, locked: true, perm: ERP_FIELD_PERMS.PUR_PRICE },
  { key: 'priceWithTax', get label() { return t('pur.common.fields.priceWithTax') }, get group() { return t('pur.requisition.colGroupFinance') }, locked: true, perm: ERP_FIELD_PERMS.PUR_PRICE },
  { key: 'taxRate', get label() { return t('pur.priceList.colTaxRate') }, get group() { return t('pur.requisition.colGroupFinance') }, defaultVisible: true, perm: ERP_FIELD_PERMS.PUR_PRICE },
  { key: 'discountRate', get label() { return t('pur.order.colDiscountRate') }, get group() { return t('pur.requisition.colGroupFinance') }, defaultVisible: false, perm: ERP_FIELD_PERMS.PUR_PRICE },
  { key: 'priceSource', get label() { return t('pur.analytics.priceSource') }, get group() { return t('pur.requisition.colGroupFinance') }, defaultVisible: false, perm: ERP_FIELD_PERMS.PUR_PRICE },
  { key: 'amountWithTax', get label() { return t('pur.common.fields.amountWithTax') }, get group() { return t('pur.requisition.colGroupFinance') }, locked: true, perm: ERP_FIELD_PERMS.PUR_PRICE },
  { key: 'executedQty', get label() { return t('pur.order.colReceiveProgress') }, get group() { return t('pur.order.colGroupDelivery') }, locked: true },
  { key: 'expectedDate', get label() { return t('pur.requisition.expectedDateLabel') }, get group() { return t('pur.order.colGroupDelivery') }, locked: true },
  { key: 'remark', get label() { return t('pur.priceChange.colLineRemark') }, get group() { return t('pur.requisition.colGroupOther') }, defaultVisible: false },
])

// ==================== 表单状态 ====================
const form = reactive({
  billDate: todayStr(),
  supplierId: '',
  warehouseId: '',
  buyerId: '',
  requesterId: '',
  requesterDeptId: '',
  currencyCode: 'CNY',
  exchangeRate: '1',
  taxIncluded: true,
  expectedDate: addDaysStr(7),
  extraFee: '0',
  remark: '',
  items: [] as FormLine[],
})

let initialSnapshot = ''

function snapshot(): string {
  return JSON.stringify(form)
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

const dateError = computed(() => {
  if (!form.billDate || !form.expectedDate) return ''
  if (form.expectedDate < form.billDate) return t('pur.order.dateErrorBeforeBill')
  return ''
})

const isSourceLocked = computed(() =>
  Boolean(currentOrder.value?.sourcePrId || form.items.some((l) => Boolean(l.srcId || l.srcLineId))),
)

const supplierDisplay = computed(() => {
  if (currentOrder.value?.supplierName) return currentOrder.value.supplierName
  const s = supplierMap.value.get(form.supplierId)
  return s ? s.supplierName : ''
})

const warehouseDisplay = computed(() => {
  if (form.warehouseId) {
    return warehouseMap.value.get(form.warehouseId)?.whName || currentOrder.value?.warehouseName || ''
  }
  return currentOrder.value?.warehouseName || ''
})

const buyerDisplay = computed(() => {
  if (currentOrder.value?.buyerName && form.buyerId === currentOrder.value?.buyerId) {
    return currentOrder.value.buyerName
  }
  const u = userMap.value.get(form.buyerId)
  return u ? u.nickname || u.username : ''
})

const requesterDeptDisplay = computed(() => {
  if (currentOrder.value?.requesterDeptName && form.requesterDeptId === currentOrder.value?.requesterDeptId) {
    return currentOrder.value.requesterDeptName
  }
  return deptMap.value.get(form.requesterDeptId)?.name || ''
})

const requesterDisplay = computed(() => {
  if (currentOrder.value?.requesterName && form.requesterId === currentOrder.value?.requesterId) {
    return currentOrder.value.requesterName
  }
  const u = userMap.value.get(form.requesterId)
  return u ? u.nickname || u.username : ''
})

const currencyDisplay = computed(() => {
  const cur = currencies.value.find((c) => c.currencyCode === form.currencyCode)
  return cur ? `${cur.currencyCode} ${cur.currencyName}` : form.currencyCode || 'CNY'
})

const currencySymbol = computed(() => {
  const cur = currencies.value.find((c) => c.currencyCode === form.currencyCode)
  return cur?.symbol || '¥'
})

function emptyLine(): FormLine {
  return {
    itemId: '',
    itemCode: '',
    itemName: '',
    spec: '',
    unitId: '',
    unitName: '',
    warehouseId: form.warehouseId || '',
    qty: '1',
    executedQty: '0',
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
  currentOrder.value = null
  orderChanges.value = []
  linkedShipments.value = []
  activeTab.value = 'items'
  lineFilter.value = 'all'
  emit('loaded', null)
  Object.assign(form, {
    billDate: todayStr(),
    supplierId: '',
    warehouseId: pickDefaultWarehouse(warehouses.value)?.id || '',
    buyerId: authStore.user?.id || '',
    requesterId: '',
    requesterDeptId: '',
    currencyCode: 'CNY',
    exchangeRate: '1',
    taxIncluded: true,
    expectedDate: addDaysStr(7),
    extraFee: '0',
    remark: '',
    items: [emptyLine()],
  })
  initialSnapshot = snapshot()
  emit('dirtyChange', false)
}

async function loadDoc(id: string) {
  loading.value = true
  emit('loading', true)
  try {
    const detail = await getOrder(id)
    const [chgRes, shipRes] = await Promise.all([
      hasPerm('pur:order_change:list')
        ? listOrderChanges({ orderBillNo: detail.billNo, page: 1, pageSize: 50 }).catch(() => ({
            list: [] as PurOrderChange[],
          }))
        : Promise.resolve({ list: [] as PurOrderChange[] }),
      hasPerm('pur:shipment:list')
        ? listShipments({ orderId: detail.id, page: 1, pageSize: 50 }).catch(() => ({
            list: [] as PurShipment[],
          }))
        : Promise.resolve({ list: [] as PurShipment[] }),
    ])
    currentOrder.value = detail
    orderChanges.value = (chgRes.list || []).filter((c) => c.orderId === detail.id)
    linkedShipments.value = shipRes.list || []
    emit('loaded', detail)
    Object.assign(form, {
      billDate: formatDate(detail.billDate),
      supplierId: detail.supplierId,
      warehouseId: detail.warehouseId || '',
      buyerId: detail.buyerId || '',
      requesterId: detail.requesterId || '',
      requesterDeptId: detail.requesterDeptId || '',
      currencyCode: detail.currencyCode || 'CNY',
      exchangeRate: String(detail.exchangeRate || '1'),
      taxIncluded: detail.taxIncluded,
      expectedDate: detail.expectedDate ? formatDate(detail.expectedDate) : '',
      extraFee: String(detail.extraFee || '0'),
      remark: detail.remark || '',
      items: (detail.items || []).map((it) => {
        const info = itemMap.value.get(it.itemId)
        return {
          id: it.id,
          changeStatus: it.changeStatus || 'none',
          changeBillNo: it.changeBillNo,
          changeCount: it.changeCount || 0,
          itemId: it.itemId,
          itemCode: it.itemCode || info?.itemCode || '',
          itemName: it.itemName || info?.itemName || '',
          spec: it.spec || info?.spec || '',
          unitId: it.unitId || info?.baseUnitId || '',
          unitName: it.unitName || info?.baseUnitName || '',
          qty: String(it.qty || '1'),
          executedQty: String(it.executedQty || '0'),
          price: String(it.price ?? '0'),
          taxRate: String(it.taxRate ?? defaultTaxRate.value),
          priceWithTax: String(it.priceWithTax ?? '0'),
          discountRate: String(it.discountRate ?? '0'),
          priceSource: it.priceSource || 'manual',
          expectedDate: it.expectedDate ? formatDate(it.expectedDate) : '',
          warehouseId: it.warehouseId || '',
          srcType: it.srcType || '',
          srcId: it.srcId || null,
          srcLineId: it.srcLineId || null,
          closed: Boolean(it.closed),
          remark: it.remark || '',
        }
      }),
    })
    if (!form.items.length && !props.readonly) form.items.push(emptyLine())
    initialSnapshot = snapshot()
    emit('dirtyChange', false)
  } finally {
    loading.value = false
    emit('loading', false)
  }
}

async function loadRefs() {
  if (refsLoaded.value) return
  const orgRes = await listPurOrgOptions(['warehouses', 'currencies', 'taxRates']).catch(() => ({
    taxRates: [] as PurTaxRateOption[],
    currencies: [] as PurCurrencyOption[],
    warehouses: [] as PurWarehouseOption[],
  }))
  warehouses.value = orgRes?.warehouses || []
  currencies.value = orgRes?.currencies || []
  taxRates.value = orgRes?.taxRates || []
  refsLoaded.value = true
}

async function loadCopyFrom(id: string) {
  loading.value = true
  emit('loading', true)
  try {
    const detail = await getOrder(id)
    currentOrder.value = null
    orderChanges.value = []
    linkedShipments.value = []
    emit('loaded', null)
    Object.assign(form, {
      billDate: todayStr(),
      supplierId: detail.supplierId,
      warehouseId: detail.warehouseId || '',
      buyerId: detail.buyerId || '',
      requesterId: detail.requesterId || '',
      requesterDeptId: detail.requesterDeptId || '',
      currencyCode: detail.currencyCode || 'CNY',
      exchangeRate: String(detail.exchangeRate || '1'),
      taxIncluded: detail.taxIncluded,
      expectedDate: detail.expectedDate ? formatDate(detail.expectedDate) : '',
      extraFee: String(detail.extraFee || '0'),
      remark: detail.remark || '',
      items: (detail.items || []).map((it) => {
        const info = itemMap.value.get(it.itemId)
        return {
          itemId: it.itemId,
          itemCode: it.itemCode || info?.itemCode || '',
          itemName: it.itemName || info?.itemName || '',
          spec: it.spec || info?.spec || '',
          unitId: it.unitId || info?.baseUnitId || '',
          unitName: it.unitName || info?.baseUnitName || '',
          qty: String(it.qty || '1'),
          executedQty: '0',
          price: String(it.price ?? '0'),
          taxRate: String(it.taxRate ?? defaultTaxRate.value),
          priceWithTax: String(it.priceWithTax ?? '0'),
          discountRate: String(it.discountRate ?? '0'),
          priceSource: it.priceSource || 'manual',
          expectedDate: it.expectedDate ? formatDate(it.expectedDate) : '',
          warehouseId: it.warehouseId || '',
          srcType: '',
          srcId: null,
          srcLineId: null,
          closed: false,
          remark: it.remark || '',
        }
      }),
    })
    if (!form.items.length) form.items.push(emptyLine())
    initialSnapshot = snapshot()
    emit('dirtyChange', true)
  } finally {
    loading.value = false
    emit('loading', false)
  }
}

onMounted(async () => {
  if (props.readonly && props.docId) {
    await loadDoc(props.docId)
    return
  }
  const refsPromise = loadRefs()
  if (props.docId) {
    await Promise.all([refsPromise, loadDoc(props.docId)])
  } else if (props.copyFromId) {
    await Promise.all([refsPromise, loadCopyFrom(props.copyFromId)])
  } else {
    await refsPromise
    resetForCreate()
  }
})

watch(
  () => [props.docId, props.copyFromId] as const,
  async ([newId, newCopy], [oldId, oldCopy]) => {
    if (newId === oldId && newCopy === oldCopy) return
    if (!props.readonly) void loadRefs()
    if (newId) {
      await loadDoc(newId)
    } else if (newCopy) {
      await loadCopyFrom(newCopy)
    } else {
      await loadRefs()
      resetForCreate()
    }
  },
)

watch(
  () => props.readonly,
  (ro) => {
    if (!ro) {
      activeTab.value = 'items'
      void loadRefs()
    }
  },
)

// ==================== 筛选 & 行辅助 ====================
function isLinePending(line: FormLine): boolean {
  if (currentOrder.value?.closed || line.closed) return false
  const qty = toNumber(line.qty)
  const recv = Math.min(toNumber(line.executedQty), qty)
  return qty > 0 && recv < qty
}

function isLineDone(line: FormLine): boolean {
  const qty = toNumber(line.qty)
  const recv = Math.min(toNumber(line.executedQty), qty)
  return qty > 0 && recv >= qty
}

function isLineChanged(line: FormLine): boolean {
  return Boolean(line.changeStatus && line.changeStatus !== 'none')
}

const lineStats = computed(() => {
  let pending = 0
  let done = 0
  let changed = 0
  let totalOrdered = 0
  let totalReceived = 0
  for (const l of form.items) {
    const qty = Math.max(0, toNumber(l.qty))
    const recv = Math.min(Math.max(0, toNumber(l.executedQty)), qty)
    totalOrdered += qty
    totalReceived += recv
    if (isLinePending(l)) pending++
    if (isLineDone(l)) done++
    if (isLineChanged(l)) changed++
  }
  return { total: form.items.length, pending, done, changed, totalOrdered, totalReceived }
})

const filterChips = computed(() => {
  if (lineStats.value.total <= 1) return []
  const subs: Array<{ key: LineFilterKey; label: string; count: number; dotClass?: string }> = []
  if (lineStats.value.pending > 0) {
    subs.push({ key: 'pending', label: t('pur.order.chipPending'), count: lineStats.value.pending, dotClass: 'is-teal' })
  }
  if (lineStats.value.done > 0) {
    subs.push({ key: 'done', label: t('pur.order.chipDone'), count: lineStats.value.done, dotClass: 'is-green' })
  }
  if (lineStats.value.changed > 0) {
    subs.push({ key: 'changed', label: t('pur.requisition.chipChanged'), count: lineStats.value.changed, dotClass: 'is-amber' })
  }
  if (subs.length < 2) return []
  return [{ key: 'all' as LineFilterKey, label: t('pur.requisition.chipAll'), count: lineStats.value.total }, ...subs]
})

watch(filterChips, (chips) => {
  if (!chips.some((c) => c.key === lineFilter.value)) lineFilter.value = 'all'
})

const filteredItems = computed(() => {
  const withIdx = form.items.map((it, idx) => ({ ...it, _origIndex: idx }))
  if (lineFilter.value === 'pending') return withIdx.filter(isLinePending)
  if (lineFilter.value === 'done') return withIdx.filter(isLineDone)
  if (lineFilter.value === 'changed') return withIdx.filter(isLineChanged)
  return withIdx
})

function findOrigIndex(row: FormLine): number {
  if (typeof row._origIndex === 'number') return row._origIndex
  return form.items.indexOf(row)
}

function getRealLine(row: FormLine): FormLine {
  const idx = findOrigIndex(row)
  return idx >= 0 && form.items[idx] ? form.items[idx] : row
}

function rowClassName({ row }: { row: FormLine }): string {
  if (row.changeStatus === 'add') return 'erp-row-added'
  if (isLineChanged(row)) return 'erp-row-changed'
  return ''
}

function daysEarly(lineDate?: string | null): number {
  const ld = formatDate(lineDate)
  const hd = form.expectedDate
  if (!ld || ld === '-' || !hd || ld >= hd) return 0
  const da = new Date(`${ld}T00:00:00`)
  const db = new Date(`${hd}T00:00:00`)
  if (Number.isNaN(da.getTime()) || Number.isNaN(db.getTime())) return 0
  return Math.round((db.getTime() - da.getTime()) / 86400000)
}

// ==================== 联动与取价 ====================
function onRequesterChange(uid: string) {
  const u = orgUsers.value.find((item) => item.id === uid)
  if (u?.deptId) {
    form.requesterDeptId = u.deptId
  }
}

function warehouseNameOf(whId?: string | null): string {
  if (!whId) return '—'
  return warehouseMap.value.get(whId)?.whName || '—'
}

function isNonStockItem(itemId?: string): boolean {
  if (!itemId) return false
  return itemMap.value.get(itemId)?.needStock === false
}

function handleFormWhChange() {
  if (!form.warehouseId) return
  for (const row of form.items) {
    if (isNonStockItem(row.itemId)) continue
    if (!row.warehouseId) {
      row.warehouseId = form.warehouseId
    }
  }
}

function applyDefaultWhToAllLines() {
  if (!form.warehouseId) return
  let count = 0
  for (const row of form.items) {
    if (isNonStockItem(row.itemId)) {
      row.warehouseId = ''
      continue
    }
    row.warehouseId = form.warehouseId
    count++
  }
  ElMessage.success(t('pur.order.appliedWhToLines', { count }))
}

function onCurrencyChange(code: string) {
  const cur = currencies.value.find((c) => c.currencyCode === code)
  form.exchangeRate = cur ? String(cur.exchangeRate) : '1'
}

async function fillOrderLineBestPrice(line: FormLine, force = false) {
  if (!line.itemId) return
  if (
    !force &&
    Number(line.price || 0) !== 0 &&
    Number(line.priceWithTax || 0) !== 0 &&
    line.priceSource === 'manual'
  ) {
    return
  }
  const targetItemId = line.itemId
  const targetSupplierId = form.supplierId || ''
  const targetQty = line.qty || '1'
  try {
    const res = await lookupBestPrice({
      supplierId: targetSupplierId || undefined,
      itemId: targetItemId,
      qty: targetQty,
      billDate: form.billDate ? `${form.billDate}T00:00:00Z` : undefined,
    })
    if (line.itemId !== targetItemId || (form.supplierId || '') !== targetSupplierId || (line.qty || '1') !== targetQty) return
    if (res.matched && (res.price !== null || res.priceWithTax !== null)) {
      line.price = res.price !== null && res.price !== undefined ? String(res.price) : '0'
      line.taxRate = String(res.taxRate ?? line.taxRate ?? '0')
      line.priceWithTax =
        res.priceWithTax !== null && res.priceWithTax !== undefined ? String(res.priceWithTax) : '0'
      line.priceSource = res.priceSource || 'manual'
      return
    }
    if (force) {
      line.priceSource = 'manual'
    }
  } catch {
    // 查价失败时保留手工录入
  }
}

function onSupplierChange() {
  for (const line of form.items) {
    if (!line.itemId) continue
    if (
      (Number(line.price || 0) === 0 && Number(line.priceWithTax || 0) === 0) ||
      line.priceSource === 'price_list' ||
      line.priceSource === 'general_price_list' ||
      line.priceSource === 'last_po'
    ) {
      void fillOrderLineBestPrice(line, true)
    }
  }
}

function onItemChange(row: FormLine) {
  const line = getRealLine(row)
  line.itemId = row.itemId
  const info = itemMap.value.get(line.itemId)
  if (!info) return
  line.itemCode = info.itemCode
  line.itemName = info.itemName
  line.spec = info.spec
  line.unitId = info.baseUnitId || ''
  line.unitName = info.baseUnitName || ''
  if (info.needStock === false) {
    line.warehouseId = ''
  } else {
    const nextWh = info.defaultWhId || form.warehouseId || line.warehouseId || ''
    if (nextWh) {
      line.warehouseId = nextWh
    }
  }
  if (Number(line.price || 0) === 0 && Number(line.priceWithTax || 0) === 0) {
    line.priceSource = 'manual'
    void fillOrderLineBestPrice(line, true)
  } else if (line.priceSource !== 'manual') {
    void fillOrderLineBestPrice(line, true)
  }
}

function onQtyChange(row: FormLine) {
  const line = getRealLine(row)
  if (!line.itemId) return
  if (Number(line.price || 0) === 0 && Number(line.priceWithTax || 0) === 0) {
    void fillOrderLineBestPrice(line, true)
  } else if (line.priceSource !== 'manual') {
    void fillOrderLineBestPrice(line, true)
  }
}

function addLine() {
  lineFilter.value = 'all'
  form.items.push(emptyLine())
}

function copyLine(row: FormLine) {
  const idx = findOrigIndex(row)
  const src = form.items[idx]
  if (!src) return
  lineFilter.value = 'all'
  form.items.splice(idx + 1, 0, {
    ...src,
    id: undefined,
    executedQty: '0',
    changeStatus: 'none',
    changeBillNo: undefined,
    changeCount: 0,
    srcType: undefined,
    srcId: null,
    srcLineId: null,
    closed: false,
  })
  ElMessage.success(t('pur.order.lineCopiedMsg', { row: idx + 1 }))
}

function removeLine(row: FormLine) {
  const idx = findOrigIndex(row)
  if (idx < 0) return
  form.items.splice(idx, 1)
}

// ==================== 变更、发运与偏差页签 ====================
function canContinueOrder(order?: PurOrder | null): boolean {
  return Boolean(order && (order.status === 'approved' || order.status === 'in_progress'))
}

function goOrderChange(order: PurOrder) {
  router.push({ path: '/pur/order-change/edit', query: { orderId: order.id } })
}

function viewChangeBill(chg: PurOrderChange) {
  router.push({ path: '/pur/order-change/edit', query: { id: chg.id, mode: 'view' } })
}

function changeTypeLabel(type?: string): string {
  if (type === 'add') return t('pur.requisition.changeTypeAdd')
  if (type === 'cancel') return t('pur.requisition.changeTypeCancel')
  if (type === 'modify') return t('pur.requisition.changeTypeModify')
  return t('pur.requisition.changeTypeOriginal')
}

function changeBadgeClass(t?: string): string {
  if (t === 'add') return 'is-partial'
  if (t === 'cancel') return 'is-danger'
  return 'is-warning'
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

const extraTabs = computed<DocBodyTabDef[]>(() => [
  {
    name: 'changes',
    label: t('pur.order.tabChanges'),
    count: orderChanges.value.length,
    visible: Boolean(currentOrder.value),
  },
  {
    name: 'shipments',
    label: t('pur.order.tabShipments'),
    count: linkedShipments.value.length,
    visible: Boolean(currentOrder.value),
  },
  {
    name: 'variance',
    label: t('pur.order.tabVariance'),
    count: null,
    visible: Boolean(currentOrder.value && canViewPurPrice.value),
  },
])

// ==================== 价税合计与保存 ====================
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

const totalInclWithFee = computed(() => {
  if (!localPricing.value) return '0.00'
  return roundAmount(toDecimal(localPricing.value.amountWithTax).add(toDecimal(form.extraFee || '0'))).toString()
})

const variancePct = computed(() => {
  const est = Number(currentOrder.value?.estAmountWithTax || 0)
  const rec = Number(currentOrder.value?.actualReceiptAmountWithTax || 0)
  if (est <= 0) return 0
  return Math.round((rec / est) * 1000) / 10
})

async function save(): Promise<PurOrder | null> {
  if (dateError.value) {
    ElMessage.warning(dateError.value)
    return null
  }
  if (!form.supplierId) {
    ElMessage.warning(t('pur.requisition.selectSupplierRequired'))
    return null
  }
  const validLines = form.items.filter((l) => l.itemId && Number(l.qty) > 0)
  if (!validLines.length) {
    ElMessage.warning(t('pur.order.itemsRequired'))
    return null
  }
  saving.value = true
  try {
    const payload = {
      billDate: `${form.billDate}T00:00:00Z`,
      supplierId: form.supplierId,
      warehouseId: form.warehouseId || null,
      buyerId: form.buyerId || null,
      requesterId: form.requesterId || null,
      requesterDeptId: form.requesterDeptId || null,
      currencyCode: form.currencyCode,
      exchangeRate: form.exchangeRate || '1',
      taxIncluded: form.taxIncluded,
      expectedDate: form.expectedDate ? `${form.expectedDate}T00:00:00Z` : null,
      extraFee: form.extraFee || '0',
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
        warehouseId: isNonStockItem(l.itemId) ? null : l.warehouseId || null,
        srcType: l.srcType || undefined,
        srcId: l.srcId || null,
        srcLineId: l.srcLineId || null,
        remark: l.remark,
      })),
    }
    let res: PurOrder
    if (!props.docId) {
      res = await createOrder(payload)
      ElMessage.success(t('pur.order.createdSuccess'))
    } else {
      res = await updateOrder(props.docId, payload)
      ElMessage.success(t('pur.order.updatedSuccess'))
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
  if (dateError.value) {
    ElMessage.warning(dateError.value)
    return false
  }
  if (!form.supplierId) {
    ElMessage.warning(t('pur.requisition.selectSupplierRequired'))
    return false
  }
  const validLines = form.items.filter((l) => l.itemId && Number(l.qty) > 0)
  if (!validLines.length) {
    ElMessage.warning(t('pur.order.itemsRequired'))
    return false
  }
  const targetNo = currentOrder.value?.billNo || t('pur.order.newDocFallback')
  await ElMessageBox.confirm(
    t('pur.order.submitConfirm', { billNo: targetNo }),
    t('pur.common.messages.submitConfirmTitle'),
  )
  const res = props.readonly ? currentOrder.value : await save()
  if (!res) return false
  const submitRes = await submitOrder(res.id)
  ElMessage.success(t(submitRes.docStatus === 'pending' ? 'pur.common.messages.submitPending' : 'pur.common.messages.submitAutoApproved'))
  emit('saved', res)
  return true
}

function setActiveTab(tab: string) {
  activeTab.value = tab
}

async function reload() {
  if (props.docId) await loadDoc(props.docId)
}

defineExpose({ handleSave, handleSubmit, isDirty, reload, setActiveTab, saving })
</script>

<template>
  <div v-loading="loading" class="space-y-3.5">
    <!-- ==================== 卡 1：表头卡片 ==================== -->
    <DocHeaderCard
      :closed="Boolean(currentOrder?.closed)"
      :close-reason="currentOrder?.closeReason"
      :audit-doc="currentOrder"
      :show-progress="Boolean(currentOrder)"
      :progress-label="t('pur.order.headerProgressLabel')"
      :progress-current="lineStats.totalReceived"
      :progress-total="lineStats.totalOrdered"
      :progress-done-text="t('pur.order.headerProgressDone')"
    >
      <DocKvField :label="t('pur.common.fields.supplier')" :span="2" required :readonly="readonly" :value="supplierDisplay">
        <RemoteSelect
          v-model="form.supplierId"
          :fetcher="fetchSupplierPage"
          :page-size="10"
          :label-formatter="(s: PurSupplierOption) => `${s.supplierCode} ${s.supplierName}`"
          :fallback-option="supplierFallbackOption"
          :placeholder="t('pur.priceList.selectSupplierPlaceholder')"
          size="small"
          @change="(_val, opt) => onSupplierPicked(opt as PurSupplierOption | null)"
        />
      </DocKvField>

      <DocKvField :label="t('pur.order.colBillDate')" num :readonly="readonly" :value="form.billDate">
        <el-date-picker
          v-model="form.billDate"
          type="date"
          size="small"
          value-format="YYYY-MM-DD"
          style="width: 100%"
        />
      </DocKvField>

      <DocKvField
        :label="t('pur.requisition.expectedDateLabel')"
        :hint="t('pur.order.expectedDateHint')"
        num
        :readonly="readonly"
        :value="form.expectedDate"
        :error="dateError"
      >
        <el-date-picker
          v-model="form.expectedDate"
          type="date"
          size="small"
          value-format="YYYY-MM-DD"
          style="width: 100%"
        />
      </DocKvField>

      <DocKvField :label="t('pur.order.defaultWarehouseLabel')" :readonly="readonly" :value="warehouseDisplay">
        <div class="flex w-full items-center gap-2">
          <el-select
            v-model="form.warehouseId"
            filterable
            clearable
            size="small"
            :placeholder="t('pur.order.selectWarehousePlaceholder')"
            class="min-w-0 flex-1"
            @change="handleFormWhChange"
          >
            <el-option v-for="w in warehouses" :key="w.id" :label="w.whName" :value="w.id" />
          </el-select>
          <el-button
            v-if="form.warehouseId && form.items.length"
            link
            type="primary"
            size="small"
            :title="t('pur.order.applyWhAllTitle')"
            @click="applyDefaultWhToAllLines"
          >
            {{ t('pur.order.applyWhAllBtn') }}
          </el-button>
        </div>
      </DocKvField>

      <DocKvField :label="t('pur.common.fields.buyer')" :readonly="readonly" :value="buyerDisplay">
        <el-select
          v-model="form.buyerId"
          filterable
          clearable
          size="small"
          :loading="usersLoading"
          :placeholder="t('pur.order.buyerPlaceholder')"
          style="width: 100%"
          @visible-change="ensureUsersLoaded"
        >
          <el-option
            v-if="form.buyerId && currentOrder?.buyerId === form.buyerId && currentOrder?.buyerName && !orgUsers.some((u) => u.id === form.buyerId)"
            :key="`fb-buyer-${form.buyerId}`"
            :label="currentOrder.buyerName"
            :value="form.buyerId"
          />
          <el-option
            v-for="u in orgUsers"
            :key="u.id"
            :label="`${u.nickname || u.username}${u.deptName ? ' (' + u.deptName + ')' : ''}`"
            :value="u.id"
          />
        </el-select>
      </DocKvField>

      <DocKvField :label="t('pur.requisition.colDeptName')" :readonly="readonly" :value="requesterDeptDisplay">
        <el-select
          v-model="form.requesterDeptId"
          filterable
          clearable
          size="small"
          :loading="deptsLoading"
          :placeholder="t('pur.requisition.selectDeptPlaceholder')"
          style="width: 100%"
          @visible-change="ensureDeptsLoaded"
        >
          <el-option
            v-if="form.requesterDeptId && currentOrder?.requesterDeptId === form.requesterDeptId && currentOrder?.requesterDeptName && !orgDepts.some((d) => d.id === form.requesterDeptId)"
            :key="`fb-dept-${form.requesterDeptId}`"
            :label="currentOrder.requesterDeptName"
            :value="form.requesterDeptId"
          />
          <el-option v-for="d in orgDepts" :key="d.id" :label="d.name" :value="d.id" />
        </el-select>
      </DocKvField>

      <DocKvField :label="t('pur.requisition.colApplicantName')" :readonly="readonly" :value="requesterDisplay">
        <el-select
          v-model="form.requesterId"
          filterable
          clearable
          size="small"
          :loading="usersLoading"
          :placeholder="t('pur.requisition.selectApplicantPlaceholder')"
          style="width: 100%"
          @visible-change="ensureUsersLoaded"
          @change="onRequesterChange"
        >
          <el-option
            v-if="form.requesterId && currentOrder?.requesterId === form.requesterId && currentOrder?.requesterName && !orgUsers.some((u) => u.id === form.requesterId)"
            :key="`fb-req-${form.requesterId}`"
            :label="currentOrder.requesterName"
            :value="form.requesterId"
          />
          <el-option
            v-for="u in orgUsers"
            :key="u.id"
            :label="`${u.nickname || u.username}${u.deptName ? ' (' + u.deptName + ')' : ''}`"
            :value="u.id"
          />
        </el-select>
      </DocKvField>

      <DocKvField
        v-if="canViewPurPrice"
        :label="t('pur.order.currencyAndRateLabel')"
        :hint="t('pur.order.currencyAndRateHint')"
        :readonly="readonly"
        :value="currencyDisplay"
      >
        <template #view>
          <span>{{ currencyDisplay }}</span>
          <span class="erp-num ml-1.5 font-normal text-slate-500">· {{ Number(form.exchangeRate || 1).toFixed(4) }}</span>
        </template>
        <div class="flex w-full items-center gap-2">
          <el-select
            v-model="form.currencyCode"
            size="small"
            class="min-w-0 flex-1"
            @change="onCurrencyChange"
          >
            <el-option
              v-for="c in currencies"
              :key="c.currencyCode"
              :label="`${c.currencyCode} ${c.currencyName}`"
              :value="c.currencyCode"
            />
            <el-option v-if="!currencies.length" :label="t('pur.order.defaultCurrencyCny')" value="CNY" />
          </el-select>
          <el-input v-model="form.exchangeRate" size="small" class="!w-24 shrink-0" />
        </div>
      </DocKvField>

      <DocKvField
        v-if="canViewPurPrice"
        :label="t('pur.order.extraFeeLabel')"
        num
        :readonly="readonly"
        :value="`${currencySymbol}${formatMoney(form.extraFee || 0)}`"
      >
        <el-input v-model="form.extraFee" size="small" :placeholder="t('pur.order.extraFeePlaceholder')">
          <template #prefix>{{ currencySymbol }}</template>
        </el-input>
      </DocKvField>

      <DocKvField
        :label="t('pur.order.headerRemarkLabel')"
        :span="canViewPurPrice ? 2 : 4"
        multiline
        :readonly="readonly"
        :value="form.remark"
      >
        <el-input
          v-model="form.remark"
          type="textarea"
          size="small"
          :autosize="{ minRows: 1, maxRows: 4 }"
          :placeholder="t('pur.order.headerRemarkPlaceholder')"
        />
      </DocKvField>
    </DocHeaderCard>

    <!-- ==================== 卡 2：明细与关联页签卡片 ==================== -->
    <DocBodyCard
      v-model="activeTab"
      :items-label="t('pur.order.itemsCardTitle')"
      :items-count="form.items.length"
      :extra-tabs="extraTabs"
      bill-type="pur_order"
      :bill-id="currentOrder?.id || ''"
      :bill-no="currentOrder?.billNo || ''"
      :readonly="readonly"
    >
      <template #toolbar>
        <div class="flex flex-wrap items-center gap-2.5">
          <div v-if="filterChips.length" class="erp-filter-chips">
            <button
              v-for="c in filterChips"
              :key="c.key"
              type="button"
              class="erp-chip"
              :class="{ 'is-active': lineFilter === c.key }"
              @click="lineFilter = c.key"
            >
              <i v-if="c.dotClass" class="erp-chip-dot" :class="c.dotClass" />
              <span>{{ c.label }}</span>
              <b>{{ c.count }}</b>
            </button>
          </div>
          <span v-if="filterChips.length && canViewPurPrice" class="h-4 w-px bg-slate-200" />
          <TaxModeSwitch
            v-model="form.taxIncluded"
            :perm="ERP_FIELD_PERMS.PUR_PRICE"
            :disabled="readonly"
            @change="(_, prev) => syncPricesOnTaxModeChange(form.items, prev, undefined, form.exchangeRate)"
          />
          <span v-if="canViewPurPrice" class="text-xs text-slate-400">{{ t('pur.order.currencyBadge', { code: form.currencyCode }) }}</span>
        </div>

        <div class="ml-auto flex items-center gap-2">
          <el-button
            v-if="!readonly && !isSourceLocked"
            size="small"
            class="!border-dashed"
            :icon="Plus"
            @click="addLine"
          >
            {{ t('pur.requisition.addDetailLineBtn') }}
          </el-button>
          <DocColumnSelector
            v-model="lineVisibleKeys"
            :columns="lineColumns"
            compact
            :locked-note="t('pur.order.lockedColsNote')"
            @reset="resetLineColumns"
          />
        </div>
      </template>

      <el-table
        :data="filteredItems"
        class="erp-bill-table"
        :max-height="520"
        :row-class-name="rowClassName"
        size="small"
        style="width: 100%"
      >
        <el-table-column label="#" width="46" fixed="left" align="center">
          <template #default="{ row }">
            <span class="font-mono text-xs text-slate-500">{{ findOrigIndex(row) + 1 }}</span>
          </template>
        </el-table-column>

        <el-table-column :label="t('pur.common.fields.item')" min-width="240" fixed="left">
          <template #default="{ row }">
            <RemoteSelect
              v-if="!readonly && !row.srcLineId"
              v-model="getRealLine(row).itemId"
              :fetcher="fetchItemPage"
              :page-size="10"
              :label-formatter="(it: PurItemOption) => `${it.itemCode} ${it.itemName}${it.spec ? ' (' + it.spec + ')' : ''}`"
              :fallback-option="itemFallbackOption(row)"
              :placeholder="t('pur.priceList.selectItemPlaceholder')"
              size="small"
              class="erp-cell-select w-full"
              @change="(val, opt) => { if (opt) cacheItemOption(opt as PurItemOption); row.itemId = String(val || ''); onItemChange(row) }"
            />
            <div v-else class="min-w-0 py-0.5">
              <div class="font-mono text-xs font-semibold leading-snug text-slate-900">
                {{ row.itemCode || itemMap.get(row.itemId)?.itemCode || '—' }}
              </div>
              <div
                class="mt-0.5 line-clamp-2 text-xs leading-snug text-slate-500"
                :title="`${row.itemName || ''}${row.spec ? ' · ' + row.spec : ''}`"
              >
                {{ row.itemName || itemMap.get(row.itemId)?.itemName || '—' }}
                <span v-if="row.spec || itemMap.get(row.itemId)?.spec">
                  · {{ row.spec || itemMap.get(row.itemId)?.spec }}
                </span>
              </div>
            </div>
          </template>
        </el-table-column>

        <el-table-column :label="t('pur.common.fields.unit')" width="56" align="center">
          <template #default="{ row }">
            <span class="text-slate-500">{{ row.unitName || itemMap.get(row.itemId)?.baseUnitName || '—' }}</span>
          </template>
        </el-table-column>

        <el-table-column v-if="readonly" :label="t('pur.requisition.colChangeStatus')" width="96" align="center">
          <template #default="{ row }">
            <button
              v-if="isLineChanged(row)"
              type="button"
              class="erp-status-badge cursor-pointer"
              :class="changeBadgeClass(row.changeStatus)"
              :title="t('pur.requisition.viewLineChangeTitle')"
              @click="openLineChange(row)"
            >
              <i class="dot" />{{ changeTypeLabel(row.changeStatus) }}
              <span v-if="(row.changeCount || 0) > 1">({{ row.changeCount }})</span>
            </button>
          </template>
        </el-table-column>

        <el-table-column v-if="isColVisible('warehouse')" :label="t('pur.order.colWarehouseFull')" width="128">
          <template #default="{ row }">
            <template v-if="readonly">
              <span v-if="isNonStockItem(row.itemId)" class="erp-status-badge is-nonstock" :title="t('pur.order.nonStockTagTitle')">
                {{ t('pur.order.nonStockTag') }}
              </span>
              <span v-else class="text-slate-800">{{ warehouseNameOf(row.warehouseId) }}</span>
            </template>
            <template v-else>
              <span v-if="isNonStockItem(row.itemId)" class="text-xs text-slate-400">{{ t('pur.order.nonStockNoWh') }}</span>
              <el-select
                v-else
                v-model="getRealLine(row).warehouseId"
                filterable
                clearable
                :placeholder="t('pur.order.defaultOrSpecifiedPlaceholder')"
                size="small"
                class="erp-cell-select w-full"
              >
                <el-option v-for="w in warehouses" :key="w.id" :label="w.whName" :value="w.id" />
              </el-select>
            </template>
          </template>
        </el-table-column>

        <el-table-column :label="t('pur.order.colOrderQty')" width="100" align="right">
          <template #default="{ row }">
            <el-input
              v-if="!readonly"
              v-model="getRealLine(row).qty"
              size="small"
              class="erp-cell-input is-num"
              @change="onQtyChange(row)"
            />
            <strong v-else class="erp-num font-semibold text-slate-900">{{ formatQty(row.qty) }}</strong>
          </template>
        </el-table-column>

        <el-table-column v-if="canViewPurPrice" :label="t('pur.common.fields.price')" width="112" align="right">
          <template #default="{ row }">
            <el-input
              v-if="!form.taxIncluded && !readonly"
              v-model="getRealLine(row).price"
              size="small"
              class="erp-cell-input is-num"
              @input="getRealLine(row).priceSource = 'manual'"
            />
            <span v-else class="erp-num" :class="readonly ? 'text-slate-800' : 'text-slate-400'">
              {{ formatPrice(localPricing?.lines[findOrigIndex(row)]?.price ?? row.price) }}
            </span>
          </template>
        </el-table-column>

        <el-table-column v-if="canViewPurPrice" :label="t('pur.common.fields.priceWithTax')" width="112" align="right">
          <template #default="{ row }">
            <el-input
              v-if="form.taxIncluded && !readonly"
              v-model="getRealLine(row).priceWithTax"
              size="small"
              class="erp-cell-input is-num"
              @input="getRealLine(row).priceSource = 'manual'"
            />
            <span v-else class="erp-num" :class="readonly ? 'text-slate-800' : 'text-slate-400'">
              {{ formatPrice(localPricing?.lines[findOrigIndex(row)]?.priceWithTax ?? row.priceWithTax) }}
            </span>
          </template>
        </el-table-column>

        <el-table-column v-if="canViewPurPrice && isColVisible('taxRate')" :label="t('pur.priceList.colTaxRate')" width="76" align="right">
          <template #default="{ row }">
            <el-input
              v-if="!readonly"
              v-model="getRealLine(row).taxRate"
              size="small"
              class="erp-cell-input is-num"
            />
            <span v-else class="erp-num text-slate-500">{{ row.taxRate }}%</span>
          </template>
        </el-table-column>

        <el-table-column v-if="canViewPurPrice && isColVisible('discountRate')" :label="t('pur.order.colDiscountRate')" width="74" align="right">
          <template #default="{ row }">
            <el-input
              v-if="!readonly"
              v-model="getRealLine(row).discountRate"
              size="small"
              class="erp-cell-input is-num"
            />
            <span v-else class="erp-num text-slate-500">{{ row.discountRate || 0 }}%</span>
          </template>
        </el-table-column>

        <el-table-column v-if="canViewPurPrice && isColVisible('priceSource')" :label="t('pur.analytics.priceSource')" width="106" align="center">
          <template #default="{ row }">
            <el-tag :type="metaOf(PRICE_SOURCE_OPTIONS, row.priceSource || 'manual').tagType" size="small" effect="plain">
              {{ metaOf(PRICE_SOURCE_OPTIONS, row.priceSource || 'manual').label }}
            </el-tag>
          </template>
        </el-table-column>

        <el-table-column v-if="canViewPurPrice" :label="t('pur.common.fields.amountWithTax')" width="124" align="right">
          <template #default="{ row }">
            <strong class="erp-num font-semibold text-slate-900">
              {{ formatMoney(localPricing?.lines[findOrigIndex(row)]?.amountWithTax) }}
            </strong>
          </template>
        </el-table-column>

        <el-table-column v-if="readonly || Boolean(currentOrder)" :label="t('pur.order.colReceiveProgress')" width="168">
          <template #default="{ row }">
            <DocProgressCell
              :current="row.executedQty"
              :total="row.qty"
              :done-text="t('pur.order.chipDone')"
              :remain-prefix="t('pur.order.chipPending')"
              :tooltip="t('pur.order.progressTooltip', { received: formatQty(row.executedQty), remain: formatQty(Math.max(0, toNumber(row.qty) - toNumber(row.executedQty))) })"
            />
          </template>
        </el-table-column>

        <el-table-column :label="t('pur.requisition.expectedDateLabel')" width="128">
          <template #default="{ row }">
            <el-date-picker
              v-if="!readonly"
              v-model="getRealLine(row).expectedDate"
              type="date"
              value-format="YYYY-MM-DD"
              size="small"
              class="erp-cell-input"
              style="width: 114px"
            />
            <div v-else class="inline-flex items-center whitespace-nowrap">
              <span class="erp-num">{{ row.expectedDate || '—' }}</span>
              <el-tooltip
                v-if="daysEarly(row.expectedDate) > 0"
                :content="t('pur.order.earlyDaysTooltip', { date: form.expectedDate, days: daysEarly(row.expectedDate) })"
                placement="top"
              >
                <i class="ml-1.5 inline-block h-1.5 w-1.5 rounded-full bg-amber-600" />
              </el-tooltip>
            </div>
          </template>
        </el-table-column>

        <el-table-column v-if="isColVisible('remark')" :label="t('pur.priceChange.colLineRemark')" min-width="120">
          <template #default="{ row }">
            <el-input
              v-if="!readonly"
              v-model="getRealLine(row).remark"
              size="small"
              :placeholder="t('pur.common.fields.remark')"
              class="erp-cell-input"
            />
            <span v-else class="text-slate-600">{{ row.remark || '—' }}</span>
          </template>
        </el-table-column>

        <el-table-column v-if="!readonly" :label="t('pur.common.fields.operation')" width="76" align="center" fixed="right">
          <template #default="{ row }">
            <div class="inline-flex items-center gap-0.5">
              <el-button
                v-if="!isSourceLocked"
                link
                size="small"
                :icon="CopyDocument"
                :title="t('pur.requisition.copyRowTitle')"
                class="!text-slate-500 hover:!text-slate-900"
                @click="copyLine(row)"
              />
              <el-button
                link
                size="small"
                :icon="Delete"
                :title="t('pur.requisition.deleteRowTitle')"
                :disabled="form.items.length <= 1"
                class="!text-slate-500 hover:!text-red-600"
                @click="removeLine(row)"
              />
            </div>
          </template>
        </el-table-column>
      </el-table>

      <template #footer-left>
        <span>{{ t('pur.requisition.footerTotalPrefix') }} <strong class="font-semibold text-slate-900">{{ lineStats.total }}</strong> {{ t('pur.requisition.footerTotalSuffix') }}</span>
        <template v-if="lineFilter !== 'all'">
          <span class="text-slate-300">·</span>
          <span>{{ t('pur.requisition.footerFilteredNote', { count: filteredItems.length }) }}</span>
        </template>
      </template>

      <template v-if="canViewPurPrice && localPricing" #footer-right>
        <span class="erp-summary-item">
          {{ t('pur.common.fields.amount') }}<strong>{{ currencySymbol }}{{ formatMoney(localPricing.amount) }}</strong>
        </span>
        <span class="erp-summary-item">
          {{ t('pur.common.fields.taxAmount') }}<strong>{{ currencySymbol }}{{ formatMoney(localPricing.taxAmount) }}</strong>
        </span>
        <span class="erp-summary-item">
          {{ t('pur.order.extraFeeShort') }}<strong>{{ currencySymbol }}{{ formatMoney(form.extraFee || 0) }}</strong>
        </span>
        <span class="erp-summary-item is-total">
          {{ t('pur.quote.colTotalAmountWithTax') }}<strong>{{ currencySymbol }}{{ formatMoney(totalInclWithFee) }}</strong>
        </span>
      </template>

      <!-- ==================== 扩展页签：变更记录 ==================== -->
      <template #tab-changes>
        <div class="mb-3 flex items-center justify-between text-xs text-slate-500">
          <span>{{ t('pur.order.changesSummary', { count: orderChanges.length }) }}</span>
          <el-button
            v-if="currentOrder && canContinueOrder(currentOrder) && hasPerm('pur:order_change:add')"
            size="small"
            class="!border-dashed"
            :icon="Plus"
            @click="goOrderChange(currentOrder)"
          >
            {{ t('pur.order.launchNewChangeBtn') }}
          </el-button>
        </div>
        <el-empty v-if="!orderChanges.length" :description="t('pur.order.noChangesEmpty')" :image-size="60" />
        <div v-else class="overflow-hidden rounded-[10px] border border-slate-200">
          <el-table :data="orderChanges" size="small" class="erp-bill-table">
            <el-table-column :label="t('pur.order.colChangeSeq')" width="76" align="center">
              <template #default="{ row }">
                <span class="text-slate-500">{{ t('pur.order.changeSeqText', { seq: row.changeSeq }) }}</span>
              </template>
            </el-table-column>
            <el-table-column :label="t('pur.priceChange.colBillNo')" width="170">
              <template #default="{ row }">
                <el-link type="primary" class="font-mono text-xs" @click="viewChangeBill(row)">
                  {{ row.billNo }}
                </el-link>
              </template>
            </el-table-column>
            <el-table-column :label="t('pur.priceChange.colBillDate')" width="110">
              <template #default="{ row }">
                <span class="erp-num">{{ formatDate(row.billDate) }}</span>
              </template>
            </el-table-column>
            <el-table-column :label="t('pur.order.colQtyChange')" width="150" align="right">
              <template #default="{ row }">
                <span class="erp-num">{{ formatQty(row.oldTotalQty) }} → {{ formatQty(row.newTotalQty) }}</span>
              </template>
            </el-table-column>
            <el-table-column v-if="canViewPurPrice" :label="t('pur.order.colGoodsAmountChange')" width="210" align="right">
              <template #default="{ row }">
                <span class="erp-num">
                  {{ currencySymbol }}{{ formatMoney(row.oldAmountWithTax) }} → {{ currencySymbol }}{{ formatMoney(row.newAmountWithTax) }}
                </span>
              </template>
            </el-table-column>
            <el-table-column prop="changeReason" :label="t('pur.priceChange.changeReasonLabel')" min-width="160" show-overflow-tooltip />
            <el-table-column :label="t('pur.common.fields.status')" width="96" align="center">
              <template #default="{ row }">
                <el-tag :type="metaOf(DOC_STATUS_OPTIONS, row.docStatus).tagType" size="small">
                  {{ metaOf(DOC_STATUS_OPTIONS, row.docStatus).label }}
                </el-tag>
              </template>
            </el-table-column>
          </el-table>
        </div>
      </template>

      <!-- ==================== 扩展页签：发运与签收 ==================== -->
      <template #tab-shipments>
        <div class="mb-3 flex items-center justify-between text-xs text-slate-500">
          <span>{{ t('pur.order.shipmentsSummary', { count: linkedShipments.length }) }}</span>
          <el-button
            v-if="currentOrder && currentOrder.docStatus === 'approved' && !currentOrder.closed && hasPerm('pur:shipment:add')"
            size="small"
            class="!border-dashed"
            :icon="Plus"
            @click="router.push({ path: '/logistics/pur-shipment/edit', query: { supplierId: currentOrder.supplierId, orderId: currentOrder.id } })"
          >
            {{ t('pur.order.actPushShipment') }}
          </el-button>
        </div>
        <el-empty v-if="!linkedShipments.length" :description="t('pur.order.noShipmentsEmpty')" :image-size="60" />
        <div v-else class="overflow-hidden rounded-[10px] border border-slate-200">
          <el-table :data="linkedShipments" size="small" class="erp-bill-table">
            <el-table-column :label="t('pur.order.colShipmentNo')" width="170">
              <template #default="{ row }">
                <el-link
                  type="primary"
                  class="font-mono text-xs"
                  @click="router.push({ path: '/logistics/pur-shipment/edit', query: { id: row.id, mode: 'view' } })"
                >
                  {{ row.shipmentNo }}
                </el-link>
              </template>
            </el-table-column>
            <el-table-column :label="t('pur.order.colCarrier')" min-width="120" show-overflow-tooltip>
              <template #default="{ row }">{{ row.carrier || '—' }}</template>
            </el-table-column>
            <el-table-column :label="t('pur.order.colTrackingNo')" min-width="160" show-overflow-tooltip>
              <template #default="{ row }">
                <span class="font-mono text-xs text-slate-500">{{ row.trackingNo || '—' }}</span>
              </template>
            </el-table-column>
            <el-table-column :label="t('pur.order.colExpectedArrival')" width="120">
              <template #default="{ row }">
                <span class="erp-num">{{ row.expectedArrivalAt ? formatDate(row.expectedArrivalAt) : '—' }}</span>
              </template>
            </el-table-column>
            <el-table-column :label="t('pur.common.fields.status')" width="96" align="center">
              <template #default="{ row }">
                <el-tag :type="unifiedStatusMeta(row.status, row.statusLabel, row.statusTag).tagType" size="small">
                  {{ unifiedStatusMeta(row.status, row.statusLabel, row.statusTag).label }}
                </el-tag>
              </template>
            </el-table-column>
            <el-table-column :label="t('pur.common.fields.remark')" min-width="140" show-overflow-tooltip>
              <template #default="{ row }">{{ row.remark || '—' }}</template>
            </el-table-column>
          </el-table>
        </div>
      </template>

      <!-- ==================== 扩展页签：执行偏差 ==================== -->
      <template v-if="currentOrder && canViewPurPrice" #tab-variance>
        <div class="erp-kpi-grid">
          <div class="erp-kpi-card">
            <div class="text-xs text-slate-500">{{ t('pur.order.kpiEstSpendTitle') }}</div>
            <div class="erp-num text-xl font-bold text-slate-900">
              {{ currencySymbol }}{{ formatMoney(currentOrder.estAmountWithTax) }}
            </div>
            <div class="text-[11px] text-slate-500">{{ t('pur.order.kpiEstSpendDesc') }}</div>
          </div>
          <div class="erp-kpi-card">
            <div class="text-xs text-slate-500">{{ t('pur.order.kpiReceiptTitle') }}</div>
            <div class="erp-num text-xl font-bold text-blue-600">
              {{ currencySymbol }}{{ formatMoney(currentOrder.actualReceiptAmountWithTax) }}
            </div>
            <div class="text-[11px] text-slate-500">{{ t('pur.order.kpiReceiptPctDesc', { pct: variancePct }) }}</div>
          </div>
          <div class="erp-kpi-card">
            <div class="text-xs text-slate-500">{{ t('pur.order.kpiReturnTitle') }}</div>
            <div class="erp-num text-xl font-bold text-amber-700">
              {{ currencySymbol }}{{ formatMoney(currentOrder.actualReturnAmountWithTax) }}
            </div>
            <div class="text-[11px] text-slate-500">{{ t('pur.order.kpiReturnDesc') }}</div>
          </div>
          <div class="erp-kpi-card">
            <div class="text-xs text-slate-500">{{ t('pur.order.kpiNetSpendTitle') }}</div>
            <div class="erp-num text-xl font-bold text-emerald-700">
              {{ currencySymbol }}{{ formatMoney(currentOrder.actualNetSpendWithTax) }}
            </div>
            <div class="text-[11px] text-slate-500">{{ t('pur.order.kpiNetSpendDesc') }}</div>
          </div>
        </div>
        <div class="mt-3 rounded-lg border border-slate-100 bg-slate-50 px-3 py-2.5 text-xs leading-relaxed text-slate-500">
          {{ t('pur.order.varianceNoteBase') }}
          <span v-if="lineStats.pending > 0">
            {{ t('pur.order.varianceNotePending', { count: lineStats.pending }) }}
          </span>
          <span v-else>{{ t('pur.order.varianceNoteDone') }}</span>
        </div>
      </template>
    </DocBodyCard>

    <LineChangeDrawer
      v-model="lineChangeVisible"
      src-type="pur_order"
      :src-line-id="lineChangeLineId"
      :item-label="lineChangeLabel"
    />
  </div>
</template>
