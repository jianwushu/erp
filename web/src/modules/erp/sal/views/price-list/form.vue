<script setup lang="ts">
/**
 * 销售价目表表单主体（新建 / 编辑共用，专属页面 edit/index.vue 使用）。
 * 通过 defineExpose 暴露 save/isDirty；保存成功后 emit('saved', detail) 由页面跳转回列表。
 */
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { ElMessage, ElMessageBox } from 'element-plus'
import {
  calcDocPricing,
  calcUnitPricePair,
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
  createPriceList,
  formatDate,
  formatMoney,
  formatPrice,
  formatQty,
  getPriceList,
  listSalOrgOptions,
  pageSalCustomerOptions,
  pageSalItemOptions,
  submitPriceList,
  todayStr,
  updatePriceList,
  type SalCustomerOption,
  type SalItemOption,
  type SalPriceList,
  type SalTaxRateOption,
} from '@/modules/erp/sal/api'

const props = withDefaults(
  defineProps<{
    /** 空表示新建，否则为编辑/查看的价目表 ID */
    orderId?: string
    /** 整表到期替换时传入原价目表 ID，自动带入有效明细 */
    replaceFromId?: string
    /** 是否只读查看模式 */
    readonly?: boolean
  }>(),
  { orderId: '', replaceFromId: '', readonly: false },
)

const emit = defineEmits<{
  (e: 'saved', detail: SalPriceList): void
  (e: 'loaded', detail: SalPriceList | null): void
  (e: 'loading', v: boolean): void
  (e: 'dirtyChange', dirty: boolean): void
}>()

const { t } = useI18n()
const { canViewSalPrice } = useFieldPerm()

const loading = ref(false)
const saving = ref(false)

const selectedCustomerMeta = ref<SalCustomerOption | null>(null)
const taxRates = ref<SalTaxRateOption[]>([])
const replaceSourceCustomerName = ref('')
const itemCacheMap = reactive<Record<string, { itemCode: string; itemName: string }>>({})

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
    return { value: form.customerId, label: selectedCustomerMeta.value.customerName }
  }
  if (currentDetail.value?.customerId === form.customerId && currentDetail.value.customerName) {
    return { value: form.customerId, label: currentDetail.value.customerName }
  }
  if (replaceSourceCustomerName.value) {
    return { value: form.customerId, label: replaceSourceCustomerName.value }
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

const activeTab = ref('items')
const currentDetail = ref<SalPriceList | null>(null)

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
  'sal_price_list_form_lines',
  [
    { key: 'item', get label() { return t('sal.common.itemCodeName') }, get group() { return t('sal.common.colGroup.core') }, locked: true },
    { key: 'minQty', get label() { return t('sal.priceList.minQty') }, get group() { return t('sal.common.colGroup.core') }, defaultVisible: true },
    { key: 'price', get label() { return t('sal.priceList.priceExclTax') }, get group() { return t('sal.common.colGroup.finance') }, defaultVisible: true },
    { key: 'priceWithTax', get label() { return t('sal.priceList.priceInclTax') }, get group() { return t('sal.common.colGroup.finance') }, defaultVisible: true },
    { key: 'taxRate', get label() { return t('sal.common.taxRatePct') }, get group() { return t('sal.common.colGroup.finance') }, defaultVisible: true },
    { key: 'floorPrice', get label() { return t('sal.priceList.floorPriceExclTax') }, get group() { return t('sal.common.colGroup.floor') }, defaultVisible: true },
    { key: 'floorPriceWithTax', get label() { return t('sal.priceList.floorPriceInclTax') }, get group() { return t('sal.common.colGroup.floor') }, defaultVisible: true },
    { key: 'remark', get label() { return t('sal.common.lineRemark') }, get group() { return t('sal.common.colGroup.other') }, defaultVisible: false },
  ],
  [
    { key: 'all', get label() { return t('sal.common.preset.all') }, keys: '*' },
    { key: 'compact', get label() { return t('sal.common.preset.compact') }, keys: ['item', 'minQty', 'priceWithTax', 'floorPriceWithTax'] },
    { key: 'floor', get label() { return t('sal.common.preset.floor') }, keys: ['item', 'minQty', 'price', 'floorPrice', 'floorPriceWithTax'] },
  ],
)

