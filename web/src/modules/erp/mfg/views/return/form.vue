<script setup lang="ts">
/**
 * 生产退料单表单主体（新建 / 编辑 / 查看共用，专属页面 edit/index.vue 使用）。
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
  createMfgReturn,
  formatDate,
  formatMoney,
  formatPrice,
  formatQty,
  getMfgOrder,
  getMfgReturn,
  listMfgOrderOptions,
  listMfgOrgOptions,
  toSerialList,
  todayStr,
  updateMfgReturn,
  type MfgLocationOption,
  type MfgOrderView,
  type MfgReturnView,
  type MfgWarehouseOption,
} from '@/modules/erp/mfg/api'

const props = withDefaults(
  defineProps<{
    docId?: string
    readonly?: boolean
  }>(),
  { docId: '', readonly: false },
)

const emit = defineEmits<{
  (e: 'saved', doc: MfgReturnView | null): void
  (e: 'loaded', doc: MfgReturnView | null): void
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
  'mfg_return_lines',
  [
    { key: 'item', get label() { return t('mfg.common.fields.childItem') }, get group() { return t('mfg.common.columnGroups.core') }, locked: true },
    { key: 'qty', get label() { return t('mfg.return.columns.qty') }, get group() { return t('mfg.common.columnGroups.core') }, locked: true },
    { key: 'issuedQty', get label() { return t('mfg.return.columns.issuedQty') }, get group() { return t('mfg.common.columnGroups.demandExec') }, defaultVisible: true },
    { key: 'warehouse', get label() { return t('mfg.return.columns.returnWh') }, get group() { return t('mfg.common.columnGroups.warehouseTrace') }, defaultVisible: true },
    { key: 'batchNo', get label() { return t('mfg.common.fields.batchNo') }, get group() { return t('mfg.common.columnGroups.warehouseTrace') }, defaultVisible: true },
    { key: 'serialNos', get label() { return t('mfg.common.fields.serialNos') }, get group() { return t('mfg.common.columnGroups.warehouseTrace') }, defaultVisible: true },
    { key: 'costUnitPrice', get label() { return t('mfg.common.fields.costUnitPrice') }, get group() { return t('mfg.common.columnGroups.costing') }, defaultVisible: true },
    { key: 'costAmount', get label() { return t('mfg.common.fields.costAmount') }, get group() { return t('mfg.common.columnGroups.costing') }, defaultVisible: true },
    { key: 'remark', get label() { return t('mfg.common.fields.lineRemark') }, get group() { return t('mfg.common.columnGroups.other') }, defaultVisible: false },
  ],
  [
    { key: 'all', get label() { return t('mfg.common.presets.all') }, keys: '*' },
    { key: 'compact', get label() { return t('mfg.common.presets.compact') }, keys: ['item', 'qty', 'warehouse', 'batchNo', 'serialNos'] },
    { key: 'cost', get label() { return t('mfg.common.presets.cost') }, keys: ['item', 'qty', 'costUnitPrice', 'costAmount'] },
  ],
)

// ==================== 表单状态 ====================

interface ReturnFormLine {
  orderBomId?: string
  itemId: string
  itemCode: string
  itemName: string
  unitId: string
  trackMode: string
  issuedQty?: string | number
  qty: string
  warehouseId: string
  warehouseName?: string
  locationId?: string
  locationName?: string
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
const currentDoc = ref<MfgReturnView | null>(null)

const form = reactive({
  billDate: todayStr(),
  orderId: '',
  returnType: 'surplus',
  returnReason: '',
  remark: '',
  items: [] as ReturnFormLine[],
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
  isCreate.value ? orders.value.filter((o) => !o.closed) : orders.value,
)

function handleRowWhChange(row: ReturnFormLine) {
  const validIds = new Set(getWarehouseLocations(row.warehouseId).map((l) => l.id))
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
    returnType: 'surplus',
    returnReason: '',
    remark: '',
    items: [],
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
    const detail = await getMfgReturn(id)
    currentDoc.value = detail
    Object.assign(form, {
      billDate: formatDate(detail.billDate),
      orderId: detail.orderId,
      returnType: detail.returnType || 'surplus',
      returnReason: detail.returnReason || '',
      remark: detail.remark || '',
      items: (detail.items || []).map((it) => ({
        orderBomId: it.orderBomId,
        itemId: it.itemId,
        itemCode: it.itemCode || '',
        itemName: it.itemName || '',
        unitId: it.unitId || '',
        trackMode: it.trackMode || '',
        qty: String(it.qty ?? '0'),
        warehouseId: it.warehouseId || detail.warehouseId || '',
        warehouseName: it.warehouseName || '',
        locationId: normalizeLocationId(it.locationId),
        locationName: it.locationName || '',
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
    initialSnapshot = snapshot()
    emit('dirtyChange', false)
    emit('loaded', detail)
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

async function loadOrderBoms() {
  if (!form.orderId || !isCreate.value) return
  const detail = await getMfgOrder(form.orderId)
  const defWh = warehouses.value[0]?.id || ''
  form.items = (detail.boms || [])
    .filter((b) => Number(b.issuedQty) > 0)
    .map((b) => ({
      orderBomId: b.id,
      itemId: b.childItemId,
      itemCode: b.itemCode || '',
      itemName: b.itemName || '',
      unitId: b.unitId || '',
      trackMode: b.trackMode || '',
      issuedQty: b.issuedQty,
      qty: '0',
      warehouseId: defWh,
      batchNo: '',
      serialNos: [],
      serialPoolId: null,
      serialCount: 0,
      serialPreview: [],
      remark: '',
    }))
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
    { label: t('mfg.common.fields.lineCount'), value: form.items.length },
    { label: t('mfg.return.columns.totalQty'), value: formatQty(totalQty.value) },
  ]
  if (canViewInvCost.value && currentDoc.value?.totalCostAmount != null) {
    arr.push({
      label: t('mfg.return.columns.totalCostAmount'),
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
  const validLines = form.items.filter((l) => l.itemId && Number(l.qty) > 0)
  if (!validLines.length) {
    ElMessage.warning(t('mfg.return.messages.fillQty'))
    return false
  }
  if (validLines.some((l) => !l.warehouseId)) {
    ElMessage.warning(t('mfg.return.messages.selectReturnWh'))
    return false
  }
  for (let i = 0; i < validLines.length; i += 1) {
    const line = validLines[i]
    if (isLocationEnabled(line.warehouseId) && !normalizeLocationId(line.locationId)) {
      ElMessage.warning(t('mfg.return.messages.locationRequired', { line: i + 1 }))
      return false
    }
    const qty = Number(line.qty)
    const serialCnt = line.serialPoolId ? Number(line.serialCount || 0) : (line.serialNos || []).length
    if (line.trackMode === 'batch' && !String(line.batchNo || '').trim()) {
      ElMessage.warning(t('mfg.common.messages.batchRequired', { line: i + 1 }))
      return false
    }
    if (line.trackMode === 'serial') {
      if (!serialCnt) {
        ElMessage.warning(t('mfg.common.messages.serialRequired', { line: i + 1 }))
        return false
      }
      if (serialCnt !== qty) {
        ElMessage.warning(t('mfg.return.messages.serialQtyMismatch', { line: i + 1, serialCount: serialCnt, qty }))
        return false
      }
    } else if (serialCnt && serialCnt !== qty) {
      ElMessage.warning(t('mfg.return.messages.serialQtyMismatch', { line: i + 1, serialCount: serialCnt, qty }))
      return false
    }
  }
  saving.value = true
  try {
    const payload = {
      billDate: `${form.billDate}T00:00:00Z`,
      orderId: form.orderId,
      returnType: form.returnType,
      returnReason: form.returnReason,
      remark: form.remark,
      items: validLines.map((i) => ({
        orderBomId: i.orderBomId || undefined,
        itemId: i.itemId,
        unitId: i.unitId || undefined,
        qty: i.qty,
        warehouseId: i.warehouseId,
        locationId: toPayloadLocationId(i.locationId),
        batchNo: (i.batchNo || '').trim(),
        serialPoolId: i.serialPoolId || null,
        serialNos: !i.serialPoolId ? i.serialNos || [] : undefined,
        remark: i.remark || '',
      })),
    }
    if (isCreate.value) {
      await createMfgReturn(payload)
      ElMessage.success(t('mfg.return.messages.created'))
    } else {
      await updateMfgReturn(props.docId, payload)
      ElMessage.success(t('mfg.return.messages.updated'))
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
  const o = orderOptions.value.find((x) => x.id === form.orderId)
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
      <DocKvField :label="t('mfg.common.fields.order')" required :readonly="readonly" :locked="!readonly && !isCreate" :value="orderViewLabel">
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
          :placeholder="t('mfg.common.placeholders.selectOrder')"
          style="width: 100%"
          :disabled="!isCreate"
          @change="loadOrderBoms"
        >
          <el-option
            v-for="o in orderOptions"
            :key="o.id"
            :label="`${o.billNo} - ${o.itemName || ''}`"
            :value="o.id"
          />
        </el-select>
      </DocKvField>
      <DocKvField
        :label="t('mfg.return.columns.returnType')"
        :readonly="readonly"
        :value="form.returnType === 'surplus' ? t('mfg.common.returnType.surplus') : t('mfg.common.returnType.defect')"
      >
        <el-radio-group v-model="form.returnType">
          <el-radio value="surplus">{{ t('mfg.common.returnType.surplus') }}</el-radio>
          <el-radio value="defect">{{ t('mfg.common.returnType.defect') }}</el-radio>
        </el-radio-group>
      </DocKvField>
      <DocKvField :label="t('mfg.return.columns.billDate')" :readonly="readonly" mono :value="form.billDate">
        <el-date-picker v-model="form.billDate" type="date" value-format="YYYY-MM-DD" style="width: 100%" />
      </DocKvField>
      <DocKvField :label="t('mfg.return.columns.returnReason')" :readonly="readonly" :value="form.returnReason">
        <el-input v-model="form.returnReason" :placeholder="t('mfg.return.header.returnReasonPlaceholder')" />
      </DocKvField>
      <DocKvField :label="t('mfg.common.fields.headerRemark')" :span="4" :readonly="readonly" :value="form.remark">
        <el-input v-model="form.remark" :placeholder="t('mfg.common.placeholders.remark')" />
      </DocKvField>
    </DocHeaderCard>

    <DocBodyCard
      v-model="activeTab"
      bill-type="mfg_return"
      :bill-id="currentDoc?.id"
      :bill-no="currentDoc?.billNo"
      :readonly="readonly"
      :items-label="t('mfg.return.body.itemsTab')"
      :items-count="form.items.length"
    >
      <template #toolbar>
        <span class="text-xs text-gray-500">{{ t('mfg.return.body.toolbarHint') }}</span>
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

      <el-table :data="form.items" class="erp-bill-table" :max-height="520" size="small" style="width: 100%" :empty-text="t('mfg.return.body.emptyText')">
        <el-table-column type="index" label="#" width="46" fixed="left" align="center" />
        <el-table-column :label="t('mfg.common.fields.childItem')" min-width="210" fixed="left">
          <template #default="{ row }">
            <div class="font-medium text-gray-900">{{ row.itemCode }} {{ row.itemName }}</div>
            <div v-if="row.trackMode === 'batch'" class="text-xs text-orange-600">{{ t('mfg.common.trackMode.batch') }}</div>
            <div v-else-if="row.trackMode === 'serial'" class="text-xs text-blue-600">{{ t('mfg.common.trackMode.serial') }}</div>
          </template>
        </el-table-column>
        <el-table-column v-if="isCreate && isColVisible('issuedQty')" prop="issuedQty" :label="t('mfg.return.columns.issuedQty')" width="85" align="right" />
        <el-table-column :label="t('mfg.return.columns.qty')" width="115" align="right">
          <template #default="{ row }">
            <el-input v-if="!readonly" v-model="row.qty" size="small" />
            <span v-else class="tabular-nums font-semibold">{{ formatQty(row.qty) }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="isColVisible('warehouse')" :label="t('mfg.return.columns.returnWh')" width="150">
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
        <el-table-column v-if="isColVisible('batchNo')" :label="t('mfg.common.fields.batchNo')" width="190">
          <template #default="{ row }">
            <BatchSerialInput
              field="batch"
              v-model="row.batchNo"
              :item-id="row.itemId"
              :warehouse-id="row.warehouseId"
              :track-mode="row.trackMode"
              :qty="row.qty"
              direction="in"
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
              :track-mode="row.trackMode"
              :qty="row.qty"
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

      <template #footer-left>
        <span>
          {{ t('mfg.common.footer.totalLinesPrefix') }}<strong class="font-semibold text-slate-900">{{ form.items.length }}</strong>{{ t('mfg.common.footer.totalLinesSuffix') }} · {{ t('mfg.return.body.footerTotalQty') }} <strong class="erp-num font-semibold text-slate-900">{{ formatQty(totalQty) }}</strong>
        </span>
      </template>

      <template #footer-right>
        <span
          v-for="(item, idx) in totalBarItems.filter((x) => x.label !== t('mfg.common.fields.lineCount') && x.label !== t('mfg.return.columns.totalQty'))"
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
