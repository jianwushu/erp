<script setup lang="ts">
/**
 * 采购入库单表单主体（新建 / 编辑 / 查看共用，风格 A+ 双卡布局）。
 * 通过 defineExpose 暴露 handleSave / isDirty / reload / saving。
 */
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { ElMessage } from 'element-plus'
import { CopyDocument, Delete, Plus } from '@element-plus/icons-vue'
import {
  calcDocPricing,
  DocBodyCard,
  DocColumnSelector,
  DocHeaderCard,
  DocKvField,
  ERP_FIELD_PERMS,
  syncPricesOnTaxModeChange,
  TaxModeSwitch,
  useColumnConfig,
  useFieldPerm,
} from '@/erp-kit'
import { pickDefaultWarehouse } from '@/modules/mdm/api'
import BatchSerialInput from '../../../components/BatchSerialInput.vue'
import {
  formatLocationLabel,
  normalizeLocationId,
  toPayloadLocationId,
  useWarehouseLocations,
} from '../../../composables/useWarehouseLocations'
import {
  createReceipt,
  formatDate,
  formatMoney,
  formatPrice,
  formatQty,
  getReceipt,
  listPurOrgOptions,
  metaOf,
  platformTypeLabel,
  SOURCE_CHANNEL_OPTIONS,
  todayStr,
  updateReceipt,
  type PurItemOption,
  type PurReceipt,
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
  (e: 'saved', doc: PurReceipt): void
  (e: 'loaded', doc: PurReceipt | null): void
  (e: 'loading', v: boolean): void
  (e: 'dirtyChange', dirty: boolean): void
}>()

const { canViewPurPrice, canViewInvCost } = useFieldPerm()

const loading = ref(false)
const saving = ref(false)
const refsLoaded = ref(false)
const activeTab = ref('items')

const suppliers = ref<PurSupplierOption[]>([])
const warehouses = ref<PurWarehouseOption[]>([])
const items = ref<PurItemOption[]>([])
const currentDoc = ref<PurReceipt | null>(null)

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

const supplierMap = computed(() => {
  const m = new Map<string, PurSupplierOption>()
  for (const s of suppliers.value) m.set(s.id, s)
  return m
})

function itemTrackMode(itemId: string): string {
  return itemMap.value.get(itemId)?.trackMode || ''
}

function isBatchDuplicate(row: ReceiptFormLine, idx: number): boolean {
  const bno = String(row.batchNo || '').trim()
  if (!bno || !row.itemId) return false
  return form.items.some((other, i) => i !== idx && other.itemId === row.itemId && String(other.batchNo || '').trim() === bno)
}

function toSerialList(raw: unknown): string[] {
  if (Array.isArray(raw)) return raw.map((x) => String(x).trim()).filter(Boolean)
  if (typeof raw === 'string') return raw.split(/[,，;；\n]/).map((s) => s.trim()).filter(Boolean)
  return []
}

function warehouseNameOf(whId?: string): string {
  if (!whId) return '—'
  return warehouses.value.find((w) => w.id === whId)?.whName || '—'
}

