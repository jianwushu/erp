<script setup lang="ts">
/**
 * 采购价目变更单表单主体（新建 / 编辑 / 查看共用，风格 A+ 双卡布局）。
 */
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { ElMessage, ElMessageBox } from 'element-plus'
import { Plus } from '@element-plus/icons-vue'
import { hasPerm } from '@/kernel/directives/perm'
import {
  PRICE_SCOPE_OPTIONS,
  createPriceChange,
  formatDate,
  formatPrice,
  formatQty,
  getPriceChange,
  getPriceList,
  listPriceLists,
  listPurOrgOptions,
  metaOf,
  submitPriceChange,
  todayStr,
  toNumber,
  updatePriceChange,
  type PurPriceChange,
  type PurPriceChangeItem,
  type PurPriceList,
  type PurTaxRateOption,
} from '@/modules/erp/pur/api'
import { type MdmItem } from '@/modules/erp/mdm/api'
import {
  DocBodyCard,
  DocHeaderCard,
  DocKvField,
  TaxRateSelect,
  roundPrice,
  toDecimal,
  useFieldPerm,
} from '@/erp-kit'

interface EditableChangeLine {
  uid: string
  selected: boolean
  changeType: 'modify' | 'add' | 'cancel'
  priceListItemId: string
  itemId: string
  itemCode: string
  itemName: string
  spec: string
  unitId: string
  unitName: string
  minQty: string
  oldPrice: string
  newPrice: string
  oldTaxRate: string
  newTaxRate: string
  oldPriceWithTax: string
  newPriceWithTax: string
  oldLeadTimeDays: number
  newLeadTimeDays: number
  remark: string
}

const props = withDefaults(
  defineProps<{
    docId?: string
    readonly?: boolean
    prefillPriceListId?: string
  }>(),
  {
    docId: '',
    readonly: false,
    prefillPriceListId: '',
  },
)

const emit = defineEmits<{
  (e: 'saved', doc: PurPriceChange): void
  (e: 'loaded', doc: PurPriceChange | null): void
  (e: 'loading', v: boolean): void
  (e: 'dirtyChange', dirty: boolean): void
}>()

const { t } = useI18n()
const { canViewPurPrice } = useFieldPerm()

const loading = ref(false)
const saving = ref(false)
const activeTab = ref('items')

const items = ref<MdmItem[]>([])
const taxRates = ref<PurTaxRateOption[]>([])
const approvedPriceLists = ref<PurPriceList[]>([])
const currentDetail = ref<PurPriceChange | null>(null)
const selectedPriceList = ref<PurPriceList | null>(null)
const onlySelected = ref(false)

const itemMap = computed(() => {
  const m = new Map<string, MdmItem>()
  for (const it of items.value) m.set(it.id, it)
  return m
})

let uidCounter = 0
function nextUid(): string {
  uidCounter += 1
  return `pc_line_${uidCounter}`
}

