<script setup lang="ts">
/**
 * 生产完工入库单表单主体（新建 / 编辑 / 查看共用，专属页面 edit/index.vue 使用）。
 */
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { ElMessage } from 'element-plus'
import {
  DocHeaderCard,
  DocKvField,
  DocBodyCard,
  DocColumnSelector,
  useColumnConfig,
  useFieldPerm,
  type DocTotalItem,
} from '@/erp-kit'
import BatchSerialInput from '../../../components/BatchSerialInput.vue'
import {
  formatLocationLabel,
  normalizeLocationId,
  toPayloadLocationId,
} from '../../../composables/useWarehouseLocations'
import {
  createMfgReceipt,
  formatDate,
  formatMoney,
  formatPrice,
  formatQty,
  getMfgReceipt,
  getMfgReceiptMaterialMatch,
  listMfgOrderOptions,
  listMfgOrgOptions,
  toSerialList,
  todayStr,
  updateMfgReceipt,
  type MfgLocationOption,
  type MfgOrderView,
  type MfgReceiptView,
  type MfgWarehouseOption,
  type ReceiptMaterialMatchLine,
  type ReceiptMaterialMatchResp,
} from '@/modules/erp/mfg/api'

const props = withDefaults(
  defineProps<{
    docId?: string
    readonly?: boolean
  }>(),
  { docId: '', readonly: false },
)

const emit = defineEmits<{
  (e: 'saved', doc: MfgReceiptView | null): void
  (e: 'loaded', doc: MfgReceiptView | null): void
  (e: 'loading', v: boolean): void
  (e: 'dirtyChange', dirty: boolean): void
}>()

const router = useRouter()
const { t } = useI18n()
const { canViewInvCost } = useFieldPerm()

// ==================== 引用选项 ====================

const orders = ref<MfgOrderView[]>([])
const warehouses = ref<MfgWarehouseOption[]>([])
const locations = ref<MfgLocationOption[]>([])
let refsLoaded = false

const warehouseMap = computed(() => new Map(warehouses.value.map((w) => [w.id, w])))
const locationMap = computed(() => new Map(locations.value.map((l) => [l.id, l])))

function isLocationEnabled(warehouseId?: string | null): boolean {
  return !!warehouseId && !!warehouseMap.value.get(warehouseId)?.enableLocation
}
function getWarehouseLocations(warehouseId?: string | null): MfgLocationOption[] {
  if (!warehouseId) return []
  return locations.value.filter((l) => l.warehouseId === warehouseId)
}
function formatLocation(locationId?: string | null, locCode?: string, locName?: string): string {
  if (locCode && locName) return `${locCode} ${locName}`
  if (locCode || locName) return locCode || locName || '-'
  const id = normalizeLocationId(locationId)
  if (!id) return '-'
  const found = locationMap.value.get(id)
  return found ? formatLocationLabel(found) : id.slice(0, 8)
}
function warehouseNameOf(id?: string): string {
  if (!id) return '-'
  return warehouses.value.find((w) => w.id === id)?.whName || '-'
}

async function ensureRefs(needOrders = isCreate.value) {
  const tasks: Promise<any>[] = []
  if (!refsLoaded) {
    tasks.push(
      listMfgOrgOptions(['warehouses', 'locations'])
        .then((orgRes) => {
          warehouses.value = orgRes?.warehouses || []
          locations.value = orgRes?.locations || []
          refsLoaded = true
        })
        .catch(() => {}),
    )
  }
  if (needOrders && orders.value.length === 0) {
    tasks.push(
      listMfgOrderOptions()
        .then((list) => {
          orders.value = (list as unknown as MfgOrderView[]) || []
        })
        .catch(() => {}),
    )
  }
  if (tasks.length) await Promise.all(tasks)
}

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
  'mfg_receipt_lines',
  [
    { key: 'item', get label() { return t('mfg.common.fields.finishedItem') }, get group() { return t('mfg.common.columnGroups.core') }, locked: true },
    { key: 'goodQty', get label() { return t('mfg.receipt.columns.goodQty') }, get group() { return t('mfg.common.columnGroups.core') }, locked: true },
    { key: 'scrapQty', get label() { return t('mfg.receipt.columns.scrapQty') }, get group() { return t('mfg.common.columnGroups.core') }, locked: true },
    { key: 'warehouse', get label() { return t('mfg.receipt.columns.receiptWh') }, get group() { return t('mfg.common.columnGroups.warehouseTrace') }, defaultVisible: true },
    { key: 'batchNo', get label() { return t('mfg.common.fields.batchNo') }, get group() { return t('mfg.common.columnGroups.warehouseTrace') }, defaultVisible: true },
    { key: 'serialNos', get label() { return t('mfg.common.fields.serialNos') }, get group() { return t('mfg.common.columnGroups.warehouseTrace') }, defaultVisible: true },
    { key: 'costUnitPrice', get label() { return t('mfg.common.fields.costUnitPrice') }, get group() { return t('mfg.common.columnGroups.costing') }, defaultVisible: true },
    { key: 'costAmount', get label() { return t('mfg.common.fields.costAmount') }, get group() { return t('mfg.common.columnGroups.costing') }, defaultVisible: true },
    { key: 'remark', get label() { return t('mfg.common.fields.lineRemark') }, get group() { return t('mfg.common.columnGroups.other') }, defaultVisible: false },
  ],
  [
    { key: 'all', get label() { return t('mfg.common.presets.all') }, keys: '*' },
    { key: 'compact', get label() { return t('mfg.common.presets.compact') }, keys: ['item', 'goodQty', 'scrapQty', 'warehouse', 'batchNo', 'serialNos'] },
    { key: 'cost', get label() { return t('mfg.common.presets.cost') }, keys: ['item', 'goodQty', 'costUnitPrice', 'costAmount'] },
  ],
)

