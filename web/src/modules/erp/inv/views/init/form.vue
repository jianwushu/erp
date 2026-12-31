<script setup lang="ts">
/**
 * 期初库存单表单主体（新建 / 编辑 / 查看共用，专属页面 edit/index.vue 使用）。
 */
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { ElMessage } from 'element-plus'
import {
  calcDocPricing,
  DocHeaderCard,
  DocKvField,
  DocBodyCard,
  syncPricesOnTaxModeChange,
  TaxModeSwitch,
  TaxRateSelect,
  toRfc3339Date,
  useFieldPerm,
} from '@/erp-kit'
import BatchSerialInput from '../../../components/BatchSerialInput.vue'
import {
  formatLocationLabel,
  normalizeLocationId,
  toPayloadLocationId,
} from '../../../composables/useWarehouseLocations'
import {
  createInitDoc,
  formatDate,
  formatMoney,
  formatQty,
  getInitDoc,
  getInvOptions,
  toNumber,
  updateInitDoc,
  type InvInitDoc,
  type InvInitLine,
  type InvItemOption,
  type InvLocationOption,
  type InvTaxRateOption,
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
  (e: 'saved', doc: InvInitDoc): void
  (e: 'loaded', detail: InvInitDoc | null): void
  (e: 'loading', v: boolean): void
  (e: 'dirtyChange', dirty: boolean): void
}>()

const { t } = useI18n()
const { canViewInvCost } = useFieldPerm()

const loading = ref(false)
const saving = ref(false)
const activeTab = ref('items')
const currentDetail = ref<InvInitDoc | null>(null)

const warehouses = ref<InvWarehouseOption[]>([])
const items = ref<InvItemOption[]>([])
const locations = ref<InvLocationOption[]>([])
const taxRates = ref<InvTaxRateOption[]>([])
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

function itemTrackMode(row: InvInitLine): string {
  return itemMap.value.get(row.itemId)?.trackMode || ''
}

function toSerialList(raw: unknown): string[] {
  if (Array.isArray(raw)) return raw.map((x) => String(x).trim()).filter(Boolean)
  if (typeof raw === 'string') return raw.split(/[,，\n]/).map((s) => s.trim()).filter(Boolean)
  return []
}

function validateTracking(lines: InvInitLine[]): string | null {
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
  warehouseId: '',
  bizDate: todayStr(),
  taxIncluded: false,
  remark: '',
  items: [] as InvInitLine[],
})

const formLocEnabled = computed(() => isLocationEnabled(form.warehouseId))
const formLocations = computed(() => getWarehouseLocations(form.warehouseId))

function handleFormWhChange() {
  const validIds = new Set(getWarehouseLocations(form.warehouseId).map((l) => l.id))
  for (const row of form.items) {
    if (row.locationId && !validIds.has(row.locationId)) {
      row.locationId = ''
    }
  }
}

const localPricing = computed(() =>
  calcDocPricing({
    taxIncluded: form.taxIncluded,
    lines: form.items.map((l) => ({
      qty: l.qty || '0',
      price: l.unitCost || '0',
      priceWithTax: l.unitCostWithTax || '0',
      taxRate: l.taxRate || '0',
    })),
  }),
)

function onTaxModeChange(_next: boolean, prev: boolean) {
  syncPricesOnTaxModeChange(form.items, prev, {
    qtyKey: 'qty',
    priceKey: 'unitCost',
    priceWithTaxKey: 'unitCostWithTax',
    taxRateKey: 'taxRate',
  })
}

function emptyLine(): InvInitLine {
  return {
    itemId: '',
    locationId: '',
    batchNo: '',
    serialNos: [],
    serialPoolId: null,
    serialCount: 0,
    serialPreview: [],
    prodDate: null,
    expiryDate: null,
    qty: '1',
    unitCost: '0',
    unitCostWithTax: '0',
    taxRate: '0',
    remark: '',
  }
}

function addLine() {
  form.items.push(emptyLine())
}

function removeLine(idx: number) {
  form.items.splice(idx, 1)
}

