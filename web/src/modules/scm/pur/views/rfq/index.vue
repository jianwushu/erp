<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import { ArrowDown, Plus, Refresh, Search } from '@element-plus/icons-vue'
import { hasPerm } from '@/kernel/directives/perm'
import {
  DOC_STATUS_OPTIONS,
  QUOTE_STATUS_OPTIONS,
  RFQ_STATUS_OPTIONS,
  awardRFQ,
  closeRFQ,
  createRFQ,
  deleteRFQ,
  formatDate,
  formatDateTime,
  formatPrice,
  formatQty,
  getRFQ,
  getRFQCompareMatrix,
  listRFQs,
  metaOf,
  pushRFQToOrder,
  pushRFQToPriceList,
  reopenRFQ,
  submitRFQ,
  todayStr,
  updateRFQ,
  type PurRFQ,
  type RFQCompareMatrix,
} from '../../api'
import {
  listCurrencies,
  listItems,
  listSuppliers,
  listTaxRates,
  unwrapList,
  type MdmCurrency,
  type MdmItem,
  type MdmSupplier,
  type MdmTaxRate,
} from '@/modules/mdm/api'
import {
  DocFormDrawer,
  DocTraceDrawer,
  ListPageLayout,
  submitResultMessage,
  useColumnConfig,
  useFieldPerm,
  useRowActionColWidth,
  type ColumnDef,
  type DocBadgeItem,
  type DocSourceRef,
  type DocTotalItem,
  type StatusTagType,
} from '@/erp-kit'
import QuickQuoteDrawer from '../../components/QuickQuoteDrawer.vue'

interface EditableRFQItem {
  id?: string
  itemId: string
  unitId: string
  qty: string
  requiredDate: string
  targetPrice: string
  remark: string
  awardedSupplierName?: string
  awardedPrice?: string | number | null
}

interface EditableRFQSupplier {
  supplierId: string
  contactName: string
  contactPhone: string
  inviteStatus?: string
  quoteId?: string | null
  quoteBillNo?: string
  quoteStatus?: string
  quoteAmountWithTax?: string | number | null
  remark: string
}

const route = useRoute()
const router = useRouter()
const { canViewPurPrice } = useFieldPerm()

const loading = ref(false)
const saving = ref(false)
const rows = ref<PurRFQ[]>([])
const total = ref(0)
const page = ref(1)
const pageSize = ref(20)

const query = reactive({
  billNo: '',
  rfqStatus: '',
  docStatus: '',
})

const items = ref<MdmItem[]>([])
const suppliers = ref<MdmSupplier[]>([])
const currencies = ref<MdmCurrency[]>([])
const taxRates = ref<MdmTaxRate[]>([])

const itemMap = computed(() => {
  const m = new Map<string, MdmItem>()
  for (const it of items.value) m.set(it.id, it)
  return m
})

const supplierMap = computed(() => {
  const m = new Map<string, MdmSupplier>()
  for (const s of suppliers.value) m.set(s.id, s)
  return m
})

// ==================== 询价单详情抽屉 ====================
const drawerVisible = ref(false)
const drawerLoading = ref(false)
const readonlyMode = ref(false)
const editingId = ref('')
const currentDetail = ref<PurRFQ | null>(null)

const drawerMode = computed<'create' | 'edit' | 'view'>(() => {
  if (readonlyMode.value) return 'view'
  return editingId.value ? 'edit' : 'create'
})

const canQuoteCurrent = computed(() => {
  const d = currentDetail.value
  return Boolean(d && d.docStatus === 'approved' && !d.closed && d.rfqStatus !== 'awarded')
})

const activeStep = computed(() => {
  const d = currentDetail.value
  if (!d) return 0
  if (d.docStatus !== 'approved') return 0
  if (d.rfqStatus === 'awarded') {
    return d.pushedOrderNos && d.pushedOrderNos.length > 0 ? 4 : 3
  }
  if ((d.quotedCount || 0) > 0 || d.rfqStatus === 'evaluating') return 2
  return 1
})

const form = reactive({
  billNo: '',
  title: '',
  billDate: todayStr(),
  deadlineAt: '',
  currencyCode: 'CNY',
  taxIncluded: true,
  remark: '',
  items: [] as EditableRFQItem[],
  suppliers: [] as EditableRFQSupplier[],
})

// ==================== 页内快速报价抽屉 ====================
const quickQuoteVisible = ref(false)
const quickQuoteRFQ = ref<PurRFQ | null>(null)
const quickQuoteSupplierId = ref<string | undefined>(undefined)
const quickQuoteId = ref<string | undefined>(undefined)

// ==================== 比价定标抽屉 ====================
const compareVisible = ref(false)
const compareLoading = ref(false)
const awarding = ref(false)
const pushing = ref(false)
const compareMatrix = ref<RFQCompareMatrix | null>(null)
const selectedWinners = reactive<Record<string, string>>({})
const selectedWinQtys = reactive<Record<string, string>>({})
const awardReason = ref('')
const pushPriceMode = ref<'new' | 'change'>('new')

const isCompareLocked = computed(() => {
  return Boolean(compareMatrix.value && (compareMatrix.value.rfqStatus === 'awarded' || compareMatrix.value.closed))
})

// ==================== 追溯 ====================
const traceVisible = ref(false)
const traceBillId = ref('')
const traceBillNo = ref('')

const headerBadges = computed<DocBadgeItem[]>(() => {
  const badges: DocBadgeItem[] = []
  if (currentDetail.value?.rfqStatus) {
    const m = rfqStatusMeta(currentDetail.value)
    badges.push({ label: m.label, type: m.tagType || 'info', effect: 'light' })
  }
  if (currentDetail.value?.supplierCount !== undefined) {
    badges.push({
      label: `已报价 ${currentDetail.value.quotedCount || 0}/${currentDetail.value.supplierCount}`,
      type: 'primary',
      effect: 'plain',
    })
  }
  if (currentDetail.value?.pushedOrderNos?.length) {
    badges.push({
      label: `已转订单 ${currentDetail.value.pushedOrderNos.length} 笔`,
      type: 'success',
      effect: 'plain',
    })
  }
  return badges
})

const sourceRef = computed<DocSourceRef | null>(() => {
  if (!currentDetail.value?.sourcePrId || !currentDetail.value?.sourcePrNo) return null
  const prId = currentDetail.value.sourcePrId
  return {
    label: '源采购申请',
    billNo: currentDetail.value.sourcePrNo,
    onClick: () => router.push({ path: '/pur/requisition', query: { id: prId } }),
  }
})

const totalBarItems = computed<DocTotalItem[]>(() => [
  { label: '询价物料行数', value: form.items.filter((i) => i.itemId).length, highlight: true },
  { label: '受邀供应商数', value: form.suppliers.filter((s) => s.supplierId).length },
  { label: '计价口径', value: form.taxIncluded ? '含税' : '未税' },
])

