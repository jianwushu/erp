<script setup lang="ts">
import { hasPerm } from '@/kernel/directives/perm'
/**
 * 销售订单变更表单主体（新建 / 查看共用；专属页面 edit/index.vue 使用）。
 * 后端无更新接口，新建保存成功即创建变更草稿并返回列表；传入 changeId 时按只读详情展示。
 */
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { ElMessage } from 'element-plus'
import {
  calcDocPricing,
  DocHeaderCard,
  DocKvField,
  DocBodyCard,
  DocColumnSelector,
  RemoteSelect,
  TaxRateSelect,
  useColumnConfig,
  useFieldPerm,
  type DocTotalItem,
  type RemoteSelectFallback,
} from '@/erp-kit'
import {
  createOrderChange,
  formatDate,
  formatMoney,
  formatPrice,
  formatQty,
  getOrder,
  getOrderChange,
  listOrders,
  listSalOrgOptions,
  pageSalItemOptions,
  todayStr,
  type SalItemOption,
  type SalOrder,
  type SalOrderChange,
  type SalTaxRateOption,
} from '@/modules/erp/sal/api'

const props = withDefaults(
  defineProps<{
    /** 可选：查看的变更单 ID（有值时按只读详情展示） */
    changeId?: string
    /** 可选：预选源销售订单 ID（来自 /sal/order-change/edit?orderId=xxx） */
    orderId?: string
    /** 是否只读查看模式 */
    readonly?: boolean
  }>(),
  { changeId: '', orderId: '', readonly: false },
)

const emit = defineEmits<{
  (e: 'saved', doc: SalOrderChange): void
  (e: 'loaded', detail: SalOrderChange | null): void
  (e: 'loading', v: boolean): void
  (e: 'dirtyChange', dirty: boolean): void
}>()

const { t } = useI18n()
const router = useRouter()
const { canViewSalPrice } = useFieldPerm()

const loading = ref(false)
const saving = ref(false)
const approvedOrders = ref<SalOrder[]>([])
const taxRates = ref<SalTaxRateOption[]>([])

function fetchItemPage(params: { keyword: string; page: number; pageSize: number }) {
  return pageSalItemOptions(params)
}

function lineItemFallback(row: ChangeFormLine): RemoteSelectFallback | null {
  if (!row.itemId || !row.itemLabel) return null
  return { value: row.itemId, label: row.itemLabel }
}

interface ChangeFormLine {
  changeType: 'modify' | 'add'
  orderItemId?: string
  itemId: string
  itemLabel: string
  unitId: string
  oldQty: string
  executedQty: string
  newQty: string
  oldPrice: string
  newPrice: string
  oldPriceWithTax: string
  newPriceWithTax: string
  oldTaxRate: string
  newTaxRate: string
  oldExpectedDate: string
  newExpectedDate: string
  oldClosed: boolean
  newClosed: boolean
  remark: string
}

const selectedOrder = ref<SalOrder | null>(null)
const currentDetail = ref<SalOrderChange | null>(null)
const activeTab = ref('items')

const form = reactive({
  orderId: '',
  billDate: todayStr(),
  changeReason: '',
  remark: '',
  items: [] as ChangeFormLine[],
})

let initialSnapshot = ''

function snapshot(): string {
  return JSON.stringify(form)
}