const form = reactive({
  billNo: '',
  priceListId: '',
  priceListBillNo: '',
  priceListName: '',
  scope: 'supplier',
  supplierName: '',
  priceType: 'purchase',
  currencyCode: 'CNY',
  taxIncluded: true,
  billDate: todayStr(),
  changeReason: '',
  remark: '',
  items: [] as EditableChangeLine[],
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

const displayLines = computed(() => {
  if (props.readonly || !onlySelected.value) return form.items
  return form.items.filter((l) => l.selected)
})

const selectedCount = computed(() => form.items.filter((l) => l.selected).length)

const scopeSummaryDisplay = computed(() => {
  const scopeLabel = metaOf(PRICE_SCOPE_OPTIONS, form.scope).label
  const base = `${scopeLabel} / ${form.supplierName || '—'}`
  if (!canViewPurPrice.value) return base
  return `${base} / ${form.currencyCode} (${t(form.taxIncluded ? 'pur.common.fields.taxIncluded' : 'pur.common.fields.taxExcluded')})`
})

const changeCounts = computed(() => {
  const active = props.readonly ? form.items : form.items.filter((l) => l.selected)
  return {
    modCnt: active.filter((l) => l.changeType === 'modify').length,
    addCnt: active.filter((l) => l.changeType === 'add').length,
    cancelCnt: active.filter((l) => l.changeType === 'cancel').length,
  }
})

function recalcNewPrice(line: EditableChangeLine, fromTaxIncluded: boolean) {
  line.selected = true
  const tr = toDecimal(line.newTaxRate || '0')
  const factor = toDecimal(1).add(tr.div(100))
  if (fromTaxIncluded) {
    const pwt = roundPrice(toDecimal(line.newPriceWithTax || '0'))
    line.newPriceWithTax = pwt.toString()
    line.newPrice = roundPrice(pwt.div(factor)).toString()
  } else {
    const p = roundPrice(toDecimal(line.newPrice || '0'))
    line.newPrice = p.toString()
    line.newPriceWithTax = roundPrice(p.mul(factor)).toString()
  }
}

function refPriceText(itemId: string): string {
  const it = itemMap.value.get(itemId)
  if (!it || it.refPurPrice === null || it.refPurPrice === undefined || it.refPurPrice === '') return '—'
  return formatPrice(it.refPurPrice)
}

function typeLabel(type: string): string {
  if (type === 'add') return t('pur.priceChange.typeAdd')
  if (type === 'cancel') return t('pur.priceChange.typeCancel')
  return t('pur.priceChange.typeModify')
}

function typeBadgeClass(t: string): string {
  if (t === 'add') return 'is-partial'
  if (t === 'cancel') return 'is-danger'
  return 'is-warning'
}

function onChangeTypeSwitch(line: EditableChangeLine) {
  line.selected = true
  if (line.changeType === 'cancel') {
    line.newPrice = line.oldPrice
    line.newPriceWithTax = line.oldPriceWithTax
    line.newTaxRate = line.oldTaxRate
    line.newLeadTimeDays = line.oldLeadTimeDays
  }
}

function onAddLineItemChange(line: EditableChangeLine) {
  line.selected = true
  const it = itemMap.value.get(line.itemId)
  if (!it) return
  line.itemCode = it.itemCode
  line.itemName = it.itemName
  line.spec = it.spec || ''
  line.unitId = it.baseUnitId || ''
  line.unitName = it.baseUnitName || ''
  if (!line.newLeadTimeDays && it.leadTimeDays) line.newLeadTimeDays = it.leadTimeDays
}

function addNewPriceLine() {
  if (!form.priceListId) {
    ElMessage.warning(t('pur.priceChange.selectPriceListFirst'))
    return
  }
  form.items.push({
    uid: nextUid(),
    selected: true,
    changeType: 'add',
    priceListItemId: '',
    itemId: '',
    itemCode: '',
    itemName: '',
    spec: '',
    unitId: '',
    unitName: '',
    minQty: '1',
    oldPrice: '0',
    newPrice: '0',
    oldTaxRate: '13',
    newTaxRate: '13',
    oldPriceWithTax: '0',
    newPriceWithTax: '0',
    oldLeadTimeDays: 7,
    newLeadTimeDays: 7,
    remark: '',
  })
}

function toEditableFromExistingItem(it: PurPriceChangeItem): EditableChangeLine {
  const itemMeta = itemMap.value.get(it.itemId)
  return {
    uid: nextUid(),
    selected: true,
    changeType: (it.changeType as 'modify' | 'add' | 'cancel') || 'modify',
    priceListItemId: it.priceListItemId || '',
    itemId: it.itemId,
    itemCode: it.itemCode || itemMeta?.itemCode || '',
    itemName: it.itemName || itemMeta?.itemName || '',
    spec: it.spec || itemMeta?.spec || '',
    unitId: it.unitId || itemMeta?.baseUnitId || '',
    unitName: it.unitName || itemMeta?.baseUnitName || '',
    minQty: String(it.minQty ?? '1'),
    oldPrice: it.oldPrice !== null && it.oldPrice !== undefined ? String(it.oldPrice) : '0',
    newPrice: it.newPrice !== null && it.newPrice !== undefined ? String(it.newPrice) : '0',
    oldTaxRate: String(it.oldTaxRate ?? '0'),
    newTaxRate: String(it.newTaxRate ?? '0'),
    oldPriceWithTax:
      it.oldPriceWithTax !== null && it.oldPriceWithTax !== undefined ? String(it.oldPriceWithTax) : '0',
    newPriceWithTax:
      it.newPriceWithTax !== null && it.newPriceWithTax !== undefined ? String(it.newPriceWithTax) : '0',
    oldLeadTimeDays: it.oldLeadTimeDays ?? 0,
    newLeadTimeDays: it.newLeadTimeDays ?? 0,
    remark: it.remark || '',
  }
}

async function onSelectPriceList(plId: string, existingChanges?: PurPriceChangeItem[]) {
  form.priceListId = plId
  if (!plId) {
    selectedPriceList.value = null
    form.items = []
    return
  }
  const pl = await getPriceList(plId)
  selectedPriceList.value = pl
  form.priceListBillNo = pl.billNo
  form.priceListName = pl.name || ''
  form.scope = pl.scope || 'supplier'
  form.supplierName = pl.scope === 'general' ? t('pur.priceList.allSuppliersGeneral') : pl.supplierName || ''
  form.priceType = pl.priceType || 'purchase'
  form.currencyCode = pl.currencyCode || 'CNY'
  form.taxIncluded = Boolean(pl.taxIncluded)

  const existingByLineId = new Map<string, PurPriceChangeItem>()
  const addedItems: PurPriceChangeItem[] = []
  for (const ch of existingChanges || []) {
    if (ch.changeType === 'add' || !ch.priceListItemId) addedItems.push(ch)
    else existingByLineId.set(ch.priceListItemId, ch)
  }

  const plLines = (pl.items || []).filter((it) => !it.closed)
  const merged: EditableChangeLine[] = plLines.map((it) => {
    const itMeta = itemMap.value.get(it.itemId)
    const savedCh = it.id ? existingByLineId.get(it.id) : undefined
    if (savedCh) return toEditableFromExistingItem(savedCh)
    const p = it.price !== null && it.price !== undefined ? String(it.price) : '0'
    const pwt = it.priceWithTax !== null && it.priceWithTax !== undefined ? String(it.priceWithTax) : '0'
    const tr = String(it.taxRate ?? '13')
    const lt = it.leadTimeDays ?? 7
    return {
      uid: nextUid(),
      selected: false,
      changeType: 'modify',
      priceListItemId: it.id || '',
      itemId: it.itemId,
      itemCode: it.itemCode || itMeta?.itemCode || '',
      itemName: it.itemName || itMeta?.itemName || '',
      spec: it.spec || itMeta?.spec || '',
      unitId: it.unitId || itMeta?.baseUnitId || '',
      unitName: it.unitName || itMeta?.baseUnitName || '',
      minQty: String(it.minQty ?? '1'),
      oldPrice: p,
      newPrice: p,
      oldTaxRate: tr,
      newTaxRate: tr,
      oldPriceWithTax: pwt,
      newPriceWithTax: pwt,
      oldLeadTimeDays: lt,
      newLeadTimeDays: lt,
      remark: '',
    }
  })
  for (const ad of addedItems) merged.push(toEditableFromExistingItem(ad))
  form.items = merged
}

function resetForm() {
  currentDetail.value = null
  selectedPriceList.value = null
  onlySelected.value = false
  activeTab.value = 'items'
  form.billNo = ''
  form.priceListId = ''
  form.priceListBillNo = ''
  form.priceListName = ''
  form.scope = 'supplier'
  form.supplierName = ''
  form.priceType = 'purchase'
  form.currencyCode = 'CNY'
  form.taxIncluded = true
  form.billDate = todayStr()
  form.changeReason = ''
  form.remark = ''
  form.items = []
}

function applyDetailView(d: PurPriceChange) {
  currentDetail.value = d
  form.billNo = d.billNo
  form.priceListId = d.priceListId
  form.priceListBillNo = d.priceListBillNo
  form.priceListName = d.priceListName || ''
  form.scope = d.scope || 'supplier'
  form.supplierName = d.scope === 'general' ? t('pur.priceList.allSuppliersGeneral') : d.supplierName || ''
  form.priceType = d.priceType || 'purchase'
  form.currencyCode = d.currencyCode || 'CNY'
  form.taxIncluded = Boolean(d.taxIncluded)
  form.billDate = formatDate(d.billDate) === '-' ? todayStr() : formatDate(d.billDate)
  form.changeReason = d.changeReason || ''
  form.remark = d.remark || ''
  form.items = (d.items || []).map(toEditableFromExistingItem)
}

async function loadMaster() {
  const [orgRes, plRes] = await Promise.all([
    listPurOrgOptions(['items', 'taxRates']).catch(() => ({ items: [], taxRates: [] as PurTaxRateOption[] })),
    hasPerm('pur:price_list:list')
      ? listPriceLists({ docStatus: 'approved', pageSize: 200 }).catch(() => ({ list: [] as PurPriceList[] }))
      : Promise.resolve({ list: [] as PurPriceList[] }),
  ])
  items.value = (orgRes?.items || []) as unknown as MdmItem[]
  taxRates.value = orgRes?.taxRates || []
  approvedPriceLists.value = (plRes.list || []).filter((p: PurPriceList) => !p.closed)
}

async function loadDoc() {
  loading.value = true
  emit('loading', true)
  onlySelected.value = false
  try {
    if (props.docId) {
      const d = await getPriceChange(props.docId)
      applyDetailView(d)
      if (!props.readonly) await onSelectPriceList(d.priceListId, d.items || [])
      emit('loaded', d)
    } else {
      resetForm()
      if (props.prefillPriceListId) await onSelectPriceList(props.prefillPriceListId)
      emit('loaded', null)
    }
    initialSnapshot = snapshot()
    emit('dirtyChange', false)
  } finally {
    loading.value = false
    emit('loading', false)
  }
}

async function save(): Promise<PurPriceChange | null> {
  if (!form.priceListId) {
    ElMessage.warning(t('pur.priceChange.selectApprovedPriceListRequired'))
    return null
  }
  if (!form.changeReason.trim()) {
    ElMessage.warning(t('pur.priceChange.changeReasonRequired'))
    return null
  }
  const chosen = form.items.filter((l) => l.selected)
  if (!chosen.length) {
    ElMessage.warning(t('pur.priceChange.selectAtLeastOneLine'))
    return null
  }
  for (let i = 0; i < chosen.length; i++) {
    const l = chosen[i]
    if (!l.itemId) {
      ElMessage.warning(t('pur.priceChange.lineItemRequired', { row: i + 1 }))
      return null
    }
    if (toNumber(l.minQty) <= 0) {
      ElMessage.warning(t('pur.priceChange.lineMinQtyInvalid', { row: i + 1 }))
      return null
    }
    if (l.changeType !== 'cancel' && toNumber(l.newPrice) <= 0 && toNumber(l.newPriceWithTax) <= 0) {
      ElMessage.warning(t('pur.priceChange.lineNewPriceInvalid', { row: i + 1 }))
      return null
    }
  }

  saving.value = true
  try {
    const payload = {
      priceListId: form.priceListId,
      billDate: form.billDate ? `${form.billDate}T00:00:00Z` : undefined,
      changeReason: form.changeReason.trim(),
      remark: form.remark.trim(),
      items: chosen.map((l) => ({
        changeType: l.changeType,
        priceListItemId: l.changeType === 'add' ? null : l.priceListItemId || null,
        itemId: l.itemId,
        unitId: l.unitId || itemMap.value.get(l.itemId)?.baseUnitId || '',
        minQty: l.minQty || '1',
        newPrice: l.newPrice || '0',
        newPriceWithTax: l.newPriceWithTax || '0',
        newTaxRate: l.newTaxRate || '0',
        newLeadTimeDays: Number(l.newLeadTimeDays || 0),
        remark: l.remark.trim(),
      })),
    }

    const saved = props.docId
      ? await updatePriceChange(props.docId, payload)
      : await createPriceChange(payload)
    ElMessage.success(t(props.docId ? 'pur.priceChange.updateSuccess' : 'pur.priceChange.createSuccess'))
    applyDetailView(saved)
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
    await ElMessageBox.confirm(t('pur.priceChange.submitConfirm', { billNo: saved.billNo }), t('pur.common.messages.submitConfirmTitle'), {
      type: 'info',
    })
    const updated = await submitPriceChange(saved.id)
    ElMessage.success(t('pur.priceList.submittedSuccess'))
    applyDetailView(updated)
    initialSnapshot = snapshot()
    emit('dirtyChange', false)
    emit('loaded', updated)
    emit('saved', updated)
    return true
  }
  if (!currentDetail.value) return false
  await ElMessageBox.confirm(t('pur.priceChange.submitConfirm', { billNo: currentDetail.value.billNo }), t('pur.common.messages.submitConfirmTitle'), {
    type: 'info',
  })
  const saved = await save()
  if (!saved) return false
  const updated = await submitPriceChange(saved.id)
  ElMessage.success(t('pur.priceList.submittedSuccess'))
  applyDetailView(updated)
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
  () => [props.docId, props.readonly, props.prefillPriceListId],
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
    <DocHeaderCard :audit-doc="currentDetail">
      <DocKvField
        :label="t('pur.priceChange.colPriceList')"
        required
        :readonly="readonly"
        :value="`${form.priceListBillNo}${form.priceListName ? ' ' + form.priceListName : ''}`"
      >
        <el-select
          v-model="form.priceListId"
          filterable
          size="small"
          :disabled="Boolean(docId)"
          :placeholder="t('pur.priceChange.selectApprovedPriceListPlaceholder')"
          style="width: 100%"
          @change="(v: string) => onSelectPriceList(v)"
        >
          <el-option
            v-for="pl in approvedPriceLists"
            :key="pl.id"
            :label="`${pl.billNo} | ${pl.scope === 'general' ? t('pur.priceList.scopeGeneral') : pl.supplierName || ''} | ${pl.name || ''}`"
            :value="pl.id"
          />
        </el-select>
      </DocKvField>

      <DocKvField :label="t('pur.priceChange.colScopeSupplier')" :readonly="readonly" locked :value="scopeSummaryDisplay" />

      <DocKvField :label="t('pur.priceChange.colBillDate')" required num :readonly="readonly" :value="form.billDate">
        <el-date-picker v-model="form.billDate" type="date" size="small" value-format="YYYY-MM-DD" style="width: 100%" />
      </DocKvField>

      <DocKvField :label="t('pur.priceChange.changeReasonLabel')" required :span="2" :readonly="readonly" :value="form.changeReason">
        <el-input v-model="form.changeReason" size="small" :placeholder="t('pur.priceChange.changeReasonPlaceholder')" />
      </DocKvField>

      <DocKvField :label="t('pur.common.fields.remark')" :span="2" multiline :readonly="readonly" :value="form.remark">
        <el-input
          v-model="form.remark"
          type="textarea"
          size="small"
          :autosize="{ minRows: 1, maxRows: 4 }"
          :placeholder="t('pur.priceChange.remarkPlaceholder')"
        />
      </DocKvField>
    </DocHeaderCard>

    <!-- ==================== 卡 2：明细与关联页签卡片 ==================== -->
    <DocBodyCard
      v-model="activeTab"
      :items-label="t('pur.priceChange.itemsCardTitle')"
      :items-count="displayLines.length"
      bill-type="pur_price_change"
      :bill-id="currentDetail?.id || ''"
      :bill-no="currentDetail?.billNo || ''"
      :readonly="readonly"
    >
      <template #toolbar>
        <div class="flex flex-wrap items-center gap-3">
          <el-checkbox v-if="!readonly" v-model="onlySelected">{{ t('pur.priceChange.onlySelectedCheckbox', { count: selectedCount }) }}</el-checkbox>
          <span class="text-xs text-slate-500">
            {{ t('pur.priceChange.autoSelectTip') }}
          </span>
        </div>

        <div class="ml-auto">
          <el-button v-if="!readonly" size="small" class="!border-dashed" :icon="Plus" @click="addNewPriceLine">
            {{ t('pur.priceChange.addNewLineBtn') }}
          </el-button>
        </div>
      </template>

      <el-table :data="displayLines" class="erp-bill-table" :max-height="520" size="small" style="width: 100%">
        <el-table-column v-if="!readonly" :label="t('pur.priceChange.colSelect')" width="46" fixed="left" align="center">
          <template #default="{ row }">
            <el-checkbox v-model="row.selected" />
          </template>
        </el-table-column>

        <el-table-column :label="t('pur.priceChange.colChangeType')" width="104" fixed="left" align="center">
          <template #default="{ row }">
            <el-select
              v-if="!readonly && row.changeType !== 'add'"
              v-model="row.changeType"
              size="small"
              class="erp-cell-select"
              @change="onChangeTypeSwitch(row)"
            >
              <el-option :label="t('pur.priceChange.typeModify')" value="modify" />
              <el-option :label="t('pur.priceChange.typeCancel')" value="cancel" />
            </el-select>
            <span v-else class="erp-status-badge" :class="typeBadgeClass(row.changeType)">
              <i class="dot" />{{ typeLabel(row.changeType) }}
            </span>
          </template>
        </el-table-column>

        <el-table-column :label="t('pur.common.fields.item')" min-width="230" fixed="left">
          <template #default="{ row }">
            <el-select
              v-if="!readonly && row.changeType === 'add'"
              v-model="row.itemId"
              filterable
              size="small"
              :placeholder="t('pur.priceList.selectItemPlaceholder')"
              class="erp-cell-select w-full"
              @change="onAddLineItemChange(row)"
            >
              <el-option
                v-for="it in items"
                :key="it.id"
                :label="`${it.itemCode} ${it.itemName}${it.spec ? ' (' + it.spec + ')' : ''}`"
                :value="it.id"
              />
            </el-select>
            <div v-else class="min-w-0 py-0.5">
              <div class="font-mono text-xs font-semibold leading-snug text-slate-900">{{ row.itemCode || '—' }}</div>
              <div class="mt-0.5 line-clamp-2 text-xs leading-snug text-slate-500">
                {{ row.itemName || '—' }}
                <span v-if="row.spec">· {{ row.spec }}</span>
              </div>
            </div>
          </template>
        </el-table-column>

        <el-table-column :label="t('pur.common.fields.unit')" width="60" align="center">
          <template #default="{ row }"><span class="text-slate-500">{{ row.unitName || '—' }}</span></template>
        </el-table-column>

        <el-table-column :label="t('pur.priceList.colMinQty')" width="90" align="right">
          <template #default="{ row }">
            <el-input
              v-if="!readonly && row.changeType === 'add'"
              v-model="row.minQty"
              size="small"
              class="erp-cell-input is-num"
              @change="row.selected = true"
            />
            <span v-else class="erp-num">{{ formatQty(row.minQty) }}</span>
          </template>
        </el-table-column>

        <el-table-column v-if="canViewPurPrice" :label="t('pur.priceChange.colRefPurPrice')" width="112" align="right">
          <template #default="{ row }"><span class="erp-num text-slate-400">{{ refPriceText(row.itemId) }}</span></template>
        </el-table-column>

        <el-table-column v-if="canViewPurPrice" :label="t('pur.priceChange.colOldPrice')" width="104" align="right">
          <template #default="{ row }">
            <span class="erp-num text-slate-400">{{ row.changeType === 'add' ? '—' : formatPrice(row.oldPrice) }}</span>
          </template>
        </el-table-column>

        <el-table-column v-if="canViewPurPrice" :label="t('pur.priceChange.colNewPrice')" width="114" align="right">
          <template #default="{ row }">
            <el-input
              v-if="!readonly && !form.taxIncluded"
              v-model="row.newPrice"
              size="small"
              class="erp-cell-input is-num"
              :disabled="row.changeType === 'cancel'"
              @change="recalcNewPrice(row, false)"
            />
            <span v-else class="erp-num text-slate-800">{{ row.changeType === 'cancel' ? '—' : formatPrice(row.newPrice) }}</span>
          </template>
        </el-table-column>

        <el-table-column v-if="canViewPurPrice" :label="t('pur.priceList.colTaxRate')" width="92" align="right">
          <template #default="{ row }">
            <TaxRateSelect
              v-if="!readonly"
              v-model="row.newTaxRate"
              :options="taxRates"
              :disabled="row.changeType === 'cancel'"
              @change="recalcNewPrice(row, form.taxIncluded)"
            />
            <span v-else class="erp-num text-slate-500">{{ row.newTaxRate }}%</span>
          </template>
        </el-table-column>

        <el-table-column v-if="canViewPurPrice" :label="t('pur.priceChange.colOldPriceWithTax')" width="104" align="right">
          <template #default="{ row }">
            <span class="erp-num text-slate-400">{{ row.changeType === 'add' ? '—' : formatPrice(row.oldPriceWithTax) }}</span>
          </template>
        </el-table-column>

        <el-table-column v-if="canViewPurPrice" :label="t('pur.priceChange.colNewPriceWithTax')" width="114" align="right">
          <template #default="{ row }">
            <el-input
              v-if="!readonly && form.taxIncluded"
              v-model="row.newPriceWithTax"
              size="small"
              class="erp-cell-input is-num"
              :disabled="row.changeType === 'cancel'"
              @change="recalcNewPrice(row, true)"
            />
            <strong v-else class="erp-num font-semibold text-blue-600">{{ row.changeType === 'cancel' ? '—' : formatPrice(row.newPriceWithTax) }}</strong>
          </template>
        </el-table-column>

        <el-table-column :label="t('pur.priceChange.colLeadTimeChange')" width="118" align="center">
          <template #default="{ row }">
            <el-input-number
              v-if="!readonly"
              v-model="row.newLeadTimeDays"
              :min="0"
              :controls="false"
              size="small"
              :disabled="row.changeType === 'cancel'"
              class="w-16"
              @change="row.selected = true"
            />
            <span v-else class="erp-num">
              {{ row.changeType === 'add' ? `${row.newLeadTimeDays} ${t('pur.common.fields.daysUnit')}` : `${row.oldLeadTimeDays} → ${row.newLeadTimeDays} ${t('pur.common.fields.daysUnit')}` }}
            </span>
          </template>
        </el-table-column>

        <el-table-column :label="t('pur.priceChange.colLineRemark')" min-width="120">
          <template #default="{ row }">
            <el-input v-if="!readonly" v-model="row.remark" size="small" class="erp-cell-input" @change="row.selected = true" />
            <span v-else class="text-slate-600">{{ row.remark || '—' }}</span>
          </template>
        </el-table-column>
      </el-table>

      <template #footer-left>
        <span>{{ t('pur.priceChange.footerTotalPrefix') }} <strong class="font-semibold text-slate-900">{{ displayLines.length }}</strong> {{ t('pur.priceChange.footerTotalSuffix') }}</span>
      </template>

      <template #footer-right>
        <span class="erp-summary-item">{{ t('pur.priceChange.typeModify') }}<strong>{{ changeCounts.modCnt }}</strong></span>
        <span class="erp-summary-item">{{ t('pur.priceChange.typeAdd') }}<strong>{{ changeCounts.addCnt }}</strong></span>
        <span class="erp-summary-item">{{ t('pur.priceChange.typeCancel') }}<strong>{{ changeCounts.cancelCnt }}</strong></span>
      </template>
    </DocBodyCard>
  </div>
</template>