function emptyItem(): EditableRFQItem {
  return { itemId: '', unitId: '', qty: '1', requiredDate: '', targetPrice: '0', remark: '' }
}

function emptySupplier(): EditableRFQSupplier {
  return { supplierId: '', contactName: '', contactPhone: '', remark: '' }
}

function onItemChange(line: EditableRFQItem) {
  const it = itemMap.value.get(line.itemId)
  if (!it) return
  line.unitId = it.baseUnitId || ''
}

function onSupplierChange(line: EditableRFQSupplier) {
  const sup = supplierMap.value.get(line.supplierId)
  if (!sup) return
  const primary = sup.contacts?.find((c) => c.isDefault) || sup.contacts?.[0]
  if (!line.contactName && primary?.name) line.contactName = primary.name
  if (!line.contactPhone && primary?.phone) line.contactPhone = primary.phone
}

async function loadMaster() {
  const [itRes, supRes, curRes, taxRes] = await Promise.all([
    listItems({ pageSize: 500 }),
    listSuppliers({ pageSize: 500 }),
    listCurrencies(),
    listTaxRates(),
  ])
  items.value = unwrapList(itRes)
  suppliers.value = unwrapList(supRes)
  currencies.value = unwrapList(curRes)
  taxRates.value = unwrapList(taxRes)
}

async function load() {
  loading.value = true
  try {
    const res = await listRFQs({
      billNo: query.billNo || undefined,
      rfqStatus: query.rfqStatus || undefined,
      docStatus: query.docStatus || undefined,
      page: page.value,
      pageSize: pageSize.value,
    })
    rows.value = res.list || []
    total.value = res.total || 0
  } finally {
    loading.value = false
  }
}

function resetQuery() {
  query.billNo = ''
  query.rfqStatus = ''
  query.docStatus = ''
  page.value = 1
  load()
}

function openCreate() {
  editingId.value = ''
  currentDetail.value = null
  readonlyMode.value = false
  form.billNo = ''
  form.title = ''
  form.billDate = todayStr()
  form.deadlineAt = ''
  form.currencyCode = 'CNY'
  form.taxIncluded = true
  form.remark = ''
  form.items = [emptyItem()]
  form.suppliers = [emptySupplier()]
  drawerVisible.value = true
}

function applyDetail(d: PurRFQ) {
  currentDetail.value = d
  editingId.value = d.id
  form.billNo = d.billNo
  form.title = d.title || ''
  form.billDate = formatDate(d.billDate) === '-' ? todayStr() : formatDate(d.billDate)
  form.deadlineAt = d.deadlineAt ? d.deadlineAt.slice(0, 16) : ''
  form.currencyCode = d.currencyCode || 'CNY'
  form.taxIncluded = Boolean(d.taxIncluded)
  form.remark = d.remark || ''
  form.items = (d.items || []).map((it) => ({
    id: it.id,
    itemId: it.itemId,
    unitId: it.unitId || '',
    qty: String(it.qty ?? '1'),
    requiredDate: it.requiredDate ? formatDate(it.requiredDate) : '',
    targetPrice: it.targetPrice != null ? String(it.targetPrice) : '0',
    remark: it.remark || '',
    awardedSupplierName: it.awardedSupplierName,
    awardedPrice: it.awardedPrice,
  }))
  if (!form.items.length) form.items = [emptyItem()]
  form.suppliers = (d.suppliers || []).map((s) => ({
    supplierId: s.supplierId,
    contactName: s.contactName || '',
    contactPhone: s.contactPhone || '',
    inviteStatus: s.inviteStatus,
    quoteId: s.quoteId,
    quoteBillNo: s.quoteBillNo,
    quoteStatus: s.quoteStatus,
    quoteAmountWithTax: s.quoteAmountWithTax,
    remark: s.remark || '',
  }))
}

async function openDetailById(id: string, edit = false) {
  drawerVisible.value = true
  drawerLoading.value = true
  readonlyMode.value = !edit
  try {
    const d = await getRFQ(id)
    applyDetail(d)
  } finally {
    drawerLoading.value = false
  }
}

async function handleSave() {
  const validItems = form.items.filter((i) => i.itemId)
  if (!validItems.length) {
    ElMessage.warning('请至少填写一条询价物料')
    return
  }
  saving.value = true
  try {
    const payload = {
      title: form.title.trim(),
      billDate: form.billDate ? `${form.billDate}T00:00:00Z` : undefined,
      deadlineAt: form.deadlineAt ? new Date(form.deadlineAt).toISOString() : null,
      currencyCode: form.currencyCode,
      taxIncluded: form.taxIncluded,
      remark: form.remark.trim(),
      items: validItems.map((i) => ({
        itemId: i.itemId,
        unitId: i.unitId || itemMap.value.get(i.itemId)?.baseUnitId || '',
        qty: i.qty || '1',
        requiredDate: i.requiredDate ? `${i.requiredDate}T00:00:00Z` : null,
        targetPrice: i.targetPrice || '0',
        remark: i.remark.trim(),
      })),
      suppliers: form.suppliers
        .filter((s) => s.supplierId)
        .map((s) => ({
          supplierId: s.supplierId,
          contactName: s.contactName.trim(),
          contactPhone: s.contactPhone.trim(),
          remark: s.remark.trim(),
        })),
    }
    const saved = editingId.value ? await updateRFQ(editingId.value, payload) : await createRFQ(payload)
    ElMessage.success(editingId.value ? '询价单已更新' : '询价单已创建')
    applyDetail(saved)
    readonlyMode.value = true
    await load()
  } finally {
    saving.value = false
  }
}

async function handleSubmit(row: PurRFQ) {
  await ElMessageBox.confirm(`确认提交采购询价单「${row.billNo}」审批？提交后将按审批流规则流转。`, '提交审批')
  const res = await submitRFQ(row.id)
  ElMessage.success(submitResultMessage(res.docStatus))
  await load()
  if (drawerVisible.value && currentDetail.value?.id === row.id) await openDetailById(row.id)
}

async function handleClose(row: PurRFQ) {
  const awarded = row.rfqStatus === 'awarded'
  const actionLabel = awarded ? '完结' : '终止询价'
  const message = awarded
    ? `确认完结询价单「${row.billNo}」？定标结果将保留，已生成的订单/价目不受影响；未产生下游时可在关闭后重新打开。`
    : `确认终止询价单「${row.billNo}」？终止后将停止询价与定标，可在未产生下游订单或价目前重新打开。`
  const { value } = await ElMessageBox.prompt(message, `${actionLabel} ${row.billNo}`, {
    inputPlaceholder: '请输入原因（可选）',
    confirmButtonText: `确认${actionLabel}`,
    cancelButtonText: '取消',
  })
  await closeRFQ(row.id, value || '')
  ElMessage.success(awarded ? '询价单已完结' : '询价单已终止')
  await load()
  if (drawerVisible.value && currentDetail.value?.id === row.id) await openDetailById(row.id)
}