// ==================== 表单状态 ====================

interface FormLine {
  itemId: string
  unitId: string
  minQty: string
  price: string
  priceWithTax: string
  floorPrice: string
  floorPriceWithTax: string
  taxRate: string
  remark: string
}

const form = reactive({
  name: '',
  customerId: '',
  priceLevel: '',
  currencyCode: 'CNY',
  taxIncluded: true,
  effectiveFrom: todayStr(),
  effectiveTo: addDaysStr(365),
  replacedFromId: '',
  replacedFromBillNo: '',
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
    minQty: '1',
    price: '0',
    priceWithTax: '0',
    floorPrice: '0',
    floorPriceWithTax: '0',
    taxRate: '13',
    remark: '',
  }
}

function onItemSelected(line: FormLine, it: SalItemOption | null) {
  if (!it) return
  cacheItemMeta(it.id, it.itemCode, it.itemName)
  line.unitId = it.baseUnitId
  // 物料主档参考销售价统一为未税口径，按税率同步反算含税售价
  if (!Number(line.price) && !Number(line.priceWithTax) && it.refSalPrice) {
    const pair = calcUnitPricePair(it.refSalPrice, 0, line.taxRate || '13', false)
    line.price = pair.price
    line.priceWithTax = pair.priceWithTax
  }
}

function onTaxModeChange(_next: boolean, prev: boolean) {
  syncPricesOnTaxModeChange(form.items, prev, { qtyKey: 'minQty', priceKey: 'price', priceWithTaxKey: 'priceWithTax', taxRateKey: 'taxRate' })
  syncPricesOnTaxModeChange(form.items, prev, { qtyKey: 'minQty', priceKey: 'floorPrice', priceWithTaxKey: 'floorPriceWithTax', taxRateKey: 'taxRate' })
}

function floorPair(row: FormLine) {
  return calcUnitPricePair(row.floorPrice, row.floorPriceWithTax, row.taxRate || '0', form.taxIncluded)
}

function resetForCreate() {
  Object.assign(form, {
    name: '',
    customerId: '',
    priceLevel: '',
    currencyCode: 'CNY',
    taxIncluded: true,
    effectiveFrom: todayStr(),
    effectiveTo: addDaysStr(365),
    replacedFromId: '',
    replacedFromBillNo: '',
    remark: '',
    items: [emptyLine()],
  })
  currentDetail.value = null
  activeTab.value = 'items'
  emit('loaded', null)
  initialSnapshot = snapshot()
  emit('dirtyChange', false)
}

async function loadFromReplaceSource(sourceId: string) {
  loading.value = true
  emit('loading', true)
  try {
    const src = await getPriceList(sourceId)
    currentDetail.value = null
    replaceSourceCustomerName.value = src.customerName || ''
    activeTab.value = 'items'
    emit('loaded', null)
    const activeItems = (src.items || []).filter((it) => !it.closed)
    for (const it of activeItems) {
      cacheItemMeta(it.itemId, it.itemCode, it.itemName)
    }
    Object.assign(form, {
      name: src.name || '',
      customerId: src.customerId || '',
      priceLevel: src.priceLevel || '',
      currencyCode: src.currencyCode || 'CNY',
      taxIncluded: src.taxIncluded,
      effectiveFrom: todayStr(),
      effectiveTo: addDaysStr(365),
      replacedFromId: src.id,
      replacedFromBillNo: src.billNo,
      remark: t('sal.priceList.replaceRemark', { billNo: src.billNo }),
      items: activeItems.length
        ? activeItems.map((it) => ({
            itemId: it.itemId,
            unitId: it.unitId,
            minQty: String(it.minQty || '1'),
            price: String(it.price || '0'),
            priceWithTax: String(it.priceWithTax || '0'),
            floorPrice: String(it.floorPrice || '0'),
            floorPriceWithTax: String(it.floorPriceWithTax || '0'),
            taxRate: String(it.taxRate || '13'),
            remark: it.remark || '',
          }))
        : [emptyLine()],
    })
    initialSnapshot = snapshot()
    emit('dirtyChange', false)
  } finally {
    loading.value = false
    emit('loading', false)
  }
}

