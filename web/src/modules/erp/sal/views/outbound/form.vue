<script setup lang="ts">
import { hasPerm } from '@/kernel/directives/perm'
/**
 * 销售出库表单主体（新建 / 编辑共用，专属页面 edit/index.vue 使用）。
 */
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { ElMessage } from 'element-plus'
import {
  calcDocPricing,
  syncPricesOnTaxModeChange,
  TaxModeSwitch,
  TaxRateSelect,
  DocHeaderCard,
  DocKvField,
  DocBodyCard,
  DocColumnSelector,
  RemoteSelect,
  useColumnConfig,
  useFieldPerm,
  type DocBodyTabDef,
  type DocTotalItem,
  type RemoteSelectFallback,
} from '@/erp-kit'
import { pickDefaultWarehouse } from '@/modules/erp/mdm/api'
import BatchSerialInput from '../../../components/BatchSerialInput.vue'
import {
  formatLocationLabel,
  normalizeLocationId,
  toPayloadLocationId,
} from '../../../composables/useWarehouseLocations'
import {
  createOutbound,
  formatDate,
  formatMoney,
  formatPrice,
  formatQty,
  getOutbound,
  listSalOrgOptions,
  listShipments,
  metaOf,
  pageSalCustomerOptions,
  pageSalItemOptions,
  SHIP_STATUS_OPTIONS,
  SOURCE_CHANNEL_OPTIONS,
  todayStr,
  updateOutbound,
  type SalCustomerOption,
  type SalItemOption,
  type SalLocationOption,
  type SalOutbound,
  type SalShipment,
  type SalTaxRateOption,
  type SalWarehouseOption,
} from '@/modules/erp/sal/api'

const props = withDefaults(
  defineProps<{
    /** 空表示新建，否则为编辑/查看的出库单 ID */
    orderId?: string
    /** 是否只读查看模式 */
    readonly?: boolean
  }>(),
  { orderId: '', readonly: false },
)

const emit = defineEmits<{
  (e: 'saved', doc: SalOutbound): void
  (e: 'loaded', detail: SalOutbound | null): void
  (e: 'loading', v: boolean): void
  (e: 'dirtyChange', dirty: boolean): void
}>()

const { t } = useI18n()
const router = useRouter()
const { canViewSalPrice, canViewInvCost, canViewMargin } = useFieldPerm()

const loading = ref(false)
const saving = ref(false)
const currentDetail = ref<SalOutbound | null>(null)
const linkedShipments = ref<SalShipment[]>([])
const activeTab = ref('items')

const warehouses = ref<SalWarehouseOption[]>([])
const taxRates = ref<SalTaxRateOption[]>([])
const locations = ref<SalLocationOption[]>([])
const locationsLoaded = ref(false)
const locationsLoading = ref(false)
const selectedCustomerMeta = ref<SalCustomerOption | null>(null)
const itemCacheMap = reactive<Record<string, { itemCode: string; itemName: string; trackMode?: string }>>({})
const warehouseMap = computed(() => new Map(warehouses.value.map((w) => [w.id, w])))
const locationMap = computed(() => new Map(locations.value.map((l) => [l.id, l])))

function cacheItemMeta(id?: string, itemCode?: string, itemName?: string, trackMode?: string) {
  if (!id) return
  const prev = itemCacheMap[id]
  itemCacheMap[id] = {
    itemCode: itemCode || prev?.itemCode || '',
    itemName: itemName || prev?.itemName || '',
    trackMode: trackMode ?? prev?.trackMode,
  }
}

function fetchCustomerPage(params: { keyword: string; page: number; pageSize: number }) {
  return pageSalCustomerOptions(params)
}

function fetchItemPage(params: { keyword: string; page: number; pageSize: number }) {
  return pageSalItemOptions(params)
}

const customerFallbackOption = computed<RemoteSelectFallback | null>(() => {
  if (!form.customerId) return null
  if (selectedCustomerMeta.value && selectedCustomerMeta.value.id === form.customerId) {
    return {
      value: form.customerId,
      label: `${selectedCustomerMeta.value.customerCode} ${selectedCustomerMeta.value.customerName}`.trim(),
    }
  }
  if (currentDetail.value?.customerId === form.customerId && currentDetail.value.customerName) {
    return { value: form.customerId, label: currentDetail.value.customerName }
  }
  return null
})

