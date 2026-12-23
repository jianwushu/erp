<script setup lang="ts">
/**
 * 采购退料单表单主体（新建 / 编辑 / 查看共用，供 edit/index.vue 挂载）。
 * 通过 defineExpose 暴露 handleSave / isDirty / saving。
 */
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage } from 'element-plus'
import {
  calcDocPricing,
  DocAttachmentsPanel,
  DocAuditInfo,
  DocColumnSelector,
  DocLogsPanel,
  DocTraceGraph,
  ERP_FIELD_PERMS,
  syncPricesOnTaxModeChange,
  TaxModeSwitch,
  useColumnConfig,
  useFieldPerm,
  type DocSourceRef,
  type DocTotalItem,
} from '@/erp-kit'
import { pickDefaultWarehouse } from '@/modules/mdm/api'
import BatchSerialInput from '../../../components/BatchSerialInput.vue'
import {
  formatLocationLabel,
  normalizeLocationId,
  toPayloadLocationId,
  useWarehouseLocations,
} from '../../../components/useWarehouseLocations'
import {
  createReturn,
  formatDate,
  formatMoney,
  formatPrice,
  formatQty,
  getReturn,
  listPurOrgOptions,
  todayStr,
  updateReturn,
  type PurItemOption,
  type PurReturn,
  type PurSupplierOption,
  type PurWarehouseOption,
} from '../../api'

const props = withDefaults(
  defineProps<{
    docId?: string
    readonly?: boolean
  }>(),
  { docId: '', readonly: false },
)

const emit = defineEmits<{
  (e: 'saved', doc: PurReturn): void
  (e: 'loaded', doc: PurReturn | null): void
  (e: 'loading', v: boolean): void
}>()

const router = useRouter()
const { canViewPurPrice } = useFieldPerm()

const loading = ref(false)
const saving = ref(false)
const refsLoaded = ref(false)
const activeTab = ref('items')

const suppliers = ref<PurSupplierOption[]>([])
const warehouses = ref<PurWarehouseOption[]>([])
const items = ref<PurItemOption[]>([])
const currentDoc = ref<PurReturn | null>(null)

const {
  locations,
  isLocationEnabled,
  getWarehouseLocations,
  formatLocation,
} = useWarehouseLocations(warehouses)

const itemMap = computed(() => {
  const m = new Map<string, PurItemOption>()
  for (const it of items.value) m.set(it.id, it)
  return m
})

function itemTrackMode(itemId: string): string {
  return itemMap.value.get(itemId)?.trackMode || ''
}

function toSerialList(raw: unknown): string[] {
  if (Array.isArray(raw)) return raw.map((x) => String(x).trim()).filter(Boolean)
  if (typeof raw === 'string') return raw.split(/[,，;；\n]/).map((s) => s.trim()).filter(Boolean)
  return []
}

function warehouseNameOf(whId?: string): string {
  if (!whId) return '-'
  return warehouses.value.find((w) => w.id === whId)?.whName || '-'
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
  'pur_return_lines',
  [
    { key: 'item', label: '物料编码/名称', group: '核心字段', locked: true },
    { key: 'qty', label: '退料数量', group: '核心字段', locked: true },
    { key: 'batchNo', label: '批次号', group: '仓储信息', defaultVisible: true },
    { key: 'serialNos', label: '序列号', group: '仓储信息', defaultVisible: true },
    { key: 'price', label: '未税单价', group: '价税财务', defaultVisible: true, perm: ERP_FIELD_PERMS.PUR_PRICE },
    { key: 'priceWithTax', label: '含税单价', group: '价税财务', defaultVisible: true, perm: ERP_FIELD_PERMS.PUR_PRICE },
    { key: 'taxRate', label: '税率(%)', group: '价税财务', defaultVisible: true, perm: ERP_FIELD_PERMS.PUR_PRICE },
    { key: 'amount', label: '未税金额', group: '价税财务', defaultVisible: true, perm: ERP_FIELD_PERMS.PUR_PRICE },
    { key: 'taxAmount', label: '税额', group: '价税财务', defaultVisible: true, perm: ERP_FIELD_PERMS.PUR_PRICE },
    { key: 'amountWithTax', label: '含税金额', group: '价税财务', defaultVisible: true, perm: ERP_FIELD_PERMS.PUR_PRICE },
    { key: 'remark', label: '行备注', group: '其他信息', defaultVisible: false },
  ],
  [
    { key: 'all', label: '全部', keys: '*' },
    { key: 'compact', label: '精简', keys: ['item', 'qty', 'batchNo', 'serialNos', 'amountWithTax'] },
    { key: 'finance', label: '价税财务', keys: ['item', 'qty', 'price', 'priceWithTax', 'taxRate', 'amount', 'taxAmount', 'amountWithTax'] },
  ],
)