async function handleReopen(row: PurRFQ) {
  await ElMessageBox.confirm(`确认重新打开询价单「${row.billNo}」？`, '重新打开确认', {
    confirmButtonText: '重新打开',
    cancelButtonText: '取消',
    type: 'warning',
  })
  await reopenRFQ(row.id)
  ElMessage.success('询价单已重新打开')
  await load()
  if (drawerVisible.value && currentDetail.value?.id === row.id) await openDetailById(row.id)
}

/** 寻源状态展示：关闭时按是否已定标分别显示“已完结/已终止”，定标结果保留在 rfqStatus 中。 */
function rfqStatusMeta(row: { closed?: boolean; rfqStatus?: string }): { label: string; tagType: StatusTagType } {
  if (row.closed) {
    return row.rfqStatus === 'awarded'
      ? { label: '已完结', tagType: 'success' }
      : { label: '已终止', tagType: 'danger' }
  }
  const m = metaOf(RFQ_STATUS_OPTIONS, row.rfqStatus || '')
  return { label: m.label, tagType: (m.tagType || 'info') as StatusTagType }
}

async function handleDelete(row: PurRFQ) {
  await ElMessageBox.confirm(`确认删除草稿询价单 ${row.billNo}？`, '删除确认', { type: 'warning' })
  await deleteRFQ(row.id)
  ElMessage.success('已删除')
  if (drawerVisible.value && currentDetail.value?.id === row.id) drawerVisible.value = false
  await load()
}

// 页内打开快速报价抽屉（无需跳转到供应商报价页面）
async function openQuickQuote(rfqId: string, supplierId?: string, quoteId?: string) {
  const detail = currentDetail.value?.id === rfqId && currentDetail.value.items?.length
    ? currentDetail.value
    : await getRFQ(rfqId)
  quickQuoteRFQ.value = detail
  quickQuoteSupplierId.value = supplierId
  quickQuoteId.value = quoteId
  quickQuoteVisible.value = true
}

async function onQuickQuoteSaved(rfqId: string) {
  await load()
  const refreshed = await getRFQ(rfqId)
  quickQuoteRFQ.value = refreshed
  if (drawerVisible.value && currentDetail.value?.id === rfqId) {
    applyDetail(refreshed)
  }
  if (compareVisible.value && compareMatrix.value?.rfqId === rfqId) {
    await refreshCompareMatrix(rfqId)
  }
}

async function refreshCompareMatrix(rfqId: string) {
  const m = await getRFQCompareMatrix(rfqId)
  compareMatrix.value = m
  awardReason.value = m.awardReason || ''
  for (const k of Object.keys(selectedWinners)) delete selectedWinners[k]
  for (const k of Object.keys(selectedWinQtys)) delete selectedWinQtys[k]
  for (const r of m.rows) {
    selectedWinQtys[r.rfqItemId] = String(r.qty ?? '1')
    if (r.awardedQuoteItemId) {
      selectedWinners[r.rfqItemId] = r.awardedQuoteItemId
      const wonCell = r.quotes.find((q) => q.quoteItemId === r.awardedQuoteItemId)
      if (wonCell && Number(wonCell.winQty || 0) > 0) {
        selectedWinQtys[r.rfqItemId] = String(wonCell.winQty)
      }
    } else if (m.rfqStatus !== 'awarded') {
      const lowest = r.quotes.find((q) => q.isLowest && q.meetsMoq !== false) || r.quotes.find((q) => q.isLowest)
      if (lowest) {
        selectedWinners[r.rfqItemId] = lowest.quoteItemId
        if (Number(lowest.minQty || 0) > Number(r.qty || 0)) {
          selectedWinQtys[r.rfqItemId] = String(lowest.minQty)
        }
      }
    }
  }
}

function onSelectWinner(rfqItemId: string, cell: { quoteItemId: string; minQty: string | number }) {
  selectedWinners[rfqItemId] = cell.quoteItemId
  const minQ = Number(cell.minQty || 0)
  const curQ = Number(selectedWinQtys[rfqItemId] || 0)
  if (minQ > curQ) {
    selectedWinQtys[rfqItemId] = String(cell.minQty)
    ElMessage.info(`该报价阶梯起订量为 ${formatQty(cell.minQty)}，已自动将本行中标数量调整至起订量`)
  }
}

async function openCompareById(rfqId: string) {
  compareVisible.value = true
  compareLoading.value = true
  compareMatrix.value = null
  try {
    await refreshCompareMatrix(rfqId)
  } finally {
    compareLoading.value = false
  }
}

async function openCompare(row: PurRFQ) {
  await openCompareById(row.id)
}

async function confirmAward() {
  if (!compareMatrix.value || isCompareLocked.value) return
  const lines = compareMatrix.value.rows
    .filter((r) => selectedWinners[r.rfqItemId])
    .map((r) => ({
      rfqItemId: r.rfqItemId,
      quoteItemId: selectedWinners[r.rfqItemId],
      winQty: selectedWinQtys[r.rfqItemId] || r.qty,
    }))
  if (!lines.length) {
    ElMessage.warning('请至少为一条询价物料选择中标报价')
    return
  }
  await ElMessageBox.confirm(
    '确认按当前选择定标？定标后将锁定中标结果，不可再次更改，随后可直接下推采购订单或沉淀价目表。',
    '确认定标',
    { type: 'warning', confirmButtonText: '确认定标', cancelButtonText: '再核对一下' },
  )
  awarding.value = true
  try {
    await awardRFQ(compareMatrix.value.rfqId, { awardReason: awardReason.value.trim(), lines })
    ElMessage.success('比价定标已完成，结果已锁定')
    await refreshCompareMatrix(compareMatrix.value.rfqId)
    await load()
    if (drawerVisible.value && currentDetail.value?.id === compareMatrix.value.rfqId) {
      await openDetailById(compareMatrix.value.rfqId)
    }
  } finally {
    awarding.value = false
  }
}

async function handlePushPriceListById(rfqId: string, mode: 'new' | 'change' = pushPriceMode.value) {
  const modeLabel = mode === 'change' ? '生成价目变更单（已有生效价目表时）' : '沉淀为新采购价目表'
  await ElMessageBox.confirm(`确认将中标结果${modeLabel}？`, '沉淀价目')
  pushing.value = true
  try {
    const res = await pushRFQToPriceList(rfqId, { mode })
    ElMessage.success(`已生成：${res.createdBillNos.join('、')}`)
    await load()
    if (drawerVisible.value && currentDetail.value?.id === rfqId) await openDetailById(rfqId)
  } finally {
    pushing.value = false
  }
}

