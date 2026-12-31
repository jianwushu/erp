<script setup lang="ts">
/**
 * 采购收料单表单主体（新建 / 编辑 / 查看共用，风格 A+ 双卡布局）。
 * 支持正式收料 / 零散采购双模式与行级「需入库」开关。
 */
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { ElMessage } from 'element-plus'
import { CopyDocument, Delete, Plus } from '@element-plus/icons-vue'
import {
  calcDocPricing,
  DocBodyCard,
  DocColumnSelector,
  DocHeaderCard,
  DocKvField,
  ERP_FIELD_PERMS,
  RemoteSelect,
  syncPricesOnTaxModeChange,
  TaxModeSwitch,
  TaxRateSelect,
  useColumnConfig,
  useFieldPerm,
} from '@/erp-kit'
import {
  checkReceiveExtOrderNo,
  createReceive,
  formatMoney,
  formatPrice,
  formatQty,
  getReceive,
  listPurOrgOptions,
  metaOf,
  pagePurItems,
  pagePurSuppliers,
  PLATFORM_TYPE_OPTIONS,
  PURCHASE_MODE_OPTIONS,
  todayStr,
  updateReceive,
  type ExtOrderCheckMatch,
  type PurItemOption,
  type PurOrgDept,
  type PurOrgUser,
  type PurReceive,
  type PurSupplierOption,
  type PurTaxRateOption,
  type PurWarehouseOption,
} from '@/modules/erp/pur/api'

const props = withDefaults(
  defineProps<{
    docId?: string
    readonly?: boolean
    initialPurchaseMode?: 'formal' | 'sporadic'
  }>(),
  { docId: '', readonly: false, initialPurchaseMode: 'formal' },
)

const emit = defineEmits<{
  (e: 'saved', doc: PurReceive): void
  (e: 'loaded', doc: PurReceive | null): void
  (e: 'loading', v: boolean): void
  (e: 'dirtyChange', dirty: boolean): void
}>()

const { t } = useI18n()
const { canViewPurPrice } = useFieldPerm()

const loading = ref(false)
const saving = ref(false)
const refsLoaded = ref(false)
const activeTab = ref('items')

const suppliers = ref<PurSupplierOption[]>([])
const warehouses = ref<PurWarehouseOption[]>([])
const taxRates = ref<PurTaxRateOption[]>([])
const items = ref<PurItemOption[]>([])
const users = ref<PurOrgUser[]>([])
const depts = ref<PurOrgDept[]>([])
const usersLoaded = ref(false)
const usersLoading = ref(false)
const deptsLoaded = ref(false)
const deptsLoading = ref(false)
const itemCacheMap = reactive<Record<string, PurItemOption>>({})
const currentDoc = ref<PurReceive | null>(null)
const extOrderMatches = ref<ExtOrderCheckMatch[]>([])

function cacheItemOption(opt?: PurItemOption | null) {
  if (!opt?.id) return
  itemCacheMap[opt.id] = opt
}

function fetchSupplierPage(params: { keyword: string; page: number; pageSize: number }) {
  return pagePurSuppliers(params).then((res) => {
    for (const s of res.list || []) {
      if (!suppliers.value.some((x) => x.id === s.id)) {
        suppliers.value = [...suppliers.value, s]
      }
    }
    return res
  })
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
    users.value = orgRes?.users || []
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
    depts.value = orgRes?.depts || []
    deptsLoaded.value = true
  } finally {
    deptsLoading.value = false
  }
}

const supplierFallbackOption = computed(() => {
  if (!form.supplierId) return null
  if (currentDoc.value?.supplierId === form.supplierId && currentDoc.value?.supplierName) {
    const code = currentDoc.value.supplierCode ? `${currentDoc.value.supplierCode} ` : ''
    return { value: form.supplierId, label: `${code}${currentDoc.value.supplierName}` }
  }
  const s = supplierMap.value.get(form.supplierId)
  return s ? { value: s.id, label: `${s.supplierCode} ${s.supplierName}` } : null
})

function itemFallbackOption(row: { itemId: string; itemCode?: string; itemName?: string; spec?: string }) {
  if (!row.itemId) return null
  const label = `${row.itemCode || ''} ${row.itemName || ''}${row.spec ? ` (${row.spec})` : ''}`.trim()
  return label ? { value: row.itemId, label } : null
}

const itemMap = computed(() => {
  const m = new Map<string, PurItemOption>()
  for (const it of items.value) m.set(it.id, it)
  for (const [id, it] of Object.entries(itemCacheMap)) {
    if (!m.has(id)) m.set(id, it)
  }
  return m
})

