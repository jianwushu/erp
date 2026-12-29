<script setup lang="ts">
/**
 * 库存调拨单表单主体（新建 / 编辑 / 查看共用，专属页面 edit/index.vue 使用）。
 */
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { ElMessage } from 'element-plus'
import {
  DocHeaderCard,
  DocKvField,
  DocBodyCard,
  toRfc3339Date,
} from '@/erp-kit'
import BatchSerialInput from '../../../components/BatchSerialInput.vue'
import {
  formatLocationLabel,
  normalizeLocationId,
  toPayloadLocationId,
} from '../../../composables/useWarehouseLocations'
import { useLineAvailableStock } from '../../../composables/useLineAvailableStock'
import LineStockCell from '../../../components/LineStockCell.vue'
import StockPickerDialog, {
  type StockPickLine,
  type StockPickQuery,
} from '../../../components/StockPickerDialog.vue'
import { Refresh } from '@element-plus/icons-vue'
import {
  createTransfer,
  formatDate,
  formatQty,
  getInvOptions,
  getTransfer,
  listInvStockPickOptions,
  toNumber,
  updateTransfer,
  type InvItemOption,
  type InvLocationOption,
  type InvTransferDoc,
  type InvTransferLine,
  type InvWarehouseOption,
} from '@/modules/erp/inv/api'

const props = withDefaults(
  defineProps<{
    /** 空表示新建，否则为编辑/查看的单据 ID */
    docId?: string
    /** 是否只读查看模式 */
    readonly?: boolean
  }>(),
  { docId: '', readonly: false },
)

const emit = defineEmits<{
  (e: 'saved', doc: InvTransferDoc): void
  (e: 'loaded', detail: InvTransferDoc | null): void
  (e: 'loading', v: boolean): void
  (e: 'dirtyChange', dirty: boolean): void
}>()

const { t } = useI18n()

const loading = ref(false)
const saving = ref(false)
const activeTab = ref('items')
const currentDetail = ref<InvTransferDoc | null>(null)

const warehouses = ref<InvWarehouseOption[]>([])
const items = ref<InvItemOption[]>([])
const locations = ref<InvLocationOption[]>([])
let optionsReady = false

const locationMap = computed(() => {
  const m = new Map<string, InvLocationOption>()
  for (const loc of locations.value) m.set(loc.id, loc)
  return m
})

const warehouseMap = computed(() => {
  const m = new Map<string, InvWarehouseOption>()
  for (const w of warehouses.value) m.set(w.id, w)
  return m
})

const itemMap = computed(() => {
  const m = new Map<string, InvItemOption>()
  for (const it of items.value) m.set(it.id, it)
  return m
})

function isLocationEnabled(warehouseId?: string | null): boolean {
  if (!warehouseId) return false
  return !!warehouseMap.value.get(warehouseId)?.enableLocation
}

function getWarehouseLocations(warehouseId?: string | null): InvLocationOption[] {
  if (!warehouseId) return []
  return locations.value.filter((l) => l.warehouseId === warehouseId)
}

function formatLocation(locationId?: string | null, locCode?: string, locName?: string): string {
  if (locCode && locName) return `${locCode} ${locName}`
  if (locCode || locName) return locCode || locName || '-'
  const id = normalizeLocationId(locationId)
  if (!id) return '-'
  const found = locationMap.value.get(id)
  if (found) return formatLocationLabel(found)
  return id.slice(0, 8)
}

function itemTrackMode(row: InvTransferLine): string {
  return itemMap.value.get(row.itemId)?.trackMode || ''
}

function toSerialList(raw: unknown): string[] {
  if (Array.isArray(raw)) return raw.map((x) => String(x).trim()).filter(Boolean)
  if (typeof raw === 'string') return raw.split(/[,，\n]/).map((s) => s.trim()).filter(Boolean)
  return []
}

