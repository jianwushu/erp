<script setup lang="ts">
/**
 * 采购订单表单主体（新建 / 编辑 / 查看共用，供 edit/index.vue 挂载）。
 * 通过 defineExpose 暴露 handleSave / handleSubmit / isDirty / saving。
 */
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import { hasPerm } from '@/kernel/directives/perm'
import { useAuthStore } from '@/kernel/stores/auth'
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
  unifiedStatusMeta,
  useColumnConfig,
  useFieldPerm,
  type DocSourceRef,
  type DocTotalItem,
} from '@/erp-kit'
import LineChangeDrawer from '../../components/LineChangeDrawer.vue'
import { listItems, pickDefaultWarehouse, unwrapList, type MdmItem } from '@/modules/mdm/api'
import {
  addDaysStr,
  createOrder,
  DOC_STATUS_OPTIONS,
  formatDate,
  formatMoney,
  formatPrice,
  formatQty,
  getOrder,
  listOrderChanges,
  listPurOrgOptions,
  listShipments,
  lookupBestPrice,
  metaOf,
  PRICE_SOURCE_OPTIONS,
  SOURCE_CHANNEL_OPTIONS,
  submitOrder,
  todayStr,
  updateOrder,
  type PurCurrencyOption,
  type PurOrder,
  type PurOrderChange,
  type PurOrgDept,
  type PurOrgUser,
  type PurShipment,
  type PurSupplierOption,
  type PurTaxRateOption,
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
  (e: 'saved', doc: PurOrder): void
  (e: 'loaded', doc: PurOrder | null): void
  (e: 'loading', v: boolean): void
}>()

const router = useRouter()
const authStore = useAuthStore()
const { canViewPurPrice } = useFieldPerm()

const loading = ref(false)
const saving = ref(false)
const refsLoaded = ref(false)
const activeTab = ref('items')

const suppliers = ref<PurSupplierOption[]>([])
const warehouses = ref<PurWarehouseOption[]>([])
const items = ref<MdmItem[]>([])
const currencies = ref<PurCurrencyOption[]>([])
const taxRates = ref<PurTaxRateOption[]>([])
const orgUsers = ref<PurOrgUser[]>([])
const orgDepts = ref<PurOrgDept[]>([])

const currentOrder = ref<PurOrder | null>(null)
const orderChanges = ref<PurOrderChange[]>([])
const linkedShipments = ref<PurShipment[]>([])

const itemMap = computed(() => {
  const m = new Map<string, MdmItem>()
  for (const it of items.value) m.set(it.id, it)
  return m
})

const defaultTaxRate = computed(() => {
  const found = taxRates.value.find((t) => t.isDefault)
  return found ? String(found.rate) : '13'
})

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
  'pur_order_lines',
  [
    { key: 'item', label: '物料编码/名称', group: '核心字段', locked: true },
    { key: 'qty', label: '采购数量', group: '核心字段', locked: true },
    { key: 'executedQty', label: '已入库/待入库', group: '执行与交付', defaultVisible: true },
    { key: 'expectedDate', label: '预计交期', group: '执行与交付', defaultVisible: true },
    { key: 'price', label: '未税单价', group: '价税财务', defaultVisible: true, perm: ERP_FIELD_PERMS.PUR_PRICE },
    { key: 'priceWithTax', label: '含税单价', group: '价税财务', defaultVisible: true, perm: ERP_FIELD_PERMS.PUR_PRICE },
    { key: 'taxRate', label: '税率(%)', group: '价税财务', defaultVisible: true, perm: ERP_FIELD_PERMS.PUR_PRICE },
    { key: 'discountRate', label: '折扣(%)', group: '价税财务', defaultVisible: false, perm: ERP_FIELD_PERMS.PUR_PRICE },
    { key: 'amount', label: '未税金额', group: '价税财务', defaultVisible: true, perm: ERP_FIELD_PERMS.PUR_PRICE },
    { key: 'taxAmount', label: '税额', group: '价税财务', defaultVisible: false, perm: ERP_FIELD_PERMS.PUR_PRICE },
    { key: 'amountWithTax', label: '含税金额', group: '价税财务', defaultVisible: true, perm: ERP_FIELD_PERMS.PUR_PRICE },
    { key: 'remark', label: '行备注', group: '其他信息', defaultVisible: false },
  ],
  [
    { key: 'all', label: '全部', keys: '*' },
    { key: 'compact', label: '精简', keys: ['item', 'qty', 'executedQty', 'priceWithTax', 'amountWithTax'] },
    {
      key: 'finance',
      label: '价税财务',
      keys: ['item', 'qty', 'price', 'priceWithTax', 'taxRate', 'discountRate', 'amount', 'taxAmount', 'amountWithTax'],
    },
    {
      key: 'delivery',
      label: '交货执行',
      keys: ['item', 'qty', 'executedQty', 'expectedDate', 'remark'],
    },
  ],
)

// ==================== 表单状态 ====================