const {
  columns: lineColumns,
  presets: linePresets,
  visibleKeys: lineVisibleKeys,
  activePresetKey: lineActivePreset,
  isVisible: isColVisible,
  applyPreset: applyLinePreset,
  resetColumns: resetLineColumns,
} = useColumnConfig(
  'sal_order_change_form_lines',
  [
    { key: 'item', get label() { return t('sal.common.itemCodeName') }, get group() { return t('sal.common.colGroup.core') }, locked: true },
    { key: 'changeType', get label() { return t('sal.orderChange.colChangeType') }, get group() { return t('sal.common.colGroup.core') }, defaultVisible: true },
    { key: 'oldQty', get label() { return t('sal.orderChange.colOldQty') }, get group() { return t('sal.common.colGroup.qtyDelivery') }, defaultVisible: true },
    { key: 'newQty', get label() { return t('sal.orderChange.colNewQty') }, get group() { return t('sal.common.colGroup.qtyDelivery') }, defaultVisible: true },
    { key: 'executedQty', get label() { return t('sal.orderChange.colExecutedQty') }, get group() { return t('sal.common.colGroup.qtyDelivery') }, defaultVisible: true },
    { key: 'oldPriceWithTax', get label() { return t('sal.orderChange.colOldPriceWithTax') }, get group() { return t('sal.common.colGroup.price') }, defaultVisible: true },
    { key: 'newPriceWithTax', get label() { return t('sal.orderChange.colNewPriceWithTax') }, get group() { return t('sal.common.colGroup.price') }, defaultVisible: true },
    { key: 'newExpectedDate', get label() { return t('sal.orderChange.colNewExpectedDate') }, get group() { return t('sal.common.colGroup.qtyDelivery') }, defaultVisible: true },
    { key: 'remark', get label() { return t('sal.common.lineRemark') }, get group() { return t('sal.common.colGroup.other') }, defaultVisible: false },
  ],
  [
    { key: 'all', get label() { return t('sal.common.preset.all') }, keys: '*' },
    { key: 'compact', get label() { return t('sal.common.preset.compact') }, keys: ['item', 'changeType', 'oldQty', 'newQty', 'newPriceWithTax'] },
    { key: 'qty', get label() { return t('sal.common.preset.qtyDelivery') }, keys: ['item', 'changeType', 'oldQty', 'newQty', 'executedQty', 'newExpectedDate'] },
  ],
)

const createPricing = computed(() => {
  try {
    return calcDocPricing({
      taxIncluded: selectedOrder.value?.taxIncluded ?? true,
      exchangeRate: selectedOrder.value?.exchangeRate || '1',
      lines: form.items.map((l) => ({
        qty: l.newQty || '0',
        price: l.newPrice || '0',
        priceWithTax: l.newPriceWithTax || '0',
        taxRate: l.newTaxRate || '0',
        discountRate: '0',
      })),
    })
  } catch {
    return null
  }
})

const createTotals = computed<DocTotalItem[]>(() => {
  const arr: DocTotalItem[] = [
    { label: t('sal.orderChange.changeLineCount'), value: form.items.length },
    { label: t('sal.orderChange.oldTotalQty'), value: formatQty(selectedOrder.value?.totalQty) },
  ]
  if (canViewSalPrice.value && createPricing.value) {
    arr.push(
      { label: t('sal.orderChange.newTotalAmountWithTax'), value: `¥${formatMoney(createPricing.value.amountWithTax)}`, highlight: true },
    )
  }
  return arr
})

async function loadRefs() {
  const [ordRes, orgRes] = await Promise.all([
    hasPerm('sal:order:list')
      ? listOrders({ docStatus: 'approved', page: 1, pageSize: 200 }).catch(() => ({ list: [] as SalOrder[] }))
      : Promise.resolve({ list: [] as SalOrder[] }),
    listSalOrgOptions(['taxRates']).catch(() => ({ taxRates: [] as SalTaxRateOption[] })),
  ])
  approvedOrders.value = (ordRes.list || []).filter((o: SalOrder) => !o.closed)
  taxRates.value = orgRes?.taxRates || []
}

async function onSelectOrder(orderId: string) {
  if (!orderId) {
    selectedOrder.value = null
    form.items = []
    return
  }
  loading.value = true
  emit('loading', true)
  try {
    const detail = await getOrder(orderId)
    selectedOrder.value = detail
    form.items = (detail.items || []).map((it) => ({
      changeType: 'modify',
      orderItemId: it.id,
      itemId: it.itemId,
      itemLabel: `${it.itemCode || ''} ${it.itemName || ''}`.trim(),
      unitId: it.unitId || '',
      oldQty: String(it.qty ?? '0'),
      executedQty: String(it.executedQty ?? '0'),
      newQty: String(it.qty ?? '0'),
      oldPrice: String(it.price ?? '0'),
      newPrice: String(it.price ?? '0'),
      oldPriceWithTax: String(it.priceWithTax ?? '0'),
      newPriceWithTax: String(it.priceWithTax ?? '0'),
      oldTaxRate: String(it.taxRate ?? '13'),
      newTaxRate: String(it.taxRate ?? '13'),
      oldExpectedDate: it.expectedDate ? formatDate(it.expectedDate) : '',
      newExpectedDate: it.expectedDate ? formatDate(it.expectedDate) : '',
      oldClosed: Boolean(it.closed),
      newClosed: Boolean(it.closed),
      remark: it.remark || '',
    }))
  } finally {
    loading.value = false
    emit('loading', false)
  }
}