// ==================== 表单状态 ====================

interface ReturnFormLine {
  receiptId?: string | null
  receiptItemId?: string | null
  poId?: string | null
  poItemId?: string | null
  itemId: string
  unitId: string
  warehouseId: string
  locationId: string
  qty: string
  batchNo: string
  serialNos: string[]
  serialPoolId: string | null
  serialCount: number
  serialPreview: string[]
  price: string
  taxRate: string
  priceWithTax: string
  remark: string
}

const form = reactive({
  billDate: todayStr(),
  supplierId: '',
  warehouseId: '',
  currencyCode: 'CNY',
  exchangeRate: '1',
  taxIncluded: true,
  returnReason: '',
  isQualityIssue: false,
  remark: '',
  items: [] as ReturnFormLine[],
})

let initialSnapshot = ''

function snapshot(): string {
  return JSON.stringify(form)
}

const anyLineLocEnabled = computed(() => form.items.some((r) => isLocationEnabled(r.warehouseId)))

function handleFormWhChange() {
  if (!form.warehouseId) return
  for (const row of form.items) {
    if (!row.warehouseId) {
      row.warehouseId = form.warehouseId
    }
  }
}

function handleLineWhChange(row: ReturnFormLine) {
  const validIds = new Set(getWarehouseLocations(row.warehouseId, false).map((l) => l.id))
  if (row.locationId && !validIds.has(row.locationId)) {
    row.locationId = ''
  }
}

function applyDefaultWhToAllLines() {
  if (!form.warehouseId) return
  for (const row of form.items) {
    if (row.warehouseId !== form.warehouseId) {
      row.warehouseId = form.warehouseId
      handleLineWhChange(row)
    }
  }
  ElMessage.success('已将默认退料仓应用到全部明细行')
}

function emptyLine(): ReturnFormLine {
  return {
    itemId: '',
    unitId: '',
    warehouseId: form.warehouseId || '',
    locationId: '',
    qty: '1',
    batchNo: '',
    serialNos: [],
    serialPoolId: null,
    serialCount: 0,
    serialPreview: [],
    price: '0',
    taxRate: '13',
    priceWithTax: '0',
    remark: '',
  }
}

function resetForCreate() {
  currentDoc.value = null
  activeTab.value = 'items'
  emit('loaded', null)
  Object.assign(form, {
    billDate: todayStr(),
    supplierId: '',
    warehouseId: pickDefaultWarehouse(warehouses.value)?.id || '',
    currencyCode: 'CNY',
    exchangeRate: '1',
    taxIncluded: true,
    returnReason: '',
    isQualityIssue: false,
    remark: '',
    items: [emptyLine()],
  })
  initialSnapshot = snapshot()
}

async function loadDoc(id: string) {
  loading.value = true
  emit('loading', true)
  try {
    const detail = await getReturn(id)
    currentDoc.value = detail
    emit('loaded', detail)
    Object.assign(form, {
      billDate: formatDate(detail.billDate),
      supplierId: detail.supplierId,
      warehouseId: detail.warehouseId,
      currencyCode: detail.currencyCode || 'CNY',
      exchangeRate: String(detail.exchangeRate || '1'),
      taxIncluded: detail.taxIncluded,
      returnReason: detail.returnReason || '',
      isQualityIssue: detail.isQualityIssue,
      remark: detail.remark || '',
      items: (detail.items || []).map((it) => ({
        receiptId: it.receiptId,
        receiptItemId: it.receiptItemId,
        poId: it.poId,
        poItemId: it.poItemId,
        itemId: it.itemId,
        unitId: it.unitId || '',
        warehouseId: it.warehouseId || detail.warehouseId || '',
        locationId: normalizeLocationId(it.locationId),
        qty: String(it.qty || '1'),
        batchNo: it.batchNo || '',
        serialNos: toSerialList(it.serialNos),
        serialPoolId: it.serialPoolId || null,
        serialCount: Number(it.serialCount ?? toSerialList(it.serialNos).length),
        serialPreview: it.serialPreview || toSerialList(it.serialNos).slice(0, 3),
        price: String(it.price ?? '0'),
        taxRate: String(it.taxRate ?? '13'),
        priceWithTax: String(it.priceWithTax ?? '0'),
        remark: it.remark || '',
      })),
    })
    if (!form.items.length) form.items.push(emptyLine())
    initialSnapshot = snapshot()
  } finally {
    loading.value = false
    emit('loading', false)
  }
}