async function handlePushOrderById(rfqId: string, billNo?: string) {
  await ElMessageBox.confirm(
    `确认将询价单 ${billNo || ''} 的中标结果按中标供应商自动拆单生成采购订单草稿？`,
    '下推采购订单',
    { confirmButtonText: '确认下推', cancelButtonText: '取消' },
  )
  pushing.value = true
  try {
    const res = await pushRFQToOrder(rfqId)
    ElMessage.success(`已拆单生成采购订单：${res.createdBillNos.join('、')}`)
    await load()
    if (drawerVisible.value && currentDetail.value?.id === rfqId) {
      await openDetailById(rfqId)
    }
    if (compareVisible.value && compareMatrix.value?.rfqId === rfqId) {
      await refreshCompareMatrix(rfqId)
    }
  } finally {
    pushing.value = false
  }
}

function goOrderList(billNo?: string) {
  void router.push({ path: '/pur/order', query: billNo ? { billNo } : undefined })
}

function openTrace(row: PurRFQ) {
  traceBillId.value = row.id
  traceBillNo.value = row.billNo
  traceVisible.value = true
}

function supplierQuoteStatusMeta(row: EditableRFQSupplier) {
  if (row.quoteStatus) {
    return metaOf(QUOTE_STATUS_OPTIONS, row.quoteStatus)
  }
  if (row.inviteStatus === 'quoted') {
    return { value: 'confirmed', label: '已报价', tagType: 'success' as const }
  }
  return { value: 'pending', label: '待报价', tagType: 'info' as const }
}

const listColumnDefs: ColumnDef[] = [
  { key: 'billNo', label: '询价单号', locked: true },
  { key: 'title', label: '询价主题' },
  { key: 'billDate', label: '询价日期' },
  { key: 'deadlineAt', label: '报价截止' },
  { key: 'progress', label: '报价进度' },
  { key: 'rfqStatus', label: '寻源状态' },
  { key: 'pushedOrders', label: '下推订单' },
  { key: 'docStatus', label: '审批状态' },
  { key: 'itemCount', label: '物料行数' },
]

const {
  visibleKeys: listVisibleKeys,
  isVisible: isListColVisible,
  resetColumns: resetListColumns,
} = useColumnConfig('pur.rfq.list', listColumnDefs)

type RowActionKey = 'edit' | 'submit' | 'compare' | 'quote' | 'pushOrder' | 'pushPriceList' | 'trace' | 'close' | 'reopen' | 'delete'

interface RowActionItem {
  key: RowActionKey
  label: string
  type?: 'primary' | 'success' | 'warning' | 'danger' | 'info'
  danger?: boolean
  divided?: boolean
}

function getRowActionLayout(row: PurRFQ) {
  const candidates: RowActionItem[] = []
  const editable = (row.docStatus === 'draft' || row.docStatus === 'rejected') && !row.closed
  const published = row.docStatus === 'approved'
  const awarded = row.rfqStatus === 'awarded'
  const hasPushedOrder = Boolean(row.pushedOrderNos && row.pushedOrderNos.length > 0)

  if (editable && hasPerm('pur:rfq:edit')) candidates.push({ key: 'edit', label: '编辑', type: 'primary' })
  if (editable && hasPerm('pur:rfq:submit')) candidates.push({ key: 'submit', label: '提交审批', type: 'primary' })

  if (published && !row.closed && !awarded && hasPerm('pur:quote:add')) {
    candidates.push({ key: 'quote', label: '录报价', type: 'primary' })
  }
  if (published && hasPerm('pur:rfq:award')) {
    candidates.push({ key: 'compare', label: awarded ? '比价结果' : '比价定标', type: awarded ? 'info' : 'warning' })
  }
  if (awarded && !row.closed && !hasPushedOrder && hasPerm('pur:order:add')) {
    candidates.push({ key: 'pushOrder', label: '下推订单', type: 'success' })
  }
  if (awarded && hasPerm('pur:price_list:add')) {
    candidates.push({ key: 'pushPriceList', label: '沉淀价目', type: 'primary' })
  }

  candidates.push({ key: 'trace', label: '单据追溯', type: 'info' })
  if (published && !row.closed && hasPerm('pur:rfq:close')) {
    candidates.push({
      key: 'close',
      label: awarded ? '完结' : '终止询价',
      type: awarded ? 'success' : 'danger',
      danger: !awarded,
    })
  }
  if (row.closed && published && hasPerm('pur:rfq:reopen') && (!awarded || !hasPushedOrder)) {
    candidates.push({ key: 'reopen', label: '重新打开', type: 'primary' })
  }
  if (editable && hasPerm('pur:rfq:remove')) candidates.push({ key: 'delete', label: '删除', type: 'danger', danger: true, divided: true })

  // 根据当前阶段动态突出最核心的下一步操作
  let primaryOrder: RowActionKey[] = ['edit', 'submit']
  if (row.closed) {
    primaryOrder = ['reopen', 'compare', 'pushPriceList']
  } else if (awarded) {
    primaryOrder = ['pushOrder', 'pushPriceList', 'compare']
  } else if (published) {
    primaryOrder = (row.quotedCount || 0) > 0 ? ['compare', 'quote'] : ['quote', 'compare']
  }
  const idx = candidates.findIndex((c) => primaryOrder.includes(c.key))
  const primary = idx >= 0 ? candidates.splice(idx, 1)[0] : null
  if (candidates.length === 1) return { primary, inlineExtra: candidates[0], more: [] }
  return { primary, inlineExtra: null, more: candidates }
}

const rowActionMap = computed(() => {
  const m = new Map<string, ReturnType<typeof getRowActionLayout>>()
  for (const r of rows.value) m.set(r.id, getRowActionLayout(r))
  return m
})

function rowActionsOf(row: PurRFQ) {
  return rowActionMap.value.get(row.id) ?? getRowActionLayout(row)
}

const actionColWidth = useRowActionColWidth(rows, rowActionsOf)

function triggerRowAction(row: PurRFQ, key: RowActionKey) {
  switch (key) {
    case 'edit':
      void openDetailById(row.id, true)
      break
    case 'submit':
      void handleSubmit(row)
      break
    case 'quote':
      void openQuickQuote(row.id)
      break
    case 'compare':
      void openCompare(row)
      break
    case 'pushOrder':
      void handlePushOrderById(row.id, row.billNo)
      break
    case 'pushPriceList':
      void handlePushPriceListById(row.id, 'new')
      break
    case 'trace':
      openTrace(row)
      break
    case 'close':
      void handleClose(row)
      break
    case 'reopen':
      void handleReopen(row)
      break
    case 'delete':
      void handleDelete(row)
      break
  }
}

onMounted(async () => {
  await Promise.all([loadMaster(), load()])
  if (typeof route.query.id === 'string' && route.query.id) {
    await openDetailById(route.query.id)
  }
})
</script>