function validateTracking(lines: InvTransferLine[]): string | null {
  for (let i = 0; i < lines.length; i += 1) {
    const line = lines[i]
    const mode = itemTrackMode(line)
    const qty = toNumber(line.qty)
    const serialCnt = line.serialPoolId ? Number(line.serialCount || 0) : toSerialList(line.serialNos).length
    if (mode === 'batch' && !String(line.batchNo || '').trim()) {
      return t('inv.common.errBatchRequired', { row: i + 1 })
    }
    if (mode === 'serial') {
      if (!serialCnt) return t('inv.common.errSerialRequired', { row: i + 1 })
      if (!Number.isInteger(qty) || serialCnt !== qty) {
        return t('inv.common.errSerialQtyMismatch', { row: i + 1, serialCnt, qty })
      }
    } else if (serialCnt && serialCnt !== qty) {
      return t('inv.common.errSerialQtyMismatch', { row: i + 1, serialCnt, qty })
    }
  }
  return null
}

const todayStr = () => new Date().toISOString().slice(0, 10)

const form = reactive({
  id: '',
  billNo: '',
  transferMode: 'one_step' as 'one_step' | 'two_step',
  fromWarehouseId: '',
  toWarehouseId: '',
  bizDate: todayStr(),
  remark: '',
  items: [] as InvTransferLine[],
})

const { detailOf, loading: stockLoading, error: stockError, refresh: refreshStock } = useLineAvailableStock({
  warehouseId: () => form.fromWarehouseId,
  itemIds: () => form.items.map((l) => l.itemId),
})

const stockPickerVisible = ref(false)
const stockPickerItemId = ref('')
const stockPickerItemLabel = ref('')

function fetchStockOptions(params: StockPickQuery) {
  return listInvStockPickOptions(params)
}

function openStockPicker(line?: InvTransferLine) {
  stockPickerItemId.value = line?.itemId || ''
  const info = line?.itemId ? items.value.find((it) => it.id === line.itemId) : undefined
  stockPickerItemLabel.value = line?.itemId
    ? `${line.itemCode || info?.itemCode || ''} ${line.itemName || info?.itemName || ''}`.trim()
    : ''
  stockPickerVisible.value = true
}

function handleStockPickConfirm(picked: StockPickLine[]) {
  if (!picked.length || props.readonly) return
  if (!form.fromWarehouseId && picked[0]?.warehouseId) {
    form.fromWarehouseId = picked[0].warehouseId
  }
  if (form.items.length === 1 && !form.items[0].itemId) {
    form.items.splice(0, 1)
  }
  for (const p of picked) {
    const existing = form.items.find((l) => l.itemId === p.itemId)
    if (existing) {
      existing.qty = String(toNumber(existing.qty) + toNumber(p.qty))
    } else {
      const line = emptyLine()
      line.itemId = p.itemId
      line.qty = String(p.qty)
      form.items.push(line)
    }
  }
}

const fromLocEnabled = computed(() => isLocationEnabled(form.fromWarehouseId))
const toLocEnabled = computed(() => isLocationEnabled(form.toWarehouseId))
const fromLocations = computed(() => getWarehouseLocations(form.fromWarehouseId))
const toLocations = computed(() => getWarehouseLocations(form.toWarehouseId))

function handleFromWhChange() {
  const validIds = new Set(getWarehouseLocations(form.fromWarehouseId).map((l) => l.id))
  for (const row of form.items) {
    if (row.fromLocationId && !validIds.has(row.fromLocationId)) {
      row.fromLocationId = ''
    }
  }
}

function handleToWhChange() {
  const validIds = new Set(getWarehouseLocations(form.toWarehouseId).map((l) => l.id))
  for (const row of form.items) {
    if (row.toLocationId && !validIds.has(row.toLocationId)) {
      row.toLocationId = ''
    }
  }
}

function emptyLine(): InvTransferLine {
  return {
    itemId: '',
    fromLocationId: '',
    toLocationId: '',
    batchNo: '',
    serialNos: [],
    serialPoolId: null,
    serialCount: 0,
    serialPreview: [],
    qty: '1',
    remark: '',
  }
}

