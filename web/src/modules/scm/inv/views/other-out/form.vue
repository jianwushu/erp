<script setup lang="ts">
/**
 * 其他出库单表单主体（新建 / 编辑 / 查看共用，专属页面 edit/index.vue 使用）。
 */
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { ElMessage } from 'element-plus'
import {
  DocAttachmentsPanel,
  DocAuditInfo,
  DocLogsPanel,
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
  createOtherOutDoc,
  formatDate,
  formatMoney,
  getInvOptions,
  getOtherOutDoc,
  OTHER_OUT_REASON_OPTIONS,
  toNumber,
  updateOtherOutDoc,
  type InvItemOption,
  type InvLocationOption,
  type InvOtherOutDoc,
  type InvOtherOutLine,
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
  (e: 'saved', doc: InvOtherOutDoc): void
  (e: 'loaded', detail: InvOtherOutDoc | null): void
  (e: 'loading', v: boolean): void
}>()

const { canViewInvCost } = useFieldPerm()

const loading = ref(false)
const saving = ref(false)
const activeTab = ref('items')
const currentDetail = ref<InvOtherOutDoc | null>(null)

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

function itemTrackMode(row: InvOtherOutLine): string {
  return itemMap.value.get(row.itemId)?.trackMode || ''
}

function toSerialList(raw: unknown): string[] {
  if (Array.isArray(raw)) return raw.map((x) => String(x).trim()).filter(Boolean)
  if (typeof raw === 'string') return raw.split(/[,，\n]/).map((s) => s.trim()).filter(Boolean)
  return []
}