<template>
  <ListPageLayout
    v-model:visible-keys="listVisibleKeys"
    v-model:page="page"
    v-model:page-size="pageSize"
    :loading="loading"
    :columns="listColumnDefs"
    :total="total"
    @refresh="load"
    @page-change="load"
    @reset-columns="resetListColumns"
  >
    <template #search>
      <el-form :inline="true" :model="query" @submit.prevent="load">
        <el-form-item label="单号/主题">
          <el-input v-model="query.billNo" clearable placeholder="询价单号 / 主题" style="width: 200px" @keyup.enter="load" @clear="load" />
        </el-form-item>
        <el-form-item label="寻源状态">
          <el-select v-model="query.rfqStatus" clearable placeholder="全部" style="width: 120px" @change="load">
            <el-option v-for="o in RFQ_STATUS_OPTIONS" :key="o.value" :label="o.label" :value="o.value" />
          </el-select>
        </el-form-item>
        <el-form-item label="审批状态">
          <el-select v-model="query.docStatus" clearable placeholder="全部" style="width: 115px" @change="load">
            <el-option v-for="o in DOC_STATUS_OPTIONS" :key="o.value" :label="o.label" :value="o.value" />
          </el-select>
        </el-form-item>
        <el-form-item>
          <el-button type="primary" :icon="Search" @click="load">查询</el-button>
          <el-button :icon="Refresh" @click="resetQuery">重置</el-button>
        </el-form-item>
      </el-form>
    </template>

    <template #toolbar>
      <el-button v-perm="'pur:rfq:add'" type="primary" :icon="Plus" @click="openCreate">新增采购询价单</el-button>
    </template>

    <el-table v-loading="loading" :data="rows" height="100%" border stripe>
      <el-table-column v-if="isListColVisible('billNo')" prop="billNo" label="询价单号" width="180" fixed="left">
        <template #default="{ row }">
          <el-link type="primary" underline="never" @click="openDetailById(row.id)">{{ row.billNo }}</el-link>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('title')" prop="title" label="询价主题" min-width="200" show-overflow-tooltip>
        <template #default="{ row }">
          <span class="font-medium">{{ row.title || '-' }}</span>
          <div v-if="row.sourcePrNo" class="text-xs text-gray-400">来源申请 {{ row.sourcePrNo }}</div>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('billDate')" label="询价日期" width="110" align="center">
        <template #default="{ row }">{{ formatDate(row.billDate) }}</template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('deadlineAt')" label="报价截止" width="140" align="center">
        <template #default="{ row }">{{ row.deadlineAt ? row.deadlineAt.slice(0, 16).replace('T', ' ') : '-' }}</template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('progress')" label="报价进度" width="105" align="center">
        <template #default="{ row }">
          <el-tag :type="(row.quotedCount || 0) >= (row.supplierCount || 0) && (row.supplierCount || 0) > 0 ? 'success' : 'info'" size="small">
            {{ row.quotedCount || 0 }} / {{ row.supplierCount || 0 }} 家
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('rfqStatus')" label="寻源状态" width="95" align="center">
        <template #default="{ row }">
          <el-tag :type="rfqStatusMeta(row).tagType" size="small">
            {{ rfqStatusMeta(row).label }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('pushedOrders')" label="下推订单" min-width="150">
        <template #default="{ row }">
          <div v-if="row.pushedOrderNos?.length" class="flex flex-wrap gap-1">
            <el-link
              v-for="no in row.pushedOrderNos"
              :key="no"
              type="success"
              underline="never"
              class="text-xs"
              @click="goOrderList(no)"
            >
              {{ no }}
            </el-link>
          </div>
          <span v-else class="text-xs text-gray-400">-</span>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('docStatus')" label="审批状态" width="95" align="center">
        <template #default="{ row }">
          <el-tag :type="metaOf(DOC_STATUS_OPTIONS, row.docStatus).tagType" size="small">
            {{ metaOf(DOC_STATUS_OPTIONS, row.docStatus).label }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('itemCount')" prop="itemCount" label="物料行数" width="85" align="center" />
      <el-table-column label="操作" :width="actionColWidth" fixed="right">
        <template #default="{ row }">
          <div class="erp-row-actions">
            <el-button link type="primary" @click="openDetailById(row.id)">详情</el-button>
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
            <el-dropdown v-if="rowActionsOf(row).more.length" trigger="click" @command="triggerRowAction(row, $event)">
              <el-button link type="primary">更多<el-icon class="el-icon--right"><ArrowDown /></el-icon></el-button>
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
      <DocFormDrawer
        v-model="drawerVisible"
        title="采购询价单"
        :mode="drawerMode"
        :loading="drawerLoading"
        bill-type="pur_rfq"
        :bill-id="currentDetail?.id || ''"
        :bill-no="form.billNo"
        :doc-status="currentDetail?.docStatus || ''"
        :closed="Boolean(currentDetail?.closed)"
        :badges="headerBadges"
        :source-ref="sourceRef"
        detail-tab-label="询价物料明细"
        :totals="totalBarItems"
        :audit-doc="currentDetail"
        :show-trace-tab="true"
        size="90%"
      >
        <template #toolbar>
          <template v-if="!readonlyMode">
            <el-button size="small" type="primary" :loading="saving" @click="handleSave">保存</el-button>
          </template>
          <template v-else-if="currentDetail">
            <el-button
              v-if="(currentDetail.docStatus === 'draft' || currentDetail.docStatus === 'rejected') && !currentDetail.closed"
              v-perm="'pur:rfq:edit'"
              size="small"
              type="primary"
              plain
              @click="readonlyMode = false"
            >
              编辑
            </el-button>
            <el-button
              v-if="(currentDetail.docStatus === 'draft' || currentDetail.docStatus === 'rejected') && !currentDetail.closed"
              v-perm="'pur:rfq:submit'"
              size="small"
              type="primary"
              plain
              @click="handleSubmit(currentDetail)"
            >
              提交审批
            </el-button>
            <el-button
              v-if="canQuoteCurrent"
              v-perm="'pur:quote:add'"
              size="small"
              type="primary"
              @click="openQuickQuote(currentDetail.id)"
            >
              录入报价
            </el-button>
            <el-button
              v-if="currentDetail.docStatus === 'approved'"
              v-perm="'pur:rfq:award'"
              size="small"
              :type="currentDetail.rfqStatus === 'awarded' ? 'info' : 'warning'"
              :plain="currentDetail.rfqStatus === 'awarded'"
              @click="openCompare(currentDetail)"
            >
              {{ currentDetail.rfqStatus === 'awarded' ? '查看比价结果' : '比价定标' }}
            </el-button>
            <template v-if="currentDetail.rfqStatus === 'awarded'">
              <el-dropdown
                v-if="hasPerm('pur:price_list:add')"
                trigger="click"
                @command="(mode: 'new' | 'change') => handlePushPriceListById(currentDetail!.id, mode)"
              >
                <el-button size="small" type="success" plain :loading="pushing">
                  沉淀价目<el-icon class="el-icon--right"><ArrowDown /></el-icon>
                </el-button>
                <template #dropdown>
                  <el-dropdown-menu>
                    <el-dropdown-item command="new">沉淀为新价目表</el-dropdown-item>
                    <el-dropdown-item command="change">生成价目变更单（已有生效价目表）</el-dropdown-item>
                  </el-dropdown-menu>
                </template>
              </el-dropdown>
              <el-button
                v-if="!currentDetail.closed && !currentDetail.pushedOrderNos?.length"
                v-perm="'pur:order:add'"
                size="small"
                type="primary"
                :loading="pushing"
                @click="handlePushOrderById(currentDetail.id, currentDetail.billNo)"
              >
                下推采购订单
              </el-button>
            </template>
            <el-button
              v-if="currentDetail.docStatus === 'approved' && !currentDetail.closed"
              v-perm="'pur:rfq:close'"
              size="small"
              :type="currentDetail.rfqStatus === 'awarded' ? 'success' : 'danger'"
              plain
              @click="handleClose(currentDetail)"
            >
              {{ currentDetail.rfqStatus === 'awarded' ? '完结' : '终止询价' }}
            </el-button>
            <el-button
              v-if="currentDetail.closed && !currentDetail.pushedOrderNos?.length"
              v-perm="'pur:rfq:reopen'"
              size="small"
              type="primary"
              plain
              @click="handleReopen(currentDetail)"
            >
              重新打开
            </el-button>
          </template>
        </template>

        <template #header>
          <!-- 寻源流程进度引导（查看态展示） -->
          <div v-if="readonlyMode && currentDetail" class="mb-3 rounded bg-gray-50 px-4 py-2.5">
            <el-steps :active="activeStep" finish-status="success" simple>
              <el-step title="发布询价" />
              <el-step title="收集报价" />
              <el-step title="比价定标" />
              <el-step title="下推订单" />
            </el-steps>
            <div v-if="currentDetail.pushedOrderNos?.length" class="mt-2 flex flex-wrap items-center gap-2 text-xs text-gray-600">
              <span>已生成采购订单：</span>
              <el-link
                v-for="no in currentDetail.pushedOrderNos"
                :key="no"
                type="success"
                underline="never"
                @click="goOrderList(no)"
              >
                {{ no }}
              </el-link>
            </div>
          </div>

          <el-form :model="form" label-width="84px" size="small" :disabled="readonlyMode">
            <div class="grid grid-cols-1 gap-x-4 md:grid-cols-3">
              <el-form-item label="询价主题" required>
                <el-input v-model="form.title" placeholder="如：2026Q2 不锈钢板集中询价" />
              </el-form-item>
              <el-form-item label="询价日期" required>
                <el-date-picker v-model="form.billDate" type="date" value-format="YYYY-MM-DD" style="width: 100%" />
              </el-form-item>
              <el-form-item label="报价截止">
                <el-date-picker v-model="form.deadlineAt" type="datetime" value-format="YYYY-MM-DD HH:mm" style="width: 100%" />
              </el-form-item>
              <el-form-item label="币别">
                <el-select v-model="form.currencyCode" style="width: 100%">
                  <el-option v-for="c in currencies" :key="c.currencyCode" :label="`${c.currencyCode} ${c.currencyName}`" :value="c.currencyCode" />
                </el-select>
              </el-form-item>
              <el-form-item label="含税口径">
                <el-switch v-model="form.taxIncluded" active-text="含税" inactive-text="未税" />
              </el-form-item>
              <el-form-item label="备注">
                <el-input v-model="form.remark" placeholder="交货要求、质保要求等" />
              </el-form-item>
            </div>
          </el-form>

          <!-- 受邀供应商与页内报价操作区 -->
          <div class="mt-3 rounded border border-gray-200 p-3">
            <div class="mb-2 flex items-center justify-between">
              <span class="text-sm font-medium text-gray-700">受邀供应商与报价进度</span>
              <el-button v-if="!readonlyMode" type="primary" plain size="small" @click="form.suppliers.push(emptySupplier())">
                + 添加受邀供应商
              </el-button>
            </div>
            <el-table :data="form.suppliers" border size="small" empty-text="暂未指定受邀供应商">
              <el-table-column label="供应商" min-width="210">
                <template #default="{ row }">
                  <el-select v-if="!readonlyMode" v-model="row.supplierId" filterable placeholder="选择供应商" style="width: 100%" @change="onSupplierChange(row)">
                    <el-option v-for="s in suppliers" :key="s.id" :label="`${s.supplierCode} ${s.supplierName}`" :value="s.id" />
                  </el-select>
                  <span v-else>{{ supplierMap.get(row.supplierId)?.supplierCode }} {{ supplierMap.get(row.supplierId)?.supplierName }}</span>
                </template>
              </el-table-column>
              <el-table-column label="联系人" width="110">
                <template #default="{ row }">
                  <el-input v-if="!readonlyMode" v-model="row.contactName" size="small" />
                  <span v-else>{{ row.contactName || '-' }}</span>
                </template>
              </el-table-column>
              <el-table-column label="联系电话" width="130">
                <template #default="{ row }">
                  <el-input v-if="!readonlyMode" v-model="row.contactPhone" size="small" />
                  <span v-else>{{ row.contactPhone || '-' }}</span>
                </template>
              </el-table-column>
              <el-table-column v-if="readonlyMode" label="报价状态" width="95" align="center">
                <template #default="{ row }">
                  <el-tag :type="supplierQuoteStatusMeta(row).tagType" size="small">
                    {{ supplierQuoteStatusMeta(row).label }}
                  </el-tag>
                </template>
              </el-table-column>
              <el-table-column v-if="readonlyMode && canViewPurPrice" label="含税报价总额" width="125" align="right">
                <template #default="{ row }">
                  <span v-if="row.quoteAmountWithTax != null" class="font-mono font-medium">
                    {{ form.currencyCode }} {{ formatPrice(row.quoteAmountWithTax) }}
                  </span>
                  <span v-else class="text-gray-400">-</span>
                </template>
              </el-table-column>
              <el-table-column v-if="readonlyMode" label="报价单 / 操作" width="175" align="center">
                <template #default="{ row }">
                  <template v-if="row.quoteId">
                    <el-link
                      type="primary"
                      underline="never"
                      @click="openQuickQuote(currentDetail!.id, row.supplierId, row.quoteId)"
                    >
                      {{ row.quoteBillNo || '查看报价' }}
                    </el-link>
                    <el-button
                      v-if="(row.quoteStatus === 'draft' || row.quoteStatus === 'rejected') && canQuoteCurrent"
                      link
                      type="success"
                      size="small"
                      class="ml-2"
                      @click="openQuickQuote(currentDetail!.id, row.supplierId, row.quoteId)"
                    >
                      去确认
                    </el-button>
                  </template>
                  <el-button
                    v-else-if="canQuoteCurrent"
                    v-perm="'pur:quote:add'"
                    link
                    type="primary"
                    size="small"
                    @click="openQuickQuote(currentDetail!.id, row.supplierId)"
                  >
                    录入报价
                  </el-button>
                  <span v-else class="text-xs text-gray-400">
                    {{ currentDetail?.docStatus !== 'approved' ? '发布后可录' : '-' }}
                  </span>
                </template>
              </el-table-column>
              <el-table-column v-if="!readonlyMode" label="操作" width="60" align="center">
                <template #default="{ $index }">
                  <el-button link type="danger" size="small" @click="form.suppliers.splice($index, 1)">删</el-button>
                </template>
              </el-table-column>
            </el-table>
          </div>
        </template>

        <template #detail-toolbar>
          <el-button v-if="!readonlyMode" type="primary" plain size="small" @click="form.items.push(emptyItem())">
            + 新增询价物料
          </el-button>
        </template>

        <el-table :data="form.items" border stripe size="small">
          <el-table-column type="index" label="#" width="45" align="center" />
          <el-table-column label="物料" min-width="220">
            <template #default="{ row }">
              <el-select v-if="!readonlyMode" v-model="row.itemId" filterable placeholder="选择物料" style="width: 100%" @change="onItemChange(row)">
                <el-option v-for="it in items" :key="it.id" :label="`${it.itemCode} ${it.itemName}${it.spec ? ' (' + it.spec + ')' : ''}`" :value="it.id" />
              </el-select>
              <span v-else>{{ itemMap.get(row.itemId)?.itemCode }} {{ itemMap.get(row.itemId)?.itemName }}</span>
            </template>
          </el-table-column>
          <el-table-column label="单位" width="75" align="center">
            <template #default="{ row }">{{ itemMap.get(row.itemId)?.baseUnitName || '-' }}</template>
          </el-table-column>
          <el-table-column label="询价数量" width="110" align="right">
            <template #default="{ row }">
              <el-input v-if="!readonlyMode" v-model="row.qty" size="small" />
              <span v-else class="tabular-nums">{{ formatQty(row.qty) }}</span>
            </template>
          </el-table-column>
          <el-table-column label="需求日期" width="135" align="center">
            <template #default="{ row }">
              <el-date-picker v-if="!readonlyMode" v-model="row.requiredDate" type="date" value-format="YYYY-MM-DD" size="small" style="width: 120px" />
              <span v-else>{{ formatDate(row.requiredDate) }}</span>
            </template>
          </el-table-column>
          <el-table-column v-if="canViewPurPrice" label="目标价(含税)" width="115" align="right">
            <template #default="{ row }">
              <el-input v-if="!readonlyMode" v-model="row.targetPrice" size="small" />
              <span v-else class="font-mono">{{ formatPrice(row.targetPrice) }}</span>
            </template>
          </el-table-column>
          <el-table-column v-if="readonlyMode" label="中标供应商 / 中标价(含税)" min-width="180">
            <template #default="{ row }">
              <template v-if="row.awardedSupplierName">
                <el-tag type="success" size="small">{{ row.awardedSupplierName }}</el-tag>
                <span v-if="canViewPurPrice && row.awardedPrice != null" class="ml-2 font-mono text-emerald-700">
                  {{ formatPrice(row.awardedPrice) }}
                </span>
              </template>
              <span v-else class="text-gray-400">待定标</span>
            </template>
          </el-table-column>
          <el-table-column label="备注" min-width="130">
            <template #default="{ row }">
              <el-input v-if="!readonlyMode" v-model="row.remark" size="small" />
              <span v-else>{{ row.remark || '-' }}</span>
            </template>
          </el-table-column>
          <el-table-column v-if="!readonlyMode" label="操作" width="55" align="center">
            <template #default="{ $index }">
              <el-button link type="danger" size="small" :disabled="form.items.length <= 1" @click="form.items.splice($index, 1)">删</el-button>
            </template>
          </el-table-column>
        </el-table>
      </DocFormDrawer>

      <!-- 页内快速报价抽屉（零跳转） -->
      <QuickQuoteDrawer
        v-model="quickQuoteVisible"
        :rfq="quickQuoteRFQ"
        :initial-supplier-id="quickQuoteSupplierId"
        :quote-id="quickQuoteId"
        :items="items"
        :suppliers="suppliers"
        :currencies="currencies"
        :tax-rates="taxRates"
        @saved="onQuickQuoteSaved"
        @go-compare="openCompareById"
      />

      <!-- 比价定标抽屉 -->
      <el-drawer
        v-model="compareVisible"
        :title="`${isCompareLocked ? '比价定标结果' : '比价定标'} · ${compareMatrix?.billNo || ''}`"
        size="88%"
        destroy-on-close
      >
        <div v-loading="compareLoading" class="space-y-4">
          <div v-if="compareMatrix" class="flex flex-wrap items-center justify-between gap-2 rounded bg-gray-50 px-3 py-2 text-sm">
            <div class="flex flex-wrap items-center gap-2">
              <span class="font-medium">{{ compareMatrix.title || compareMatrix.billNo }}</span>
              <el-tag size="small" :type="rfqStatusMeta(compareMatrix).tagType">
                {{ rfqStatusMeta(compareMatrix).label }}
              </el-tag>
              <span v-if="compareMatrix.awardedAt" class="text-xs text-gray-500">
                定标时间：{{ formatDateTime(compareMatrix.awardedAt) }}
              </span>
            </div>
            <div class="flex flex-wrap items-center gap-2">
              <template v-if="!isCompareLocked && hasPerm('pur:quote:add')">
                <el-button size="small" type="primary" plain @click="openQuickQuote(compareMatrix.rfqId)">
                  + 补录报价
                </el-button>
              </template>
              <template v-if="compareMatrix.rfqStatus === 'awarded'">
                <el-radio-group v-model="pushPriceMode" size="small">
                  <el-radio-button value="new">沉淀新价目表</el-radio-button>
                  <el-radio-button value="change">生成价目变更单</el-radio-button>
                </el-radio-group>
                <el-button
                  v-perm="'pur:price_list:add'"
                  type="success"
                  size="small"
                  :loading="pushing"
                  @click="handlePushPriceListById(compareMatrix.rfqId, pushPriceMode)"
                >
                  沉淀价目
                </el-button>
                <el-button
                  v-if="!compareMatrix.closed && !compareMatrix.pushedOrderNos?.length"
                  v-perm="'pur:order:add'"
                  type="primary"
                  size="small"
                  :loading="pushing"
                  @click="handlePushOrderById(compareMatrix.rfqId, compareMatrix.billNo)"
                >
                  下推采购订单
                </el-button>
                <el-tag v-else type="success" size="small">
                  已下推订单：{{ compareMatrix.pushedOrderNos?.join('、') || '' }}
                </el-tag>
              </template>
            </div>
          </div>

          <el-alert
            v-if="compareMatrix && isCompareLocked"
            type="success"
            :closable="false"
            show-icon
            :title="
              compareMatrix.closed
                ? compareMatrix.rfqStatus === 'awarded'
                  ? '该询价单已完结，定标结果已锁定，仅供查看比价记录。'
                  : '该询价单已终止，仅供查看比价记录。'
                : compareMatrix.rfqStatus === 'awarded'
                  ? '该询价单已完成定标，中标结果已锁定，不可再次更改。'
                  : '该询价单尚未定标，请选择中标报价。'
            "
          />
          <el-alert
            v-else-if="compareMatrix && (compareMatrix.supplierCount || 0) > (compareMatrix.quotedCount || 0)"
            type="info"
            :closable="false"
            show-icon
            :title="`受邀 ${compareMatrix.supplierCount} 家供应商中已有 ${compareMatrix.quotedCount || 0} 家确认报价，尚有 ${(compareMatrix.supplierCount || 0) - (compareMatrix.quotedCount || 0)} 家未报价。`"
          />

          <div v-for="row in compareMatrix?.rows || []" :key="row.rfqItemId" class="rounded border border-gray-200 p-3">
            <div class="mb-2 flex flex-wrap items-center justify-between gap-2 text-sm">
              <div class="flex flex-wrap items-center gap-3">
                <div>
                  <span class="font-semibold">{{ row.lineNo }}. {{ row.itemCode }} {{ row.itemName }}</span>
                  <span v-if="row.spec" class="ml-1 text-xs text-gray-400">({{ row.spec }})</span>
                </div>
                <span class="text-gray-600">询价数量：{{ formatQty(row.qty) }} {{ row.unitName }}</span>
                <div class="flex items-center gap-1 text-xs text-gray-600">
                  <span>中标数量：</span>
                  <el-input
                    v-if="!isCompareLocked"
                    v-model="selectedWinQtys[row.rfqItemId]"
                    size="small"
                    style="width: 82px"
                  />
                  <b v-else class="text-gray-800">{{ formatQty(selectedWinQtys[row.rfqItemId] || row.qty) }}</b>
                  <span>{{ row.unitName }}</span>
                </div>
              </div>
              <div v-if="canViewPurPrice" class="flex gap-4 text-xs text-gray-500">
                <span>现行价目价(含税)：<b class="text-gray-700">{{ row.currentListPrice ? formatPrice(row.currentListPrice) : '-' }}</b></span>
                <span>目标价(含税)：<b class="text-gray-700">{{ row.targetPrice ? formatPrice(row.targetPrice) : '-' }}</b></span>
                <span>最低报价(含税)：<b class="text-emerald-600">{{ row.lowestPriceWithTax ? formatPrice(row.lowestPriceWithTax) : '-' }}</b></span>
              </div>
            </div>

            <el-table :data="row.quotes" border size="small" empty-text="暂无已确认的供应商报价">
              <el-table-column label="中标" width="65" align="center">
                <template #default="{ row: cell }">
                  <el-radio
                    :model-value="selectedWinners[row.rfqItemId]"
                    :value="cell.quoteItemId"
                    :disabled="isCompareLocked"
                    @change="onSelectWinner(row.rfqItemId, cell)"
                  >
                    {{ '' }}
                  </el-radio>
                </template>
              </el-table-column>
              <el-table-column label="供应商" min-width="200">
                <template #default="{ row: cell }">
                  <span class="font-medium">{{ cell.supplierCode }} {{ cell.supplierName }}</span>
                  <el-tag v-if="cell.isLowest" type="success" size="small" class="ml-1">最低价</el-tag>
                  <el-tag v-if="cell.isMatchedTier" type="primary" effect="plain" size="small" class="ml-1">命中阶梯</el-tag>
                  <el-tag v-if="cell.meetsMoq === false" type="warning" effect="plain" size="small" class="ml-1">高于需求量</el-tag>
                  <el-tag v-if="cell.isWinner" type="warning" size="small" class="ml-1">已中标</el-tag>
                </template>
              </el-table-column>
              <el-table-column prop="quoteBillNo" label="报价单号" width="150" />
              <el-table-column label="起订量(≥)" width="95" align="right">
                <template #default="{ row: cell }">
                  <span :class="cell.meetsMoq === false ? 'font-medium text-orange-600' : ''">{{ formatQty(cell.minQty) }}</span>
                </template>
              </el-table-column>
              <el-table-column v-if="canViewPurPrice" label="未税单价" width="105" align="right">
                <template #default="{ row: cell }"><span class="font-mono">{{ formatPrice(cell.price) }}</span></template>
              </el-table-column>
              <el-table-column label="税率%" width="70" align="right">
                <template #default="{ row: cell }">{{ cell.taxRate }}%</template>
              </el-table-column>
              <el-table-column v-if="canViewPurPrice" label="含税单价" width="110" align="right">
                <template #default="{ row: cell }">
                  <span class="font-mono font-semibold" :class="cell.isLowest ? 'text-emerald-600' : 'text-blue-600'">
                    {{ formatPrice(cell.priceWithTax) }}
                  </span>
                </template>
              </el-table-column>
              <el-table-column v-if="canViewPurPrice" label="距最低价" width="105" align="right">
                <template #default="{ row: cell }">
                  <span v-if="cell.isLowest" class="text-emerald-600">基准</span>
                  <span v-else class="text-orange-600">+{{ cell.diffFromLowestPct || '0' }}%</span>
                </template>
              </el-table-column>
              <el-table-column v-if="canViewPurPrice" label="较现行价目" width="105" align="right">
                <template #default="{ row: cell }">
                  <span v-if="cell.diffFromRefPct" :class="Number(cell.diffFromRefPct) > 0 ? 'text-red-500' : 'text-emerald-600'">
                    {{ Number(cell.diffFromRefPct) > 0 ? '+' : '' }}{{ cell.diffFromRefPct }}%
                  </span>
                  <span v-else class="text-gray-400">-</span>
                </template>
              </el-table-column>
              <el-table-column label="交期(天)" width="85" align="center">
                <template #default="{ row: cell }">{{ cell.leadTimeDays }} 天</template>
              </el-table-column>
            </el-table>
          </div>

          <div class="rounded border border-gray-200 p-3">
            <div class="mb-1 text-xs font-medium text-gray-600">
              {{ isCompareLocked ? '定标说明' : '定标说明（存在非最低价中标时必填）' }}
            </div>
            <el-input
              v-if="!isCompareLocked"
              v-model="awardReason"
              type="textarea"
              :rows="2"
              placeholder="如：交期更短、质量历史评分更优、含运费包送到厂等"
            />
            <div v-else class="rounded bg-gray-50 px-3 py-2 text-sm text-gray-700">
              {{ awardReason || '无定标说明（最低价中标）' }}
            </div>
            <div class="mt-3 flex justify-end gap-2">
              <el-button @click="compareVisible = false">关闭</el-button>
              <el-button
                v-if="!isCompareLocked"
                v-perm="'pur:rfq:award'"
                type="primary"
                :loading="awarding"
                @click="confirmAward"
              >
                确认定标
              </el-button>
            </div>
          </div>
        </div>
      </el-drawer>

      <DocTraceDrawer v-model="traceVisible" bill-type="pur_rfq" :bill-id="traceBillId" :bill-no="traceBillNo" />
    </template>
  </ListPageLayout>
</template>
