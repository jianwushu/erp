<script setup lang="ts">
/**
 * 销售退货表单主体（新建 / 编辑共用，专属页面 edit/index.vue 使用）。
 * 通过 defineExpose 暴露 handleSave/isDirty/saving；保存成功后 emit('saved', ret) 由页面返回列表。
 */
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage } from 'element-plus'
import {
  calcDocPricing,
  syncPricesOnTaxModeChange,
  TaxModeSwitch,
  DocAuditInfo,
  DocColumnSelector,
  DocAttachmentsPanel,
  DocTraceGraph,
  DocLogsPanel,
  useColumnConfig,
  useFieldPerm,
  type DocSourceRef,
  type DocTotalItem,
} from '@/erp-kit'
import {
  listItems,
  pickDefaultWarehouse,
  unwrapList,
  type MdmItem,
} from '@/modules/mdm/api'
import BatchSerialInput from '../../../components/BatchSerialInput.vue'
import {
  formatLocationLabel,
  normalizeLocationId,
  toPayloadLocationId,
} from '../../../components/useWarehouseLocations'
import {
  createReturn,
  formatDate,
  formatMoney,
  formatPrice,
  formatQty,
  getReturn,
  listSalOrgOptions,
  RETURN_TYPE_OPTIONS,
  todayStr,
  updateReturn,
  type SalCustomerOption,
  type SalLocationOption,
  type SalReturn,
  type SalWarehouseOption,
} from '../../api'

const props = withDefaults(
  defineProps<{
    /** 空表示新建，否则为编辑/查看的退货单 ID */
    orderId?: string
    /** 是否只读查看模式 */
    readonly?: boolean
  }>(),
  { orderId: '', readonly: false },
)

const emit = defineEmits<{
  (e: 'saved', doc: SalReturn): void
  (e: 'loaded', detail: SalReturn | null): void
  (e: 'loading', v: boolean): void
}>()

const router = useRouter()
const { canViewSalPrice, canViewInvCost } = useFieldPerm()

const loading = ref(false)
const saving = ref(false)

const customers = ref<SalCustomerOption[]>([])
const warehouses = ref<SalWarehouseOption[]>([])
const locations = ref<SalLocationOption[]>([])
const items = ref<MdmItem[]>([])
const itemMap = computed(() => new Map(items.value.map((it) => [it.id, it])))
const warehouseMap = computed(() => new Map(warehouses.value.map((w) => [w.id, w])))
const locationMap = computed(() => new Map(locations.value.map((l) => [l.id, l])))
const currentDetail = ref<SalReturn | null>(null)
const activeTab = ref('items')

function isLocationEnabled(warehouseId?: string | null): boolean {
  if (!warehouseId) return false
  return !!warehouseMap.value.get(warehouseId)?.enableLocation
}