const supplierMap = computed(() => {
  const m = new Map<string, PurSupplierOption>()
  for (const s of suppliers.value) m.set(s.id, s)
  return m
})

const userMap = computed(() => {
  const m = new Map<string, PurOrgUser>()
  for (const u of users.value) m.set(u.id, u)
  return m
})

const deptMap = computed(() => {
  const m = new Map<string, PurOrgDept>()
  for (const d of depts.value) m.set(d.id, d)
  return m
})

const {
  columns: lineColumns,
  visibleKeys: lineVisibleKeys,
  isVisible: isColVisible,
  resetColumns: resetLineColumns,
} = useColumnConfig('pur_receive_lines_v2', [
  { key: 'item', label: t('pur.common.fields.item'), group: t('pur.receive.colGroupCore'), locked: true },
  { key: 'needStock', label: t('pur.receive.colNeedStock'), group: t('pur.receive.colGroupCore'), locked: true },
  { key: 'qty', label: t('pur.receive.colQty'), group: t('pur.receive.colGroupCore'), locked: true },
  { key: 'dest', label: t('pur.receive.colDest'), group: t('pur.receive.colGroupDest'), defaultVisible: true },
  { key: 'price', label: t('pur.receive.colUnitPrice'), group: t('pur.receive.colGroupFinance'), locked: true, perm: ERP_FIELD_PERMS.PUR_PRICE },
  { key: 'taxRate', label: t('pur.receive.colTaxRate'), group: t('pur.receive.colGroupFinance'), defaultVisible: true, perm: ERP_FIELD_PERMS.PUR_PRICE },
  { key: 'amountWithTax', label: t('pur.common.fields.amountWithTax'), group: t('pur.receive.colGroupFinance'), locked: true, perm: ERP_FIELD_PERMS.PUR_PRICE },
  { key: 'productUrl', label: t('pur.receive.colProductUrl'), group: t('pur.receive.colGroupOther'), defaultVisible: false },
  { key: 'remark', label: t('pur.receive.colLineRemark'), group: t('pur.receive.colGroupOther'), defaultVisible: false },
])

interface ReceiveFormLine {
  poId?: string | null
  poItemId?: string | null
  itemId: string
  itemCode?: string
  itemName?: string
  spec?: string
  unitId: string
  needStock: boolean
  qty: string
  warehouseId: string
  receiveDeptId: string
  receiverId: string
  price: string
  taxRate: string
  priceWithTax: string
  productUrl: string
  remark: string
}

const form = reactive({
  id: '',
  billDate: todayStr(),
  purchaseMode: (props.initialPurchaseMode || 'formal') as 'formal' | 'sporadic',
  supplierId: '',
  orderId: '' as string | null,
  warehouseId: '',
  receiveDeptId: '',
  receiverId: '',
  platformType: '',
  shopName: '',
  extOrderNo: '',
  trackingNo: '',
  buyerId: '',
  currencyCode: 'CNY',
  exchangeRate: '1',
  taxIncluded: true,
  remark: '',
  items: [] as ReceiveFormLine[],
})

const isSporadic = computed(() => form.purchaseMode === 'sporadic')
const hasLinkedOrder = computed(() => Boolean(form.orderId || form.items.some((l) => l.poId || l.poItemId)))

const purchaseModeDisplay = computed(() => metaOf(PURCHASE_MODE_OPTIONS, form.purchaseMode).label)
const supplierDisplay = computed(
  () => currentDoc.value?.supplierName || supplierMap.value.get(form.supplierId)?.supplierName || '',
)
const warehouseDisplay = computed(
  () =>
    warehouses.value.find((w) => w.id === form.warehouseId)?.whName ||
    currentDoc.value?.warehouseName ||
    '',
)
const buyerDisplay = computed(() => {
  const u = userMap.value.get(form.buyerId)
  return u ? u.nickname || u.username : currentDoc.value?.buyerName || ''
})
const receiveDeptDisplay = computed(
  () => deptMap.value.get(form.receiveDeptId)?.name || currentDoc.value?.receiveDeptName || '',
)
const receiverDisplay = computed(() => {
  const u = userMap.value.get(form.receiverId)
  return u ? u.nickname || u.username : currentDoc.value?.receiverName || ''
})

function handlePurchaseModeChange(mode: string | number | boolean | undefined) {
  if (mode === 'sporadic') {
    form.orderId = ''
    for (const l of form.items) {
      l.poId = null
      l.poItemId = null
      if (l.taxRate === '13') l.taxRate = '0'
    }
  } else {
    extOrderMatches.value = []
  }
}

