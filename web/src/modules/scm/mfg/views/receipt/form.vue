<script setup lang="ts">
/**
 * 生产完工入库单表单主体（新建 / 编辑 / 查看共用，专属页面 edit/index.vue 使用）。
 */
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage } from 'element-plus'
import {
  DocAttachmentsPanel,
  DocAuditInfo,
  DocColumnSelector,
  DocLogsPanel,
  DocTraceGraph,
  useColumnConfig,
  useFieldPerm,
  type DocTotalItem,
} from '@/erp-kit'
import BatchSerialInput from '../../../components/BatchSerialInput.vue'
import {
  formatLocationLabel,
  normalizeLocationId,
  toPayloadLocationId,
} from '../../../components/useWarehouseLocations'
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
  type MfgItemOption,
  type MfgLocationOption,
  type MfgOrderView,
  type MfgReceiptView,
  type MfgWarehouseOption,
  type ReceiptMaterialMatchLine,
  type ReceiptMaterialMatchResp,
} from '../../api'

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
}>()

const router = useRouter()
const { canViewInvCost } = useFieldPerm()

// ==================== 引用选项 ====================

const orders = ref<MfgOrderView[]>([])
const warehouses = ref<MfgWarehouseOption[]>([])
const items = ref<MfgItemOption[]>([])
const locations = ref<MfgLocationOption[]>([])
let refsLoaded = false

const itemMap = computed(() => new Map(items.value.map((it) => [it.id, it])))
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

async function ensureRefs() {
  if (refsLoaded) return
  const [oRes, orgRes] = await Promise.all([
    listMfgOrderOptions().then((list) => ({ list: list as unknown as MfgOrderView[] })).catch(() => ({ list: [] as MfgOrderView[] })),
    listMfgOrgOptions().catch(() => ({ users: [], depts: [], items: [], warehouses: [], locations: [] })),
  ])
  orders.value = oRes.list || []
  warehouses.value = orgRes?.warehouses || []
  items.value = orgRes?.items || []
  locations.value = orgRes?.locations || []
  refsLoaded = true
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
    { key: 'item', label: '产成品', group: '核心字段', locked: true },
    { key: 'goodQty', label: '合格量', group: '核心字段', locked: true },
    { key: 'scrapQty', label: '不良量', group: '核心字段', locked: true },
    { key: 'warehouse', label: '入库仓库', group: '仓储与追溯', defaultVisible: true },
    { key: 'batchNo', label: '批次号', group: '仓储与追溯', defaultVisible: true },
    { key: 'serialNos', label: '序列号', group: '仓储与追溯', defaultVisible: true },
    { key: 'costUnitPrice', label: '成本单价', group: '成本核算', defaultVisible: true },
    { key: 'costAmount', label: '成本金额', group: '成本核算', defaultVisible: true },
    { key: 'remark', label: '行备注', group: '其他信息', defaultVisible: false },
  ],
  [
    { key: 'all', label: '全部', keys: '*' },
    { key: 'compact', label: '精简', keys: ['item', 'goodQty', 'scrapQty', 'warehouse', 'batchNo', 'serialNos'] },
    { key: 'cost', label: '成本核算', keys: ['item', 'goodQty', 'costUnitPrice', 'costAmount'] },
  ],
)

// ==================== 表单状态 ====================

interface ReceiptFormLine {
  itemId: string
  itemCode: string
  itemName: string
  trackMode: string
  warehouseId: string
  locationId?: string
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
  return row.trackMode || itemMap.value.get(row.itemId)?.trackMode || ''
}

function isBatchDuplicate(row: ReceiptFormLine, idx: number): boolean {
  const bno = String(row.batchNo || '').trim()
  if (!bno || !row.itemId) return false
  return form.items.some((other, i) => i !== idx && other.itemId === row.itemId && String(other.batchNo || '').trim() === bno)
}

function itemLabelOf(row: ReceiptFormLine): string {
  if (row.itemCode || row.itemName) return `${row.itemCode || ''} ${row.itemName || ''}`.trim()
  const it = itemMap.value.get(row.itemId)
  if (it) return `${it.itemCode} ${it.itemName}`
  return row.itemId || '-'
}