function snapshot(): string {
  return JSON.stringify({
    transferMode: form.transferMode,
    fromWarehouseId: form.fromWarehouseId,
    toWarehouseId: form.toWarehouseId,
    bizDate: form.bizDate,
    remark: form.remark,
    items: form.items.map((l) => ({
      itemId: l.itemId,
      fromLocationId: l.fromLocationId || '',
      toLocationId: l.toLocationId || '',
      batchNo: l.batchNo || '',
      serialPoolId: l.serialPoolId || null,
      serialNos: toSerialList(l.serialNos),
      qty: String(l.qty ?? ''),
      remark: l.remark || '',
    })),
  })
}

let initialSnapshot = ''

function resetForCreate() {
  currentDetail.value = null
  activeTab.value = 'items'
  Object.assign(form, {
    id: '',
    billNo: '',
    transferMode: 'one_step',
    fromWarehouseId: (warehouses.value.find((w) => w.whType !== 'defect') || warehouses.value[0])?.id || '',
    toWarehouseId: warehouses.value[1]?.id || '',
    bizDate: todayStr(),
    remark: '',
    items: [emptyLine()],
  })
  initialSnapshot = snapshot()
  emit('dirtyChange', false)
  emit('loaded', null)
}

async function loadDetail(id: string) {
  loading.value = true
  emit('loading', true)
  try {
    const detail = await getTransfer(id)
    currentDetail.value = detail
    activeTab.value = 'items'
    const rawLines = detail.items || detail.lines || []
    Object.assign(form, {
      id: detail.id,
      billNo: detail.billNo,
      transferMode: detail.transferMode === 'two_step' ? 'two_step' : 'one_step',
      fromWarehouseId: detail.fromWhId || detail.fromWarehouseId || '',
      toWarehouseId: detail.toWhId || detail.toWarehouseId || '',
      bizDate: formatDate(detail.billDate || detail.bizDate) === '-' ? todayStr() : formatDate(detail.billDate || detail.bizDate),
      remark: detail.remark || '',
      items: rawLines.map((l) => ({
        ...l,
        fromLocationId: normalizeLocationId(l.fromLocationId),
        toLocationId: normalizeLocationId(l.toLocationId),
        serialNos: toSerialList(l.serialNos),
        serialPoolId: l.serialPoolId || null,
        serialCount: Number(l.serialCount ?? toSerialList(l.serialNos).length),
        serialPreview: l.serialPreview || toSerialList(l.serialNos).slice(0, 3),
        qty: String(l.qty ?? '0'),
      })),
    })
    if (!form.items.length && !props.readonly) form.items.push(emptyLine())
    initialSnapshot = snapshot()
    emit('dirtyChange', false)
    emit('loaded', detail)
  } finally {
    loading.value = false
    emit('loading', false)
  }
}

async function loadByDocId(id: string) {
  if (id) {
    await loadDetail(id)
  } else {
    resetForCreate()
  }
}

async function loadOptions() {
  const opt = await getInvOptions({ include: ['warehouses', 'locations', 'items'] })
  warehouses.value = opt.warehouses || []
  items.value = opt.items || []
  locations.value = opt.locations || []
  optionsReady = true
}