// ==================== 表单状态 ====================

interface ReceiptFormLine {
  itemId: string
  itemCode: string
  itemName: string
  trackMode: string
  warehouseId: string
  warehouseName?: string
  locationId?: string
  locationName?: string
  goodQty: string
  scrapQty: string
  batchNo: string
  serialNos: string[]
  serialPoolId: string | null
  serialCount: number
  serialPreview: string[]
  costUnitPrice?: string
  costAmount?: string
  remark: string
}

const loading = ref(false)
const saving = ref(false)
const activeTab = ref('items')
const currentDoc = ref<MfgReceiptView | null>(null)
const materialMatch = ref<ReceiptMaterialMatchResp | null>(null)
const materialMatchLoading = ref(false)

function roundQty6(v: number): number {
  return Math.round(v * 1e6) / 1e6
}

const isApprovedDoc = computed(() => currentDoc.value?.docStatus === 'approved')

interface ComputedMaterialMatchLine extends ReceiptMaterialMatchLine {
  liveNeedQty: number
  liveShortageQty: number
  liveSatisfied: boolean
}

const computedMatchLines = computed<ComputedMaterialMatchLine[]>(() => {
  const m = materialMatch.value
  if (!m || !m.lines?.length) return []
  const planQty = Number(m.planQty || 0)
  const prevGood = Number(m.completedQty || 0) + Number(m.pendingGoodQty || 0)
  const incomingGood = isApprovedDoc.value ? 0 : totalGoodQty.value
  const cumGood = prevGood + incomingGood
  return m.lines.map((ln) => {
    const reqQty = Number(ln.requiredQty || 0)
    const qtyPer = Number(ln.qtyPer || 0)
    const netIssued = Number(ln.issuedQty || 0) - Number(ln.returnedQty || 0)
    const consumed = Number(ln.consumedQty || 0)
    let cumNeed = 0
    if (cumGood > 0 && reqQty > 0) {
      cumNeed = planQty > 0 ? roundQty6((reqQty * cumGood) / planQty) : roundQty6(qtyPer * cumGood)
    }
    const liveNeedQty = isApprovedDoc.value ? 0 : Math.max(0, roundQty6(cumNeed - consumed))
    const rawShort = incomingGood > 0 && reqQty > 0 && cumNeed > netIssued ? roundQty6(cumNeed - netIssued) : 0
    const liveShortageQty = rawShort > 0 ? rawShort : 0
    return {
      ...ln,
      liveNeedQty,
      liveShortageQty,
      liveSatisfied: liveShortageQty <= 0,
    }
  })
})

const shortageMatchLines = computed(() => computedMatchLines.value.filter((ln) => !ln.liveSatisfied))
const hasMaterialShortage = computed(
  () => !isApprovedDoc.value && !!materialMatch.value?.hasBom && totalGoodQty.value > 0 && shortageMatchLines.value.length > 0,
)

