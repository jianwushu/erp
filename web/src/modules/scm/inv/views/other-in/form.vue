<script setup lang="ts">
/**
 * 其他入库单表单主体（新建 / 编辑 / 查看共用，专属页面 edit/index.vue 使用）。
 */
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { ElMessage } from 'element-plus'
import {
  calcDocPricing,
  DocAttachmentsPanel,
  DocAuditInfo,
  DocLogsPanel,
  syncPricesOnTaxModeChange,
  TaxModeSwitch,
  toRfc3339Date,
  useFieldPerm,
} from '@/erp-kit'
import BatchSerialInput from '../../../components/BatchSerialInput.vue'
import {
  formatLocationLabel,
  normalizeLocationId,
  toPayloadLocationId,
} from '../../../components/useWarehouseLocations'
import {
  createOtherInDoc,
  formatDate,
  formatMoney,
  getInvOptions,
  getOtherInDoc,
  OTHER_IN_REASON_OPTIONS,
  toNumber,
  updateOtherInDoc,
  type InvItemOption,
  type InvLocationOption,
  type InvOtherInDoc,
  type InvOtherInLine,
  type InvWarehouseOption,
} from '../../api'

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
  (e: 'saved', doc: InvOtherInDoc): void
  (e: 'loaded', detail: InvOtherInDoc | null): void
  (e: 'loading', v: boolean): void
}>()

const { canViewInvCost } = useFieldPerm()

const loading = ref(false)
const saving = ref(false)
const activeTab = ref('items')
const currentDetail = ref<InvOtherInDoc | null>(null)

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

function itemTrackMode(row: InvOtherInLine): string {
  return itemMap.value.get(row.itemId)?.trackMode || ''
}

function isBatchDuplicate(row: InvOtherInLine, idx: number): boolean {
  const bno = String(row.batchNo || '').trim()
  if (!bno || !row.itemId) return false
  return form.items.some((other, i) => i !== idx && other.itemId === row.itemId && String(other.batchNo || '').trim() === bno)
}

function toSerialList(raw: unknown): string[] {
  if (Array.isArray(raw)) return raw.map((x) => String(x).trim()).filter(Boolean)
  if (typeof raw === 'string') return raw.split(/[,，\n]/).map((s) => s.trim()).filter(Boolean)
  return []
}

