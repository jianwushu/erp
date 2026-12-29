<script setup lang="ts">
/**
 * 供应商报价单表单主体（新建 / 编辑 / 查看共用，风格 A+ 双卡布局）。
 */
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { ElMessage } from 'element-plus'
import { Delete, Plus } from '@element-plus/icons-vue'
import { hasPerm } from '@/kernel/directives/perm'
import {
  addDaysStr,
  createQuote,
  formatDate,
  formatMoney,
  formatPrice,
  formatQty,
  getQuote,
  getRFQ,
  listPurOrgOptions,
  listRFQs,
  todayStr,
  updateQuote,
  type PurCurrencyOption,
  type PurQuote,
  type PurRFQ,
  type PurSupplierOption,
  type PurTaxRateOption,
} from '@/modules/erp/pur/api'
import { type MdmItem } from '@/modules/erp/mdm/api'
import {
  DocBodyCard,
  DocHeaderCard,
  DocKvField,
  ERP_FIELD_PERMS,
  TaxModeSwitch,
  calcDocPricing,
  roundPrice,
  syncPricesOnTaxModeChange,
  toDecimal,
  useFieldPerm,
} from '@/erp-kit'

interface EditableQuoteLine {
  rfqItemId?: string | null
  itemId: string
  unitId: string
  qty: string
  minQty: string
  price: string
  taxRate: string
  priceWithTax: string
  leadTimeDays: number
  isWinner?: boolean
  remark: string
}

const props = withDefaults(
  defineProps<{
    docId?: string
    readonly?: boolean
    prefillRfqId?: string
    prefillSupplierId?: string
  }>(),
  {
    docId: '',
    readonly: false,
    prefillRfqId: '',
    prefillSupplierId: '',
  },
)

const emit = defineEmits<{
  (e: 'saved', doc: PurQuote): void
  (e: 'loaded', doc: PurQuote | null): void
  (e: 'loading', v: boolean): void
  (e: 'dirtyChange', dirty: boolean): void
}>()

const { t } = useI18n()
const { canViewPurPrice } = useFieldPerm()

const loading = ref(false)
const saving = ref(false)
const activeTab = ref('items')

const items = ref<MdmItem[]>([])
const suppliers = ref<PurSupplierOption[]>([])
const currencies = ref<PurCurrencyOption[]>([])
const taxRates = ref<PurTaxRateOption[]>([])
const activeRFQs = ref<PurRFQ[]>([])
const currentDetail = ref<PurQuote | null>(null)

const itemMap = computed(() => {
  const m = new Map<string, MdmItem>()
  for (const it of items.value) m.set(it.id, it)
  return m
})

const supplierMap = computed(() => {
  const m = new Map<string, PurSupplierOption>()
  for (const s of suppliers.value) m.set(s.id, s)
  return m
})

const defaultTaxRate = computed(() => {
  const d = taxRates.value.find((t) => t.isDefault)
  return d ? String(d.rate) : '13'
})