async function loadMaterialMatch(orderId: string, applyDefaultQty = false) {
  if (!orderId) {
    materialMatch.value = null
    return
  }
  materialMatchLoading.value = true
  try {
    const res = await getMfgReceiptMaterialMatch({
      orderId,
      goodQty: '0',
      excludeReceiptId: props.docId || undefined,
    })
    if (form.orderId !== orderId) return
    materialMatch.value = res
    if (applyDefaultQty && isCreate.value && form.items.length === 1 && res.hasBom) {
      const ord = selectedOrder.value
      const planRem = Math.max(0, Number(ord?.planQty || 0) - Number(ord?.completedQty || 0) - Number(res.pendingGoodQty || 0))
      const maxRecv = Math.max(0, Number(res.maxReceivableQty || 0))
      const suggested = Math.min(planRem, maxRecv)
      form.items[0].goodQty = suggested > 0 ? String(suggested) : '0'
    }
  } catch {
    materialMatch.value = null
  } finally {
    materialMatchLoading.value = false
  }
}

const form = reactive({
  billDate: todayStr(),
  orderId: '',
  remark: '',
  items: [] as ReceiptFormLine[],
})

let initialSnapshot = ''
function snapshot(): string {
  return JSON.stringify(form)
}

const isCreate = computed(() => !props.docId)
const anyLineLocEnabled = computed(
  () => props.readonly || form.items.some((r) => isLocationEnabled(r.warehouseId)),
)
const orderOptions = computed(() =>
  isCreate.value ? orders.value.filter((o) => o.docStatus === 'approved' && !o.closed) : orders.value,
)
const selectedOrder = computed(() => orders.value.find((o) => o.id === form.orderId) || null)

function trackModeOf(row: ReceiptFormLine): string {
  return row.trackMode || ''
}

function isBatchDuplicate(row: ReceiptFormLine, idx: number): boolean {
  const bno = String(row.batchNo || '').trim()
  if (!bno || !row.itemId) return false
  return form.items.some((other, i) => i !== idx && other.itemId === row.itemId && String(other.batchNo || '').trim() === bno)
}

function itemLabelOf(row: ReceiptFormLine): string {
  if (row.itemCode || row.itemName) return `${row.itemCode || ''} ${row.itemName || ''}`.trim()
  return row.itemId || '-'
}

function emptyLine(ord?: MfgOrderView | null): ReceiptFormLine {
  return {
    itemId: ord?.itemId || '',
    itemCode: ord?.itemCode || '',
    itemName: ord?.itemName || '',
    trackMode: ord?.trackMode || '',
    warehouseId: ord?.targetWhId || warehouses.value[0]?.id || '',
    goodQty: '1',
    scrapQty: '0',
    batchNo: '',
    serialNos: [],
    serialPoolId: null,
    serialCount: 0,
    serialPreview: [],
    remark: '',
  }
}

function handleRowWhChange(row: ReceiptFormLine) {
  const validIds = new Set(getWarehouseLocations(row.warehouseId).map((l) => l.id))
  if (row.locationId && !validIds.has(row.locationId)) {
    row.locationId = ''
  }
}

function onOrderChange() {
  const ord = selectedOrder.value
  if (!ord) {
    materialMatch.value = null
    return
  }
  for (const line of form.items) {
    line.itemId = ord.itemId
    line.itemCode = ord.itemCode || ''
    line.itemName = ord.itemName || ''
    line.trackMode = ord.trackMode || ''
  }
  if (isCreate.value && form.items.length === 1) {
    const rem = Math.max(0, Number(ord.planQty || 0) - Number(ord.completedQty || 0))
    if (rem > 0) form.items[0].goodQty = String(rem)
    if (ord.targetWhId) form.items[0].warehouseId = ord.targetWhId
  }
  void loadMaterialMatch(ord.id, isCreate.value)
}

function resetForCreate() {
  currentDoc.value = null
  materialMatch.value = null
  activeTab.value = 'items'
  Object.assign(form, {
    billDate: todayStr(),
    orderId: '',
    remark: '',
    items: [emptyLine()],
  })
  initialSnapshot = snapshot()
  emit('dirtyChange', false)
  emit('loaded', null)
}

