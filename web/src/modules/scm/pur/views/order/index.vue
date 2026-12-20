<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import { ArrowDown, Download, Plus, Refresh, Search, Upload } from '@element-plus/icons-vue'
import { hasPerm } from '@/kernel/directives/perm'
import { useAuthStore } from '@/kernel/stores/auth'
import { useTable } from '@/kernel/composables/useTable'
import {
  calcDocPricing,
  DocColumnSelector,
  DocFormDrawer,
  DocTraceDrawer,
  ERP_FIELD_PERMS,
  ImpExpDialog,
  ListPageLayout,
  syncPricesOnTaxModeChange,
  TaxModeSwitch,
  buildUnifiedStatusOptions,
  unifiedStatusMeta,
  useColumnConfig,
  useFieldPerm,
  useRowActionColWidth,
  type ColumnDef,
  type DocSourceRef,
  type DocTabItem,
  type DocTotalItem,
} from '@/erp-kit'
import LineChangeDrawer from '../../components/LineChangeDrawer.vue'
import { useBillNoQuery } from '../../../components/useBillNoQuery'
import {
  listItems,
  pickDefaultWarehouse,
  unwrapList,
  type MdmItem,
} from '@/modules/mdm/api'
import { exportProvider } from '@/modules/platform/api'
import {
  addDaysStr,
  closeOrder,
  createOrder,
  deleteOrder,
  DOC_STATUS_OPTIONS,
  formatDate,
  formatMoney,
  formatPrice,
  formatQty,
  getOrder,
  listOrderChanges,
  listOrders,
  listPurOrgOptions,
  lookupBestPrice,
  metaOf,
  PRICE_SOURCE_OPTIONS,
  pushOrderToReceipt,
  reopenOrder,
  SOURCE_CHANNEL_OPTIONS,
  submitOrder,
  todayStr,
  unauditOrder,
  updateOrder,
  type PurCurrencyOption,
  type PurOrder,
  type PurOrderChange,
  type PurOrgDept,
  type PurOrgUser,
  type PurSupplierOption,
  type PurTaxRateOption,
  type PurWarehouseOption,
} from '../../api'

const router = useRouter()
const authStore = useAuthStore()
const { canViewPurPrice } = useFieldPerm()

const suppliers = ref<PurSupplierOption[]>([])
const warehouses = ref<PurWarehouseOption[]>([])
const items = ref<MdmItem[]>([])
const currencies = ref<PurCurrencyOption[]>([])
const taxRates = ref<PurTaxRateOption[]>([])
const orgUsers = ref<PurOrgUser[]>([])
const orgDepts = ref<PurOrgDept[]>([])

const itemMap = computed(() => {
  const m = new Map<string, MdmItem>()
  for (const it of items.value) m.set(it.id, it)
  return m
})

const defaultTaxRate = computed(() => {
  const found = taxRates.value.find((t) => t.isDefault)
  return found ? String(found.rate) : '13'
})

const {
  list: rows,
  total,
  loading,
  page,
  pageSize,
  query,
  load: refresh,
  search,
  reset,
} = useTable<PurOrder>(listOrders, {
  billNo: '',
  supplierId: '',
  requesterDeptId: '',
  requesterKeyword: '',
  status: '',
})

async function loadRefs() {
  const [itemRes, orgRes] = await Promise.all([
    listItems({ page: 1, pageSize: 500 }),
    listPurOrgOptions().catch(() => ({
      users: [],
      depts: [],
      suppliers: [],
      taxRates: [],
      currencies: [],
      items: [],
      warehouses: [],
      locations: [],
    })),
  ])
  suppliers.value = orgRes?.suppliers || []
  warehouses.value = orgRes?.warehouses || []
  items.value = unwrapList<MdmItem>(itemRes)
  currencies.value = orgRes?.currencies || []
  taxRates.value = orgRes?.taxRates || []
  orgUsers.value = orgRes?.users || []
  orgDepts.value = orgRes?.depts || []
}

useBillNoQuery(query, search)

onMounted(() => {
  loadRefs()
  refresh()
})