function onCustomerSelected(c: SalCustomerOption | null) {
  selectedCustomerMeta.value = c
}

function lineItemFallback(itemId?: string): RemoteSelectFallback | null {
  if (!itemId) return null
  const meta = itemCacheMap[itemId]
  const label = meta ? `${meta.itemCode} ${meta.itemName}`.trim() : ''
  return label ? { value: itemId, label } : null
}

async function ensureLocationsLoaded() {
  if (locationsLoaded.value || locationsLoading.value) return
  locationsLoading.value = true
  try {
    const res = await listSalOrgOptions(['locations']).catch(() => ({ locations: [] as SalLocationOption[] }))
    locations.value = res?.locations || []
    locationsLoaded.value = true
  } finally {
    locationsLoading.value = false
  }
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

function itemLabelOf(itemId?: string): string {
  if (!itemId) return '-'
  const it = itemCacheMap[itemId]
  return it ? `${it.itemCode} ${it.itemName}`.trim() || itemId : itemId
}

function isLocationEnabled(warehouseId?: string | null): boolean {
  if (!warehouseId) return false
  return !!warehouseMap.value.get(warehouseId)?.enableLocation
}

function getWarehouseLocations(warehouseId?: string | null): SalLocationOption[] {
  if (!warehouseId) return []
  return locations.value.filter((l) => l.warehouseId === warehouseId)
}

function itemTrackMode(itemId: string): string {
  return itemCacheMap[itemId]?.trackMode || ''
}

function toSerialList(raw: unknown): string[] {
  if (Array.isArray(raw)) return raw.map((x) => String(x).trim()).filter(Boolean)
  if (typeof raw === 'string') return raw.split(/[,，;；\n]/).map((s) => s.trim()).filter(Boolean)
  return []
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
  'sal_outbound_form_lines',
  [
    { key: 'item', get label() { return t('sal.common.itemCodeName') }, get group() { return t('sal.common.colGroup.core') }, locked: true },
    { key: 'qty', get label() { return t('sal.outbound.outboundQty') }, get group() { return t('sal.common.colGroup.core') }, locked: true },
    { key: 'returnedQty', get label() { return t('sal.outbound.returnedQty') }, get group() { return t('sal.common.colGroup.execution') }, defaultVisible: true },
    { key: 'batchNo', get label() { return t('sal.common.batchNo') }, get group() { return t('sal.common.colGroup.execution') }, defaultVisible: true },
    { key: 'serialNos', get label() { return t('sal.common.serialNos') }, get group() { return t('sal.common.colGroup.execution') }, defaultVisible: true },
    { key: 'price', get label() { return t('sal.common.price') }, get group() { return t('sal.common.colGroup.finance') }, defaultVisible: true },
    { key: 'priceWithTax', get label() { return t('sal.common.priceWithTax') }, get group() { return t('sal.common.colGroup.finance') }, defaultVisible: true },
    { key: 'taxRate', get label() { return t('sal.common.taxRatePct') }, get group() { return t('sal.common.colGroup.finance') }, defaultVisible: true },
    { key: 'amount', get label() { return t('sal.common.amount') }, get group() { return t('sal.common.colGroup.finance') }, defaultVisible: false },
    { key: 'amountWithTax', get label() { return t('sal.common.amountWithTax') }, get group() { return t('sal.common.colGroup.finance') }, defaultVisible: true },
    { key: 'costAmount', get label() { return t('sal.outbound.colCostAmount') }, get group() { return t('sal.common.colGroup.costMargin') }, defaultVisible: true },
    { key: 'remark', get label() { return t('sal.common.lineRemark') }, get group() { return t('sal.common.colGroup.other') }, defaultVisible: false },
  ],
  [
    { key: 'all', get label() { return t('sal.common.preset.all') }, keys: '*' },
    { key: 'compact', get label() { return t('sal.common.preset.compact') }, keys: ['item', 'qty', 'priceWithTax', 'amountWithTax'] },
    { key: 'finance', get label() { return t('sal.common.preset.finance') }, keys: ['item', 'qty', 'price', 'priceWithTax', 'taxRate', 'amount', 'amountWithTax'] },
    { key: 'cost', get label() { return t('sal.common.preset.costMargin') }, keys: ['item', 'qty', 'priceWithTax', 'amountWithTax', 'costAmount'] },
  ],
)

// ==================== 表单状态 ====================

interface FormLine {
  soId?: string | null
  soItemId?: string | null
  itemId: string
  unitId: string
  qty: string
  warehouseId: string
  locationId: string
  locationCode?: string
  locationName?: string
  batchNo: string
  serialNos: string[]
  serialPoolId?: string | null
  serialCount?: number
  serialPreview?: string[]
  price: string
  priceWithTax: string
  taxRate: string
  remark: string
}

const form = reactive({
  billDate: todayStr(),
  customerId: '',
  warehouseId: '',
  currencyCode: 'CNY',
  exchangeRate: '1',
  taxIncluded: true,
  remark: '',
  items: [] as FormLine[],
})

let initialSnapshot = ''

function snapshot(): string {
  return JSON.stringify(form)
}

const formLocEnabled = computed(() => isLocationEnabled(form.warehouseId))
const formLocations = computed(() => getWarehouseLocations(form.warehouseId))

function handleFormWhChange() {
  if (isLocationEnabled(form.warehouseId)) {
    void ensureLocationsLoaded()
  }
  const validIds = new Set(getWarehouseLocations(form.warehouseId).map((l) => l.id))
  for (const row of form.items) {
    row.warehouseId = form.warehouseId
    if (row.locationId && !validIds.has(row.locationId)) {
      row.locationId = ''
    }
  }
}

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
    remark: '',
  }
}

