<script setup lang="ts">
import { computed, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { ElMessage, ElMessageBox } from 'element-plus'
import { hasPerm } from '@/kernel/directives/perm'
import {
  QUOTE_STATUS_OPTIONS,
  addDaysStr,
  confirmQuote,
  createQuote,
  formatDate,
  formatMoney,
  formatPrice,
  formatQty,
  getQuote,
  metaOf,
  rejectQuote,
  todayStr,
  updateQuote,
  type PurCurrencyOption,
  type PurQuote,
  type PurRFQ,
  type PurSupplierOption,
  type PurTaxRateOption,
} from '@/modules/erp/pur/api'
import type { MdmItem } from '@/modules/erp/mdm/api'
import { ERP_FIELD_PERMS, TaxModeSwitch, TaxRateSelect, calcDocPricing, roundPrice, syncPricesOnTaxModeChange, toDecimal, useFieldPerm } from '@/erp-kit'

interface EditableQuoteLine {
  rfqItemId?: string | null
  itemId: string
  unitId: string
  qty: string
  minQty: string
  targetPrice?: string | number | null
  price: string
  taxRate: string
  priceWithTax: string
  leadTimeDays: number
  isWinner?: boolean
  remark: string
}

const props = defineProps<{
  modelValue: boolean
  rfq: PurRFQ | null
  initialSupplierId?: string
  quoteId?: string
  items: MdmItem[]
  suppliers: PurSupplierOption[]
  currencies: PurCurrencyOption[]
  taxRates: PurTaxRateOption[]
}>()

const emit = defineEmits<{
  (e: 'update:modelValue', v: boolean): void
  (e: 'saved', rfqId: string): void
  (e: 'go-compare', rfqId: string): void
}>()

const { t } = useI18n()
const { canViewPurPrice } = useFieldPerm()

const visible = computed({
  get: () => props.modelValue,
  set: (v: boolean) => emit('update:modelValue', v),
})

const loading = ref(false)
const saving = ref(false)
const editingQuoteId = ref('')
const currentQuote = ref<PurQuote | null>(null)
const readonlyMode = ref(false)

const itemMap = computed(() => {
  const m = new Map<string, MdmItem>()
  for (const it of props.items) m.set(it.id, it)
  return m
})

const supplierMap = computed(() => {
  const m = new Map<string, PurSupplierOption>()
  for (const s of props.suppliers) m.set(s.id, s)
  return m
})

const defaultTaxRate = computed(() => {
  const d = props.taxRates.find((t) => t.isDefault)
  return d ? String(d.rate) : '13'
})

// 该询价单下受邀但尚未有已确认报价的供应商列表
const pendingInvitedSuppliers = computed(() => {
  const sups = props.rfq?.suppliers || []
  return sups.filter((s) => s.inviteStatus !== 'quoted' && !s.quoteId)
})

// 排除当前正在录入的供应商后，还有哪些待报价受邀供应商
const nextPendingSupplier = computed(() => {
  return pendingInvitedSuppliers.value.find((s) => s.supplierId !== form.supplierId) || null
})

// 已经录入过报价单的供应商集合（避免重复选择）
const quotedSupplierIds = computed(() => {
  const set = new Set<string>()
  for (const s of props.rfq?.suppliers || []) {
    if (s.quoteId && s.quoteId !== editingQuoteId.value) {
      set.add(s.supplierId)
    }
  }
  return set
})

const rfqLocked = computed(() => {
  return Boolean(props.rfq?.closed || props.rfq?.rfqStatus === 'awarded')
})

const form = reactive({
  billNo: '',
  supplierId: '',
  quoteDate: todayStr(),
  validFrom: todayStr(),
  validTo: addDaysStr(30),
  currencyCode: 'CNY',
  exchangeRate: '1',
  taxIncluded: true,
  remark: '',
  items: [] as EditableQuoteLine[],
})

function tierGroupKey(li: EditableQuoteLine): string {
  return li.rfqItemId ? `rfq:${li.rfqItemId}` : `item:${li.itemId}|${li.unitId}`
}

function isTierSubRow(index: number): boolean {
  const cur = form.items[index]
  if (!cur?.itemId) return false
  const gk = tierGroupKey(cur)
  for (let i = 0; i < index; i++) {
    if (form.items[i].itemId && tierGroupKey(form.items[i]) === gk) return true
  }
  return false
}

function canDeleteRow(index: number): boolean {
  const cur = form.items[index]
  if (!cur) return false
  const gk = tierGroupKey(cur)
  return form.items.filter((x) => tierGroupKey(x) === gk).length > 1
}

function addTierAfter(index: number) {
  const cur = form.items[index]
  if (!cur) return
  const gk = tierGroupKey(cur)
  let maxMin = 0
  let lastIdx = index
  form.items.forEach((x, idx) => {
    if (tierGroupKey(x) === gk) {
      const m = Number(x.minQty || 0)
      if (m > maxMin) maxMin = m
      lastIdx = idx
    }
  })
  const nextMin = maxMin <= 1 ? '100' : String(Math.round(maxMin * 2))
  form.items.splice(lastIdx + 1, 0, {
    ...cur,
    minQty: nextMin,
    isWinner: false,
  })
}

// 按同一物料命中当前数量的最优阶梯汇总金额（避免多档阶梯重复累加）
const totalAmountWithTax = computed(() => {
  const groups = new Map<string, EditableQuoteLine[]>()
  for (const li of form.items) {
    if (!li.itemId) continue
    const gk = tierGroupKey(li)
    const arr = groups.get(gk) || []
    arr.push(li)
    groups.set(gk, arr)
  }
  let sum = toDecimal(0)
  for (const tiers of groups.values()) {
    let chosen = tiers[0]
    let hasMatched = false
    for (const t of tiers) {
      const mq = Number(t.minQty || 1)
      const q = Number(t.qty || 1)
      if (mq <= q) {
        if (!hasMatched || mq > Number(chosen.minQty || 1)) {
          chosen = t
          hasMatched = true
        }
      } else if (!hasMatched && mq < Number(chosen.minQty || 1)) {
        chosen = t
      }
    }
    sum = sum.add(toDecimal(chosen.qty || '0').mul(toDecimal(chosen.priceWithTax || '0')))
  }
  return sum.toFixed(2)
})

const drawerTitle = computed(() => {
  if (editingQuoteId.value && form.billNo) {
    return t(readonlyMode.value ? 'pur.quickQuote.viewTitle' : 'pur.quickQuote.editTitle', { billNo: form.billNo })
  }
  return t('pur.quickQuote.createTitle', { billNo: props.rfq?.billNo || '' })
})

const linePricing = computed(() =>
  calcDocPricing({
    taxIncluded: form.taxIncluded,
    lines: form.items.map((l) => ({
      qty: l.qty || '0',
      price: l.price || '0',
      priceWithTax: l.priceWithTax || '0',
      taxRate: l.taxRate || '0',
    })),
  }),
)

function onTaxModeChange(_next: boolean, prev: boolean) {
  syncPricesOnTaxModeChange(form.items, prev)
}

function recalcLine(line: EditableQuoteLine, fromTaxIncluded: boolean) {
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

function initCreateForSupplier(supplierId?: string) {
  editingQuoteId.value = ''
  currentQuote.value = null
  readonlyMode.value = false
  form.billNo = ''
  form.supplierId = supplierId || pendingInvitedSuppliers.value[0]?.supplierId || ''
  form.quoteDate = todayStr()
  form.validFrom = todayStr()
  form.validTo = addDaysStr(30)
  form.currencyCode = props.rfq?.currencyCode || 'CNY'
  form.exchangeRate = '1'
  form.taxIncluded = props.rfq?.taxIncluded ?? true
  form.remark = ''
  form.items = (props.rfq?.items || []).map((it) => ({
    rfqItemId: it.id || null,
    itemId: it.itemId,
    unitId: it.unitId || itemMap.value.get(it.itemId)?.baseUnitId || '',
    qty: String(it.qty ?? '1'),
    minQty: '1',
    targetPrice: it.targetPrice,
    price: '0',
    taxRate: defaultTaxRate.value,
    priceWithTax: '0',
    leadTimeDays: itemMap.value.get(it.itemId)?.leadTimeDays || 7,
    remark: it.remark || '',
  }))
}

async function loadExistingQuote(id: string) {
  loading.value = true
  try {
    const d = await getQuote(id)
    currentQuote.value = d
    editingQuoteId.value = d.id
    readonlyMode.value = !(d.quoteStatus === 'draft' || d.quoteStatus === 'rejected') || rfqLocked.value
    form.billNo = d.billNo
    form.supplierId = d.supplierId
    form.quoteDate = formatDate(d.quoteDate) === '-' ? todayStr() : formatDate(d.quoteDate)
    form.validFrom = formatDate(d.validFrom) === '-' ? todayStr() : formatDate(d.validFrom)
    form.validTo = d.validTo ? formatDate(d.validTo) : ''
    form.currencyCode = d.currencyCode || 'CNY'
    form.exchangeRate = String(d.exchangeRate ?? '1')
    form.taxIncluded = Boolean(d.taxIncluded)
    form.remark = d.remark || ''

    const targetMap = new Map<string, string | number | null | undefined>()
    for (const ri of props.rfq?.items || []) {
      if (ri.id) targetMap.set(ri.id, ri.targetPrice)
    }
    form.items = (d.items || []).map((it) => ({
      rfqItemId: it.rfqItemId,
      itemId: it.itemId,
      unitId: it.unitId || '',
      qty: String(it.qty ?? '1'),
      minQty: String(it.minQty ?? '1'),
      targetPrice: it.rfqItemId ? targetMap.get(it.rfqItemId) : null,
      price: it.price != null ? String(it.price) : '0',
      taxRate: String(it.taxRate ?? defaultTaxRate.value),
      priceWithTax: it.priceWithTax != null ? String(it.priceWithTax) : '0',
      leadTimeDays: it.leadTimeDays ?? 7,
      isWinner: it.isWinner,
      remark: it.remark || '',
    }))
  } finally {
    loading.value = false
  }
}

watch(
  () => [props.modelValue, props.quoteId, props.initialSupplierId, props.rfq?.id],
  async ([open]) => {
    if (!open || !props.rfq) return
    if (props.quoteId) {
      await loadExistingQuote(props.quoteId)
    } else {
      initCreateForSupplier(props.initialSupplierId)
    }
  },
  { immediate: true },
)

async function submitQuote(autoConfirm: boolean, continueNext = false) {
  if (!props.rfq) return
  if (!form.supplierId) {
    ElMessage.warning(t('pur.quickQuote.selectSupplierRequired'))
    return
  }
  const validItems = form.items.filter((i) => i.itemId)
  if (!validItems.length) {
    ElMessage.warning(t('pur.quickQuote.emptyItemsRequired'))
    return
  }
  if (autoConfirm) {
    const hasZeroPrice = validItems.some((i) => Number(i.priceWithTax || 0) <= 0 && Number(i.price || 0) <= 0)
    if (hasZeroPrice) {
      ElMessage.warning(t('pur.quickQuote.zeroPriceWarning'))
      return
    }
  }

  saving.value = true
  try {
    const nextSupId = continueNext ? nextPendingSupplier.value?.supplierId : undefined
    const payload = {
      rfqId: props.rfq.id,
      supplierId: form.supplierId,
      quoteDate: form.quoteDate ? `${form.quoteDate}T00:00:00Z` : undefined,
      validFrom: form.validFrom ? `${form.validFrom}T00:00:00Z` : undefined,
      validTo: form.validTo ? `${form.validTo}T00:00:00Z` : null,
      currencyCode: form.currencyCode,
      exchangeRate: form.exchangeRate || '1',
      taxIncluded: form.taxIncluded,
      remark: form.remark.trim(),
      autoConfirm,
      items: validItems.map((i) => ({
        rfqItemId: i.rfqItemId || null,
        itemId: i.itemId,
        unitId: i.unitId || itemMap.value.get(i.itemId)?.baseUnitId || '',
        qty: i.qty || '1',
        minQty: i.minQty || '1',
        price: i.price || '0',
        taxRate: i.taxRate || '13',
        priceWithTax: i.priceWithTax || '0',
        leadTimeDays: i.leadTimeDays || 0,
        remark: i.remark.trim(),
      })),
    }
    const saved = editingQuoteId.value
      ? await updateQuote(editingQuoteId.value, payload)
      : await createQuote(payload)

    ElMessage.success(
      t(autoConfirm ? 'pur.quickQuote.savedAndConfirmed' : 'pur.quickQuote.savedDraft', { billNo: saved.billNo }),
    )
    emit('saved', props.rfq.id)

    if (continueNext && nextSupId) {
      initCreateForSupplier(nextSupId)
    } else {
      visible.value = false
    }
  } finally {
    saving.value = false
  }
}

async function handleConfirmOnly() {
  if (!editingQuoteId.value || !props.rfq) return
  saving.value = true
  try {
    const saved = await confirmQuote(editingQuoteId.value)
    currentQuote.value = saved
    readonlyMode.value = true
    ElMessage.success(t('pur.quickQuote.confirmedSuccess', { billNo: saved.billNo }))
    emit('saved', props.rfq.id)
    visible.value = false
  } finally {
    saving.value = false
  }
}

async function handleReject() {
  if (!editingQuoteId.value || !props.rfq) return
  const { value } = await ElMessageBox.prompt(
    t('pur.quickQuote.rejectPrompt'),
    t('pur.quickQuote.rejectTitle', { billNo: form.billNo }),
  )
  saving.value = true
  try {
    await rejectQuote(editingQuoteId.value, value || '')
    ElMessage.success(t('pur.quickQuote.rejectedSuccess'))
    await loadExistingQuote(editingQuoteId.value)
    emit('saved', props.rfq.id)
  } finally {
    saving.value = false
  }
}

function handleGoCompare() {
  if (!props.rfq) return
  visible.value = false
  emit('go-compare', props.rfq.id)
}
</script>

<template>
  <el-drawer v-model="visible" :title="drawerTitle" size="82%" destroy-on-close append-to-body>
    <div v-loading="loading" class="space-y-4">
      <!-- 顶部上下文栏 -->
      <div class="flex flex-wrap items-center justify-between gap-2 rounded bg-gray-50 px-3 py-2 text-sm">
        <div class="flex flex-wrap items-center gap-2">
          <span class="font-medium text-gray-800">{{ t('pur.quickQuote.linkedRfq', { billNo: rfq?.billNo || '' }) }}</span>
          <span v-if="rfq?.title" class="text-gray-500">{{ rfq.title }}</span>
          <el-tag v-if="currentQuote?.quoteStatus" size="small" :type="metaOf(QUOTE_STATUS_OPTIONS, currentQuote.quoteStatus).tagType">
            {{ metaOf(QUOTE_STATUS_OPTIONS, currentQuote.quoteStatus).label }}
          </el-tag>
        </div>
        <div v-if="canViewPurPrice" class="text-sm">
          <span class="text-gray-500">{{ t('pur.quickQuote.totalAmountWithTax') }}</span>
          <span class="font-mono text-base font-semibold text-blue-600">{{ form.currencyCode }} {{ totalAmountWithTax }}</span>
        </div>
      </div>

      <!-- 受邀待报价供应商快捷切换（新增态展示） -->
      <div v-if="!editingQuoteId && pendingInvitedSuppliers.length > 0" class="flex flex-wrap items-center gap-2 text-xs">
        <span class="text-gray-500">{{ t('pur.quickQuote.pendingInvitedSuppliers') }}</span>
        <el-tag
          v-for="s in pendingInvitedSuppliers"
          :key="s.supplierId"
          :type="form.supplierId === s.supplierId ? 'primary' : 'info'"
          :effect="form.supplierId === s.supplierId ? 'dark' : 'plain'"
          class="cursor-pointer"
          @click="form.supplierId = s.supplierId"
        >
          {{ s.supplierCode || supplierMap.get(s.supplierId)?.supplierCode }}
          {{ s.supplierName || supplierMap.get(s.supplierId)?.supplierName }}
        </el-tag>
      </div>

      <!-- 表头 -->
      <el-form :model="form" label-width="85px" :disabled="readonlyMode" size="small">
        <div class="grid grid-cols-1 gap-x-4 md:grid-cols-3">
          <el-form-item :label="t('pur.quickQuote.quoteSupplier')" required>
            <el-select v-model="form.supplierId" filterable :disabled="Boolean(editingQuoteId)" :placeholder="t('pur.quickQuote.selectSupplierPlaceholder')" style="width: 100%">
              <el-option
                v-for="s in suppliers"
                :key="s.id"
                :label="`${s.supplierCode} ${s.supplierName}${quotedSupplierIds.has(s.id) ? t('pur.quickQuote.quotedSuffix') : ''}`"
                :value="s.id"
                :disabled="quotedSupplierIds.has(s.id)"
              />
            </el-select>
          </el-form-item>
          <el-form-item :label="t('pur.quickQuote.quoteDate')" required>
            <el-date-picker v-model="form.quoteDate" type="date" value-format="YYYY-MM-DD" style="width: 100%" />
          </el-form-item>
          <el-form-item :label="t('pur.quickQuote.validTo')">
            <el-date-picker v-model="form.validTo" type="date" clearable value-format="YYYY-MM-DD" :placeholder="t('pur.quickQuote.validToPlaceholder')" style="width: 100%" />
          </el-form-item>
          <el-form-item v-if="canViewPurPrice" :label="t('pur.quickQuote.currencyAndTax')">
            <div class="flex w-full items-center gap-2">
              <el-select v-model="form.currencyCode" style="width: 105px">
                <el-option v-for="c in currencies" :key="c.currencyCode" :label="c.currencyCode" :value="c.currencyCode" />
              </el-select>
              <TaxModeSwitch v-model="form.taxIncluded" :perm="ERP_FIELD_PERMS.PUR_PRICE" :disabled="readonlyMode" label="" @change="onTaxModeChange" />
            </div>
          </el-form-item>
          <el-form-item :label="t('pur.quickQuote.quoteTerms')" class="md:col-span-2">
            <el-input v-model="form.remark" :placeholder="t('pur.quickQuote.quoteTermsPlaceholder')" />
          </el-form-item>
        </div>
      </el-form>

      <!-- 明细表（支持同一物料多档起订量阶梯报价） -->
      <el-table :data="form.items" border stripe size="small">
        <el-table-column type="index" label="#" width="42" align="center" />
        <el-table-column :label="t('pur.common.fields.item')" min-width="200">
          <template #default="{ row, $index }">
            <div v-if="isTierSubRow($index)" class="pl-3 text-xs text-blue-600">
              {{ t('pur.quickQuote.tierSubRow') }}
              <el-tag v-if="row.isWinner" type="success" size="small" class="ml-1">{{ t('pur.quickQuote.winnerTag') }}</el-tag>
            </div>
            <template v-else>
              <div class="font-medium">
                {{ itemMap.get(row.itemId)?.itemCode }} {{ itemMap.get(row.itemId)?.itemName }}
                <el-tag v-if="row.isWinner" type="success" size="small" class="ml-1">{{ t('pur.quickQuote.winnerTag') }}</el-tag>
              </div>
              <div v-if="itemMap.get(row.itemId)?.spec" class="text-xs text-gray-400">{{ itemMap.get(row.itemId)?.spec }}</div>
            </template>
          </template>
        </el-table-column>
        <el-table-column :label="t('pur.quickQuote.rfqQty')" width="90" align="right">
          <template #default="{ row, $index }">
            <span v-if="!isTierSubRow($index)" class="tabular-nums">{{ formatQty(row.qty) }} {{ itemMap.get(row.itemId)?.baseUnitName || '' }}</span>
            <span v-else class="text-xs text-gray-400">{{ t('pur.quickQuote.sameAsAbove') }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="canViewPurPrice" :label="t('pur.quickQuote.targetPriceWithTax')" width="100" align="right">
          <template #default="{ row, $index }">
            <span v-if="!isTierSubRow($index)" class="font-mono text-gray-400">{{ row.targetPrice ? formatPrice(row.targetPrice) : '-' }}</span>
            <span v-else class="text-xs text-gray-400">-</span>
          </template>
        </el-table-column>
        <el-table-column :label="t('pur.quickQuote.minQty')" width="90" align="right">
          <template #default="{ row }">
            <el-input v-if="!readonlyMode" v-model="row.minQty" size="small" />
            <span v-else class="tabular-nums">{{ formatQty(row.minQty) }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="canViewPurPrice" :label="t('pur.common.fields.price')" width="105" align="right">
          <template #default="{ row, $index }">
            <el-input v-if="!readonlyMode && !form.taxIncluded" v-model="row.price" size="small" @change="recalcLine(row, false)" />
            <span v-else class="font-mono text-gray-600">{{ formatPrice(linePricing.lines[$index]?.price ?? row.price) }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="canViewPurPrice" :label="t('pur.common.fields.taxRate')" width="92" align="right">
          <template #default="{ row }">
            <TaxRateSelect v-if="!readonlyMode" v-model="row.taxRate" :options="taxRates" @change="recalcLine(row, form.taxIncluded)" />
            <span v-else>{{ row.taxRate }}%</span>
          </template>
        </el-table-column>
        <el-table-column v-if="canViewPurPrice" :label="t('pur.common.fields.priceWithTax')" width="110" align="right">
          <template #default="{ row, $index }">
            <el-input v-if="!readonlyMode && form.taxIncluded" v-model="row.priceWithTax" size="small" @change="recalcLine(row, true)" />
            <span v-else class="font-mono font-semibold text-blue-600">{{ formatPrice(linePricing.lines[$index]?.priceWithTax ?? row.priceWithTax) }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="canViewPurPrice" :label="t('pur.common.fields.amount')" width="100" align="right">
          <template #default="{ $index }">
            <span class="font-mono">{{ formatMoney(linePricing.lines[$index]?.amount) }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="canViewPurPrice" :label="t('pur.common.fields.taxAmount')" width="85" align="right">
          <template #default="{ $index }">
            <span class="font-mono text-gray-500">{{ formatMoney(linePricing.lines[$index]?.taxAmount) }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="canViewPurPrice" :label="t('pur.common.fields.amountWithTax')" width="105" align="right">
          <template #default="{ $index }">
            <span class="font-mono font-semibold text-blue-600">{{ formatMoney(linePricing.lines[$index]?.amountWithTax) }}</span>
          </template>
        </el-table-column>
        <el-table-column :label="t('pur.quickQuote.leadTimeDays')" width="80" align="center">
          <template #default="{ row }">
            <el-input-number v-if="!readonlyMode" v-model="row.leadTimeDays" :min="0" :controls="false" size="small" style="width: 64px" />
            <span v-else>{{ row.leadTimeDays }} {{ t('pur.common.fields.daysUnit') }}</span>
          </template>
        </el-table-column>
        <el-table-column :label="t('pur.common.fields.remark')" min-width="100">
          <template #default="{ row }">
            <el-input v-if="!readonlyMode" v-model="row.remark" size="small" />
            <span v-else>{{ row.remark || '-' }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="!readonlyMode" :label="t('pur.quickQuote.tierColumn')" width="92" align="center" fixed="right">
          <template #default="{ $index }">
            <el-button link type="primary" size="small" @click="addTierAfter($index)">{{ t('pur.quickQuote.addTier') }}</el-button>
            <el-button v-if="canDeleteRow($index)" link type="danger" size="small" @click="form.items.splice($index, 1)">{{ t('pur.common.actions.removeRow') }}</el-button>
          </template>
        </el-table-column>
      </el-table>
      <div class="text-xs text-gray-400">
        {{ t('pur.quickQuote.tierTip') }}
      </div>
    </div>

    <template #footer>
      <div class="flex flex-wrap items-center justify-between gap-2">
        <div>
          <el-button
            v-if="readonlyMode && currentQuote?.quoteStatus === 'confirmed' && !rfqLocked && hasPerm('pur:quote:confirm')"
            type="warning"
            plain
            :loading="saving"
            @click="handleReject"
          >
            {{ t('pur.quickQuote.rejectAndEdit') }}
          </el-button>
          <el-button
            v-if="rfq && (rfq.quotedCount || 0) > 0 && hasPerm('pur:rfq:award')"
            type="warning"
            link
            @click="handleGoCompare"
          >
            {{ t('pur.quickQuote.goCompare') }}
          </el-button>
        </div>

        <div class="flex flex-wrap items-center gap-2">
          <el-button @click="visible = false">{{ t('pur.common.actions.close') }}</el-button>
          <template v-if="!readonlyMode">
            <el-button :loading="saving" @click="submitQuote(false, false)">{{ t('pur.quickQuote.saveAsDraft') }}</el-button>
            <el-button
              v-if="hasPerm('pur:quote:confirm') && !editingQuoteId && nextPendingSupplier"
              type="success"
              plain
              :loading="saving"
              @click="submitQuote(true, true)"
            >
              {{ t('pur.quickQuote.confirmAndNext') }}
            </el-button>
            <el-button
              v-if="hasPerm('pur:quote:confirm')"
              type="primary"
              :loading="saving"
              @click="submitQuote(true, false)"
            >
              {{ t('pur.quickQuote.saveAndConfirm') }}
            </el-button>
          </template>
          <template v-else-if="currentQuote && (currentQuote.quoteStatus === 'draft' || currentQuote.quoteStatus === 'rejected') && !rfqLocked">
            <el-button v-perm="'pur:quote:confirm'" type="primary" :loading="saving" @click="handleConfirmOnly">
              {{ t('pur.quickQuote.confirmQuote') }}
            </el-button>
          </template>
        </div>
      </div>
    </template>
  </el-drawer>
</template>