interface FormLine {
  id?: string
  changeStatus?: string
  changeBillNo?: string
  changeCount?: number
  itemId: string
  unitId: string
  qty: string
  price: string
  taxRate: string
  priceWithTax: string
  discountRate: string
  priceSource?: string
  expectedDate: string
  srcType?: string
  srcId?: string | null
  srcLineId?: string | null
  warehouseId: string
  remark: string
}

const form = reactive({
  billDate: todayStr(),
  supplierId: '',
  warehouseId: '',
  buyerId: '',
  requesterId: '',
  requesterDeptId: '',
  currencyCode: 'CNY',
  exchangeRate: '1',
  taxIncluded: true,
  expectedDate: addDaysStr(7),
  extraFee: '0',
  remark: '',
  items: [] as FormLine[],
})

let initialSnapshot = ''

function snapshot(): string {
  return JSON.stringify(form)
}

function emptyLine(): FormLine {
  return {
    itemId: '',
    unitId: '',
    warehouseId: form.warehouseId || '',
    qty: '1',
    price: '0',
    taxRate: defaultTaxRate.value,
    priceWithTax: '0',
    discountRate: '0',
    priceSource: 'manual',
    expectedDate: form.expectedDate || addDaysStr(7),
    remark: '',
  }
}

function resetForCreate() {
  currentOrder.value = null
  orderChanges.value = []
  linkedShipments.value = []
  activeTab.value = 'items'
  emit('loaded', null)
  Object.assign(form, {
    billDate: todayStr(),
    supplierId: '',
    warehouseId: pickDefaultWarehouse(warehouses.value)?.id || '',
    buyerId: authStore.user?.id || '',
    requesterId: '',
    requesterDeptId: '',
    currencyCode: 'CNY',
    exchangeRate: '1',
    taxIncluded: true,
    expectedDate: addDaysStr(7),
    extraFee: '0',
    remark: '',
    items: [emptyLine()],
  })
  initialSnapshot = snapshot()
}