function resetForCreate() {
  Object.assign(form, {
    billDate: todayStr(),
    customerId: '',
    warehouseId: pickDefaultWarehouse(warehouses.value)?.id || '',
    currencyCode: 'CNY',
    exchangeRate: '1',
    taxIncluded: true,
    remark: '',
    items: [],
  })
  form.items = [emptyLine()]
  currentDetail.value = null
  linkedShipments.value = []
  activeTab.value = 'items'
  emit('loaded', null)
  initialSnapshot = snapshot()
  emit('dirtyChange', false)
}

async function loadOutbound(id: string) {
  loading.value = true
  emit('loading', true)
  try {
    const [detail, shipRes] = await Promise.all([
      getOutbound(id),
      hasPerm('sal:shipment:list')
        ? listShipments({ outboundId: id, page: 1, pageSize: 50 }).catch(() => ({ list: [] as SalShipment[] }))
        : Promise.resolve({ list: [] as SalShipment[] }),
    ])
    currentDetail.value = detail
    linkedShipments.value = shipRes.list || []
    emit('loaded', detail)
    for (const it of detail.items || []) {
      cacheItemMeta(it.itemId, it.itemCode, it.itemName)
    }
    Object.assign(form, {
      billDate: formatDate(detail.billDate),
      customerId: detail.customerId,
      warehouseId: detail.warehouseId,
      currencyCode: detail.currencyCode || 'CNY',
      exchangeRate: String(detail.exchangeRate || '1'),
      taxIncluded: detail.taxIncluded,
      remark: detail.remark || '',
      items: (detail.items || []).map((it) => ({
        soId: it.soId || null,
        soItemId: it.soItemId || null,
        itemId: it.itemId,
        unitId: it.unitId,
        qty: String(it.qty || '1'),
        warehouseId: it.warehouseId || detail.warehouseId,
        locationId: normalizeLocationId(it.locationId),
        locationCode: it.locationCode,
        locationName: it.locationName,
        batchNo: it.batchNo || '',
        serialNos: toSerialList(it.serialNos),
        serialPoolId: it.serialPoolId || null,
        serialCount: it.serialCount || 0,
        serialPreview: it.serialPreview || [],
        price: String(it.price ?? '0'),
        priceWithTax: String(it.priceWithTax ?? '0'),
        taxRate: String(it.taxRate ?? '13'),
        remark: it.remark || '',
      })),
    })
    if (!form.items.length) form.items.push(emptyLine())
    initialSnapshot = snapshot()
    emit('dirtyChange', false)
  } finally {
    loading.value = false
    emit('loading', false)
  }
}