// ==================== 明细列设置 ====================
const {
  columns: lineColumns,
  visibleKeys: lineVisibleKeys,
  isVisible: isColVisible,
  resetColumns: resetLineColumns,
} = useColumnConfig('pur_receipt_lines_v2', [
  { key: 'item', label: '物料', group: '核心字段', locked: true },
  { key: 'qty', label: '实收数量', group: '核心字段', locked: true },
  { key: 'batchNo', label: '批次号', group: '仓储与追溯', defaultVisible: true },
  { key: 'expiryDate', label: '有效期至', group: '仓储与追溯', defaultVisible: true },
  { key: 'serialNos', label: '序列号', group: '仓储与追溯', defaultVisible: true },
  { key: 'price', label: '未税单价', group: '价税成本', defaultVisible: true, perm: ERP_FIELD_PERMS.PUR_PRICE },
  { key: 'priceWithTax', label: '含税单价', group: '价税成本', defaultVisible: true, perm: ERP_FIELD_PERMS.PUR_PRICE },
  { key: 'taxRate', label: '税率', group: '价税成本', defaultVisible: true, perm: ERP_FIELD_PERMS.PUR_PRICE },
  { key: 'amount', label: '未税金额', group: '价税成本', defaultVisible: false, perm: ERP_FIELD_PERMS.PUR_PRICE },
  { key: 'taxAmount', label: '税额', group: '价税成本', defaultVisible: false, perm: ERP_FIELD_PERMS.PUR_PRICE },
  { key: 'amountWithTax', label: '含税金额', group: '价税成本', locked: true, perm: ERP_FIELD_PERMS.PUR_PRICE },
  { key: 'invUnitCost', label: '入库成本单价', group: '价税成本', defaultVisible: true, perm: ERP_FIELD_PERMS.INV_COST },
  { key: 'productUrl', label: '商品链接', group: '其他信息', defaultVisible: false },
  { key: 'remark', label: '行备注', group: '其他信息', defaultVisible: false },
])

interface ReceiptFormLine {
  poId?: string | null
  poItemId?: string | null
  receiveId?: string | null
  receiveItemId?: string | null
  itemId: string
  itemCode?: string
  itemName?: string
  spec?: string
  unitId: string
  unitName?: string
  warehouseId: string
  locationId: string
  qty: string
  batchNo: string
  prodDate: string
  expiryDate: string
  serialNos: string[]
  serialPoolId: string | null
  serialCount: number
  serialPreview: string[]
  price: string
  taxRate: string
  priceWithTax: string
  productUrl: string
  remark: string
}

const form = reactive({
  billDate: todayStr(),
  purchaseMode: 'formal' as 'formal' | 'sporadic',
  supplierId: '',
  warehouseId: '',
  orderId: '',
  receiveId: '',
  platformType: '',
  shopName: '',
  extOrderNo: '',
  trackingNo: '',
  buyerId: '',
  currencyCode: 'CNY',
  exchangeRate: '1',
  taxIncluded: true,
  remark: '',
  items: [] as ReceiptFormLine[],
})

const isSporadic = computed(() => form.purchaseMode === 'sporadic')

const hasLinkedOrder = computed(() =>
  Boolean(
    form.orderId ||
      form.receiveId ||
      form.items.some((l) => Boolean(l.poId || l.poItemId || l.receiveId || l.receiveItemId)),
  ),
)

const supplierDisplay = computed(() => {
  if (currentDoc.value?.supplierName) return currentDoc.value.supplierName
  return supplierMap.value.get(form.supplierId)?.supplierName || ''
})

const warehouseDisplay = computed(() => {
  if (form.warehouseId) {
    return warehouses.value.find((w) => w.id === form.warehouseId)?.whName || currentDoc.value?.warehouseName || ''
  }
  return currentDoc.value?.warehouseName || ''
})

const sourceChannelLabel = computed(
  () => metaOf(SOURCE_CHANNEL_OPTIONS, currentDoc.value?.sourceChannel || 'manual').label,
)

function isSafeHttpUrl(url?: string): boolean {
  if (!url) return false
  return /^https?:\/\//i.test(url.trim())
}

let initialSnapshot = ''

