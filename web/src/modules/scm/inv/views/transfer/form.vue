<script setup lang="ts">
/**
 * 库存调拨单表单主体（新建 / 编辑 / 查看共用，专属页面 edit/index.vue 使用）。
 */
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { ElMessage } from 'element-plus'
import {
  DocAttachmentsPanel,
  DocAuditInfo,
  DocLogsPanel,
  toRfc3339Date,
} from '@/erp-kit'
import BatchSerialInput from '../../../components/BatchSerialInput.vue'
import {
  formatLocationLabel,
  normalizeLocationId,
  toPayloadLocationId,
} from '../../../components/useWarehouseLocations'
import {
  createTransfer,
  formatDate,
  getInvOptions,
  getTransfer,
  toNumber,
  updateTransfer,
  type InvItemOption,
  type InvLocationOption,
  type InvTransferDoc,
  type InvTransferLine,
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
  (e: 'saved', doc: InvTransferDoc): void
  (e: 'loaded', detail: InvTransferDoc | null): void
  (e: 'loading', v: boolean): void
}>()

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
  transferMode: 'one_step' as 'one_step' | 'two_step',
  fromWarehouseId: '',
  toWarehouseId: '',
  bizDate: todayStr(),
  remark: '',
  items: [] as InvTransferLine[],
})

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
    fromWarehouseId: warehouses.value[0]?.id || '',
    toWarehouseId: warehouses.value[1]?.id || '',
    bizDate: todayStr(),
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
  if (!form.fromWarehouseId || !form.toWarehouseId) {
    ElMessage.warning('请选择调出仓库与调入仓库')
    return false
  }
  const validItems = form.items.filter((l) => l.itemId && toNumber(l.qty) > 0)
  if (!validItems.length) {
    ElMessage.warning('请至少录入一条有效调拨明细')
    return false
  }
  if (form.fromWarehouseId === form.toWarehouseId) {
    for (let i = 0; i < validItems.length; i += 1) {
      const fromLoc = normalizeLocationId(validItems[i].fromLocationId)
      const toLoc = normalizeLocationId(validItems[i].toLocationId)
      if (!fromLoc || !toLoc || fromLoc === toLoc) {
        ElMessage.warning(`第 ${i + 1} 行：同仓移库必须指定不同的调出库位与调入库位`)
        return false
      }
    }
  } else if (toLocEnabled.value) {
    const missingIdx = validItems.findIndex((l) => !normalizeLocationId(l.toLocationId))
    if (missingIdx >= 0) {
      ElMessage.warning(`第 ${missingIdx + 1} 行：调入仓库已启用库位管理，请选择调入库位`)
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
      ElMessage.success('调拨单已更新')
    } else {
      res = await createTransfer(payload)
      ElMessage.success('调拨单已创建')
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
          <el-form-item label="调拨模式" required class="md:col-span-4">
            <el-radio-group v-model="form.transferMode">
              <el-radio-button value="one_step">一步调拨（审核即双边过账）</el-radio-button>
              <el-radio-button value="two_step">两步在途调拨（先调出在途，再调入确认）</el-radio-button>
            </el-radio-group>
          </el-form-item>
          <el-form-item label="调出仓库" required>
            <el-select v-model="form.fromWarehouseId" filterable placeholder="选择调出仓" class="w-full" @change="handleFromWhChange">
              <el-option
                v-for="w in warehouses"
                :key="w.id"
                :label="`${w.whCode} ${w.whName}`"
                :value="w.id"
              />
            </el-select>
          </el-form-item>
          <el-form-item label="调入仓库" required>
            <el-select v-model="form.toWarehouseId" filterable placeholder="选择调入仓" class="w-full" @change="handleToWhChange">
              <el-option
                v-for="w in warehouses"
                :key="w.id"
                :label="`${w.whCode} ${w.whName}`"
                :value="w.id"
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
        <el-tab-pane label="调拨明细" name="items">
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
            <el-table-column v-if="fromLocEnabled || readonly" label="调出库位" width="165">
              <template #default="{ row }">
                <span v-if="readonly">{{ formatLocation(row.fromLocationId) }}</span>
                <el-select
                  v-else
                  v-model="row.fromLocationId"
                  filterable
                  clearable
                  placeholder="自动匹配或指定"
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
            <el-table-column v-if="toLocEnabled || readonly" label="调入库位" width="165">
              <template #default="{ row }">
                <span v-if="readonly">{{ formatLocation(row.toLocationId) }}</span>
                <el-select
                  v-else
                  v-model="row.toLocationId"
                  filterable
                  clearable
                  placeholder="选择调入库位"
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
            <el-table-column label="批次号" width="180">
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
            <el-table-column label="调拨数量" width="110">
              <template #default="{ row }">
                <el-input v-model="row.qty" :disabled="readonly" size="small" />
              </template>
            </el-table-column>
            <el-table-column label="备注" min-width="130">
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
            bill-type="inv_transfer"
            :bill-id="currentDetail.id"
            :bill-no="currentDetail.billNo"
          />
        </el-tab-pane>

        <el-tab-pane v-if="currentDetail" label="操作日志" name="logs">
          <DocLogsPanel
            v-if="activeTab === 'logs'"
            bill-type="inv_transfer"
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