async function loadRefs() {
  const orgRes = await listPurOrgOptions().catch(() => ({
    suppliers: [],
    warehouses: [],
    locations: [],
    items: [],
  }))
  suppliers.value = orgRes?.suppliers || []
  warehouses.value = orgRes?.warehouses || []
  locations.value = orgRes?.locations || []
  items.value = orgRes?.items || []
  refsLoaded.value = true
}

onMounted(async () => {
  await loadRefs()
  if (props.docId) {
    await loadDoc(props.docId)
  } else {
    resetForCreate()
  }
})

watch(
  () => props.docId,
  async (newId, oldId) => {
    if (!refsLoaded.value || newId === oldId) return
    if (newId) {
      await loadDoc(newId)
    } else {
      resetForCreate()
    }
  },
)

function onItemChange(line: ReturnFormLine) {
  const info = itemMap.value.get(line.itemId)
  if (!info) return
  line.unitId = info.baseUnitId || ''
  // 策略 A：物料默认仓优先于表头默认仓
  const nextWh = info.defaultWhId || form.warehouseId || line.warehouseId || ''
  if (nextWh && nextWh !== line.warehouseId) {
    line.warehouseId = nextWh
    handleLineWhChange(line)
  }
}

const localPricing = computed(() => {
  try {
    return calcDocPricing({
      taxIncluded: form.taxIncluded,
      exchangeRate: form.exchangeRate || '1',
      lines: form.items.map((l) => ({
        qty: l.qty || '0',
        price: l.price || '0',
        priceWithTax: l.priceWithTax || '0',
        taxRate: l.taxRate || '0',
        discountRate: '0',
      })),
    })
  } catch {
    return null
  }
})

const totalQty = computed(() => form.items.reduce((acc, l) => acc + (Number(l.qty) || 0), 0))

const sourceRef = computed<DocSourceRef | null>(() => {
  const recNo = currentDoc.value?.receiptBillNo
  if (recNo) {
    return {
      label: '采购入库单',
      billNo: recNo,
      onClick: () => {
        router.push({ path: '/pur/receipt', query: { billNo: recNo } })
      },
    }
  }
  const poNo = currentDoc.value?.orderBillNo
  if (poNo) {
    return {
      label: '采购订单',
      billNo: poNo,
      onClick: () => {
        router.push({ path: '/pur/order', query: { billNo: poNo } })
      },
    }
  }
  return null
})

const totalBarItems = computed<DocTotalItem[]>(() => {
  const arr: DocTotalItem[] = [
    { label: '明细行数', value: form.items.length },
    { label: '退料总量', value: formatQty(totalQty.value) },
  ]
  if (canViewPurPrice.value && localPricing.value) {
    arr.push(
      { label: '未税金额', value: `¥${formatMoney(localPricing.value.amount)}` },
      { label: '税额', value: `¥${formatMoney(localPricing.value.taxAmount)}`, muted: true },
      { label: '退料价税合计', value: `¥${formatMoney(localPricing.value.amountWithTax)}`, highlight: true },
    )
  }
  return arr
})