async function loadChangeDetail(id: string) {
  loading.value = true
  emit('loading', true)
  try {
    const detail = await getOrderChange(id)
    currentDetail.value = detail
    emit('loaded', detail)
    initialSnapshot = snapshot()
    emit('dirtyChange', false)
  } finally {
    loading.value = false
    emit('loading', false)
  }
}

function resetForCreate() {
  form.orderId = ''
  form.billDate = todayStr()
  form.changeReason = ''
  form.remark = ''
  form.items = []
  selectedOrder.value = null
  currentDetail.value = null
  activeTab.value = 'items'
  emit('loaded', null)
  initialSnapshot = snapshot()
  emit('dirtyChange', false)
}

function addNewLine() {
  form.items.push({
    changeType: 'add',
    itemId: '',
    itemLabel: '',
    unitId: '',
    oldQty: '0',
    executedQty: '0',
    newQty: '1',
    oldPrice: '0',
    newPrice: '0',
    oldPriceWithTax: '0',
    newPriceWithTax: '0',
    oldTaxRate: '13',
    newTaxRate: '13',
    oldExpectedDate: '',
    newExpectedDate: '',
    oldClosed: false,
    newClosed: false,
    remark: '',
  })
}

function onNewLineItemSelected(line: ChangeFormLine, info: SalItemOption | null) {
  if (!info) return
  line.unitId = info.baseUnitId || ''
  line.itemLabel = `${info.itemCode} ${info.itemName}`
  if (info.refSalPrice && Number(line.newPrice) === 0 && Number(line.newPriceWithTax) === 0) {
    const res = calcDocPricing({
      taxIncluded: false,
      exchangeRate: 1,
      lines: [{ qty: 1, price: info.refSalPrice, taxRate: line.newTaxRate || 0 }],
    })
    const first = res.lines[0]
    line.newPrice = first?.price || String(info.refSalPrice)
    line.newPriceWithTax = first?.priceWithTax || String(info.refSalPrice)
  }
}

function changeTypeLabel(tpe?: string): string {
  if (tpe === 'add') return t('sal.order.changeTypeAdd')
  if (tpe === 'cancel') return t('sal.order.changeTypeCancel')
  return t('sal.order.changeTypeModify')
}

async function save(): Promise<SalOrderChange | null> {
  if (!form.orderId) {
    ElMessage.warning(t('sal.orderChange.orderRequiredWarning'))
    return null
  }
  if (!form.changeReason.trim()) {
    ElMessage.warning(t('sal.orderChange.reasonRequiredWarning'))
    return null
  }
  if (!form.items.length) {
    ElMessage.warning(t('sal.orderChange.itemsRequiredWarning'))
    return null
  }
  saving.value = true
  try {
    const created = await createOrderChange({
      orderId: form.orderId,
      billDate: `${form.billDate}T00:00:00Z`,
      changeReason: form.changeReason.trim(),
      remark: form.remark.trim(),
      items: form.items.map((l) => ({
        changeType: l.changeType,
        orderItemId: l.orderItemId || undefined,
        itemId: l.itemId,
        unitId: l.unitId,
        newQty: l.newQty,
        newPrice: l.newPrice,
        newPriceWithTax: l.newPriceWithTax,
        newTaxRate: l.newTaxRate,
        newExpectedDate: l.newExpectedDate ? `${l.newExpectedDate}T00:00:00Z` : undefined,
        newClosed: l.newClosed,
        remark: l.remark,
      })),
    })
    ElMessage.success(t('sal.orderChange.createdMsg', { billNo: created.billNo }))
    initialSnapshot = snapshot()
    emit('dirtyChange', false)
    return created
  } finally {
    saving.value = false
  }
}

async function handleSave(): Promise<boolean> {
  const res = await save()
  if (!res) return false
  emit('saved', res)
  return true
}

function isDirty(): boolean {
  if (props.readonly || props.changeId) return false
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
  await initByProps()
}

let mountedDone = false