function snapshot(): string {
  return JSON.stringify(form)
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

const anyLineLocEnabled = computed(() => form.items.some((r) => isLocationEnabled(r.warehouseId)))

function handleFormWhChange() {
  if (!form.warehouseId) return
  for (const row of form.items) {
    if (!row.warehouseId) {
      row.warehouseId = form.warehouseId
    }
  }
}

function handleLineWhChange(row: ReceiptFormLine) {
  const validIds = new Set(getWarehouseLocations(row.warehouseId).map((l) => l.id))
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
  ElMessage.success('已将默认收货仓应用到全部明细行')
}

function emptyLine(): ReceiptFormLine {
  return {
    itemId: '',
    unitId: '',
    warehouseId: form.warehouseId || '',
    locationId: '',
    qty: '1',
    batchNo: '',
    prodDate: '',
    expiryDate: '',
    serialNos: [],
    serialPoolId: null,
    serialCount: 0,
    serialPreview: [],
    price: '0',
    taxRate: form.purchaseMode === 'sporadic' ? '0' : '13',
    priceWithTax: '0',
    productUrl: '',
    remark: '',
  }
}

function copyLine(idx: number) {
  const src = form.items[idx]
  if (!src) return
  form.items.splice(idx + 1, 0, {
    ...src,
    poId: null,
    poItemId: null,
    receiveId: null,
    receiveItemId: null,
    serialNos: [],
    serialPoolId: null,
    serialCount: 0,
    serialPreview: [],
  })
}

function resetForCreate() {
  currentDoc.value = null
  activeTab.value = 'items'
  emit('loaded', null)
  Object.assign(form, {
    billDate: todayStr(),
    purchaseMode: 'formal',
    supplierId: '',
    warehouseId: pickDefaultWarehouse(warehouses.value)?.id || '',
    orderId: '',
    receiveId: '',
    platformType: '',
    shopName: '',
    extOrderNo: '',
    trackingNo: '',
    buyerId: '',
    currencyCode: 'CNY',
    exchangeRate: '1',
    taxIncluded: true,
    remark: '',
    items: [emptyLine()],
  })
  initialSnapshot = snapshot()
  emit('dirtyChange', false)
}

async function loadDoc(id: string) {
  loading.value = true
  emit('loading', true)
  try {
    const detail = await getReceipt(id)
    currentDoc.value = detail
    emit('loaded', detail)
    Object.assign(form, {
      billDate: formatDate(detail.billDate),
      purchaseMode: detail.purchaseMode === 'sporadic' ? 'sporadic' : 'formal',
      supplierId: detail.supplierId || '',
      warehouseId: detail.warehouseId,
      orderId: detail.orderId || '',
      receiveId: detail.receiveId || '',
      platformType: detail.platformType || '',
      shopName: detail.shopName || '',
      extOrderNo: detail.extOrderNo || '',
      trackingNo: detail.trackingNo || '',
      buyerId: detail.buyerId || '',
      currencyCode: detail.currencyCode || 'CNY',
      exchangeRate: String(detail.exchangeRate || '1'),
      taxIncluded: detail.taxIncluded,
      remark: detail.remark || '',
      items: (detail.items || []).map((it) => {
        const info = itemMap.value.get(it.itemId)
        return {
          poId: it.poId,
          poItemId: it.poItemId,
          receiveId: it.receiveId,
          receiveItemId: it.receiveItemId,
          itemId: it.itemId,
          itemCode: it.itemCode || info?.itemCode || '',
          itemName: it.itemName || info?.itemName || '',
          spec: it.spec || info?.spec || '',
          unitId: it.unitId || info?.baseUnitId || '',
          unitName: it.unitName || '',
          warehouseId: it.warehouseId || detail.warehouseId || '',
          locationId: normalizeLocationId(it.locationId),
          qty: String(it.qty || '1'),
          batchNo: it.batchNo || '',
          prodDate: it.prodDate ? formatDate(it.prodDate) : '',
          expiryDate: it.expiryDate ? formatDate(it.expiryDate) : '',
          serialNos: toSerialList(it.serialNos),
          serialPoolId: it.serialPoolId || null,
          serialCount: Number(it.serialCount ?? toSerialList(it.serialNos).length),
          serialPreview: it.serialPreview || toSerialList(it.serialNos).slice(0, 3),
          price: String(it.price ?? '0'),
          taxRate: String(it.taxRate ?? '13'),
          priceWithTax: String(it.priceWithTax ?? '0'),
          productUrl: it.productUrl || '',
          remark: it.remark || '',
        }
      }),
    })
    if (!form.items.length && !props.readonly) form.items.push(emptyLine())
    initialSnapshot = snapshot()
    emit('dirtyChange', false)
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

watch(
  () => props.readonly,
  (ro) => {
    if (!ro) activeTab.value = 'items'
  },
)

function onItemChange(line: ReceiptFormLine) {
  const info = itemMap.value.get(line.itemId)
  if (!info) return
  line.itemCode = info.itemCode
  line.itemName = info.itemName
  line.spec = info.spec
  line.unitId = info.baseUnitId || ''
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

async function handleSave(): Promise<boolean> {
  if (!isSporadic.value && !form.supplierId) {
    ElMessage.warning('正式采购入库单请选择供应商')
    return false
  }
  if (isSporadic.value && !form.supplierId && !form.platformType && !form.shopName.trim()) {
    ElMessage.warning('零散采购未选择供应商时，请至少填写采购渠道或店铺/门店名称')
    return false
  }
  const validLines = form.items.filter((l) => l.itemId && Number(l.qty) > 0)
  if (!validLines.length) {
    ElMessage.warning('请至少录入一条有效入库明细')
    return false
  }
  const seenBatch = new Map<string, number>()
  for (let i = 0; i < validLines.length; i += 1) {
    const line = validLines[i]
    if (!line.warehouseId) {
      ElMessage.warning(`第 ${i + 1} 行：请选择收货仓库`)
      return false
    }
    if (isLocationEnabled(line.warehouseId) && !normalizeLocationId(line.locationId)) {
      ElMessage.warning(`第 ${i + 1} 行：所选仓库已启用库位管理，请选择入库库位`)
      return false
    }
    const mode = itemTrackMode(line.itemId)
    const qty = Number(line.qty)
    const serialCnt = line.serialPoolId ? line.serialCount : line.serialNos.length
    const batchNo = String(line.batchNo || '').trim()
    if (mode === 'batch' && !batchNo) {
      ElMessage.warning(`第 ${i + 1} 行物料为批次管理，请填写批次号`)
      return false
    }
    if (batchNo) {
      const bKey = `${line.itemId}::${batchNo}`
      const prevRow = seenBatch.get(bKey)
      if (prevRow != null) {
        ElMessage.warning(`第 ${i + 1} 行与第 ${prevRow} 行物料批次号「${batchNo}」重复，请修改`)
        return false
      }
      seenBatch.set(bKey, i + 1)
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
      purchaseMode: form.purchaseMode,
      supplierId: form.supplierId || null,
      warehouseId: form.warehouseId || validLines[0].warehouseId,
      orderId: form.orderId || null,
      receiveId: form.receiveId || null,
      platformType: isSporadic.value ? form.platformType : '',
      shopName: isSporadic.value ? form.shopName.trim() : '',
      extOrderNo: isSporadic.value ? form.extOrderNo.trim() : '',
      trackingNo: form.trackingNo.trim(),
      buyerId: form.buyerId || null,
      currencyCode: form.currencyCode,
      exchangeRate: form.exchangeRate || '1',
      taxIncluded: form.taxIncluded,
      remark: form.remark,
      items: validLines.map((l) => ({
        poId: l.poId || null,
        poItemId: l.poItemId || null,
        receiveId: l.receiveId || null,
        receiveItemId: l.receiveItemId || null,
        itemId: l.itemId,
        unitId: l.unitId || undefined,
        warehouseId: l.warehouseId,
        locationId: toPayloadLocationId(l.locationId),
        qty: l.qty,
        batchNo: String(l.batchNo || '').trim(),
        prodDate: l.prodDate ? `${l.prodDate}T00:00:00Z` : null,
        expiryDate: l.expiryDate ? `${l.expiryDate}T00:00:00Z` : null,
        serialPoolId: l.serialPoolId || null,
        serialNos: !l.serialPoolId && l.serialNos.length ? l.serialNos : undefined,
        price: l.price || '0',
        taxRate: l.taxRate || '0',
        priceWithTax: l.priceWithTax || '0',
        productUrl: isSporadic.value ? l.productUrl.trim() : '',
        remark: l.remark,
      })),
    }
    let res: PurReceipt
    if (!props.docId) {
      res = await createReceipt(payload)
      ElMessage.success('采购入库单创建成功')
    } else {
      res = await updateReceipt(props.docId, payload)
      ElMessage.success('采购入库单已更新')
    }
    initialSnapshot = snapshot()
    emit('dirtyChange', false)
    emit('saved', res)
    return true
  } finally {
    saving.value = false
  }
}

async function reload() {
  if (props.docId) await loadDoc(props.docId)
}

defineExpose({ handleSave, isDirty, reload, saving })
</script>

<template>
  <div v-loading="loading" class="space-y-3.5">
    <!-- ==================== 卡 1：表头卡片 ==================== -->
    <DocHeaderCard :audit-doc="currentDoc">
      <DocKvField label="供应商" :required="!isSporadic" :readonly="readonly" :value="supplierDisplay">
        <el-select
          v-model="form.supplierId"
          filterable
          size="small"
          :disabled="hasLinkedOrder"
          :clearable="isSporadic && !hasLinkedOrder"
          :placeholder="isSporadic ? '可选（未选时按渠道/店铺标识）' : '请选择供应商'"
          style="width: 100%"
        >
          <el-option v-for="s in suppliers" :key="s.id" :label="`${s.supplierCode} ${s.supplierName}`" :value="s.id" />
        </el-select>
      </DocKvField>

      <DocKvField label="默认收货仓" :readonly="readonly" :value="warehouseDisplay">
        <div class="flex w-full items-center gap-2">
          <el-select
            v-model="form.warehouseId"
            filterable
            clearable
            size="small"
            placeholder="可选，作空行兜底"
            class="min-w-0 flex-1"
            @change="handleFormWhChange"
          >
            <el-option v-for="w in warehouses" :key="w.id" :label="w.whName" :value="w.id" />
          </el-select>
          <el-button
            v-if="form.warehouseId && form.items.length"
            link
            type="primary"
            size="small"
            @click="applyDefaultWhToAllLines"
          >
            应用全行
          </el-button>
        </div>
      </DocKvField>

      <DocKvField label="入库日期" required num :readonly="readonly" :value="form.billDate">
        <el-date-picker
          v-model="form.billDate"
          type="date"
          size="small"
          value-format="YYYY-MM-DD"
          style="width: 100%"
        />
      </DocKvField>

      <DocKvField
        v-if="canViewPurPrice || canViewInvCost"
        label="币种 / 汇率"
        :readonly="readonly"
        locked
        :value="`${form.currencyCode} · ${Number(form.exchangeRate || 1).toFixed(4)}`"
      />
      <DocKvField
        v-else
        label="单据来源"
        :readonly="readonly"
        locked
        :value="sourceChannelLabel"
      />

      <DocKvField label="单据来源" :readonly="readonly" locked :value="sourceChannelLabel" />

      <DocKvField label="整单备注" :span="3" multiline :readonly="readonly" :value="form.remark">
        <el-input
          v-model="form.remark"
          type="textarea"
          size="small"
          :autosize="{ minRows: 1, maxRows: 4 }"
          placeholder="整单备注"
        />
      </DocKvField>

      <div
        v-if="isSporadic"
        class="span-4 mt-1 flex flex-wrap items-center gap-x-5 gap-y-1.5 rounded-lg border border-amber-200/80 bg-amber-50/50 px-3 py-2 text-xs text-amber-900"
      >
        <span class="font-medium text-amber-800">零散采购来源（源自收料单，只读）</span>
        <span v-if="form.platformType">渠道：<strong>{{ platformTypeLabel(form.platformType) }}</strong></span>
        <span v-if="form.shopName">店铺/门店：<strong>{{ form.shopName }}</strong></span>
        <span v-if="form.extOrderNo">平台单号：<strong class="font-mono">{{ form.extOrderNo }}</strong></span>
        <span v-if="form.trackingNo">快递单号：<strong class="font-mono">{{ form.trackingNo }}</strong></span>
        <span v-if="currentDoc?.buyerName">采购人：<strong>{{ currentDoc.buyerName }}</strong></span>
      </div>
    </DocHeaderCard>

    <!-- ==================== 卡 2：明细与关联页签卡片 ==================== -->
    <DocBodyCard
      v-model="activeTab"
      items-label="入库明细"
      :items-count="form.items.length"
      bill-type="pur_receipt"
      :bill-id="currentDoc?.id || ''"
      :bill-no="currentDoc?.billNo || ''"
      :readonly="readonly"
    >
      <template #toolbar>
        <div class="flex flex-wrap items-center gap-2.5">
          <TaxModeSwitch
            v-model="form.taxIncluded"
            :perm="ERP_FIELD_PERMS.PUR_PRICE"
            :disabled="readonly"
            @change="(_, prev) => syncPricesOnTaxModeChange(form.items, prev, undefined, form.exchangeRate)"
          />
          <span v-if="!canViewPurPrice" class="text-xs text-slate-500">支持批次 / 效期 / 序列号管理</span>
        </div>

        <div class="ml-auto flex items-center gap-2">
          <el-button
            v-if="!readonly && !hasLinkedOrder"
            size="small"
            class="!border-dashed"
            :icon="Plus"
            @click="form.items.push(emptyLine())"
          >
            新增明细行
          </el-button>
          <DocColumnSelector
            v-model="lineVisibleKeys"
            :columns="lineColumns"
            compact
            @reset="resetLineColumns"
          />
        </div>
      </template>

      <el-table :data="form.items" class="erp-bill-table" :max-height="520" size="small" style="width: 100%">
        <el-table-column type="index" label="#" width="46" fixed="left" align="center" />

        <el-table-column label="物料" min-width="230" fixed="left">
          <template #default="{ row }">
            <el-select
              v-if="!readonly && !row.poItemId && !row.receiveItemId"
              v-model="row.itemId"
              filterable
              size="small"
              placeholder="选择物料"
              class="erp-cell-select w-full"
              @change="onItemChange(row)"
            >
              <el-option v-for="it in items" :key="it.id" :label="`${it.itemCode} ${it.itemName}`" :value="it.id" />
            </el-select>
            <div v-else class="min-w-0 py-0.5">
              <div class="font-mono text-xs font-semibold leading-snug text-slate-900">
                {{ row.itemCode || itemMap.get(row.itemId)?.itemCode || '—' }}
              </div>
              <div class="mt-0.5 line-clamp-2 text-xs leading-snug text-slate-500">
                {{ row.itemName || itemMap.get(row.itemId)?.itemName || '—' }}
                <span v-if="row.spec || itemMap.get(row.itemId)?.spec">· {{ row.spec || itemMap.get(row.itemId)?.spec }}</span>
              </div>
            </div>
          </template>
        </el-table-column>

        <el-table-column label="收货仓库" width="144">
          <template #default="{ row }">
            <span v-if="readonly" class="text-slate-800">{{ warehouseNameOf(row.warehouseId) }}</span>
            <el-select
              v-else
              v-model="row.warehouseId"
              filterable
              placeholder="选择仓库"
              size="small"
              class="erp-cell-select w-full"
              @change="handleLineWhChange(row)"
            >
              <el-option v-for="w in warehouses" :key="w.id" :label="w.whName" :value="w.id" />
            </el-select>
          </template>
        </el-table-column>

        <el-table-column v-if="anyLineLocEnabled || readonly" label="库位" width="156">
          <template #default="{ row }">
            <span v-if="readonly" class="text-slate-700">{{ formatLocation(row.locationId) }}</span>
            <el-select
              v-else-if="isLocationEnabled(row.warehouseId)"
              v-model="row.locationId"
              filterable
              clearable
              placeholder="选择库位"
              size="small"
              class="erp-cell-select w-full"
            >
              <el-option
                v-for="loc in getWarehouseLocations(row.warehouseId)"
                :key="loc.id"
                :label="formatLocationLabel(loc)"
                :value="loc.id"
              />
            </el-select>
            <span v-else class="text-xs text-slate-400">—</span>
          </template>
        </el-table-column>

        <el-table-column label="实收数量" width="100" align="right">
          <template #default="{ row }">
            <el-input v-if="!readonly" v-model="row.qty" size="small" class="erp-cell-input is-num" />
            <strong v-else class="erp-num font-semibold text-slate-900">{{ formatQty(row.qty) }}</strong>
          </template>
        </el-table-column>

        <el-table-column v-if="isColVisible('batchNo')" label="批次号" width="180">
          <template #default="{ row, $index }">
            <BatchSerialInput
              field="batch"
              v-model="row.batchNo"
              :item-id="row.itemId"
              :warehouse-id="row.warehouseId || form.warehouseId"
              :track-mode="itemTrackMode(row.itemId)"
              :qty="row.qty"
              direction="in"
              manual-batch
              :duplicate-batch="isBatchDuplicate(row, $index)"
              :disabled="readonly"
            />
          </template>
        </el-table-column>

        <el-table-column v-if="isColVisible('expiryDate')" label="有效期至" width="132">
          <template #default="{ row }">
            <el-date-picker
              v-if="!readonly"
              v-model="row.expiryDate"
              type="date"
              value-format="YYYY-MM-DD"
              size="small"
              class="erp-cell-input"
              style="width: 118px"
            />
            <span v-else class="erp-num">{{ row.expiryDate || '—' }}</span>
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
              direction="in"
              :exclude-pool-ids="form.items.filter((_, i) => i !== $index).map((l) => l.serialPoolId)"
              :exclude-serial-nos="form.items.filter((_, i) => i !== $index).flatMap((l) => l.serialNos || [])"
              :disabled="readonly"
            />
          </template>
        </el-table-column>

        <el-table-column v-if="canViewPurPrice && isColVisible('price')" label="未税单价" width="110" align="right">
          <template #default="{ row, $index }">
            <el-input v-if="!form.taxIncluded && !readonly" v-model="row.price" size="small" class="erp-cell-input is-num" />
            <span v-else class="erp-num" :class="readonly ? 'text-slate-800' : 'text-slate-400'">
              {{ formatPrice(localPricing?.lines[$index]?.price ?? row.price) }}
            </span>
          </template>
        </el-table-column>

        <el-table-column v-if="canViewPurPrice && isColVisible('priceWithTax')" label="含税单价" width="110" align="right">
          <template #default="{ row, $index }">
            <el-input v-if="form.taxIncluded && !readonly" v-model="row.priceWithTax" size="small" class="erp-cell-input is-num" />
            <span v-else class="erp-num" :class="readonly ? 'text-slate-800' : 'text-slate-400'">
              {{ formatPrice(localPricing?.lines[$index]?.priceWithTax ?? row.priceWithTax) }}
            </span>
          </template>
        </el-table-column>

        <el-table-column v-if="canViewPurPrice && isColVisible('taxRate')" label="税率" width="74" align="right">
          <template #default="{ row }">
            <el-input v-if="!readonly" v-model="row.taxRate" size="small" class="erp-cell-input is-num" />
            <span v-else class="erp-num text-slate-500">{{ row.taxRate }}%</span>
          </template>
        </el-table-column>

        <el-table-column v-if="canViewPurPrice && isColVisible('amount')" label="未税金额" width="108" align="right">
          <template #default="{ $index }"><span class="erp-num">{{ formatMoney(localPricing?.lines[$index]?.amount) }}</span></template>
        </el-table-column>

        <el-table-column v-if="canViewPurPrice && isColVisible('taxAmount')" label="税额" width="94" align="right">
          <template #default="{ $index }"><span class="erp-num text-slate-500">{{ formatMoney(localPricing?.lines[$index]?.taxAmount) }}</span></template>
        </el-table-column>

        <el-table-column v-if="canViewPurPrice" label="含税金额" width="118" align="right">
          <template #default="{ $index }">
            <strong class="erp-num font-semibold text-slate-900">{{ formatMoney(localPricing?.lines[$index]?.amountWithTax) }}</strong>
          </template>
        </el-table-column>

        <el-table-column v-if="readonly && canViewInvCost && isColVisible('invUnitCost')" label="入库成本单价" width="112" align="right">
          <template #default="{ $index }">
            <span class="erp-num text-slate-700">{{ formatPrice(currentDoc?.items?.[$index]?.invUnitCost) }}</span>
          </template>
        </el-table-column>

        <el-table-column v-if="isSporadic || isColVisible('productUrl')" label="商品链接" min-width="140">
          <template #default="{ row }">
            <el-input v-if="!readonly" v-model="row.productUrl" size="small" placeholder="https://..." class="erp-cell-input" />
            <a
              v-else-if="isSafeHttpUrl(row.productUrl)"
              :href="row.productUrl"
              target="_blank"
              rel="noopener noreferrer"
              class="text-xs text-blue-600 hover:underline"
            >
              打开链接
            </a>
            <span v-else class="text-xs text-slate-500">{{ row.productUrl || '—' }}</span>
          </template>
        </el-table-column>

        <el-table-column v-if="isColVisible('remark')" label="行备注" min-width="120">
          <template #default="{ row }">
            <el-input v-if="!readonly" v-model="row.remark" size="small" placeholder="备注" class="erp-cell-input" />
            <span v-else class="text-slate-600">{{ row.remark || '—' }}</span>
          </template>
        </el-table-column>

        <el-table-column v-if="!readonly" label="操作" width="76" align="center" fixed="right">
          <template #default="{ $index }">
            <div class="inline-flex items-center gap-0.5">
              <el-button
                v-if="!hasLinkedOrder"
                link
                size="small"
                :icon="CopyDocument"
                title="复制该行"
                class="!text-slate-500 hover:!text-slate-900"
                @click="copyLine($index)"
              />
              <el-button
                link
                size="small"
                :icon="Delete"
                title="删除该行"
                :disabled="form.items.length <= 1"
                class="!text-slate-500 hover:!text-red-600"
                @click="form.items.splice($index, 1)"
              />
            </div>
          </template>
        </el-table-column>
      </el-table>

      <template #footer-left>
        <span>共 <strong class="font-semibold text-slate-900">{{ form.items.length }}</strong> 行明细</span>
        <template v-if="canViewPurPrice || canViewInvCost">
          <span class="text-slate-300">·</span>
          <span>库存入账成本默认按未税金额核算</span>
        </template>
      </template>

      <template v-if="canViewPurPrice && localPricing" #footer-right>
        <span class="erp-summary-item">
          未税金额<strong>¥{{ formatMoney(localPricing.amount) }}</strong>
        </span>
        <span class="erp-summary-item">
          税额<strong>¥{{ formatMoney(localPricing.taxAmount) }}</strong>
        </span>
        <span class="erp-summary-item is-total">
          价税合计<strong>¥{{ formatMoney(localPricing.amountWithTax) }}</strong>
        </span>
      </template>
    </DocBodyCard>
  </div>
</template>