async function handleSave(): Promise<boolean> {
  if (!form.supplierId && !currentDoc.value?.receiptId) {
    ElMessage.warning('请选择供应商')
    return false
  }
  const validLines = form.items.filter((l) => l.itemId && Number(l.qty) > 0)
  if (!validLines.length) {
    ElMessage.warning('请至少录入一条有效退料明细')
    return false
  }
  for (let i = 0; i < validLines.length; i += 1) {
    const line = validLines[i]
    if (!line.warehouseId) {
      ElMessage.warning(`第 ${i + 1} 行：请选择退料仓库`)
      return false
    }
    const mode = itemTrackMode(line.itemId)
    const qty = Number(line.qty)
    const serialCnt = line.serialPoolId ? line.serialCount : line.serialNos.length
    if (mode === 'batch' && !String(line.batchNo || '').trim()) {
      ElMessage.warning(`第 ${i + 1} 行物料为批次管理，请填写批次号`)
      return false
    }
    if (mode === 'serial') {
      if (!serialCnt) {
        ElMessage.warning(`第 ${i + 1} 行物料为序列号管理，请录入序列号`)
        return false
      }
      if (serialCnt !== qty) {
        ElMessage.warning(`第 ${i + 1} 行序列号数量（${serialCnt}）与数量（${qty}）不一致`)
        return false
      }
    } else if (serialCnt && serialCnt !== qty) {
      ElMessage.warning(`第 ${i + 1} 行序列号数量（${serialCnt}）与数量（${qty}）不一致`)
      return false
    }
  }
  saving.value = true
  try {
    const payload = {
      billDate: `${form.billDate}T00:00:00Z`,
      supplierId: form.supplierId || null,
      warehouseId: form.warehouseId || validLines[0].warehouseId,
      currencyCode: form.currencyCode,
      exchangeRate: form.exchangeRate || '1',
      taxIncluded: form.taxIncluded,
      returnReason: form.returnReason,
      isQualityIssue: form.isQualityIssue,
      remark: form.remark,
      items: validLines.map((l) => ({
        receiptId: l.receiptId || null,
        receiptItemId: l.receiptItemId || null,
        poId: l.poId || null,
        poItemId: l.poItemId || null,
        itemId: l.itemId,
        unitId: l.unitId || undefined,
        warehouseId: l.warehouseId,
        locationId: toPayloadLocationId(l.locationId),
        qty: l.qty,
        batchNo: l.batchNo,
        serialPoolId: l.serialPoolId || null,
        serialNos: !l.serialPoolId && l.serialNos.length ? l.serialNos : undefined,
        price: l.price || '0',
        taxRate: l.taxRate || '0',
        priceWithTax: l.priceWithTax || '0',
        remark: l.remark,
      })),
    }
    let res: PurReturn
    if (!props.docId) {
      res = await createReturn(payload)
      ElMessage.success('采购退料单创建成功')
    } else {
      res = await updateReturn(props.docId, payload)
      ElMessage.success('采购退料单已更新')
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

defineExpose({ handleSave, isDirty, saving })
</script>

<template>
  <div v-loading="loading" class="space-y-3">
    <!-- 表头卡片 -->
    <div class="rounded-lg border border-gray-200 bg-white px-4 pt-3.5 pb-3">
      <el-form :model="form" label-width="84px" size="small" :disabled="readonly">
        <div class="grid grid-cols-1 gap-x-4 md:grid-cols-4">
          <el-form-item label="供应商" :required="!currentDoc?.receiptId">
            <el-select
              v-model="form.supplierId"
              filterable
              :disabled="readonly || Boolean(currentDoc?.receiptId) || form.items.some((l) => Boolean(l.receiptId || l.receiptItemId))"
              :clearable="Boolean(currentDoc?.receiptId) && !form.items.some((l) => Boolean(l.receiptItemId))"
              placeholder="零散入库退料可为空"
              style="width: 100%"
            >
              <el-option v-for="s in suppliers" :key="s.id" :label="`${s.supplierCode} ${s.supplierName}`" :value="s.id" />
            </el-select>
          </el-form-item>
          <el-form-item label="默认退料仓">
            <div class="flex w-full items-center gap-1">
              <el-select v-model="form.warehouseId" filterable clearable placeholder="可选，作空行兜底" style="flex: 1" @change="handleFormWhChange">
                <el-option v-for="w in warehouses" :key="w.id" :label="w.whName" :value="w.id" />
              </el-select>
              <el-button
                v-if="!readonly && form.warehouseId && form.items.length"
                link
                type="primary"
                size="small"
                @click="applyDefaultWhToAllLines"
              >
                应用全行
              </el-button>
            </div>
          </el-form-item>
          <el-form-item label="退料日期">
            <el-date-picker v-model="form.billDate" type="date" value-format="YYYY-MM-DD" style="width: 100%" />
          </el-form-item>
          <el-form-item label="退料原因">
            <el-input v-model="form.returnReason" placeholder="退料原因" />
          </el-form-item>
          <el-form-item label="质量问题退货">
            <el-switch v-model="form.isQualityIssue" active-text="是" inactive-text="否" />
          </el-form-item>
          <el-form-item label="整单备注" class="md:col-span-3">
            <el-input v-model="form.remark" placeholder="整单备注" />
          </el-form-item>
        </div>
      </el-form>
      <div v-if="sourceRef" class="mt-1.5 border-t border-gray-100 pt-2.5 text-xs text-gray-500">
        源单：
        <el-link type="primary" class="!text-xs font-mono" @click="sourceRef.onClick?.()">
          {{ sourceRef.label }} {{ sourceRef.billNo }}
        </el-link>
      </div>
    </div>

    <!-- 表体页签区 -->
    <div class="rounded-lg border border-gray-200 bg-white px-4 py-3">
      <el-tabs v-model="activeTab" class="erp-doc-body-tabs">
        <el-tab-pane label="退料明细" name="items">
          <div class="mb-2.5 flex flex-wrap items-center justify-between gap-2">
            <div class="flex flex-wrap items-center gap-2">
              <el-button
                v-if="!readonly && !currentDoc?.receiptId && !form.items.some((l) => Boolean(l.receiptId || l.receiptItemId))"
                size="small"
                type="primary"
                plain
                @click="form.items.push(emptyLine())"
              >
                + 添加明细行
              </el-button>
              <span v-if="!readonly && (currentDoc?.receiptId || form.items.some((l) => Boolean(l.receiptId || l.receiptItemId)))" class="text-xs text-amber-600">
                关联原采购入库单：已锁定供应商与明细物料
              </span>
              <span v-else class="text-xs text-gray-500">审核出库后自动扣减对应仓库存并反写上游入库/订单</span>
            </div>
            <div class="flex flex-wrap items-center gap-2">
              <TaxModeSwitch
                v-model="form.taxIncluded"
                :perm="ERP_FIELD_PERMS.PUR_PRICE"
                :disabled="readonly"
                @change="(_, prev) => syncPricesOnTaxModeChange(form.items, prev)"
              />
              <DocColumnSelector
                v-model="lineVisibleKeys"
                :columns="lineColumns"
                :presets="linePresets"
                :active-preset="lineActivePreset"
                @apply-preset="applyLinePreset"
                @reset="resetLineColumns"
              />
            </div>
          </div>

          <el-table :data="form.items" border stripe size="small">
            <el-table-column type="index" label="#" width="45" align="center" />
            <el-table-column label="物料" min-width="200">
              <template #default="{ row }">
                <el-select
                  v-model="row.itemId"
                  filterable
                  :disabled="readonly || Boolean(row.receiptItemId)"
                  :title="row.receiptItemId ? '关联原采购入库行，禁止更换物料' : undefined"
                  style="width: 100%"
                  @change="onItemChange(row)"
                >
                  <el-option v-for="it in items" :key="it.id" :label="`${it.itemCode} ${it.itemName}`" :value="it.id" />
                </el-select>
              </template>
            </el-table-column>
            <el-table-column label="退料仓库" width="150">
              <template #default="{ row }">
                <span v-if="readonly">{{ warehouseNameOf(row.warehouseId) }}</span>
                <el-select
                  v-else
                  v-model="row.warehouseId"
                  filterable
                  placeholder="选择仓库"
                  size="small"
                  style="width: 100%"
                  @change="handleLineWhChange(row)"
                >
                  <el-option v-for="w in warehouses" :key="w.id" :label="w.whName" :value="w.id" />
                </el-select>
              </template>
            </el-table-column>
            <el-table-column v-if="anyLineLocEnabled || readonly" label="库位" width="165">
              <template #default="{ row }">
                <span v-if="readonly">{{ formatLocation(row.locationId) }}</span>
                <el-select
                  v-else-if="isLocationEnabled(row.warehouseId)"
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
                <span v-else class="text-xs text-gray-400">-</span>
              </template>
            </el-table-column>
            <el-table-column label="退料数量" width="100" align="right">
              <template #default="{ row }">
                <el-input v-if="!readonly" v-model="row.qty" size="small" />
                <span v-else class="tabular-nums font-medium">{{ formatQty(row.qty) }}</span>
              </template>
            </el-table-column>
            <el-table-column v-if="isColVisible('batchNo')" label="批次号" width="180">
              <template #default="{ row }">
                <BatchSerialInput
                  field="batch"
                  v-model="row.batchNo"
                  :item-id="row.itemId"
                  :warehouse-id="row.warehouseId || form.warehouseId"
                  :track-mode="itemTrackMode(row.itemId)"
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
                  :warehouse-id="row.warehouseId || form.warehouseId"
                  :track-mode="itemTrackMode(row.itemId)"
                  :qty="row.qty"
                  direction="out"
                  :exclude-pool-ids="form.items.filter((_, i) => i !== $index).map((l) => l.serialPoolId)"
                  :exclude-serial-nos="form.items.filter((_, i) => i !== $index).flatMap((l) => l.serialNos || [])"
                  :disabled="readonly"
                />
              </template>
            </el-table-column>
            <el-table-column v-if="canViewPurPrice && isColVisible('price')" label="未税单价" width="115" align="right">
              <template #default="{ row, $index }">
                <el-input v-if="!readonly && !form.taxIncluded" v-model="row.price" size="small" />
                <span v-else class="tabular-nums text-gray-600">
                  {{ formatPrice(localPricing?.lines[$index]?.price ?? row.price) }}
                </span>
              </template>
            </el-table-column>
            <el-table-column v-if="canViewPurPrice && isColVisible('priceWithTax')" label="含税单价" width="115" align="right">
              <template #default="{ row, $index }">
                <el-input v-if="!readonly && form.taxIncluded" v-model="row.priceWithTax" size="small" />
                <span v-else class="tabular-nums text-gray-600">
                  {{ formatPrice(localPricing?.lines[$index]?.priceWithTax ?? row.priceWithTax) }}
                </span>
              </template>
            </el-table-column>
            <el-table-column v-if="isColVisible('taxRate')" label="税率%" width="80" align="right">
              <template #default="{ row }">
                <el-input v-if="!readonly" v-model="row.taxRate" size="small" />
                <span v-else class="tabular-nums">{{ row.taxRate }}%</span>
              </template>
            </el-table-column>
            <el-table-column v-if="canViewPurPrice && isColVisible('amount')" label="未税金额" width="105" align="right">
              <template #default="{ $index }"><span class="tabular-nums">{{ formatMoney(localPricing?.lines[$index]?.amount) }}</span></template>
            </el-table-column>
            <el-table-column v-if="canViewPurPrice && isColVisible('taxAmount')" label="税额" width="90" align="right">
              <template #default="{ $index }"><span class="tabular-nums text-gray-500">{{ formatMoney(localPricing?.lines[$index]?.taxAmount) }}</span></template>
            </el-table-column>
            <el-table-column v-if="canViewPurPrice && isColVisible('amountWithTax')" label="含税金额" width="110" align="right">
              <template #default="{ $index }"><span class="font-medium tabular-nums">{{ formatMoney(localPricing?.lines[$index]?.amountWithTax) }}</span></template>
            </el-table-column>
            <el-table-column v-if="isColVisible('remark')" label="行备注" min-width="110">
              <template #default="{ row }">
                <el-input v-if="!readonly" v-model="row.remark" size="small" />
                <span v-else>{{ row.remark || '-' }}</span>
              </template>
            </el-table-column>
            <el-table-column v-if="!readonly" label="" width="55" align="center" fixed="right">
              <template #default="{ $index }">
                <el-button link type="danger" :disabled="form.items.length <= 1" @click="form.items.splice($index, 1)">删</el-button>
              </template>
            </el-table-column>
          </el-table>

          <div class="mt-3 flex flex-wrap items-center justify-end gap-6 rounded-md border border-slate-200/80 bg-slate-50 px-4 py-2.5 text-sm">
            <div
              v-for="(item, idx) in totalBarItems"
              :key="idx"
              :class="item.highlight ? 'text-base text-blue-700' : item.muted ? 'text-gray-500' : 'text-gray-700'"
            >
              <span>{{ item.label }}：</span>
              <span class="tabular-nums" :class="item.highlight ? 'font-bold' : 'font-semibold'">{{ item.value }}</span>
            </div>
          </div>
        </el-tab-pane>

        <el-tab-pane v-if="currentDoc" label="凭证附件" name="attachments">
          <DocAttachmentsPanel
            v-if="activeTab === 'attachments'"
            bill-type="pur_return"
            :bill-id="currentDoc.id"
            :bill-no="currentDoc.billNo"
          />
        </el-tab-pane>

        <el-tab-pane v-if="currentDoc" label="关联追溯" name="trace">
          <DocTraceGraph v-if="activeTab === 'trace'" bill-type="pur_return" :bill-id="currentDoc.id" embedded />
        </el-tab-pane>

        <el-tab-pane v-if="currentDoc" label="操作日志" name="logs">
          <DocLogsPanel v-if="activeTab === 'logs'" bill-type="pur_return" :bill-id="currentDoc.id" />
        </el-tab-pane>
      </el-tabs>

      <DocAuditInfo v-if="currentDoc" :doc="currentDoc" />
    </div>
  </div>
</template>

<style scoped>
.erp-doc-body-tabs :deep(.el-tabs__header) {
  margin-bottom: 12px;
}
</style>