const ORDER_STATUS_OPTIONS = buildUnifiedStatusOptions({
  approved: '待收货',
  in_progress: '部分收货',
  done: '已收货',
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

// ==================== 6 段式编辑 / 详情抽屉 ====================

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

const drawerVisible = ref(false)
const drawerLoading = ref(false)
const drawerMode = ref<'create' | 'edit' | 'view'>('create')
const saving = ref(false)
const editingId = ref('')
const currentOrder = ref<PurOrder | null>(null)
const orderChanges = ref<PurOrderChange[]>([])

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

function onRequesterChange(uid: string) {
  const u = orgUsers.value.find((item) => item.id === uid)
  if (u?.deptId) {
    form.requesterDeptId = u.deptId
  }
}

const sourceRef = computed<DocSourceRef | null>(() => {
  const prNo = currentOrder.value?.sourcePrBillNo
  if (!prNo) return null
  return {
    label: '采购申请',
    billNo: prNo,
    onClick: () => {
      drawerVisible.value = false
      router.push({ path: '/pur/requisition', query: { billNo: prNo } })
    },
  }
})

const bodyTabs = computed<DocTabItem[]>(() => {
  if (drawerMode.value === 'create' || !currentOrder.value) return []
  const tabs: DocTabItem[] = []
  if (canViewPurPrice.value) {
    tabs.push({ name: 'variance', label: '预估 vs 实际偏差' })
  }
  tabs.push({
    name: 'changes',
    label: '变更记录',
    badge: orderChanges.value.length || undefined,
  })
  return tabs
})

const changeStatusMeta = computed(() => {
  if (!orderChanges.value.length) return { label: '', type: 'info' as const }
  const pending = orderChanges.value.find((c) => c.docStatus === 'pending' || c.docStatus === 'draft')
  const approvedCount = orderChanges.value.filter((c) => c.docStatus === 'approved').length
  if (pending) {
    return {
      label: pending.docStatus === 'pending' ? '变更审批中' : '有草稿变更',
      type: 'warning' as const,
    }
  }
  if (approvedCount > 0) {
    return { label: `已变更 ${approvedCount} 次`, type: 'warning' as const }
  }
  return { label: '', type: 'info' as const }
})

const statusMeta = computed(() => {
  if (!currentOrder.value) return { label: '', tagType: 'info' as const }
  const m = unifiedStatusMeta(currentOrder.value.status, currentOrder.value.statusLabel, currentOrder.value.statusTag)
  return { label: m.label, tagType: m.tagType }
})

/** 已审核、未关闭且未执行完毕（待收货/部分收货）的采购订单才允许发起变更或手工关闭。 */
function canContinueOrder(order?: PurOrder | null): boolean {
  return Boolean(order && (order.status === 'approved' || order.status === 'in_progress'))
}

/** 已审核、未关闭且仍有剩余可入库数量的采购订单允许下推入库。 */
function canPushOrder(order?: PurOrder | null): boolean {
  return Boolean(
    order && (order.status === 'approved' || order.status === 'in_progress') && Number(order.remainQty || 0) > 0,
  )
}

function warehouseNameOf(whId?: string | null): string {
  if (!whId) return '-'
  return warehouses.value.find((w) => w.id === whId)?.whName || '-'
}

function formatDocWarehouses(row: { warehouseName?: string; warehouseNames?: string[] }): { text: string; tip: string } {
  const names = (row.warehouseNames || []).filter(Boolean)
  if (names.length > 1) {
    return { text: `${names[0]} 等 ${names.length} 仓`, tip: names.join('、') }
  }
  const single = names[0] || row.warehouseName || '-'
  return { text: single, tip: single }
}

function handleFormWhChange() {
  if (!form.warehouseId) return
  for (const row of form.items) {
    if (!row.warehouseId) {
      row.warehouseId = form.warehouseId
    }
  }
}

function applyDefaultWhToAllLines() {
  if (!form.warehouseId) return
  for (const row of form.items) {
    row.warehouseId = form.warehouseId
  }
  ElMessage.success('已将默认收货仓应用到全部明细行')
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

function openCreate() {
  drawerMode.value = 'create'
  editingId.value = ''
  currentOrder.value = null
  orderChanges.value = []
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
  drawerVisible.value = true
}

async function openDetail(row: PurOrder, mode: 'edit' | 'view') {
  drawerMode.value = mode
  editingId.value = row.id
  drawerVisible.value = true
  drawerLoading.value = true
  try {
    const [detail, chgRes] = await Promise.all([
      getOrder(row.id),
      listOrderChanges({ orderBillNo: row.billNo, page: 1, pageSize: 50 }).catch(() => ({ list: [] as PurOrderChange[] })),
    ])
    currentOrder.value = detail
    orderChanges.value = (chgRes.list || []).filter((c) => c.orderId === detail.id)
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
  } finally {
    drawerLoading.value = false
  }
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
  try {
    const res = await lookupBestPrice({
      supplierId: targetSupplierId || undefined,
      itemId: targetItemId,
      qty: line.qty || '1',
      billDate: form.billDate ? `${form.billDate}T00:00:00Z` : undefined,
    })
    if (line.itemId !== targetItemId || (form.supplierId || '') !== targetSupplierId) return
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
  // 策略 A：物料默认仓优先于表头默认仓
  const nextWh = info.defaultWhId || form.warehouseId || line.warehouseId || ''
  if (nextWh) {
    line.warehouseId = nextWh
  }
  if (Number(line.price || 0) === 0 && Number(line.priceWithTax || 0) === 0) {
    line.priceSource = 'manual'
    void fillOrderLineBestPrice(line, true)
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
        discountRate: l.discountRate || '0',
      })),
    })
  } catch {
    return null
  }
})

