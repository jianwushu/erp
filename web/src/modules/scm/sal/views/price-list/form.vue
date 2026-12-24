<script setup lang="ts">
/**
 * 销售价目表表单主体（新建 / 编辑共用，专属页面 edit/index.vue 使用）。
 * 通过 defineExpose 暴露 save/isDirty；保存成功后 emit('saved', detail) 由页面跳转回列表。
 */
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import {
  calcDocPricing,
  calcUnitPricePair,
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
import { unwrapList, type MdmItem } from '@/modules/mdm/api'
import {
  addDaysStr,
  createPriceList,
  formatDate,
  formatMoney,
  formatPrice,
  formatQty,
  getPriceList,
  listSalOrgOptions,
  submitPriceList,
  todayStr,
  updatePriceList,
  type SalCustomerOption,
  type SalPriceList,
} from '../../api'

const props = withDefaults(
  defineProps<{
    /** 空表示新建，否则为编辑/查看的价目表 ID */
    orderId?: string
    /** 是否只读查看模式 */
    readonly?: boolean
  }>(),
  { orderId: '', readonly: false },
)

const emit = defineEmits<{
  (e: 'saved', detail: SalPriceList): void
  (e: 'loaded', detail: SalPriceList | null): void
  (e: 'loading', v: boolean): void
  (e: 'dirtyChange', dirty: boolean): void
}>()

const { canViewSalPrice } = useFieldPerm()

const loading = ref(false)
const saving = ref(false)

const customers = ref<SalCustomerOption[]>([])
const items = ref<MdmItem[]>([])
const itemMap = computed(() => new Map(items.value.map((it) => [it.id, it])))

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
    { key: 'item', label: '物料编码/名称', group: '核心字段', locked: true },
    { key: 'minQty', label: '起订量', group: '核心字段', defaultVisible: true },
    { key: 'price', label: '未税售价', group: '价税财务', defaultVisible: true },
    { key: 'priceWithTax', label: '含税售价', group: '价税财务', defaultVisible: true },
    { key: 'taxRate', label: '税率(%)', group: '价税财务', defaultVisible: true },
    { key: 'floorPrice', label: '未税底价', group: '底价控制', defaultVisible: true },
    { key: 'floorPriceWithTax', label: '含税底价', group: '底价控制', defaultVisible: false },
    { key: 'remark', label: '行备注', group: '其他信息', defaultVisible: false },
  ],
  [
    { key: 'all', label: '全部', keys: '*' },
    { key: 'compact', label: '精简', keys: ['item', 'minQty', 'priceWithTax', 'floorPrice'] },
    { key: 'floor', label: '底价控制', keys: ['item', 'minQty', 'price', 'floorPrice', 'floorPriceWithTax'] },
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

function onItemChange(line: FormLine) {
  const it = itemMap.value.get(line.itemId)
  if (it) {
    line.unitId = it.baseUnitId
    // 物料主档参考销售价统一为未税口径，按税率同步反算含税售价
    if (!Number(line.price) && !Number(line.priceWithTax) && it.refSalPrice) {
      const pair = calcUnitPricePair(it.refSalPrice, 0, line.taxRate || '13', false)
      line.price = pair.price
      line.priceWithTax = pair.priceWithTax
    }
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
    const detail = await getPriceList(id)
    currentDetail.value = detail
    emit('loaded', detail)
    Object.assign(form, {
      name: detail.name || '',
      customerId: detail.customerId || '',
      priceLevel: detail.priceLevel || '',
      currencyCode: detail.currencyCode || 'CNY',
      taxIncluded: detail.taxIncluded,
      effectiveFrom: formatDate(detail.effectiveFrom),
      effectiveTo: detail.effectiveTo ? formatDate(detail.effectiveTo) : '',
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
  const iRes = (orgRes?.items || []) as unknown as MdmItem[]
  customers.value = orgRes?.customers || []
  items.value = unwrapList<MdmItem>(iRes)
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
  const arr: DocTotalItem[] = [
    { label: '明细行数', value: form.items.length },
    { label: '计价口径', value: form.taxIncluded ? '含税' : '未税' },
  ]
  if (canViewSalPrice.value && localPricing.value) {
    arr.push(
      { label: '参考未税合计', value: `¥${formatMoney(localPricing.value.amount)}` },
      { label: '参考价税合计', value: `¥${formatMoney(localPricing.value.amountWithTax)}`, highlight: true },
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
    ElMessage.warning('请指定专属客户或客户价格等级')
    return null
  }
  const validLines = form.items.filter((l) => l.itemId)
  if (!validLines.length) {
    ElMessage.warning('请至少录入一条有效价目明细')
    return null
  }
  saving.value = true
  try {
    const payload = buildPayload()
    let res: SalPriceList
    if (!props.orderId) {
      res = await createPriceList(payload)
      ElMessage.success('销售价目表创建成功')
    } else {
      res = await updatePriceList(props.orderId, payload)
      ElMessage.success('销售价目表已更新')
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
    ? `确认提交销售价目表「${currentDetail.value.billNo}」审批？`
    : '确认保存并提交此销售价目表审批？'
  await ElMessageBox.confirm(tip, '提交审批')
  const res = await save()
  if (!res) return false
  const submitRes = await submitPriceList(res.id)
  ElMessage.success(submitRes.docStatus === 'pending' ? '已提交审批，等待审批人处理' : '无审批流，已直接生效')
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
  return customers.value.find((c) => c.id === form.customerId)?.customerName || ''
})

defineExpose({ handleSave, handleSubmit, isDirty, reload, saving })
</script>

<template>
  <div v-loading="loading" class="space-y-3">
    <DocHeaderCard :closed="currentDetail?.closed" :close-reason="currentDetail?.closeReason" :audit-doc="currentDetail">
      <DocKvField label="价目表名称" :readonly="readonly" :value="form.name">
        <el-input v-model="form.name" placeholder="如 2026 年 VIP 客户价" />
      </DocKvField>
      <DocKvField label="专属客户" :readonly="readonly" :value="customerViewLabel || '按等级生效'">
        <el-select v-model="form.customerId" clearable filterable placeholder="留空则按等级" style="width: 100%">
          <el-option v-for="c in customers" :key="c.id" :label="c.customerName" :value="c.id" />
        </el-select>
      </DocKvField>
      <DocKvField
        label="客户价格等级"
        :readonly="readonly"
        :locked="!readonly && Boolean(form.customerId)"
        :value="form.priceLevel"
      >
        <el-input v-model="form.priceLevel" placeholder="如 VIP / A / B" :disabled="Boolean(form.customerId)" />
      </DocKvField>
      <DocKvField label="币种" :readonly="readonly" mono :value="form.currencyCode">
        <el-input v-model="form.currencyCode" />
      </DocKvField>

      <DocKvField label="生效日期" :readonly="readonly" mono :value="form.effectiveFrom">
        <el-date-picker v-model="form.effectiveFrom" type="date" value-format="YYYY-MM-DD" style="width: 100%" />
      </DocKvField>
      <DocKvField label="失效日期" :readonly="readonly" mono :value="form.effectiveTo">
        <el-date-picker v-model="form.effectiveTo" type="date" value-format="YYYY-MM-DD" clearable style="width: 100%" />
      </DocKvField>
      <DocKvField label="计价口径" :readonly="readonly" :value="form.taxIncluded ? '含税' : '未税'">
        <TaxModeSwitch v-model="form.taxIncluded" label="" @change="onTaxModeChange" />
      </DocKvField>
      <DocKvField label="整单备注" :readonly="readonly" :value="form.remark">
        <el-input v-model="form.remark" placeholder="备注说明" />
      </DocKvField>
    </DocHeaderCard>

    <DocBodyCard
      v-model="activeTab"
      bill-type="sal_price_list"
      :bill-id="currentDetail?.id"
      :bill-no="currentDetail?.billNo"
      :readonly="readonly"
      items-label="价目明细"
      :items-count="form.items.length"
    >
      <template #toolbar>
        <div class="flex flex-wrap items-center gap-2">
          <span class="text-xs text-slate-400">维护标准售价与最低限价（底价），录单低于底价将标红并触发特批</span>
        </div>
        <div class="ml-auto flex items-center gap-2">
          <el-button v-if="!readonly" size="small" class="!border-dashed" @click="form.items.push(emptyLine())">
            + 新增明细行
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
        <el-table-column label="物料" min-width="210" fixed="left">
          <template #default="{ row }">
            <span v-if="readonly" class="text-sm font-medium text-gray-900">{{ itemLabelOf(row.itemId) }}</span>
            <el-select v-else v-model="row.itemId" filterable placeholder="选择物料" style="width: 100%" @change="onItemChange(row)">
              <el-option v-for="it in items" :key="it.id" :label="`${it.itemCode} ${it.itemName}`" :value="it.id" />
            </el-select>
          </template>
        </el-table-column>
        <el-table-column v-if="isColVisible('minQty')" label="起订量" width="100" align="right">
          <template #default="{ row }">
            <span v-if="readonly" class="tabular-nums">{{ formatQty(row.minQty) }}</span>
            <el-input v-else v-model="row.minQty" size="small" />
          </template>
        </el-table-column>
        <el-table-column v-if="canViewSalPrice && isColVisible('price')" label="未税售价" width="115" align="right">
          <template #default="{ row, $index }">
            <el-input v-if="!readonly && !form.taxIncluded" v-model="row.price" size="small" />
            <span v-else class="tabular-nums">{{ formatPrice(localPricing?.lines[$index]?.price ?? row.price) }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="canViewSalPrice && isColVisible('priceWithTax')" label="含税售价" width="115" align="right">
          <template #default="{ row, $index }">
            <el-input v-if="!readonly && form.taxIncluded" v-model="row.priceWithTax" size="small" />
            <span v-else class="tabular-nums">{{ formatPrice(localPricing?.lines[$index]?.priceWithTax ?? row.priceWithTax) }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="isColVisible('taxRate')" label="税率%" width="80" align="right">
          <template #default="{ row }">
            <span v-if="readonly" class="tabular-nums">{{ row.taxRate }}%</span>
            <el-input v-else v-model="row.taxRate" size="small" />
          </template>
        </el-table-column>
        <el-table-column v-if="canViewSalPrice && isColVisible('floorPrice')" label="未税底价" width="115" align="right">
          <template #default="{ row }">
            <el-input v-if="!readonly && !form.taxIncluded" v-model="row.floorPrice" size="small" />
            <span v-else class="tabular-nums text-red-600">{{ formatPrice(floorPair(row).price) }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="canViewSalPrice && isColVisible('floorPriceWithTax')" label="含税底价" width="115" align="right">
          <template #default="{ row }">
            <el-input v-if="!readonly && form.taxIncluded" v-model="row.floorPriceWithTax" size="small" />
            <span v-else class="tabular-nums text-gray-600">{{ formatPrice(floorPair(row).priceWithTax) }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="isColVisible('remark')" label="行备注" min-width="130">
          <template #default="{ row }">
            <span v-if="readonly">{{ row.remark || '—' }}</span>
            <el-input v-else v-model="row.remark" size="small" placeholder="备注" />
          </template>
        </el-table-column>
        <el-table-column v-if="!readonly" label="操作" width="55" align="center" fixed="right">
          <template #default="{ $index }">
            <el-button link type="danger" :disabled="form.items.length <= 1" @click="form.items.splice($index, 1)">删</el-button>
          </template>
        </el-table-column>
      </el-table>

      <template #footer-left>
        <span>共 <strong class="font-semibold text-slate-900">{{ form.items.length }}</strong> 行明细 · 计价口径 {{ form.taxIncluded ? '含税' : '未税' }}</span>
      </template>

      <template #footer-right>
        <span
          v-for="(item, idx) in totalBarItems.filter((x) => x.label !== '明细行数' && x.label !== '计价口径')"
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