async function handleExtOrderNoBlur() {
  const v = form.extOrderNo.trim()
  if (!isSporadic.value || !v) {
    extOrderMatches.value = []
    return
  }
  try {
    const res = await checkReceiveExtOrderNo(v, form.id || undefined)
    extOrderMatches.value = res?.matches || []
  } catch {
    extOrderMatches.value = []
  }
}

function handleTaxIncludedChange(_next: boolean, prev: boolean) {
  syncPricesOnTaxModeChange(form.items, prev, undefined, form.exchangeRate || '1')
}

const docTotals = computed(() =>
  calcDocPricing({
    taxIncluded: form.taxIncluded,
    exchangeRate: form.exchangeRate || '1',
    lines: form.items.map((l) => ({
      qty: l.qty || '0',
      price: l.price || '0',
      priceWithTax: l.priceWithTax || '0',
      taxRate: l.taxRate || '0',
      discountRate: '0',
    })),
  }),
)

const qtySummary = computed(() => {
  let stockRows = 0
  let nonStockRows = 0
  for (const l of form.items) {
    if (l.needStock) stockRows++
    else nonStockRows++
  }
  return { stockRows, nonStockRows }
})

let initialSnapshot = ''
function takeSnapshot() {
  return JSON.stringify({
    billDate: form.billDate,
    purchaseMode: form.purchaseMode,
    supplierId: form.supplierId,
    warehouseId: form.warehouseId,
    receiveDeptId: form.receiveDeptId,
    receiverId: form.receiverId,
    platformType: form.platformType,
    shopName: form.shopName,
    extOrderNo: form.extOrderNo,
    trackingNo: form.trackingNo,
    buyerId: form.buyerId,
    taxIncluded: form.taxIncluded,
    remark: form.remark,
    items: form.items,
  })
}

function isDirty(): boolean {
  if (props.readonly) return false
  return takeSnapshot() !== initialSnapshot
}

watch(
  form,
  () => {
    emit('dirtyChange', isDirty())
  },
  { deep: true },
)

function createEmptyLine(): ReceiveFormLine {
  return {
    itemId: '',
    unitId: '',
    needStock: true,
    qty: '1',
    warehouseId: form.warehouseId || '',
    receiveDeptId: form.receiveDeptId || '',
    receiverId: form.receiverId || '',
    price: '0',
    taxRate: form.purchaseMode === 'sporadic' ? '0' : '13',
    priceWithTax: '0',
    productUrl: '',
    remark: '',
  }
}

function addLine() {
  form.items.push(createEmptyLine())
}

function copyLine(idx: number) {
  const src = form.items[idx]
  if (!src) return
  form.items.splice(idx + 1, 0, {
    ...src,
    poId: null,
    poItemId: null,
  })
}

function removeLine(idx: number) {
  if (form.items.length <= 1) return
  form.items.splice(idx, 1)
}

function onSelectItem(line: ReceiveFormLine) {
  const info = itemMap.value.get(line.itemId)
  if (!info) return
  line.itemCode = info.itemCode
  line.itemName = info.itemName
  line.spec = info.spec
  line.unitId = info.baseUnitId || ''
  line.needStock = info.needStock !== false
  if (line.needStock && !line.warehouseId) {
    line.warehouseId = info.defaultWhId || form.warehouseId || ''
  }
}

function resetCreateForm() {
  currentDoc.value = null
  extOrderMatches.value = []
  activeTab.value = 'items'
  Object.assign(form, {
    id: '',
    billDate: todayStr(),
    purchaseMode: props.initialPurchaseMode || 'formal',
    supplierId: '',
    orderId: null,
    warehouseId: '',
    receiveDeptId: '',
    receiverId: '',
    platformType: '',
    shopName: '',
    extOrderNo: '',
    trackingNo: '',
    buyerId: '',
    currencyCode: 'CNY',
    exchangeRate: '1',
    taxIncluded: true,
    remark: '',
    items: [createEmptyLine()],
  })
  emit('loaded', null)
  initialSnapshot = takeSnapshot()
  emit('dirtyChange', false)
}

async function loadRefs() {
  if (refsLoaded.value) return
  const orgRes = await listPurOrgOptions(['warehouses', 'taxRates']).catch(() => ({
    warehouses: [] as PurWarehouseOption[],
    taxRates: [] as PurTaxRateOption[],
  }))
  warehouses.value = orgRes?.warehouses || []
  taxRates.value = orgRes?.taxRates || []
  refsLoaded.value = true
}

