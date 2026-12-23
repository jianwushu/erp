<script setup lang="ts">
/**
 * 采购收料单表单主体（新建 / 编辑 / 查看共用，供 edit/index.vue 挂载）。
 * 支持：
 * 1. 正式收料 / 零散采购双模式（零散采购唯一发起入口）；
 * 2. 行级「需入库」开关（按物料主档 needStock 自动带出，可按行覆盖），区分入库物料与非入库物料。
 */
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage } from 'element-plus'
import {
  calcDocPricing,
  DocAttachmentsPanel,
  DocAuditInfo,
  DocLogsPanel,
  DocTraceGraph,
  syncPricesOnTaxModeChange,
  TaxModeSwitch,
  useFieldPerm,
  type DocSourceRef,
} from '@/erp-kit'
import {
  checkReceiveExtOrderNo,
  createReceive,
  formatMoney,
  formatPrice,
  formatQty,
  getReceive,
  listPurOrgOptions,
  PAY_METHOD_OPTIONS,
  PLATFORM_TYPE_OPTIONS,
  PURCHASE_MODE_OPTIONS,
  todayStr,
  updateReceive,
  type ExtOrderCheckMatch,
  type PurItemOption,
  type PurOrgDept,
  type PurOrgUser,
  type PurReceive,
  type PurSupplierOption,
  type PurWarehouseOption,
} from '../../api'

const props = withDefaults(
  defineProps<{
    docId?: string
    readonly?: boolean
    initialPurchaseMode?: 'formal' | 'sporadic'
  }>(),
  { docId: '', readonly: false, initialPurchaseMode: 'formal' },
)