async function loadDoc(id: string) {
  loading.value = true
  emit('loading', true)
  try {
    const detail = await getOrder(id)
    const [chgRes, shipRes] = await Promise.all([
      hasPerm('pur:order_change:list')
        ? listOrderChanges({ orderBillNo: detail.billNo, page: 1, pageSize: 50 }).catch(() => ({
            list: [] as PurOrderChange[],
          }))
        : Promise.resolve({ list: [] as PurOrderChange[] }),
      hasPerm('pur:shipment:list')
        ? listShipments({ orderId: detail.id, page: 1, pageSize: 50 }).catch(() => ({
            list: [] as PurShipment[],
          }))
        : Promise.resolve({ list: [] as PurShipment[] }),
    ])
    currentOrder.value = detail
    orderChanges.value = (chgRes.list || []).filter((c) => c.orderId === detail.id)
    linkedShipments.value = shipRes.list || []
    emit('loaded', detail)
    Object.assign(form, {
      billDate: formatDate(detail.billDate),
      supplierId: detail.supplierId,
      warehouseId: detail.warehouseId || '',
      buyerId: detail.buyerId || '',
      requesterId: detail.requesterId || '',
      requesterDeptId: detail.requesterDeptId || '',
      currencyCode: detail.currencyCode || 'CNY',
      exchangeRate: String(detail.exchangeRate || '1'),
      taxIncluded: detail.taxIncluded,
      expectedDate: detail.expectedDate ? formatDate(detail.expectedDate) : '',
      extraFee: String(detail.extraFee || '0'),
      remark: detail.remark || '',
      items: (detail.items || []).map((it) => ({
        id: it.id,
        changeStatus: it.changeStatus || 'none',
        changeBillNo: it.changeBillNo,
        changeCount: it.changeCount || 0,
        itemId: it.itemId,
        unitId: it.unitId || '',
        qty: String(it.qty || '1'),
        price: String(it.price ?? '0'),
        taxRate: String(it.taxRate ?? defaultTaxRate.value),
        priceWithTax: String(it.priceWithTax ?? '0'),
        discountRate: String(it.discountRate ?? '0'),
        priceSource: it.priceSource || 'manual',
        expectedDate: it.expectedDate ? formatDate(it.expectedDate) : '',
        warehouseId: it.warehouseId || '',
        srcType: it.srcType || '',
        srcId: it.srcId || null,
        srcLineId: it.srcLineId || null,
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
    depts: [],
    suppliers: [],
    taxRates: [],
    currencies: [],
    items: [],
    warehouses: [],
    locations: [],
  }))
  const itemRes = (orgRes?.items || []) as unknown as MdmItem[]
  suppliers.value = orgRes?.suppliers || []
  warehouses.value = orgRes?.warehouses || []
  items.value = unwrapList<MdmItem>(itemRes)
  currencies.value = orgRes?.currencies || []
  taxRates.value = orgRes?.taxRates || []
  orgUsers.value = orgRes?.users || []
  orgDepts.value = orgRes?.depts || []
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

// ==================== 联动与取价 ====================

function onRequesterChange(uid: string) {
  const u = orgUsers.value.find((item) => item.id === uid)
  if (u?.deptId) {
    form.requesterDeptId = u.deptId
  }
}

function warehouseNameOf(whId?: string | null): string {
  if (!whId) return '-'
  return warehouses.value.find((w) => w.id === whId)?.whName || '-'
}

function isNonStockItem(itemId?: string): boolean {
  if (!itemId) return false
  return itemMap.value.get(itemId)?.needStock === false
}

function handleFormWhChange() {
  if (!form.warehouseId) return
  for (const row of form.items) {
    if (isNonStockItem(row.itemId)) continue
    if (!row.warehouseId) {
      row.warehouseId = form.warehouseId
    }
  }
}

function applyDefaultWhToAllLines() {
  if (!form.warehouseId) return
  for (const row of form.items) {
    if (isNonStockItem(row.itemId)) {
      row.warehouseId = ''
      continue
    }
    row.warehouseId = form.warehouseId
  }
  ElMessage.success('已将默认收货仓应用到全部需入库明细行')
}

function onCurrencyChange(code: string) {
  const cur = currencies.value.find((c) => c.currencyCode === code)
  form.exchangeRate = cur ? String(cur.exchangeRate) : '1'
}

async function fillOrderLineBestPrice(line: FormLine, force = false) {
  if (!line.itemId) return
  if (
    !force &&
    Number(line.price || 0) !== 0 &&
    Number(line.priceWithTax || 0) !== 0 &&
    line.priceSource === 'manual'
  ) {
    return
  }
  const targetItemId = line.itemId
  const targetSupplierId = form.supplierId || ''
  const targetQty = line.qty || '1'
  try {
    const res = await lookupBestPrice({
      supplierId: targetSupplierId || undefined,
      itemId: targetItemId,
      qty: targetQty,
      billDate: form.billDate ? `${form.billDate}T00:00:00Z` : undefined,
    })
    if (line.itemId !== targetItemId || (form.supplierId || '') !== targetSupplierId || (line.qty || '1') !== targetQty) return
    if (res.matched && (res.price !== null || res.priceWithTax !== null)) {
      line.price = res.price !== null && res.price !== undefined ? String(res.price) : '0'
      line.taxRate = String(res.taxRate ?? line.taxRate ?? '0')
      line.priceWithTax =
        res.priceWithTax !== null && res.priceWithTax !== undefined ? String(res.priceWithTax) : '0'
      line.priceSource = res.priceSource || 'manual'
      return
    }
    if (force) {
      line.priceSource = 'manual'
    }
  } catch {
    // 查价失败时保留手工录入，不回退使用基础资料参考价
  }
}

function onSupplierChange() {
  for (const line of form.items) {
    if (!line.itemId) continue
    if (
      (Number(line.price || 0) === 0 && Number(line.priceWithTax || 0) === 0) ||
      line.priceSource === 'price_list' ||
      line.priceSource === 'general_price_list' ||
      line.priceSource === 'last_po'
    ) {
      void fillOrderLineBestPrice(line, true)
    }
  }
}

function onItemChange(line: FormLine) {
  const info = itemMap.value.get(line.itemId)
  if (!info) return
  line.unitId = info.baseUnitId || ''
  if (info.needStock === false) {
    line.warehouseId = ''
  } else {
    // 策略 A：物料默认仓优先于表头默认仓
    const nextWh = info.defaultWhId || form.warehouseId || line.warehouseId || ''
    if (nextWh) {
      line.warehouseId = nextWh
    }
  }
  if (Number(line.price || 0) === 0 && Number(line.priceWithTax || 0) === 0) {
    line.priceSource = 'manual'
    void fillOrderLineBestPrice(line, true)
  } else if (line.priceSource !== 'manual') {
    void fillOrderLineBestPrice(line, true)
  }
}

// 数量变化后按新数量重新匹配阶梯价（人工改价的行不覆盖）
function onQtyChange(line: FormLine) {
  if (!line.itemId) return
  if (Number(line.price || 0) === 0 && Number(line.priceWithTax || 0) === 0) {
    void fillOrderLineBestPrice(line, true)
  } else if (line.priceSource !== 'manual') {
    void fillOrderLineBestPrice(line, true)
  }
}

// ==================== 源单与变更 ====================

const sourceRef = computed<DocSourceRef | null>(() => {
  const prNo = currentOrder.value?.sourcePrBillNo
  if (!prNo) return null
  return {
    label: '采购申请',
    billNo: prNo,
    onClick: () => {
      router.push({ path: '/pur/requisition', query: { billNo: prNo } })
    },
  }
})

function canContinueOrder(order?: PurOrder | null): boolean {
  return Boolean(order && (order.status === 'approved' || order.status === 'in_progress'))
}

function goOrderChange(order: PurOrder) {
  router.push({ path: '/pur/order-change/edit', query: { orderId: order.id } })
}

function viewChangeBill(chg: PurOrderChange) {
  router.push({ path: '/pur/order-change/edit', query: { id: chg.id, mode: 'view' } })
}

function changeTypeLabel(t?: string): string {
  if (t === 'add') return '新增'
  if (t === 'cancel') return '取消'
  if (t === 'modify') return '变更'
  return '原始'
}

function changeTypeTag(t?: string): 'success' | 'warning' | 'danger' | 'info' {
  if (t === 'add') return 'success'
  if (t === 'cancel') return 'danger'
  if (t === 'modify') return 'warning'
  return 'info'
}

const lineChangeVisible = ref(false)
const lineChangeLineId = ref('')
const lineChangeLabel = ref('')

function openLineChange(line: FormLine) {
  if (!line.id) return
  const info = itemMap.value.get(line.itemId)
  lineChangeLineId.value = line.id
  lineChangeLabel.value = info ? `${info.itemCode} ${info.itemName}` : ''
  lineChangeVisible.value = true
}

// ==================== 价税合计与保存 ====================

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
        discountRate: l.discountRate || '0',
      })),
    })
  } catch {
    return null
  }
})