async function loadDoc(id: string) {
  loading.value = true
  emit('loading', true)
  try {
    if (!id) {
      await loadRefs()
      resetCreateForm()
      return
    }
    const refsPromise = props.readonly ? Promise.resolve() : loadRefs()
    const [detail] = await Promise.all([getReceive(id), refsPromise])
    currentDoc.value = detail
    extOrderMatches.value = []
    Object.assign(form, {
      id: detail.id,
      billDate: detail.billDate ? String(detail.billDate).slice(0, 10) : todayStr(),
      purchaseMode: detail.purchaseMode === 'sporadic' ? 'sporadic' : 'formal',
      supplierId: detail.supplierId || '',
      orderId: detail.orderId || null,
      warehouseId: detail.warehouseId || '',
      receiveDeptId: detail.receiveDeptId || '',
      receiverId: detail.receiverId || '',
      platformType: detail.platformType || '',
      shopName: detail.shopName || '',
      extOrderNo: detail.extOrderNo || '',
      trackingNo: detail.trackingNo || '',
      buyerId: detail.buyerId || '',
      currencyCode: detail.currencyCode || 'CNY',
      exchangeRate: String(detail.exchangeRate ?? '1'),
      taxIncluded: detail.taxIncluded !== false,
      remark: detail.remark || '',
      items: (detail.items || []).map((it) => {
        const info = itemMap.value.get(it.itemId)
        return {
          poId: it.poId || null,
          poItemId: it.poItemId || null,
          itemId: it.itemId,
          itemCode: it.itemCode || info?.itemCode || '',
          itemName: it.itemName || info?.itemName || '',
          spec: it.spec || info?.spec || '',
          unitId: it.unitId || info?.baseUnitId || '',
          needStock: it.needStock !== false,
          qty: String(it.qty ?? '0'),
          warehouseId: it.warehouseId || '',
          warehouseName: it.warehouseName || '',
          receiveDeptId: it.receiveDeptId || '',
          receiveDeptName: it.receiveDeptName || '',
          receiverId: it.receiverId || '',
          price: String(it.price ?? '0'),
          taxRate: String(it.taxRate ?? '0'),
          priceWithTax: String(it.priceWithTax ?? '0'),
          productUrl: it.productUrl || '',
          remark: it.remark || '',
        }
      }),
    })
    emit('loaded', detail)
    initialSnapshot = takeSnapshot()
    emit('dirtyChange', false)
  } finally {
    loading.value = false
    emit('loading', false)
  }
}

async function handleSave(): Promise<boolean> {
  if (form.purchaseMode === 'formal' && !form.supplierId) {
    ElMessage.warning(t('pur.receive.formalSupplierRequired'))
    return false
  }
  if (form.purchaseMode === 'sporadic' && !form.supplierId && !form.platformType && !form.shopName.trim()) {
    ElMessage.warning(t('pur.receive.sporadicSourceRequired'))
    return false
  }
  if (!form.items.length) {
    ElMessage.warning(t('pur.receive.itemsRequired'))
    return false
  }
  for (let i = 0; i < form.items.length; i++) {
    const l = form.items[i]
    if (!l.itemId) {
      ElMessage.warning(t('pur.receive.lineItemRequired', { row: i + 1 }))
      return false
    }
    if (!(Number(l.qty) > 0)) {
      ElMessage.warning(t('pur.receive.lineQtyRequired', { row: i + 1 }))
      return false
    }
  }

  const payload = {
    billDate: `${form.billDate}T00:00:00Z`,
    purchaseMode: form.purchaseMode,
    supplierId: form.supplierId || null,
    orderId: form.orderId || null,
    warehouseId: form.warehouseId || null,
    receiveDeptId: form.receiveDeptId || null,
    receiverId: form.receiverId || null,
    platformType: isSporadic.value ? form.platformType : '',
    shopName: isSporadic.value ? form.shopName.trim() : '',
    extOrderNo: isSporadic.value ? form.extOrderNo.trim() : '',
    trackingNo: form.trackingNo.trim(),
    buyerId: form.buyerId || null,
    currencyCode: form.currencyCode,
    exchangeRate: form.exchangeRate || '1',
    taxIncluded: form.taxIncluded,
    remark: form.remark,
    items: form.items.map((l) => ({
      poId: l.poId || null,
      poItemId: l.poItemId || null,
      itemId: l.itemId,
      unitId: l.unitId || itemMap.value.get(l.itemId)?.baseUnitId || '',
      needStock: l.needStock,
      qty: l.qty,
      warehouseId: l.needStock ? l.warehouseId || null : null,
      receiveDeptId: l.receiveDeptId || null,
      receiverId: l.receiverId || null,
      price: l.price || '0',
      taxRate: l.taxRate || '0',
      priceWithTax: l.priceWithTax || '0',
      productUrl: isSporadic.value ? l.productUrl.trim() : '',
      remark: l.remark,
    })),
  }

  saving.value = true
  try {
    const saved = form.id ? await updateReceive(form.id, payload) : await createReceive(payload)
    ElMessage.success(form.id ? t('pur.receive.updatedSuccess') : t('pur.receive.createdSuccess'))
    currentDoc.value = saved
    initialSnapshot = takeSnapshot()
    emit('dirtyChange', false)
    emit('saved', saved)
    return true
  } finally {
    saving.value = false
  }
}

