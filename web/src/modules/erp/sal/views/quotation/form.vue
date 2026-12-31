<script setup lang="ts">
/**
 * 销售报价表单主体（新建 / 编辑共用，专属页面 edit/index.vue 使用）。
 * 通过 defineExpose 暴露 save/isDirty；保存成功后 emit('saved', detail) 由页面跳转回列表。
 */
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { ElMessage, ElMessageBox } from 'element-plus'
import { useAuthStore } from '@/kernel/stores/auth'
import {
  calcDocPricing,
  DocHeaderCard,
  DocKvField,
  DocBodyCard,
  DocColumnSelector,
  RemoteSelect,
  syncPricesOnTaxModeChange,
  TaxModeSwitch,
  TaxRateSelect,
  useColumnConfig,
  useFieldPerm,
  type DocTotalItem,
  type RemoteSelectFallback,
} from '@/erp-kit'
import {
  addDaysStr,
  createQuotation,
  formatDate,
  formatMoney,
  formatPrice,
  formatQty,
  getQuotation,
  listSalOrgOptions,
  lookupSalesPrice,
  metaOf,
  pageSalCustomerOptions,
  pageSalItemOptions,
  PRICE_SOURCE_OPTIONS,
  SOURCE_CHANNEL_OPTIONS,
  submitQuotation,
  todayStr,
  updateQuotation,
  type SalCurrencyOption,
  type SalCustomerOption,
  type SalItemOption,
  type SalOrgDept,
  type SalOrgUser,
  type SalQuotation,
  type SalTaxRateOption,
} from '@/modules/erp/sal/api'

const props = withDefaults(
  defineProps<{
    /** 空表示新建，否则为编辑/查看的报价单 ID */
    orderId?: string
    /** 是否只读查看模式 */
    readonly?: boolean
  }>(),
  { orderId: '', readonly: false },
)

const emit = defineEmits<{
  (e: 'saved', detail: SalQuotation): void
  (e: 'loaded', detail: SalQuotation | null): void
  (e: 'loading', v: boolean): void
  (e: 'dirtyChange', dirty: boolean): void
}>()

const { t } = useI18n()
const authStore = useAuthStore()
const { canViewSalPrice } = useFieldPerm()

const loading = ref(false)
const saving = ref(false)

const currencies = ref<SalCurrencyOption[]>([])
const taxRates = ref<SalTaxRateOption[]>([])
const orgUsers = ref<SalOrgUser[]>([])
const orgDepts = ref<SalOrgDept[]>([])
const selectedCustomerMeta = ref<SalCustomerOption | null>(null)
const itemCacheMap = reactive<Record<string, { itemCode: string; itemName: string }>>({})
const coreRefsLoaded = ref(false)
const deptsLoaded = ref(false)
const deptsLoading = ref(false)
const usersLoaded = ref(false)
const usersLoading = ref(false)

function cacheItemMeta(id?: string, itemCode?: string, itemName?: string) {
  if (!id) return
  const prev = itemCacheMap[id]
  itemCacheMap[id] = {
    itemCode: itemCode || prev?.itemCode || '',
    itemName: itemName || prev?.itemName || '',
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
    return {
      value: form.customerId,
      label: `${currentDetail.value.customerCode || ''} ${currentDetail.value.customerName}`.trim(),
    }
  }
  return null
})

function lineItemFallback(itemId?: string): RemoteSelectFallback | null {
  if (!itemId) return null
  const meta = itemCacheMap[itemId]
  const label = meta ? `${meta.itemCode} ${meta.itemName}`.trim() : ''
  return label ? { value: itemId, label } : null
}

const deptFallbackOption = computed(() => {
  if (!form.deptId || orgDepts.value.some((d) => d.id === form.deptId)) return null
  const name = currentDetail.value?.deptName
  return name ? { id: form.deptId, name } : null
})

const ownerFallbackOption = computed(() => {
  if (!form.ownerId || orgUsers.value.some((u) => u.id === form.ownerId)) return null
  if (currentDetail.value?.ownerId === form.ownerId && currentDetail.value.ownerName) {
    return { id: form.ownerId, label: currentDetail.value.ownerName }
  }
  if (authStore.user?.id === form.ownerId) {
    return { id: form.ownerId, label: authStore.user.nickname || authStore.user.username || '' }
  }
  return null
})

const activeTab = ref('items')
const currentDetail = ref<SalQuotation | null>(null)