function emptyLine(ord?: MfgOrderView | null): ReceiptFormLine {
  const info = ord ? itemMap.value.get(ord.itemId) : undefined
  return {
    itemId: ord?.itemId || '',
    itemCode: ord?.itemCode || info?.itemCode || '',
    itemName: ord?.itemName || info?.itemName || '',
    trackMode: info?.trackMode || '',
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
  const info = itemMap.value.get(ord.itemId)
  for (const line of form.items) {
    line.itemId = ord.itemId
    line.itemCode = ord.itemCode || info?.itemCode || ''
    line.itemName = ord.itemName || info?.itemName || ''
    line.trackMode = info?.trackMode || ''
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
  emit('loaded', null)
}

async function loadDoc(id: string) {
  loading.value = true
  emit('loading', true)
  try {
    await ensureRefs()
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
        locationId: normalizeLocationId(it.locationId),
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
  await ensureRefs()
  if (props.docId) {
    await loadDoc(props.docId)
  } else {
    resetForCreate()
  }
}

onMounted(() => {
  void init()
})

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
    { label: '明细行数', value: form.items.length },
    { label: '合格入库量', value: formatQty(totalGoodQty.value) },
    { label: '不良报废量', value: formatQty(totalScrapQty.value), muted: totalScrapQty.value === 0 },
  ]
  if (canViewInvCost.value && currentDoc.value?.totalCostAmount != null) {
    arr.push({
      label: '入库成本金额(未税)',
      value: `¥${formatMoney(currentDoc.value.totalCostAmount)}`,
      highlight: true,
    })
  }
  return arr
})