function validateTracking(lines: InvOtherInLine[]): string | null {
  const seenBatch = new Map<string, number>()
  for (let i = 0; i < lines.length; i += 1) {
    const line = lines[i]
    const mode = itemTrackMode(line)
    const qty = toNumber(line.qty)
    const serialCnt = line.serialPoolId ? Number(line.serialCount || 0) : toSerialList(line.serialNos).length
    const batchNo = String(line.batchNo || '').trim()
    if (mode === 'batch' && !batchNo) {
      return `第 ${i + 1} 行物料为批次管理，请填写批次号`
    }
    if (batchNo) {
      const bKey = `${line.itemId}::${batchNo}`
      const prevRow = seenBatch.get(bKey)
      if (prevRow != null) {
        return `第 ${i + 1} 行与第 ${prevRow} 行物料批次号「${batchNo}」重复，请修改`
      }
      seenBatch.set(bKey, i + 1)
    }
    if (mode === 'serial') {
      if (!serialCnt) return `第 ${i + 1} 行物料为序列号管理，请录入序列号`
      if (!Number.isInteger(qty) || serialCnt !== qty) {
        return `第 ${i + 1} 行序列号数量（${serialCnt}）与数量（${qty}）不一致`
      }
    } else if (serialCnt && serialCnt !== qty) {
      return `第 ${i + 1} 行序列号数量（${serialCnt}）与数量（${qty}）不一致`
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
  reasonCode: 'sample',
  taxIncluded: false,
  remark: '',
  items: [] as InvOtherInLine[],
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

function emptyLine(): InvOtherInLine {
  return {
    itemId: '',
    locationId: '',
    batchNo: '',
    serialNos: [],
    serialPoolId: null,
    serialCount: 0,
    serialPreview: [],
    qty: '1',
    unitCost: '0',
    unitCostWithTax: '0',
    taxRate: '0',
    remark: '',
  }
}

function snapshot(): string {
  return JSON.stringify({
    warehouseId: form.warehouseId,
    bizDate: form.bizDate,
    reasonCode: form.reasonCode,
    taxIncluded: form.taxIncluded,
    remark: form.remark,
    items: form.items.map((l) => ({
      itemId: l.itemId,
      locationId: l.locationId || '',
      batchNo: l.batchNo || '',
      serialPoolId: l.serialPoolId || null,
      serialNos: toSerialList(l.serialNos),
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
    warehouseId: warehouses.value[0]?.id || '',
    bizDate: todayStr(),
    reasonCode: 'sample',
    taxIncluded: false,
    remark: '',
    items: [emptyLine()],
  })
  initialSnapshot = snapshot()
  emit('loaded', null)
}

async function loadDetail(id: string) {
  loading.value = true
  emit('loading', true)
  try {
    const detail = await getOtherInDoc(id)
    currentDetail.value = detail
    activeTab.value = 'items'
    const rawLines = detail.items || detail.lines || []
    Object.assign(form, {
      id: detail.id,
      billNo: detail.billNo,
      warehouseId: detail.warehouseId,
      bizDate: formatDate(detail.billDate || detail.bizDate) === '-' ? todayStr() : formatDate(detail.billDate || detail.bizDate),
      reasonCode: detail.reasonCode || 'other',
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
      })),
    })
    if (!form.items.length && !props.readonly) form.items.push(emptyLine())
    initialSnapshot = snapshot()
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
  const opt = await getInvOptions()
  warehouses.value = opt.warehouses || []
  items.value = opt.items || []
  locations.value = opt.locations || []
  optionsReady = true
}

async function handleSave(): Promise<boolean> {
  if (props.readonly) return false
  if (!form.warehouseId) {
    ElMessage.warning('请选择入库仓库')
    return false
  }
  const validItems = form.items.filter((l) => l.itemId && toNumber(l.qty) > 0)
  if (!validItems.length) {
    ElMessage.warning('请至少录入一条有效明细')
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
      ElMessage.warning(`第 ${missingIdx + 1} 行：当前仓库已启用库位管理，请选择入库库位`)
      return false
    }
  }
  saving.value = true
  try {
    const payload = {
      warehouseId: form.warehouseId,
      billDate: toRfc3339Date(form.bizDate) || toRfc3339Date(todayStr())!,
      reasonCode: form.reasonCode,
      taxIncluded: form.taxIncluded,
      remark: form.remark,
      items: validItems.map((l) => ({
        itemId: l.itemId,
        locationId: toPayloadLocationId(l.locationId),
        batchNo: String(l.batchNo || '').trim(),
        serialPoolId: l.serialPoolId || null,
        serialNos: !l.serialPoolId ? toSerialList(l.serialNos) : undefined,
        qty: String(l.qty),
        unitCost: String(l.unitCost || '0'),
        unitCostWithTax: String(l.unitCostWithTax || '0'),
        taxRate: String(l.taxRate || '0'),
        remark: l.remark || '',
      })),
    }
    let res: InvOtherInDoc
    if (props.docId) {
      res = await updateOtherInDoc(props.docId, payload)
      ElMessage.success('其他入库单已更新')
    } else {
      res = await createOtherInDoc(payload)
      ElMessage.success('其他入库单已创建')
    }
    initialSnapshot = snapshot()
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

defineExpose({ handleSave, isDirty, saving })
</script>

<template>
  <div v-loading="loading" class="space-y-3">
    <div class="rounded-lg border border-gray-200 bg-white px-4 pt-3.5 pb-3">
      <el-form :model="form" label-width="84px" size="small" :disabled="readonly">
        <div class="grid grid-cols-1 gap-x-4 md:grid-cols-4">
          <el-form-item label="入库仓库" required>
            <el-select v-model="form.warehouseId" filterable placeholder="选择仓库" class="w-full" @change="handleFormWhChange">
              <el-option
                v-for="w in warehouses"
                :key="w.id"
                :label="`${w.whCode} ${w.whName}`"
                :value="w.id"
              />
            </el-select>
          </el-form-item>
          <el-form-item label="入库原因" required>
            <el-select v-model="form.reasonCode" class="w-full">
              <el-option
                v-for="opt in OTHER_IN_REASON_OPTIONS"
                :key="opt.value"
                :label="opt.label"
                :value="opt.value"
              />
            </el-select>
          </el-form-item>
          <el-form-item label="业务日期" required>
            <el-date-picker
              v-model="form.bizDate"
              type="date"
              value-format="YYYY-MM-DD"
              class="!w-full"
            />
          </el-form-item>
          <el-form-item label="整单备注">
            <el-input v-model="form.remark" placeholder="可选备注" />
          </el-form-item>
        </div>
      </el-form>
    </div>

    <div class="rounded-lg border border-gray-200 bg-white px-4 py-3">
      <el-tabs v-model="activeTab" class="erp-doc-body-tabs">
        <el-tab-pane label="入库明细" name="items">
          <div class="flex flex-wrap items-center gap-2">
            <el-button
              v-if="!readonly"
              type="primary"
              plain
              size="small"
              @click="form.items.push(emptyLine())"
            >
              + 添加明细行
            </el-button>
            <TaxModeSwitch v-model="form.taxIncluded" :disabled="readonly" @change="onTaxModeChange" />
          </div>

          <el-table :data="form.items" border stripe size="small" class="mt-2">
            <el-table-column label="物料" min-width="210">
              <template #default="{ row }">
                <el-select
                  v-model="row.itemId"
                  filterable
                  :disabled="readonly"
                  placeholder="选择物料"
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
            <el-table-column v-if="formLocEnabled || readonly" label="库位" width="170">
              <template #default="{ row }">
                <span v-if="readonly">{{ formatLocation(row.locationId) }}</span>
                <el-select
                  v-else
                  v-model="row.locationId"
                  filterable
                  clearable
                  placeholder="选择库位"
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
            <el-table-column label="批次号" width="180">
              <template #default="{ row, $index }">
                <BatchSerialInput
                  field="batch"
                  v-model="row.batchNo"
                  :item-id="row.itemId"
                  :warehouse-id="form.warehouseId"
                  :track-mode="itemTrackMode(row)"
                  :qty="row.qty"
                  direction="in"
                  manual-batch
                  :duplicate-batch="isBatchDuplicate(row, $index)"
                  :disabled="readonly"
                />
              </template>
            </el-table-column>
            <el-table-column label="序列号" min-width="200">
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
            <el-table-column label="数量" width="105">
              <template #default="{ row }">
                <el-input v-model="row.qty" :disabled="readonly" size="small" />
              </template>
            </el-table-column>
            <el-table-column v-if="canViewInvCost" label="未税成本单价" width="115" align="right">
              <template #default="{ row, $index }">
                <el-input v-if="!readonly && !form.taxIncluded" v-model="row.unitCost" size="small" />
                <span v-else class="tabular-nums text-gray-600">{{ formatMoney(localPricing.lines[$index]?.price ?? row.unitCost) }}</span>
              </template>
            </el-table-column>
            <el-table-column label="税率(%)" width="85" align="right">
              <template #default="{ row }">
                <el-input v-if="!readonly" v-model="row.taxRate" size="small" />
                <span v-else class="tabular-nums">{{ row.taxRate ?? 0 }}%</span>
              </template>
            </el-table-column>
            <el-table-column v-if="canViewInvCost" label="含税成本单价" width="115" align="right">
              <template #default="{ row, $index }">
                <el-input v-if="!readonly && form.taxIncluded" v-model="row.unitCostWithTax" size="small" />
                <span v-else class="tabular-nums text-gray-600">{{ formatMoney(localPricing.lines[$index]?.priceWithTax ?? row.unitCostWithTax) }}</span>
              </template>
            </el-table-column>
            <el-table-column v-if="canViewInvCost" label="未税成本金额" width="115" align="right">
              <template #default="{ $index }">
                <span class="tabular-nums font-medium">{{ formatMoney(localPricing.lines[$index]?.amount) }}</span>
              </template>
            </el-table-column>
            <el-table-column v-if="canViewInvCost" label="税额" width="95" align="right">
              <template #default="{ $index }">
                <span class="tabular-nums text-gray-500">{{ formatMoney(localPricing.lines[$index]?.taxAmount) }}</span>
              </template>
            </el-table-column>
            <el-table-column v-if="canViewInvCost" label="含税成本金额" width="115" align="right">
              <template #default="{ $index }">
                <span class="tabular-nums text-blue-600">{{ formatMoney(localPricing.lines[$index]?.amountWithTax) }}</span>
              </template>
            </el-table-column>
            <el-table-column label="备注" min-width="110">
              <template #default="{ row }">
                <el-input v-model="row.remark" :disabled="readonly" size="small" />
              </template>
            </el-table-column>
            <el-table-column v-if="!readonly" label="操作" width="60" align="center">
              <template #default="{ $index }">
                <el-button link type="danger" size="small" @click="form.items.splice($index, 1)">
                  删
                </el-button>
              </template>
            </el-table-column>
          </el-table>

          <div
            v-if="canViewInvCost"
            class="mt-3 flex flex-wrap items-center justify-end gap-6 rounded-md border border-slate-200/80 bg-slate-50 px-4 py-2.5 text-sm"
          >
            <div class="text-gray-700">
              <span>未税成本合计：</span>
              <span class="font-semibold tabular-nums">¥{{ formatMoney(localPricing.amount) }}</span>
            </div>
            <div class="text-gray-500">
              <span>税额合计：</span>
              <span class="font-semibold tabular-nums">¥{{ formatMoney(localPricing.taxAmount) }}</span>
            </div>
            <div class="text-base text-blue-700">
              <span>含税成本合计：</span>
              <span class="font-bold tabular-nums">¥{{ formatMoney(localPricing.amountWithTax) }}</span>
            </div>
          </div>

          <DocAuditInfo v-if="currentDetail" :doc="currentDetail" />
        </el-tab-pane>

        <el-tab-pane v-if="currentDetail" label="凭证附件" name="attachments">
          <DocAttachmentsPanel
            v-if="activeTab === 'attachments'"
            bill-type="inv_other_in"
            :bill-id="currentDetail.id"
            :bill-no="currentDetail.billNo"
          />
        </el-tab-pane>

        <el-tab-pane v-if="currentDetail" label="操作日志" name="logs">
          <DocLogsPanel
            v-if="activeTab === 'logs'"
            bill-type="inv_other_in"
            :bill-id="currentDetail.id"
          />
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