async function handleSave(): Promise<boolean> {
  if (props.readonly) return false
  if (!form.fromWarehouseId || !form.toWarehouseId) {
    ElMessage.warning(t('inv.transfer.errSelectWarehouses'))
    return false
  }
  const validItems = form.items.filter((l) => l.itemId && toNumber(l.qty) > 0)
  if (!validItems.length) {
    ElMessage.warning(t('inv.transfer.errMinOneValidLine'))
    return false
  }
  if (form.fromWarehouseId === form.toWarehouseId) {
    for (let i = 0; i < validItems.length; i += 1) {
      const fromLoc = normalizeLocationId(validItems[i].fromLocationId)
      const toLoc = normalizeLocationId(validItems[i].toLocationId)
      if (!fromLoc || !toLoc || fromLoc === toLoc) {
        ElMessage.warning(t('inv.transfer.errSameWhDiffLoc', { row: i + 1 }))
        return false
      }
    }
  } else if (toLocEnabled.value) {
    const missingIdx = validItems.findIndex((l) => !normalizeLocationId(l.toLocationId))
    if (missingIdx >= 0) {
      ElMessage.warning(t('inv.transfer.errToLocationRequired', { row: missingIdx + 1 }))
      return false
    }
  }
  const trackErr = validateTracking(validItems)
  if (trackErr) {
    ElMessage.warning(trackErr)
    return false
  }
  saving.value = true
  try {
    const payload = {
      transferMode: form.transferMode,
      fromWhId: form.fromWarehouseId,
      toWhId: form.toWarehouseId,
      billDate: toRfc3339Date(form.bizDate) || toRfc3339Date(todayStr())!,
      remark: form.remark,
      items: validItems.map((l) => ({
        itemId: l.itemId,
        fromLocationId: toPayloadLocationId(l.fromLocationId),
        toLocationId: toPayloadLocationId(l.toLocationId),
        batchNo: l.batchNo || '',
        serialPoolId: l.serialPoolId || null,
        serialNos: !l.serialPoolId ? toSerialList(l.serialNos) : undefined,
        qty: String(l.qty),
        remark: l.remark || '',
      })),
    }
    let res: InvTransferDoc
    if (props.docId) {
      res = await updateTransfer(props.docId, payload)
      ElMessage.success(t('inv.transfer.updated'))
    } else {
      res = await createTransfer(payload)
      ElMessage.success(t('inv.transfer.created'))
    }
    initialSnapshot = snapshot()
    emit('dirtyChange', false)
    emit('saved', res)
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

async function reload() {
  await loadByDocId(props.docId)
}

function itemLabelOf(itemId?: string): string {
  if (!itemId) return '—'
  const it = itemMap.value.get(itemId)
  return it ? `${it.itemCode} ${it.itemName}` : itemId
}

const fromWhViewLabel = computed(() => {
  const w = warehouseMap.value.get(form.fromWarehouseId)
  return w ? `${w.whCode} ${w.whName}` : currentDetail.value?.fromWhName || ''
})

const toWhViewLabel = computed(() => {
  const w = warehouseMap.value.get(form.toWarehouseId)
  return w ? `${w.whCode} ${w.whName}` : currentDetail.value?.toWhName || ''
})

const transferModeViewLabel = computed(() =>
  form.transferMode === 'one_step' ? t('inv.transfer.oneStepDesc') : t('inv.transfer.twoStepDesc'),
)

const totalQty = computed(() => form.items.reduce((acc, l) => acc + (Number(l.qty) || 0), 0))

watch(
  () => props.docId,
  (next, prev) => {
    if (next !== prev && optionsReady) {
      void loadByDocId(next)
    }
  },
)

watch(
  () => props.readonly,
  (next) => {
    if (!next) {
      if (!form.items.length) form.items.push(emptyLine())
      initialSnapshot = snapshot()
    }
  },
)

onMounted(async () => {
  await loadOptions()
  await loadByDocId(props.docId)
})

defineExpose({ handleSave, isDirty, reload, saving })
</script>

<template>
  <div v-loading="loading" class="space-y-3">
    <DocHeaderCard :audit-doc="currentDetail">
      <DocKvField
        :label="t('inv.transfer.transferMode')"
        :hint="t('inv.transfer.transferModeHint')"
        required
        :span="4"
        :readonly="readonly"
        :value="transferModeViewLabel"
      >
        <el-radio-group v-model="form.transferMode">
          <el-radio-button value="one_step">{{ t('inv.transfer.oneStepDesc') }}</el-radio-button>
          <el-radio-button value="two_step">{{ t('inv.transfer.twoStepDesc') }}</el-radio-button>
        </el-radio-group>
      </DocKvField>
      <DocKvField :label="t('inv.transfer.fromWarehouse')" required :readonly="readonly" :value="fromWhViewLabel">
        <el-select v-model="form.fromWarehouseId" filterable :placeholder="t('inv.transfer.selectFromWh')" class="w-full" @change="handleFromWhChange">
          <el-option
            v-for="w in warehouses"
            :key="w.id"
            :label="`${w.whCode} ${w.whName}`"
            :value="w.id"
          />
        </el-select>
      </DocKvField>
      <DocKvField :label="t('inv.transfer.toWarehouse')" required :readonly="readonly" :value="toWhViewLabel">
        <el-select v-model="form.toWarehouseId" filterable :placeholder="t('inv.transfer.selectToWh')" class="w-full" @change="handleToWhChange">
          <el-option
            v-for="w in warehouses"
            :key="w.id"
            :label="`${w.whCode} ${w.whName}`"
            :value="w.id"
          />
        </el-select>
      </DocKvField>
      <DocKvField :label="t('inv.common.bizDate')" required :readonly="readonly" mono :value="form.bizDate">
        <el-date-picker
          v-model="form.bizDate"
          type="date"
          value-format="YYYY-MM-DD"
          class="!w-full"
        />
      </DocKvField>
      <DocKvField :label="t('inv.common.headerRemark')" :readonly="readonly" :value="form.remark">
        <el-input v-model="form.remark" :placeholder="t('inv.common.optionalRemark')" />
      </DocKvField>
    </DocHeaderCard>

    <DocBodyCard
      v-model="activeTab"
      bill-type="inv_transfer"
      :bill-id="currentDetail?.id"
      :bill-no="currentDetail?.billNo"
      :readonly="readonly"
      :items-label="t('inv.transfer.itemsLabel')"
      :items-count="form.items.length"
      :show-trace="false"
    >
      <template #toolbar>
        <div class="flex flex-wrap items-center gap-2">
          <el-button size="small" plain @click="openStockPicker()">
            {{ t('inv.common.stockLookup') }}
          </el-button>
          <el-button size="small" :icon="Refresh" :loading="stockLoading" @click="refreshStock">
            {{ t('inv.common.refreshStock') }}
          </el-button>
        </div>
        <div class="ml-auto flex items-center gap-2">
          <el-button v-if="!readonly" size="small" class="!border-dashed" @click="form.items.push(emptyLine())">
            {{ t('inv.common.addLine') }}
          </el-button>
        </div>
      </template>

      <el-table :data="form.items" class="erp-bill-table" :max-height="520" size="small" style="width: 100%">
        <el-table-column type="index" label="#" width="46" fixed="left" align="center" />
        <el-table-column :label="t('inv.common.item')" min-width="220" fixed="left">
          <template #default="{ row }">
            <span v-if="readonly" class="font-medium text-gray-900">{{ itemLabelOf(row.itemId) }}</span>
            <el-select
              v-else
              v-model="row.itemId"
              filterable
              :placeholder="t('inv.common.selectItem')"
              size="small"
              class="w-full"
            >
              <el-option
                v-for="it in items"
                :key="it.id"
                :label="`${it.itemCode} ${it.itemName}`"
                :value="it.id"
              />
            </el-select>
          </template>
        </el-table-column>
        <el-table-column v-if="fromLocEnabled || readonly" :label="t('inv.transfer.fromLocation')" width="165">
          <template #default="{ row }">
            <span v-if="readonly">{{ formatLocation(row.fromLocationId) }}</span>
            <el-select
              v-else
              v-model="row.fromLocationId"
              filterable
              clearable
              :placeholder="t('inv.common.autoOrSelectLocation')"
              size="small"
              class="w-full"
            >
              <el-option
                v-for="loc in fromLocations"
                :key="loc.id"
                :label="formatLocationLabel(loc)"
                :value="loc.id"
              />
            </el-select>
          </template>
        </el-table-column>
        <el-table-column v-if="toLocEnabled || readonly" :label="t('inv.transfer.toLocation')" width="165">
          <template #default="{ row }">
            <span v-if="readonly">{{ formatLocation(row.toLocationId) }}</span>
            <el-select
              v-else
              v-model="row.toLocationId"
              filterable
              clearable
              :placeholder="t('inv.transfer.selectToLocation')"
              size="small"
              class="w-full"
            >
              <el-option
                v-for="loc in toLocations"
                :key="loc.id"
                :label="formatLocationLabel(loc)"
                :value="loc.id"
              />
            </el-select>
          </template>
        </el-table-column>
        <el-table-column :label="t('inv.common.batchNo')" width="180">
          <template #default="{ row }">
            <BatchSerialInput
              field="batch"
              v-model="row.batchNo"
              :item-id="row.itemId"
              :warehouse-id="form.fromWarehouseId"
              :track-mode="itemTrackMode(row)"
              :qty="row.qty"
              direction="out"
              :disabled="readonly"
            />
          </template>
        </el-table-column>
        <el-table-column :label="t('inv.common.serialNo')" min-width="200">
          <template #default="{ row, $index }">
            <BatchSerialInput
              field="serial"
              v-model="row.serialNos"
              v-model:pool-id="row.serialPoolId"
              v-model:serial-count="row.serialCount"
              v-model:serial-preview="row.serialPreview"
              pool-mode
              :item-id="row.itemId"
              :warehouse-id="form.fromWarehouseId"
              :track-mode="itemTrackMode(row)"
              :qty="row.qty"
              direction="out"
              :exclude-pool-ids="form.items.filter((_, i) => i !== $index).map((l) => l.serialPoolId)"
              :exclude-serial-nos="form.items.filter((_, i) => i !== $index).flatMap((l) => l.serialNos || [])"
              :disabled="readonly"
            />
          </template>
        </el-table-column>
        <el-table-column :label="t('inv.common.availableQty')" width="155" align="right">
          <template #default="{ row }">
            <LineStockCell
              :item-id="row.itemId"
              :detail="detailOf(row.itemId)"
              :req-qty="row.qty"
              :loading="stockLoading"
              :error="stockError"
              :show-detail-link="Boolean(row.itemId)"
              mode="out"
              @detail="openStockPicker(row)"
            />
          </template>
        </el-table-column>
        <el-table-column :label="t('inv.transfer.transferQty')" width="110" align="right">
          <template #default="{ row }">
            <span v-if="readonly" class="tabular-nums font-semibold">{{ formatQty(row.qty) }}</span>
            <el-input v-else v-model="row.qty" size="small" />
          </template>
        </el-table-column>
        <el-table-column :label="t('inv.common.remark')" min-width="130">
          <template #default="{ row }">
            <span v-if="readonly">{{ row.remark || '—' }}</span>
            <el-input v-else v-model="row.remark" size="small" :placeholder="t('inv.common.remark')" />
          </template>
        </el-table-column>
        <el-table-column v-if="!readonly" :label="t('inv.common.actions')" width="60" align="center" fixed="right">
          <template #default="{ $index }">
            <el-button link type="danger" size="small" :disabled="form.items.length <= 1" @click="form.items.splice($index, 1)">
              {{ t('inv.common.deleteShort') }}
            </el-button>
          </template>
        </el-table-column>
      </el-table>

      <template #footer-left>
        <span>{{ t('inv.common.footerTotalPrefix') }} <strong class="font-semibold text-slate-900">{{ form.items.length }}</strong> {{ t('inv.common.footerLinesUnit') }} · {{ t('inv.transfer.footerTotalLabel') }} <strong class="erp-num font-semibold text-slate-900">{{ totalQty }}</strong></span>
      </template>
    </DocBodyCard>

    <StockPickerDialog
      v-model="stockPickerVisible"
      :fetcher="fetchStockOptions"
      :warehouse-id="form.fromWarehouseId"
      :warehouses="warehouses"
      :item-id="stockPickerItemId"
      :item-label="stockPickerItemLabel"
      :selectable="!readonly"
      @confirm="handleStockPickConfirm"
    />
  </div>
</template>

<style scoped>
.erp-doc-body-tabs :deep(.el-tabs__header) {
  margin-bottom: 12px;
}
</style>