async function handleSave(): Promise<boolean> {
  if (!form.orderId) {
    ElMessage.warning('请选择生产订单')
    return false
  }
  const validLines = form.items.filter((l) => Number(l.goodQty) > 0 || Number(l.scrapQty) > 0)
  if (!validLines.length) {
    ElMessage.warning('请至少录入一条有效入库明细')
    return false
  }
  if (validLines.some((l) => !l.warehouseId)) {
    ElMessage.warning('请为每条明细选择入库仓库')
    return false
  }
  const seenBatch = new Map<string, number>()
  for (let i = 0; i < validLines.length; i += 1) {
    const line = validLines[i]
    if (isLocationEnabled(line.warehouseId) && Number(line.goodQty || 0) > 0 && !normalizeLocationId(line.locationId)) {
      ElMessage.warning(`第 ${i + 1} 行：所选入库仓库已启用库位管理，请选择入库库位`)
      return false
    }
    const mode = trackModeOf(line)
    const goodQty = Number(line.goodQty || 0)
    const serialCnt = line.serialPoolId ? Number(line.serialCount || 0) : (line.serialNos || []).length
    const batchNo = String(line.batchNo || '').trim()
    if (mode === 'batch' && !batchNo) {
      ElMessage.warning(`第 ${i + 1} 行物料为批次管理，请填写批次号`)
      return false
    }
    if (batchNo) {
      const bKey = `${line.itemId}::${batchNo}`
      const prevRow = seenBatch.get(bKey)
      if (prevRow != null) {
        ElMessage.warning(`第 ${i + 1} 行与第 ${prevRow} 行物料批次号「${batchNo}」重复，请修改`)
        return false
      }
      seenBatch.set(bKey, i + 1)
    }
    if (mode === 'serial') {
      if (goodQty > 0 && !serialCnt) {
        ElMessage.warning(`第 ${i + 1} 行物料为序列号管理，请录入序列号`)
        return false
      }
      if (serialCnt !== goodQty) {
        ElMessage.warning(`第 ${i + 1} 行序列号数量（${serialCnt}）与合格量（${goodQty}）不一致`)
        return false
      }
    } else if (serialCnt && serialCnt !== goodQty) {
      ElMessage.warning(`第 ${i + 1} 行序列号数量（${serialCnt}）与合格量（${goodQty}）不一致`)
      return false
    }
  }
  if (hasMaterialShortage.value) {
    const first = shortageMatchLines.value[0]
    const label = [first.itemCode, first.itemName].filter(Boolean).join(' ') || `第${first.lineNo}行物料`
    const more = shortageMatchLines.value.length > 1 ? ` 等 ${shortageMatchLines.value.length} 项物料` : ''
    ElMessage.warning(
      `领用物料库存不足，不允许入库：${label}（本次需耗 ${formatQty(first.liveNeedQty)}，领用余量 ${formatQty(first.availablePickQty)}，缺口 ${formatQty(first.liveShortageQty)}）${more}，请先完成生产领料`,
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
      ElMessage.success('生产完工入库单创建成功')
    } else {
      await updateMfgReceipt(props.docId, payload)
      ElMessage.success('生产完工入库单已更新')
    }
    initialSnapshot = snapshot()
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

async function reload() {
  if (props.docId) {
    await loadDoc(props.docId)
  }
}

defineExpose({ handleSave, isDirty, reload, saving })
</script>

<template>
  <div v-loading="loading" class="space-y-3">
    <!-- 表头卡片 -->
    <div class="rounded-lg border border-gray-200 bg-white px-4 pt-3.5 pb-3">
      <el-form :model="form" label-width="84px" size="small" :disabled="readonly">
        <div class="grid grid-cols-1 gap-x-4 md:grid-cols-4">
          <el-form-item label="生产订单" required class="md:col-span-2">
            <el-select
              v-model="form.orderId"
              filterable
              placeholder="选择已审核未关闭的生产订单"
              style="width: 100%"
              :disabled="!isCreate"
              @change="onOrderChange"
            >
              <el-option
                v-for="o in orderOptions"
                :key="o.id"
                :label="`${o.billNo} - ${o.itemName || ''} (已完${o.completedQty}/${o.planQty})`"
                :value="o.id"
              />
            </el-select>
          </el-form-item>
          <el-form-item label="入库日期">
            <el-date-picker v-model="form.billDate" type="date" value-format="YYYY-MM-DD" style="width: 100%" />
          </el-form-item>
          <el-form-item label="订单进度">
            <span v-if="selectedOrder" class="text-xs text-gray-600">
              计划 {{ formatQty(selectedOrder.planQty) }} / 已完工 {{ formatQty(selectedOrder.completedQty) }} / 已报废
              {{ formatQty(selectedOrder.scrapQty) }}
              <template v-if="materialMatch?.hasBom && !isApprovedDoc">
                / 领料可入
                <span :class="Number(materialMatch.maxReceivableQty || 0) > 0 ? 'font-semibold text-emerald-700' : 'font-semibold text-red-600'">
                  {{ formatQty(materialMatch.maxReceivableQty) }}
                </span>
              </template>
            </span>
            <span v-else class="text-xs text-gray-400">选择生产订单后自动带出</span>
          </el-form-item>
          <el-form-item label="整单备注" class="md:col-span-4">
            <el-input v-model="form.remark" placeholder="入库说明" />
          </el-form-item>
        </div>
      </el-form>
      <div v-if="currentDoc?.orderBillNo" class="mt-1.5 border-t border-gray-100 pt-2.5 text-xs text-gray-500">
        源单：生产订单
        <el-link
          type="primary"
          class="ml-1 font-mono"
          @click="router.push({ path: '/mfg/order', query: { billNo: currentDoc.orderBillNo } })"
        >
          {{ currentDoc.orderBillNo }}
        </el-link>
      </div>
    </div>

    <!-- 表体页签卡片 -->
    <div class="rounded-lg border border-gray-200 bg-white px-4 py-3">
      <el-tabs v-model="activeTab" class="erp-doc-body-tabs">
        <el-tab-pane label="入库明细" name="items">
          <div class="mb-2 flex flex-wrap items-center justify-between gap-2">
            <span class="text-xs text-gray-500">支持分批入库；点行内「拆行」可按不同批次 / 序列号分别入库</span>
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
            <el-table-column label="产成品" min-width="200">
              <template #default="{ row }">
                <div>{{ itemLabelOf(row) }}</div>
                <div v-if="trackModeOf(row) === 'batch'" class="text-xs text-orange-600">批次管理</div>
                <div v-else-if="trackModeOf(row) === 'serial'" class="text-xs text-blue-600">序列号管理</div>
              </template>
            </el-table-column>
            <el-table-column v-if="isColVisible('warehouse')" label="入库仓库" width="150">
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
                <span v-else>{{ warehouseNameOf(row.warehouseId) }}</span>
              </template>
            </el-table-column>
            <el-table-column v-if="isColVisible('warehouse') && anyLineLocEnabled" label="库位" width="165">
              <template #default="{ row }">
                <span v-if="readonly || !isLocationEnabled(row.warehouseId)" class="text-gray-500">
                  {{ formatLocation(row.locationId) }}
                </span>
                <el-select
                  v-else
                  v-model="row.locationId"
                  filterable
                  clearable
                  placeholder="选择库位"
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
            <el-table-column label="合格量" width="105" align="right">
              <template #default="{ row }">
                <el-input v-if="!readonly" v-model="row.goodQty" size="small" />
                <span v-else class="tabular-nums font-medium">{{ formatQty(row.goodQty) }}</span>
              </template>
            </el-table-column>
            <el-table-column label="不良量" width="105" align="right">
              <template #default="{ row }">
                <el-input v-if="!readonly" v-model="row.scrapQty" size="small" />
                <span v-else class="tabular-nums">{{ formatQty(row.scrapQty) }}</span>
              </template>
            </el-table-column>
            <el-table-column v-if="isColVisible('batchNo')" label="批次号" width="200">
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
            <el-table-column v-if="isColVisible('serialNos')" label="序列号" min-width="200">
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
              label="成本单价(未税)"
              width="110"
              align="right"
            >
              <template #default="{ row }">{{ formatPrice(row.costUnitPrice) }}</template>
            </el-table-column>
            <el-table-column
              v-if="readonly && canViewInvCost && isColVisible('costAmount')"
              label="成本金额(未税)"
              width="110"
              align="right"
            >
              <template #default="{ row }">
                <span class="font-medium tabular-nums">{{ formatMoney(row.costAmount) }}</span>
              </template>
            </el-table-column>
            <el-table-column v-if="isColVisible('remark')" label="行备注" min-width="120">
              <template #default="{ row }">
                <el-input v-if="!readonly" v-model="row.remark" size="small" />
                <span v-else>{{ row.remark || '-' }}</span>
              </template>
            </el-table-column>
            <el-table-column v-if="!readonly" label="" width="100" align="center" fixed="right">
              <template #default="{ $index }">
                <el-button link type="primary" size="small" @click="splitRow($index)">拆行</el-button>
                <el-button link type="danger" size="small" :disabled="form.items.length <= 1" @click="removeRow($index)">
                  删
                </el-button>
              </template>
            </el-table-column>
          </el-table>

          <div
            class="mt-3 flex flex-wrap items-center justify-between gap-4 rounded-md border border-slate-200/80 bg-slate-50 px-4 py-2.5 text-sm"
          >
            <span class="text-xs text-gray-500">
              注：审核过账按工单当前分批单位成本入账库存，并回写工单完工 / 报废数量与入库成本
            </span>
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

          <!-- 领用物料匹配校验面板 -->
          <div
            v-if="form.orderId && (materialMatchLoading || computedMatchLines.length > 0)"
            v-loading="materialMatchLoading"
            class="mt-4 rounded-md border border-gray-200 bg-white p-3"
          >
            <div class="mb-2 flex flex-wrap items-center justify-between gap-2">
              <div class="flex items-center gap-2">
                <span class="text-sm font-medium text-gray-800">领用物料匹配</span>
                <el-tag v-if="hasMaterialShortage" type="danger" size="small">领用库存不足</el-tag>
                <el-tag v-else-if="!isApprovedDoc && totalGoodQty > 0" type="success" size="small">领用齐套</el-tag>
                <span v-if="materialMatch?.hasBom && !isApprovedDoc" class="text-xs text-gray-500">
                  按当前已领物料最多可入库
                  <strong class="text-gray-800">{{ formatQty(materialMatch.maxReceivableQty) }}</strong>
                  <template v-if="Number(materialMatch.pendingGoodQty || 0) > 0">
                    （另有未审核入库草稿 {{ formatQty(materialMatch.pendingGoodQty) }}）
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
              :title="`当前入库合格量 ${formatQty(totalGoodQty)} 存在 ${shortageMatchLines.length} 项子件领用库存不足，不允许入库，请先完成生产领料或调低入库数量。`"
            />

            <el-table :data="computedMatchLines" border stripe size="small">
              <el-table-column type="index" label="#" width="45" align="center" />
              <el-table-column label="子件物料" min-width="200">
                <template #default="{ row }">
                  <div>{{ [row.itemCode, row.itemName].filter(Boolean).join(' ') || row.childItemId }}</div>
                  <div v-if="row.spec" class="text-xs text-gray-400">{{ row.spec }}</div>
                </template>
              </el-table-column>
              <el-table-column prop="unitName" label="单位" width="70" align="center" />
              <el-table-column label="工单应领" width="95" align="right">
                <template #default="{ row }">
                  <span class="tabular-nums">{{ formatQty(row.requiredQty) }}</span>
                </template>
              </el-table-column>
              <el-table-column label="净已领量" width="95" align="right">
                <template #default="{ row }">
                  <span class="tabular-nums">{{ formatQty(row.netIssuedQty) }}</span>
                </template>
              </el-table-column>
              <el-table-column label="前期已耗" width="95" align="right">
                <template #default="{ row }">
                  <span class="tabular-nums text-gray-500">{{ formatQty(row.consumedQty) }}</span>
                </template>
              </el-table-column>
              <el-table-column label="领用余量" width="95" align="right">
                <template #default="{ row }">
                  <span class="tabular-nums font-medium">{{ formatQty(row.availablePickQty) }}</span>
                </template>
              </el-table-column>
              <el-table-column v-if="!isApprovedDoc" label="本次需耗" width="95" align="right">
                <template #default="{ row }">
                  <span class="tabular-nums">{{ formatQty(row.liveNeedQty) }}</span>
                </template>
              </el-table-column>
              <el-table-column v-if="!isApprovedDoc" label="缺口" width="95" align="right">
                <template #default="{ row }">
                  <span :class="row.liveShortageQty > 0 ? 'tabular-nums font-semibold text-red-600' : 'tabular-nums text-gray-400'">
                    {{ formatQty(row.liveShortageQty) }}
                  </span>
                </template>
              </el-table-column>
              <el-table-column v-if="!isApprovedDoc" label="状态" width="80" align="center">
                <template #default="{ row }">
                  <el-tag v-if="row.liveSatisfied" type="success" size="small">充足</el-tag>
                  <el-tag v-else type="danger" size="small">不足</el-tag>
                </template>
              </el-table-column>
            </el-table>
          </div>
        </el-tab-pane>

        <el-tab-pane v-if="currentDoc" label="凭证附件" name="attachments">
          <DocAttachmentsPanel
            v-if="activeTab === 'attachments'"
            bill-type="mfg_receipt"
            :bill-id="currentDoc.id"
            :bill-no="currentDoc.billNo"
            :readonly="readonly"
          />
        </el-tab-pane>

        <el-tab-pane v-if="currentDoc" label="关联追溯" name="trace">
          <DocTraceGraph v-if="activeTab === 'trace'" bill-type="mfg_receipt" :bill-id="currentDoc.id" embedded />
        </el-tab-pane>

        <el-tab-pane v-if="currentDoc" label="操作日志" name="logs">
          <DocLogsPanel v-if="activeTab === 'logs'" bill-type="mfg_receipt" :bill-id="currentDoc.id" />
          <DocAuditInfo :doc="currentDoc" />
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