const totalQty = computed(() =>
  form.items.reduce((acc, l) => acc + (Number(l.qty) || 0), 0),
)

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

async function handleSave() {
  if (!form.supplierId) {
    ElMessage.warning('请选择供应商')
    return
  }
  const validLines = form.items.filter((l) => l.itemId && Number(l.qty) > 0)
  if (!validLines.length) {
    ElMessage.warning('请至少录入一条有效采购明细')
    return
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
        warehouseId: l.warehouseId || null,
        srcType: l.srcType || undefined,
        srcId: l.srcId || null,
        srcLineId: l.srcLineId || null,
        remark: l.remark,
      })),
    }
    if (drawerMode.value === 'create') {
      await createOrder(payload)
      ElMessage.success('采购订单创建成功')
    } else {
      await updateOrder(editingId.value, payload)
      ElMessage.success('采购订单已更新')
    }
    drawerVisible.value = false
    refresh()
  } finally {
    saving.value = false
  }
}

async function reloadCurrentIfOpen(id: string) {
  if (drawerVisible.value && currentOrder.value?.id === id) {
    await openDetail(currentOrder.value, 'view')
  }
}

async function handleSubmit(row: PurOrder) {
  await ElMessageBox.confirm(
    `确认提交采购订单「${row.billNo}」审批？提交后将按审批流规则流转给对应审批人。`,
    '提交审批',
  )
  const res = await submitOrder(row.id)
  ElMessage.success(res.docStatus === 'pending' ? '已提交审批，等待审批人处理' : '无审批流，已直接审核通过')
  refresh()
  await reloadCurrentIfOpen(row.id)
}

async function handleUnaudit(row: PurOrder) {
  await ElMessageBox.confirm(`确认反审核采购订单「${row.billNo}」？`, '反审核确认')
  await unauditOrder(row.id)
  ElMessage.success('已反审核')
  refresh()
  await reloadCurrentIfOpen(row.id)
}

async function handleClose(row: PurOrder) {
  const { value } = await ElMessageBox.prompt(
    `请输入关闭原因（选填）。关闭后剩余未收货数量将不再接收，之后可重新打开。`,
    `关闭采购订单 ${row.billNo}`,
    { inputPlaceholder: '例如：供应商尾料不再交货' },
  )
  await closeOrder(row.id, { reason: value || '' })
  ElMessage.success('订单已关闭')
  refresh()
  await reloadCurrentIfOpen(row.id)
}

async function handleReopen(row: PurOrder) {
  await ElMessageBox.confirm(`确认重新打开采购订单「${row.billNo}」？重新打开后剩余未收货数量可继续入库。`, '重新打开确认', {
    type: 'warning',
  })
  await reopenOrder(row.id)
  ElMessage.success('订单已重新打开')
  refresh()
  await reloadCurrentIfOpen(row.id)
}

async function handleDelete(row: PurOrder) {
  await ElMessageBox.confirm(`确认删除草稿采购订单「${row.billNo}」？`, '删除确认', { type: 'warning' })
  await deleteOrder(row.id)
  ElMessage.success('已删除')
  if (drawerVisible.value && currentOrder.value?.id === row.id) {
    drawerVisible.value = false
  }
  refresh()
}

// ==================== 下推采购入库单 ====================

const pushDialogVisible = ref(false)
const pushOrderRow = ref<PurOrder | null>(null)
const pushForm = reactive({
  warehouseId: '',
  billDate: todayStr(),
  remark: '',
})
const pushing = ref(false)

function openPushReceipt(row: PurOrder) {
  pushOrderRow.value = row
  pushForm.warehouseId = row.warehouseId || pickDefaultWarehouse(warehouses.value)?.id || ''
  pushForm.billDate = todayStr()
  pushForm.remark = `由采购订单 ${row.billNo} 下推入库`
  pushDialogVisible.value = true
}

async function confirmPushReceipt() {
  if (!pushOrderRow.value) return
  pushing.value = true
  try {
    const grn = await pushOrderToReceipt(pushOrderRow.value.id, {
      warehouseId: pushForm.warehouseId || undefined,
      billDate: `${pushForm.billDate}T00:00:00Z`,
      remark: pushForm.remark,
    })
    ElMessage.success(`已生成采购入库单草稿：${grn.billNo}`)
    pushDialogVisible.value = false
    refresh()
    await reloadCurrentIfOpen(pushOrderRow.value.id)
  } finally {
    pushing.value = false
  }
}