const defaultTaxRate = computed(() => {
  const found = taxRates.value.find((t) => t.isDefault)
  return found ? String(found.rate) : '13'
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
  'sal_quotation_form_lines',
  [
    { key: 'item', get label() { return t('sal.common.itemCodeName') }, get group() { return t('sal.common.colGroup.core') }, locked: true },
    { key: 'qty', get label() { return t('sal.quote.quoteQty') }, get group() { return t('sal.common.colGroup.core') }, locked: true },
    { key: 'price', get label() { return t('sal.common.price') }, get group() { return t('sal.common.colGroup.finance') }, defaultVisible: true },
    { key: 'priceWithTax', get label() { return t('sal.common.priceWithTax') }, get group() { return t('sal.common.colGroup.finance') }, defaultVisible: true },
    { key: 'taxRate', get label() { return t('sal.common.taxRatePct') }, get group() { return t('sal.common.colGroup.finance') }, defaultVisible: true },
    { key: 'discountRate', get label() { return t('sal.common.discountRatePct') }, get group() { return t('sal.common.colGroup.finance') }, defaultVisible: false },
    { key: 'amount', get label() { return t('sal.common.amount') }, get group() { return t('sal.common.colGroup.finance') }, defaultVisible: true },
    { key: 'taxAmount', get label() { return t('sal.common.taxAmount') }, get group() { return t('sal.common.colGroup.finance') }, defaultVisible: false },
    { key: 'amountWithTax', get label() { return t('sal.common.amountWithTax') }, get group() { return t('sal.common.colGroup.finance') }, defaultVisible: true },
    { key: 'deliveryDate', get label() { return t('sal.quote.deliveryDate') }, get group() { return t('sal.common.colGroup.delivery') }, defaultVisible: true },
    { key: 'remark', get label() { return t('sal.common.lineRemark') }, get group() { return t('sal.common.colGroup.other') }, defaultVisible: false },
  ],
  [
    { key: 'all', get label() { return t('sal.common.preset.all') }, keys: '*' },
    { key: 'compact', get label() { return t('sal.common.preset.compact') }, keys: ['item', 'qty', 'priceWithTax', 'amountWithTax'] },
    { key: 'finance', get label() { return t('sal.common.preset.finance') }, keys: ['item', 'qty', 'price', 'priceWithTax', 'taxRate', 'discountRate', 'amount', 'taxAmount', 'amountWithTax'] },
  ],
)

// ==================== 表单状态 ====================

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
    deliveryDate: form.validTo || addDaysStr(30),
    remark: '',
  }
}

function resetForCreate() {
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
  currentDetail.value = null
  activeTab.value = 'items'
  emit('loaded', null)
  initialSnapshot = snapshot()
  emit('dirtyChange', false)
}

async function loadDetail(id: string) {
  loading.value = true
  emit('loading', true)
  try {
    const detail = await getQuotation(id)
    currentDetail.value = detail
    emit('loaded', detail)
    for (const it of detail.items || []) {
      cacheItemMeta(it.itemId, it.itemCode, it.itemName)
    }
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
    initialSnapshot = snapshot()
    emit('dirtyChange', false)
  } finally {
    loading.value = false
    emit('loading', false)
  }
}