function validateTracking(lines: InvOtherOutLine[]): string | null {
  for (let i = 0; i < lines.length; i += 1) {
    const line = lines[i]
    const mode = itemTrackMode(line)
    const qty = toNumber(line.qty)
    const serialCnt = line.serialPoolId ? Number(line.serialCount || 0) : toSerialList(line.serialNos).length
    if (mode === 'batch' && !String(line.batchNo || '').trim()) {
      return `第 ${i + 1} 行物料为批次管理，请填写批次号`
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
  reasonCode: 'internal_use',
  remark: '',
  items: [] as InvOtherOutLine[],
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

function emptyLine(): InvOtherOutLine {
  return {
    itemId: '',
    locationId: '',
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
    warehouseId: form.warehouseId,
    bizDate: form.bizDate,
    reasonCode: form.reasonCode,
    remark: form.remark,
    items: form.items.map((l) => ({
      itemId: l.itemId,
      locationId: l.locationId || '',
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
    warehouseId: warehouses.value[0]?.id || '',
    bizDate: todayStr(),
    reasonCode: 'internal_use',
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
    const detail = await getOtherOutDoc(id)
    currentDetail.value = detail
    activeTab.value = 'items'
    const rawLines = detail.items || detail.lines || []
    Object.assign(form, {
      id: detail.id,
      billNo: detail.billNo,
      warehouseId: detail.warehouseId,
      bizDate: formatDate(detail.billDate || detail.bizDate) === '-' ? todayStr() : formatDate(detail.billDate || detail.bizDate),
      reasonCode: detail.reasonCode || 'other',
      remark: detail.remark || '',
      items: rawLines.map((l) => ({
        ...l,
        locationId: normalizeLocationId(l.locationId),
        serialNos: toSerialList(l.serialNos),
        serialPoolId: l.serialPoolId || null,
        serialCount: Number(l.serialCount ?? toSerialList(l.serialNos).length),
        serialPreview: l.serialPreview || toSerialList(l.serialNos).slice(0, 3),
        qty: String(l.qty ?? '0'),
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
    ElMessage.warning('请选择出库仓库')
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
  saving.value = true
  try {
    const payload = {
      warehouseId: form.warehouseId,
      billDate: toRfc3339Date(form.bizDate) || toRfc3339Date(todayStr())!,
      reasonCode: form.reasonCode,
      remark: form.remark,
      items: validItems.map((l) => ({
        itemId: l.itemId,
        locationId: toPayloadLocationId(l.locationId),
        batchNo: l.batchNo || '',
        serialPoolId: l.serialPoolId || null,
        serialNos: !l.serialPoolId ? toSerialList(l.serialNos) : undefined,
        qty: String(l.qty),
        remark: l.remark || '',
      })),
    }
    let res: InvOtherOutDoc
    if (props.docId) {
      res = await updateOtherOutDoc(props.docId, payload)
      ElMessage.success('其他出库单已更新')
    } else {
      res = await createOtherOutDoc(payload)
      ElMessage.success('其他出库单已创建')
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
          <el-form-item label="出库仓库" required>
            <el-select v-model="form.warehouseId" filterable placeholder="选择仓库" class="w-full" @change="handleFormWhChange">
              <el-option
                v-for="w in warehouses"
                :key="w.id"
                :label="`${w.whCode} ${w.whName}`"
                :value="w.id"
              />
            </el-select>
          </el-form-item>
          <el-form-item label="出库原因" required>
            <el-select v-model="form.reasonCode" class="w-full">
              <el-option
                v-for="opt in OTHER_OUT_REASON_OPTIONS"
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
            <el-input v-model="form.remark" placeholder="可选备注（出库均价由系统自动计算）" />
          </el-form-item>
        </div>
      </el-form>
    </div>

    <div class="rounded-lg border border-gray-200 bg-white px-4 py-3">
      <el-tabs v-model="activeTab" class="erp-doc-body-tabs">
        <el-tab-pane label="出库明细" name="items">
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
            <span class="text-xs text-gray-500">出库单价由系统按移动加权均价自动计算</span>
          </div>

          <el-table :data="form.items" border stripe size="small" class="mt-2">
            <el-table-column label="物料" min-width="220">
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
                  placeholder="自动匹配或指定"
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
              <template #default="{ row }">
                <BatchSerialInput
                  field="batch"
                  v-model="row.batchNo"
                  :item-id="row.itemId"
                  :warehouse-id="form.warehouseId"
                  :track-mode="itemTrackMode(row)"
                  :qty="row.qty"
                  direction="out"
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
                  direction="out"
                  :exclude-pool-ids="form.items.filter((_, i) => i !== $index).map((l) => l.serialPoolId)"
                  :exclude-serial-nos="form.items.filter((_, i) => i !== $index).flatMap((l) => l.serialNos || [])"
                  :disabled="readonly"
                />
              </template>
            </el-table-column>
            <el-table-column label="出库数量" width="110">
              <template #default="{ row }">
                <el-input v-model="row.qty" :disabled="readonly" size="small" />
              </template>
            </el-table-column>
            <el-table-column v-if="readonly && canViewInvCost" label="出库均价(未税成本)" width="140" align="right">
              <template #default="{ row }">
                <span class="tabular-nums">{{ formatMoney(row.unitCost) }}</span>
              </template>
            </el-table-column>
            <el-table-column v-if="readonly && canViewInvCost" label="未税成本金额" width="120" align="right">
              <template #default="{ row }">
                <span class="tabular-nums">{{ formatMoney(row.amount) }}</span>
              </template>
            </el-table-column>
            <el-table-column label="备注" min-width="120">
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

          <DocAuditInfo v-if="currentDetail" :doc="currentDetail" />
        </el-tab-pane>

        <el-tab-pane v-if="currentDetail" label="凭证附件" name="attachments">
          <DocAttachmentsPanel
            v-if="activeTab === 'attachments'"
            bill-type="inv_other_out"
            :bill-id="currentDetail.id"
            :bill-no="currentDetail.billNo"
          />
        </el-tab-pane>

        <el-tab-pane v-if="currentDetail" label="操作日志" name="logs">
          <DocLogsPanel
            v-if="activeTab === 'logs'"
            bill-type="inv_other_out"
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
