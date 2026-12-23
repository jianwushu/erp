<script setup lang="ts">
/**
 * 采购入库单表单主体（新建 / 编辑 / 查看共用，供 edit/index.vue 挂载）。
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
  checkReceiptExtOrderNo,
  createReceipt,
  formatDate,
  formatMoney,
  formatPrice,
  formatQty,
  getReceipt,
  listPurOrgOptions,
  PAY_METHOD_OPTIONS,
  PLATFORM_TYPE_OPTIONS,
  todayStr,
  updateReceipt,
  type ExtOrderCheckMatch,
  type PurItemOption,
  type PurOrgUser,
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
}>()

const router = useRouter()
const { canViewPurPrice, canViewInvCost } = useFieldPerm()

const loading = ref(false)
const saving = ref(false)
const refsLoaded = ref(false)
const activeTab = ref('items')

const suppliers = ref<PurSupplierOption[]>([])
const warehouses = ref<PurWarehouseOption[]>([])
const items = ref<PurItemOption[]>([])
const users = ref<PurOrgUser[]>([])
const currentDoc = ref<PurReceipt | null>(null)
const extOrderMatches = ref<ExtOrderCheckMatch[]>([])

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
  'pur_receipt_lines',
  [
    { key: 'item', label: '物料编码/名称', group: '核心字段', locked: true },
    { key: 'qty', label: '实收数量', group: '核心字段', locked: true },
    { key: 'batchNo', label: '批次号', group: '仓储与追溯', defaultVisible: true },
    { key: 'expiryDate', label: '有效期至', group: '仓储与追溯', defaultVisible: true },
    { key: 'serialNos', label: '序列号', group: '仓储与追溯', defaultVisible: true },
    { key: 'price', label: '未税单价', group: '价税成本', defaultVisible: true, perm: ERP_FIELD_PERMS.PUR_PRICE },
    { key: 'priceWithTax', label: '含税单价', group: '价税成本', defaultVisible: true, perm: ERP_FIELD_PERMS.PUR_PRICE },
    { key: 'taxRate', label: '税率(%)', group: '价税成本', defaultVisible: true, perm: ERP_FIELD_PERMS.PUR_PRICE },
    { key: 'amount', label: '未税金额', group: '价税成本', defaultVisible: true, perm: ERP_FIELD_PERMS.PUR_PRICE },
    { key: 'taxAmount', label: '税额', group: '价税成本', defaultVisible: false, perm: ERP_FIELD_PERMS.PUR_PRICE },
    { key: 'amountWithTax', label: '含税金额', group: '价税成本', defaultVisible: true, perm: ERP_FIELD_PERMS.PUR_PRICE },
    { key: 'invUnitCost', label: '入库成本单价(未税)', group: '价税成本', defaultVisible: true, perm: ERP_FIELD_PERMS.INV_COST },
    { key: 'productUrl', label: '商品链接', group: '其他信息', defaultVisible: false },
    { key: 'remark', label: '行备注', group: '其他信息', defaultVisible: false },
  ],
  [
    { key: 'all', label: '全部', keys: '*' },
    { key: 'warehouse', label: '仓储批次', keys: ['item', 'qty', 'batchNo', 'expiryDate', 'serialNos', 'remark'] },
    {
      key: 'finance',
      label: '价税成本',
      keys: ['item', 'qty', 'price', 'priceWithTax', 'taxRate', 'amount', 'taxAmount', 'amountWithTax', 'invUnitCost'],
    },
  ],
)

// ==================== 表单状态 ====================

interface ReceiptFormLine {
  poId?: string | null
  poItemId?: string | null
  receiveId?: string | null
  receiveItemId?: string | null
  itemId: string
  unitId: string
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
  payerId: '',
  payMethod: '',
  reimburseNo: '',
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

async function handleExtOrderBlur() {
  const no = form.extOrderNo.trim()
  if (!no) {
    extOrderMatches.value = []
    return
  }
  try {
    const res = await checkReceiptExtOrderNo(no, props.docId || undefined)
    extOrderMatches.value = res?.matches || []
  } catch {
    extOrderMatches.value = []
  }
}

function isSafeHttpUrl(url?: string): boolean {
  if (!url) return false
  return /^https?:\/\//i.test(url.trim())
}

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

function resetForCreate() {
  currentDoc.value = null
  extOrderMatches.value = []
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
    payerId: '',
    payMethod: '',
    reimburseNo: '',
    currencyCode: 'CNY',
    exchangeRate: '1',
    taxIncluded: true,
    remark: '',
    items: [emptyLine()],
  })
  initialSnapshot = snapshot()
}

async function loadDoc(id: string) {
  loading.value = true
  emit('loading', true)
  try {
    const detail = await getReceipt(id)
    currentDoc.value = detail
    extOrderMatches.value = []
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
      payerId: detail.payerId || '',
      payMethod: detail.payMethod || '',
      reimburseNo: detail.reimburseNo || '',
      currencyCode: detail.currencyCode || 'CNY',
      exchangeRate: String(detail.exchangeRate || '1'),
      taxIncluded: detail.taxIncluded,
      remark: detail.remark || '',
      items: (detail.items || []).map((it) => ({
        poId: it.poId,
        poItemId: it.poItemId,
        receiveId: it.receiveId,
        receiveItemId: it.receiveItemId,
        itemId: it.itemId,
        unitId: it.unitId || '',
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
    users: [],
    suppliers: [],
    warehouses: [],
    locations: [],
    items: [],
  }))
  users.value = orgRes?.users || []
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

function onItemChange(line: ReceiptFormLine) {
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

const sourceRefs = computed<DocSourceRef[]>(() => {
  const list: DocSourceRef[] = []
  const rcvNo = currentDoc.value?.receiveBillNo
  if (rcvNo) {
    list.push({
      label: '采购收料单',
      billNo: rcvNo,
      onClick: () => {
        router.push({ path: '/pur/receive', query: { billNo: rcvNo } })
      },
    })
  }
  const poNo = currentDoc.value?.orderBillNo
  if (poNo) {
    list.push({
      label: '采购订单',
      billNo: poNo,
      onClick: () => {
        router.push({ path: '/pur/order', query: { billNo: poNo } })
      },
    })
  }
  return list
})

const linkedSourceLabel = computed(() => {
  const hasReceive = Boolean(form.receiveId || form.items.some((l) => Boolean(l.receiveId || l.receiveItemId)))
  const hasOrder = Boolean(form.orderId || form.items.some((l) => Boolean(l.poId || l.poItemId)))
  if (hasReceive && !hasOrder) return '关联采购收料单'
  if (hasReceive && hasOrder) return '关联采购收料单/订单'
  return '关联采购订单'
})

const totalBarItems = computed<DocTotalItem[]>(() => {
  const arr: DocTotalItem[] = [
    { label: '明细行数', value: form.items.length },
    { label: '实收总量', value: formatQty(totalQty.value) },
  ]
  if (canViewPurPrice.value && localPricing.value) {
    arr.push(
      { label: '未税金额', value: `¥${formatMoney(localPricing.value.amount)}` },
      { label: '税额', value: `¥${formatMoney(localPricing.value.taxAmount)}`, muted: true },
      { label: '价税合计', value: `¥${formatMoney(localPricing.value.amountWithTax)}`, highlight: true },
    )
  }
  return arr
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
      trackingNo: isSporadic.value ? form.trackingNo.trim() : '',
      buyerId: isSporadic.value ? form.buyerId || null : null,
      payerId: isSporadic.value ? form.payerId || null : null,
      payMethod: isSporadic.value ? form.payMethod : '',
      reimburseNo: isSporadic.value ? form.reimburseNo.trim() : '',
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
      <el-form :model="form" label-width="88px" size="small" :disabled="readonly">
        <div class="grid grid-cols-1 gap-x-4 md:grid-cols-4">
          <el-form-item label="供应商" :required="!isSporadic">
            <el-select
              v-model="form.supplierId"
              filterable
              :disabled="readonly || hasLinkedOrder"
              :clearable="isSporadic && !hasLinkedOrder"
              :placeholder="isSporadic ? '可选（未选时按渠道/店铺标识）' : '请选择供应商'"
              style="width: 100%"
            >
              <el-option v-for="s in suppliers" :key="s.id" :label="`${s.supplierCode} ${s.supplierName}`" :value="s.id" />
            </el-select>
          </el-form-item>
          <el-form-item label="默认收货仓">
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
          <el-form-item label="入库日期">
            <el-date-picker v-model="form.billDate" type="date" value-format="YYYY-MM-DD" style="width: 100%" />
          </el-form-item>
          <el-form-item v-if="canViewPurPrice || canViewInvCost" label="币种 / 汇率">
            <span class="text-xs text-gray-600">{{ form.currencyCode }} · {{ form.exchangeRate }}</span>
          </el-form-item>
          <el-form-item label="整单备注" class="md:col-span-4">
            <el-input v-model="form.remark" placeholder="整单备注" />
          </el-form-item>
        </div>

        <!-- 零散采购购买信息区块 -->
        <div
          v-if="isSporadic"
          class="mt-2 rounded-md border border-amber-200/80 bg-amber-50/40 px-3 pt-2.5 pb-1"
        >
          <div class="mb-2 flex flex-wrap items-center justify-between gap-2 text-xs text-amber-800">
            <span class="font-medium">零散购买信息（电商平台 / 实体店）</span>
            <span class="text-amber-700/80">保存后可在下方「凭证附件」上传电商订单截图、实体小票或后补电子发票</span>
          </div>
          <div class="grid grid-cols-1 gap-x-4 md:grid-cols-4">
            <el-form-item label="采购渠道" :required="!form.supplierId && !form.shopName.trim()">
              <el-select v-model="form.platformType" clearable placeholder="选择平台或实体店" style="width: 100%">
                <el-option v-for="o in PLATFORM_TYPE_OPTIONS" :key="o.value" :label="o.label" :value="o.value" />
              </el-select>
            </el-form-item>
            <el-form-item label="店铺/门店名">
              <el-input v-model="form.shopName" placeholder="如：得力京东自营 / 城东五金店" />
            </el-form-item>
            <el-form-item label="外部订单号">
              <div class="w-full">
                <el-input
                  v-model="form.extOrderNo"
                  placeholder="电商订单号 / 小票流水号"
                  @blur="handleExtOrderBlur"
                />
                <div v-if="extOrderMatches.length" class="mt-1 text-[11px] leading-snug text-amber-700">
                  提示：该订单号已关联
                  <span v-for="(m, idx) in extOrderMatches" :key="m.id">
                    <span v-if="idx > 0">、</span>
                    <span class="font-mono font-medium">{{ m.billNo }}</span>
                  </span>
                  ，如非分包裹收货请核对避免重复入库
                </div>
              </div>
            </el-form-item>
            <el-form-item label="快递单号">
              <el-input v-model="form.trackingNo" placeholder="物流/快递单号（可选）" />
            </el-form-item>
            <el-form-item label="实际采购人">
              <el-select v-model="form.buyerId" filterable clearable placeholder="选择采购人" style="width: 100%">
                <el-option v-for="u in users" :key="u.id" :label="u.nickname || u.username" :value="u.id" />
              </el-select>
            </el-form-item>
            <el-form-item label="垫付/付款人">
              <el-select v-model="form.payerId" filterable clearable placeholder="个人垫付时选择" style="width: 100%">
                <el-option v-for="u in users" :key="u.id" :label="u.nickname || u.username" :value="u.id" />
              </el-select>
            </el-form-item>
            <el-form-item label="支付方式">
              <el-select v-model="form.payMethod" clearable placeholder="选择支付方式" style="width: 100%">
                <el-option v-for="o in PAY_METHOD_OPTIONS" :key="o.value" :label="o.label" :value="o.value" />
              </el-select>
            </el-form-item>
            <el-form-item label="报销/付款号">
              <el-input v-model="form.reimburseNo" placeholder="关联报销单或付款流水号" />
            </el-form-item>
          </div>
        </div>
      </el-form>
      <div v-if="sourceRefs.length" class="mt-1.5 flex flex-wrap items-center gap-3 border-t border-gray-100 pt-2.5 text-xs text-gray-500">
        <span>源单：</span>
        <el-link
          v-for="refItem in sourceRefs"
          :key="`${refItem.label}-${refItem.billNo}`"
          type="primary"
          class="!text-xs font-mono"
          @click="refItem.onClick?.()"
        >
          {{ refItem.label }} {{ refItem.billNo }}
        </el-link>
      </div>
    </div>

    <!-- 表体页签区 -->
    <div class="rounded-lg border border-gray-200 bg-white px-4 py-3">
      <el-tabs v-model="activeTab" class="erp-doc-body-tabs">
        <el-tab-pane label="入库明细" name="items">
          <div class="mb-2.5 flex flex-wrap items-center justify-between gap-2">
            <div class="flex flex-wrap items-center gap-2">
              <el-button v-if="!readonly && !hasLinkedOrder" size="small" type="primary" plain @click="form.items.push(emptyLine())">
                + 添加明细行
              </el-button>
              <span v-if="!readonly && hasLinkedOrder" class="text-xs text-amber-600">{{ linkedSourceLabel }}：已锁定供应商与明细物料，仅可调整数量或删行</span>
              <span v-else class="text-xs text-gray-500">支持批次 / 效期 / 序列号管理</span>
            </div>
            <div class="flex flex-wrap items-center gap-2">
              <TaxModeSwitch
                v-model="form.taxIncluded"
                :perm="ERP_FIELD_PERMS.PUR_PRICE"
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
            <el-table-column label="物料" min-width="190">
              <template #default="{ row }">
                <el-select
                  v-model="row.itemId"
                  filterable
                  :disabled="readonly || Boolean(row.poItemId || row.receiveItemId)"
                  :title="row.poItemId || row.receiveItemId ? '关联上游源单行，禁止更换物料' : undefined"
                  style="width: 100%"
                  @change="onItemChange(row)"
                >
                  <el-option v-for="it in items" :key="it.id" :label="`${it.itemCode} ${it.itemName}`" :value="it.id" />
                </el-select>
              </template>
            </el-table-column>
            <el-table-column label="收货仓库" width="150">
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
                  placeholder="选择库位"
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
                <span v-else class="text-xs text-gray-400">-</span>
              </template>
            </el-table-column>
            <el-table-column label="实收数量" width="95" align="right">
              <template #default="{ row }">
                <el-input v-if="!readonly" v-model="row.qty" size="small" />
                <span v-else class="tabular-nums font-medium">{{ formatQty(row.qty) }}</span>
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
            <el-table-column v-if="isColVisible('expiryDate')" label="有效期至" width="135">
              <template #default="{ row }">
                <el-date-picker
                  v-if="!readonly"
                  v-model="row.expiryDate"
                  type="date"
                  value-format="YYYY-MM-DD"
                  size="small"
                  style="width: 100%"
                />
                <span v-else class="tabular-nums">{{ row.expiryDate || '-' }}</span>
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
                <el-input v-if="!form.taxIncluded && !readonly" v-model="row.price" size="small" />
                <span v-else class="tabular-nums">{{ formatPrice(localPricing?.lines[$index]?.price ?? row.price) }}</span>
              </template>
            </el-table-column>
            <el-table-column v-if="canViewPurPrice && isColVisible('priceWithTax')" label="含税单价" width="110" align="right">
              <template #default="{ row, $index }">
                <el-input v-if="form.taxIncluded && !readonly" v-model="row.priceWithTax" size="small" />
                <span v-else class="tabular-nums">{{ formatPrice(localPricing?.lines[$index]?.priceWithTax ?? row.priceWithTax) }}</span>
              </template>
            </el-table-column>
            <el-table-column v-if="isColVisible('taxRate')" label="税率%" width="75" align="right">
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
            <el-table-column v-if="canViewPurPrice && isColVisible('amountWithTax')" label="含税金额" width="105" align="right">
              <template #default="{ $index }"><span class="font-medium tabular-nums">{{ formatMoney(localPricing?.lines[$index]?.amountWithTax) }}</span></template>
            </el-table-column>
            <el-table-column v-if="readonly && canViewInvCost && isColVisible('invUnitCost')" label="入库成本单价(未税)" width="110" align="right">
              <template #default="{ $index }">{{ formatPrice(currentDoc?.items?.[$index]?.invUnitCost) }}</template>
            </el-table-column>
            <el-table-column v-if="isSporadic || isColVisible('productUrl')" label="商品链接" min-width="150">
              <template #default="{ row }">
                <el-input v-if="!readonly" v-model="row.productUrl" size="small" placeholder="https://..." />
                <a
                  v-else-if="isSafeHttpUrl(row.productUrl)"
                  :href="row.productUrl"
                  target="_blank"
                  rel="noopener noreferrer"
                  class="text-xs text-blue-600 hover:underline"
                >
                  打开链接
                </a>
                <span v-else class="text-xs text-gray-500">{{ row.productUrl || '-' }}</span>
              </template>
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

          <div class="mt-3 flex flex-wrap items-center justify-between gap-4 rounded-md border border-slate-200/80 bg-slate-50 px-4 py-2.5 text-sm">
            <div class="text-xs text-gray-500">
              <span v-if="canViewPurPrice || canViewInvCost">
                注：库存入账成本默认按未税金额核算（可在「业务参数 → pur.tax.deductible」调整）
              </span>
            </div>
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
        </el-tab-pane>

        <el-tab-pane v-if="currentDoc" label="凭证附件" name="attachments">
          <DocAttachmentsPanel
            v-if="activeTab === 'attachments'"
            bill-type="pur_receipt"
            :bill-id="currentDoc.id"
            :bill-no="currentDoc.billNo"
          />
        </el-tab-pane>

        <el-tab-pane v-if="currentDoc" label="关联追溯" name="trace">
          <DocTraceGraph v-if="activeTab === 'trace'" bill-type="pur_receipt" :bill-id="currentDoc.id" embedded />
        </el-tab-pane>

        <el-tab-pane v-if="currentDoc" label="操作日志" name="logs">
          <DocLogsPanel v-if="activeTab === 'logs'" bill-type="pur_receipt" :bill-id="currentDoc.id" />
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
