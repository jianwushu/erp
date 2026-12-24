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
  syncPricesOnTaxModeChange,
  TaxModeSwitch,
  useColumnConfig,
  useFieldPerm,
  type DocTotalItem,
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
} from '@/modules/scm/sal/api'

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

const customers = ref<SalCustomerOption[]>([])
const items = ref<SalItemOption[]>([])
const currencies = ref<SalCurrencyOption[]>([])
const taxRates = ref<SalTaxRateOption[]>([])
const orgUsers = ref<SalOrgUser[]>([])
const orgDepts = ref<SalOrgDept[]>([])
const itemMap = computed(() => new Map(items.value.map((it) => [it.id, it])))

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
  items.value = orgRes?.items || []
  customers.value = orgRes?.customers || []
  currencies.value = orgRes?.currencies || []
  taxRates.value = orgRes?.taxRates || []
  orgUsers.value = orgRes?.users || []
  orgDepts.value = orgRes?.depts || []
}

let refsLoaded = false

onMounted(async () => {
  await loadRefs()
  refsLoaded = true
  if (props.orderId) {
    await loadDetail(props.orderId)
  } else {
    resetForCreate()
  }
})

watch(
  () => props.orderId,
  async (id, oldId) => {
    if (!refsLoaded || id === oldId) return
    if (id) {
      await loadDetail(id)
    } else {
      resetForCreate()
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

function onItemChange(line: FormLine) {
  const it = itemMap.value.get(line.itemId)
  if (it) line.unitId = it.baseUnitId || ''
  void fillLinePrice(line, true)
}

function onCustomerChange() {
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
  const it = itemMap.value.get(itemId)
  return it ? `${it.itemCode} ${it.itemName}` : itemId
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
  const c = customers.value.find((x) => x.id === form.customerId)
  return c ? `${c.customerCode} ${c.customerName}` : ''
})

const deptViewLabel = computed(() => orgDepts.value.find((d) => d.id === form.deptId)?.name || '')

const ownerViewLabel = computed(() => {
  const u = orgUsers.value.find((x) => x.id === form.ownerId)
  return u ? u.nickname || u.username : ''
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
        <el-select v-model="form.customerId" filterable :placeholder="t('sal.common.selectCustomer')" style="width: 100%" @change="onCustomerChange">
          <el-option v-for="c in customers" :key="c.id" :label="`${c.customerCode} ${c.customerName}`" :value="c.id" />
        </el-select>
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
        <el-select v-model="form.deptId" filterable clearable :placeholder="t('sal.common.selectSalesDept')" style="width: 100%">
          <el-option v-for="d in orgDepts" :key="d.id" :label="d.name" :value="d.id" />
        </el-select>
      </DocKvField>
      <DocKvField :label="t('sal.common.salesOwner')" :readonly="readonly" :value="ownerViewLabel">
        <el-select v-model="form.ownerId" filterable clearable :placeholder="t('sal.common.defaultCurrentUser')" style="width: 100%">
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
            <el-select v-else v-model="row.itemId" filterable :placeholder="t('sal.common.selectItem')" style="width: 100%" @change="onItemChange(row)">
              <el-option v-for="it in items" :key="it.id" :label="`${it.itemCode} ${it.itemName}`" :value="it.id" />
            </el-select>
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
        <el-table-column v-if="isColVisible('taxRate')" :label="t('sal.common.taxRateShort')" width="80" align="right">
          <template #default="{ row }">
            <span v-if="readonly" class="tabular-nums">{{ row.taxRate }}%</span>
            <el-input v-else v-model="row.taxRate" size="small" />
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
