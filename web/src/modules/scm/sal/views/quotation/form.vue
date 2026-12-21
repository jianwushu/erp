<script setup lang="ts">
/**
 * 销售报价表单主体（新建 / 编辑共用，专属页面 edit/index.vue 使用）。
 * 通过 defineExpose 暴露 save/isDirty；保存成功后 emit('saved', detail) 由页面跳转回列表。
 */
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { ElMessage } from 'element-plus'
import { useAuthStore } from '@/kernel/stores/auth'
import {
  calcDocPricing,
  DocAttachmentsPanel,
  DocAuditInfo,
  DocColumnSelector,
  DocLogsPanel,
  DocTraceGraph,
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
  todayStr,
  updateQuotation,
  type SalCurrencyOption,
  type SalCustomerOption,
  type SalItemOption,
  type SalOrgDept,
  type SalOrgUser,
  type SalQuotation,
  type SalTaxRateOption,
} from '../../api'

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
}>()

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
    { key: 'item', label: '物料编码/名称', group: '核心字段', locked: true },
    { key: 'qty', label: '报价数量', group: '核心字段', locked: true },
    { key: 'price', label: '未税单价', group: '价税财务', defaultVisible: true },
    { key: 'priceWithTax', label: '含税单价', group: '价税财务', defaultVisible: true },
    { key: 'taxRate', label: '税率(%)', group: '价税财务', defaultVisible: true },
    { key: 'discountRate', label: '折扣(%)', group: '价税财务', defaultVisible: false },
    { key: 'amount', label: '未税金额', group: '价税财务', defaultVisible: true },
    { key: 'taxAmount', label: '税额', group: '价税财务', defaultVisible: false },
    { key: 'amountWithTax', label: '含税金额', group: '价税财务', defaultVisible: true },
    { key: 'deliveryDate', label: '交货日期', group: '交付', defaultVisible: true },
    { key: 'remark', label: '行备注', group: '其他信息', defaultVisible: false },
  ],
  [
    { key: 'all', label: '全部', keys: '*' },
    { key: 'compact', label: '精简', keys: ['item', 'qty', 'priceWithTax', 'amountWithTax'] },
    { key: 'finance', label: '价税财务', keys: ['item', 'qty', 'price', 'priceWithTax', 'taxRate', 'discountRate', 'amount', 'taxAmount', 'amountWithTax'] },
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
  emit('loaded', null)
  initialSnapshot = snapshot()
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
  const arr: DocTotalItem[] = [
    { label: '明细行数', value: form.items.length },
    { label: '报价总数量', value: formatQty(form.items.reduce((a, l) => a + (Number(l.qty) || 0), 0)) },
  ]
  if (canViewSalPrice.value && localPricing.value) {
    arr.push(
      { label: '未税金额', value: `¥${formatMoney(localPricing.value.amount)}` },
      { label: '税额', value: `¥${formatMoney(localPricing.value.taxAmount)}`, muted: true },
      { label: '价税合计', value: `¥${formatMoney(localPricing.value.amountWithTax)}`, highlight: true },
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
    ElMessage.warning('请选择客户')
    return null
  }
  const validLines = form.items.filter((l) => l.itemId && Number(l.qty) > 0)
  if (!validLines.length) {
    ElMessage.warning('请至少录入一条有效报价明细')
    return null
  }
  saving.value = true
  try {
    const payload = buildPayload()
    let res: SalQuotation
    if (!props.orderId) {
      res = await createQuotation(payload)
      ElMessage.success('销售报价单创建成功')
    } else {
      res = await updateQuotation(props.orderId, payload)
      ElMessage.success('销售报价单已更新')
    }
    initialSnapshot = snapshot()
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

function itemLabelOf(itemId?: string): string {
  if (!itemId) return '-'
  const it = itemMap.value.get(itemId)
  return it ? `${it.itemCode} ${it.itemName}` : itemId
}

function isDirty(): boolean {
  if (props.readonly) return false
  return snapshot() !== initialSnapshot
}

defineExpose({ handleSave, isDirty, saving })
</script>

<template>
  <div v-loading="loading" class="space-y-3">
    <div class="rounded-lg border border-gray-200 bg-white px-4 pt-3.5 pb-3">
      <el-form :model="form" label-width="84px" size="small" :disabled="readonly">
        <div class="grid grid-cols-1 gap-x-4 md:grid-cols-4">
          <el-form-item label="客户" required>
            <el-select v-model="form.customerId" filterable placeholder="选择客户" style="width: 100%" @change="onCustomerChange">
              <el-option v-for="c in customers" :key="c.id" :label="`${c.customerCode} ${c.customerName}`" :value="c.id" />
            </el-select>
          </el-form-item>
          <el-form-item label="报价日期">
            <el-date-picker v-model="form.billDate" type="date" value-format="YYYY-MM-DD" style="width: 100%" />
          </el-form-item>
          <el-form-item label="有效期从">
            <el-date-picker v-model="form.validFrom" type="date" value-format="YYYY-MM-DD" style="width: 100%" />
          </el-form-item>
          <el-form-item label="有效期至">
            <el-date-picker v-model="form.validTo" type="date" value-format="YYYY-MM-DD" style="width: 100%" />
          </el-form-item>
          <el-form-item label="销售部门">
            <el-select v-model="form.deptId" filterable clearable placeholder="选择销售部门" style="width: 100%">
              <el-option v-for="d in orgDepts" :key="d.id" :label="d.name" :value="d.id" />
            </el-select>
          </el-form-item>
          <el-form-item label="销售员">
            <el-select v-model="form.ownerId" filterable clearable placeholder="默认当前用户" style="width: 100%">
              <el-option v-for="u in orgUsers" :key="u.id" :label="u.nickname || u.username" :value="u.id" />
            </el-select>
          </el-form-item>
          <el-form-item label="币种">
            <el-select v-model="form.currencyCode" style="width: 100%">
              <el-option v-for="c in currencies" :key="c.currencyCode" :label="`${c.currencyCode} ${c.currencyName}`" :value="c.currencyCode" />
              <el-option v-if="!currencies.length" label="CNY 人民币" value="CNY" />
            </el-select>
          </el-form-item>
          <el-form-item label="汇率">
            <el-input v-model="form.exchangeRate" />
          </el-form-item>
          <el-form-item label="整单备注" class="md:col-span-4">
            <el-input v-model="form.remark" placeholder="备注说明" />
          </el-form-item>
        </div>
      </el-form>
      <div v-if="currentDetail" class="mt-1.5 border-t border-gray-100 pt-2.5 text-xs text-gray-500">
        <div class="flex flex-wrap items-center gap-x-4 gap-y-1">
          <span>来源：<b class="font-medium text-gray-700">{{ metaOf(SOURCE_CHANNEL_OPTIONS, currentDetail.sourceChannel || 'manual').label }}</b></span>
          <span class="tabular-nums">
            预估毛利(未税)：<b class="font-medium text-gray-700">¥{{ formatMoney(currentDetail.estProfit) }}</b>
            ({{ Number(currentDetail.estMarginRate || 0).toFixed(2) }}%，成本 ¥{{ formatMoney(currentDetail.estCost) }})
          </span>
        </div>
      </div>
    </div>

    <div class="rounded-lg border border-gray-200 bg-white px-4 py-3">
      <el-tabs v-model="activeTab" class="erp-doc-body-tabs">
        <el-tab-pane label="单据明细" name="items">
          <div class="flex flex-wrap items-center justify-between gap-2">
            <div class="flex items-center gap-2">
              <el-button v-if="!readonly" size="small" type="primary" plain @click="form.items.push(emptyLine())">
                + 添加明细行
              </el-button>
              <TaxModeSwitch
                v-model="form.taxIncluded"
                :disabled="readonly"
                @change="(_, prev) => syncPricesOnTaxModeChange(form.items, prev, undefined, form.exchangeRate)"
              />
              <span class="text-xs text-gray-400">· 币种 {{ form.currencyCode }}</span>
            </div>
            <DocColumnSelector
              v-model="lineVisibleKeys"
              :columns="lineColumns"
              :presets="linePresets"
              :active-preset="lineActivePreset"
              @apply-preset="applyLinePreset"
              @reset="resetLineColumns"
            />
          </div>

          <el-table :data="form.items" border stripe size="small">
            <el-table-column type="index" label="#" width="45" align="center" />
            <el-table-column label="物料" min-width="200">
              <template #default="{ row }">
                <span v-if="readonly" class="text-sm">{{ itemLabelOf(row.itemId) }}</span>
                <el-select v-else v-model="row.itemId" filterable placeholder="选择物料" style="width: 100%" @change="onItemChange(row)">
                  <el-option v-for="it in items" :key="it.id" :label="`${it.itemCode} ${it.itemName}`" :value="it.id" />
                </el-select>
              </template>
            </el-table-column>
            <el-table-column label="数量" width="100" align="right">
              <template #default="{ row }">
                <span v-if="readonly" class="tabular-nums font-medium">{{ formatQty(row.qty) }}</span>
                <el-input v-else v-model="row.qty" size="small" />
              </template>
            </el-table-column>
            <el-table-column v-if="isColVisible('deliveryDate')" label="交货日期" width="135">
              <template #default="{ row }">
                <span v-if="readonly" class="tabular-nums">{{ row.deliveryDate || '-' }}</span>
                <el-date-picker v-else v-model="row.deliveryDate" type="date" value-format="YYYY-MM-DD" size="small" style="width: 100%" />
              </template>
            </el-table-column>
            <el-table-column v-if="canViewSalPrice" label="底价(未税)" width="95" align="right">
              <template #default="{ row }">
                <span class="font-mono text-gray-400">{{ row.floorPrice && Number(row.floorPrice) > 0 ? formatPrice(row.floorPrice) : '-' }}</span>
              </template>
            </el-table-column>
            <el-table-column v-if="canViewSalPrice" label="价格来源" width="115" align="center">
              <template #default="{ row }">
                <el-tag :type="metaOf(PRICE_SOURCE_OPTIONS, row.priceSource || 'manual').type" size="small" effect="plain">
                  {{ metaOf(PRICE_SOURCE_OPTIONS, row.priceSource || 'manual').label }}
                </el-tag>
              </template>
            </el-table-column>
            <el-table-column v-if="canViewSalPrice && isColVisible('price')" label="未税单价" width="115" align="right">
              <template #default="{ row, $index }">
                <el-input v-if="!readonly && !form.taxIncluded" v-model="row.price" size="small" @input="row.priceSource = 'manual'" />
                <span v-else class="tabular-nums">{{ formatPrice(localPricing?.lines[$index]?.price ?? row.price) }}</span>
              </template>
            </el-table-column>
            <el-table-column v-if="canViewSalPrice && isColVisible('priceWithTax')" label="含税单价" width="115" align="right">
              <template #default="{ row, $index }">
                <el-input v-if="!readonly && form.taxIncluded" v-model="row.priceWithTax" size="small" @input="row.priceSource = 'manual'" />
                <span v-else class="tabular-nums">{{ formatPrice(localPricing?.lines[$index]?.priceWithTax ?? row.priceWithTax) }}</span>
              </template>
            </el-table-column>
            <el-table-column v-if="isColVisible('taxRate')" label="税率%" width="80" align="right">
              <template #default="{ row }">
                <span v-if="readonly" class="tabular-nums">{{ row.taxRate }}%</span>
                <el-input v-else v-model="row.taxRate" size="small" />
              </template>
            </el-table-column>
            <el-table-column v-if="isColVisible('discountRate')" label="折扣%" width="75" align="right">
              <template #default="{ row }">
                <span v-if="readonly" class="tabular-nums">{{ row.discountRate || 0 }}%</span>
                <el-input v-else v-model="row.discountRate" size="small" />
              </template>
            </el-table-column>
            <el-table-column v-if="canViewSalPrice && isColVisible('amount')" label="未税金额" width="110" align="right">
              <template #default="{ $index }"><span class="tabular-nums">{{ formatMoney(localPricing?.lines[$index]?.amount) }}</span></template>
            </el-table-column>
            <el-table-column v-if="canViewSalPrice && isColVisible('taxAmount')" label="税额" width="95" align="right">
              <template #default="{ $index }"><span class="tabular-nums text-gray-500">{{ formatMoney(localPricing?.lines[$index]?.taxAmount) }}</span></template>
            </el-table-column>
            <el-table-column v-if="canViewSalPrice && isColVisible('amountWithTax')" label="含税金额" width="115" align="right">
              <template #default="{ $index }"><span class="font-medium tabular-nums">{{ formatMoney(localPricing?.lines[$index]?.amountWithTax) }}</span></template>
            </el-table-column>
            <el-table-column v-if="isColVisible('remark')" label="行备注" min-width="130">
              <template #default="{ row }">
                <span v-if="readonly">{{ row.remark || '-' }}</span>
                <el-input v-else v-model="row.remark" size="small" />
              </template>
            </el-table-column>
            <el-table-column v-if="!readonly" label="" width="55" align="center" fixed="right">
              <template #default="{ $index }">
                <el-button link type="danger" :disabled="form.items.length <= 1" @click="form.items.splice($index, 1)">删</el-button>
              </template>
            </el-table-column>
          </el-table>

          <div class="mt-3 flex flex-wrap items-center justify-between gap-4 rounded-md border border-slate-200/80 bg-slate-50 px-4 py-2.5 text-sm">
            <div class="text-xs text-gray-500">销售报价明细合计</div>
            <div class="flex flex-wrap items-center gap-6">
              <div
                v-for="(item, idx) in totalBarItems"
                :key="idx"
                :class="item.highlight ? 'text-base text-blue-700' : item.muted ? 'text-gray-500' : 'text-gray-700'"
              >
                <span>{{ item.label }}：</span>
                <span class="tabular-nums" :class="item.highlight ? 'font-bold' : 'font-semibold'">{{ item.value }}</span>
              </div>
            </div>
          </div>
          <DocAuditInfo v-if="currentDetail" :doc="currentDetail" />
        </el-tab-pane>
        <el-tab-pane v-if="currentDetail" label="凭证附件" name="attachments">
          <DocAttachmentsPanel
            v-if="activeTab === 'attachments'"
            bill-type="sal_quotation"
            :bill-id="currentDetail.id"
            :bill-no="currentDetail.billNo"
            :readonly="readonly"
          />
        </el-tab-pane>
        <el-tab-pane v-if="currentDetail" label="关联追溯" name="trace">
          <DocTraceGraph v-if="activeTab === 'trace'" bill-type="sal_quotation" :bill-id="currentDetail.id" embedded />
        </el-tab-pane>
        <el-tab-pane v-if="currentDetail" label="操作日志" name="logs">
          <DocLogsPanel v-if="activeTab === 'logs'" bill-type="sal_quotation" :bill-id="currentDetail.id" />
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