const totalQty = computed(() => form.items.reduce((acc, l) => acc + (Number(l.qty) || 0), 0))

const totalBarItems = computed<DocTotalItem[]>(() => {
  const arr: DocTotalItem[] = [
    { label: '明细行数', value: form.items.length },
    { label: '总数量', value: formatQty(totalQty.value) },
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

async function save(): Promise<PurOrder | null> {
  if (!form.supplierId) {
    ElMessage.warning('请选择供应商')
    return null
  }
  const validLines = form.items.filter((l) => l.itemId && Number(l.qty) > 0)
  if (!validLines.length) {
    ElMessage.warning('请至少录入一条有效采购明细')
    return null
  }
  saving.value = true
  try {
    const payload = {
      billDate: `${form.billDate}T00:00:00Z`,
      supplierId: form.supplierId,
      warehouseId: form.warehouseId || null,
      buyerId: form.buyerId || null,
      requesterId: form.requesterId || null,
      requesterDeptId: form.requesterDeptId || null,
      currencyCode: form.currencyCode,
      exchangeRate: form.exchangeRate || '1',
      taxIncluded: form.taxIncluded,
      expectedDate: form.expectedDate ? `${form.expectedDate}T00:00:00Z` : null,
      extraFee: form.extraFee || '0',
      remark: form.remark,
      items: validLines.map((l) => ({
        itemId: l.itemId,
        unitId: l.unitId || undefined,
        qty: l.qty,
        price: l.price || '0',
        taxRate: l.taxRate || '0',
        priceWithTax: l.priceWithTax || '0',
        discountRate: l.discountRate || '0',
        priceSource: l.priceSource || undefined,
        expectedDate: l.expectedDate ? `${l.expectedDate}T00:00:00Z` : null,
        warehouseId: isNonStockItem(l.itemId) ? null : l.warehouseId || null,
        srcType: l.srcType || undefined,
        srcId: l.srcId || null,
        srcLineId: l.srcLineId || null,
        remark: l.remark,
      })),
    }
    let res: PurOrder
    if (!props.docId) {
      res = await createOrder(payload)
      ElMessage.success('采购订单创建成功')
    } else {
      res = await updateOrder(props.docId, payload)
      ElMessage.success('采购订单已更新')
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

async function handleSubmit(): Promise<boolean> {
  if (!props.docId || !currentOrder.value) return false
  await ElMessageBox.confirm(
    `确认提交采购订单「${currentOrder.value.billNo}」审批？提交后将按审批流规则流转给对应审批人。`,
    '提交审批',
  )
  const res = props.readonly ? currentOrder.value : await save()
  if (!res) return false
  const submitRes = await submitOrder(props.docId)
  ElMessage.success(submitRes.docStatus === 'pending' ? '已提交审批，等待审批人处理' : '无审批流，已直接审核通过')
  emit('saved', res)
  return true
}

function isDirty(): boolean {
  if (props.readonly) return false
  return snapshot() !== initialSnapshot
}

defineExpose({ handleSave, handleSubmit, isDirty, saving })
</script>

<template>
  <div v-loading="loading" class="space-y-3">
    <el-alert
      v-if="currentOrder?.closed && currentOrder?.closeReason"
      type="info"
      :closable="false"
      show-icon
      :title="`已关闭：${currentOrder.closeReason}`"
    />

    <!-- 表头卡片 -->
    <div class="rounded-lg border border-gray-200 bg-white px-4 pt-3.5 pb-3">
      <el-form :model="form" label-width="84px" size="small" :disabled="readonly">
        <div class="grid grid-cols-1 gap-x-4 md:grid-cols-4">
          <el-form-item label="供应商" required>
            <el-select v-model="form.supplierId" filterable placeholder="选择供应商" style="width: 100%" @change="onSupplierChange">
              <el-option v-for="s in suppliers" :key="s.id" :label="`${s.supplierCode} ${s.supplierName}`" :value="s.id" />
            </el-select>
          </el-form-item>
          <el-form-item label="订单日期">
            <el-date-picker v-model="form.billDate" type="date" value-format="YYYY-MM-DD" style="width: 100%" />
          </el-form-item>
          <el-form-item label="默认收货仓">
            <div class="flex w-full items-center gap-1">
              <el-select v-model="form.warehouseId" filterable clearable placeholder="选择仓库" style="flex: 1" @change="handleFormWhChange">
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
          <el-form-item label="预计交期">
            <el-date-picker v-model="form.expectedDate" type="date" value-format="YYYY-MM-DD" style="width: 100%" />
          </el-form-item>
          <el-form-item label="需求部门">
            <el-select v-model="form.requesterDeptId" filterable clearable placeholder="选择需求部门" style="width: 100%">
              <el-option v-for="d in orgDepts" :key="d.id" :label="d.name" :value="d.id" />
            </el-select>
          </el-form-item>
          <el-form-item label="需求人">
            <el-select
              v-model="form.requesterId"
              filterable
              clearable
              placeholder="选择需求人"
              style="width: 100%"
              @change="onRequesterChange"
            >
              <el-option
                v-for="u in orgUsers"
                :key="u.id"
                :label="`${u.nickname || u.username}${u.deptName ? '（' + u.deptName + '）' : ''}`"
                :value="u.id"
              />
            </el-select>
          </el-form-item>
          <el-form-item label="采购员">
            <el-select v-model="form.buyerId" filterable clearable placeholder="默认当前采购员" style="width: 100%">
              <el-option
                v-for="u in orgUsers"
                :key="u.id"
                :label="`${u.nickname || u.username}${u.deptName ? '（' + u.deptName + '）' : ''}`"
                :value="u.id"
              />
            </el-select>
          </el-form-item>
          <el-form-item v-if="canViewPurPrice" label="币种">
            <el-select v-model="form.currencyCode" style="width: 100%" @change="onCurrencyChange">
              <el-option v-for="c in currencies" :key="c.currencyCode" :label="`${c.currencyCode} ${c.currencyName}`" :value="c.currencyCode" />
              <el-option v-if="!currencies.length" label="CNY 人民币" value="CNY" />
            </el-select>
          </el-form-item>
          <el-form-item v-if="canViewPurPrice" label="汇率">
            <el-input v-model="form.exchangeRate" />
          </el-form-item>
          <el-form-item v-if="canViewPurPrice" label="运费/杂费">
            <el-input v-model="form.extraFee" placeholder="含税杂费" />
          </el-form-item>
          <el-form-item label="整单备注" class="md:col-span-2">
            <el-input v-model="form.remark" placeholder="备注说明" />
          </el-form-item>
        </div>
      </el-form>
      <div
        v-if="sourceRef || currentOrder"
        class="mt-1.5 flex flex-wrap items-center gap-4 border-t border-gray-100 pt-2.5 text-xs text-gray-500"
      >
        <span v-if="sourceRef">
          源单：
          <el-link type="primary" class="!text-xs font-mono" @click="sourceRef.onClick?.()">
            {{ sourceRef.label }} {{ sourceRef.billNo }}
          </el-link>
        </span>
        <span v-if="currentOrder">
          来源：<b class="font-medium text-gray-700">{{ metaOf(SOURCE_CHANNEL_OPTIONS, currentOrder.sourceChannel || 'manual').label }}</b>
        </span>
      </div>
    </div>

    <!-- 表体页签区 -->
    <div class="rounded-lg border border-gray-200 bg-white px-4 py-3">
      <el-tabs v-model="activeTab" class="erp-doc-body-tabs">
        <el-tab-pane label="单据明细" name="items">
          <div class="mb-2.5 flex flex-wrap items-center justify-between gap-2">
            <div class="flex flex-wrap items-center gap-2">
              <el-button
                v-if="!readonly && !currentOrder?.sourcePrId && !form.items.some((l) => Boolean(l.srcId || l.srcLineId))"
                size="small"
                type="primary"
                plain
                @click="form.items.push(emptyLine())"
              >
                + 添加明细行
              </el-button>
              <span v-if="!readonly && (currentOrder?.sourcePrId || form.items.some((l) => Boolean(l.srcId || l.srcLineId)))" class="text-xs text-amber-600">
                关联上游源单：已锁定明细物料，禁止追加无源行
              </span>
              <TaxModeSwitch
                v-model="form.taxIncluded"
                :perm="ERP_FIELD_PERMS.PUR_PRICE"
                :disabled="readonly"
                @change="(_, prev) => syncPricesOnTaxModeChange(form.items, prev, undefined, form.exchangeRate)"
              />
              <span v-if="canViewPurPrice" class="text-xs text-gray-400">· 币种 {{ form.currencyCode }}</span>
            </div>
            <DocColumnSelector
              v-model="lineVisibleKeys"
              :columns="lineColumns"
              :presets="linePresets"
              :active-preset="lineActivePreset"
              @apply-preset="applyLinePreset"
              @reset="resetLineColumns"
            />
          </div>

          <el-table :data="form.items" border stripe size="small">
            <el-table-column type="index" label="#" width="45" align="center" />
            <el-table-column label="物料" min-width="200">
              <template #default="{ row }">
                <el-select
                  v-model="row.itemId"
                  filterable
                  placeholder="选择物料"
                  :disabled="readonly || Boolean(row.srcLineId)"
                  :title="row.srcLineId ? '关联上游源单行，禁止更换物料' : undefined"
                  style="width: 100%"
                  @change="onItemChange(row)"
                >
                  <el-option v-for="it in items" :key="it.id" :label="`${it.itemCode} ${it.itemName}`" :value="it.id" />
                </el-select>
              </template>
            </el-table-column>
            <el-table-column v-if="readonly" label="变更状态" width="100" align="center">
              <template #default="{ row }">
                <el-tag
                  v-if="row.changeStatus && row.changeStatus !== 'none'"
                  :type="changeTypeTag(row.changeStatus)"
                  size="small"
                  class="cursor-pointer"
                  @click="openLineChange(row)"
                >
                  {{ changeTypeLabel(row.changeStatus) }}
                  <span v-if="(row.changeCount || 0) > 1">({{ row.changeCount }})</span>
                </el-tag>
                <span v-else class="text-gray-400">原始</span>
              </template>
            </el-table-column>
            <el-table-column label="收货仓库" width="155">
              <template #default="{ row }">
                <template v-if="readonly">
                  <el-tag v-if="isNonStockItem(row.itemId)" size="small" type="info" effect="plain">非入库</el-tag>
                  <span v-else>{{ warehouseNameOf(row.warehouseId) }}</span>
                </template>
                <el-select
                  v-else
                  v-model="row.warehouseId"
                  filterable
                  clearable
                  :disabled="isNonStockItem(row.itemId)"
                  :placeholder="isNonStockItem(row.itemId) ? '非入库无需选仓' : '默认/指定仓库'"
                  size="small"
                  style="width: 100%"
                >
                  <el-option v-for="w in warehouses" :key="w.id" :label="w.whName" :value="w.id" />
                </el-select>
              </template>
            </el-table-column>
            <el-table-column label="数量" width="100" align="right">
              <template #default="{ row }">
                <el-input v-if="!readonly" v-model="row.qty" size="small" @change="onQtyChange(row)" />
                <span v-else class="tabular-nums font-medium">{{ formatQty(row.qty) }}</span>
              </template>
            </el-table-column>
            <el-table-column v-if="readonly && isColVisible('executedQty')" label="已入库 / 待入库" width="130" align="right">
              <template #default="{ $index }">
                <span class="tabular-nums text-emerald-700">{{ formatQty(currentOrder?.items?.[$index]?.executedQty) }}</span>
                <span class="mx-1 text-gray-400">/</span>
                <span class="tabular-nums text-amber-700">
                  {{ formatQty(Math.max(0, Number(currentOrder?.items?.[$index]?.qty || 0) - Number(currentOrder?.items?.[$index]?.executedQty || 0))) }}
                </span>
              </template>
            </el-table-column>
            <el-table-column v-if="isColVisible('expectedDate')" label="预计交期" width="135">
              <template #default="{ row }">
                <el-date-picker
                  v-if="!readonly"
                  v-model="row.expectedDate"
                  type="date"
                  value-format="YYYY-MM-DD"
                  size="small"
                  style="width: 100%"
                />
                <span v-else class="tabular-nums">{{ row.expectedDate || '-' }}</span>
              </template>
            </el-table-column>
            <el-table-column v-if="canViewPurPrice" label="参考采购价(未税)" width="100" align="right">
              <template #default="{ row }">
                <span class="font-mono text-gray-400">
                  {{ itemMap.get(row.itemId)?.refPurPrice !== null && itemMap.get(row.itemId)?.refPurPrice !== undefined ? formatPrice(itemMap.get(row.itemId)?.refPurPrice) : '-' }}
                </span>
              </template>
            </el-table-column>
            <el-table-column v-if="canViewPurPrice" label="价格来源" width="105" align="center">
              <template #default="{ row }">
                <el-tag :type="metaOf(PRICE_SOURCE_OPTIONS, row.priceSource || 'manual').tagType" size="small" effect="plain">
                  {{ metaOf(PRICE_SOURCE_OPTIONS, row.priceSource || 'manual').label }}
                </el-tag>
              </template>
            </el-table-column>
            <el-table-column v-if="canViewPurPrice && isColVisible('price')" label="未税单价" width="115" align="right">
              <template #default="{ row, $index }">
                <el-input v-if="!form.taxIncluded && !readonly" v-model="row.price" size="small" @input="row.priceSource = 'manual'" />
                <span v-else class="tabular-nums">{{ formatPrice(localPricing?.lines[$index]?.price ?? row.price) }}</span>
              </template>
            </el-table-column>
            <el-table-column v-if="canViewPurPrice && isColVisible('priceWithTax')" label="含税单价" width="115" align="right">
              <template #default="{ row, $index }">
                <el-input v-if="form.taxIncluded && !readonly" v-model="row.priceWithTax" size="small" @input="row.priceSource = 'manual'" />
                <span v-else class="tabular-nums">{{ formatPrice(localPricing?.lines[$index]?.priceWithTax ?? row.priceWithTax) }}</span>
              </template>
            </el-table-column>
            <el-table-column v-if="isColVisible('taxRate')" label="税率%" width="80" align="right">
              <template #default="{ row }">
                <el-input v-if="!readonly" v-model="row.taxRate" size="small" />
                <span v-else class="tabular-nums">{{ row.taxRate }}%</span>
              </template>
            </el-table-column>
            <el-table-column v-if="isColVisible('discountRate')" label="折扣%" width="75" align="right">
              <template #default="{ row }">
                <el-input v-if="!readonly" v-model="row.discountRate" size="small" />
                <span v-else class="tabular-nums">{{ row.discountRate || 0 }}%</span>
              </template>
            </el-table-column>
            <el-table-column v-if="canViewPurPrice && isColVisible('amount')" label="未税金额" width="110" align="right">
              <template #default="{ $index }">
                <span class="tabular-nums">{{ formatMoney(localPricing?.lines[$index]?.amount) }}</span>
              </template>
            </el-table-column>
            <el-table-column v-if="canViewPurPrice && isColVisible('taxAmount')" label="税额" width="95" align="right">
              <template #default="{ $index }">
                <span class="tabular-nums text-gray-500">{{ formatMoney(localPricing?.lines[$index]?.taxAmount) }}</span>
              </template>
            </el-table-column>
            <el-table-column v-if="canViewPurPrice && isColVisible('amountWithTax')" label="含税金额" width="115" align="right">
              <template #default="{ $index }">
                <span class="font-medium tabular-nums">{{ formatMoney(localPricing?.lines[$index]?.amountWithTax) }}</span>
              </template>
            </el-table-column>
            <el-table-column v-if="isColVisible('remark')" label="行备注" min-width="130">
              <template #default="{ row }">
                <el-input v-if="!readonly" v-model="row.remark" size="small" placeholder="备注" />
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

        <el-tab-pane v-if="currentOrder && canViewPurPrice" label="预估 vs 实际偏差" name="variance">
          <div class="grid grid-cols-2 gap-4 rounded-lg border border-gray-100 bg-gray-50 p-4 text-sm md:grid-cols-4">
            <div>
              <div class="text-xs text-gray-500">提交固化预计花费(含税)</div>
              <div class="mt-1 text-base font-bold tabular-nums">¥{{ formatMoney(currentOrder.estAmountWithTax) }}</div>
            </div>
            <div>
              <div class="text-xs text-gray-500">已入库金额(含税)</div>
              <div class="mt-1 text-base font-semibold tabular-nums text-blue-700">
                ¥{{ formatMoney(currentOrder.actualReceiptAmountWithTax) }}
              </div>
            </div>
            <div>
              <div class="text-xs text-gray-500">已退料金额(含税)</div>
              <div class="mt-1 text-base font-semibold tabular-nums text-amber-700">
                ¥{{ formatMoney(currentOrder.actualReturnAmountWithTax) }}
              </div>
            </div>
            <div>
              <div class="text-xs text-gray-500">实际净花费(含税)</div>
              <div class="mt-1 text-base font-bold tabular-nums text-emerald-700">
                ¥{{ formatMoney(currentOrder.actualNetSpendWithTax) }}
              </div>
            </div>
          </div>
        </el-tab-pane>

        <el-tab-pane v-if="currentOrder" name="changes">
          <template #label>
            <span>变更记录</span>
            <el-tag v-if="orderChanges.length" size="small" type="warning" round class="ml-1">
              {{ orderChanges.length }}
            </el-tag>
          </template>
          <div class="mb-2 flex items-center justify-between">
            <span class="text-xs text-gray-500">共关联 {{ orderChanges.length }} 张采购订单变更单</span>
            <el-button
              v-if="canContinueOrder(currentOrder) && hasPerm('pur:order_change:add')"
              size="small"
              type="warning"
              plain
              @click="goOrderChange(currentOrder)"
            >
              + 发起新变更
            </el-button>
          </div>
          <el-empty v-if="!orderChanges.length" description="本订单暂无变更记录" :image-size="60" />
          <el-table v-else :data="orderChanges" border size="small">
            <el-table-column prop="changeSeq" label="次序" width="75" align="center">
              <template #default="{ row }">第 {{ row.changeSeq }} 次</template>
            </el-table-column>
            <el-table-column prop="billNo" label="变更单号" width="165">
              <template #default="{ row }">
                <el-link type="primary" @click="viewChangeBill(row)">{{ row.billNo }}</el-link>
              </template>
            </el-table-column>
            <el-table-column label="变更日期" width="105">
              <template #default="{ row }">{{ formatDate(row.billDate) }}</template>
            </el-table-column>
            <el-table-column label="数量变化" width="150" align="right">
              <template #default="{ row }">
                <span class="tabular-nums">{{ formatQty(row.oldTotalQty) }} → {{ formatQty(row.newTotalQty) }}</span>
              </template>
            </el-table-column>
            <el-table-column v-if="canViewPurPrice" label="含税总额变化" width="190" align="right">
              <template #default="{ row }">
                <span class="tabular-nums">¥{{ formatMoney(row.oldAmountWithTax) }} → ¥{{ formatMoney(row.newAmountWithTax) }}</span>
              </template>
            </el-table-column>
            <el-table-column prop="changeReason" label="变更原因" min-width="150" show-overflow-tooltip />
            <el-table-column label="状态" width="90" align="center">
              <template #default="{ row }">
                <el-tag :type="metaOf(DOC_STATUS_OPTIONS, row.docStatus).tagType" size="small">
                  {{ metaOf(DOC_STATUS_OPTIONS, row.docStatus).label }}
                </el-tag>
              </template>
            </el-table-column>
          </el-table>
        </el-tab-pane>

        <el-tab-pane v-if="currentOrder" name="shipments">
          <template #label>
            <span>发运与签收</span>
            <el-badge v-if="linkedShipments.length" :value="linkedShipments.length" type="primary" class="ml-1" />
          </template>
          <div class="mb-2 flex items-center justify-between">
            <span class="text-xs text-gray-500">关联采购发运与到货签收记录（支持单订单多运单与多单合发）</span>
            <el-button
              v-if="currentOrder.docStatus === 'approved' && !currentOrder.closed && hasPerm('pur:shipment:add')"
              size="small"
              type="primary"
              plain
              @click="router.push({ path: '/logistics/pur-shipment/edit', query: { supplierId: currentOrder.supplierId, orderId: currentOrder.id } })"
            >
              + 下推发运
            </el-button>
          </div>
          <el-empty v-if="!linkedShipments.length" description="暂无采购发运记录" :image-size="60" />
          <el-table v-else :data="linkedShipments" border size="small">
            <el-table-column prop="shipmentNo" label="发运单号" width="165">
              <template #default="{ row }">
                <el-link
                  type="primary"
                  class="font-mono text-xs"
                  @click="router.push({ path: '/logistics/pur-shipment/edit', query: { id: row.id, mode: 'view' } })"
                >
                  {{ row.shipmentNo }}
                </el-link>
              </template>
            </el-table-column>
            <el-table-column prop="carrier" label="承运商" min-width="120" show-overflow-tooltip>
              <template #default="{ row }">{{ row.carrier || '-' }}</template>
            </el-table-column>
            <el-table-column prop="trackingNo" label="物流单号" min-width="150" show-overflow-tooltip>
              <template #default="{ row }">
                <span class="font-mono text-xs">{{ row.trackingNo || '-' }}</span>
              </template>
            </el-table-column>
            <el-table-column label="预计到货日" width="115">
              <template #default="{ row }">{{ row.expectedArrivalAt ? formatDate(row.expectedArrivalAt) : '-' }}</template>
            </el-table-column>
            <el-table-column label="状态" width="95" align="center">
              <template #default="{ row }">
                <el-tag :type="unifiedStatusMeta(row.status, row.statusLabel, row.statusTag).tagType" size="small">
                  {{ unifiedStatusMeta(row.status, row.statusLabel, row.statusTag).label }}
                </el-tag>
              </template>
            </el-table-column>
            <el-table-column prop="remark" label="备注" min-width="140" show-overflow-tooltip />
          </el-table>
        </el-tab-pane>

        <el-tab-pane v-if="currentOrder" label="凭证附件" name="attachments">
          <DocAttachmentsPanel
            v-if="activeTab === 'attachments'"
            bill-type="pur_order"
            :bill-id="currentOrder.id"
            :bill-no="currentOrder.billNo"
          />
        </el-tab-pane>

        <el-tab-pane v-if="currentOrder" label="关联追溯" name="trace">
          <DocTraceGraph v-if="activeTab === 'trace'" bill-type="pur_order" :bill-id="currentOrder.id" embedded />
        </el-tab-pane>

        <el-tab-pane v-if="currentOrder" label="操作日志" name="logs">
          <DocLogsPanel v-if="activeTab === 'logs'" bill-type="pur_order" :bill-id="currentOrder.id" />
        </el-tab-pane>
      </el-tabs>

      <DocAuditInfo v-if="currentOrder" :doc="currentOrder" />
    </div>

    <LineChangeDrawer
      v-model="lineChangeVisible"
      src-type="pur_order"
      :src-line-id="lineChangeLineId"
      :item-label="lineChangeLabel"
    />
  </div>
</template>

<style scoped>
.erp-doc-body-tabs :deep(.el-tabs__header) {
  margin-bottom: 12px;
}
</style>