async function loadDoc(id: string) {
  loading.value = true
  emit('loading', true)
  try {
    if (!props.readonly) {
      void ensureRefs(false)
    }
    const detail = await getMfgReceipt(id)
    currentDoc.value = detail
    Object.assign(form, {
      billDate: formatDate(detail.billDate),
      orderId: detail.orderId,
      remark: detail.remark || '',
      items: (detail.items || []).map((it) => ({
        itemId: it.itemId,
        itemCode: it.itemCode || '',
        itemName: it.itemName || '',
        trackMode: it.trackMode || '',
        warehouseId: it.warehouseId,
        warehouseName: it.warehouseName || '',
        locationId: normalizeLocationId(it.locationId),
        locationName: it.locationName || '',
        goodQty: String(it.goodQty ?? '0'),
        scrapQty: String(it.scrapQty ?? '0'),
        batchNo: it.batchNo || '',
        serialNos: toSerialList(it.serialNos),
        serialPoolId: it.serialPoolId || null,
        serialCount: Number(it.serialCount ?? toSerialList(it.serialNos).length),
        serialPreview: it.serialPreview || toSerialList(it.serialNos).slice(0, 3),
        costUnitPrice: it.costUnitPrice,
        costAmount: it.costAmount,
        remark: it.remark || '',
      })),
    })
    if (!form.items.length) form.items.push(emptyLine(selectedOrder.value))
    initialSnapshot = snapshot()
    emit('dirtyChange', false)
    emit('loaded', detail)
    if (detail.orderId) {
      void loadMaterialMatch(detail.orderId, false)
    }
  } finally {
    loading.value = false
    emit('loading', false)
  }
}

async function init() {
  if (props.docId) {
    await loadDoc(props.docId)
  } else {
    await ensureRefs(true)
    resetForCreate()
  }
}

onMounted(() => {
  void init()
})

watch(
  () => props.readonly,
  (ro) => {
    if (!ro) {
      void ensureRefs(isCreate.value)
    }
  },
)

watch(
  () => props.docId,
  (id, prev) => {
    if (id === prev) return
    if (id) {
      void loadDoc(id)
    } else {
      resetForCreate()
    }
  },
)

function splitRow(index: number) {
  const src = form.items[index]
  if (!src) return
  form.items.splice(index + 1, 0, {
    ...src,
    goodQty: '0',
    scrapQty: '0',
    batchNo: '',
    serialNos: [],
    serialPoolId: null,
    serialCount: 0,
    serialPreview: [],
    locationId: undefined,
  })
}

function removeRow(index: number) {
  if (form.items.length <= 1) return
  form.items.splice(index, 1)
}

const totalGoodQty = computed(() => form.items.reduce((acc, l) => acc + (Number(l.goodQty) || 0), 0))
const totalScrapQty = computed(() => form.items.reduce((acc, l) => acc + (Number(l.scrapQty) || 0), 0))

const totalBarItems = computed<DocTotalItem[]>(() => {
  const arr: DocTotalItem[] = [
    { label: t('mfg.common.fields.lineCount'), value: form.items.length },
    { label: t('mfg.receipt.columns.totalGoodQty'), value: formatQty(totalGoodQty.value) },
    { label: t('mfg.receipt.columns.totalScrapQty'), value: formatQty(totalScrapQty.value), muted: totalScrapQty.value === 0 },
  ]
  if (canViewInvCost.value && currentDoc.value?.totalCostAmount != null) {
    arr.push({
      label: t('mfg.receipt.columns.totalCostAmount'),
      value: `¥${formatMoney(currentDoc.value.totalCostAmount)}`,
      highlight: true,
    })
  }
  return arr
})