async function loadDetail(id: string) {
  loading.value = true
  emit('loading', true)
  try {
    const detail = await getPriceList(id)
    currentDetail.value = detail
    emit('loaded', detail)
    for (const it of detail.items || []) {
      cacheItemMeta(it.itemId, it.itemCode, it.itemName)
    }
    Object.assign(form, {
      name: detail.name || '',
      customerId: detail.customerId || '',
      priceLevel: detail.priceLevel || '',
      currencyCode: detail.currencyCode || 'CNY',
      taxIncluded: detail.taxIncluded,
      effectiveFrom: formatDate(detail.effectiveFrom),
      effectiveTo: detail.effectiveTo ? formatDate(detail.effectiveTo) : '',
      replacedFromId: detail.replacedFromId || '',
      replacedFromBillNo: '',
      remark: detail.remark || '',
      items: (detail.items || []).map((it) => ({
        itemId: it.itemId,
        unitId: it.unitId,
        minQty: String(it.minQty || '1'),
        price: String(it.price || '0'),
        priceWithTax: String(it.priceWithTax || '0'),
        floorPrice: String(it.floorPrice || '0'),
        floorPriceWithTax: String(it.floorPriceWithTax || '0'),
        taxRate: String(it.taxRate || '13'),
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

let mountedDone = false

async function loadTaxRates() {
  if (props.readonly || taxRates.value.length > 0) return
  const orgRes = await listSalOrgOptions(['taxRates']).catch(() => ({ taxRates: [] as SalTaxRateOption[] }))
  taxRates.value = orgRes?.taxRates || []
}

onMounted(async () => {
  const taxPromise = loadTaxRates()
  if (props.orderId) {
    await Promise.all([taxPromise, loadDetail(props.orderId)])
  } else if (props.replaceFromId) {
    await Promise.all([taxPromise, loadFromReplaceSource(props.replaceFromId)])
  } else {
    await taxPromise
    resetForCreate()
  }
  mountedDone = true
})

watch(
  () => [props.orderId, props.replaceFromId],
  async ([id, repId], [oldId, oldRepId]) => {
    if (!mountedDone || (id === oldId && repId === oldRepId)) return
    if (id) {
      await loadDetail(id)
    } else if (repId) {
      await loadFromReplaceSource(repId)
    } else {
      resetForCreate()
    }
  },
)

// ==================== 合计与保存 ====================

const localPricing = computed(() => {
  try {
    return calcDocPricing({
      taxIncluded: form.taxIncluded,
      exchangeRate: '1',
      lines: form.items.map((l) => ({
        qty: l.minQty || '0',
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

const totalBarItems = computed<DocTotalItem[]>(() => {
  const arr: DocTotalItem[] = []
  if (canViewSalPrice.value && localPricing.value) {
    arr.push(
      { label: t('sal.priceList.refAmountExclTax'), value: `¥${formatMoney(localPricing.value.amount)}` },
      { label: t('sal.priceList.refAmountInclTax'), value: `¥${formatMoney(localPricing.value.amountWithTax)}`, highlight: true },
    )
  }
  return arr
})

function buildPayload() {
  const validLines = form.items.filter((l) => l.itemId)
  return {
    name: form.name,
    customerId: form.customerId || null,
    priceLevel: form.priceLevel,
    currencyCode: form.currencyCode,
    taxIncluded: form.taxIncluded,
    effectiveFrom: `${form.effectiveFrom}T00:00:00Z`,
    effectiveTo: form.effectiveTo ? `${form.effectiveTo}T00:00:00Z` : null,
    replacedFromId: form.replacedFromId || null,
    remark: form.remark,
    items: validLines.map((l) => ({
      itemId: l.itemId,
      unitId: l.unitId || undefined,
      minQty: l.minQty || '1',
      price: l.price || '0',
      taxRate: l.taxRate || '0',
      priceWithTax: l.priceWithTax || '0',
      floorPrice: l.floorPrice || '0',
      floorPriceWithTax: l.floorPriceWithTax || '0',
      remark: l.remark,
    })),
  }
}

async function save(): Promise<SalPriceList | null> {
  if (!form.customerId && !form.priceLevel) {
    ElMessage.warning(t('sal.priceList.targetRequiredWarning'))
    return null
  }
  const validLines = form.items.filter((l) => l.itemId)
  if (!validLines.length) {
    ElMessage.warning(t('sal.priceList.itemsRequiredWarning'))
    return null
  }
  saving.value = true
  try {
    const payload = buildPayload()
    let res: SalPriceList
    if (!props.orderId) {
      res = await createPriceList(payload)
      ElMessage.success(t('sal.priceList.createdMsg'))
    } else {
      res = await updatePriceList(props.orderId, payload)
      ElMessage.success(t('sal.priceList.updatedMsg'))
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
    ? t('sal.priceList.submitConfirm', { billNo: currentDetail.value.billNo })
    : t('sal.priceList.submitCreateConfirm')
  await ElMessageBox.confirm(tip, t('sal.common.confirmSubmitTitle'))
  const res = await save()
  if (!res) return false
  const submitRes = await submitPriceList(res.id)
  ElMessage.success(submitRes.docStatus === 'pending' ? t('sal.common.submittedWaitMsg') : t('sal.common.effectiveDirectMsg'))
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
    return selectedCustomerMeta.value.customerName
  }
  return replaceSourceCustomerName.value || ''
})

defineExpose({ handleSave, handleSubmit, isDirty, reload, saving })
</script>

<template>
  <div v-loading="loading" class="space-y-3">
    <el-alert
      v-if="!readonly && form.replacedFromBillNo"
      type="info"
      :closable="false"
      show-icon
      :title="t('sal.priceList.replaceBanner', { billNo: form.replacedFromBillNo })"
    />
    <DocHeaderCard :closed="currentDetail?.closed" :close-reason="currentDetail?.closeReason" :audit-doc="currentDetail">
      <DocKvField :label="t('sal.priceList.nameLabel')" :readonly="readonly" :value="form.name">
        <el-input v-model="form.name" :placeholder="t('sal.priceList.namePlaceholder')" />
      </DocKvField>
      <DocKvField :label="t('sal.priceList.exclusiveCustomer')" :readonly="readonly" :value="customerViewLabel || t('sal.priceList.byLevelEffective')">
        <RemoteSelect
          v-model="form.customerId"
          :fetcher="fetchCustomerPage"
          :page-size="10"
          :fallback-option="customerFallbackOption"
          :label-formatter="(c: SalCustomerOption) => c.customerName"
          :placeholder="t('sal.priceList.leaveBlankByLevel')"
          clearable
          style="width: 100%"
          @select="onCustomerSelected"
        />
      </DocKvField>
      <DocKvField
        :label="t('sal.priceList.customerPriceLevel')"
        :readonly="readonly"
        :locked="!readonly && Boolean(form.customerId)"
        :value="form.priceLevel"
      >
        <el-input v-model="form.priceLevel" :placeholder="t('sal.priceList.customerPriceLevelPlaceholder')" :disabled="Boolean(form.customerId)" />
      </DocKvField>
      <DocKvField :label="t('sal.common.currency')" :readonly="readonly" mono :value="form.currencyCode">
        <el-input v-model="form.currencyCode" />
      </DocKvField>

      <DocKvField :label="t('sal.priceList.effectiveFrom')" :readonly="readonly" mono :value="form.effectiveFrom">
        <el-date-picker v-model="form.effectiveFrom" type="date" value-format="YYYY-MM-DD" style="width: 100%" />
      </DocKvField>
      <DocKvField :label="t('sal.priceList.effectiveTo')" :readonly="readonly" mono :value="form.effectiveTo">
        <el-date-picker v-model="form.effectiveTo" type="date" value-format="YYYY-MM-DD" clearable style="width: 100%" />
      </DocKvField>
      <DocKvField :label="t('sal.common.taxMode')" :readonly="readonly" :value="form.taxIncluded ? t('sal.common.taxIncluded') : t('sal.common.taxExcluded')">
        <TaxModeSwitch v-model="form.taxIncluded" label="" @change="onTaxModeChange" />
      </DocKvField>
      <DocKvField :label="t('sal.common.headerRemark')" :readonly="readonly" :value="form.remark">
        <el-input v-model="form.remark" :placeholder="t('sal.common.remarkPlaceholder')" />
      </DocKvField>
    </DocHeaderCard>

    <DocBodyCard
      v-model="activeTab"
      bill-type="sal_price_list"
      :bill-id="currentDetail?.id"
      :bill-no="currentDetail?.billNo"
      :readonly="readonly"
      :items-label="t('sal.priceList.itemsLabel')"
      :items-count="form.items.length"
    >
      <template #toolbar>
        <div class="flex flex-wrap items-center gap-2">
          <span class="text-xs text-slate-400">{{ t('sal.priceList.toolbarHint') }}</span>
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
        <el-table-column v-if="isColVisible('minQty')" :label="t('sal.priceList.minQty')" width="100" align="right">
          <template #default="{ row }">
            <span v-if="readonly" class="tabular-nums">{{ formatQty(row.minQty) }}</span>
            <el-input v-else v-model="row.minQty" size="small" />
          </template>
        </el-table-column>
        <el-table-column v-if="canViewSalPrice && isColVisible('price')" :label="t('sal.priceList.priceExclTax')" width="115" align="right">
          <template #default="{ row, $index }">
            <el-input v-if="!readonly && !form.taxIncluded" v-model="row.price" size="small" />
            <span v-else class="tabular-nums">{{ formatPrice(localPricing?.lines[$index]?.price ?? row.price) }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="canViewSalPrice && isColVisible('priceWithTax')" :label="t('sal.priceList.priceInclTax')" width="115" align="right">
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
        <el-table-column v-if="canViewSalPrice && isColVisible('floorPrice')" :label="t('sal.priceList.floorPriceExclTax')" width="115" align="right">
          <template #default="{ row }">
            <el-input v-if="!readonly && !form.taxIncluded" v-model="row.floorPrice" size="small" />
            <span v-else class="tabular-nums text-red-600">{{ formatPrice(floorPair(row).price) }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="canViewSalPrice && isColVisible('floorPriceWithTax')" :label="t('sal.priceList.floorPriceInclTax')" width="115" align="right">
          <template #default="{ row }">
            <el-input v-if="!readonly && form.taxIncluded" v-model="row.floorPriceWithTax" size="small" />
            <span v-else class="tabular-nums text-gray-600">{{ formatPrice(floorPair(row).priceWithTax) }}</span>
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
        <span>{{ t('sal.common.footerLinesPrefix') }} <strong class="font-semibold text-slate-900">{{ form.items.length }}</strong> {{ t('sal.common.footerLinesSuffix') }} {{ t('sal.priceList.footerTaxMode', { mode: form.taxIncluded ? t('sal.common.taxIncluded') : t('sal.common.taxExcluded') }) }}</span>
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