const form = reactive({
  billNo: '',
  rfqId: '',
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

const rfqDisplay = computed(() => {
  if (currentDetail.value?.rfqBillNo) return currentDetail.value.rfqBillNo
  const r = activeRFQs.value.find((x) => x.id === form.rfqId)
  return r ? `${r.billNo} ${r.title}` : ''
})

const supplierDisplay = computed(
  () => currentDetail.value?.supplierName || supplierMap.value.get(form.supplierId)?.supplierName || '',
)

const hasSourceRfq = computed(() => Boolean(currentDetail.value?.rfqId || form.rfqId))

function quoteTierKey(li: EditableQuoteLine): string {
  return li.rfqItemId ? `rfq:${li.rfqItemId}` : `item:${li.itemId}|${li.unitId}`
}

function addTierLine(index: number) {
  const cur = form.items[index]
  if (!cur || !cur.itemId) {
    ElMessage.warning(t('pur.quote.selectItemBeforeTier'))
    return
  }
  const gk = quoteTierKey(cur)
  let maxMin = 0
  let lastIdx = index
  form.items.forEach((x, idx) => {
    if (x.itemId && quoteTierKey(x) === gk) {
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

const summaryTotals = computed(() => {
  const groups = new Map<string, EditableQuoteLine[]>()
  for (const li of form.items) {
    if (!li.itemId) continue
    const gk = quoteTierKey(li)
    const arr = groups.get(gk) || []
    arr.push(li)
    groups.set(gk, arr)
  }
  let sumAmt = toDecimal(0)
  let sumTaxAmt = toDecimal(0)
  let sumTax = toDecimal(0)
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
    const lRes = calcDocPricing({
      taxIncluded: form.taxIncluded,
      lines: [
        {
          qty: chosen.qty || '0',
          price: chosen.price || '0',
          priceWithTax: chosen.priceWithTax || '0',
          taxRate: chosen.taxRate || '0',
        },
      ],
    })
    sumAmt = sumAmt.add(toDecimal(lRes.amount))
    sumTaxAmt = sumTaxAmt.add(toDecimal(lRes.taxAmount))
    sumTax = sumTax.add(toDecimal(lRes.amountWithTax))
  }
  return {
    itemCount: groups.size,
    tierCount: form.items.filter((l) => l.itemId).length,
    amount: sumAmt.toFixed(2),
    taxAmount: sumTaxAmt.toFixed(2),
    amountWithTax: sumTax.toFixed(2),
  }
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

function emptyLine(): EditableQuoteLine {
  return {
    itemId: '',
    unitId: '',
    qty: '1',
    minQty: '1',
    price: '0',
    taxRate: defaultTaxRate.value,
    priceWithTax: '0',
    leadTimeDays: 7,
    remark: '',
  }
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

function onItemChange(line: EditableQuoteLine) {
  const it = itemMap.value.get(line.itemId)
  if (!it) return
  line.unitId = it.baseUnitId || ''
  if (!line.leadTimeDays && it.leadTimeDays) line.leadTimeDays = it.leadTimeDays
}

async function onRFQChange(rfqId: string) {
  if (!rfqId) return
  const rfq = await getRFQ(rfqId)
  form.currencyCode = rfq.currencyCode || 'CNY'
  form.taxIncluded = Boolean(rfq.taxIncluded)
  if (rfq.items?.length) {
    form.items = rfq.items.map((it) => ({
      rfqItemId: it.id || null,
      itemId: it.itemId,
      unitId: it.unitId || itemMap.value.get(it.itemId)?.baseUnitId || '',
      qty: String(it.qty ?? '1'),
      minQty: '1',
      price: '0',
      taxRate: defaultTaxRate.value,
      priceWithTax: '0',
      leadTimeDays: itemMap.value.get(it.itemId)?.leadTimeDays || 7,
      remark: it.remark || '',
    }))
  }
}

function resetForm() {
  currentDetail.value = null
  activeTab.value = 'items'
  form.billNo = ''
  form.rfqId = props.prefillRfqId || ''
  form.supplierId = props.prefillSupplierId || ''
  form.quoteDate = todayStr()
  form.validFrom = todayStr()
  form.validTo = addDaysStr(30)
  form.currencyCode = 'CNY'
  form.exchangeRate = '1'
  form.taxIncluded = true
  form.remark = ''
  form.items = [emptyLine()]
}

function applyDetail(d: PurQuote) {
  currentDetail.value = d
  form.billNo = d.billNo
  form.rfqId = d.rfqId || ''
  form.supplierId = d.supplierId
  form.quoteDate = formatDate(d.quoteDate) === '-' ? todayStr() : formatDate(d.quoteDate)
  form.validFrom = formatDate(d.validFrom) === '-' ? todayStr() : formatDate(d.validFrom)
  form.validTo = d.validTo ? formatDate(d.validTo) : ''
  form.currencyCode = d.currencyCode || 'CNY'
  form.exchangeRate = String(d.exchangeRate ?? '1')
  form.taxIncluded = Boolean(d.taxIncluded)
  form.remark = d.remark || ''
  form.items = (d.items || []).map((it) => ({
    rfqItemId: it.rfqItemId,
    itemId: it.itemId,
    unitId: it.unitId || '',
    qty: String(it.qty ?? '1'),
    minQty: String(it.minQty ?? '1'),
    price: it.price != null ? String(it.price) : '0',
    taxRate: String(it.taxRate ?? defaultTaxRate.value),
    priceWithTax: it.priceWithTax != null ? String(it.priceWithTax) : '0',
    leadTimeDays: it.leadTimeDays ?? 7,
    isWinner: it.isWinner,
    remark: it.remark || '',
  }))
  if (!form.items.length && !props.readonly) form.items = [emptyLine()]
}

async function loadMaster() {
  const [orgRes, rfqRes] = await Promise.all([
    listPurOrgOptions(['suppliers', 'currencies', 'taxRates', 'items']).catch(() => ({ suppliers: [], currencies: [], taxRates: [], items: [] })),
    hasPerm('pur:rfq:list')
      ? listRFQs({ pageSize: 200 }).catch(() => ({ list: [] }))
      : Promise.resolve({ list: [] }),
  ])
  items.value = (orgRes?.items || []) as unknown as MdmItem[]
  suppliers.value = orgRes?.suppliers || []
  currencies.value = orgRes?.currencies || []
  taxRates.value = orgRes?.taxRates || []
  activeRFQs.value = (rfqRes.list || []).filter(
    (r) => r.docStatus === 'approved' && !r.closed && r.rfqStatus !== 'awarded',
  )
}

async function loadDoc() {
  loading.value = true
  emit('loading', true)
  try {
    if (props.docId) {
      const d = await getQuote(props.docId)
      applyDetail(d)
      emit('loaded', d)
    } else {
      resetForm()
      if (props.prefillRfqId) {
        await onRFQChange(props.prefillRfqId)
      }
      emit('loaded', null)
    }
    initialSnapshot = snapshot()
    emit('dirtyChange', false)
  } finally {
    loading.value = false
    emit('loading', false)
  }
}

async function handleSave(autoConfirm = false): Promise<boolean> {
  if (!form.supplierId) {
    ElMessage.warning(t('pur.requisition.selectSupplierRequired'))
    return false
  }
  const validItems = form.items.filter((i) => i.itemId)
  if (!validItems.length) {
    ElMessage.warning(t('pur.quote.itemsRequired'))
    return false
  }
  if (autoConfirm) {
    const hasZero = validItems.some((i) => Number(i.priceWithTax || 0) <= 0 && Number(i.price || 0) <= 0)
    if (hasZero) {
      ElMessage.warning(t('pur.quickQuote.zeroPriceWarning'))
      return false
    }
  }
  saving.value = true
  try {
    const payload = {
      rfqId: form.rfqId || null,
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
    const saved = props.docId ? await updateQuote(props.docId, payload) : await createQuote(payload)
    ElMessage.success(
      autoConfirm
        ? t('pur.quote.savedAndConfirmed', { billNo: saved.billNo })
        : t(props.docId ? 'pur.quote.updatedSuccess' : 'pur.quote.createdSuccess'),
    )
    applyDetail(saved)
    initialSnapshot = snapshot()
    emit('dirtyChange', false)
    emit('loaded', saved)
    emit('saved', saved)
    return true
  } finally {
    saving.value = false
  }
}

let masterReady = false
onMounted(async () => {
  await loadMaster()
  masterReady = true
  await loadDoc()
})

watch(
  () => [props.docId, props.prefillRfqId, props.prefillSupplierId],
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

defineExpose({ handleSave, isDirty, reload: loadDoc })
</script>

<template>
  <div v-loading="loading" class="space-y-3.5">
    <!-- ==================== 卡 1：表头卡片 ==================== -->
    <DocHeaderCard :audit-doc="currentDetail">
      <DocKvField :label="t('pur.quote.colRfqBillNo')" :readonly="readonly" :value="rfqDisplay" :placeholder="t('pur.quote.unsolicitedQuoteLong')">
        <el-select v-model="form.rfqId" filterable clearable size="small" :placeholder="t('pur.quote.rfqPlaceholder')" style="width: 100%" @change="onRFQChange">
          <el-option v-for="r in activeRFQs" :key="r.id" :label="`${r.billNo} ${r.title}`" :value="r.id" />
        </el-select>
      </DocKvField>

      <DocKvField :label="t('pur.common.fields.supplier')" required :readonly="readonly" :value="supplierDisplay">
        <el-select v-model="form.supplierId" filterable size="small" :placeholder="t('pur.priceList.selectSupplierPlaceholder')" style="width: 100%">
          <el-option v-for="s in suppliers" :key="s.id" :label="`${s.supplierCode} ${s.supplierName}`" :value="s.id" />
        </el-select>
      </DocKvField>

      <DocKvField :label="t('pur.quickQuote.quoteDate')" required num :readonly="readonly" :value="form.quoteDate">
        <el-date-picker v-model="form.quoteDate" type="date" size="small" value-format="YYYY-MM-DD" style="width: 100%" />
      </DocKvField>

      <DocKvField :label="t('pur.quote.validFromLabel')" required num :readonly="readonly" :value="form.validFrom">
        <el-date-picker v-model="form.validFrom" type="date" size="small" value-format="YYYY-MM-DD" style="width: 100%" />
      </DocKvField>

      <DocKvField :label="t('pur.quote.validToLabel')" num :readonly="readonly" :value="form.validTo">
        <el-date-picker v-model="form.validTo" type="date" clearable size="small" value-format="YYYY-MM-DD" style="width: 100%" />
      </DocKvField>

      <DocKvField v-if="canViewPurPrice" :label="t('pur.common.fields.currency')" :readonly="readonly" :value="form.currencyCode">
        <el-select v-model="form.currencyCode" size="small" style="width: 100%">
          <el-option v-for="c in currencies" :key="c.currencyCode" :label="`${c.currencyCode} ${c.currencyName}`" :value="c.currencyCode" />
        </el-select>
      </DocKvField>

      <DocKvField :label="t('pur.common.fields.remark')" :span="canViewPurPrice ? 2 : 3" multiline :readonly="readonly" :value="form.remark">
        <el-input
          v-model="form.remark"
          type="textarea"
          size="small"
          :autosize="{ minRows: 1, maxRows: 4 }"
          :placeholder="t('pur.quote.remarkPlaceholder')"
        />
      </DocKvField>
    </DocHeaderCard>

    <!-- ==================== 卡 2：明细与关联页签卡片 ==================== -->
    <DocBodyCard
      v-model="activeTab"
      :items-label="t('pur.quote.itemsCardTitle')"
      :items-count="form.items.length"
      bill-type="pur_quote"
      :bill-id="currentDetail?.id || ''"
      :bill-no="currentDetail?.billNo || ''"
      :readonly="readonly"
    >
      <template #toolbar>
        <div class="flex flex-wrap items-center gap-2.5">
          <TaxModeSwitch
            v-model="form.taxIncluded"
            :perm="ERP_FIELD_PERMS.PUR_PRICE"
            :disabled="readonly"
            @change="onTaxModeChange"
          />
        </div>

        <div class="ml-auto">
          <el-button
            v-if="!readonly && !hasSourceRfq && !form.items.some((l) => Boolean(l.rfqItemId))"
            size="small"
            class="!border-dashed"
            :icon="Plus"
            @click="form.items.push(emptyLine())"
          >
            {{ t('pur.quote.addItemBtn') }}
          </el-button>
        </div>
      </template>

      <el-table :data="form.items" class="erp-bill-table" :max-height="520" size="small" style="width: 100%">
        <el-table-column type="index" label="#" width="46" fixed="left" align="center" />

        <el-table-column :label="t('pur.common.fields.item')" min-width="230" fixed="left">
          <template #default="{ row }">
            <el-select
              v-if="!readonly && !row.rfqItemId"
              v-model="row.itemId"
              filterable
              size="small"
              :placeholder="t('pur.priceList.selectItemPlaceholder')"
              class="erp-cell-select w-full"
              @change="onItemChange(row)"
            >
              <el-option v-for="it in items" :key="it.id" :label="`${it.itemCode} ${it.itemName}`" :value="it.id" />
            </el-select>
            <div v-else class="min-w-0 py-0.5">
              <div class="flex items-center gap-1.5">
                <span class="font-mono text-xs font-semibold text-slate-900">{{ itemMap.get(row.itemId)?.itemCode || '—' }}</span>
                <span v-if="row.isWinner" class="erp-status-badge is-success">{{ t('pur.quickQuote.winnerTag') }}</span>
              </div>
              <div class="mt-0.5 line-clamp-2 text-xs text-slate-500">{{ itemMap.get(row.itemId)?.itemName || '—' }}</div>
            </div>
          </template>
        </el-table-column>

        <el-table-column :label="t('pur.quote.colQuoteQty')" width="104" align="right">
          <template #default="{ row }">
            <el-input v-if="!readonly" v-model="row.qty" size="small" class="erp-cell-input is-num" />
            <strong v-else class="erp-num font-semibold text-slate-900">{{ formatQty(row.qty) }}</strong>
          </template>
        </el-table-column>

        <el-table-column :label="t('pur.quickQuote.minQty')" width="96" align="right">
          <template #default="{ row }">
            <el-input v-if="!readonly" v-model="row.minQty" size="small" class="erp-cell-input is-num" />
            <span v-else class="erp-num">{{ formatQty(row.minQty) }}</span>
          </template>
        </el-table-column>

        <el-table-column v-if="canViewPurPrice" :label="t('pur.common.fields.price')" width="112" align="right">
          <template #default="{ row, $index }">
            <el-input v-if="!readonly && !form.taxIncluded" v-model="row.price" size="small" class="erp-cell-input is-num" @change="recalcLine(row, false)" />
            <span v-else class="erp-num" :class="readonly ? 'text-slate-800' : 'text-slate-400'">
              {{ formatPrice(linePricing.lines[$index]?.price ?? row.price) }}
            </span>
          </template>
        </el-table-column>

        <el-table-column v-if="canViewPurPrice" :label="t('pur.priceList.colTaxRate')" width="76" align="right">
          <template #default="{ row }">
            <el-input v-if="!readonly" v-model="row.taxRate" size="small" class="erp-cell-input is-num" @change="recalcLine(row, form.taxIncluded)" />
            <span v-else class="erp-num text-slate-500">{{ row.taxRate }}%</span>
          </template>
        </el-table-column>

        <el-table-column v-if="canViewPurPrice" :label="t('pur.common.fields.priceWithTax')" width="112" align="right">
          <template #default="{ row, $index }">
            <el-input v-if="!readonly && form.taxIncluded" v-model="row.priceWithTax" size="small" class="erp-cell-input is-num" @change="recalcLine(row, true)" />
            <span v-else class="erp-num" :class="readonly ? 'text-slate-800' : 'text-slate-400'">
              {{ formatPrice(linePricing.lines[$index]?.priceWithTax ?? row.priceWithTax) }}
            </span>
          </template>
        </el-table-column>

        <el-table-column v-if="canViewPurPrice" :label="t('pur.common.fields.amount')" width="108" align="right">
          <template #default="{ $index }"><span class="erp-num">{{ formatMoney(linePricing.lines[$index]?.amount) }}</span></template>
        </el-table-column>

        <el-table-column v-if="canViewPurPrice" :label="t('pur.common.fields.taxAmount')" width="92" align="right">
          <template #default="{ $index }"><span class="erp-num text-slate-500">{{ formatMoney(linePricing.lines[$index]?.taxAmount) }}</span></template>
        </el-table-column>

        <el-table-column v-if="canViewPurPrice" :label="t('pur.common.fields.amountWithTax')" width="118" align="right">
          <template #default="{ $index }">
            <strong class="erp-num font-semibold text-slate-900">{{ formatMoney(linePricing.lines[$index]?.amountWithTax) }}</strong>
          </template>
        </el-table-column>

        <el-table-column :label="t('pur.quickQuote.leadTimeDays')" width="88" align="center">
          <template #default="{ row }">
            <el-input-number v-if="!readonly" v-model="row.leadTimeDays" :min="0" :controls="false" size="small" class="w-16" />
            <span v-else class="erp-num">{{ row.leadTimeDays }} {{ t('pur.common.fields.daysUnit') }}</span>
          </template>
        </el-table-column>

        <el-table-column :label="t('pur.common.fields.remark')" min-width="120">
          <template #default="{ row }">
            <el-input v-if="!readonly" v-model="row.remark" size="small" class="erp-cell-input" />
            <span v-else class="text-slate-600">{{ row.remark || '—' }}</span>
          </template>
        </el-table-column>

        <el-table-column v-if="!readonly" :label="t('pur.common.fields.operation')" width="96" align="center" fixed="right">
          <template #default="{ $index }">
            <div class="inline-flex items-center gap-1">
              <el-button link type="primary" size="small" @click="addTierLine($index)">{{ t('pur.quickQuote.addTier') }}</el-button>
              <el-button link size="small" :icon="Delete" class="!text-slate-500 hover:!text-red-600" :disabled="form.items.length <= 1" @click="form.items.splice($index, 1)" />
            </div>
          </template>
        </el-table-column>
      </el-table>

      <template #footer-left>
        <span>{{ t('pur.quote.footerItemsPrefix') }} <strong class="font-semibold text-slate-900">{{ summaryTotals.itemCount }}</strong> {{ t('pur.quote.footerItemsSuffix') }}</span>
        <span class="text-slate-300">·</span>
        <span>{{ t('pur.quote.footerTiersSuffix', { count: summaryTotals.tierCount }) }}</span>
      </template>

      <template v-if="canViewPurPrice" #footer-right>
        <span class="erp-summary-item">
          {{ t('pur.quote.footerNetTotal') }}<strong>{{ form.currencyCode }} {{ summaryTotals.amount }}</strong>
        </span>
        <span class="erp-summary-item">
          {{ t('pur.common.fields.taxAmount') }}<strong>{{ form.currencyCode }} {{ summaryTotals.taxAmount }}</strong>
        </span>
        <span class="erp-summary-item is-total">
          {{ t('pur.quote.footerTaxTotal') }}<strong>{{ form.currencyCode }} {{ summaryTotals.amountWithTax }}</strong>
        </span>
      </template>
    </DocBodyCard>
  </div>
</template>