async function loadRefs() {
  if (props.readonly || coreRefsLoaded.value) return
  const orgRes = await listSalOrgOptions(['currencies', 'taxRates']).catch(() => ({
    currencies: [] as SalCurrencyOption[],
    taxRates: [] as SalTaxRateOption[],
  }))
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

let mountedDone = false

onMounted(async () => {
  const tasks: Promise<unknown>[] = []
  if (!props.readonly) {
    tasks.push(loadRefs())
  }
  if (props.orderId) {
    tasks.push(loadDetail(props.orderId))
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
    if (!ro && oldRo && !coreRefsLoaded.value) {
      await loadRefs()
    }
    if (id !== oldId) {
      if (id) {
        await loadDetail(id)
      } else {
        resetForCreate()
      }
    }
  },
)

// ==================== 价格带出与明细操作 ====================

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

function onItemSelected(line: FormLine, it: SalItemOption | null) {
  if (it) {
    cacheItemMeta(it.id, it.itemCode, it.itemName)
    line.unitId = it.baseUnitId || ''
  }
  void fillLinePrice(line, true)
}

function onCustomerSelected(c: SalCustomerOption | null) {
  selectedCustomerMeta.value = c
  for (const l of form.items) if (l.itemId) void fillLinePrice(l, true)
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

function buildPayload() {
  const validLines = form.items.filter((l) => l.itemId && Number(l.qty) > 0)
  return {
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
}

async function save(): Promise<SalQuotation | null> {
  if (!form.customerId) {
    ElMessage.warning(t('sal.common.selectCustomerWarning'))
    return null
  }
  const validLines = form.items.filter((l) => l.itemId && Number(l.qty) > 0)
  if (!validLines.length) {
    ElMessage.warning(t('sal.quote.itemsRequiredWarning'))
    return null
  }
  saving.value = true
  try {
    const payload = buildPayload()
    let res: SalQuotation
    if (!props.orderId) {
      res = await createQuotation(payload)
      ElMessage.success(t('sal.quote.createdMsg'))
    } else {
      res = await updateQuotation(props.orderId, payload)
      ElMessage.success(t('sal.quote.updatedMsg'))
    }
    initialSnapshot = snapshot()
    emit('dirtyChange', false)
    return res
  } finally {
    saving.value = false
  }
}

async function handleSave(): Promise<boolean> {
  if (saving.value) return false
  const res = await save()
  if (!res) return false
  emit('saved', res)
  return true
}

async function handleSubmit(): Promise<boolean> {
  if (saving.value) return false
  const tip = currentDetail.value
    ? t('sal.quote.submitConfirm', { billNo: currentDetail.value.billNo })
    : t('sal.quote.submitCreateConfirm')
  await ElMessageBox.confirm(tip, t('sal.common.confirmSubmitTitle'))
  const res = await save()
  if (!res) return false
  const submitRes = await submitQuotation(res.id)
  ElMessage.success(submitRes.docStatus === 'pending' ? t('sal.common.submittedWaitMsg') : t('sal.common.approvedDirectMsg'))
  emit('saved', submitRes)
  return true
}

function itemLabelOf(itemId?: string): string {
  if (!itemId) return '-'
  const it = itemCacheMap[itemId]
  return it ? `${it.itemCode} ${it.itemName}`.trim() || itemId : itemId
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
    await loadDetail(props.orderId)
  } else {
    resetForCreate()
  }
}

const customerViewLabel = computed(() => {
  if (currentDetail.value?.customerName) return currentDetail.value.customerName
  if (selectedCustomerMeta.value && selectedCustomerMeta.value.id === form.customerId) {
    return `${selectedCustomerMeta.value.customerCode} ${selectedCustomerMeta.value.customerName}`.trim()
  }
  return ''
})

const deptViewLabel = computed(
  () => orgDepts.value.find((d) => d.id === form.deptId)?.name || currentDetail.value?.deptName || '',
)

const ownerViewLabel = computed(() => {
  const u = orgUsers.value.find((x) => x.id === form.ownerId)
  if (u) return u.nickname || u.username
  return currentDetail.value?.ownerName || ''
})

const sourceChannelLabel = computed(() => {
  if (!currentDetail.value) return t('sal.common.sourceChannelMap.manual')
  return metaOf(SOURCE_CHANNEL_OPTIONS, currentDetail.value.sourceChannel || 'manual').label
})

const totalQty = computed(() => form.items.reduce((a, l) => a + (Number(l.qty) || 0), 0))

defineExpose({ handleSave, handleSubmit, isDirty, reload, saving })
</script>

<template>
  <div v-loading="loading" class="space-y-3">
    <DocHeaderCard :closed="currentDetail?.closed" :close-reason="currentDetail?.closeReason" :audit-doc="currentDetail">
      <div
        v-if="currentDetail && (currentDetail.belowFloorPrice || currentDetail.lowMargin)"
        class="span-4 flex flex-wrap items-center gap-2 rounded-md border border-amber-200 bg-amber-50/70 px-3 py-2 text-xs text-amber-800"
      >
        <el-tag v-if="currentDetail.belowFloorPrice" type="danger" size="small">{{ t('sal.quote.riskBelowFloor') }}</el-tag>
        <el-tag v-if="currentDetail.lowMargin" type="warning" size="small">{{ t('sal.quote.riskLowMarginWarning') }}</el-tag>
      </div>

      <DocKvField :label="t('sal.common.customer')" required :readonly="readonly" :value="customerViewLabel">
        <RemoteSelect
          v-model="form.customerId"
          :fetcher="fetchCustomerPage"
          :page-size="10"
          :fallback-option="customerFallbackOption"
          :label-formatter="(c: SalCustomerOption) => `${c.customerCode} ${c.customerName}`"
          :placeholder="t('sal.common.selectCustomer')"
          style="width: 100%"
          @select="onCustomerSelected"
        />
      </DocKvField>
      <DocKvField :label="t('sal.quote.colBillDate')" :readonly="readonly" mono :value="form.billDate">
        <el-date-picker v-model="form.billDate" type="date" value-format="YYYY-MM-DD" style="width: 100%" />
      </DocKvField>
      <DocKvField :label="t('sal.quote.validFrom')" :readonly="readonly" mono :value="form.validFrom">
        <el-date-picker v-model="form.validFrom" type="date" value-format="YYYY-MM-DD" style="width: 100%" />
      </DocKvField>
      <DocKvField :label="t('sal.quote.validTo')" :readonly="readonly" mono :value="form.validTo">
        <el-date-picker v-model="form.validTo" type="date" value-format="YYYY-MM-DD" style="width: 100%" />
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
          <el-option v-for="u in orgUsers" :key="u.id" :label="u.nickname || u.username" :value="u.id" />
        </el-select>
      </DocKvField>
      <DocKvField :label="t('sal.common.currencyAndRate')" :readonly="readonly" mono :value="t('sal.common.currencyRateDisplay', { code: form.currencyCode, rate: form.exchangeRate })">
        <div class="flex w-full items-center gap-1.5">
          <el-select v-model="form.currencyCode" class="min-w-0 flex-1">
            <el-option v-for="c in currencies" :key="c.currencyCode" :label="`${c.currencyCode} ${c.currencyName}`" :value="c.currencyCode" />
            <el-option v-if="!currencies.length" :label="t('sal.common.currencyCny')" value="CNY" />
          </el-select>
          <el-input v-model="form.exchangeRate" class="!w-20 shrink-0" :placeholder="t('sal.common.exchangeRate')" />
        </div>
      </DocKvField>
      <DocKvField :label="t('sal.common.sourceChannel')" readonly locked :value="sourceChannelLabel" />
      <DocKvField :label="t('sal.common.headerRemark')" :span="4" :readonly="readonly" :value="form.remark">
        <el-input v-model="form.remark" :placeholder="t('sal.common.remarkPlaceholder')" />
      </DocKvField>
    </DocHeaderCard>

    <DocBodyCard
      v-model="activeTab"
      bill-type="sal_quotation"
      :bill-id="currentDetail?.id"
      :bill-no="currentDetail?.billNo"
      :readonly="readonly"
      :items-label="t('sal.quote.itemsLabel')"
      :items-count="form.items.length"
    >
      <template #toolbar>
        <div class="flex flex-wrap items-center gap-2.5">
          <TaxModeSwitch
            v-model="form.taxIncluded"
            :disabled="readonly"
            @change="(_, prev) => syncPricesOnTaxModeChange(form.items, prev, undefined, form.exchangeRate)"
          />
          <span v-if="canViewSalPrice" class="text-xs text-slate-400">{{ t('sal.common.currencyPrefix', { code: form.currencyCode }) }}</span>
        </div>
        <div class="ml-auto flex items-center gap-2">
          <el-button v-if="!readonly" size="small" class="!border-dashed" @click="form.items.push(emptyLine())">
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
              :placeholder="t('sal.common.selectItem')"
              size="small"
              style="width: 100%"
              @select="(it: SalItemOption | null) => onItemSelected(row, it)"
            />
          </template>
        </el-table-column>
        <el-table-column :label="t('sal.common.qty')" width="100" align="right">
          <template #default="{ row }">
            <span v-if="readonly" class="tabular-nums font-semibold">{{ formatQty(row.qty) }}</span>
            <el-input v-else v-model="row.qty" size="small" />
          </template>
        </el-table-column>
        <el-table-column v-if="isColVisible('deliveryDate')" :label="t('sal.quote.deliveryDate')" width="135">
          <template #default="{ row }">
            <span v-if="readonly" class="tabular-nums">{{ row.deliveryDate || '—' }}</span>
            <el-date-picker v-else v-model="row.deliveryDate" type="date" value-format="YYYY-MM-DD" size="small" style="width: 100%" />
          </template>
        </el-table-column>
        <el-table-column v-if="canViewSalPrice" :label="t('sal.common.floorPrice')" width="95" align="right">
          <template #default="{ row }">
            <span class="font-mono text-gray-400">{{ row.floorPrice && Number(row.floorPrice) > 0 ? formatPrice(row.floorPrice) : '—' }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="canViewSalPrice" :label="t('sal.common.priceSource')" width="115" align="center">
          <template #default="{ row }">
            <el-tag :type="metaOf(PRICE_SOURCE_OPTIONS, row.priceSource || 'manual').type" size="small" effect="plain">
              {{ metaOf(PRICE_SOURCE_OPTIONS, row.priceSource || 'manual').label }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column v-if="canViewSalPrice && isColVisible('price')" :label="t('sal.common.price')" width="115" align="right">
          <template #default="{ row, $index }">
            <el-input v-if="!readonly && !form.taxIncluded" v-model="row.price" size="small" @input="row.priceSource = 'manual'" />
            <span v-else class="tabular-nums">{{ formatPrice(localPricing?.lines[$index]?.price ?? row.price) }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="canViewSalPrice && isColVisible('priceWithTax')" :label="t('sal.common.priceWithTax')" width="115" align="right">
          <template #default="{ row, $index }">
            <el-input v-if="!readonly && form.taxIncluded" v-model="row.priceWithTax" size="small" @input="row.priceSource = 'manual'" />
            <span v-else class="tabular-nums">{{ formatPrice(localPricing?.lines[$index]?.priceWithTax ?? row.priceWithTax) }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="isColVisible('taxRate')" :label="t('sal.common.taxRateShort')" width="92" align="right">
          <template #default="{ row }">
            <span v-if="readonly" class="tabular-nums">{{ row.taxRate }}%</span>
            <TaxRateSelect v-else v-model="row.taxRate" :options="taxRates" />
          </template>
        </el-table-column>
        <el-table-column v-if="isColVisible('discountRate')" :label="t('sal.common.discountRateShort')" width="75" align="right">
          <template #default="{ row }">
            <span v-if="readonly" class="tabular-nums">{{ row.discountRate || 0 }}%</span>
            <el-input v-else v-model="row.discountRate" size="small" />
          </template>
        </el-table-column>
        <el-table-column v-if="canViewSalPrice && isColVisible('amount')" :label="t('sal.common.amount')" width="110" align="right">
          <template #default="{ $index }"><span class="tabular-nums">{{ formatMoney(localPricing?.lines[$index]?.amount) }}</span></template>
        </el-table-column>
        <el-table-column v-if="canViewSalPrice && isColVisible('taxAmount')" :label="t('sal.common.taxAmount')" width="95" align="right">
          <template #default="{ $index }"><span class="tabular-nums text-gray-500">{{ formatMoney(localPricing?.lines[$index]?.taxAmount) }}</span></template>
        </el-table-column>
        <el-table-column v-if="canViewSalPrice && isColVisible('amountWithTax')" :label="t('sal.common.amountWithTax')" width="115" align="right">
          <template #default="{ $index }"><span class="font-medium tabular-nums">{{ formatMoney(localPricing?.lines[$index]?.amountWithTax) }}</span></template>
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
        <span>{{ t('sal.common.footerLinesPrefix') }} <strong class="font-semibold text-slate-900">{{ form.items.length }}</strong> {{ t('sal.common.footerLinesSuffix') }} {{ t('sal.quote.footerTotalQty') }} <strong class="erp-num font-semibold text-slate-900">{{ formatQty(totalQty) }}</strong></span>
        <template v-if="currentDetail && currentDetail.estProfit !== undefined">
          <span class="mx-2 text-slate-300">|</span>
          <span class="erp-num">
            {{ t('sal.quote.footerEstProfitPrefix') }}<b class="font-semibold text-slate-800">¥{{ formatMoney(currentDetail.estProfit) }}</b>
            <span class="ml-1 text-slate-500">({{ Number(currentDetail.estMarginRate || 0).toFixed(2) }}%{{ t('sal.quote.footerEstCostSuffix', { cost: formatMoney(currentDetail.estCost) }) }})</span>
          </span>
        </template>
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
    </DocBodyCard>
  </div>
</template>

<style scoped>
.erp-doc-body-tabs :deep(.el-tabs__header) {
  margin-bottom: 12px;
}
</style>