watch(
  () => [props.docId, props.initialPurchaseMode],
  ([id]) => {
    void loadDoc(id || '')
  },
  { immediate: true },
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

onMounted(() => {
  if (!props.readonly) void loadRefs()
})

async function reload() {
  if (props.docId) await loadDoc(props.docId)
}

defineExpose({ handleSave, isDirty, reload, saving })
</script>

<template>
  <div v-loading="loading" class="space-y-3.5">
    <!-- ==================== 卡 1：表头卡片 ==================== -->
    <DocHeaderCard :audit-doc="currentDoc">
      <DocKvField :label="t('pur.receive.purchaseModeLabel')" required :readonly="readonly" :value="purchaseModeDisplay">
        <el-radio-group
          v-model="form.purchaseMode"
          size="small"
          :disabled="hasLinkedOrder"
          @change="handlePurchaseModeChange"
        >
          <el-radio-button v-for="o in PURCHASE_MODE_OPTIONS" :key="o.value" :value="o.value">
            {{ o.label }}
          </el-radio-button>
        </el-radio-group>
      </DocKvField>

      <DocKvField :label="t('pur.common.fields.supplier')" :required="!isSporadic" :readonly="readonly" :value="supplierDisplay">
        <RemoteSelect
          v-model="form.supplierId"
          :fetcher="fetchSupplierPage"
          :page-size="10"
          :label-formatter="(s: PurSupplierOption) => `${s.supplierCode} ${s.supplierName}`"
          :fallback-option="supplierFallbackOption"
          :disabled="hasLinkedOrder"
          :clearable="isSporadic && !hasLinkedOrder"
          :placeholder="isSporadic ? t('pur.receive.supplierOptionalPlaceholder') : t('pur.receive.supplierRequiredPlaceholder')"
          size="small"
        />
      </DocKvField>

      <DocKvField :label="t('pur.receive.colBillDate')" required num :readonly="readonly" :value="form.billDate">
        <el-date-picker
          v-model="form.billDate"
          type="date"
          size="small"
          value-format="YYYY-MM-DD"
          style="width: 100%"
        />
      </DocKvField>

      <DocKvField :label="t('pur.receive.suggestedWarehouseLabel')" :readonly="readonly" :value="warehouseDisplay">
        <div class="flex w-full items-center gap-2">
          <el-select
            v-model="form.warehouseId"
            filterable
            clearable
            size="small"
            :placeholder="t('pur.receive.suggestedWarehousePlaceholder')"
            style="width: 100%"
          >
            <el-option v-for="w in warehouses" :key="w.id" :label="w.whName" :value="w.id" />
          </el-select>
        </div>
      </DocKvField>

      <DocKvField :label="t('pur.receive.buyerLabel')" :readonly="readonly" :value="buyerDisplay">
        <el-select
          v-model="form.buyerId"
          filterable
          clearable
          size="small"
          :loading="usersLoading"
          :placeholder="t('pur.receive.buyerPlaceholder')"
          style="width: 100%"
          @visible-change="ensureUsersLoaded"
        >
          <el-option
            v-if="form.buyerId && currentDoc?.buyerId === form.buyerId && currentDoc?.buyerName && !users.some((u) => u.id === form.buyerId)"
            :key="`fb-buyer-${form.buyerId}`"
            :label="currentDoc.buyerName"
            :value="form.buyerId"
          />
          <el-option v-for="u in users" :key="u.id" :label="u.nickname || u.username" :value="u.id" />
        </el-select>
      </DocKvField>

      <DocKvField :label="t('pur.receive.receiveDeptLabel')" :readonly="readonly" :value="receiveDeptDisplay">
        <el-select
          v-model="form.receiveDeptId"
          filterable
          clearable
          size="small"
          :loading="deptsLoading"
          :placeholder="t('pur.receive.receiveDeptPlaceholder')"
          style="width: 100%"
          @visible-change="ensureDeptsLoaded"
        >
          <el-option
            v-if="form.receiveDeptId && currentDoc?.receiveDeptId === form.receiveDeptId && currentDoc?.receiveDeptName && !depts.some((d) => d.id === form.receiveDeptId)"
            :key="`fb-dept-${form.receiveDeptId}`"
            :label="currentDoc.receiveDeptName"
            :value="form.receiveDeptId"
          />
          <el-option v-for="d in depts" :key="d.id" :label="d.name" :value="d.id" />
        </el-select>
      </DocKvField>

      <DocKvField :label="t('pur.receive.receiverLabel')" :readonly="readonly" :value="receiverDisplay">
        <el-select
          v-model="form.receiverId"
          filterable
          clearable
          size="small"
          :loading="usersLoading"
          :placeholder="t('pur.receive.receiverPlaceholder')"
          style="width: 100%"
          @visible-change="ensureUsersLoaded"
        >
          <el-option
            v-if="form.receiverId && currentDoc?.receiverId === form.receiverId && currentDoc?.receiverName && !users.some((u) => u.id === form.receiverId)"
            :key="`fb-recv-${form.receiverId}`"
            :label="currentDoc.receiverName"
            :value="form.receiverId"
          />
          <el-option v-for="u in users" :key="u.id" :label="u.nickname || u.username" :value="u.id" />
        </el-select>
      </DocKvField>

      <DocKvField :label="t('pur.receive.trackingNoLabel')" mono :readonly="readonly" :value="form.trackingNo">
        <el-input v-model="form.trackingNo" size="small" :placeholder="t('pur.receive.trackingNoPlaceholder')" />
      </DocKvField>

      <template v-if="isSporadic">
        <div
          class="col-span-full rounded-lg border border-amber-200/80 bg-amber-50/40 px-3 py-2.5"
        >
          <div class="mb-2 flex items-center justify-between text-xs font-medium text-amber-800">
            <span>{{ t('pur.receive.sporadicSourceBanner') }}</span>
            <span v-if="extOrderMatches.length" class="text-red-600">
              {{ t('pur.receive.extOrderDuplicateWarn', { bills: extOrderMatches.map((m) => m.billNo).join(', ') }) }}
            </span>
          </div>
          <div class="grid grid-cols-1 gap-x-6 gap-y-2 md:grid-cols-3">
            <DocKvField
              :label="t('pur.receive.platformTypeLabel')"
              :required="!form.supplierId && !form.shopName.trim()"
              :readonly="readonly"
              :value="form.platformType ? metaOf(PLATFORM_TYPE_OPTIONS, form.platformType).label : ''"
            >
              <el-select v-model="form.platformType" clearable size="small" :placeholder="t('pur.receive.platformTypePlaceholder')" style="width: 100%">
                <el-option v-for="o in PLATFORM_TYPE_OPTIONS" :key="o.value" :label="o.label" :value="o.value" />
              </el-select>
            </DocKvField>
            <DocKvField :label="t('pur.receive.shopNameLabel')" :readonly="readonly" :value="form.shopName">
              <el-input v-model="form.shopName" size="small" :placeholder="t('pur.receive.shopNamePlaceholder')" />
            </DocKvField>
            <DocKvField :label="t('pur.receive.extOrderNoLabel')" mono :readonly="readonly" :value="form.extOrderNo">
              <el-input v-model="form.extOrderNo" size="small" :placeholder="t('pur.receive.extOrderNoPlaceholder')" @blur="handleExtOrderNoBlur" />
            </DocKvField>
          </div>
        </div>
      </template>

      <DocKvField :label="t('pur.receive.headerRemarkLabel')" :span="4" multiline :readonly="readonly" :value="form.remark">
        <el-input
          v-model="form.remark"
          type="textarea"
          size="small"
          :autosize="{ minRows: 1, maxRows: 4 }"
          :placeholder="t('pur.receive.headerRemarkLabel')"
        />
      </DocKvField>
    </DocHeaderCard>

    <!-- ==================== 卡 2：明细与关联页签卡片 ==================== -->
    <DocBodyCard
      v-model="activeTab"
      :items-label="t('pur.receive.itemsCardTitle')"
      :items-count="form.items.length"
      bill-type="pur_receive"
      :bill-id="form.id"
      :bill-no="currentDoc?.billNo || ''"
      :readonly="readonly"
    >
      <template #toolbar>
        <div class="flex flex-wrap items-center gap-2.5">
          <TaxModeSwitch
            v-if="canViewPurPrice"
            v-model="form.taxIncluded"
            :disabled="readonly"
            @change="handleTaxIncludedChange"
          />
        </div>

        <div class="ml-auto flex items-center gap-2">
          <el-button
            v-if="!readonly && !hasLinkedOrder"
            size="small"
            class="!border-dashed"
            :icon="Plus"
            @click="addLine"
          >
            {{ t('pur.receive.addLineBtn') }}
          </el-button>
          <DocColumnSelector
            v-model="lineVisibleKeys"
            :columns="lineColumns"
            compact
            @reset="resetLineColumns"
          />
        </div>
      </template>

      <el-table :data="form.items" class="erp-bill-table" :max-height="520" size="small" style="width: 100%">
        <el-table-column type="index" label="#" width="46" fixed="left" align="center" />

        <el-table-column :label="t('pur.common.fields.item')" min-width="230" fixed="left">
          <template #default="{ row }">
            <RemoteSelect
              v-if="!readonly && !row.poItemId"
              v-model="row.itemId"
              :fetcher="fetchItemPage"
              :page-size="10"
              :label-formatter="(it: PurItemOption) => `${it.itemCode} ${it.itemName}${it.spec ? ' (' + it.spec + ')' : ''}`"
              :fallback-option="itemFallbackOption(row)"
              :placeholder="t('pur.receive.selectItemPlaceholder')"
              size="small"
              class="erp-cell-select w-full"
              @change="(_val, opt) => { if (opt) cacheItemOption(opt as PurItemOption); onSelectItem(row) }"
            />
            <div v-else class="min-w-0 py-0.5">
              <div class="font-mono text-xs font-semibold leading-snug text-slate-900">
                {{ row.itemCode || itemMap.get(row.itemId)?.itemCode || '—' }}
              </div>
              <div class="mt-0.5 line-clamp-2 text-xs leading-snug text-slate-500">
                {{ row.itemName || itemMap.get(row.itemId)?.itemName || '—' }}
                <span v-if="row.spec || itemMap.get(row.itemId)?.spec">· {{ row.spec || itemMap.get(row.itemId)?.spec }}</span>
              </div>
            </div>
          </template>
        </el-table-column>

        <el-table-column :label="t('pur.receive.colNeedStock')" width="90" align="center">
          <template #default="{ row }">
            <el-switch v-if="!readonly" v-model="row.needStock" size="small" />
            <span v-else class="erp-status-badge" :class="row.needStock ? 'is-primary' : 'is-nonstock'">
              {{ row.needStock ? t('pur.receive.tagNeedStock') : t('pur.receive.tagNonStock') }}
            </span>
          </template>
        </el-table-column>

        <el-table-column :label="t('pur.receive.colQty')" width="108" align="right">
          <template #default="{ row }">
            <el-input v-if="!readonly" v-model="row.qty" size="small" class="erp-cell-input is-num" />
            <strong v-else class="erp-num font-semibold text-slate-900">{{ formatQty(row.qty) }}</strong>
          </template>
        </el-table-column>

        <el-table-column v-if="isColVisible('dest')" :label="t('pur.receive.colDest')" min-width="156">
          <template #default="{ row }">
            <template v-if="row.needStock">
              <el-select
                v-if="!readonly"
                v-model="row.warehouseId"
                clearable
                filterable
                size="small"
                :placeholder="t('pur.receive.suggestedWarehouseLabel')"
                class="erp-cell-select w-full"
              >
                <el-option v-for="w in warehouses" :key="w.id" :label="w.whName" :value="w.id" />
              </el-select>
              <span v-else class="text-slate-800">{{ row.warehouseName || warehouses.find((w) => w.id === row.warehouseId)?.whName || '—' }}</span>
            </template>
            <template v-else>
              <el-select
                v-if="!readonly"
                v-model="row.receiveDeptId"
                clearable
                filterable
                size="small"
                :loading="deptsLoading"
                :placeholder="t('pur.receive.receiveDeptLabel')"
                class="erp-cell-select w-full"
                @visible-change="ensureDeptsLoaded"
              >
                <el-option
                  v-if="row.receiveDeptId && row.receiveDeptName && !depts.some((d) => d.id === row.receiveDeptId)"
                  :key="`fb-ldept-${row.receiveDeptId}`"
                  :label="row.receiveDeptName"
                  :value="row.receiveDeptId"
                />
                <el-option v-for="d in depts" :key="d.id" :label="d.name" :value="d.id" />
              </el-select>
              <span v-else class="text-slate-600">{{ row.receiveDeptName || depts.find((d) => d.id === row.receiveDeptId)?.name || t('pur.receive.directIssue') }}</span>
            </template>
          </template>
        </el-table-column>

        <el-table-column v-if="canViewPurPrice" :label="form.taxIncluded ? t('pur.common.fields.priceWithTax') : t('pur.common.fields.price')" width="115" align="right">
          <template #default="{ row }">
            <template v-if="!readonly">
              <el-input v-if="form.taxIncluded" v-model="row.priceWithTax" size="small" class="erp-cell-input is-num" />
              <el-input v-else v-model="row.price" size="small" class="erp-cell-input is-num" />
            </template>
            <span v-else class="erp-num text-slate-800">{{ formatPrice(form.taxIncluded ? row.priceWithTax : row.price) }}</span>
          </template>
        </el-table-column>

        <el-table-column v-if="canViewPurPrice && isColVisible('taxRate')" :label="t('pur.receive.colTaxRate')" width="92" align="right">
          <template #default="{ row }">
            <TaxRateSelect v-if="!readonly" v-model="row.taxRate" :options="taxRates" />
            <span v-else class="erp-num text-slate-500">{{ row.taxRate }}%</span>
          </template>
        </el-table-column>

        <el-table-column v-if="canViewPurPrice" :label="t('pur.common.fields.amountWithTax')" width="118" align="right">
          <template #default="{ $index }">
            <strong class="erp-num font-semibold text-slate-900">{{ formatMoney(docTotals.lines[$index]?.amountWithTax) }}</strong>
          </template>
        </el-table-column>

        <el-table-column v-if="isSporadic || isColVisible('productUrl')" :label="t('pur.receive.colProductUrl')" min-width="140">
          <template #default="{ row }">
            <el-input v-if="!readonly" v-model="row.productUrl" size="small" :placeholder="t('pur.receive.productUrlPlaceholder')" class="erp-cell-input" />
            <el-link v-else-if="row.productUrl" :href="row.productUrl" target="_blank" type="primary" underline="never">{{ t('pur.receive.viewProductLink') }}</el-link>
            <span v-else class="text-slate-400">—</span>
          </template>
        </el-table-column>

        <el-table-column v-if="isColVisible('remark')" :label="t('pur.receive.colLineRemark')" min-width="120">
          <template #default="{ row }">
            <el-input v-if="!readonly" v-model="row.remark" size="small" :placeholder="t('pur.receive.colLineRemark')" class="erp-cell-input" />
            <span v-else class="text-slate-600">{{ row.remark || '—' }}</span>
          </template>
        </el-table-column>

        <el-table-column v-if="!readonly" :label="t('pur.common.fields.operation')" width="76" align="center" fixed="right">
          <template #default="{ $index }">
            <div class="inline-flex items-center gap-0.5">
              <el-button
                v-if="!hasLinkedOrder"
                link
                size="small"
                :icon="CopyDocument"
                :title="t('pur.receive.copyLineTitle')"
                class="!text-slate-500 hover:!text-slate-900"
                @click="copyLine($index)"
              />
              <el-button
                link
                size="small"
                :icon="Delete"
                :title="t('pur.receive.removeLineTitle')"
                :disabled="form.items.length <= 1"
                class="!text-slate-500 hover:!text-red-600"
                @click="removeLine($index)"
              />
            </div>
          </template>
        </el-table-column>
      </el-table>

      <template #footer-left>
        <span>{{ t('pur.receive.footerCountPrefix') }} <strong class="font-semibold text-slate-900">{{ form.items.length }}</strong> {{ t('pur.receive.footerCountSuffix') }}</span>
        <span class="text-slate-300">·</span>
        <span>{{ t('pur.receive.footerStockSummary', { stock: qtySummary.stockRows, nonStock: qtySummary.nonStockRows }) }}</span>
      </template>

      <template v-if="canViewPurPrice" #footer-right>
        <span class="erp-summary-item">
          {{ t('pur.receive.footerTaxExcludedAmount') }}<strong>¥{{ formatMoney(docTotals.amount) }}</strong>
        </span>
        <span class="erp-summary-item">
          {{ t('pur.receive.footerTaxAmount') }}<strong>¥{{ formatMoney(docTotals.taxAmount) }}</strong>
        </span>
        <span class="erp-summary-item is-total">
          {{ t('pur.receive.footerTotalAmountWithTax') }}<strong>¥{{ formatMoney(docTotals.amountWithTax) }}</strong>
        </span>
      </template>
    </DocBodyCard>
  </div>
</template>
