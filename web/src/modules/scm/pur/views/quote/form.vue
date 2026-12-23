<script setup lang="ts">
import { hasPerm } from '@/kernel/directives/perm'
/**
 * 供应商报价单表单主体（新建 / 编辑 / 查看共用，专属页面 edit/index.vue 使用）。
 */
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage } from 'element-plus'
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
} from '../../api'
import { listItems, unwrapList, type MdmItem } from '@/modules/mdm/api'
import {
  DocAttachmentsPanel,
  DocAuditInfo,
  DocLogsPanel,
  DocTraceGraph,
  ERP_FIELD_PERMS,
  TaxModeSwitch,
  calcDocPricing,
  roundPrice,
  syncPricesOnTaxModeChange,
  toDecimal,
  useFieldPerm,
  type DocTotalItem,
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
}>()

const router = useRouter()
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

const sourceRef = computed(() => {
  const rfqId = currentDetail.value?.rfqId || form.rfqId
  const rfqNo = currentDetail.value?.rfqBillNo
  if (!rfqId || !rfqNo) return null
  return { id: rfqId, billNo: rfqNo }
})

function quoteTierKey(li: EditableQuoteLine): string {
  return li.rfqItemId ? `rfq:${li.rfqItemId}` : `item:${li.itemId}|${li.unitId}`
}