const emit = defineEmits<{
  (e: 'saved', doc: PurReceive): void
  (e: 'loaded', doc: PurReceive | null): void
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
const users = ref<PurOrgUser[]>([])
const depts = ref<PurOrgDept[]>([])
const currentDoc = ref<PurReceive | null>(null)
const extOrderMatches = ref<ExtOrderCheckMatch[]>([])

const itemMap = computed(() => {
  const m = new Map<string, PurItemOption>()
  for (const it of items.value) m.set(it.id, it)
  return m
})

interface ReceiveFormLine {
  poId?: string | null
  poItemId?: string | null
  itemId: string
  unitId: string
  needStock: boolean
  qty: string
  warehouseId: string
  receiveDeptId: string
  receiverId: string
  price: string
  taxRate: string
  priceWithTax: string
  productUrl: string
  remark: string
}

const form = reactive({
  id: '',
  billDate: todayStr(),
  purchaseMode: (props.initialPurchaseMode || 'formal') as 'formal' | 'sporadic',
  supplierId: '',
  orderId: '' as string | null,
  warehouseId: '',
  receiveDeptId: '',
  receiverId: '',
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
  items: [] as ReceiveFormLine[],
})

const isSporadic = computed(() => form.purchaseMode === 'sporadic')
const hasLinkedOrder = computed(() => Boolean(form.orderId || form.items.some((l) => l.poId || l.poItemId)))

function handlePurchaseModeChange(mode: string | number | boolean | undefined) {
  if (mode === 'sporadic') {
    form.orderId = ''
    for (const l of form.items) {
      l.poId = null
      l.poItemId = null
      if (l.taxRate === '13') l.taxRate = '0'
    }
  } else {
    extOrderMatches.value = []
  }
}

async function handleExtOrderNoBlur() {
  const v = form.extOrderNo.trim()
  if (!isSporadic.value || !v) {
    extOrderMatches.value = []
    return
  }
  try {
    const res = await checkReceiveExtOrderNo(v, form.id || undefined)
    extOrderMatches.value = res?.matches || []
  } catch {
    extOrderMatches.value = []
  }
}

function handleTaxIncludedChange(_next: boolean, prev: boolean) {
  syncPricesOnTaxModeChange(form.items, prev, undefined, form.exchangeRate || '1')
}

const docTotals = computed(() =>
  calcDocPricing({
    taxIncluded: form.taxIncluded,
    exchangeRate: form.exchangeRate || '1',
    lines: form.items.map((l) => ({
      qty: l.qty || '0',
      price: l.price || '0',
      priceWithTax: l.priceWithTax || '0',
      taxRate: l.taxRate || '0',
      discountRate: '0',
    })),
  }),
)

const qtySummary = computed(() => {
  let total = 0
  let stock = 0
  let nonStock = 0
  for (const l of form.items) {
    const q = Number(l.qty) || 0
    total += q
    if (l.needStock) stock += q
    else nonStock += q
  }
  return { total, stock, nonStock }
})

const footerTotals = computed<Array<{ label: string; value: string; emphasis?: boolean }>>(() => {
  const arr: Array<{ label: string; value: string; emphasis?: boolean }> = [
    { label: '总数量', value: formatQty(qtySummary.value.total) },
    { label: '需入库', value: formatQty(qtySummary.value.stock) },
    { label: '非入库', value: formatQty(qtySummary.value.nonStock) },
  ]
  if (canViewPurPrice.value) {
    arr.push(
      { label: '未税金额', value: formatMoney(docTotals.value.amount) },
      { label: '税额', value: formatMoney(docTotals.value.taxAmount) },
      { label: '含税总额', value: formatMoney(docTotals.value.amountWithTax), emphasis: true },
    )
  }
  return arr
})

const sourceRef = computed<DocSourceRef | null>(() => {
  const poNo = currentDoc.value?.orderBillNo
  if (!poNo) return null
  return {
    label: '采购订单',
    billNo: poNo,
    onClick: () => {
      router.push({ path: '/pur/order', query: { billNo: poNo } })
    },
  }
})

let initialSnapshot = ''
function takeSnapshot() {
  return JSON.stringify({
    billDate: form.billDate,
    purchaseMode: form.purchaseMode,
    supplierId: form.supplierId,
    warehouseId: form.warehouseId,
    receiveDeptId: form.receiveDeptId,
    receiverId: form.receiverId,
    platformType: form.platformType,
    shopName: form.shopName,
    extOrderNo: form.extOrderNo,
    trackingNo: form.trackingNo,
    buyerId: form.buyerId,
    payerId: form.payerId,
    payMethod: form.payMethod,
    reimburseNo: form.reimburseNo,
    taxIncluded: form.taxIncluded,
    remark: form.remark,
    items: form.items,
  })
}

function isDirty(): boolean {
  if (props.readonly) return false
  return takeSnapshot() !== initialSnapshot
}

function createEmptyLine(): ReceiveFormLine {
  return {
    itemId: '',
    unitId: '',
    needStock: true,
    qty: '1',
    warehouseId: form.warehouseId || '',
    receiveDeptId: form.receiveDeptId || '',
    receiverId: form.receiverId || '',
    price: '0',
    taxRate: form.purchaseMode === 'sporadic' ? '0' : '13',
    priceWithTax: '0',
    productUrl: '',
    remark: '',
  }
}

function addLine() {
  form.items.push(createEmptyLine())
}

function removeLine(idx: number) {
  if (form.items.length <= 1) return
  form.items.splice(idx, 1)
}

function onSelectItem(line: ReceiveFormLine) {
  const info = itemMap.value.get(line.itemId)
  if (!info) return
  line.unitId = info.baseUnitId || ''
  line.needStock = info.needStock !== false
  if (line.needStock && !line.warehouseId) {
    line.warehouseId = info.defaultWhId || form.warehouseId || ''
  }
}

function resetCreateForm() {
  currentDoc.value = null
  extOrderMatches.value = []
  activeTab.value = 'items'
  Object.assign(form, {
    id: '',
    billDate: todayStr(),
    purchaseMode: props.initialPurchaseMode || 'formal',
    supplierId: '',
    orderId: null,
    warehouseId: '',
    receiveDeptId: '',
    receiverId: '',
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
    items: [createEmptyLine()],
  })
  emit('loaded', null)
  initialSnapshot = takeSnapshot()
}

async function loadRefs() {
  if (refsLoaded.value) return
  const orgRes = await listPurOrgOptions().catch(() => ({
    suppliers: [],
    warehouses: [],
    items: [],
    users: [],
    depts: [],
  }))
  suppliers.value = orgRes?.suppliers || []
  warehouses.value = orgRes?.warehouses || []
  items.value = orgRes?.items || []
  users.value = orgRes?.users || []
  depts.value = orgRes?.depts || []
  refsLoaded.value = true
}

async function loadDoc(id: string) {
  loading.value = true
  emit('loading', true)
  try {
    await loadRefs()
    if (!id) {
      resetCreateForm()
      return
    }
    const detail = await getReceive(id)
    currentDoc.value = detail
    extOrderMatches.value = []
    Object.assign(form, {
      id: detail.id,
      billDate: detail.billDate ? String(detail.billDate).slice(0, 10) : todayStr(),
      purchaseMode: detail.purchaseMode === 'sporadic' ? 'sporadic' : 'formal',
      supplierId: detail.supplierId || '',
      orderId: detail.orderId || null,
      warehouseId: detail.warehouseId || '',
      receiveDeptId: detail.receiveDeptId || '',
      receiverId: detail.receiverId || '',
      platformType: detail.platformType || '',
      shopName: detail.shopName || '',
      extOrderNo: detail.extOrderNo || '',
      trackingNo: detail.trackingNo || '',
      buyerId: detail.buyerId || '',
      payerId: detail.payerId || '',
      payMethod: detail.payMethod || '',
      reimburseNo: detail.reimburseNo || '',
      currencyCode: detail.currencyCode || 'CNY',
      exchangeRate: String(detail.exchangeRate ?? '1'),
      taxIncluded: detail.taxIncluded !== false,
      remark: detail.remark || '',
      items: (detail.items || []).map((it) => ({
        poId: it.poId || null,
        poItemId: it.poItemId || null,
        itemId: it.itemId,
        unitId: it.unitId || '',
        needStock: it.needStock !== false,
        qty: String(it.qty ?? '0'),
        warehouseId: it.warehouseId || '',
        receiveDeptId: it.receiveDeptId || '',
        receiverId: it.receiverId || '',
        price: String(it.price ?? '0'),
        taxRate: String(it.taxRate ?? '0'),
        priceWithTax: String(it.priceWithTax ?? '0'),
        productUrl: it.productUrl || '',
        remark: it.remark || '',
      })),
    })
    emit('loaded', detail)
    initialSnapshot = takeSnapshot()
  } finally {
    loading.value = false
    emit('loading', false)
  }
}

async function handleSave(): Promise<boolean> {
  if (form.purchaseMode === 'formal' && !form.supplierId) {
    ElMessage.warning('正式采购收料单必须选择供应商')
    return false
  }
  if (form.purchaseMode === 'sporadic' && !form.supplierId && !form.platformType && !form.shopName.trim()) {
    ElMessage.warning('零散采购未选择供应商时，请至少填写采购渠道或店铺/门店名称')
    return false
  }
  if (!form.items.length) {
    ElMessage.warning('请至少添加一条收料明细')
    return false
  }
  for (let i = 0; i < form.items.length; i++) {
    const l = form.items[i]
    if (!l.itemId) {
      ElMessage.warning(`第 ${i + 1} 行请选择物料`)
      return false
    }
    if (!(Number(l.qty) > 0)) {
      ElMessage.warning(`第 ${i + 1} 行收料数量必须大于 0`)
      return false
    }
  }

  const payload = {
    billDate: `${form.billDate}T00:00:00Z`,
    purchaseMode: form.purchaseMode,
    supplierId: form.supplierId || null,
    orderId: form.orderId || null,
    warehouseId: form.warehouseId || null,
    receiveDeptId: form.receiveDeptId || null,
    receiverId: form.receiverId || null,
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
    items: form.items.map((l) => ({
      poId: l.poId || null,
      poItemId: l.poItemId || null,
      itemId: l.itemId,
      unitId: l.unitId || itemMap.value.get(l.itemId)?.baseUnitId || '',
      needStock: l.needStock,
      qty: l.qty,
      warehouseId: l.needStock ? l.warehouseId || null : null,
      receiveDeptId: l.receiveDeptId || null,
      receiverId: l.receiverId || null,
      price: l.price || '0',
      taxRate: l.taxRate || '0',
      priceWithTax: l.priceWithTax || '0',
      productUrl: isSporadic.value ? l.productUrl.trim() : '',
      remark: l.remark,
    })),
  }

  saving.value = true
  try {
    const saved = form.id ? await updateReceive(form.id, payload) : await createReceive(payload)
    ElMessage.success(form.id ? '收料单已更新' : '收料单已创建')
    currentDoc.value = saved
    initialSnapshot = takeSnapshot()
    emit('saved', saved)
    return true
  } finally {
    saving.value = false
  }
}

watch(
  () => [props.docId, props.initialPurchaseMode],
  ([id]) => {
    void loadDoc(id || '')
  },
  { immediate: true },
)

onMounted(() => {
  void loadRefs()
})

defineExpose({ handleSave, isDirty, saving })
</script>

<template>
  <div v-loading="loading" class="space-y-3">
    <!-- 表头信息 -->
    <div class="rounded-lg border border-gray-200 bg-white px-4 pt-3.5 pb-3">
      <el-form :model="form" label-width="88px" size="small" :disabled="readonly">
        <div class="grid grid-cols-1 gap-x-4 md:grid-cols-4">
          <el-form-item label="采购模式" required>
            <el-radio-group
              v-model="form.purchaseMode"
              :disabled="readonly || hasLinkedOrder"
              @change="handlePurchaseModeChange"
            >
              <el-radio-button v-for="o in PURCHASE_MODE_OPTIONS" :key="o.value" :value="o.value">
                {{ o.label }}
              </el-radio-button>
            </el-radio-group>
          </el-form-item>
          <el-form-item label="供应商" :required="!isSporadic">
            <el-select
              v-model="form.supplierId"
              filterable
              :disabled="readonly || hasLinkedOrder"
              :clearable="isSporadic && !hasLinkedOrder"
              :placeholder="isSporadic ? '可选（未选时填渠道/店铺）' : '请选择供应商'"
              style="width: 100%"
            >
              <el-option v-for="s in suppliers" :key="s.id" :label="`${s.supplierCode} ${s.supplierName}`" :value="s.id" />
            </el-select>
          </el-form-item>
          <el-form-item label="收料日期" required>
            <el-date-picker v-model="form.billDate" type="date" value-format="YYYY-MM-DD" style="width: 100%" />
          </el-form-item>
          <el-form-item label="建议入库仓">
            <el-select v-model="form.warehouseId" filterable clearable placeholder="可选（仅需入库行使用）" style="width: 100%">
              <el-option v-for="w in warehouses" :key="w.id" :label="w.whName" :value="w.id" />
            </el-select>
          </el-form-item>
          <el-form-item label="领用部门">
            <el-select v-model="form.receiveDeptId" filterable clearable placeholder="非入库物料领用部门" style="width: 100%">
              <el-option v-for="d in depts" :key="d.id" :label="d.name" :value="d.id" />
            </el-select>
          </el-form-item>
          <el-form-item label="收料/使用人">
            <el-select v-model="form.receiverId" filterable clearable placeholder="收料人或使用人" style="width: 100%">
              <el-option v-for="u in users" :key="u.id" :label="u.nickname || u.username" :value="u.id" />
            </el-select>
          </el-form-item>
          <el-form-item label="整单备注" class="md:col-span-2">
            <el-input v-model="form.remark" placeholder="整单备注" />
          </el-form-item>
        </div>

        <!-- 零散采购购买与报销区块 -->
        <div
          v-if="isSporadic"
          class="mt-2 rounded-md border border-amber-200/80 bg-amber-50/40 px-3 pt-2.5 pb-1"
        >
          <div class="mb-2 flex items-center justify-between text-xs font-medium text-amber-800">
            <span>零散采购渠道与报销信息（非入库物料审核即完结，无需选仓入库）</span>
            <span v-if="extOrderMatches.length" class="text-red-600">
              注意：外部订单号已存在于 {{ extOrderMatches.map((m) => m.billNo).join('、') }}
            </span>
          </div>
          <div class="grid grid-cols-1 gap-x-4 md:grid-cols-4">
            <el-form-item label="采购渠道">
              <el-select v-model="form.platformType" clearable placeholder="淘宝/京东/实体店等" style="width: 100%">
                <el-option v-for="o in PLATFORM_TYPE_OPTIONS" :key="o.value" :label="o.label" :value="o.value" />
              </el-select>
            </el-form-item>
            <el-form-item label="店铺/门店">
              <el-input v-model="form.shopName" placeholder="店铺或门店名称" />
            </el-form-item>
            <el-form-item label="平台单号">
              <el-input v-model="form.extOrderNo" placeholder="电商订单号（失焦防重）" @blur="handleExtOrderNoBlur" />
            </el-form-item>
            <el-form-item label="快递单号">
              <el-input v-model="form.trackingNo" placeholder="物流/快递单号" />
            </el-form-item>
            <el-form-item label="采购人">
              <el-select v-model="form.buyerId" filterable clearable placeholder="实际购买人" style="width: 100%">
                <el-option v-for="u in users" :key="u.id" :label="u.nickname || u.username" :value="u.id" />
              </el-select>
            </el-form-item>
            <el-form-item label="垫付人">
              <el-select v-model="form.payerId" filterable clearable placeholder="个人垫付时填写" style="width: 100%">
                <el-option v-for="u in users" :key="u.id" :label="u.nickname || u.username" :value="u.id" />
              </el-select>
            </el-form-item>
            <el-form-item label="支付方式">
              <el-select v-model="form.payMethod" clearable placeholder="公户/个人垫付/备用金" style="width: 100%">
                <el-option v-for="o in PAY_METHOD_OPTIONS" :key="o.value" :label="o.label" :value="o.value" />
              </el-select>
            </el-form-item>
            <el-form-item label="报销单号">
              <el-input v-model="form.reimburseNo" placeholder="关联财务报销单号" />
            </el-form-item>
          </div>
        </div>
      </el-form>
    </div>

    <!-- 明细与标签页 -->
    <div class="rounded-lg border border-gray-200 bg-white px-4 py-3">
      <el-tabs v-model="activeTab">
        <el-tab-pane label="收料明细" name="items">
          <div class="mb-2 flex flex-wrap items-center justify-between gap-2">
            <div class="flex flex-wrap items-center gap-2">
              <el-button v-if="!readonly && !hasLinkedOrder" type="primary" plain size="small" @click="addLine">添加行</el-button>
              <span v-if="!readonly && hasLinkedOrder" class="text-xs text-amber-600">
                关联采购订单：已锁定供应商与明细物料，仅可调整数量或删行
              </span>
              <span v-if="sourceRef" class="text-xs text-gray-500">
                来源：
                <el-link type="primary" class="!text-xs font-mono" @click="sourceRef.onClick?.()">
                  {{ sourceRef.label }} {{ sourceRef.billNo }}
                </el-link>
              </span>
            </div>
            <div v-if="canViewPurPrice" class="flex items-center gap-2">
              <TaxModeSwitch v-model="form.taxIncluded" :disabled="readonly" @change="handleTaxIncludedChange" />
            </div>
          </div>

          <el-table :data="form.items" border size="small" style="width: 100%">
            <el-table-column type="index" label="#" width="44" align="center" />
            <el-table-column label="物料编码/名称" min-width="200">
              <template #default="{ row }">
                <el-select
                  v-if="!readonly"
                  v-model="row.itemId"
                  filterable
                  :disabled="Boolean(row.poItemId)"
                  :title="row.poItemId ? '关联上游采购订单行，禁止更换物料' : undefined"
                  placeholder="选择物料"
                  style="width: 100%"
                  @change="onSelectItem(row)"
                >
                  <el-option
                    v-for="it in items"
                    :key="it.id"
                    :label="`${it.itemCode} ${it.itemName}${it.spec ? ' (' + it.spec + ')' : ''}`"
                    :value="it.id"
                  />
                </el-select>
                <span v-else>{{ itemMap.get(row.itemId)?.itemCode }} {{ itemMap.get(row.itemId)?.itemName }}</span>
              </template>
            </el-table-column>
            <el-table-column label="需入库" width="88" align="center">
              <template #default="{ row }">
                <el-switch v-if="!readonly" v-model="row.needStock" size="small" />
                <el-tag v-else size="small" :type="row.needStock ? 'primary' : 'info'" effect="light">
                  {{ row.needStock ? '需入库' : '非入库' }}
                </el-tag>
              </template>
            </el-table-column>
            <el-table-column label="收料数量" width="110" align="right">
              <template #default="{ row }">
                <el-input v-if="!readonly" v-model="row.qty" size="small" />
                <span v-else>{{ formatQty(row.qty) }}</span>
              </template>
            </el-table-column>
            <el-table-column label="建议仓库 / 领用部门" min-width="150">
              <template #default="{ row }">
                <template v-if="row.needStock">
                  <el-select v-if="!readonly" v-model="row.warehouseId" clearable filterable placeholder="建议仓库" style="width: 100%">
                    <el-option v-for="w in warehouses" :key="w.id" :label="w.whName" :value="w.id" />
                  </el-select>
                  <span v-else>{{ warehouses.find((w) => w.id === row.warehouseId)?.whName || '-' }}</span>
                </template>
                <template v-else>
                  <el-select v-if="!readonly" v-model="row.receiveDeptId" clearable filterable placeholder="领用部门" style="width: 100%">
                    <el-option v-for="d in depts" :key="d.id" :label="d.name" :value="d.id" />
                  </el-select>
                  <span v-else>{{ depts.find((d) => d.id === row.receiveDeptId)?.name || '直接领用' }}</span>
                </template>
              </template>
            </el-table-column>
            <el-table-column v-if="canViewPurPrice" :label="form.taxIncluded ? '含税单价' : '未税单价'" width="115" align="right">
              <template #default="{ row }">
                <template v-if="!readonly">
                  <el-input v-if="form.taxIncluded" v-model="row.priceWithTax" size="small" />
                  <el-input v-else v-model="row.price" size="small" />
                </template>
                <span v-else>{{ formatPrice(form.taxIncluded ? row.priceWithTax : row.price) }}</span>
              </template>
            </el-table-column>
            <el-table-column v-if="canViewPurPrice" label="税率(%)" width="85" align="right">
              <template #default="{ row }">
                <el-input v-if="!readonly" v-model="row.taxRate" size="small" />
                <span v-else>{{ row.taxRate }}%</span>
              </template>
            </el-table-column>
            <el-table-column v-if="canViewPurPrice" label="含税金额" width="115" align="right">
              <template #default="{ $index }">
                {{ formatMoney(docTotals.lines[$index]?.amountWithTax) }}
              </template>
            </el-table-column>
            <el-table-column v-if="isSporadic" label="商品链接" min-width="150">
              <template #default="{ row }">
                <el-input v-if="!readonly" v-model="row.productUrl" size="small" placeholder="商品 URL" />
                <el-link v-else-if="row.productUrl" :href="row.productUrl" target="_blank" type="primary" :underline="false">查看商品</el-link>
                <span v-else>-</span>
              </template>
            </el-table-column>
            <el-table-column label="备注" min-width="120">
              <template #default="{ row }">
                <el-input v-if="!readonly" v-model="row.remark" size="small" placeholder="行备注" />
                <span v-else>{{ row.remark || '-' }}</span>
              </template>
            </el-table-column>
            <el-table-column v-if="!readonly" label="操作" width="60" align="center" fixed="right">
              <template #default="{ $index }">
                <el-button link type="danger" size="small" :disabled="form.items.length <= 1" @click="removeLine($index)">删除</el-button>
              </template>
            </el-table-column>
          </el-table>

          <!-- 底部汇总条 -->
          <div class="mt-3 flex flex-wrap items-center justify-end gap-5 rounded bg-gray-50 px-4 py-2 text-xs">
            <div v-for="item in footerTotals" :key="item.label" class="flex items-center gap-1.5">
              <span class="text-gray-500">{{ item.label }}:</span>
              <span :class="item.emphasis ? 'text-sm font-semibold text-blue-600' : 'font-medium text-gray-800'">
                {{ item.value }}
              </span>
            </div>
          </div>
        </el-tab-pane>

        <el-tab-pane v-if="form.id" label="凭证附件" name="attachments">
          <DocAttachmentsPanel bill-type="pur_receive" :bill-id="form.id" :readonly="readonly" />
        </el-tab-pane>
        <el-tab-pane v-if="form.id" label="单据追溯" name="trace">
          <DocTraceGraph bill-type="pur_receive" :bill-id="form.id" />
        </el-tab-pane>
        <el-tab-pane v-if="form.id" label="操作日志" name="logs">
          <DocLogsPanel bill-type="pur_receive" :bill-id="form.id" />
        </el-tab-pane>
      </el-tabs>
    </div>

    <DocAuditInfo v-if="currentDoc" :doc="currentDoc" />
  </div>
</template>