async function loadRefs() {
  if (props.readonly || refsLoaded) return
  const orgRes = await listSalOrgOptions(['warehouses', 'taxRates']).catch(() => ({
    warehouses: [] as SalWarehouseOption[],
    taxRates: [] as SalTaxRateOption[],
  }))
  warehouses.value = orgRes?.warehouses || []
  taxRates.value = orgRes?.taxRates || []
  refsLoaded = true
  if (!props.orderId && !form.warehouseId) {
    const defWh = pickDefaultWarehouse(warehouses.value)?.id || ''
    if (defWh) {
      form.warehouseId = defWh
      for (const row of form.items) {
        if (!row.warehouseId) row.warehouseId = defWh
      }
      initialSnapshot = snapshot()
    }
  }
  if (form.warehouseId && isLocationEnabled(form.warehouseId)) {
    void ensureLocationsLoaded()
  }
}

function onItemSelected(line: FormLine, it: SalItemOption | null) {
  if (!it) return
  cacheItemMeta(it.id, it.itemCode, it.itemName, it.trackMode)
  line.unitId = it.baseUnitId
  if (!Number(line.priceWithTax) && it.refSalPrice) line.priceWithTax = String(it.refSalPrice)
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

const extraTabs = computed<DocBodyTabDef[]>(() => [
  { name: 'cost', label: t('sal.outbound.tabCost'), visible: Boolean(currentDetail.value && canViewMargin.value) },
  {
    name: 'shipments',
    label: t('sal.outbound.tabShipments'),
    count: linkedShipments.value.length || undefined,
    visible: Boolean(currentDetail.value),
  },
])

const customerViewLabel = computed(() => {
  if (currentDetail.value?.customerName) return currentDetail.value.customerName
  if (selectedCustomerMeta.value && selectedCustomerMeta.value.id === form.customerId) {
    return `${selectedCustomerMeta.value.customerCode} ${selectedCustomerMeta.value.customerName}`.trim()
  }
  return ''
})

const warehouseViewLabel = computed(() => {
  if (currentDetail.value?.warehouseName) return currentDetail.value.warehouseName
  return warehouses.value.find((w) => w.id === form.warehouseId)?.whName || ''
})

const sourceChannelLabel = computed(() => {
  if (!currentDetail.value) return t('sal.common.sourceChannelMap.manual')
  return metaOf(SOURCE_CHANNEL_OPTIONS, currentDetail.value.sourceChannel || 'manual').label
})

const totalQty = computed(() => form.items.reduce((a, l) => a + (Number(l.qty) || 0), 0))

const totalBarItems = computed<DocTotalItem[]>(() => {
  const arr: DocTotalItem[] = []
  if (canViewSalPrice.value && localPricing.value) {
    arr.push(
      { label: t('sal.common.amount'), value: `¥${formatMoney(localPricing.value.amount)}` },
      { label: t('sal.common.taxAmount'), value: `¥${formatMoney(localPricing.value.taxAmount)}`, muted: true },
      { label: t('sal.common.grandTotal'), value: `¥${formatMoney(localPricing.value.amountWithTax)}`, highlight: true },
    )
  }
  return arr
})

async function save(): Promise<SalOutbound | null> {
  if (!form.customerId || !form.warehouseId) {
    ElMessage.warning(t('sal.outbound.customerWhRequiredWarning'))
    return null
  }
  const validLines = form.items.filter((l) => l.itemId && Number(l.qty) > 0)
  if (!validLines.length) {
    ElMessage.warning(t('sal.outbound.itemsRequiredWarning'))
    return null
  }
  for (let i = 0; i < validLines.length; i += 1) {
    const line = validLines[i]
    const mode = itemTrackMode(line.itemId)
    const qty = Number(line.qty)
    if (mode === 'batch' && !String(line.batchNo || '').trim()) {
      ElMessage.warning(t('sal.common.batchRequiredMsg', { line: i + 1 }))
      return null
    }
    const serialCnt = line.serialPoolId ? (line.serialCount || 0) : line.serialNos.length
    if (mode === 'serial') {
      if (!serialCnt) {
        ElMessage.warning(t('sal.common.serialRequiredMsg', { line: i + 1 }))
        return null
      }
      if (serialCnt !== qty) {
        ElMessage.warning(t('sal.common.serialQtyMismatchMsg', { line: i + 1, count: serialCnt, qty }))
        return null
      }
    } else if (serialCnt && serialCnt !== qty) {
      ElMessage.warning(t('sal.common.serialQtyMismatchMsg', { line: i + 1, count: serialCnt, qty }))
      return null
    }
  }
  saving.value = true
  try {
    const payload = {
      billDate: `${form.billDate}T00:00:00Z`,
      customerId: form.customerId,
      warehouseId: form.warehouseId,
      orderId: currentDetail.value?.orderId || null,
      currencyCode: form.currencyCode,
      exchangeRate: form.exchangeRate || '1',
      taxIncluded: form.taxIncluded,
      remark: form.remark,
      items: validLines.map((l) => ({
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
        remark: l.remark,
      })),
    }
    let res: SalOutbound
    if (!props.orderId) {
      res = await createOutbound(payload)
      ElMessage.success(t('sal.outbound.createdMsg'))
    } else {
      res = await updateOutbound(props.orderId, payload)
      ElMessage.success(t('sal.outbound.updatedMsg'))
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
    await loadOutbound(props.orderId)
  } else {
    resetForCreate()
  }
}

let refsLoaded = false
let mountedDone = false

onMounted(async () => {
  const tasks: Promise<unknown>[] = []
  if (!props.readonly) {
    tasks.push(loadRefs())
  }
  if (props.orderId) {
    tasks.push(loadOutbound(props.orderId))
  } else {
    resetForCreate()
  }
  await Promise.all(tasks)
  mountedDone = true
})

watch(
  () => [props.orderId, props.readonly] as const,
  async ([id, ro], [oldId, oldRo]) => {
    if (!mountedDone) return
    if (!ro && oldRo && !refsLoaded) {
      await loadRefs()
    }
    if (id !== oldId) {
      if (id) {
        await loadOutbound(id)
      } else {
        resetForCreate()
      }
    }
  },
)

function viewShipment(row: SalShipment) {
  router.push({ path: '/logistics/sal-shipment/edit', query: { id: row.id, mode: 'view' } })
}

function otherLinePoolIds(rowIdx: number): string[] {
  const out: string[] = []
  for (let i = 0; i < form.items.length; i++) {
    if (i === rowIdx) continue
    const pid = form.items[i]?.serialPoolId
    if (pid) out.push(pid)
  }
  return out
}

function otherLineSerialNos(rowIdx: number): string[] {
  const out: string[] = []
  for (let i = 0; i < form.items.length; i++) {
    if (i === rowIdx) continue
    const sns = form.items[i]?.serialNos
    if (sns?.length) out.push(...sns)
  }
  return out
}

defineExpose({ handleSave, isDirty, reload, saving })
</script>

<template>
  <div v-loading="loading" class="space-y-3">
    <DocHeaderCard :audit-doc="currentDetail">
      <DocKvField
        :label="t('sal.common.customer')"
        required
        :readonly="readonly"
        :locked="!readonly && (Boolean(currentDetail?.orderId) || form.items.some((l) => Boolean(l.soId || l.soItemId)))"
        :value="customerViewLabel"
      >
        <RemoteSelect
          v-model="form.customerId"
          :fetcher="fetchCustomerPage"
          :page-size="10"
          :fallback-option="customerFallbackOption"
          :label-formatter="(c: SalCustomerOption) => `${c.customerCode} ${c.customerName}`"
          :disabled="Boolean(currentDetail?.orderId) || form.items.some((l) => Boolean(l.soId || l.soItemId))"
          :placeholder="t('sal.common.selectCustomer')"
          style="width: 100%"
          @select="onCustomerSelected"
        />
      </DocKvField>
      <DocKvField :label="t('sal.outbound.colWarehouse')" required :readonly="readonly" :value="warehouseViewLabel">
        <el-select v-model="form.warehouseId" filterable :placeholder="t('sal.common.selectWarehouse')" style="width: 100%" @change="handleFormWhChange">
          <el-option v-for="w in warehouses" :key="w.id" :label="w.whName" :value="w.id" />
        </el-select>
      </DocKvField>
      <DocKvField :label="t('sal.outbound.colBillDate')" :readonly="readonly" mono :value="form.billDate">
        <el-date-picker v-model="form.billDate" type="date" value-format="YYYY-MM-DD" style="width: 100%" />
      </DocKvField>
      <DocKvField :label="t('sal.common.currencyAndRate')" :readonly="readonly" mono :value="t('sal.common.currencyRateDisplay', { code: form.currencyCode, rate: form.exchangeRate })">
        <div class="flex w-full items-center gap-1.5">
          <el-input v-model="form.currencyCode" class="min-w-0 flex-1" :placeholder="t('sal.common.currency')" />
          <el-input v-model="form.exchangeRate" class="!w-20 shrink-0" :placeholder="t('sal.common.exchangeRate')" />
        </div>
      </DocKvField>
      <DocKvField :label="t('sal.common.sourceChannel')" readonly locked :value="sourceChannelLabel" />
      <DocKvField :label="t('sal.common.headerRemark')" :span="3" :readonly="readonly" :value="form.remark">
        <el-input v-model="form.remark" :placeholder="t('sal.common.remarkPlaceholder')" />
      </DocKvField>
    </DocHeaderCard>

    <DocBodyCard
      v-model="activeTab"
      bill-type="sal_outbound"
      :bill-id="currentDetail?.id"
      :bill-no="currentDetail?.billNo"
      :readonly="readonly"
      :items-label="t('sal.outbound.itemsLabel')"
      :items-count="form.items.length"
      :extra-tabs="extraTabs"
    >
      <template #toolbar>
        <div class="flex flex-wrap items-center gap-2.5">
          <TaxModeSwitch
            v-model="form.taxIncluded"
            :disabled="readonly"
            @change="(_, prev) => syncPricesOnTaxModeChange(form.items, prev, undefined, form.exchangeRate)"
          />
          <span v-if="!readonly" class="text-xs text-slate-400">{{ t('sal.outbound.toolbarHint') }}</span>
        </div>
        <div class="ml-auto flex items-center gap-2">
          <el-button
            v-if="!readonly && !currentDetail?.orderId && !form.items.some((l) => Boolean(l.soId || l.soItemId))"
            size="small"
            class="!border-dashed"
            @click="form.items.push(emptyLine())"
          >
            {{ t('sal.common.addLine') }}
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

      <el-table :data="form.items" class="erp-bill-table" :max-height="520" size="small" style="width: 100%">
        <el-table-column type="index" label="#" width="46" fixed="left" align="center" />
        <el-table-column :label="t('sal.common.item')" min-width="210" fixed="left">
          <template #default="{ row }">
            <span v-if="readonly" class="text-sm font-medium text-gray-900">{{ itemLabelOf(row.itemId) }}</span>
            <RemoteSelect
              v-else
              v-model="row.itemId"
              :fetcher="fetchItemPage"
              :page-size="10"
              :fallback-option="lineItemFallback(row.itemId)"
              :label-formatter="(it: SalItemOption) => `${it.itemCode} ${it.itemName}`"
              :disabled="Boolean(row.soItemId)"
              :title="row.soItemId ? t('sal.outbound.linkedOrderItemTitle') : undefined"
              :placeholder="t('sal.common.selectItem')"
              size="small"
              style="width: 100%"
              @select="(it: SalItemOption | null) => onItemSelected(row, it)"
            />
          </template>
        </el-table-column>
        <el-table-column v-if="formLocEnabled || readonly" :label="t('sal.common.location')" width="165">
          <template #default="{ row }">
            <span v-if="readonly">{{ formatLocation(row.locationId, row.locationCode, row.locationName) }}</span>
            <el-select
              v-else
              v-model="row.locationId"
              filterable
              clearable
              :loading="locationsLoading"
              :placeholder="t('sal.common.autoOrSelectLocation')"
              size="small"
              style="width: 100%"
              @visible-change="(v: boolean) => v && ensureLocationsLoaded()"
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
        <el-table-column :label="t('sal.outbound.outboundQty')" width="100" align="right">
          <template #default="{ row }">
            <span v-if="readonly" class="tabular-nums font-semibold">{{ formatQty(row.qty) }}</span>
            <el-input v-else v-model="row.qty" size="small" />
          </template>
        </el-table-column>
        <el-table-column v-if="readonly && currentDetail && isColVisible('returnedQty')" :label="t('sal.outbound.returnedQty')" width="90" align="right">
          <template #default="{ $index }">
            <span class="tabular-nums">{{ formatQty(currentDetail?.items?.[$index]?.returnedQty) }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="isColVisible('batchNo')" :label="t('sal.common.batchNo')" width="180">
          <template #default="{ row }">
            <BatchSerialInput
              field="batch"
              v-model="row.batchNo"
              :item-id="row.itemId"
              :warehouse-id="row.warehouseId || form.warehouseId"
              :track-mode="itemTrackMode(row.itemId)"
              :qty="row.qty"
              direction="out"
              :disabled="readonly"
            />
          </template>
        </el-table-column>
        <el-table-column v-if="isColVisible('serialNos')" :label="t('sal.common.serialNos')" min-width="240">
          <template #default="{ row, $index }">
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
              direction="out"
              :exclude-pool-ids="otherLinePoolIds($index)"
              :exclude-serial-nos="otherLineSerialNos($index)"
              :disabled="readonly"
            />
          </template>
        </el-table-column>
        <el-table-column v-if="canViewSalPrice && isColVisible('price')" :label="t('sal.common.price')" width="115" align="right">
          <template #default="{ row, $index }">
            <el-input v-if="!readonly && !form.taxIncluded" v-model="row.price" size="small" />
            <span v-else class="tabular-nums">{{ formatPrice(localPricing?.lines[$index]?.price ?? row.price) }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="canViewSalPrice && isColVisible('priceWithTax')" :label="t('sal.common.priceWithTax')" width="115" align="right">
          <template #default="{ row, $index }">
            <el-input v-if="!readonly && form.taxIncluded" v-model="row.priceWithTax" size="small" />
            <span v-else class="tabular-nums">{{ formatPrice(localPricing?.lines[$index]?.priceWithTax ?? row.priceWithTax) }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="isColVisible('taxRate')" :label="t('sal.common.taxRateShort')" width="92" align="right">
          <template #default="{ row }">
            <span v-if="readonly" class="tabular-nums">{{ row.taxRate }}%</span>
            <TaxRateSelect v-else v-model="row.taxRate" :options="taxRates" />
          </template>
        </el-table-column>
        <el-table-column v-if="canViewSalPrice && isColVisible('amount')" :label="t('sal.common.amount')" width="110" align="right">
          <template #default="{ $index }"><span class="tabular-nums">{{ formatMoney(localPricing?.lines[$index]?.amount) }}</span></template>
        </el-table-column>
        <el-table-column v-if="canViewSalPrice" :label="t('sal.common.taxAmount')" width="95" align="right">
          <template #default="{ $index }"><span class="tabular-nums text-gray-500">{{ formatMoney(localPricing?.lines[$index]?.taxAmount) }}</span></template>
        </el-table-column>
        <el-table-column v-if="canViewSalPrice && isColVisible('amountWithTax')" :label="t('sal.common.amountWithTax')" width="115" align="right">
          <template #default="{ $index }"><span class="font-medium tabular-nums">{{ formatMoney(localPricing?.lines[$index]?.amountWithTax) }}</span></template>
        </el-table-column>
        <el-table-column v-if="canViewInvCost && isColVisible('costAmount')" :label="t('sal.outbound.colCostAmount')" width="125" align="right">
          <template #default="{ $index }">
            <span v-if="readonly || currentDetail?.docStatus === 'approved'" class="tabular-nums text-amber-700">
              {{ formatMoney(currentDetail?.items?.[$index]?.costAmount ?? 0) }}
            </span>
            <span v-else class="text-xs text-gray-400">{{ t('sal.outbound.costPendingAudit') }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="isColVisible('remark')" :label="t('sal.common.lineRemark')" min-width="130">
          <template #default="{ row }">
            <span v-if="readonly">{{ row.remark || '—' }}</span>
            <el-input v-else v-model="row.remark" size="small" :placeholder="t('sal.common.remark')" />
          </template>
        </el-table-column>
        <el-table-column v-if="!readonly" :label="t('sal.common.action')" width="55" align="center" fixed="right">
          <template #default="{ $index }">
            <el-button link type="danger" :disabled="form.items.length <= 1" @click="form.items.splice($index, 1)">{{ t('sal.common.delShort') }}</el-button>
          </template>
        </el-table-column>
      </el-table>

      <template #footer-left>
        <span>{{ t('sal.common.footerLinesPrefix') }} <strong class="font-semibold text-slate-900">{{ form.items.length }}</strong> {{ t('sal.common.footerLinesSuffix') }} {{ t('sal.outbound.footerTotalQty') }} <strong class="erp-num font-semibold text-slate-900">{{ formatQty(totalQty) }}</strong></span>
      </template>

      <template #footer-right>
        <span
          v-for="(item, idx) in totalBarItems"
          :key="idx"
          class="erp-summary-item"
          :class="{ 'is-total': item.highlight }"
        >
          {{ item.label }}<strong>{{ item.value }}</strong>
        </span>
      </template>

      <template #tab-cost>
        <div v-if="currentDetail" class="erp-kpi-grid">
          <div class="erp-kpi-card">
            <div class="erp-kpi-card__label">{{ t('sal.outbound.kpiOutRevenue') }}</div>
            <div class="erp-kpi-card__value tabular-nums">¥{{ formatMoney(currentDetail.totalAmountWithTax) }}</div>
          </div>
          <div class="erp-kpi-card">
            <div class="erp-kpi-card__label">{{ t('sal.outbound.colCostAmount') }}</div>
            <div class="erp-kpi-card__value tabular-nums text-amber-700">¥{{ formatMoney(currentDetail.totalCostAmount) }}</div>
          </div>
          <div class="erp-kpi-card">
            <div class="erp-kpi-card__label">{{ t('sal.outbound.colActualProfit') }}</div>
            <div class="erp-kpi-card__value tabular-nums text-emerald-700">¥{{ formatMoney(currentDetail.actualProfit) }}</div>
          </div>
          <div class="erp-kpi-card">
            <div class="erp-kpi-card__label">{{ t('sal.outbound.kpiActualMarginOnTime') }}</div>
            <div class="erp-kpi-card__value tabular-nums">
              {{ Number(currentDetail.actualMarginRate || 0).toFixed(2) }}%
              <el-tag
                v-if="currentDetail.onTimeDelivery !== null && currentDetail.onTimeDelivery !== undefined"
                size="small"
                :type="currentDetail.onTimeDelivery ? 'success' : 'danger'"
                class="ml-1"
              >
                {{ currentDetail.onTimeDelivery ? t('sal.outbound.onTime') : t('sal.outbound.overdue') }}
              </el-tag>
            </div>
          </div>
        </div>
      </template>

      <template #tab-shipments>
        <template v-if="currentDetail">
          <div class="mb-2 flex items-center justify-between">
            <span class="text-xs text-gray-500">{{ t('sal.outbound.shipmentsHint', { count: linkedShipments.length }) }}</span>
          </div>
          <el-empty v-if="!linkedShipments.length" :description="t('sal.outbound.noShipmentsEmpty')" :image-size="60" />
          <div v-else class="overflow-hidden rounded-[10px] border border-slate-200">
            <el-table :data="linkedShipments" class="erp-bill-table" size="small">
              <el-table-column prop="shipmentNo" :label="t('sal.shipment.colShipmentNo')" width="160">
                <template #default="{ row }">
                  <el-link type="primary" class="font-mono text-xs" @click="viewShipment(row)">{{ row.shipmentNo }}</el-link>
                </template>
              </el-table-column>
              <el-table-column prop="carrier" :label="t('sal.shipment.colCarrier')" width="120" />
              <el-table-column prop="trackingNo" :label="t('sal.shipment.colTrackingNo')" width="160" />
              <el-table-column :label="t('sal.shipment.colShipStatus')" width="100" align="center">
                <template #default="{ row }">
                  <el-tag :type="metaOf(SHIP_STATUS_OPTIONS, row.shipStatus).type" size="small">
                    {{ metaOf(SHIP_STATUS_OPTIONS, row.shipStatus).label }}
                  </el-tag>
                </template>
              </el-table-column>
              <el-table-column prop="receiverName" :label="t('sal.outbound.receiverName')" width="100" />
              <el-table-column prop="receiptNote" :label="t('sal.shipment.receiptNote')" min-width="140" show-overflow-tooltip />
            </el-table>
          </div>
        </template>
      </template>
    </DocBodyCard>
  </div>
</template>