// ==================== 行级变更状态（下钻变更明细） ====================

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

// ==================== 追溯与导入导出 ====================

const traceVisible = ref(false)
const traceBillId = ref('')
function openTrace(row: PurOrder) {
  traceBillId.value = row.id
  traceVisible.value = true
}

function goOrderChange(row: PurOrder) {
  router.push({ path: '/pur/order-change', query: { orderId: row.id } })
}

function viewChangeBill(chg: PurOrderChange) {
  drawerVisible.value = false
  router.push({ path: '/pur/order-change', query: { billNo: chg.billNo } })
}

const importVisible = ref(false)
async function handleExport() {
  await exportProvider('pur.order', {})
  ElMessage.success('导出任务已完成')
}

const allListColumns: ColumnDef[] = [
  { key: 'billNo', label: '订单号', locked: true },
  { key: 'billDate', label: '订单日期' },
  { key: 'supplierName', label: '供应商' },
  { key: 'requesterDeptName', label: '需求部门' },
  { key: 'requesterName', label: '需求人' },
  { key: 'buyerName', label: '采购员' },
  { key: 'warehouseName', label: '收货仓' },
  { key: 'currencyCode', label: '币种' },
  { key: 'totalQty', label: '总数量' },
  { key: 'estAmountWithTax', label: '预计总花费(含税)' },
  { key: 'actualNetSpendWithTax', label: '实际净花费(含税)' },
  { key: 'status', label: '状态' },
  { key: 'changed', label: '变更' },
]

const listColumnDefs = computed<ColumnDef[]>(() =>
  allListColumns.filter((c) => {
    if ((c.key === 'estAmountWithTax' || c.key === 'actualNetSpendWithTax') && !canViewPurPrice.value) return false
    return true
  }),
)

const {
  visibleKeys: listVisibleKeys,
  isVisible: isListColVisible,
  resetColumns: resetListColumns,
} = useColumnConfig('pur.order.list', allListColumns)

type RowActionKey =
  | 'edit'
  | 'submit'
  | 'push'
  | 'change'
  | 'unaudit'
  | 'close'
  | 'reopen'
  | 'trace'
  | 'delete'

interface RowActionItem {
  key: RowActionKey
  label: string
  type?: 'primary' | 'success' | 'warning' | 'danger' | 'info'
  danger?: boolean
  divided?: boolean
}

function getRowActionLayout(row: PurOrder): {
  primary: RowActionItem | null
  inlineExtra: RowActionItem | null
  more: RowActionItem[]
} {
  const candidates: RowActionItem[] = []
  const editable = row.status === 'draft' || row.status === 'rejected'
  if (editable && hasPerm('pur:order:edit')) {
    candidates.push({ key: 'edit', label: '编辑', type: 'primary' })
  }
  if (editable && hasPerm('pur:order:submit')) {
    candidates.push({ key: 'submit', label: '提交审批', type: 'primary' })
  }
  if (canPushOrder(row) && hasPerm('pur:order:push')) {
    candidates.push({ key: 'push', label: '下推入库', type: 'primary' })
  }
  if (canContinueOrder(row) && hasPerm('pur:order_change:add')) {
    candidates.push({ key: 'change', label: '发起变更', type: 'warning' })
  }
  if (row.status === 'approved' && hasPerm('pur:order:unaudit')) {
    candidates.push({ key: 'unaudit', label: '反审核', type: 'warning' })
  }
  if (canContinueOrder(row) && hasPerm('pur:order:close')) {
    candidates.push({ key: 'close', label: '关闭', type: 'info' })
  }
  if (row.status === 'closed' && hasPerm('pur:order:reopen')) {
    candidates.push({ key: 'reopen', label: '重新打开', type: 'primary' })
  }
  candidates.push({ key: 'trace', label: '追溯', type: 'primary' })
  if (editable && hasPerm('pur:order:remove')) {
    candidates.push({ key: 'delete', label: '删除', type: 'danger', danger: true, divided: true })
  }

  const primaryOrder: RowActionKey[] = ['edit', 'submit', 'push', 'reopen']
  const primaryIdx = candidates.findIndex((item) => primaryOrder.includes(item.key))
  const primary = primaryIdx >= 0 ? candidates.splice(primaryIdx, 1)[0] : null

  if (candidates.length === 1) {
    return { primary, inlineExtra: candidates[0], more: [] }
  }
  return { primary, inlineExtra: null, more: candidates }
}

