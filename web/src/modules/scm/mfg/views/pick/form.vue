<script setup lang="ts">
/**
 * 生产领料单表单主体（新建 / 编辑 / 查看共用，专属页面 edit/index.vue 使用）。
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
  createMfgPick,
  formatDate,
  formatMoney,
  formatPrice,
  formatQty,
  getMfgPick,
  listMfgOrderOptions,
  listMfgOrgOptions,
  suggestKitPick,
  toSerialList,
  todayStr,
  updateMfgPick,
  type MfgLocationOption,
  type MfgOrderView,
  type MfgPickView,
  type MfgWarehouseOption,
} from '../../api'

const props = withDefaults(
  defineProps<{
    docId?: string
    readonly?: boolean
  }>(),
  { docId: '', readonly: false },
)

const emit = defineEmits<{
  (e: 'saved', doc: MfgPickView | null): void
  (e: 'loaded', doc: MfgPickView | null): void
  (e: 'loading', v: boolean): void
}>()

const router = useRouter()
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
function getWarehouseLocations(warehouseId?: string | null, _activeOnly = true): MfgLocationOption[] {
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
  'mfg_pick_lines',
  [
    { key: 'item', label: '子件物料', group: '核心字段', locked: true },
    { key: 'qty', label: '本次领料量', group: '核心字段', locked: true },
    { key: 'requiredQty', label: '应领 / 已领', group: '需求与执行', defaultVisible: true },
    { key: 'warehouse', label: '发料仓库', group: '仓储与追溯', defaultVisible: true },
    { key: 'batchNo', label: '批次号', group: '仓储与追溯', defaultVisible: true },
    { key: 'serialNos', label: '序列号', group: '仓储与追溯', defaultVisible: true },
    { key: 'overQty', label: '超领量', group: '需求与执行', defaultVisible: false },
    { key: 'costUnitPrice', label: '成本单价', group: '成本核算', defaultVisible: true },
    { key: 'costAmount', label: '成本金额', group: '成本核算', defaultVisible: true },
    { key: 'remark', label: '行备注', group: '其他信息', defaultVisible: false },
  ],
  [
    { key: 'all', label: '全部', keys: '*' },
    { key: 'compact', label: '精简', keys: ['item', 'qty', 'warehouse', 'batchNo', 'serialNos'] },
    { key: 'cost', label: '成本核算', keys: ['item', 'qty', 'costUnitPrice', 'costAmount'] },
  ],
)

// ==================== 表单状态 ====================

interface PickFormLine {
  orderBomId?: string
  itemId: string
  itemCode: string
  itemName: string
  spec?: string
  trackMode: string
  unitId: string
  requiredQty?: string | number
  issuedQty?: string | number
  qty: string
  warehouseId: string
  locationId?: string
  batchNo: string
  serialNos: string[]
  serialPoolId: string | null
  serialCount: number
  serialPreview: string[]
  overQty?: string | number
  costUnitPrice?: string
  costAmount?: string
  remark: string
}

const loading = ref(false)
const saving = ref(false)
const activeTab = ref('items')
const currentDoc = ref<MfgPickView | null>(null)

const form = reactive({
  billDate: todayStr(),
  orderId: '',
  warehouseId: '',
  kitQty: 1,
  overReason: '',
  remark: '',
  items: [] as PickFormLine[],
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
  isCreate.value
    ? orders.value.filter((o) => o.docStatus === 'approved' && !o.closed && o.mfgStatus !== 'planned')
    : orders.value,
)

function handleRowWhChange(row: PickFormLine) {
  const validIds = new Set(getWarehouseLocations(row.warehouseId, false).map((l) => l.id))
  if (row.locationId && !validIds.has(row.locationId)) {
    row.locationId = ''
  }
}

function resetForCreate() {
  currentDoc.value = null
  activeTab.value = 'items'
  Object.assign(form, {
    billDate: todayStr(),
    orderId: '',
    warehouseId: warehouses.value[0]?.id || '',
    kitQty: 1,
    overReason: '',
    remark: '',
    items: [],
  })
  initialSnapshot = snapshot()
  emit('loaded', null)
}

async function loadDoc(id: string) {
  loading.value = true
  emit('loading', true)
  try {
    await ensureRefs()
    const detail = await getMfgPick(id)
    currentDoc.value = detail
    Object.assign(form, {
      billDate: formatDate(detail.billDate),
      orderId: detail.orderId,
      warehouseId: detail.warehouseId || '',
      kitQty: Number(detail.kitQty || 1),
      overReason: detail.overReason || '',
      remark: detail.remark || '',
      items: (detail.items || []).map((it) => ({
        orderBomId: it.orderBomId,
        itemId: it.itemId,
        itemCode: it.itemCode || '',
        itemName: it.itemName || '',
        spec: it.spec || '',
        trackMode: it.trackMode || '',
        unitId: it.unitId || '',
        qty: String(it.qty ?? '0'),
        warehouseId: it.warehouseId || detail.warehouseId || '',
        locationId: normalizeLocationId(it.locationId),
        batchNo: it.batchNo || '',
        serialNos: toSerialList(it.serialNos),
        serialPoolId: it.serialPoolId || null,
        serialCount: Number(it.serialCount ?? toSerialList(it.serialNos).length),
        serialPreview: it.serialPreview || toSerialList(it.serialNos).slice(0, 3),
        overQty: it.overQty,
        costUnitPrice: it.costUnitPrice,
        costAmount: it.costAmount,
        remark: it.remark || '',
      })),
    })
    initialSnapshot = snapshot()
    emit('loaded', detail)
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

async function loadKitSuggest() {
  if (!form.orderId || !isCreate.value) return
  const rows = await suggestKitPick(form.orderId, String(form.kitQty || 1))
  const defaultWh = form.warehouseId || warehouses.value[0]?.id || ''
  form.items = (rows || []).map((r) => ({
    orderBomId: r.orderBomId,
    itemId: r.itemId,
    itemCode: r.itemCode,
    itemName: r.itemName,
    spec: r.spec || '',
    trackMode: r.trackMode || '',
    unitId: r.unitId,
    requiredQty: r.requiredQty,
    issuedQty: r.issuedQty,
    qty: String(r.suggestQty ?? '0'),
    warehouseId: r.warehouseId || defaultWh,
    batchNo: '',
    serialNos: [],
    serialPoolId: null,
    serialCount: 0,
    serialPreview: [],
    remark: '',
  }))
}

function applyDefaultWh() {
  if (!form.warehouseId) return
  for (const it of form.items) {
    if (!it.warehouseId) it.warehouseId = form.warehouseId
  }
}

function splitRow(index: number) {
  const src = form.items[index]
  if (!src) return
  form.items.splice(index + 1, 0, {
    ...src,
    qty: '0',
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

const totalQty = computed(() => form.items.reduce((acc, l) => acc + (Number(l.qty) || 0), 0))

const totalBarItems = computed<DocTotalItem[]>(() => {
  const arr: DocTotalItem[] = [
    { label: '明细行数', value: form.items.length },
    { label: '领料总量', value: formatQty(totalQty.value) },
  ]
  if (canViewInvCost.value && currentDoc.value?.totalCostAmount != null) {
    arr.push({
      label: '材料成本金额(未税)',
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
  const validLines = form.items.filter((l) => l.itemId && Number(l.qty) > 0)
  if (!validLines.length) {
    ElMessage.warning('请先按套数算料并填写领料数量')
    return false
  }
  if (validLines.some((l) => !l.warehouseId)) {
    ElMessage.warning('请为每条明细选择发料仓库')
    return false
  }
  for (let i = 0; i < validLines.length; i += 1) {
    const line = validLines[i]
    const qty = Number(line.qty)
    const serialCnt = line.serialPoolId ? Number(line.serialCount || 0) : (line.serialNos || []).length
    if (line.trackMode === 'batch' && !String(line.batchNo || '').trim()) {
      ElMessage.warning(`第 ${i + 1} 行物料为批次管理，请填写批次号`)
      return false
    }
    if (line.trackMode === 'serial') {
      if (!serialCnt) {
        ElMessage.warning(`第 ${i + 1} 行物料为序列号管理，请录入序列号`)
        return false
      }
      if (serialCnt !== qty) {
        ElMessage.warning(`第 ${i + 1} 行序列号数量（${serialCnt}）与领料量（${qty}）不一致`)
        return false
      }
    } else if (serialCnt && serialCnt !== qty) {
      ElMessage.warning(`第 ${i + 1} 行序列号数量（${serialCnt}）与领料量（${qty}）不一致`)
      return false
    }
  }
  saving.value = true
  try {
    const payload = {
      billDate: `${form.billDate}T00:00:00Z`,
      orderId: form.orderId,
      warehouseId: form.warehouseId || undefined,
      pickType: 'kit',
      kitQty: String(form.kitQty || 1),
      overReason: form.overReason,
      remark: form.remark,
      items: validLines.map((l) => ({
        orderBomId: l.orderBomId || undefined,
        itemId: l.itemId,
        unitId: l.unitId || undefined,
        qty: l.qty,
        warehouseId: l.warehouseId,
        locationId: toPayloadLocationId(l.locationId),
        batchNo: (l.batchNo || '').trim(),
        serialPoolId: l.serialPoolId || null,
        serialNos: !l.serialPoolId ? (l.serialNos || []).join(',') : '',
        remark: l.remark || '',
      })),
    }
    if (isCreate.value) {
      await createMfgPick(payload)
      ElMessage.success('生产领料单创建成功')
    } else {
      await updateMfgPick(props.docId, payload)
      ElMessage.success('生产领料单已更新')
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
          <el-form-item label="生产订单" required>
            <el-select
              v-model="form.orderId"
              filterable
              placeholder="选择已下达生产订单"
              style="width: 100%"
              :disabled="!isCreate"
              @change="loadKitSuggest"
            >
              <el-option
                v-for="o in orderOptions"
                :key="o.id"
                :label="`${o.billNo} - ${o.itemName || ''} (${o.planQty})`"
                :value="o.id"
              />
            </el-select>
          </el-form-item>
          <el-form-item label="默认发料仓">
            <el-select v-model="form.warehouseId" placeholder="选择发料仓库" style="width: 100%" @change="applyDefaultWh">
              <el-option v-for="w in warehouses" :key="w.id" :label="`${w.whCode} ${w.whName}`" :value="w.id" />
            </el-select>
          </el-form-item>
          <el-form-item label="配套套数">
            <div class="flex w-full items-center gap-2">
              <el-input-number v-model="form.kitQty" :min="1" :disabled="readonly" style="flex: 1" />
              <el-button
                v-if="isCreate && !readonly"
                size="small"
                type="primary"
                plain
                :disabled="!form.orderId"
                @click="loadKitSuggest"
              >
                按套数算料
              </el-button>
            </div>
          </el-form-item>
          <el-form-item label="业务日期">
            <el-date-picker v-model="form.billDate" type="date" value-format="YYYY-MM-DD" style="width: 100%" />
          </el-form-item>
          <el-form-item label="超领原因" class="md:col-span-2">
            <el-input v-model="form.overReason" placeholder="存在超领明细时必填" />
          </el-form-item>
          <el-form-item label="整单备注" class="md:col-span-2">
            <el-input v-model="form.remark" placeholder="备注说明" />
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
        <el-tab-pane label="领料明细" name="items">
          <div class="mb-2 flex flex-wrap items-center justify-between gap-2">
            <span class="text-xs text-gray-500">
              选择工单后自动按配套套数算料；单一批次库存不足可点行内「拆行」分别选择批次与数量
            </span>
            <DocColumnSelector
              v-model="lineVisibleKeys"
              :columns="lineColumns"
              :presets="linePresets"
              :active-preset="lineActivePreset"
              @apply-preset="applyLinePreset"
              @reset="resetLineColumns"
            />
          </div>

          <el-table :data="form.items" border stripe size="small" empty-text="请先选择生产订单并按套数算料">
            <el-table-column type="index" label="#" width="45" align="center" />
            <el-table-column label="子件物料" min-width="200">
              <template #default="{ row }">
                <div>{{ row.itemCode }} {{ row.itemName }}</div>
                <div v-if="row.trackMode === 'batch'" class="text-xs text-orange-600">批次管理（可拆行多批）</div>
                <div v-else-if="row.trackMode === 'serial'" class="text-xs text-blue-600">序列号管理</div>
              </template>
            </el-table-column>
            <el-table-column v-if="isCreate && isColVisible('requiredQty')" label="应领 / 已领" width="120" align="right">
              <template #default="{ row }">
                <span class="tabular-nums">{{ formatQty(row.requiredQty) }} / {{ formatQty(row.issuedQty) }}</span>
              </template>
            </el-table-column>
            <el-table-column label="本次领料量" width="110" align="right">
              <template #default="{ row }">
                <el-input v-if="!readonly" v-model="row.qty" size="small" />
                <span v-else class="tabular-nums font-medium">{{ formatQty(row.qty) }}</span>
              </template>
            </el-table-column>
            <el-table-column v-if="isColVisible('warehouse')" label="发料仓库" width="150">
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
                  placeholder="自动匹配或指定"
                  size="small"
                  style="width: 100%"
                >
                  <el-option
                    v-for="loc in getWarehouseLocations(row.warehouseId, false)"
                    :key="loc.id"
                    :label="formatLocationLabel(loc)"
                    :value="loc.id"
                  />
                </el-select>
              </template>
            </el-table-column>
            <el-table-column v-if="isColVisible('batchNo')" label="批次号" width="200">
              <template #default="{ row }">
                <BatchSerialInput
                  field="batch"
                  v-model="row.batchNo"
                  :item-id="row.itemId"
                  :warehouse-id="row.warehouseId"
                  :track-mode="row.trackMode"
                  :qty="row.qty"
                  direction="out"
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
                  :track-mode="row.trackMode"
                  :qty="row.qty"
                  direction="out"
                  :exclude-pool-ids="form.items.filter((_, i) => i !== $index).map((l) => l.serialPoolId)"
                  :exclude-serial-nos="form.items.filter((_, i) => i !== $index).flatMap((l) => l.serialNos || [])"
                  :disabled="readonly"
                />
              </template>
            </el-table-column>
            <el-table-column v-if="readonly && isColVisible('overQty')" label="超领量" width="95" align="right">
              <template #default="{ row }">
                <span class="tabular-nums" :class="Number(row.overQty || 0) > 0 ? 'text-red-600' : ''">
                  {{ formatQty(row.overQty) }}
                </span>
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
            <span class="text-xs text-gray-500">注：审核过账将按发料仓扣减库存并核销工单预扣、累加材料成本</span>
            <div class="flex flex-wrap items-center gap-6">
              <div
                v-for="(item, idx) in totalBarItems"
                :key="idx"
                :class="item.highlight ? 'text-base text-blue-700' : 'text-gray-700'"
              >
                <span>{{ item.label }}：</span>
                <span class="tabular-nums" :class="item.highlight ? 'font-bold' : 'font-semibold'">{{ item.value }}</span>
              </div>
            </div>
          </div>
        </el-tab-pane>

        <el-tab-pane v-if="currentDoc" label="凭证附件" name="attachments">
          <DocAttachmentsPanel
            v-if="activeTab === 'attachments'"
            bill-type="mfg_pick"
            :bill-id="currentDoc.id"
            :bill-no="currentDoc.billNo"
            :readonly="readonly"
          />
        </el-tab-pane>

        <el-tab-pane v-if="currentDoc" label="关联追溯" name="trace">
          <DocTraceGraph v-if="activeTab === 'trace'" bill-type="mfg_pick" :bill-id="currentDoc.id" embedded />
        </el-tab-pane>

        <el-tab-pane v-if="currentDoc" label="操作日志" name="logs">
          <DocLogsPanel v-if="activeTab === 'logs'" bill-type="mfg_pick" :bill-id="currentDoc.id" />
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
