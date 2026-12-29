<script setup lang="ts">
/**
 * 采购价目表表单主体（新建 / 编辑 / 查看共用，风格 A+ 双卡布局）。
 */
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { ElMessage, ElMessageBox } from 'element-plus'
import { Delete, Download, Plus, Upload } from '@element-plus/icons-vue'
import { hasPerm } from '@/kernel/directives/perm'
import {
  DOC_STATUS_OPTIONS,
  PRICE_TYPE_OPTIONS,
  addDaysStr,
  createPriceList,
  formatDate,
  formatPrice,
  formatQty,
  getPriceList,
  listPriceChanges,
  listPurOrgOptions,
  metaOf,
  submitPriceList,
  todayStr,
  toNumber,
  updatePriceList,
  type PurCurrencyOption,
  type PurPriceChange,
  type PurPriceList,
  type PurPriceListItem,
  type PurSupplierOption,
  type PurTaxRateOption,
} from '@/modules/erp/pur/api'
import { type MdmItem } from '@/modules/erp/mdm/api'
import {
  DocBodyCard,
  DocColumnSelector,
  DocHeaderCard,
  DocKvField,
  ERP_FIELD_PERMS,
  ImpExpDialog,
  roundPrice,
  toDecimal,
  useColumnConfig,
  useFieldPerm,
  type DocBodyTabDef,
} from '@/erp-kit'
import { exportProvider } from '@/modules/platform/api'
import LineChangeDrawer from '../../../components/LineChangeDrawer.vue'

interface EditablePriceLine {
  id?: string
  itemId: string
  unitId: string
  minQty: string
  price: string
  taxRate: string
  priceWithTax: string
  leadTimeDays: number
  closed?: boolean
  changeStatus?: string
  changeBillNo?: string
  changeSeq?: number
  changeCount?: number
  remark: string
}

const props = withDefaults(
  defineProps<{
    docId?: string
    readonly?: boolean
    prefillScope?: 'supplier' | 'general'
    replaceFromId?: string
  }>(),
  {
    docId: '',
    readonly: false,
    prefillScope: 'supplier',
    replaceFromId: '',
  },
)

const emit = defineEmits<{
  (e: 'saved', doc: PurPriceList): void
  (e: 'loaded', doc: PurPriceList | null): void
  (e: 'loading', v: boolean): void
  (e: 'dirtyChange', dirty: boolean): void
}>()

const router = useRouter()
const { t } = useI18n()
const { canViewPurPrice } = useFieldPerm()

const loading = ref(false)
const saving = ref(false)
const exporting = ref(false)
const activeTab = ref('items')

const suppliers = ref<PurSupplierOption[]>([])
const items = ref<MdmItem[]>([])
const currencies = ref<PurCurrencyOption[]>([])
const taxRates = ref<PurTaxRateOption[]>([])
const currentDetail = ref<PurPriceList | null>(null)
const relatedChanges = ref<PurPriceChange[]>([])
const relatedChangesLoading = ref(false)

const supplierMap = computed(() => {
  const m = new Map<string, PurSupplierOption>()
  for (const s of suppliers.value) m.set(s.id, s)
  return m
})

const itemMap = computed(() => {
  const m = new Map<string, MdmItem>()
  for (const it of items.value) m.set(it.id, it)
  return m
})

const defaultTaxRate = computed(() => {
  const d = taxRates.value.find((t) => t.isDefault)
  return d ? String(d.rate) : '13'
})