async function handleSave(): Promise<boolean> {
  if (!form.orderId) {
    ElMessage.warning(t('mfg.common.messages.selectOrderFirst'))
    return false
  }
  const validLines = form.items.filter((l) => Number(l.goodQty) > 0 || Number(l.scrapQty) > 0)
  if (!validLines.length) {
    ElMessage.warning(t('mfg.receipt.messages.atLeastOneLine'))
    return false
  }
  if (validLines.some((l) => !l.warehouseId)) {
    ElMessage.warning(t('mfg.receipt.messages.selectReceiptWh'))
    return false
  }
  const seenBatch = new Map<string, number>()
  for (let i = 0; i < validLines.length; i += 1) {
    const line = validLines[i]
    if (isLocationEnabled(line.warehouseId) && Number(line.goodQty || 0) > 0 && !normalizeLocationId(line.locationId)) {
      ElMessage.warning(t('mfg.receipt.messages.locationRequired', { line: i + 1 }))
      return false
    }
    const mode = trackModeOf(line)
    const goodQty = Number(line.goodQty || 0)
    const serialCnt = line.serialPoolId ? Number(line.serialCount || 0) : (line.serialNos || []).length
    const batchNo = String(line.batchNo || '').trim()
    if (mode === 'batch' && !batchNo) {
      ElMessage.warning(t('mfg.common.messages.batchRequired', { line: i + 1 }))
      return false
    }
    if (batchNo) {
      const bKey = `${line.itemId}::${batchNo}`
      const prevRow = seenBatch.get(bKey)
      if (prevRow != null) {
        ElMessage.warning(t('mfg.receipt.messages.duplicateBatch', { line: i + 1, prevLine: prevRow, batchNo }))
        return false
      }
      seenBatch.set(bKey, i + 1)
    }
    if (mode === 'serial') {
      if (goodQty > 0 && !serialCnt) {
        ElMessage.warning(t('mfg.common.messages.serialRequired', { line: i + 1 }))
        return false
      }
      if (serialCnt !== goodQty) {
        ElMessage.warning(t('mfg.receipt.messages.serialQtyMismatch', { line: i + 1, serialCount: serialCnt, qty: goodQty }))
        return false
      }
    } else if (serialCnt && serialCnt !== goodQty) {
      ElMessage.warning(t('mfg.receipt.messages.serialQtyMismatch', { line: i + 1, serialCount: serialCnt, qty: goodQty }))
      return false
    }
  }
  if (hasMaterialShortage.value) {
    const first = shortageMatchLines.value[0]
    const label =
      [first.itemCode, first.itemName].filter(Boolean).join(' ') ||
      t('mfg.receipt.messages.lineItemFallback', { line: first.lineNo })
    const more =
      shortageMatchLines.value.length > 1
        ? t('mfg.receipt.messages.moreShortageItems', { count: shortageMatchLines.value.length })
        : ''
    ElMessage.warning(
      t('mfg.receipt.messages.materialShortageBlocked', {
        label,
        need: formatQty(first.liveNeedQty),
        available: formatQty(first.availablePickQty),
        shortage: formatQty(first.liveShortageQty),
        more,
      }),
    )
    return false
  }
  saving.value = true
  try {
    const payload = {
      billDate: `${form.billDate}T00:00:00Z`,
      orderId: form.orderId,
      warehouseId: validLines[0].warehouseId,
      remark: form.remark,
      items: validLines.map((l) => ({
        goodQty: String(l.goodQty || '0'),
        scrapQty: String(l.scrapQty || '0'),
        warehouseId: l.warehouseId,
        locationId: toPayloadLocationId(l.locationId),
        batchNo: (l.batchNo || '').trim(),
        serialPoolId: l.serialPoolId || null,
        serialNos: !l.serialPoolId ? (l.serialNos || []).join(',') : '',
        remark: l.remark || '',
      })),
    }
    if (isCreate.value) {
      await createMfgReceipt(payload)
      ElMessage.success(t('mfg.receipt.messages.created'))
    } else {
      await updateMfgReceipt(props.docId, payload)
      ElMessage.success(t('mfg.receipt.messages.updated'))
    }
    initialSnapshot = snapshot()
    emit('dirtyChange', false)
    emit('saved', currentDoc.value)
    return true
  } finally {
    saving.value = false
  }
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

const orderViewLabel = computed(() => {
  if (currentDoc.value?.orderBillNo) return currentDoc.value.orderBillNo
  const o = selectedOrder.value
  return o ? `${o.billNo} - ${o.itemName || ''}` : ''
})

async function reload() {
  if (props.docId) {
    await loadDoc(props.docId)
  }
}

defineExpose({ handleSave, isDirty, reload, saving })
</script>

<template>
  <div v-loading="loading" class="space-y-3">
    <DocHeaderCard :audit-doc="currentDoc">
      <DocKvField :label="t('mfg.common.fields.order')" required :span="2" :readonly="readonly" :locked="!readonly && !isCreate" :value="orderViewLabel">
        <template v-if="readonly && currentDoc?.orderBillNo" #view>
          <el-link
            type="primary"
            class="font-mono"
            @click="router.push({ path: '/mfg/order/edit', query: { id: currentDoc.orderId, mode: 'view' } })"
          >
            {{ currentDoc.orderBillNo }}
          </el-link>
        </template>
        <el-select
          v-model="form.orderId"
          filterable
          :placeholder="t('mfg.receipt.header.selectOrderPlaceholder')"
          style="width: 100%"
          :disabled="!isCreate"
          @change="onOrderChange"
        >
          <el-option
            v-for="o in orderOptions"
            :key="o.id"
            :label="`${o.billNo} - ${o.itemName || ''} ${t('mfg.receipt.header.orderOptionProgress', { completed: o.completedQty, plan: o.planQty })}`"
            :value="o.id"
          />
        </el-select>
      </DocKvField>
      <DocKvField :label="t('mfg.receipt.columns.billDate')" :readonly="readonly" mono :value="form.billDate">
        <el-date-picker v-model="form.billDate" type="date" value-format="YYYY-MM-DD" style="width: 100%" />
      </DocKvField>
      <DocKvField :label="t('mfg.receipt.header.orderProgress')" readonly :value="selectedOrder ? `${formatQty(selectedOrder.completedQty)} / ${formatQty(selectedOrder.planQty)}` : ''">
        <template #view>
          <span v-if="selectedOrder" class="text-xs text-gray-600">
            {{
              t('mfg.receipt.header.progressText', {
                plan: formatQty(selectedOrder.planQty),
                completed: formatQty(selectedOrder.completedQty),
                scrap: formatQty(selectedOrder.scrapQty),
              })
            }}
            <template v-if="materialMatch?.hasBom && !isApprovedDoc">
              / {{ t('mfg.receipt.header.receivableLabel') }}
              <span :class="Number(materialMatch.maxReceivableQty || 0) > 0 ? 'font-semibold text-emerald-700' : 'font-semibold text-red-600'">
                {{ formatQty(materialMatch.maxReceivableQty) }}
              </span>
            </template>
          </span>
          <span v-else class="text-xs text-gray-400">{{ t('mfg.receipt.header.selectOrderHint') }}</span>
        </template>
      </DocKvField>
      <DocKvField :label="t('mfg.common.fields.headerRemark')" :span="4" :readonly="readonly" :value="form.remark">
        <el-input v-model="form.remark" :placeholder="t('mfg.receipt.header.remarkPlaceholder')" />
      </DocKvField>
    </DocHeaderCard>

    <DocBodyCard
      v-model="activeTab"
      bill-type="mfg_receipt"
      :bill-id="currentDoc?.id"
      :bill-no="currentDoc?.billNo"
      :readonly="readonly"
      :items-label="t('mfg.receipt.body.itemsTab')"
      :items-count="form.items.length"
    >
      <template #toolbar>
        <span class="text-xs text-gray-500">{{ t('mfg.receipt.body.toolbarHint') }}</span>
        <DocColumnSelector
          v-model="lineVisibleKeys"
          compact
          :columns="lineColumns"
          :presets="linePresets"
          :active-preset="lineActivePreset"
          @apply-preset="applyLinePreset"
          @reset="resetLineColumns"
        />
      </template>

      <el-table :data="form.items" class="erp-bill-table" :max-height="520" size="small" style="width: 100%">
        <el-table-column type="index" label="#" width="46" fixed="left" align="center" />
        <el-table-column :label="t('mfg.common.fields.finishedItem')" min-width="210" fixed="left">
          <template #default="{ row }">
            <div class="font-medium text-gray-900">{{ itemLabelOf(row) }}</div>
            <div v-if="trackModeOf(row) === 'batch'" class="text-xs text-orange-600">{{ t('mfg.common.trackMode.batch') }}</div>
            <div v-else-if="trackModeOf(row) === 'serial'" class="text-xs text-blue-600">{{ t('mfg.common.trackMode.serial') }}</div>
          </template>
        </el-table-column>
        <el-table-column v-if="isColVisible('warehouse')" :label="t('mfg.receipt.columns.receiptWh')" width="150">
          <template #default="{ row }">
            <el-select
              v-if="!readonly"
              v-model="row.warehouseId"
              size="small"
              style="width: 100%"
              @change="handleRowWhChange(row)"
            >
              <el-option v-for="w in warehouses" :key="w.id" :label="w.whName" :value="w.id" />
            </el-select>
            <span v-else>{{ row.warehouseName || warehouseNameOf(row.warehouseId) }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="isColVisible('warehouse') && anyLineLocEnabled" :label="t('mfg.common.fields.location')" width="165">
          <template #default="{ row }">
            <span v-if="readonly || !isLocationEnabled(row.warehouseId)" class="text-gray-500">
              {{ formatLocation(row.locationId, undefined, row.locationName) }}
            </span>
            <el-select
              v-else
              v-model="row.locationId"
              filterable
              clearable
              :placeholder="t('mfg.common.placeholders.selectLocation')"
              size="small"
              style="width: 100%"
            >
              <el-option
                v-for="loc in getWarehouseLocations(row.warehouseId)"
                :key="loc.id"
                :label="formatLocationLabel(loc)"
                :value="loc.id"
              />
            </el-select>
          </template>
        </el-table-column>
        <el-table-column :label="t('mfg.receipt.columns.goodQty')" width="105" align="right">
          <template #default="{ row }">
            <el-input v-if="!readonly" v-model="row.goodQty" size="small" />
            <span v-else class="tabular-nums font-semibold">{{ formatQty(row.goodQty) }}</span>
          </template>
        </el-table-column>
        <el-table-column :label="t('mfg.receipt.columns.scrapQty')" width="105" align="right">
          <template #default="{ row }">
            <el-input v-if="!readonly" v-model="row.scrapQty" size="small" />
            <span v-else class="tabular-nums">{{ formatQty(row.scrapQty) }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="isColVisible('batchNo')" :label="t('mfg.common.fields.batchNo')" width="200">
          <template #default="{ row, $index }">
            <BatchSerialInput
              field="batch"
              v-model="row.batchNo"
              :item-id="row.itemId"
              :warehouse-id="row.warehouseId"
              :track-mode="trackModeOf(row)"
              :qty="row.goodQty"
              direction="in"
              manual-batch
              :duplicate-batch="isBatchDuplicate(row, $index)"
              :disabled="readonly"
            />
          </template>
        </el-table-column>
        <el-table-column v-if="isColVisible('serialNos')" :label="t('mfg.common.fields.serialNos')" min-width="200">
          <template #default="{ row, $index }">
            <BatchSerialInput
              field="serial"
              v-model="row.serialNos"
              v-model:pool-id="row.serialPoolId"
              v-model:serial-count="row.serialCount"
              v-model:serial-preview="row.serialPreview"
              pool-mode
              :item-id="row.itemId"
              :warehouse-id="row.warehouseId"
              :track-mode="trackModeOf(row)"
              :qty="row.goodQty"
              direction="in"
              :exclude-pool-ids="form.items.filter((_, i) => i !== $index).map((l) => l.serialPoolId)"
              :exclude-serial-nos="form.items.filter((_, i) => i !== $index).flatMap((l) => l.serialNos || [])"
              :disabled="readonly"
            />
          </template>
        </el-table-column>
        <el-table-column
          v-if="readonly && canViewInvCost && isColVisible('costUnitPrice')"
          :label="t('mfg.common.fields.costUnitPriceExclTax')"
          width="110"
          align="right"
        >
          <template #default="{ row }">{{ formatPrice(row.costUnitPrice) }}</template>
        </el-table-column>
        <el-table-column
          v-if="readonly && canViewInvCost && isColVisible('costAmount')"
          :label="t('mfg.common.fields.costAmountExclTax')"
          width="110"
          align="right"
        >
          <template #default="{ row }">
            <span class="font-medium tabular-nums">{{ formatMoney(row.costAmount) }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="isColVisible('remark')" :label="t('mfg.common.fields.lineRemark')" min-width="120">
          <template #default="{ row }">
            <el-input v-if="!readonly" v-model="row.remark" size="small" />
            <span v-else>{{ row.remark || '—' }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="!readonly" :label="t('mfg.common.fields.operation')" width="100" align="center" fixed="right">
          <template #default="{ $index }">
            <el-button link type="primary" size="small" @click="splitRow($index)">{{ t('mfg.common.actions.splitRow') }}</el-button>
            <el-button link type="danger" size="small" :disabled="form.items.length <= 1" @click="removeRow($index)">
              {{ t('mfg.common.actions.removeShort') }}
            </el-button>
          </template>
        </el-table-column>
      </el-table>

      <div
        v-if="form.orderId && (materialMatchLoading || computedMatchLines.length > 0)"
        v-loading="materialMatchLoading"
        class="mt-4 rounded-md border border-gray-200 bg-white p-3"
      >
        <div class="mb-2 flex flex-wrap items-center justify-between gap-2">
          <div class="flex items-center gap-2">
            <span class="text-sm font-medium text-gray-800">{{ t('mfg.receipt.materialMatch.title') }}</span>
            <el-tag v-if="hasMaterialShortage" type="danger" size="small">{{ t('mfg.receipt.materialMatch.shortageTag') }}</el-tag>
            <el-tag v-else-if="!isApprovedDoc && totalGoodQty > 0" type="success" size="small">{{ t('mfg.receipt.materialMatch.readyTag') }}</el-tag>
            <span v-if="materialMatch?.hasBom && !isApprovedDoc" class="text-xs text-gray-500">
              {{ t('mfg.receipt.materialMatch.maxReceivablePrefix') }}
              <strong class="text-gray-800">{{ formatQty(materialMatch.maxReceivableQty) }}</strong>
              <template v-if="Number(materialMatch.pendingGoodQty || 0) > 0">
                {{ t('mfg.receipt.materialMatch.pendingDraftHint', { qty: formatQty(materialMatch.pendingGoodQty) }) }}
              </template>
            </span>
          </div>
        </div>

        <el-alert
          v-if="hasMaterialShortage"
          type="error"
          :closable="false"
          show-icon
          class="mb-2"
          :title="t('mfg.receipt.materialMatch.shortageAlert', { goodQty: formatQty(totalGoodQty), count: shortageMatchLines.length })"
        />

        <div class="overflow-hidden rounded-[10px] border border-slate-200">
          <el-table :data="computedMatchLines" class="erp-bill-table" size="small" style="width: 100%">
          <el-table-column type="index" label="#" width="44" align="center" />
          <el-table-column :label="t('mfg.common.fields.childItem')" min-width="200">
            <template #default="{ row }">
              <div>{{ [row.itemCode, row.itemName].filter(Boolean).join(' ') || row.childItemId }}</div>
              <div v-if="row.spec" class="text-xs text-gray-400">{{ row.spec }}</div>
            </template>
          </el-table-column>
          <el-table-column prop="unitName" :label="t('mfg.common.fields.unit')" width="70" align="center" />
          <el-table-column :label="t('mfg.receipt.materialMatch.requiredQty')" width="95" align="right">
            <template #default="{ row }">
              <span class="tabular-nums">{{ formatQty(row.requiredQty) }}</span>
            </template>
          </el-table-column>
          <el-table-column :label="t('mfg.receipt.materialMatch.netIssuedQty')" width="95" align="right">
            <template #default="{ row }">
              <span class="tabular-nums">{{ formatQty(row.netIssuedQty) }}</span>
            </template>
          </el-table-column>
          <el-table-column :label="t('mfg.receipt.materialMatch.consumedQty')" width="95" align="right">
            <template #default="{ row }">
              <span class="tabular-nums text-gray-500">{{ formatQty(row.consumedQty) }}</span>
            </template>
          </el-table-column>
          <el-table-column :label="t('mfg.receipt.materialMatch.availablePickQty')" width="95" align="right">
            <template #default="{ row }">
              <span class="tabular-nums font-medium">{{ formatQty(row.availablePickQty) }}</span>
            </template>
          </el-table-column>
          <el-table-column v-if="!isApprovedDoc" :label="t('mfg.receipt.materialMatch.liveNeedQty')" width="95" align="right">
            <template #default="{ row }">
              <span class="tabular-nums">{{ formatQty(row.liveNeedQty) }}</span>
            </template>
          </el-table-column>
          <el-table-column v-if="!isApprovedDoc" :label="t('mfg.receipt.materialMatch.shortage')" width="95" align="right">
            <template #default="{ row }">
              <span :class="row.liveShortageQty > 0 ? 'tabular-nums font-semibold text-red-600' : 'tabular-nums text-gray-400'">
                {{ formatQty(row.liveShortageQty) }}
              </span>
            </template>
          </el-table-column>
          <el-table-column v-if="!isApprovedDoc" :label="t('mfg.common.fields.status')" width="80" align="center">
            <template #default="{ row }">
              <el-tag v-if="row.liveSatisfied" type="success" size="small">{{ t('mfg.receipt.materialMatch.sufficient') }}</el-tag>
              <el-tag v-else type="danger" size="small">{{ t('mfg.receipt.materialMatch.insufficient') }}</el-tag>
            </template>
          </el-table-column>
        </el-table>
        </div>
      </div>

      <template #footer-left>
        <span>
          {{ t('mfg.common.footer.totalLinesPrefix') }}<strong class="font-semibold text-slate-900">{{ form.items.length }}</strong>{{ t('mfg.common.footer.totalLinesSuffix') }} · {{ t('mfg.receipt.body.footerGoodQty') }} <strong class="erp-num font-semibold text-slate-900">{{ formatQty(totalGoodQty) }}</strong> · {{ t('mfg.receipt.body.footerScrapQty') }} <strong class="erp-num font-semibold text-slate-900">{{ formatQty(totalScrapQty) }}</strong>
        </span>
      </template>

      <template #footer-right>
        <span
          v-for="(item, idx) in totalBarItems.filter((x) => x.label === t('mfg.receipt.columns.totalCostAmount'))"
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