function addTierLine(index: number) {
  const cur = form.items[index]
  if (!cur || !cur.itemId) {
    ElMessage.warning('请先选择物料再添加阶梯')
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

const totalBarItems = computed<DocTotalItem[]>(() => {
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
  const out: DocTotalItem[] = [
    { label: '物料种类', value: groups.size },
    { label: '报价阶梯行', value: form.items.filter((l) => l.itemId).length },
  ]
  if (canViewPurPrice.value) {
    out.push(
      { label: '未税报价总额', value: `${form.currencyCode} ${sumAmt.toFixed(2)}` },
      { label: '税额合计', value: `${form.currencyCode} ${sumTaxAmt.toFixed(2)}`, muted: true },
      { label: '含税报价总额', value: `${form.currencyCode} ${sumTax.toFixed(2)}`, highlight: true },
    )
  }
  return out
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
    listPurOrgOptions().catch(() => ({ suppliers: [], currencies: [], taxRates: [], items: [] })),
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
  } finally {
    loading.value = false
    emit('loading', false)
  }
}

async function handleSave(autoConfirm = false): Promise<boolean> {
  if (!form.supplierId) {
    ElMessage.warning('请选择供应商')
    return false
  }
  const validItems = form.items.filter((i) => i.itemId)
  if (!validItems.length) {
    ElMessage.warning('请至少填写一条报价明细')
    return false
  }
  if (autoConfirm) {
    const hasZero = validItems.some((i) => Number(i.priceWithTax || 0) <= 0 && Number(i.price || 0) <= 0)
    if (hasZero) {
      ElMessage.warning('存在单价为 0 的物料行，请填写有效报价后再确认')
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
        ? `报价单 ${saved.billNo} 已保存并确认`
        : props.docId
          ? '报价单已更新'
          : '报价单已创建',
    )
    applyDetail(saved)
    initialSnapshot = snapshot()
    emit('loaded', saved)
    emit('saved', saved)
    return true
  } finally {
    saving.value = false
  }
}

function isDirty(): boolean {
  if (props.readonly) return false
  return snapshot() !== initialSnapshot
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

defineExpose({ handleSave, isDirty, reload: loadDoc })
</script>

<template>
  <div v-loading="loading" class="space-y-3">
    <div class="rounded-lg border border-gray-200 bg-white px-4 pt-3.5 pb-3">
      <el-form :model="form" label-width="84px" size="small" :disabled="readonly">
        <div class="grid grid-cols-1 gap-x-4 md:grid-cols-3">
          <el-form-item label="关联询价单">
            <el-select v-model="form.rfqId" filterable clearable placeholder="留空表示供应商主动报价" style="width: 100%" @change="onRFQChange">
              <el-option v-for="r in activeRFQs" :key="r.id" :label="`${r.billNo} ${r.title}`" :value="r.id" />
            </el-select>
          </el-form-item>
          <el-form-item label="供应商" required>
            <el-select v-model="form.supplierId" filterable placeholder="选择供应商" style="width: 100%">
              <el-option v-for="s in suppliers" :key="s.id" :label="`${s.supplierCode} ${s.supplierName}`" :value="s.id" />
            </el-select>
          </el-form-item>
          <el-form-item label="报价日期" required>
            <el-date-picker v-model="form.quoteDate" type="date" value-format="YYYY-MM-DD" style="width: 100%" />
          </el-form-item>
          <el-form-item label="有效开始" required>
            <el-date-picker v-model="form.validFrom" type="date" value-format="YYYY-MM-DD" style="width: 100%" />
          </el-form-item>
          <el-form-item label="有效截止">
            <el-date-picker v-model="form.validTo" type="date" clearable value-format="YYYY-MM-DD" style="width: 100%" />
          </el-form-item>
          <el-form-item v-if="canViewPurPrice" label="币别 / 口径">
            <div class="flex w-full items-center gap-2">
              <el-select v-model="form.currencyCode" style="width: 110px">
                <el-option v-for="c in currencies" :key="c.currencyCode" :label="c.currencyCode" :value="c.currencyCode" />
              </el-select>
              <TaxModeSwitch v-model="form.taxIncluded" :perm="ERP_FIELD_PERMS.PUR_PRICE" :disabled="readonly" label="" @change="onTaxModeChange" />
            </div>
          </el-form-item>
          <el-form-item label="备注" class="md:col-span-3">
            <el-input v-model="form.remark" placeholder="供应商报价条款、运费说明等" />
          </el-form-item>
        </div>
      </el-form>
      <div v-if="sourceRef" class="mt-1.5 border-t border-gray-100 pt-2.5 text-xs text-gray-500">
        源询价单：
        <el-link
          type="primary"
          underline="never"
          class="font-mono text-xs"
          @click="router.push({ path: '/pur/rfq/edit', query: { id: sourceRef.id, mode: 'view' } })"
        >
          {{ sourceRef.billNo }}
        </el-link>
      </div>
    </div>

    <div class="rounded-lg border border-gray-200 bg-white px-4 py-3">
      <el-tabs v-model="activeTab" class="erp-doc-body-tabs">
        <el-tab-pane label="报价分录明细" name="items">
          <div v-if="!readonly" class="mb-2.5 flex items-center gap-2">
            <el-button
              v-if="!sourceRef && !form.items.some((l) => Boolean(l.rfqItemId))"
              type="primary"
              plain
              size="small"
              @click="form.items.push(emptyLine())"
            >
              + 新增报价物料
            </el-button>
            <span v-else class="text-xs text-amber-600">关联询价单：已锁定明细物料（可针对现有物料添加阶梯报价）</span>
          </div>

          <el-table :data="form.items" border stripe size="small">
            <el-table-column type="index" label="#" width="45" align="center" />
            <el-table-column label="物料" min-width="220">
              <template #default="{ row }">
                <el-select
                  v-if="!readonly"
                  v-model="row.itemId"
                  filterable
                  :disabled="Boolean(row.rfqItemId)"
                  :title="row.rfqItemId ? '关联询价明细行，禁止更换物料' : undefined"
                  placeholder="选择物料"
                  style="width: 100%"
                  @change="onItemChange(row)"
                >
                  <el-option v-for="it in items" :key="it.id" :label="`${it.itemCode} ${it.itemName}`" :value="it.id" />
                </el-select>
                <div v-else>
                  {{ itemMap.get(row.itemId)?.itemCode }} {{ itemMap.get(row.itemId)?.itemName }}
                  <el-tag v-if="row.isWinner" type="success" size="small" class="ml-1">中标</el-tag>
                </div>
              </template>
            </el-table-column>
            <el-table-column label="报价数量" width="100" align="right">
              <template #default="{ row }">
                <el-input v-if="!readonly" v-model="row.qty" size="small" />
                <span v-else class="tabular-nums">{{ formatQty(row.qty) }}</span>
              </template>
            </el-table-column>
            <el-table-column label="起订量(≥)" width="90" align="right">
              <template #default="{ row }">
                <el-input v-if="!readonly" v-model="row.minQty" size="small" />
                <span v-else class="tabular-nums">{{ formatQty(row.minQty) }}</span>
              </template>
            </el-table-column>
            <el-table-column v-if="canViewPurPrice" label="未税单价" width="110" align="right">
              <template #default="{ row, $index }">
                <el-input v-if="!readonly && !form.taxIncluded" v-model="row.price" size="small" @change="recalcLine(row, false)" />
                <span v-else class="font-mono text-gray-600">{{ formatPrice(linePricing.lines[$index]?.price ?? row.price) }}</span>
              </template>
            </el-table-column>
            <el-table-column v-if="canViewPurPrice" label="税率%" width="80" align="right">
              <template #default="{ row }">
                <el-input v-if="!readonly" v-model="row.taxRate" size="small" @change="recalcLine(row, form.taxIncluded)" />
                <span v-else>{{ row.taxRate }}%</span>
              </template>
            </el-table-column>
            <el-table-column v-if="canViewPurPrice" label="含税单价" width="110" align="right">
              <template #default="{ row, $index }">
                <el-input v-if="!readonly && form.taxIncluded" v-model="row.priceWithTax" size="small" @change="recalcLine(row, true)" />
                <span v-else class="font-mono font-medium text-blue-600">{{ formatPrice(linePricing.lines[$index]?.priceWithTax ?? row.priceWithTax) }}</span>
              </template>
            </el-table-column>
            <el-table-column v-if="canViewPurPrice" label="未税金额" width="105" align="right">
              <template #default="{ $index }">
                <span class="font-mono">{{ formatMoney(linePricing.lines[$index]?.amount) }}</span>
              </template>
            </el-table-column>
            <el-table-column v-if="canViewPurPrice" label="税额" width="90" align="right">
              <template #default="{ $index }">
                <span class="font-mono text-gray-500">{{ formatMoney(linePricing.lines[$index]?.taxAmount) }}</span>
              </template>
            </el-table-column>
            <el-table-column v-if="canViewPurPrice" label="含税金额" width="110" align="right">
              <template #default="{ $index }">
                <span class="font-mono font-medium text-blue-600">{{ formatMoney(linePricing.lines[$index]?.amountWithTax) }}</span>
              </template>
            </el-table-column>
            <el-table-column label="交期(天)" width="85" align="center">
              <template #default="{ row }">
                <el-input-number v-if="!readonly" v-model="row.leadTimeDays" :min="0" :controls="false" size="small" style="width: 68px" />
                <span v-else>{{ row.leadTimeDays }} 天</span>
              </template>
            </el-table-column>
            <el-table-column label="备注" min-width="120">
              <template #default="{ row }">
                <el-input v-if="!readonly" v-model="row.remark" size="small" />
                <span v-else>{{ row.remark || '-' }}</span>
              </template>
            </el-table-column>
            <el-table-column v-if="!readonly" label="操作" width="95" align="center" fixed="right">
              <template #default="{ $index }">
                <el-button link type="primary" size="small" @click="addTierLine($index)">+阶梯</el-button>
                <el-button link type="danger" size="small" :disabled="form.items.length <= 1" @click="form.items.splice($index, 1)">删</el-button>
              </template>
            </el-table-column>
          </el-table>

          <div class="mt-3 flex flex-wrap items-center justify-end gap-6 rounded-md border border-slate-200/80 bg-slate-50 px-4 py-2.5 text-sm">
            <div
              v-for="(item, idx) in totalBarItems"
              :key="idx"
              :class="item.highlight ? 'text-base text-blue-700' : item.muted ? 'text-gray-500' : 'text-gray-700'"
            >
              <span>{{ item.label }}：</span>
              <span class="tabular-nums" :class="item.highlight ? 'font-bold' : 'font-semibold'">{{ item.value }}</span>
            </div>
          </div>

          <DocAuditInfo v-if="currentDetail" :doc="currentDetail" />
        </el-tab-pane>

        <el-tab-pane v-if="currentDetail?.id" label="凭证附件" name="attachments">
          <DocAttachmentsPanel
            v-if="activeTab === 'attachments'"
            bill-type="pur_quote"
            :bill-id="currentDetail.id"
            :bill-no="currentDetail.billNo"
            :readonly="readonly"
          />
        </el-tab-pane>

        <el-tab-pane v-if="currentDetail?.id" label="关联追溯" name="trace">
          <DocTraceGraph v-if="activeTab === 'trace'" bill-type="pur_quote" :bill-id="currentDetail.id" embedded />
        </el-tab-pane>

        <el-tab-pane v-if="currentDetail?.id" label="操作日志" name="logs">
          <DocLogsPanel v-if="activeTab === 'logs'" bill-type="pur_quote" :bill-id="currentDetail.id" />
        </el-tab-pane>
      </el-tabs>
    </div>
  </div>
</template>

<style scoped>
.erp-doc-body-tabs :deep(.el-tabs__header) {
  margin-bottom: 12px;
}
</style>