function snapshot(): string {
  return JSON.stringify({
    warehouseId: form.warehouseId,
    bizDate: form.bizDate,
    taxIncluded: form.taxIncluded,
    remark: form.remark,
    items: form.items.map((l) => ({
      itemId: l.itemId,
      locationId: l.locationId || '',
      batchNo: l.batchNo || '',
      serialPoolId: l.serialPoolId || null,
      serialNos: toSerialList(l.serialNos),
      prodDate: l.prodDate || null,
      expiryDate: l.expiryDate || null,
      qty: String(l.qty ?? ''),
      unitCost: String(l.unitCost ?? ''),
      unitCostWithTax: String(l.unitCostWithTax ?? ''),
      taxRate: String(l.taxRate ?? ''),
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
    warehouseId: (warehouses.value.find((w) => w.whType !== 'defect') || warehouses.value[0])?.id || '',
    bizDate: todayStr(),
    taxIncluded: false,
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
    const detail = await getInitDoc(id)
    currentDetail.value = detail
    activeTab.value = 'items'
    const rawLines = detail.items || detail.lines || []
    Object.assign(form, {
      id: detail.id,
      billNo: detail.billNo,
      warehouseId: detail.warehouseId,
      bizDate: formatDate(detail.billDate || detail.bizDate) === '-' ? todayStr() : formatDate(detail.billDate || detail.bizDate),
      taxIncluded: detail.taxIncluded ?? false,
      remark: detail.remark || '',
      items: rawLines.map((l) => ({
        ...l,
        locationId: normalizeLocationId(l.locationId),
        serialNos: toSerialList(l.serialNos),
        serialPoolId: l.serialPoolId || null,
        serialCount: Number(l.serialCount ?? toSerialList(l.serialNos).length),
        serialPreview: l.serialPreview || toSerialList(l.serialNos).slice(0, 3),
        qty: String(l.qty ?? '0'),
        unitCost: String(l.unitCost ?? '0'),
        unitCostWithTax: String(l.unitCostWithTax ?? l.unitCost ?? '0'),
        taxRate: String(l.taxRate ?? '0'),
        prodDate: l.prodDate ? formatDate(l.prodDate) : null,
        expiryDate: l.expiryDate ? formatDate(l.expiryDate) : null,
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
  const opt = await getInvOptions({ include: ['warehouses', 'locations', 'items', 'taxRates'] })
  warehouses.value = opt.warehouses || []
  items.value = opt.items || []
  locations.value = opt.locations || []
  taxRates.value = opt.taxRates || []
  optionsReady = true
}

async function handleSave(): Promise<boolean> {
  if (props.readonly) return false
  if (!form.warehouseId) {
    ElMessage.warning(t('inv.common.errSelectInWarehouse'))
    return false
  }
  const validItems = form.items.filter((l) => l.itemId && toNumber(l.qty) > 0)
  if (!validItems.length) {
    ElMessage.warning(t('inv.init.errMinOneValidLine'))
    return false
  }
  const trackErr = validateTracking(validItems)
  if (trackErr) {
    ElMessage.warning(trackErr)
    return false
  }
  if (formLocEnabled.value) {
    const missingIdx = validItems.findIndex((l) => !normalizeLocationId(l.locationId))
    if (missingIdx >= 0) {
      ElMessage.warning(t('inv.common.errInLocationRequired', { row: missingIdx + 1 }))
      return false
    }
  }
  saving.value = true
  try {
    const payload = {
      warehouseId: form.warehouseId,
      billDate: toRfc3339Date(form.bizDate) || toRfc3339Date(todayStr())!,
      taxIncluded: form.taxIncluded,
      remark: form.remark,
      items: validItems.map((l) => ({
        itemId: l.itemId,
        locationId: toPayloadLocationId(l.locationId),
        batchNo: l.batchNo || '',
        serialPoolId: l.serialPoolId || null,
        serialNos: !l.serialPoolId ? toSerialList(l.serialNos) : undefined,
        prodDate: toRfc3339Date(l.prodDate),
        expiryDate: toRfc3339Date(l.expiryDate),
        qty: String(l.qty),
        unitCost: String(l.unitCost || '0'),
        unitCostWithTax: String(l.unitCostWithTax || '0'),
        taxRate: String(l.taxRate || '0'),
        remark: l.remark || '',
      })),
    }
    let res: InvInitDoc
    if (props.docId) {
      res = await updateInitDoc(props.docId, payload)
      ElMessage.success(t('inv.init.updated'))
    } else {
      res = await createInitDoc(payload)
      ElMessage.success(t('inv.init.created'))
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

const warehouseViewLabel = computed(() => {
  const w = warehouseMap.value.get(form.warehouseId)
  return w ? `${w.whCode} ${w.whName}` : currentDetail.value?.whName || ''
})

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
      <DocKvField :label="t('inv.init.inWarehouse')" required :readonly="readonly" :value="warehouseViewLabel">
        <el-select v-model="form.warehouseId" filterable :placeholder="t('inv.common.selectWarehouse')" class="w-full" @change="handleFormWhChange">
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
      <DocKvField :label="t('inv.common.headerRemark')" :span="2" :readonly="readonly" :value="form.remark">
        <el-input v-model="form.remark" :placeholder="t('inv.common.optionalRemark')" />
      </DocKvField>
    </DocHeaderCard>

    <DocBodyCard
      v-model="activeTab"
      bill-type="inv_init"
      :bill-id="currentDetail?.id"
      :bill-no="currentDetail?.billNo"
      :readonly="readonly"
      :items-label="t('inv.init.itemsLabel')"
      :items-count="form.items.length"
      :show-trace="false"
    >
      <template #toolbar>
        <div class="flex flex-wrap items-center gap-2.5">
          <TaxModeSwitch v-model="form.taxIncluded" :disabled="readonly" @change="onTaxModeChange" />
        </div>
        <div class="ml-auto flex items-center gap-2">
          <el-button v-if="!readonly" size="small" class="!border-dashed" @click="addLine">
            {{ t('inv.common.addLine') }}
          </el-button>
        </div>
      </template>

      <el-table :data="form.items" class="erp-bill-table" :max-height="520" size="small" style="width: 100%">
        <el-table-column type="index" label="#" width="46" fixed="left" align="center" />
        <el-table-column :label="t('inv.common.item')" min-width="210" fixed="left">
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
        <el-table-column v-if="formLocEnabled || readonly" :label="t('inv.common.location')" width="170">
          <template #default="{ row }">
            <span v-if="readonly">{{ formatLocation(row.locationId) }}</span>
            <el-select
              v-else
              v-model="row.locationId"
              filterable
              clearable
              :placeholder="t('inv.common.selectLocation')"
              size="small"
              class="w-full"
            >
              <el-option
                v-for="loc in formLocations"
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
              :warehouse-id="form.warehouseId"
              :track-mode="itemTrackMode(row)"
              :qty="row.qty"
              direction="in"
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
              :warehouse-id="form.warehouseId"
              :track-mode="itemTrackMode(row)"
              :qty="row.qty"
              direction="in"
              :exclude-pool-ids="form.items.filter((_, i) => i !== $index).map((l) => l.serialPoolId)"
              :exclude-serial-nos="form.items.filter((_, i) => i !== $index).flatMap((l) => l.serialNos || [])"
              :disabled="readonly"
            />
          </template>
        </el-table-column>
        <el-table-column :label="t('inv.init.initQty')" width="110" align="right">
          <template #default="{ row }">
            <span v-if="readonly" class="tabular-nums font-semibold">{{ formatQty(row.qty) }}</span>
            <el-input v-else v-model="row.qty" size="small" />
          </template>
        </el-table-column>
        <el-table-column v-if="canViewInvCost" :label="t('inv.common.unitCostExclTax')" width="115" align="right">
          <template #default="{ row, $index }">
            <el-input v-if="!readonly && !form.taxIncluded" v-model="row.unitCost" size="small" />
            <span v-else class="tabular-nums text-gray-600">{{ formatMoney(localPricing.lines[$index]?.price ?? row.unitCost) }}</span>
          </template>
        </el-table-column>
        <el-table-column :label="t('inv.common.taxRate')" width="92" align="right">
          <template #default="{ row }">
            <TaxRateSelect v-if="!readonly" v-model="row.taxRate" :options="taxRates" />
            <span v-else class="tabular-nums">{{ row.taxRate ?? 0 }}%</span>
          </template>
        </el-table-column>
        <el-table-column v-if="canViewInvCost" :label="t('inv.common.unitCostInclTax')" width="115" align="right">
          <template #default="{ row, $index }">
            <el-input v-if="!readonly && form.taxIncluded" v-model="row.unitCostWithTax" size="small" />
            <span v-else class="tabular-nums text-gray-600">{{ formatMoney(localPricing.lines[$index]?.priceWithTax ?? row.unitCostWithTax) }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="canViewInvCost" :label="t('inv.common.amountExclTax')" width="115" align="right">
          <template #default="{ $index }">
            <span class="tabular-nums font-medium">{{ formatMoney(localPricing.lines[$index]?.amount) }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="canViewInvCost" :label="t('inv.common.taxAmount')" width="95" align="right">
          <template #default="{ $index }">
            <span class="tabular-nums text-gray-500">{{ formatMoney(localPricing.lines[$index]?.taxAmount) }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="canViewInvCost" :label="t('inv.common.amountInclTax')" width="115" align="right">
          <template #default="{ $index }">
            <span class="tabular-nums text-blue-600">{{ formatMoney(localPricing.lines[$index]?.amountWithTax) }}</span>
          </template>
        </el-table-column>
        <el-table-column :label="t('inv.common.remark')" min-width="110">
          <template #default="{ row }">
            <span v-if="readonly">{{ row.remark || '—' }}</span>
            <el-input v-else v-model="row.remark" size="small" :placeholder="t('inv.common.remark')" />
          </template>
        </el-table-column>
        <el-table-column v-if="!readonly" :label="t('inv.common.actions')" width="60" align="center" fixed="right">
          <template #default="{ $index }">
            <el-button link type="danger" size="small" :disabled="form.items.length <= 1" @click="removeLine($index)">{{ t('inv.common.deleteShort') }}</el-button>
          </template>
        </el-table-column>
      </el-table>

      <template #footer-left>
        <span>{{ t('inv.common.footerTotalPrefix') }} <strong class="font-semibold text-slate-900">{{ form.items.length }}</strong> {{ t('inv.common.footerLinesUnit') }} · {{ t('inv.init.footerTotalLabel') }} <strong class="erp-num font-semibold text-slate-900">{{ totalQty }}</strong></span>
      </template>

      <template v-if="canViewInvCost" #footer-right>
        <span class="erp-summary-item">
          {{ t('inv.common.totalAmountExclTax') }}<strong>¥{{ formatMoney(localPricing.amount) }}</strong>
        </span>
        <span class="erp-summary-item">
          {{ t('inv.common.totalTaxAmount') }}<strong>¥{{ formatMoney(localPricing.taxAmount) }}</strong>
        </span>
        <span class="erp-summary-item is-total">
          {{ t('inv.common.totalAmountInclTax') }}<strong>¥{{ formatMoney(localPricing.amountWithTax) }}</strong>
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