function getWarehouseLocations(warehouseId?: string | null): SalLocationOption[] {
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

function itemLabelOf(itemId?: string): string {
  if (!itemId) return '-'
  const it = itemMap.value.get(itemId)
  return it ? `${it.itemCode} ${it.itemName}` : itemId
}

function itemTrackMode(itemId: string): string {
  return itemMap.value.get(itemId)?.trackMode || ''
}

function toSerialList(raw: unknown): string[] {
  if (Array.isArray(raw)) return raw.map((x) => String(x).trim()).filter(Boolean)
  if (typeof raw === 'string') return raw.split(/[,，;；\n]/).map((s) => s.trim()).filter(Boolean)
  return []
}

// ==================== 明细列筛选配置（表单独立 key） ====================

const {
  columns: lineColumns,
  presets: linePresets,
  visibleKeys: lineVisibleKeys,
  activePresetKey: lineActivePreset,
  isVisible: isColVisible,
  applyPreset: applyLinePreset,
  resetColumns: resetLineColumns,
} = useColumnConfig(
  'sal_return_form_lines',
  [
    { key: 'item', label: '物料编码/名称', group: '核心字段', locked: true },
    { key: 'qty', label: '退货数量', group: '核心字段', locked: true },
    { key: 'batchNo', label: '批次号', group: '执行与交付', defaultVisible: true },
    { key: 'serialNos', label: '序列号', group: '执行与交付', defaultVisible: true },
    { key: 'price', label: '未税单价', group: '价税财务', defaultVisible: true },
    { key: 'priceWithTax', label: '含税单价', group: '价税财务', defaultVisible: true },
    { key: 'taxRate', label: '税率(%)', group: '价税财务', defaultVisible: true },
    { key: 'amountWithTax', label: '含税金额', group: '价税财务', defaultVisible: true },
    { key: 'costUnitPrice', label: '原出库成本价', group: '成本毛利', defaultVisible: true },
    { key: 'costAmount', label: '冲回成本(未税)', group: '成本毛利', defaultVisible: true },
    { key: 'remark', label: '行备注', group: '其他信息', defaultVisible: false },
  ],
  [
    { key: 'all', label: '全部', keys: '*' },
    { key: 'compact', label: '精简', keys: ['item', 'qty', 'priceWithTax', 'amountWithTax'] },
    { key: 'finance', label: '价税财务', keys: ['item', 'qty', 'price', 'priceWithTax', 'taxRate', 'amountWithTax'] },
    { key: 'cost', label: '成本冲回', keys: ['item', 'qty', 'priceWithTax', 'costUnitPrice', 'costAmount'] },
  ],
)

// ==================== 表单状态 ====================

interface FormLine {
  outboundId?: string | null
  outboundItemId?: string | null
  soId?: string | null
  soItemId?: string | null
  itemId: string
  unitId: string
  qty: string
  warehouseId: string
  locationId: string
  batchNo: string
  serialNos: string[]
  serialPoolId?: string | null
  serialCount?: number
  serialPreview?: string[]
  price: string
  priceWithTax: string
  taxRate: string
  costUnitPrice: string
  remark: string
}

const form = reactive({
  billDate: todayStr(),
  customerId: '',
  warehouseId: '',
  returnType: 'good',
  currencyCode: 'CNY',
  exchangeRate: '1',
  taxIncluded: true,
  returnReason: '',
  isQualityIssue: false,
  remark: '',
  items: [] as FormLine[],
})

let initialSnapshot = ''
function snapshot(): string {
  return JSON.stringify(form)
}

const formLocEnabled = computed(() => isLocationEnabled(form.warehouseId))
const formLocations = computed(() => getWarehouseLocations(form.warehouseId))

function handleFormWhChange() {
  const validIds = new Set(getWarehouseLocations(form.warehouseId).map((l) => l.id))
  for (const row of form.items) {
    row.warehouseId = form.warehouseId
    if (row.locationId && !validIds.has(row.locationId)) {
      row.locationId = ''
    }
  }
}

function emptyLine(): FormLine {
  return {
    itemId: '',
    unitId: '',
    qty: '1',
    warehouseId: form.warehouseId,
    locationId: '',
    batchNo: '',
    serialNos: [],
    serialPoolId: null,
    serialCount: 0,
    serialPreview: [],
    price: '0',
    priceWithTax: '0',
    taxRate: '13',
    costUnitPrice: '0',
    remark: '',
  }
}

function resetForCreate() {
  Object.assign(form, {
    billDate: todayStr(),
    customerId: '',
    warehouseId: pickDefaultWarehouse(warehouses.value)?.id || '',
    returnType: 'good',
    currencyCode: 'CNY',
    exchangeRate: '1',
    taxIncluded: true,
    returnReason: '',
    isQualityIssue: false,
    remark: '',
    items: [],
  })
  form.items = [emptyLine()]
  currentDetail.value = null
  emit('loaded', null)
  initialSnapshot = snapshot()
}

async function loadReturn(id: string) {
  loading.value = true
  emit('loading', true)
  try {
    const detail = await getReturn(id)
    currentDetail.value = detail
    emit('loaded', detail)
    Object.assign(form, {
      billDate: formatDate(detail.billDate),
      customerId: detail.customerId,
      warehouseId: detail.warehouseId,
      returnType: detail.returnType || 'good',
      currencyCode: detail.currencyCode || 'CNY',
      exchangeRate: String(detail.exchangeRate || '1'),
      taxIncluded: detail.taxIncluded,
      returnReason: detail.returnReason || '',
      isQualityIssue: detail.isQualityIssue,
      remark: detail.remark || '',
      items: (detail.items || []).map((it) => ({
        outboundId: it.outboundId || null,
        outboundItemId: it.outboundItemId || null,
        soId: it.soId || null,
        soItemId: it.soItemId || null,
        itemId: it.itemId,
        unitId: it.unitId,
        qty: String(it.qty || '1'),
        warehouseId: it.warehouseId || detail.warehouseId,
        locationId: normalizeLocationId(it.locationId),
        batchNo: it.batchNo || '',
        serialNos: toSerialList(it.serialNos),
        serialPoolId: it.serialPoolId || null,
        serialCount: it.serialCount || 0,
        serialPreview: it.serialPreview || [],
        price: String(it.price ?? '0'),
        priceWithTax: String(it.priceWithTax ?? '0'),
        taxRate: String(it.taxRate ?? '13'),
        costUnitPrice: String(it.costUnitPrice ?? '0'),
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
  const orgRes = await listSalOrgOptions().catch(() => ({
    users: [],
    depts: [],
    customers: [],
    taxRates: [],
    currencies: [],
    paymentTerms: [],
    items: [],
    warehouses: [],
    locations: [],
  }))
  customers.value = orgRes?.customers || []
  warehouses.value = orgRes?.warehouses || []
  locations.value = orgRes?.locations || []
  items.value = (orgRes?.items || []) as unknown as MdmItem[]
}

let refsLoaded = false

onMounted(async () => {
  await loadRefs()
  refsLoaded = true
  if (props.orderId) {
    await loadReturn(props.orderId)
  } else {
    resetForCreate()
  }
})

watch(
  () => props.orderId,
  async (id, oldId) => {
    if (!refsLoaded || id === oldId) return
    if (id) {
      await loadReturn(id)
    } else {
      resetForCreate()
    }
  },
)

function onItemChange(line: FormLine) {
  const it = itemMap.value.get(line.itemId)
  if (it) {
    line.unitId = it.baseUnitId
    if (!Number(line.priceWithTax) && it.refSalPrice) line.priceWithTax = String(it.refSalPrice)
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

const sourceRef = computed<DocSourceRef | null>(() => {
  const obNo = currentDetail.value?.outboundBillNo
  if (obNo) {
    return {
      label: '销售出库单',
      billNo: obNo,
      onClick: () => {
        router.push({ path: '/sal/outbound', query: { billNo: obNo } })
      },
    }
  }
  const soNo = currentDetail.value?.orderBillNo
  if (soNo) {
    return {
      label: '销售订单',
      billNo: soNo,
      onClick: () => {
        router.push({ path: '/sal/order', query: { billNo: soNo } })
      },
    }
  }
  return null
})

const totalBarItems = computed<DocTotalItem[]>(() => {
  const arr: DocTotalItem[] = [
    { label: '明细行数', value: form.items.length },
    { label: '退货总数量', value: formatQty(form.items.reduce((a, l) => a + (Number(l.qty) || 0), 0)) },
  ]
  if (canViewSalPrice.value && localPricing.value) {
    arr.push(
      { label: '未税金额', value: `¥${formatMoney(localPricing.value.amount)}` },
      { label: '税额', value: `¥${formatMoney(localPricing.value.taxAmount)}`, muted: true },
      { label: '价税合计(含税)', value: `¥${formatMoney(localPricing.value.amountWithTax)}`, highlight: true },
    )
  }
  return arr
})

async function save(): Promise<SalReturn | null> {
  if (!form.customerId || !form.warehouseId) {
    ElMessage.warning('请选择客户与入库仓库')
    return null
  }
  const validLines = form.items.filter((l) => l.itemId && Number(l.qty) > 0)
  if (!validLines.length) {
    ElMessage.warning('请至少录入一条有效退货明细')
    return null
  }
  for (let i = 0; i < validLines.length; i += 1) {
    const line = validLines[i]
    if (formLocEnabled.value && !normalizeLocationId(line.locationId)) {
      ElMessage.warning(`第 ${i + 1} 行：当前仓库已启用库位管理，请选择退货入库库位`)
      return null
    }
    const mode = itemTrackMode(line.itemId)
    const qty = Number(line.qty)
    if (mode === 'batch' && !String(line.batchNo || '').trim()) {
      ElMessage.warning(`第 ${i + 1} 行物料为批次管理，请填写批次号`)
      return null
    }
    const serialCnt = line.serialPoolId ? (line.serialCount || 0) : line.serialNos.length
    if (mode === 'serial') {
      if (!serialCnt) {
        ElMessage.warning(`第 ${i + 1} 行物料为序列号管理，请录入序列号`)
        return null
      }
      if (serialCnt !== qty) {
        ElMessage.warning(`第 ${i + 1} 行序列号数量（${serialCnt}）与数量（${qty}）不一致`)
        return null
      }
    } else if (serialCnt && serialCnt !== qty) {
      ElMessage.warning(`第 ${i + 1} 行序列号数量（${serialCnt}）与数量（${qty}）不一致`)
      return null
    }
  }
  saving.value = true
  try {
    const payload = {
      billDate: `${form.billDate}T00:00:00Z`,
      customerId: form.customerId,
      warehouseId: form.warehouseId,
      returnType: form.returnType,
      currencyCode: form.currencyCode,
      exchangeRate: form.exchangeRate || '1',
      taxIncluded: form.taxIncluded,
      returnReason: form.returnReason,
      isQualityIssue: form.isQualityIssue,
      remark: form.remark,
      items: validLines.map((l) => ({
        outboundId: l.outboundId || null,
        outboundItemId: l.outboundItemId || null,
        soId: l.soId || null,
        soItemId: l.soItemId || null,
        itemId: l.itemId,
        unitId: l.unitId || undefined,
        qty: l.qty,
        warehouseId: l.warehouseId || form.warehouseId,
        locationId: toPayloadLocationId(l.locationId),
        batchNo: l.batchNo,
        serialNos: l.serialPoolId ? undefined : (l.serialNos.length ? l.serialNos.join(',') : undefined),
        serialPoolId: l.serialPoolId || undefined,
        price: l.price || '0',
        taxRate: l.taxRate || '0',
        priceWithTax: l.priceWithTax || '0',
        costUnitPrice: l.costUnitPrice || '0',
        remark: l.remark,
      })),
    }
    let res: SalReturn
    if (!props.orderId) {
      res = await createReturn(payload)
      ElMessage.success('销售退货单创建成功')
    } else {
      res = await updateReturn(props.orderId, payload)
      ElMessage.success('销售退货单已更新')
    }
    initialSnapshot = snapshot()
    return res
  } finally {
    saving.value = false
  }
}

async function handleSave(): Promise<boolean> {
  const res = await save()
  if (!res) return false
  emit('saved', res)
  return true
}

function isDirty(): boolean {
  if (props.readonly) return false
  return snapshot() !== initialSnapshot
}

defineExpose({ handleSave, isDirty, saving })
</script>

<template>
  <div v-loading="loading" class="space-y-3">
    <div class="rounded-lg border border-gray-200 bg-white px-4 pt-3.5 pb-3">
      <el-form :model="form" label-width="84px" size="small" :disabled="readonly">
        <div class="grid grid-cols-1 gap-x-4 md:grid-cols-4">
          <el-form-item label="客户" required>
            <el-select
              v-model="form.customerId"
              filterable
              :disabled="readonly || Boolean(currentDetail?.outboundId) || form.items.some((l) => Boolean(l.outboundId || l.outboundItemId))"
              placeholder="选择客户"
              style="width: 100%"
            >
              <el-option v-for="c in customers" :key="c.id" :label="`${c.customerCode} ${c.customerName}`" :value="c.id" />
            </el-select>
          </el-form-item>
          <el-form-item label="入库仓库" required>
            <el-select v-model="form.warehouseId" filterable placeholder="选择仓库" style="width: 100%" @change="handleFormWhChange">
              <el-option v-for="w in warehouses" :key="w.id" :label="w.whName" :value="w.id" />
            </el-select>
          </el-form-item>
          <el-form-item label="退货类型">
            <el-select v-model="form.returnType" style="width: 100%">
              <el-option v-for="o in RETURN_TYPE_OPTIONS" :key="o.value" :label="o.label" :value="o.value" />
            </el-select>
          </el-form-item>
          <el-form-item label="退货日期">
            <el-date-picker v-model="form.billDate" type="date" value-format="YYYY-MM-DD" style="width: 100%" />
          </el-form-item>
          <el-form-item label="质量退货">
            <el-switch v-model="form.isQualityIssue" active-text="是" inactive-text="否" />
          </el-form-item>
          <el-form-item label="退货原因">
            <el-input v-model="form.returnReason" placeholder="如：外观不良 / 客户取消订单" />
          </el-form-item>
          <el-form-item label="整单备注" class="md:col-span-2">
            <el-input v-model="form.remark" placeholder="备注说明" />
          </el-form-item>
        </div>
      </el-form>
      <div v-if="sourceRef" class="mt-1.5 border-t border-gray-100 pt-2.5 text-xs text-gray-500">
        源单：
        <el-link v-if="sourceRef.onClick" type="primary" class="text-xs" @click="sourceRef.onClick?.()">
          {{ sourceRef.label }} {{ sourceRef.billNo }}
        </el-link>
        <span v-else class="font-mono text-gray-700">{{ sourceRef.label }} {{ sourceRef.billNo }}</span>
      </div>
    </div>

    <div class="rounded-lg border border-gray-200 bg-white px-4 py-3">
      <el-tabs v-model="activeTab" class="erp-doc-body-tabs">
        <el-tab-pane label="单据明细" name="items">
          <div class="mb-2.5 flex flex-wrap items-center justify-between gap-2">
            <div class="flex flex-wrap items-center gap-2">
              <el-button
                v-if="!readonly && !currentDetail?.outboundId && !form.items.some((l) => Boolean(l.outboundId || l.outboundItemId))"
                size="small"
                type="primary"
                plain
                @click="form.items.push(emptyLine())"
              >
                + 添加明细行
              </el-button>
              <span v-if="!readonly && (currentDetail?.outboundId || form.items.some((l) => Boolean(l.outboundId || l.outboundItemId)))" class="text-xs text-amber-600">
                关联原销售出库单：已锁定客户与明细物料
              </span>
              <span v-else class="text-xs text-gray-500">良品退普通仓 / 不良品退不良仓；审核按原出库成本冲回库存</span>
            </div>
            <div class="flex flex-wrap items-center gap-2">
              <TaxModeSwitch
                v-model="form.taxIncluded"
                :disabled="readonly"
                @change="(_, prev) => syncPricesOnTaxModeChange(form.items, prev, undefined, form.exchangeRate)"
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
                <span v-if="readonly" class="text-sm">{{ itemLabelOf(row.itemId) }}</span>
                <el-select
                  v-else
                  v-model="row.itemId"
                  filterable
                  :disabled="Boolean(row.outboundItemId)"
                  :title="row.outboundItemId ? '关联原销售出库行，禁止更换物料' : undefined"
                  placeholder="选择物料"
                  style="width: 100%"
                  @change="onItemChange(row)"
                >
                  <el-option v-for="it in items" :key="it.id" :label="`${it.itemCode} ${it.itemName}`" :value="it.id" />
                </el-select>
              </template>
            </el-table-column>
            <el-table-column v-if="formLocEnabled || readonly" label="库位" width="165">
              <template #default="{ row }">
                <span v-if="readonly">{{ formatLocation(row.locationId) }}</span>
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
                    v-for="loc in formLocations"
                    :key="loc.id"
                    :label="formatLocationLabel(loc)"
                    :value="loc.id"
                  />
                </el-select>
              </template>
            </el-table-column>
            <el-table-column label="退货数量" width="100" align="right">
              <template #default="{ row }">
                <span v-if="readonly" class="tabular-nums font-medium">{{ formatQty(row.qty) }}</span>
                <el-input v-else v-model="row.qty" size="small" />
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
                  direction="in"
                  :disabled="readonly"
                />
              </template>
            </el-table-column>
            <el-table-column v-if="isColVisible('serialNos')" label="序列号" min-width="240">
              <template #default="{ row, $index }">
                <BatchSerialInput
                  field="serial"
                  pool-mode
                  v-model="row.serialNos"
                  v-model:pool-id="row.serialPoolId"
                  v-model:serial-count="row.serialCount"
                  v-model:serial-preview="row.serialPreview"
                  :item-id="row.itemId"
                  :warehouse-id="row.warehouseId || form.warehouseId"
                  :track-mode="itemTrackMode(row.itemId)"
                  :qty="row.qty"
                  direction="in"
                  :exclude-pool-ids="form.items.filter((_, i) => i !== $index).map((l) => l.serialPoolId)"
                  :exclude-serial-nos="form.items.filter((_, i) => i !== $index).flatMap((l) => l.serialNos || [])"
                  :disabled="readonly"
                />
              </template>
            </el-table-column>
            <el-table-column v-if="canViewSalPrice && isColVisible('price')" label="未税单价" width="115" align="right">
              <template #default="{ row, $index }">
                <el-input v-if="!readonly && !form.taxIncluded" v-model="row.price" size="small" />
                <span v-else class="tabular-nums">{{ formatPrice(localPricing?.lines[$index]?.price ?? row.price) }}</span>
              </template>
            </el-table-column>
            <el-table-column v-if="canViewSalPrice && isColVisible('priceWithTax')" label="含税单价" width="115" align="right">
              <template #default="{ row, $index }">
                <el-input v-if="!readonly && form.taxIncluded" v-model="row.priceWithTax" size="small" />
                <span v-else class="tabular-nums">{{ formatPrice(localPricing?.lines[$index]?.priceWithTax ?? row.priceWithTax) }}</span>
              </template>
            </el-table-column>
            <el-table-column v-if="isColVisible('taxRate')" label="税率%" width="80" align="right">
              <template #default="{ row }">
                <span v-if="readonly" class="tabular-nums">{{ row.taxRate }}%</span>
                <el-input v-else v-model="row.taxRate" size="small" />
              </template>
            </el-table-column>
            <el-table-column v-if="canViewSalPrice" label="未税金额" width="110" align="right">
              <template #default="{ $index }"><span class="tabular-nums">{{ formatMoney(localPricing?.lines[$index]?.amount) }}</span></template>
            </el-table-column>
            <el-table-column v-if="canViewSalPrice" label="税额" width="95" align="right">
              <template #default="{ $index }"><span class="tabular-nums text-gray-500">{{ formatMoney(localPricing?.lines[$index]?.taxAmount) }}</span></template>
            </el-table-column>
            <el-table-column v-if="canViewSalPrice && isColVisible('amountWithTax')" label="含税金额" width="115" align="right">
              <template #default="{ $index }"><span class="font-medium tabular-nums">{{ formatMoney(localPricing?.lines[$index]?.amountWithTax) }}</span></template>
            </el-table-column>
            <el-table-column v-if="canViewInvCost && isColVisible('costUnitPrice')" label="原出库成本价(未税)" width="138" align="right">
              <template #default="{ row }">
                <span class="tabular-nums text-amber-700">{{ formatPrice(row.costUnitPrice) }}</span>
              </template>
            </el-table-column>
            <el-table-column v-if="canViewInvCost && isColVisible('costAmount')" label="冲回成本(未税)" width="115" align="right">
              <template #default="{ $index }">
                <span class="tabular-nums">{{ formatMoney(currentDetail?.items?.[$index]?.costAmount ?? 0) }}</span>
              </template>
            </el-table-column>
            <el-table-column v-if="isColVisible('remark')" label="行备注" min-width="130">
              <template #default="{ row }">
                <span v-if="readonly">{{ row.remark || '-' }}</span>
                <el-input v-else v-model="row.remark" size="small" />
              </template>
            </el-table-column>
            <el-table-column v-if="!readonly" label="" width="55" align="center" fixed="right">
              <template #default="{ $index }">
                <el-button link type="danger" :disabled="form.items.length <= 1" @click="form.items.splice($index, 1)">删</el-button>
              </template>
            </el-table-column>
          </el-table>

          <div class="mt-3 flex flex-wrap items-center justify-between gap-4 rounded-md border border-slate-200/80 bg-slate-50 px-4 py-2.5 text-sm">
            <div class="text-xs text-gray-500">明细合计</div>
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
          <DocAuditInfo v-if="currentDetail" :doc="currentDetail" />
        </el-tab-pane>
        <el-tab-pane v-if="currentDetail" label="凭证附件" name="attachments">
          <DocAttachmentsPanel
            v-if="activeTab === 'attachments'"
            bill-type="sal_return"
            :bill-id="currentDetail.id"
            :bill-no="currentDetail.billNo"
            :readonly="readonly"
          />
        </el-tab-pane>
        <el-tab-pane v-if="currentDetail" label="关联追溯" name="trace">
          <DocTraceGraph v-if="activeTab === 'trace'" bill-type="sal_return" :bill-id="currentDetail.id" embedded />
        </el-tab-pane>
        <el-tab-pane v-if="currentDetail" label="操作日志" name="logs">
          <DocLogsPanel v-if="activeTab === 'logs'" bill-type="sal_return" :bill-id="currentDetail.id" />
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