const rowActionMap = computed(() => {
  const map = new Map<string, ReturnType<typeof getRowActionLayout>>()
  for (const r of rows.value) {
    map.set(r.id, getRowActionLayout(r))
  }
  return map
})

function rowActionsOf(row: PurOrder) {
  return rowActionMap.value.get(row.id) ?? getRowActionLayout(row)
}

const actionColWidth = useRowActionColWidth(rows, rowActionsOf)

function triggerRowAction(row: PurOrder, key: RowActionKey) {
  switch (key) {
    case 'edit':
      void openDetail(row, 'edit')
      break
    case 'submit':
      void handleSubmit(row)
      break
    case 'push':
      openPushReceipt(row)
      break
    case 'change':
      goOrderChange(row)
      break
    case 'unaudit':
      void handleUnaudit(row)
      break
    case 'close':
      void handleClose(row)
      break
    case 'reopen':
      void handleReopen(row)
      break
    case 'trace':
      openTrace(row)
      break
    case 'delete':
      void handleDelete(row)
      break
  }
}

function handleMoreCommand(row: PurOrder, cmd: string | number | Record<string, unknown>) {
  triggerRowAction(row, cmd as RowActionKey)
}
</script>

<template>
  <ListPageLayout
    v-model:visible-keys="listVisibleKeys"
    v-model:page="page"
    v-model:page-size="pageSize"
    :loading="loading"
    :columns="listColumnDefs"
    :total="total"
    @refresh="refresh"
    @page-change="refresh"
    @reset-columns="resetListColumns"
  >
    <template #search>
      <el-form :inline="true" :model="query" @submit.prevent="search">
        <el-form-item label="订单号">
          <el-input v-model="query.billNo" placeholder="PO..." clearable style="width: 170px" @keyup.enter="search" />
        </el-form-item>
        <el-form-item label="供应商">
          <el-select v-model="query.supplierId" placeholder="全部供应商" clearable filterable style="width: 180px">
            <el-option v-for="s in suppliers" :key="s.id" :label="`${s.supplierCode} ${s.supplierName}`" :value="s.id" />
          </el-select>
        </el-form-item>
        <el-form-item label="需求部门">
          <el-select v-model="query.requesterDeptId" placeholder="全部部门" clearable filterable style="width: 145px">
            <el-option v-for="d in orgDepts" :key="d.id" :label="d.name" :value="d.id" />
          </el-select>
        </el-form-item>
        <el-form-item label="需求人">
          <el-input
            v-model="query.requesterKeyword"
            placeholder="姓名 / 账号"
            clearable
            style="width: 135px"
            @keyup.enter="search"
          />
        </el-form-item>
        <el-form-item label="状态">
          <el-select v-model="query.status" placeholder="全部" clearable style="width: 130px">
            <el-option v-for="o in ORDER_STATUS_OPTIONS" :key="o.value" :label="o.label" :value="o.value" />
          </el-select>
        </el-form-item>
        <el-form-item>
          <el-button type="primary" :icon="Search" @click="search">查询</el-button>
          <el-button :icon="Refresh" @click="reset">重置</el-button>
        </el-form-item>
      </el-form>
    </template>

    <template #toolbar>
      <el-button v-perm="'pur:order:add'" type="primary" :icon="Plus" @click="openCreate">新建采购订单</el-button>
      <el-button v-perm="'pur:order:import'" :icon="Upload" @click="importVisible = true">导入</el-button>
      <el-button v-perm="'pur:order:export'" :icon="Download" @click="handleExport">导出</el-button>
    </template>

    <el-table v-loading="loading" :data="rows" height="100%" border stripe>
      <el-table-column v-if="isListColVisible('billNo')" prop="billNo" label="订单号" width="170" fixed="left">
        <template #default="{ row }">
          <el-link type="primary" @click="openDetail(row, 'view')">{{ row.billNo }}</el-link>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('billDate')" label="订单日期" width="110">
        <template #default="{ row }">{{ formatDate(row.billDate) }}</template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('supplierName')" prop="supplierName" label="供应商" min-width="160" show-overflow-tooltip />
      <el-table-column v-if="isListColVisible('requesterDeptName')" prop="requesterDeptName" label="需求部门" min-width="120" show-overflow-tooltip>
        <template #default="{ row }">{{ row.requesterDeptName || '-' }}</template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('requesterName')" prop="requesterName" label="需求人" min-width="105" show-overflow-tooltip>
        <template #default="{ row }">{{ row.requesterName || '-' }}</template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('buyerName')" prop="buyerName" label="采购员" min-width="105" show-overflow-tooltip>
        <template #default="{ row }">{{ row.buyerName || '-' }}</template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('warehouseName')" label="收货仓" min-width="135">
        <template #default="{ row }">
          <el-tooltip
            v-if="(row.warehouseNames?.length || 0) > 1"
            :content="formatDocWarehouses(row).tip"
            placement="top"
          >
            <span class="cursor-help">{{ formatDocWarehouses(row).text }}</span>
          </el-tooltip>
          <span v-else>{{ formatDocWarehouses(row).text }}</span>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('currencyCode')" prop="currencyCode" label="币种" width="70" align="center" />
      <el-table-column v-if="isListColVisible('totalQty')" label="总数量" width="95" align="right">
        <template #default="{ row }">{{ formatQty(row.totalQty) }}</template>
      </el-table-column>
      <el-table-column v-if="canViewPurPrice && isListColVisible('estAmountWithTax')" label="预计总花费(含税)" width="145" align="right">
        <template #default="{ row }">
          <span class="font-medium tabular-nums">¥{{ formatMoney(row.estAmountWithTax || row.baseAmountWithTax) }}</span>
        </template>
      </el-table-column>
      <el-table-column v-if="canViewPurPrice && isListColVisible('actualNetSpendWithTax')" label="实际净花费(含税)" width="145" align="right">
        <template #default="{ row }">
          <span class="tabular-nums text-emerald-700">¥{{ formatMoney(row.actualNetSpendWithTax) }}</span>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('status')" label="状态" width="105" align="center">
        <template #default="{ row }">
          <el-tag :type="unifiedStatusMeta(row.status, row.statusLabel, row.statusTag).tagType" size="small">
            {{ unifiedStatusMeta(row.status, row.statusLabel, row.statusTag).label }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('changed')" label="变更" width="90" align="center">
        <template #default="{ row }">
          <el-tooltip
            v-if="row.changed"
            :content="`最近变更单：${row.lastChangeBillNo || '-'}`"
            placement="top"
          >
            <el-tag type="warning" size="small">已变更</el-tag>
          </el-tooltip>
          <span v-else class="text-gray-400">-</span>
        </template>
      </el-table-column>
      <el-table-column label="操作" :width="actionColWidth" fixed="right">
        <template #default="{ row }">
          <div class="erp-row-actions">
            <el-button link type="primary" @click="openDetail(row, 'view')">详情</el-button>
            <el-button
              v-if="rowActionsOf(row).primary"
              link
              :type="rowActionsOf(row).primary!.type"
              @click="triggerRowAction(row, rowActionsOf(row).primary!.key)"
            >
              {{ rowActionsOf(row).primary!.label }}
            </el-button>
            <el-button
              v-if="rowActionsOf(row).inlineExtra"
              link
              :type="rowActionsOf(row).inlineExtra!.type"
              @click="triggerRowAction(row, rowActionsOf(row).inlineExtra!.key)"
            >
              {{ rowActionsOf(row).inlineExtra!.label }}
            </el-button>
            <el-dropdown
              v-if="rowActionsOf(row).more.length"
              trigger="click"
              @command="handleMoreCommand(row, $event)"
            >
              <el-button link type="primary">
                更多<el-icon class="el-icon--right"><ArrowDown /></el-icon>
              </el-button>
              <template #dropdown>
                <el-dropdown-menu>
                  <el-dropdown-item
                    v-for="act in rowActionsOf(row).more"
                    :key="act.key"
                    :command="act.key"
                    :divided="act.divided"
                    :style="act.danger ? { color: 'var(--el-color-danger)' } : undefined"
                  >
                    {{ act.label }}
                  </el-dropdown-item>
                </el-dropdown-menu>
              </template>
            </el-dropdown>
          </div>
        </template>
      </el-table-column>
    </el-table>

    <template #extra>
    <!-- 6 段式标准 ERP 单据表单抽屉 -->
    <DocFormDrawer
      v-model="drawerVisible"
      title="采购订单"
      :mode="drawerMode"
      :loading="drawerLoading"
      bill-type="pur_order"
      :bill-id="currentOrder?.id || ''"
      :bill-no="currentOrder?.billNo || ''"
      :doc-status="''"
      :exec-label="currentOrder ? statusMeta.label : ''"
      :exec-tag-type="statusMeta.tagType"
      :change-label="changeStatusMeta.label"
      :change-tag-type="changeStatusMeta.type"
      :closed="Boolean(currentOrder?.closed)"
      :close-reason="currentOrder?.closeReason || ''"
      :body-tabs="bodyTabs"
      :totals="totalBarItems"
      :audit-doc="currentOrder"
      :source-ref="sourceRef"
      size="92%"
    >
      <!-- 段 1：工具栏动作 -->
      <template #toolbar>
        <template v-if="drawerMode !== 'view'">
          <el-button size="small" type="primary" :loading="saving" @click="handleSave">保存</el-button>
        </template>
        <template v-else-if="currentOrder">
          <el-button
            v-if="currentOrder.status === 'draft' || currentOrder.status === 'rejected'"
            v-perm="'pur:order:edit'"
            size="small"
            type="primary"
            plain
            @click="drawerMode = 'edit'"
          >
            编辑
          </el-button>
          <el-button
            v-if="currentOrder.status === 'draft' || currentOrder.status === 'rejected'"
            v-perm="'pur:order:submit'"
            size="small"
            type="primary"
            @click="handleSubmit(currentOrder)"
          >
            提交审批
          </el-button>
          <el-button
            v-if="canPushOrder(currentOrder)"
            v-perm="'pur:order:push'"
            size="small"
            type="primary"
            @click="openPushReceipt(currentOrder)"
          >
            下推入库
          </el-button>
          <el-button
            v-if="canContinueOrder(currentOrder)"
            v-perm="'pur:order_change:add'"
            size="small"
            type="warning"
            @click="drawerVisible = false; goOrderChange(currentOrder)"
          >
            发起变更
          </el-button>
          <el-button
            v-if="currentOrder.status === 'approved'"
            v-perm="'pur:order:unaudit'"
            size="small"
            type="warning"
            plain
            @click="handleUnaudit(currentOrder)"
          >
            反审核
          </el-button>
          <el-button
            v-if="canContinueOrder(currentOrder)"
            v-perm="'pur:order:close'"
            size="small"
            type="info"
            plain
            @click="handleClose(currentOrder)"
          >
            关闭订单
          </el-button>
          <el-button
            v-if="currentOrder.status === 'closed'"
            v-perm="'pur:order:reopen'"
            size="small"
            type="primary"
            plain
            @click="handleReopen(currentOrder)"
          >
            重新打开
          </el-button>
          <el-button
            v-if="currentOrder.status === 'draft' || currentOrder.status === 'rejected'"
            v-perm="'pur:order:remove'"
            size="small"
            type="danger"
            plain
            @click="handleDelete(currentOrder)"
          >
            删除
          </el-button>
        </template>
      </template>

      <!-- 段 2：表头核心字段区 -->
      <template #header>
        <el-form :model="form" label-width="84px" size="small" :disabled="drawerMode === 'view'">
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
                  v-if="drawerMode !== 'view' && form.warehouseId && form.items.length"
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
              <el-select
                v-model="form.requesterDeptId"
                filterable
                clearable
                placeholder="选择需求部门"
                style="width: 100%"
              >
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
              <el-select
                v-model="form.buyerId"
                filterable
                clearable
                placeholder="默认当前采购员"
                style="width: 100%"
              >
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
      </template>

      <template v-if="currentOrder" #status-bar-extra>
        <span>来源：<b class="font-medium text-gray-700">{{ metaOf(SOURCE_CHANNEL_OPTIONS, currentOrder.sourceChannel || 'manual').label }}</b></span>
      </template>

      <!-- 段 4：表体明细工具栏（含字段筛选器） -->
      <template #detail-toolbar>
        <div class="flex items-center gap-2">
          <el-button
            v-if="drawerMode !== 'view'"
            size="small"
            type="primary"
            plain
            @click="form.items.push(emptyLine())"
          >
            + 添加明细行
          </el-button>
          <TaxModeSwitch
            v-model="form.taxIncluded"
            :perm="ERP_FIELD_PERMS.PUR_PRICE"
            :disabled="drawerMode === 'view'"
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
      </template>

      <!-- 段 4：明细表 -->
      <el-table :data="form.items" border stripe size="small">
        <el-table-column type="index" label="#" width="45" align="center" />
        <el-table-column label="物料" min-width="200">
          <template #default="{ row }">
            <el-select
              v-model="row.itemId"
              filterable
              placeholder="选择物料"
              :disabled="drawerMode === 'view'"
              style="width: 100%"
              @change="onItemChange(row)"
            >
              <el-option v-for="it in items" :key="it.id" :label="`${it.itemCode} ${it.itemName}`" :value="it.id" />
            </el-select>
          </template>
        </el-table-column>
        <el-table-column v-if="drawerMode === 'view'" label="变更状态" width="100" align="center">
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
        <el-table-column label="收货仓库" width="145">
          <template #default="{ row }">
            <span v-if="drawerMode === 'view'">{{ warehouseNameOf(row.warehouseId) }}</span>
            <el-select
              v-else
              v-model="row.warehouseId"
              filterable
              clearable
              placeholder="默认/指定仓库"
              size="small"
              style="width: 100%"
            >
              <el-option v-for="w in warehouses" :key="w.id" :label="w.whName" :value="w.id" />
            </el-select>
          </template>
        </el-table-column>
        <el-table-column label="数量" width="100" align="right">
          <template #default="{ row }">
            <el-input v-if="drawerMode !== 'view'" v-model="row.qty" size="small" />
            <span v-else class="tabular-nums font-medium">{{ formatQty(row.qty) }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="drawerMode === 'view' && isColVisible('executedQty')" label="已入库 / 待入库" width="130" align="right">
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
              v-if="drawerMode !== 'view'"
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
            <el-input v-if="!form.taxIncluded && drawerMode !== 'view'" v-model="row.price" size="small" @input="row.priceSource = 'manual'" />
            <span v-else class="tabular-nums">{{ formatPrice(localPricing?.lines[$index]?.price ?? row.price) }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="canViewPurPrice && isColVisible('priceWithTax')" label="含税单价" width="115" align="right">
          <template #default="{ row, $index }">
            <el-input v-if="form.taxIncluded && drawerMode !== 'view'" v-model="row.priceWithTax" size="small" @input="row.priceSource = 'manual'" />
            <span v-else class="tabular-nums">{{ formatPrice(localPricing?.lines[$index]?.priceWithTax ?? row.priceWithTax) }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="isColVisible('taxRate')" label="税率%" width="80" align="right">
          <template #default="{ row }">
            <el-input v-if="drawerMode !== 'view'" v-model="row.taxRate" size="small" />
            <span v-else class="tabular-nums">{{ row.taxRate }}%</span>
          </template>
        </el-table-column>
        <el-table-column v-if="isColVisible('discountRate')" label="折扣%" width="75" align="right">
          <template #default="{ row }">
            <el-input v-if="drawerMode !== 'view'" v-model="row.discountRate" size="small" />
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
            <el-input v-if="drawerMode !== 'view'" v-model="row.remark" size="small" placeholder="备注" />
            <span v-else>{{ row.remark || '-' }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="drawerMode !== 'view'" label="" width="55" align="center" fixed="right">
          <template #default="{ $index }">
            <el-button link type="danger" :disabled="form.items.length <= 1" @click="form.items.splice($index, 1)">删</el-button>
          </template>
        </el-table-column>
      </el-table>

      <!-- 表体扩展页签：预估 vs 实际偏差 -->
      <template #body-tab-variance>
        <div v-if="currentOrder" class="grid grid-cols-2 gap-4 rounded-lg border border-gray-100 bg-gray-50 p-4 text-sm md:grid-cols-4">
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
      </template>

      <!-- 表体扩展页签：变更记录 -->
      <template #body-tab-changes>
        <div class="mb-2 flex items-center justify-between">
          <span class="text-xs text-gray-500">共关联 {{ orderChanges.length }} 张采购订单变更单</span>
          <el-button
            v-if="canContinueOrder(currentOrder)"
            v-perm="'pur:order_change:add'"
            size="small"
            type="warning"
            plain
            @click="drawerVisible = false; goOrderChange(currentOrder!)"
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
      </template>
    </DocFormDrawer>

    <!-- 下推采购入库弹窗 -->
    <el-dialog v-model="pushDialogVisible" title="下推生成采购入库单" width="460px">
      <el-form label-width="90px">
        <el-form-item label="源采购订单">
          <el-input :model-value="pushOrderRow?.billNo" disabled />
        </el-form-item>
        <el-form-item label="默认收货仓">
          <el-select v-model="pushForm.warehouseId" filterable clearable placeholder="留空按订单明细/物料默认仓分配" style="width: 100%">
            <el-option v-for="w in warehouses" :key="w.id" :label="w.whName" :value="w.id" />
          </el-select>
        </el-form-item>
        <el-form-item label="入库日期">
          <el-date-picker v-model="pushForm.billDate" type="date" value-format="YYYY-MM-DD" style="width: 100%" />
        </el-form-item>
        <el-form-item label="备注">
          <el-input v-model="pushForm.remark" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="pushDialogVisible = false">取消</el-button>
        <el-button type="primary" :loading="pushing" @click="confirmPushReceipt">生成入库单草稿</el-button>
      </template>
    </el-dialog>

    <DocTraceDrawer v-model="traceVisible" bill-type="pur_order" :bill-id="traceBillId" />
    <LineChangeDrawer
      v-model="lineChangeVisible"
      src-type="pur_order"
      :src-line-id="lineChangeLineId"
      :item-label="lineChangeLabel"
    />
    <ImpExpDialog v-model="importVisible" provider-key="pur.order" title="导入采购订单" @imported="refresh" />
    </template>
  </ListPageLayout>
</template>
