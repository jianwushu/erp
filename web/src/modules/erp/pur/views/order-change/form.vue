<script setup lang="ts">
/**
 * 采购订单变更单表单主体（新建 / 查看共用，风格 A+ 双卡布局）。
 * 变更单仅支持新建与查看（无编辑接口）；有 docId 时一律以只读详情态展示。
 */
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import { Delete, Plus } from '@element-plus/icons-vue'
import { hasPerm } from '@/kernel/directives/perm'
import {
  DocBodyCard,
  DocColumnSelector,
  DocHeaderCard,
  DocKvField,
  ERP_FIELD_PERMS,
  TaxRateSelect,
  useColumnConfig,
  useFieldPerm,
} from '@/erp-kit'
import { type MdmItem } from '@/modules/erp/mdm/api'
import {
  createOrderChange,
  formatDate,
  formatMoney,
  formatPrice,
  formatQty,
  getOrder,
  getOrderChange,
  listOrders,
  listPurOrgOptions,
  lookupBestPrice,
  submitOrderChange,
  todayStr,
  type PurOrder,
  type PurOrderChange,
  type PurTaxRateOption,
} from '@/modules/erp/pur/api'

const props = withDefaults(
  defineProps<{
    docId?: string
    readonly?: boolean
    prefillOrderId?: string
  }>(),
  { docId: '', readonly: false, prefillOrderId: '' },
)

const emit = defineEmits<{
  (e: 'saved', doc: PurOrderChange): void
  (e: 'loaded', doc: PurOrderChange | null): void
  (e: 'loading', v: boolean): void
  (e: 'dirtyChange', dirty: boolean): void
}>()

const { t } = useI18n()
const router = useRouter()
const { canViewPurPrice } = useFieldPerm()

const loading = ref(false)
const saving = ref(false)
const refsLoaded = ref(false)
const activeTab = ref('items')

const approvedOrders = ref<PurOrder[]>([])
const mdmItems = ref<MdmItem[]>([])
const taxRates = ref<PurTaxRateOption[]>([])
const currentDetail = ref<PurOrderChange | null>(null)
const selectedOrder = ref<PurOrder | null>(null)

const itemMap = computed(() => {
  const m = new Map<string, MdmItem>()
  for (const it of mdmItems.value) m.set(it.id, it)
  return m
})

const isViewMode = computed(() => Boolean(props.docId) || props.readonly)

const {
  columns: detailColumns,
  visibleKeys: detailVisibleKeys,
  isVisible: isDetailColVisible,
  resetColumns: resetDetailColumns,
} = useColumnConfig('pur_order_change_detail_lines_v2', [
  { key: 'changeType', label: t('pur.orderChange.colChangeType'), group: t('pur.orderChange.colGroupCoreDiff'), locked: true },
  { key: 'item', label: t('pur.common.fields.item'), group: t('pur.orderChange.colGroupCoreDiff'), locked: true },
  { key: 'qtyDiff', label: t('pur.orderChange.colQtyDiff'), group: t('pur.orderChange.colGroupCoreDiff'), locked: true },
  { key: 'executedQty', label: t('pur.orderChange.colExecutedQty'), group: t('pur.orderChange.colGroupExecDelivery'), defaultVisible: true },
  { key: 'priceDiff', label: t('pur.orderChange.colPriceDiff'), group: t('pur.orderChange.colGroupPriceFinance'), defaultVisible: true, perm: ERP_FIELD_PERMS.PUR_PRICE },
  { key: 'priceTaxDiff', label: t('pur.orderChange.colPriceTaxDiff'), group: t('pur.orderChange.colGroupPriceFinance'), defaultVisible: true, perm: ERP_FIELD_PERMS.PUR_PRICE },
  { key: 'dateDiff', label: t('pur.orderChange.colDateDiff'), group: t('pur.orderChange.colGroupExecDelivery'), defaultVisible: true },
  { key: 'bizStatus', label: t('pur.orderChange.colBizStatus'), group: t('pur.orderChange.colGroupExecDelivery'), defaultVisible: true },
  { key: 'remark', label: t('pur.orderChange.colLineRemark'), group: t('pur.orderChange.colGroupOther'), defaultVisible: false },
])