const form = reactive({
  billNo: '',
  name: '',
  scope: 'supplier' as 'supplier' | 'general',
  supplierId: '',
  priceType: 'purchase' as 'purchase' | 'outsource' | 'vmi',
  isDefault: false,
  currencyCode: 'CNY',
  taxIncluded: true,
  effectiveFrom: todayStr(),
  effectiveTo: addDaysStr(180),
  replacedFromId: '',
  replacedFromBillNo: '',
  remark: '',
  items: [] as EditablePriceLine[],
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

const impVisible = ref(false)
const impMergeMode = ref<'upsert' | 'append' | 'replace'>('upsert')
const lineChangeVisible = ref(false)
const lineChangeLineId = ref('')
const lineChangeLabel = ref('')

const impExtra = computed(() => ({
  priceListId: props.docId || currentDetail.value?.id || '',
  mergeMode: impMergeMode.value,
}))

const {
  columns: lineColumns,
  visibleKeys: lineVisibleKeys,
  isVisible: isColVisible,
  resetColumns: resetLineColumns,
} = useColumnConfig('pur_price_list_lines_v2', [
  { key: 'item', get label() { return t('pur.common.fields.item') }, get group() { return t('pur.priceList.colGroupCore') }, locked: true },
  { key: 'unit', get label() { return t('pur.common.fields.unit') }, get group() { return t('pur.priceList.colGroupCore') }, defaultVisible: true },
  { key: 'minQty', get label() { return t('pur.priceList.colMinQty') }, get group() { return t('pur.priceList.colGroupCore') }, locked: true },
  { key: 'changeStatus', get label() { return t('pur.priceList.colLineStatusChange') }, get group() { return t('pur.priceList.colGroupStatus') }, defaultVisible: true },
  { key: 'refPurPrice', get label() { return t('pur.priceList.colRefPurPrice') }, get group() { return t('pur.priceList.colGroupPricing') }, defaultVisible: true, perm: ERP_FIELD_PERMS.PUR_PRICE },
  { key: 'price', get label() { return t('pur.common.fields.price') }, get group() { return t('pur.priceList.colGroupPricing') }, locked: true, perm: ERP_FIELD_PERMS.PUR_PRICE },
  { key: 'taxRate', get label() { return t('pur.priceList.colTaxRate') }, get group() { return t('pur.priceList.colGroupPricing') }, defaultVisible: true, perm: ERP_FIELD_PERMS.PUR_PRICE },
  { key: 'priceWithTax', get label() { return t('pur.common.fields.priceWithTax') }, get group() { return t('pur.priceList.colGroupPricing') }, locked: true, perm: ERP_FIELD_PERMS.PUR_PRICE },
  { key: 'leadTimeDays', get label() { return t('pur.priceList.colLeadTimeDays') }, get group() { return t('pur.priceList.colGroupDelivery') }, defaultVisible: true },
  { key: 'remark', get label() { return t('pur.common.fields.remark') }, get group() { return t('pur.priceList.colGroupExt') }, defaultVisible: false },
])

const extraTabs = computed<DocBodyTabDef[]>(() => [
  {
    name: 'changes',
    label: t('pur.priceList.tabChanges'),
    count: relatedChanges.value.length,
    visible: Boolean(currentDetail.value?.id),
  },
])

const supplierDisplay = computed(() => {
  if (form.scope === 'general') return t('pur.priceList.allSuppliersGeneralDesc')
  return currentDetail.value?.supplierName || supplierMap.value.get(form.supplierId)?.supplierName || ''
})
const priceTypeDisplay = computed(() => metaOf(PRICE_TYPE_OPTIONS, form.priceType).label)
const currencyDisplay = computed(() => {
  const c = currencies.value.find((cur) => cur.currencyCode === form.currencyCode)
  return c ? `${c.currencyCode} ${c.currencyName}` : form.currencyCode
})

const lineSummary = computed(() => ({
  activeCount: form.items.filter((l) => l.itemId && !l.closed).length,
  closedCount: form.items.filter((l) => l.itemId && l.closed).length,
}))

function recalcSingleLine(line: EditablePriceLine, fromTaxIncluded: boolean) {
  const tr = toDecimal(line.taxRate || '0')
  const factor = toDecimal(1).add(tr.div(100))
  if (fromTaxIncluded) {
    const pwt = roundPrice(toDecimal(line.priceWithTax || '0'))
    line.priceWithTax = pwt.toString()
    line.price = roundPrice(pwt.div(factor)).toString()
  } else {
    const p = roundPrice(toDecimal(line.price || '0'))
    line.price = p.toString()
    line.priceWithTax = roundPrice(p.mul(factor)).toString()
  }
}

function calcBatchViaKit(fromTaxIncluded: boolean) {
  if (!form.items.length) return
  for (const li of form.items) recalcSingleLine(li, fromTaxIncluded)
}

function emptyLine(itemId = '', minQty = '1'): EditablePriceLine {
  const it = itemId ? itemMap.value.get(itemId) : undefined
  return {
    itemId,
    unitId: it?.baseUnitId || '',
    minQty,
    price: '0',
    taxRate: defaultTaxRate.value,
    priceWithTax: '0',
    leadTimeDays: it?.leadTimeDays || 7,
    closed: false,
    remark: '',
  }
}

function onItemChange(line: EditablePriceLine) {
  const it = itemMap.value.get(line.itemId)
  if (!it) return
  line.unitId = it.baseUnitId || ''
  if (!line.leadTimeDays && it.leadTimeDays) line.leadTimeDays = it.leadTimeDays
}

function onScopeChange(scope: 'supplier' | 'general') {
  if (scope === 'general') form.supplierId = ''
}

function onSupplierChange(supId: string) {
  const sup = supplierMap.value.get(supId)
  if (sup && sup.currencyCode) form.currencyCode = sup.currencyCode
}

function addLine() {
  form.items.push(emptyLine())
}

function removeLine(idx: number) {
  if (form.items.length <= 1) return
  form.items.splice(idx, 1)
}

function refPriceText(itemId: string): string {
  const it = itemMap.value.get(itemId)
  if (!it || it.refPurPrice === null || it.refPurPrice === undefined || it.refPurPrice === '') return '—'
  return formatPrice(it.refPurPrice)
}

function changeTypeLabel(type?: string): string {
  if (type === 'add') return t('pur.priceList.changeTypeAdd')
  if (type === 'cancel') return t('pur.priceList.changeTypeCancel')
  if (type === 'modify') return t('pur.priceList.changeTypeModify')
  return t('pur.priceList.changeTypeOriginal')
}

function changeBadgeClass(t?: string): string {
  if (t === 'add') return 'is-partial'
  if (t === 'cancel') return 'is-danger'
  return 'is-warning'
}

function canLaunchChangeOrReplace(row: PurPriceList): boolean {
  return row.docStatus === 'approved' && !row.closed
}

function openLineChange(line: EditablePriceLine) {
  if (!line.id) return
  const it = itemMap.value.get(line.itemId)
  lineChangeLineId.value = line.id
  lineChangeLabel.value = it ? `${it.itemCode} ${it.itemName}` : ''
  lineChangeVisible.value = true
}

function openItemImport() {
  if (!props.docId && !currentDetail.value?.id) {
    ElMessage.warning(t('pur.priceList.saveDraftBeforeImport'))
    return
  }
  impMergeMode.value = 'upsert'
  impVisible.value = true
}

function sanitizeFilename(name: string): string {
  return name.replace(/[/\\:*?"<>|]/g, '_').replace(/^[\s.]+|[\s.]+$/g, '')
}

async function handleExportItems() {
  const target = currentDetail.value
  if (!target?.id) return
  exporting.value = true
  try {
    const baseName = sanitizeFilename(target.name?.trim() || target.billNo || t('pur.priceList.docName'))
    const res = await exportProvider('pur.price_list_item', { priceListId: target.id }, false, `${baseName}.xlsx`)
    if (res.async) ElMessage.info(t('pur.priceList.exportAsyncTip'))
    else ElMessage.success(t('pur.priceList.exportSuccess'))
  } finally {
    exporting.value = false
  }
}

function goPriceChange(row: PurPriceList) {
  void router.push({ path: '/pur/price-change/edit', query: { priceListId: row.id } })
}

function resetForm() {
  currentDetail.value = null
  relatedChanges.value = []
  activeTab.value = 'items'
  form.billNo = ''
  form.name = ''
  form.scope = props.prefillScope || 'supplier'
  form.supplierId = ''
  form.priceType = 'purchase'
  form.isDefault = false
  form.currencyCode = 'CNY'
  form.taxIncluded = true
  form.effectiveFrom = todayStr()
  form.effectiveTo = addDaysStr(180)
  form.replacedFromId = ''
  form.replacedFromBillNo = ''
  form.remark = ''
  form.items = [emptyLine()]
}

function applyDetailToForm(d: PurPriceList) {
  currentDetail.value = d
  form.billNo = d.billNo
  form.name = d.name || ''
  form.scope = (d.scope as 'supplier' | 'general') || (d.supplierId ? 'supplier' : 'general')
  form.supplierId = d.supplierId || ''
  form.priceType = (d.priceType as 'purchase' | 'outsource' | 'vmi') || 'purchase'
  form.isDefault = Boolean(d.isDefault)
  form.currencyCode = d.currencyCode || 'CNY'
  form.taxIncluded = Boolean(d.taxIncluded)
  form.effectiveFrom = formatDate(d.effectiveFrom) === '-' ? todayStr() : formatDate(d.effectiveFrom)
  form.effectiveTo = d.effectiveTo ? formatDate(d.effectiveTo) : ''
  form.replacedFromId = d.replacedFromId || ''
  form.replacedFromBillNo = d.replacedFromBillNo || ''
  form.remark = d.remark || ''
  const rawItems: PurPriceListItem[] = d.items || []
  form.items = rawItems.map((it) => ({
    id: it.id,
    itemId: it.itemId,
    unitId: it.unitId || '',
    minQty: String(it.minQty ?? '1'),
    price: it.price !== null && it.price !== undefined ? String(it.price) : '0',
    taxRate: String(it.taxRate ?? defaultTaxRate.value),
    priceWithTax:
      it.priceWithTax !== null && it.priceWithTax !== undefined ? String(it.priceWithTax) : '0',
    leadTimeDays: it.leadTimeDays ?? 7,
    closed: Boolean(it.closed),
    changeStatus: it.changeStatus || 'none',
    changeBillNo: it.changeBillNo || '',
    changeSeq: it.changeSeq || 0,
    changeCount: it.changeCount || 0,
    remark: it.remark || '',
  }))
  if (!form.items.length && !props.readonly) form.items = [emptyLine()]
}

async function loadRelatedChanges(priceListId: string) {
  if (!priceListId || !hasPerm('pur:price_change:list')) {
    relatedChanges.value = []
    return
  }
  relatedChangesLoading.value = true
  try {
    const res = await listPriceChanges({ priceListId, page: 1, pageSize: 50 })
    relatedChanges.value = res.list || []
  } catch {
    relatedChanges.value = []
  } finally {
    relatedChangesLoading.value = false
  }
}

async function loadMaster() {
  const orgRes = await listPurOrgOptions(['suppliers', 'currencies', 'taxRates', 'items']).catch(() => ({ suppliers: [], currencies: [], taxRates: [], items: [] }))
  suppliers.value = orgRes?.suppliers || []
  items.value = (orgRes?.items || []) as unknown as MdmItem[]
  currencies.value = orgRes?.currencies || []
  taxRates.value = orgRes?.taxRates || []
}

async function loadDoc() {
  loading.value = true
  emit('loading', true)
  try {
    if (props.docId) {
      const d = await getPriceList(props.docId)
      applyDetailToForm(d)
      emit('loaded', d)
      void loadRelatedChanges(d.id)
    } else if (props.replaceFromId) {
      const d = await getPriceList(props.replaceFromId)
      resetForm()
      form.scope = (d.scope as 'supplier' | 'general') || (d.supplierId ? 'supplier' : 'general')
      form.supplierId = form.scope === 'general' ? '' : d.supplierId || ''
      form.name = d.name ? t('pur.priceList.newPeriodSuffix', { name: d.name }) : ''
      form.priceType = (d.priceType as 'purchase' | 'outsource' | 'vmi') || 'purchase'
      form.isDefault = Boolean(d.isDefault)
      form.currencyCode = d.currencyCode || 'CNY'
      form.taxIncluded = Boolean(d.taxIncluded)
      const oldEnd = d.effectiveTo ? formatDate(d.effectiveTo) : ''
      if (oldEnd && oldEnd !== '-') {
        const nextDay = new Date(`${oldEnd}T00:00:00Z`)
        nextDay.setUTCDate(nextDay.getUTCDate() + 1)
        form.effectiveFrom = nextDay.toISOString().slice(0, 10)
      } else {
        form.effectiveFrom = todayStr()
      }
      form.effectiveTo = ''
      form.replacedFromId = d.id
      form.replacedFromBillNo = d.billNo
      form.remark = t('pur.priceList.replaceRemark', { billNo: d.billNo })
      const rawItems = (d.items || []).filter((it) => !it.closed)
      form.items = rawItems.map((it) => ({
        itemId: it.itemId,
        unitId: it.unitId || '',
        minQty: String(it.minQty ?? '1'),
        price: it.price !== null && it.price !== undefined ? String(it.price) : '0',
        taxRate: String(it.taxRate ?? defaultTaxRate.value),
        priceWithTax:
          it.priceWithTax !== null && it.priceWithTax !== undefined ? String(it.priceWithTax) : '0',
        leadTimeDays: it.leadTimeDays ?? 7,
        remark: it.remark || '',
      }))
      if (!form.items.length) form.items = [emptyLine()]
      emit('loaded', null)
    } else {
      resetForm()
      emit('loaded', null)
    }
    initialSnapshot = snapshot()
    emit('dirtyChange', false)
  } finally {
    loading.value = false
    emit('loading', false)
  }
}

async function save(): Promise<PurPriceList | null> {
  if (form.scope === 'supplier' && !form.supplierId) {
    ElMessage.warning(t('pur.priceList.supplierRequired'))
    return null
  }
  if (!form.effectiveFrom) {
    ElMessage.warning(t('pur.priceList.effectiveFromRequired'))
    return null
  }
  const validLines = form.items.filter((l) => l.itemId)
  if (!validLines.length) {
    ElMessage.warning(t('pur.priceList.itemsRequired'))
    return null
  }
  for (let i = 0; i < validLines.length; i++) {
    const l = validLines[i]
    if (toNumber(l.minQty) <= 0) {
      ElMessage.warning(t('pur.priceList.lineMinQtyInvalid', { row: i + 1 }))
      return null
    }
    if (toNumber(l.price) <= 0 && toNumber(l.priceWithTax) <= 0) {
      ElMessage.warning(t('pur.priceList.linePriceInvalid', { row: i + 1 }))
      return null
    }
  }

  saving.value = true
  try {
    const payload = {
      name: form.name.trim(),
      scope: form.scope,
      supplierId: form.scope === 'general' ? null : form.supplierId,
      priceType: form.priceType,
      isDefault: form.isDefault,
      currencyCode: form.currencyCode || 'CNY',
      taxIncluded: form.taxIncluded,
      effectiveFrom: `${form.effectiveFrom}T00:00:00Z`,
      effectiveTo: form.effectiveTo ? `${form.effectiveTo}T23:59:59Z` : null,
      replacedFromId: form.replacedFromId || null,
      remark: form.remark.trim(),
      items: validLines.map((l) => ({
        itemId: l.itemId,
        unitId: l.unitId || itemMap.value.get(l.itemId)?.baseUnitId || '',
        minQty: l.minQty || '1',
        price: l.price || '0',
        taxRate: l.taxRate || '0',
        priceWithTax: l.priceWithTax || '0',
        leadTimeDays: Number(l.leadTimeDays || 0),
        remark: l.remark.trim(),
      })),
    }

    const saved = props.docId
      ? await updatePriceList(props.docId, payload)
      : await createPriceList(payload)
    ElMessage.success(t(props.docId ? 'pur.priceList.updateSuccess' : 'pur.priceList.createSuccess'))
    applyDetailToForm(saved)
    initialSnapshot = snapshot()
    emit('dirtyChange', false)
    emit('loaded', saved)
    return saved
  } finally {
    saving.value = false
  }
}

async function handleSave(): Promise<boolean> {
  const saved = await save()
  if (!saved) return false
  emit('saved', saved)
  return true
}

async function handleSubmit(): Promise<boolean> {
  if (!currentDetail.value && !props.docId) {
    const saved = await save()
    if (!saved) return false
    await ElMessageBox.confirm(t('pur.priceList.submitConfirm', { billNo: saved.billNo }), t('pur.common.messages.submitConfirmTitle'), {
      type: 'info',
    })
    const updated = await submitPriceList(saved.id)
    ElMessage.success(t('pur.priceList.submittedSuccess'))
    applyDetailToForm(updated)
    initialSnapshot = snapshot()
    emit('dirtyChange', false)
    emit('loaded', updated)
    emit('saved', updated)
    return true
  }
  if (!currentDetail.value) return false
  await ElMessageBox.confirm(t('pur.priceList.submitConfirm', { billNo: currentDetail.value.billNo }), t('pur.common.messages.submitConfirmTitle'), {
    type: 'info',
  })
  const saved = await save()
  if (!saved) return false
  const updated = await submitPriceList(saved.id)
  ElMessage.success(t('pur.priceList.submittedSuccess'))
  applyDetailToForm(updated)
  initialSnapshot = snapshot()
  emit('dirtyChange', false)
  emit('loaded', updated)
  emit('saved', updated)
  return true
}

let masterReady = false
onMounted(async () => {
  await loadMaster()
  masterReady = true
  await loadDoc()
})

watch(
  () => [props.docId, props.replaceFromId, props.prefillScope],
  () => {
    if (!masterReady) return
    void loadDoc()
  },
)

watch(
  () => props.readonly,
  (ro) => {
    if (!ro) activeTab.value = 'items'
  },
)

defineExpose({ handleSave, handleSubmit, isDirty, reload: loadDoc })
</script>

<template>
  <div v-loading="loading" class="space-y-3.5">
    <!-- ==================== 卡 1：表头卡片 ==================== -->
    <DocHeaderCard :closed="Boolean(currentDetail?.closed)" :close-reason="currentDetail?.closeReason" :audit-doc="currentDetail">
      <div
        v-if="!readonly && form.replacedFromBillNo"
        class="span-4 rounded-lg border border-blue-200 bg-blue-50/70 px-3 py-2 text-xs text-blue-900"
      >
        {{ t('pur.priceList.replaceBanner', { billNo: form.replacedFromBillNo }) }}
      </div>

      <DocKvField :label="t('pur.priceList.scopeLabel')" required :readonly="readonly" :value="t(form.scope === 'general' ? 'pur.priceList.scopeGeneral' : 'pur.priceList.scopeSupplier')">
        <el-radio-group v-model="form.scope" size="small" @change="onScopeChange">
          <el-radio-button value="supplier">{{ t('pur.priceList.scopeSupplier') }}</el-radio-button>
          <el-radio-button value="general">{{ t('pur.priceList.scopeGeneral') }}</el-radio-button>
        </el-radio-group>
      </DocKvField>

      <DocKvField
        v-if="form.scope === 'supplier'"
        :label="t('pur.common.fields.supplier')"
        required
        :readonly="readonly"
        :value="supplierDisplay"
      >
        <el-select
          v-model="form.supplierId"
          filterable
          size="small"
          :placeholder="t('pur.priceList.selectSupplierPlaceholder')"
          style="width: 100%"
          @change="onSupplierChange"
        >
          <el-option v-for="s in suppliers" :key="s.id" :label="`${s.supplierCode} ${s.supplierName}`" :value="s.id" />
        </el-select>
      </DocKvField>
      <DocKvField v-else :label="t('pur.priceList.applicableScope')" :readonly="readonly" locked :value="supplierDisplay" />

      <DocKvField :label="t('pur.priceList.priceListName')" :readonly="readonly" :value="form.name">
        <el-input v-model="form.name" size="small" :placeholder="t('pur.priceList.priceListNamePlaceholder')" />
      </DocKvField>

      <DocKvField :label="t('pur.priceList.colPriceType')" required :readonly="readonly" :value="priceTypeDisplay">
        <el-select v-model="form.priceType" size="small" style="width: 100%">
          <el-option v-for="opt in PRICE_TYPE_OPTIONS" :key="opt.value" :label="opt.label" :value="opt.value" />
        </el-select>
      </DocKvField>

      <DocKvField v-if="canViewPurPrice" :label="t('pur.common.fields.currency')" required :readonly="readonly" :value="currencyDisplay">
        <el-select v-model="form.currencyCode" size="small" style="width: 100%">
          <el-option v-for="c in currencies" :key="c.currencyCode" :label="`${c.currencyCode} ${c.currencyName}`" :value="c.currencyCode" />
        </el-select>
      </DocKvField>

      <DocKvField v-if="canViewPurPrice" :label="t('pur.priceList.taxIncludedMode')" :readonly="readonly" :value="t(form.taxIncluded ? 'pur.priceList.taxIncludedPricing' : 'pur.priceList.taxExcludedPricing')">
        <el-switch v-model="form.taxIncluded" :active-text="t('pur.priceList.taxIncludedPricing')" :inactive-text="t('pur.priceList.taxExcludedPricing')" />
      </DocKvField>

      <DocKvField :label="t('pur.priceList.defaultPriceListTag')" :readonly="readonly" :value="t(form.isDefault ? 'pur.priceList.defaultYes' : 'pur.priceList.defaultNo')">
        <el-switch v-model="form.isDefault" :active-text="t('pur.priceList.defaultYes')" :inactive-text="t('pur.priceList.defaultNo')" />
      </DocKvField>

      <DocKvField :label="t('pur.priceList.effectiveFrom')" required num :readonly="readonly" :value="form.effectiveFrom">
        <el-date-picker v-model="form.effectiveFrom" type="date" size="small" value-format="YYYY-MM-DD" style="width: 100%" />
      </DocKvField>

      <DocKvField :label="t('pur.priceList.effectiveTo')" num :readonly="readonly" :value="form.effectiveTo || t('pur.priceList.longTermValid')">
        <el-date-picker
          v-model="form.effectiveTo"
          type="date"
          clearable
          size="small"
          :placeholder="t('pur.priceList.effectiveToPlaceholder')"
          value-format="YYYY-MM-DD"
          style="width: 100%"
        />
      </DocKvField>

      <DocKvField :label="t('pur.common.fields.remark')" :span="canViewPurPrice ? 3 : 4" multiline :readonly="readonly" :value="form.remark">
        <el-input
          v-model="form.remark"
          type="textarea"
          size="small"
          :autosize="{ minRows: 1, maxRows: 4 }"
          :placeholder="t('pur.priceList.remarkPlaceholder')"
        />
      </DocKvField>
    </DocHeaderCard>

    <!-- ==================== 卡 2：明细与关联页签卡片 ==================== -->
    <DocBodyCard
      v-model="activeTab"
      :items-label="t('pur.priceList.itemsCardTitle')"
      :items-count="form.items.length"
      :extra-tabs="extraTabs"
      bill-type="pur_price_list"
      :bill-id="currentDetail?.id || ''"
      :bill-no="currentDetail?.billNo || ''"
      :readonly="readonly"
    >
      <template #toolbar>
        <div class="flex flex-wrap items-center gap-2">
          <el-button
            v-if="!readonly"
            v-perm="'pur:price_list:import'"
            size="small"
            :icon="Upload"
            @click="openItemImport"
          >
            {{ t('pur.priceList.importItemsBtn') }}
          </el-button>
          <el-button
            v-if="currentDetail?.id"
            v-perm="'pur:price_list:export'"
            size="small"
            :icon="Download"
            :loading="exporting"
            @click="handleExportItems"
          >
            {{ t('pur.priceList.actExportItems') }}
          </el-button>
          <el-button v-if="!readonly && canViewPurPrice" size="small" @click="calcBatchViaKit(form.taxIncluded)">
            {{ t('pur.priceList.recalcPricesBtn') }}
          </el-button>
        </div>

        <div class="ml-auto flex items-center gap-2">
          <el-button v-if="!readonly" size="small" class="!border-dashed" :icon="Plus" @click="addLine">
            {{ t('pur.priceList.addPriceLineBtn') }}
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
            <el-select
              v-if="!readonly"
              v-model="row.itemId"
              filterable
              size="small"
              :placeholder="t('pur.priceList.selectItemPlaceholder')"
              class="erp-cell-select w-full"
              @change="onItemChange(row)"
            >
              <el-option
                v-for="it in items"
                :key="it.id"
                :label="`${it.itemCode} ${it.itemName}${it.spec ? ' (' + it.spec + ')' : ''}`"
                :value="it.id"
              />
            </el-select>
            <div v-else class="min-w-0 py-0.5" :class="row.closed ? 'line-through text-slate-400' : ''">
              <div class="font-mono text-xs font-semibold leading-snug text-slate-900">
                {{ itemMap.get(row.itemId)?.itemCode || '—' }}
              </div>
              <div class="mt-0.5 line-clamp-2 text-xs leading-snug text-slate-500">
                {{ itemMap.get(row.itemId)?.itemName || '—' }}
                <span v-if="itemMap.get(row.itemId)?.spec">· {{ itemMap.get(row.itemId)?.spec }}</span>
              </div>
            </div>
          </template>
        </el-table-column>

        <el-table-column v-if="isColVisible('unit')" :label="t('pur.common.fields.unit')" width="60" align="center">
          <template #default="{ row }">
            <span class="text-slate-500">{{ itemMap.get(row.itemId)?.baseUnitName || '—' }}</span>
          </template>
        </el-table-column>

        <el-table-column :label="t('pur.priceList.colMinQtyGe')" width="104" align="right">
          <template #default="{ row }">
            <el-input v-if="!readonly" v-model="row.minQty" size="small" class="erp-cell-input is-num" />
            <span v-else class="erp-num">{{ formatQty(row.minQty) }}</span>
          </template>
        </el-table-column>

        <el-table-column v-if="readonly && isColVisible('changeStatus')" :label="t('pur.priceList.colLineStatusChange')" width="128" align="center">
          <template #default="{ row }">
            <div class="flex items-center justify-center gap-1">
              <span v-if="row.closed" class="erp-status-badge is-danger">{{ t('pur.priceList.changeTypeCancel') }}</span>
              <button
                v-if="row.changeStatus && row.changeStatus !== 'none'"
                type="button"
                class="erp-status-badge cursor-pointer"
                :class="changeBadgeClass(row.changeStatus)"
                @click="openLineChange(row)"
              >
                <i class="dot" />{{ changeTypeLabel(row.changeStatus) }}
                <span v-if="(row.changeCount || 0) > 1">({{ row.changeCount }})</span>
              </button>
              <span v-else-if="!row.closed" class="text-xs text-slate-400">{{ t('pur.priceList.lineActive') }}</span>
            </div>
          </template>
        </el-table-column>

        <el-table-column v-if="canViewPurPrice && isColVisible('refPurPrice')" :label="t('pur.priceList.colRefPurPrice')" width="124" align="right">
          <template #default="{ row }">
            <span class="erp-num text-slate-400">{{ refPriceText(row.itemId) }}</span>
          </template>
        </el-table-column>

        <el-table-column v-if="canViewPurPrice" :label="t('pur.common.fields.price')" width="112" align="right">
          <template #default="{ row }">
            <el-input
              v-if="!readonly && !form.taxIncluded"
              v-model="row.price"
              size="small"
              class="erp-cell-input is-num"
              @change="recalcSingleLine(row, false)"
            />
            <span v-else class="erp-num text-slate-800">{{ formatPrice(row.price) }}</span>
          </template>
        </el-table-column>

        <el-table-column v-if="canViewPurPrice && isColVisible('taxRate')" :label="t('pur.priceList.colTaxRate')" width="76" align="right">
          <template #default="{ row }">
            <el-input
              v-if="!readonly"
              v-model="row.taxRate"
              size="small"
              class="erp-cell-input is-num"
              @change="recalcSingleLine(row, form.taxIncluded)"
            />
            <span v-else class="erp-num text-slate-500">{{ row.taxRate }}%</span>
          </template>
        </el-table-column>

        <el-table-column v-if="canViewPurPrice" :label="t('pur.common.fields.priceWithTax')" width="112" align="right">
          <template #default="{ row }">
            <el-input
              v-if="!readonly && form.taxIncluded"
              v-model="row.priceWithTax"
              size="small"
              class="erp-cell-input is-num"
              @change="recalcSingleLine(row, true)"
            />
            <strong v-else class="erp-num font-semibold text-blue-600">{{ formatPrice(row.priceWithTax) }}</strong>
          </template>
        </el-table-column>

        <el-table-column v-if="isColVisible('leadTimeDays')" :label="t('pur.priceList.colLeadTimeDays')" width="88" align="center">
          <template #default="{ row }">
            <el-input-number v-if="!readonly" v-model="row.leadTimeDays" :min="0" :controls="false" size="small" class="w-16" />
            <span v-else class="erp-num">{{ row.leadTimeDays }} {{ t('pur.common.fields.daysUnit') }}</span>
          </template>
        </el-table-column>

        <el-table-column v-if="isColVisible('remark')" :label="t('pur.common.fields.remark')" min-width="120">
          <template #default="{ row }">
            <el-input v-if="!readonly" v-model="row.remark" size="small" class="erp-cell-input" />
            <span v-else class="text-slate-600">{{ row.remark || '—' }}</span>
          </template>
        </el-table-column>

        <el-table-column v-if="!readonly" :label="t('pur.common.fields.operation')" width="58" align="center" fixed="right">
          <template #default="{ $index }">
            <el-button
              link
              size="small"
              :icon="Delete"
              class="!text-slate-500 hover:!text-red-600"
              :disabled="form.items.length <= 1"
              @click="removeLine($index)"
            />
          </template>
        </el-table-column>
      </el-table>

      <template #footer-left>
        <span>{{ t('pur.priceList.footerActiveCount') }} <strong class="font-semibold text-slate-900">{{ lineSummary.activeCount }}</strong> {{ t('pur.priceList.footerLinesUnit') }}</span>
        <template v-if="lineSummary.closedCount > 0">
          <span class="text-slate-300">·</span>
          <span>{{ t('pur.priceList.footerClosedCount', { count: lineSummary.closedCount }) }}</span>
        </template>
      </template>

      <template #footer-right>
        <span class="erp-summary-item">
          {{ t('pur.priceList.taxIncludedMode') }}<strong>{{ t(form.taxIncluded ? 'pur.priceList.taxIncludedPricing' : 'pur.priceList.taxExcludedPricing') }}</strong>
        </span>
      </template>

      <template #tab-changes>
        <div class="mb-3 flex items-center justify-between text-xs text-slate-500">
          <span>{{ t('pur.priceList.relatedChangesTitle', { count: relatedChanges.length }) }}</span>
          <el-button
            v-if="currentDetail && canLaunchChangeOrReplace(currentDetail)"
            v-perm="'pur:price_change:add'"
            size="small"
            class="!border-dashed"
            :icon="Plus"
            @click="goPriceChange(currentDetail)"
          >
            {{ t('pur.priceList.launchNewChangeBtn') }}
          </el-button>
        </div>
        <div class="overflow-hidden rounded-[10px] border border-slate-200">
          <el-table v-loading="relatedChangesLoading" :data="relatedChanges" class="erp-bill-table" size="small" :empty-text="t('pur.priceList.noRelatedChanges')">
            <el-table-column :label="t('pur.priceList.changeBillNoCol')" width="185">
              <template #default="{ row }">
                <el-link
                  type="primary"
                  underline="never"
                  class="font-mono text-xs"
                  @click="router.push({ path: '/pur/price-change/edit', query: { id: row.id, mode: 'view' } })"
                >
                  {{ row.billNo }}
                </el-link>
                <el-tag size="small" type="warning" effect="plain" class="ml-1">{{ t('pur.priceList.changeSeqBadge', { seq: row.changeSeq }) }}</el-tag>
              </template>
            </el-table-column>
            <el-table-column :label="t('pur.priceList.changeDateCol')" width="110" align="center">
              <template #default="{ row }"><span class="erp-num">{{ formatDate(row.billDate) }}</span></template>
            </el-table-column>
            <el-table-column prop="itemCount" :label="t('pur.priceList.colItemCount')" width="65" align="center" />
            <el-table-column prop="changeReason" :label="t('pur.priceList.changeReasonCol')" min-width="160" show-overflow-tooltip />
            <el-table-column :label="t('pur.common.fields.status')" width="90" align="center">
              <template #default="{ row }">
                <el-tag :type="metaOf(DOC_STATUS_OPTIONS, row.docStatus).tagType" size="small">
                  {{ metaOf(DOC_STATUS_OPTIONS, row.docStatus).label }}
                </el-tag>
              </template>
            </el-table-column>
            <el-table-column :label="t('pur.priceList.effectiveTimeCol')" width="130">
              <template #default="{ row }"><span class="erp-num">{{ formatDate(row.approvedAt) }}</span></template>
            </el-table-column>
          </el-table>
        </div>
      </template>
    </DocBodyCard>

    <ImpExpDialog
      v-model="impVisible"
      provider-key="pur.price_list_item"
      :title="t('pur.priceList.importDialogTitle')"
      :tip="t('pur.priceList.importDialogTip')"
      :extra="impExtra"
      :show-dedup="false"
      @imported="loadDoc"
    >
      <template #options>
        <div class="flex items-center gap-3 rounded bg-gray-50 px-3 py-2 text-xs">
          <span class="font-medium text-gray-600">{{ t('pur.priceList.mergeModeLabel') }}</span>
          <el-radio-group v-model="impMergeMode" size="small">
            <el-radio value="upsert">{{ t('pur.priceList.mergeModeUpsert') }}</el-radio>
            <el-radio value="append">{{ t('pur.priceList.mergeModeAppend') }}</el-radio>
            <el-radio value="replace">{{ t('pur.priceList.mergeModeReplace') }}</el-radio>
          </el-radio-group>
        </div>
      </template>
    </ImpExpDialog>

    <LineChangeDrawer
      v-model="lineChangeVisible"
      src-type="pur_price_list"
      :src-line-id="lineChangeLineId"
      :item-label="lineChangeLabel"
    />
  </div>
</template>
