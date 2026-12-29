<script setup lang="ts">
/**
 * 生产领料单表单主体（新建 / 编辑 / 查看共用，专属页面 edit/index.vue 使用）。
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
} from '@/modules/erp/mfg/api'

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
  'mfg_pick_lines',
  [
    { key: 'item', get label() { return t('mfg.common.fields.childItem') }, get group() { return t('mfg.common.columnGroups.core') }, locked: true },
    { key: 'qty', get label() { return t('mfg.pick.columns.qty') }, get group() { return t('mfg.common.columnGroups.core') }, locked: true },
    { key: 'requiredQty', get label() { return t('mfg.pick.columns.requiredIssued') }, get group() { return t('mfg.common.columnGroups.demandExec') }, defaultVisible: true },
    { key: 'warehouse', get label() { return t('mfg.pick.columns.issueWh') }, get group() { return t('mfg.common.columnGroups.warehouseTrace') }, defaultVisible: true },
    { key: 'batchNo', get label() { return t('mfg.common.fields.batchNo') }, get group() { return t('mfg.common.columnGroups.warehouseTrace') }, defaultVisible: true },
    { key: 'serialNos', get label() { return t('mfg.common.fields.serialNos') }, get group() { return t('mfg.common.columnGroups.warehouseTrace') }, defaultVisible: true },
    { key: 'overQty', get label() { return t('mfg.pick.columns.overQty') }, get group() { return t('mfg.common.columnGroups.demandExec') }, defaultVisible: false },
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
  warehouseName?: string
  locationId?: string
  locationName?: string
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
        warehouseName: it.warehouseName || '',
        locationId: normalizeLocationId(it.locationId),
        locationName: it.locationName || '',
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
    { label: t('mfg.common.fields.lineCount'), value: form.items.length },
    { label: t('mfg.pick.columns.totalQty'), value: formatQty(totalQty.value) },
  ]
  if (canViewInvCost.value && currentDoc.value?.totalCostAmount != null) {
    arr.push({
      label: t('mfg.pick.columns.totalCostAmount'),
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
    ElMessage.warning(t('mfg.pick.messages.calcAndFillQty'))
    return false
  }
  if (validLines.some((l) => !l.warehouseId)) {
    ElMessage.warning(t('mfg.pick.messages.selectIssueWh'))
    return false
  }
  for (let i = 0; i < validLines.length; i += 1) {
    const line = validLines[i]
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
        ElMessage.warning(t('mfg.pick.messages.serialQtyMismatch', { line: i + 1, serialCount: serialCnt, qty }))
        return false
      }
    } else if (serialCnt && serialCnt !== qty) {
      ElMessage.warning(t('mfg.pick.messages.serialQtyMismatch', { line: i + 1, serialCount: serialCnt, qty }))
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
      ElMessage.success(t('mfg.pick.messages.created'))
    } else {
      await updateMfgPick(props.docId, payload)
      ElMessage.success(t('mfg.pick.messages.updated'))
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
          :placeholder="t('mfg.pick.header.selectOrderPlaceholder')"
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
      </DocKvField>
      <DocKvField :label="t('mfg.pick.header.defaultIssueWh')" :readonly="readonly" :value="currentDoc?.warehouseName || warehouseNameOf(form.warehouseId)">
        <el-select v-model="form.warehouseId" :placeholder="t('mfg.pick.header.selectIssueWhPlaceholder')" style="width: 100%" @change="applyDefaultWh">
          <el-option v-for="w in warehouses" :key="w.id" :label="`${w.whCode} ${w.whName}`" :value="w.id" />
        </el-select>
      </DocKvField>
      <DocKvField :label="t('mfg.pick.header.kitQty')" :readonly="readonly" num :value="form.kitQty">
        <div class="flex w-full items-center gap-1.5">
          <el-input-number v-model="form.kitQty" :min="1" :disabled="readonly" style="flex: 1" />
          <el-button
            v-if="isCreate && !readonly"
            size="small"
            type="primary"
            plain
            :disabled="!form.orderId"
            @click="loadKitSuggest"
          >
            {{ t('mfg.pick.actions.calcKit') }}
          </el-button>
        </div>
      </DocKvField>
      <DocKvField :label="t('mfg.pick.header.billDate')" :readonly="readonly" mono :value="form.billDate">
        <el-date-picker v-model="form.billDate" type="date" value-format="YYYY-MM-DD" style="width: 100%" />
      </DocKvField>

      <DocKvField :label="t('mfg.pick.header.overReason')" :span="2" :readonly="readonly" :value="form.overReason">
        <el-input v-model="form.overReason" :placeholder="t('mfg.pick.header.overReasonPlaceholder')" />
      </DocKvField>
      <DocKvField :label="t('mfg.common.fields.headerRemark')" :span="2" :readonly="readonly" :value="form.remark">
        <el-input v-model="form.remark" :placeholder="t('mfg.common.placeholders.remark')" />
      </DocKvField>
    </DocHeaderCard>

    <DocBodyCard
      v-model="activeTab"
      bill-type="mfg_pick"
      :bill-id="currentDoc?.id"
      :bill-no="currentDoc?.billNo"
      :readonly="readonly"
      :items-label="t('mfg.pick.body.itemsTab')"
      :items-count="form.items.length"
    >
      <template #toolbar>
        <span class="text-xs text-gray-500">
          {{ t('mfg.pick.body.toolbarHint') }}
        </span>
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

      <el-table :data="form.items" class="erp-bill-table" :max-height="520" size="small" style="width: 100%" :empty-text="t('mfg.pick.body.emptyText')">
        <el-table-column type="index" label="#" width="46" fixed="left" align="center" />
        <el-table-column :label="t('mfg.common.fields.childItem')" min-width="210" fixed="left">
          <template #default="{ row }">
            <div class="font-medium text-gray-900">{{ row.itemCode }} {{ row.itemName }}</div>
            <div v-if="row.trackMode === 'batch'" class="text-xs text-orange-600">{{ t('mfg.common.trackMode.batchSplitHint') }}</div>
            <div v-else-if="row.trackMode === 'serial'" class="text-xs text-blue-600">{{ t('mfg.common.trackMode.serial') }}</div>
          </template>
        </el-table-column>
        <el-table-column v-if="isCreate && isColVisible('requiredQty')" :label="t('mfg.pick.columns.requiredIssued')" width="120" align="right">
          <template #default="{ row }">
            <span class="tabular-nums">{{ formatQty(row.requiredQty) }} / {{ formatQty(row.issuedQty) }}</span>
          </template>
        </el-table-column>
        <el-table-column :label="t('mfg.pick.columns.qty')" width="110" align="right">
          <template #default="{ row }">
            <el-input v-if="!readonly" v-model="row.qty" size="small" />
            <span v-else class="tabular-nums font-semibold">{{ formatQty(row.qty) }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="isColVisible('warehouse')" :label="t('mfg.pick.columns.issueWh')" width="150">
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
              :placeholder="t('mfg.pick.body.locationPlaceholder')"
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
        <el-table-column v-if="isColVisible('batchNo')" :label="t('mfg.common.fields.batchNo')" width="200">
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
              direction="out"
              :exclude-pool-ids="form.items.filter((_, i) => i !== $index).map((l) => l.serialPoolId)"
              :exclude-serial-nos="form.items.filter((_, i) => i !== $index).flatMap((l) => l.serialNos || [])"
              :disabled="readonly"
            />
          </template>
        </el-table-column>
        <el-table-column v-if="readonly && isColVisible('overQty')" :label="t('mfg.pick.columns.overQty')" width="95" align="right">
          <template #default="{ row }">
            <span class="tabular-nums" :class="Number(row.overQty || 0) > 0 ? 'text-red-600' : ''">
              {{ formatQty(row.overQty) }}
            </span>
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
          {{ t('mfg.common.footer.totalLinesPrefix') }}<strong class="font-semibold text-slate-900">{{ form.items.length }}</strong>{{ t('mfg.common.footer.totalLinesSuffix') }} · {{ t('mfg.pick.body.footerTotalQty') }} <strong class="erp-num font-semibold text-slate-900">{{ formatQty(totalQty) }}</strong>
        </span>
      </template>

      <template #footer-right>
        <span
          v-for="(item, idx) in totalBarItems.filter((x) => x.label !== t('mfg.common.fields.lineCount') && x.label !== t('mfg.pick.columns.totalQty'))"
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