interface ChangeFormLine {
  changeType: 'modify' | 'add' | 'cancel'
  orderItemId?: string
  itemId: string
  itemLabel: string
  unitId: string
  oldQty: string
  linkedQty: string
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

function isDirty(): boolean {
  if (isViewMode.value) return false
  return snapshot() !== initialSnapshot
}

watch(
  form,
  () => {
    emit('dirtyChange', isDirty())
  },
  { deep: true },
)

function hasDownstream(row: ChangeFormLine): boolean {
  return Number(row.linkedQty || 0) > 0 || Number(row.executedQty || 0) > 0
}

function changeTypeLabel(ct: string): string {
  if (ct === 'add') return t('pur.orderChange.typeAdd')
  if (ct === 'cancel') return t('pur.orderChange.typeCancel')
  return t('pur.orderChange.typeModify')
}

function changeBadgeClass(ct: string): string {
  if (ct === 'add') return 'is-partial'
  if (ct === 'cancel') return 'is-danger'
  return 'is-warning'
}

function onChangeTypeSelect(row: ChangeFormLine) {
  if (row.changeType === 'cancel') {
    row.newClosed = true
    row.newQty = '0'
  } else {
    row.newClosed = row.oldClosed
    if (Number(row.newQty) <= 0) {
      row.newQty = row.oldQty || '1'
    }
  }
}

const createQtySummary = computed(() => {
  const oldQty = form.items.reduce((s, r) => s + (Number(r.oldQty) || 0), 0)
  const newQty = form.items.reduce((s, r) => s + (r.changeType === 'cancel' ? 0 : Number(r.newQty) || 0), 0)
  return { oldQty, newQty }
})

const netAmountDiff = computed(() => {
  if (!currentDetail.value) return 0
  return Number(currentDetail.value.newAmountWithTax || 0) - Number(currentDetail.value.oldAmountWithTax || 0)
})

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
      linkedQty: String(it.linkedQty ?? '0'),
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

async function resetForCreate(prefillOrderId = '') {
  currentDetail.value = null
  activeTab.value = 'items'
  emit('loaded', null)
  form.orderId = prefillOrderId
  form.billDate = todayStr()
  form.changeReason = ''
  form.remark = ''
  form.items = []
  selectedOrder.value = null
  if (prefillOrderId) {
    await onSelectOrder(prefillOrderId)
  }
  initialSnapshot = snapshot()
  emit('dirtyChange', false)
}

async function loadDoc(id: string) {
  loading.value = true
  emit('loading', true)
  try {
    const detail = await getOrderChange(id)
    currentDetail.value = detail
    activeTab.value = 'items'
    emit('loaded', detail)
  } finally {
    loading.value = false
    emit('loading', false)
  }
}

async function loadRefs() {
  const [ordRes, orgRes] = await Promise.all([
    hasPerm('pur:order:list')
      ? listOrders({ docStatus: 'approved', page: 1, pageSize: 200 }).catch(() => ({ list: [] as PurOrder[], total: 0 }))
      : Promise.resolve({ list: [] as PurOrder[], total: 0 }),
    listPurOrgOptions(['items', 'taxRates']).catch(() => ({ items: [], taxRates: [] as PurTaxRateOption[] })),
  ])
  approvedOrders.value = (ordRes.list || []).filter((o: PurOrder) => !o.closed)
  mdmItems.value = (orgRes?.items || []) as unknown as MdmItem[]
  taxRates.value = orgRes?.taxRates || []
  refsLoaded.value = true
}

onMounted(async () => {
  if (props.docId) {
    await loadDoc(props.docId)
  } else {
    await loadRefs()
    await resetForCreate(props.prefillOrderId)
  }
})

watch(
  () => [props.docId, props.prefillOrderId] as const,
  async ([newId, newPrefill], [oldId, oldPrefill]) => {
    if (newId === oldId && newPrefill === oldPrefill) return
    if (newId) {
      await loadDoc(newId)
    } else {
      if (!refsLoaded.value) await loadRefs()
      await resetForCreate(newPrefill)
    }
  },
)

function addNewLine() {
  form.items.push({
    changeType: 'add',
    itemId: '',
    itemLabel: '',
    unitId: '',
    oldQty: '0',
    linkedQty: '0',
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

async function fillChangeLineBestPrice(line: ChangeFormLine) {
  if (!line.itemId) return
  const targetItemId = line.itemId
  const targetSupplierId = selectedOrder.value?.supplierId || ''
  try {
    const res = await lookupBestPrice({
      supplierId: targetSupplierId || undefined,
      itemId: targetItemId,
      qty: line.newQty || '1',
      billDate: form.billDate ? `${form.billDate}T00:00:00Z` : undefined,
    })
    if (line.itemId !== targetItemId || (selectedOrder.value?.supplierId || '') !== targetSupplierId) return
    if (res.matched && (res.price !== null || res.priceWithTax !== null)) {
      line.newPrice = res.price !== null && res.price !== undefined ? String(res.price) : '0'
      line.newTaxRate = String(res.taxRate ?? line.newTaxRate ?? '0')
      line.newPriceWithTax =
        res.priceWithTax !== null && res.priceWithTax !== undefined ? String(res.priceWithTax) : '0'
    }
  } catch {
    // 查价失败时保留 0 等待人工填写
  }
}

function onNewLineItemChange(line: ChangeFormLine) {
  const info = itemMap.value.get(line.itemId)
  if (!info) return
  line.unitId = info.baseUnitId || ''
  line.itemLabel = `${info.itemCode} ${info.itemName}`
  if (Number(line.newPrice || 0) === 0 && Number(line.newPriceWithTax || 0) === 0) {
    void fillChangeLineBestPrice(line)
  }
}

async function handleSave(): Promise<boolean> {
  if (isViewMode.value) return false
  if (!form.orderId) {
    ElMessage.warning(t('pur.orderChange.orderRequired'))
    return false
  }
  if (!form.changeReason.trim()) {
    ElMessage.warning(t('pur.orderChange.reasonRequired'))
    return false
  }
  if (!form.items.length) {
    ElMessage.warning(t('pur.orderChange.itemsRequired'))
    return false
  }
  saving.value = true
  try {
    const res = await createOrderChange({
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
    ElMessage.success(t('pur.orderChange.createdSuccess'))
    initialSnapshot = snapshot()
    emit('dirtyChange', false)
    emit('saved', res)
    return true
  } finally {
    saving.value = false
  }
}

async function handleSubmit(): Promise<boolean> {
  if (!currentDetail.value) return false
  await ElMessageBox.confirm(
    t('pur.orderChange.submitConfirm', { billNo: currentDetail.value.billNo }),
    t('pur.common.messages.submitConfirmTitle'),
    { type: 'warning' },
  )
  const res = await submitOrderChange(currentDetail.value.id)
  ElMessage.success(res.docStatus === 'pending' ? t('pur.common.messages.submitPending') : t('pur.orderChange.submitAutoEffective'))
  await loadDoc(currentDetail.value.id)
  emit('saved', currentDetail.value)
  return true
}

defineExpose({ handleSave, handleSubmit, isDirty, saving })
</script>

<template>
  <div v-loading="loading" class="space-y-3.5">
    <!-- ==================== 新建模式 ==================== -->
    <template v-if="!isViewMode">
      <DocHeaderCard>
        <DocKvField :label="t('pur.orderChange.sourceOrderLabel')" required>
          <el-select
            v-model="form.orderId"
            filterable
            size="small"
            :placeholder="t('pur.orderChange.selectOrderPlaceholder')"
            style="width: 100%"
            @change="onSelectOrder"
          >
            <el-option v-for="o in approvedOrders" :key="o.id" :label="`${o.billNo} (${o.supplierName || ''})`" :value="o.id" />
          </el-select>
        </DocKvField>

        <DocKvField :label="t('pur.orderChange.changeDateLabel')" num>
          <el-date-picker v-model="form.billDate" type="date" size="small" value-format="YYYY-MM-DD" style="width: 100%" />
        </DocKvField>

        <DocKvField :label="t('pur.orderChange.changeReasonLabel')" required :span="2">
          <el-input v-model="form.changeReason" size="small" :placeholder="t('pur.orderChange.changeReasonPlaceholder')" />
        </DocKvField>

        <DocKvField :label="t('pur.orderChange.changeRemarkLabel')" :span="4" multiline>
          <el-input
            v-model="form.remark"
            type="textarea"
            size="small"
            :autosize="{ minRows: 1, maxRows: 4 }"
            :placeholder="t('pur.orderChange.changeRemarkPlaceholder')"
          />
        </DocKvField>
      </DocHeaderCard>

      <DocBodyCard :items-label="t('pur.orderChange.itemsCardTitle')" :items-count="form.items.length">
        <template #toolbar>
          <span class="text-xs text-slate-500">
            {{ t('pur.orderChange.toolbarHint') }}
          </span>
          <div class="ml-auto">
            <el-button v-if="form.orderId" size="small" class="!border-dashed" :icon="Plus" @click="addNewLine">
              {{ t('pur.orderChange.addLineBtn') }}
            </el-button>
          </div>
        </template>

        <el-table :data="form.items" class="erp-bill-table" :max-height="520" size="small" style="width: 100%">
          <el-table-column :label="t('pur.orderChange.colChangeType')" width="108" fixed="left" align="center">
            <template #default="{ row }">
              <span v-if="row.changeType === 'add'" class="erp-status-badge is-partial"><i class="dot" />{{ t('pur.orderChange.typeAdd') }}</span>
              <el-select v-else v-model="row.changeType" size="small" class="erp-cell-select" style="width: 84px" @change="onChangeTypeSelect(row)">
                <el-option :label="t('pur.orderChange.typeModify')" value="modify" />
                <el-option :label="t('pur.orderChange.typeCancel')" value="cancel" :disabled="hasDownstream(row)" />
              </el-select>
            </template>
          </el-table-column>

          <el-table-column :label="t('pur.common.fields.item')" min-width="220" fixed="left">
            <template #default="{ row }">
              <span v-if="row.changeType !== 'add'" :class="row.changeType === 'cancel' ? 'line-through text-slate-400' : 'text-slate-900 font-medium'">
                {{ row.itemLabel }}
              </span>
              <el-select v-else v-model="row.itemId" filterable :placeholder="t('pur.orderChange.selectItemPlaceholder')" size="small" class="erp-cell-select w-full" @change="onNewLineItemChange(row)">
                <el-option v-for="it in mdmItems" :key="it.id" :label="`${it.itemCode} ${it.itemName}`" :value="it.id" />
              </el-select>
            </template>
          </el-table-column>

          <el-table-column :label="t('pur.orderChange.colOldLinkedExecuted')" width="160" align="right">
            <template #default="{ row }">
              <span class="erp-num text-slate-500">{{ formatQty(row.oldQty) }} / {{ formatQty(row.linkedQty) }} / {{ formatQty(row.executedQty) }}</span>
            </template>
          </el-table-column>

          <el-table-column :label="t('pur.orderChange.colNewQty')" width="106" align="right">
            <template #default="{ row }">
              <el-input v-model="row.newQty" :disabled="row.changeType === 'cancel'" size="small" class="erp-cell-input is-num" />
            </template>
          </el-table-column>

          <el-table-column v-if="canViewPurPrice" :label="t('pur.orderChange.colRefPurPrice')" width="108" align="right">
            <template #default="{ row }">
              <span class="erp-num text-slate-400">
                {{ itemMap.get(row.itemId)?.refPurPrice !== null && itemMap.get(row.itemId)?.refPurPrice !== undefined ? formatPrice(itemMap.get(row.itemId)?.refPurPrice) : '—' }}
              </span>
            </template>
          </el-table-column>

          <el-table-column v-if="canViewPurPrice" :label="t('pur.orderChange.colNewPrice')" width="114" align="right">
            <template #default="{ row }">
              <el-input v-if="!selectedOrder?.taxIncluded" v-model="row.newPrice" :disabled="row.changeType === 'cancel'" size="small" class="erp-cell-input is-num" />
              <span v-else class="erp-num text-slate-500">{{ formatPrice(row.newPrice) }}</span>
            </template>
          </el-table-column>

          <el-table-column v-if="canViewPurPrice" :label="t('pur.orderChange.colNewPriceWithTax')" width="114" align="right">
            <template #default="{ row }">
              <el-input v-if="selectedOrder?.taxIncluded" v-model="row.newPriceWithTax" :disabled="row.changeType === 'cancel'" size="small" class="erp-cell-input is-num" />
              <span v-else class="erp-num text-slate-500">{{ formatPrice(row.newPriceWithTax) }}</span>
            </template>
          </el-table-column>

          <el-table-column :label="t('pur.orderChange.colTaxRate')" width="92" align="right">
            <template #default="{ row }">
              <TaxRateSelect v-model="row.newTaxRate" :options="taxRates" :disabled="row.changeType === 'cancel'" />
            </template>
          </el-table-column>

          <el-table-column :label="t('pur.orderChange.colNewExpectedDate')" width="132">
            <template #default="{ row }">
              <el-date-picker v-model="row.newExpectedDate" type="date" value-format="YYYY-MM-DD" :disabled="row.changeType === 'cancel'" size="small" class="erp-cell-input" style="width: 118px" />
            </template>
          </el-table-column>

          <el-table-column :label="t('pur.orderChange.colStatusShort')" width="90" align="center">
            <template #default="{ row }">
              <el-tag v-if="row.changeType === 'cancel'" type="danger" size="small">{{ t('pur.orderChange.statusTerminated') }}</el-tag>
              <el-tag v-else-if="row.changeType === 'add'" type="success" size="small">{{ t('pur.orderChange.typeAdd') }}</el-tag>
              <el-tag v-else type="info" size="small">{{ t('pur.orderChange.statusNormal') }}</el-tag>
            </template>
          </el-table-column>

          <el-table-column :label="t('pur.common.fields.operation')" width="58" align="center" fixed="right">
            <template #default="{ row, $index }">
              <el-button v-if="row.changeType === 'add'" link size="small" :icon="Delete" class="!text-slate-500 hover:!text-red-600" @click="form.items.splice($index, 1)" />
            </template>
          </el-table-column>
        </el-table>

        <template #footer-left>
          <span>{{ t('pur.orderChange.footerCountPrefix') }} <strong class="font-semibold text-slate-900">{{ form.items.length }}</strong> {{ t('pur.orderChange.footerCountSuffix') }}</span>
        </template>

        <template #footer-right>
          <span class="erp-summary-item">
            {{ t('pur.orderChange.footerOldTotalQty') }}<strong>{{ formatQty(createQtySummary.oldQty) }}</strong>
          </span>
          <span class="erp-summary-item is-total">
            {{ t('pur.orderChange.footerNewTotalQty') }}<strong>{{ formatQty(createQtySummary.newQty) }}</strong>
          </span>
        </template>
      </DocBodyCard>
    </template>

    <!-- ==================== 查看模式 ==================== -->
    <template v-else-if="currentDetail">
      <DocHeaderCard :audit-doc="currentDetail">
        <DocKvField :label="t('pur.orderChange.sourceOrderLabel')" readonly>
          <template #view>
            <el-link
              type="primary"
              class="font-mono text-xs font-semibold"
              @click="router.push({ path: '/pur/order', query: { billNo: currentDetail.orderBillNo } })"
            >
              {{ currentDetail.orderBillNo }}
            </el-link>
          </template>
        </DocKvField>

        <DocKvField :label="t('pur.common.fields.supplier')" readonly :value="currentDetail.supplierName" />
        <DocKvField :label="t('pur.orderChange.changeDateLabel')" readonly num :value="formatDate(currentDetail.billDate)" />
        <DocKvField :label="t('pur.orderChange.colChangeSeq')" readonly :value="t('pur.orderChange.changeSeqText', { seq: currentDetail.changeSeq })" />
        <DocKvField :label="t('pur.orderChange.changeReasonLabel')" :span="2" readonly multiline :value="currentDetail.changeReason" />
        <DocKvField :label="t('pur.orderChange.changeRemarkLabel')" :span="2" readonly multiline :value="currentDetail.remark" />
      </DocHeaderCard>

      <DocBodyCard
        v-model="activeTab"
        :items-label="t('pur.orderChange.compareCardTitle')"
        :items-count="currentDetail.items?.length || 0"
        bill-type="pur_order_change"
        :bill-id="currentDetail.id"
        :bill-no="currentDetail.billNo"
        readonly
      >
        <template #toolbar>
          <div class="ml-auto">
            <DocColumnSelector
              v-model="detailVisibleKeys"
              :columns="detailColumns"
              compact
              @reset="resetDetailColumns"
            />
          </div>
        </template>

        <el-table :data="currentDetail.items || []" class="erp-bill-table" :max-height="520" size="small" style="width: 100%">
          <el-table-column prop="lineNo" label="#" width="46" fixed="left" align="center" />

          <el-table-column :label="t('pur.orderChange.colTypeShort')" width="84" fixed="left" align="center">
            <template #default="{ row }">
              <span class="erp-status-badge" :class="changeBadgeClass(row.changeType)">
                <i class="dot" />{{ changeTypeLabel(row.changeType) }}
              </span>
            </template>
          </el-table-column>

          <el-table-column :label="t('pur.common.fields.item')" min-width="220" fixed="left">
            <template #default="{ row }">
              <div class="min-w-0 py-0.5">
                <div class="font-mono text-xs font-semibold leading-snug text-slate-900">{{ row.itemCode || '—' }}</div>
                <div class="mt-0.5 line-clamp-2 text-xs leading-snug text-slate-500">{{ row.itemName || '—' }}</div>
              </div>
            </template>
          </el-table-column>

          <el-table-column :label="t('pur.orderChange.colQtyDiff')" width="150" align="right">
            <template #default="{ row }">
              <span class="erp-num">{{ formatQty(row.oldQty) }} → <b>{{ formatQty(row.newQty) }}</b></span>
            </template>
          </el-table-column>

          <el-table-column v-if="isDetailColVisible('executedQty')" :label="t('pur.orderChange.colExecutedQty')" width="96" align="right">
            <template #default="{ row }"><span class="erp-num">{{ formatQty(row.executedQty) }}</span></template>
          </el-table-column>

          <el-table-column v-if="canViewPurPrice && isDetailColVisible('priceDiff')" :label="t('pur.orderChange.colPriceDiff')" width="156" align="right">
            <template #default="{ row }"><span class="erp-num">{{ formatPrice(row.oldPrice) }} → {{ formatPrice(row.newPrice) }}</span></template>
          </el-table-column>

          <el-table-column v-if="canViewPurPrice && isDetailColVisible('priceTaxDiff')" :label="t('pur.orderChange.colPriceTaxDiff')" width="156" align="right">
            <template #default="{ row }"><span class="erp-num">{{ formatPrice(row.oldPriceWithTax) }} → {{ formatPrice(row.newPriceWithTax) }}</span></template>
          </el-table-column>

          <el-table-column v-if="isDetailColVisible('dateDiff')" :label="t('pur.orderChange.colDateDiff')" width="180" align="center">
            <template #default="{ row }">
              <span class="erp-num">{{ row.oldExpectedDate ? formatDate(row.oldExpectedDate) : '—' }} → {{ row.newExpectedDate ? formatDate(row.newExpectedDate) : '—' }}</span>
            </template>
          </el-table-column>

          <el-table-column v-if="isDetailColVisible('bizStatus')" :label="t('pur.orderChange.colStatusShort')" width="120" align="center">
            <template #default="{ row }">{{ row.oldClosed ? t('pur.orderChange.statusTerminated') : t('pur.orderChange.statusNormal') }} → {{ row.newClosed ? t('pur.orderChange.statusTerminated') : t('pur.orderChange.statusNormal') }}</template>
          </el-table-column>

          <el-table-column v-if="isDetailColVisible('remark')" prop="remark" :label="t('pur.orderChange.colLineRemark')" min-width="120" />
        </el-table>

        <template #footer-left>
          <span>{{ t('pur.orderChange.footerComparePrefix') }} <strong class="font-semibold text-slate-900">{{ currentDetail.items?.length || 0 }}</strong> {{ t('pur.orderChange.footerCompareSuffix') }}</span>
        </template>

        <template #footer-right>
          <span class="erp-summary-item">
            {{ t('pur.orderChange.footerQtyCompare') }}<strong>{{ formatQty(currentDetail.oldTotalQty) }} → {{ formatQty(currentDetail.newTotalQty) }}</strong>
          </span>
          <template v-if="canViewPurPrice">
            <span class="erp-summary-item">
              {{ t('pur.orderChange.footerNetAmountDiff') }}<strong>{{ netAmountDiff >= 0 ? '+' : '' }}¥{{ formatMoney(netAmountDiff) }}</strong>
            </span>
            <span class="erp-summary-item is-total">
              {{ t('pur.orderChange.footerTotalCompare') }}<strong>¥{{ formatMoney(currentDetail.oldAmountWithTax) }} → ¥{{ formatMoney(currentDetail.newAmountWithTax) }}</strong>
            </span>
          </template>
        </template>
      </DocBodyCard>
    </template>
  </div>
</template>