async function initByProps() {
  if (props.changeId) {
    await loadChangeDetail(props.changeId)
    return
  }
  if (!approvedOrders.value.length) {
    await loadRefs()
  }
  resetForCreate()
  if (props.orderId) {
    form.orderId = props.orderId
    await onSelectOrder(props.orderId)
    initialSnapshot = snapshot()
  }
}

onMounted(async () => {
  await initByProps()
  mountedDone = true
})

watch(
  () => [props.changeId, props.orderId] as const,
  async ([cid, oid], [oldCid, oldOid]) => {
    if (!mountedDone || (cid === oldCid && oid === oldOid)) return
    await initByProps()
  },
)

defineExpose({ handleSave, isDirty, reload, saving })
</script>

<template>
  <div v-loading="loading" class="space-y-3">
    <DocHeaderCard :audit-doc="currentDetail">
      <template v-if="readonly && currentDetail">
        <DocKvField :label="t('sal.orderChange.colBillNo')" readonly mono :value="currentDetail.billNo" />
        <DocKvField :label="t('sal.orderChange.colOrderBillNo')" readonly mono :value="currentDetail.orderBillNo">
          <template #view>
            <el-link
              type="primary"
              @click="router.push({ path: '/sal/order/edit', query: { id: currentDetail.orderId, mode: 'view' } })"
            >
              {{ currentDetail.orderBillNo }}
            </el-link>
          </template>
        </DocKvField>
        <DocKvField :label="t('sal.common.customer')" readonly :value="currentDetail.customerName" />
        <DocKvField :label="t('sal.orderChange.colChangeSeq')" readonly :value="t('sal.common.changeSeqValue', { seq: currentDetail.changeSeq })" />
        <DocKvField :label="t('sal.orderChange.changeDate')" readonly mono :value="formatDate(currentDetail.billDate)" />
        <DocKvField
          :label="t('sal.orderChange.colQtyChange')"
          readonly
          mono
          :value="`${formatQty(currentDetail.oldTotalQty)} → ${formatQty(currentDetail.newTotalQty)}`"
        />
        <DocKvField
          v-if="canViewSalPrice"
          :label="t('sal.orderChange.colAmountChange')"
          readonly
          mono
          :value="`¥${formatMoney(currentDetail.oldAmountWithTax)} → ¥${formatMoney(currentDetail.newAmountWithTax)}`"
        />
        <DocKvField :label="t('sal.orderChange.colChangeReason')" readonly :span="canViewSalPrice ? 2 : 3" :value="currentDetail.changeReason" />
        <DocKvField :label="t('sal.orderChange.changeRemark')" readonly :span="2" :value="currentDetail.remark" />
      </template>
      <template v-else>
        <DocKvField :label="t('sal.orderChange.colOrderBillNo')" required>
          <el-select v-model="form.orderId" filterable :placeholder="t('sal.orderChange.selectOrderPlaceholder')" style="width: 100%" @change="onSelectOrder">
            <el-option v-for="o in approvedOrders" :key="o.id" :label="`${o.billNo} (${o.customerName || ''})`" :value="o.id" />
          </el-select>
        </DocKvField>
        <DocKvField :label="t('sal.orderChange.changeDate')">
          <el-date-picker v-model="form.billDate" type="date" value-format="YYYY-MM-DD" style="width: 100%" />
        </DocKvField>
        <DocKvField :label="t('sal.common.customer')" readonly locked :value="selectedOrder?.customerName" />
        <DocKvField :label="t('sal.orderChange.oldTotalAmountWithTax')" readonly locked mono :value="selectedOrder ? `¥${formatMoney(selectedOrder.totalAmountWithTax)}` : '—'" />
        <DocKvField :label="t('sal.orderChange.colChangeReason')" required :span="2">
          <el-input v-model="form.changeReason" :placeholder="t('sal.orderChange.changeReasonPlaceholder')" />
        </DocKvField>
        <DocKvField :label="t('sal.orderChange.changeRemark')" :span="2">
          <el-input v-model="form.remark" :placeholder="t('sal.common.remarkPlaceholder')" />
        </DocKvField>
      </template>
    </DocHeaderCard>

    <DocBodyCard
      v-model="activeTab"
      bill-type="sal_order_change"
      :bill-id="currentDetail?.id"
      :bill-no="currentDetail?.billNo"
      :readonly="readonly"
      :items-label="t('sal.orderChange.itemsLabel')"
      :items-count="readonly ? (currentDetail?.items?.length || 0) : form.items.length"
    >
      <template #toolbar>
        <div class="ml-auto flex items-center gap-2">
          <el-button v-if="!readonly" size="small" class="!border-dashed" @click="addNewLine">{{ t('sal.common.addLine') }}</el-button>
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

      <el-table v-if="readonly && currentDetail" :data="currentDetail.items || []" class="erp-bill-table" :max-height="520" size="small" style="width: 100%">
        <el-table-column prop="lineNo" label="#" width="46" fixed="left" align="center" />
        <el-table-column :label="t('sal.orderChange.colTypeShort')" width="80" align="center">
          <template #default="{ row }">
            <el-tag :type="row.changeType === 'add' ? 'success' : 'warning'" size="small">{{ changeTypeLabel(row.changeType) }}</el-tag>
          </template>
        </el-table-column>
        <el-table-column :label="t('sal.common.item')" min-width="180">
          <template #default="{ row }">{{ row.itemCode }} {{ row.itemName }}</template>
        </el-table-column>
        <el-table-column v-if="isColVisible('oldQty')" :label="t('sal.orderChange.colOldQty')" width="95" align="right">
          <template #default="{ row }"><span class="tabular-nums text-gray-500">{{ row.changeType === 'add' ? '—' : formatQty(row.oldQty) }}</span></template>
        </el-table-column>
        <el-table-column :label="t('sal.orderChange.colNewQtyShort')" width="95" align="right">
          <template #default="{ row }"><span class="tabular-nums font-semibold">{{ formatQty(row.newQty) }}</span></template>
        </el-table-column>
        <el-table-column v-if="isColVisible('executedQty')" :label="t('sal.orderChange.colExecutedQty')" width="90" align="right">
          <template #default="{ row }">{{ formatQty(row.executedQty) }}</template>
        </el-table-column>
        <el-table-column v-if="canViewSalPrice && isColVisible('oldPriceWithTax')" :label="t('sal.orderChange.colOldPriceWithTax')" width="115" align="right">
          <template #default="{ row }">{{ row.changeType === 'add' ? '—' : formatPrice(row.oldPriceWithTax) }}</template>
        </el-table-column>
        <el-table-column v-if="canViewSalPrice && isColVisible('newPriceWithTax')" :label="t('sal.orderChange.colNewPriceWithTax')" width="115" align="right">
          <template #default="{ row }">{{ formatPrice(row.newPriceWithTax) }}</template>
        </el-table-column>
        <el-table-column :label="t('sal.orderChange.colTaxRateChange')" width="105" align="right">
          <template #default="{ row }">{{ row.oldTaxRate }}% → {{ row.newTaxRate }}%</template>
        </el-table-column>
        <el-table-column v-if="isColVisible('newExpectedDate')" :label="t('sal.orderChange.colDateChange')" width="175" align="center">
          <template #default="{ row }">{{ row.oldExpectedDate || '—' }} → {{ row.newExpectedDate || '—' }}</template>
        </el-table-column>
        <el-table-column :label="t('sal.orderChange.colCloseChange')" width="110" align="center">
          <template #default="{ row }">{{ row.oldClosed ? t('sal.orderChange.statusClosed') : t('sal.orderChange.statusNormal') }} → {{ row.newClosed ? t('sal.orderChange.statusClosed') : t('sal.orderChange.statusNormal') }}</template>
        </el-table-column>
        <el-table-column v-if="isColVisible('remark')" prop="remark" :label="t('sal.common.lineRemark')" min-width="110" />
      </el-table>

      <el-table v-else :data="form.items" class="erp-bill-table" :max-height="520" size="small" style="width: 100%">
        <el-table-column type="index" label="#" width="46" fixed="left" align="center" />
        <el-table-column :label="t('sal.orderChange.colChangeType')" width="90" align="center">
          <template #default="{ row }">
            <el-tag :type="row.changeType === 'add' ? 'success' : 'warning'" size="small">
              {{ changeTypeLabel(row.changeType) }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column :label="t('sal.common.item')" min-width="200">
          <template #default="{ row }">
            <RemoteSelect
              v-if="row.changeType === 'add'"
              v-model="row.itemId"
              :fetcher="fetchItemPage"
              :page-size="10"
              :fallback-option="lineItemFallback(row)"
              :label-formatter="(it: SalItemOption) => `${it.itemCode} ${it.itemName}`"
              :placeholder="t('sal.orderChange.selectNewItemPlaceholder')"
              size="small"
              style="width: 100%"
              @select="(it: SalItemOption | null) => onNewLineItemSelected(row, it)"
            />
            <span v-else>{{ row.itemLabel }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="isColVisible('oldQty')" :label="t('sal.orderChange.colOldQty')" width="95" align="right">
          <template #default="{ row }">
            <span class="tabular-nums text-gray-500">{{ row.changeType === 'add' ? '—' : formatQty(row.oldQty) }}</span>
          </template>
        </el-table-column>
        <el-table-column :label="t('sal.orderChange.colNewQty')" width="110" align="right">
          <template #default="{ row }">
            <el-input v-model="row.newQty" size="small" />
          </template>
        </el-table-column>
        <el-table-column v-if="isColVisible('executedQty')" :label="t('sal.orderChange.colExecutedQty')" width="90" align="right">
          <template #default="{ row }">
            <span class="tabular-nums">{{ formatQty(row.executedQty) }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="canViewSalPrice && isColVisible('oldPriceWithTax')" :label="t('sal.orderChange.colOldPriceWithTax')" width="115" align="right">
          <template #default="{ row }">
            <span class="tabular-nums text-gray-500">{{ row.changeType === 'add' ? '—' : formatPrice(row.oldPriceWithTax) }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="canViewSalPrice" :label="t('sal.orderChange.colNewPrice')" width="115" align="right">
          <template #default="{ row, $index }">
            <el-input v-if="selectedOrder && !selectedOrder.taxIncluded" v-model="row.newPrice" size="small" />
            <span v-else class="tabular-nums text-gray-600">{{ formatPrice(createPricing?.lines[$index]?.price ?? row.newPrice) }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="canViewSalPrice && isColVisible('newPriceWithTax')" :label="t('sal.orderChange.colNewPriceWithTax')" width="120" align="right">
          <template #default="{ row, $index }">
            <el-input v-if="!selectedOrder || selectedOrder.taxIncluded" v-model="row.newPriceWithTax" size="small" />
            <span v-else class="tabular-nums text-gray-600">{{ formatPrice(createPricing?.lines[$index]?.priceWithTax ?? row.newPriceWithTax) }}</span>
          </template>
        </el-table-column>
        <el-table-column :label="t('sal.orderChange.colNewTaxRate')" width="92" align="right">
          <template #default="{ row }">
            <TaxRateSelect v-model="row.newTaxRate" :options="taxRates" />
          </template>
        </el-table-column>
        <el-table-column v-if="isColVisible('newExpectedDate')" :label="t('sal.orderChange.colNewExpectedDate')" width="135">
          <template #default="{ row }">
            <el-date-picker v-model="row.newExpectedDate" type="date" value-format="YYYY-MM-DD" size="small" style="width: 100%" />
          </template>
        </el-table-column>
        <el-table-column :label="t('sal.orderChange.colLineClose')" width="80" align="center">
          <template #default="{ row }">
            <el-switch v-model="row.newClosed" size="small" />
          </template>
        </el-table-column>
        <el-table-column v-if="isColVisible('remark')" :label="t('sal.common.lineRemark')" min-width="120">
          <template #default="{ row }">
            <el-input v-model="row.remark" size="small" />
          </template>
        </el-table-column>
        <el-table-column :label="t('sal.common.action')" width="55" align="center" fixed="right">
          <template #default="{ $index }">
            <el-button link type="danger" :disabled="form.items.length <= 1" @click="form.items.splice($index, 1)">{{ t('sal.common.delShort') }}</el-button>
          </template>
        </el-table-column>
      </el-table>

      <template #footer-left>
        <span>{{ t('sal.common.footerLinesPrefix') }} <strong class="font-semibold text-slate-900">{{ readonly ? (currentDetail?.items?.length || 0) : form.items.length }}</strong> {{ t('sal.common.footerLinesSuffix') }}</span>
      </template>

      <template v-if="!readonly" #footer-right>
        <span
          v-for="(item, idx) in createTotals"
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
