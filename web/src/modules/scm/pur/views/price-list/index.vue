<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import { ArrowDown, Download, Plus, Refresh, Search, Upload } from '@element-plus/icons-vue'
import { hasPerm } from '@/kernel/directives/perm'
import {
  DOC_STATUS_OPTIONS,
  PRICE_LIST_EFF_STATUS_OPTIONS,
  PRICE_SCOPE_OPTIONS,
  PRICE_TYPE_OPTIONS,
  addDaysStr,
  closePriceList,
  createPriceList,
  deletePriceList,
  formatDate,
  formatPrice,
  formatQty,
  getPriceList,
  listPriceChanges,
  listPriceLists,
  listPurOrgOptions,
  metaOf,
  submitPriceList,
  todayStr,
  toNumber,
  updatePriceList,
  type PurCurrencyOption,
  type PurPriceChange,
  type PurPriceList,
  type PurPriceListItem,
  type PurSupplierOption,
  type PurTaxRateOption,
} from '../../api'
import { listItems, unwrapList, type MdmItem } from '@/modules/mdm/api'
import {
  DocColumnSelector,
  DocFormDrawer,
  DocTraceDrawer,
  ERP_FIELD_PERMS,
  ImpExpDialog,
  ListPageLayout,
  roundPrice,
  toDecimal,
  useColumnConfig,
  useFieldPerm,
  useRowActionColWidth,
  type ColumnDef,
  type DocBadgeItem,
  type DocSourceRef,
  type DocTabItem,
  type DocTotalItem,
  buildUnifiedStatusOptions,
  unifiedStatusMeta,
} from '@/erp-kit'
import { exportProvider } from '@/modules/platform/api'
import LineChangeDrawer from '../../components/LineChangeDrawer.vue'

interface EditablePriceLine {
  id?: string
  itemId: string
  unitId: string
  minQty: string
  price: string
  taxRate: string
  priceWithTax: string
  leadTimeDays: number
  closed?: boolean
  changeStatus?: string
  changeBillNo?: string
  changeSeq?: number
  changeCount?: number
  remark: string
}

const route = useRoute()
const router = useRouter()
const { canViewPurPrice } = useFieldPerm()

const loading = ref(false)
const saving = ref(false)
const closing = ref(false)
const exporting = ref(false)
const rows = ref<PurPriceList[]>([])
const total = ref(0)
const page = ref(1)
const pageSize = ref(20)

const PRICE_LIST_STATUS_OPTIONS = buildUnifiedStatusOptions(
  { approved: '已生效', closed: '已截止' },
  ['draft', 'pending', 'rejected', 'approved', 'closed', 'voided'],
)

const query = reactive({
  scope: '',
  priceType: '',
  supplierId: '',
  billNo: '',
  status: '',
  onlyEffective: false,
})

const suppliers = ref<PurSupplierOption[]>([])
const items = ref<MdmItem[]>([])
const currencies = ref<PurCurrencyOption[]>([])
const taxRates = ref<PurTaxRateOption[]>([])

const supplierMap = computed(() => {
  const m = new Map<string, PurSupplierOption>()
  for (const s of suppliers.value) m.set(s.id, s)
  return m
})

const itemMap = computed(() => {
  const m = new Map<string, MdmItem>()
  for (const it of items.value) m.set(it.id, it)
  return m
})

const defaultTaxRate = computed(() => {
  const d = taxRates.value.find((t) => t.isDefault)
  return d ? String(d.rate) : '13'
})

// ==================== 抽屉状态 ====================
const drawerVisible = ref(false)
const drawerLoading = ref(false)
const readonlyMode = ref(false)
const editingId = ref('')
const currentDetail = ref<PurPriceList | null>(null)

const drawerMode = computed<'create' | 'edit' | 'view'>(() => {
  if (readonlyMode.value) return 'view'
  return editingId.value ? 'edit' : 'create'
})

const form = reactive({
  billNo: '',
  name: '',
  scope: 'supplier' as 'supplier' | 'general',
  supplierId: '',
  priceType: 'purchase' as 'purchase' | 'outsource' | 'vmi',
  isDefault: false,
  currencyCode: 'CNY',
  taxIncluded: true,
  effectiveFrom: todayStr(),
  effectiveTo: addDaysStr(180),
  replacedFromId: '',
  replacedFromBillNo: '',
  remark: '',
  items: [] as EditablePriceLine[],
})

// 手动截止弹窗
const closeVisible = ref(false)
const closeTarget = ref<PurPriceList | null>(null)
const closeForm = reactive({
  mode: 'immediate' as 'immediate' | 'date',
  effectiveTo: todayStr(),
  reason: '',
})

// 导入、关联变更单 & 追溯
const impVisible = ref(false)
const impMergeMode = ref<'upsert' | 'append' | 'replace'>('upsert')
const lineChangeVisible = ref(false)
const lineChangeLineId = ref('')
const lineChangeLabel = ref('')
const traceVisible = ref(false)
const traceBillId = ref('')
const traceBillNo = ref('')
const relatedChanges = ref<PurPriceChange[]>([])
const relatedChangesLoading = ref(false)

const impExtra = computed(() => ({
  priceListId: editingId.value,
  mergeMode: impMergeMode.value,
}))

// ==================== 明细列筛选 ====================
const {
  columns: lineColumns,
  presets: linePresets,
  visibleKeys: lineVisibleKeys,
  activePresetKey: lineActivePreset,
  isVisible: isColVisible,
  applyPreset: applyLinePreset,
  resetColumns: resetLineColumns,
} = useColumnConfig(
  'pur_price_list_lines',
  [
    { key: 'item', label: '物料', group: '核心', locked: true },
    { key: 'unit', label: '单位', group: '核心', defaultVisible: true },
    { key: 'minQty', label: '起订量', group: '核心', locked: true },
    { key: 'changeStatus', label: '变更/行状态', group: '状态', defaultVisible: true },
    { key: 'refPurPrice', label: '基础资料参考价', group: '价税参考', defaultVisible: true, perm: ERP_FIELD_PERMS.PUR_PRICE },
    { key: 'price', label: '未税单价', group: '价税参考', locked: true, perm: ERP_FIELD_PERMS.PUR_PRICE },
    { key: 'taxRate', label: '税率%', group: '价税参考', defaultVisible: true, perm: ERP_FIELD_PERMS.PUR_PRICE },
    { key: 'priceWithTax', label: '含税单价', group: '价税参考', locked: true, perm: ERP_FIELD_PERMS.PUR_PRICE },
    { key: 'leadTimeDays', label: '交期(天)', group: '交货', defaultVisible: true },
    { key: 'remark', label: '备注', group: '扩展', defaultVisible: false },
  ],
  [
    { key: 'compact', label: '精简', keys: ['item', 'unit', 'minQty', 'changeStatus', 'price', 'priceWithTax'] },
    { key: 'all', label: '全部列', keys: '*' },
  ],
)

// ==================== 抽屉页签与徽标 ====================
const bodyTabs = computed<DocTabItem[]>(() => {
  if (!currentDetail.value?.id) return []
  return [
    { name: 'changes', label: '价目变更记录', badge: relatedChanges.value.length || undefined },
  ]
})

const headerBadges = computed<DocBadgeItem[]>(() => {
  const badges: DocBadgeItem[] = []
  const sc = currentDetail.value?.scope || form.scope
  badges.push({
    label: metaOf(PRICE_SCOPE_OPTIONS, sc).label,
    type: sc === 'general' ? 'success' : 'primary',
    effect: 'plain',
  })
  const pt = currentDetail.value?.priceType || form.priceType
  badges.push({
    label: metaOf(PRICE_TYPE_OPTIONS, pt).label,
    type: metaOf(PRICE_TYPE_OPTIONS, pt).tagType || 'info',
    effect: 'light',
  })
  if (currentDetail.value?.isDefault) {
    badges.push({ label: '默认价目表', type: 'warning', effect: 'light' })
  }
  if (currentDetail.value?.effectiveStatus) {
    const eff = metaOf(PRICE_LIST_EFF_STATUS_OPTIONS, currentDetail.value.effectiveStatus)
    badges.push({ label: eff.label, type: eff.tagType || 'info', effect: 'light' })
  }
  return badges
})

const sourceRef = computed<DocSourceRef | null>(() => {
  const id = currentDetail.value?.replacedFromId || form.replacedFromId
  const billNo = currentDetail.value?.replacedFromBillNo || form.replacedFromBillNo
  if (!id || !billNo) return null
  return {
    label: '替换自旧表',
    billNo,
    onClick: () => openDetailById(id),
  }
})

const totalBarItems = computed<DocTotalItem[]>(() => {
  const activeCount = form.items.filter((l) => l.itemId && !l.closed).length
  const closedCount = form.items.filter((l) => l.itemId && l.closed).length
  return [
    { label: '有效报价行数', value: activeCount, highlight: true },
    { label: '已停用行数', value: closedCount, muted: true },
    { label: '含税口径', value: form.taxIncluded ? '含税定价' : '未税定价' },
  ]
})

// ==================== 价格换算（Decimal 精确计算） ====================
function recalcSingleLine(line: EditablePriceLine, fromTaxIncluded: boolean) {
  const tr = toDecimal(line.taxRate || '0')
  const factor = toDecimal(1).add(tr.div(100))
  if (fromTaxIncluded) {
    const pwt = roundPrice(toDecimal(line.priceWithTax || '0'))
    line.priceWithTax = pwt.toString()
    line.price = roundPrice(pwt.div(factor)).toString()
  } else {
    const p = roundPrice(toDecimal(line.price || '0'))
    line.price = p.toString()
    line.priceWithTax = roundPrice(p.mul(factor)).toString()
  }
}

function calcBatchViaKit(fromTaxIncluded: boolean) {
  if (!form.items.length) return
  for (const li of form.items) {
    recalcSingleLine(li, fromTaxIncluded)
  }
}

function emptyLine(itemId = '', minQty = '1'): EditablePriceLine {
  const it = itemId ? itemMap.value.get(itemId) : undefined
  return {
    itemId,
    unitId: it?.baseUnitId || '',
    minQty,
    price: '0',
    taxRate: defaultTaxRate.value,
    priceWithTax: '0',
    leadTimeDays: it?.leadTimeDays || 7,
    closed: false,
    remark: '',
  }
}

function onItemChange(line: EditablePriceLine) {
  const it = itemMap.value.get(line.itemId)
  if (!it) return
  line.unitId = it.baseUnitId || ''
  if (!line.leadTimeDays && it.leadTimeDays) {
    line.leadTimeDays = it.leadTimeDays
  }
  // 注：严禁自动带入 mdm_item.refPurPrice 作为报价，仅在「基础资料参考价」列只读展示
}

function onScopeChange(scope: 'supplier' | 'general') {
  if (scope === 'general') {
    form.supplierId = ''
  }
}

function onSupplierChange(supId: string) {
  const sup = supplierMap.value.get(supId)
  if (sup && sup.currencyCode) {
    form.currencyCode = sup.currencyCode
  }
}

function addLine() {
  form.items.push(emptyLine())
}

function removeLine(idx: number) {
  if (form.items.length <= 1) return
  form.items.splice(idx, 1)
}

function refPriceText(itemId: string): string {
  const it = itemMap.value.get(itemId)
  if (!it || it.refPurPrice === null || it.refPurPrice === undefined || it.refPurPrice === '') {
    return '-'
  }
  return formatPrice(it.refPurPrice)
}

function changeTypeLabel(t?: string): string {
  if (t === 'add') return '新增'
  if (t === 'cancel') return '已停用'
  if (t === 'modify') return '已调价'
  return '原始'
}

function changeTypeTag(t?: string): 'success' | 'danger' | 'warning' | 'info' {
  if (t === 'add') return 'success'
  if (t === 'cancel') return 'danger'
  if (t === 'modify') return 'warning'
  return 'info'
}

// ==================== 数据加载 ====================
async function loadMaster() {
  const [orgRes, itemRes] = await Promise.all([
    listPurOrgOptions().catch(() => ({ suppliers: [], currencies: [], taxRates: [] })),
    listItems({ pageSize: 500 }),
  ])
  suppliers.value = orgRes?.suppliers || []
  items.value = unwrapList(itemRes)
  currencies.value = orgRes?.currencies || []
  taxRates.value = orgRes?.taxRates || []
}

async function load() {
  loading.value = true
  try {
    const res = await listPriceLists({
      scope: query.scope || undefined,
      priceType: query.priceType || undefined,
      supplierId: query.scope === 'general' ? undefined : query.supplierId || undefined,
      billNo: query.billNo || undefined,
      status: query.status || undefined,
      onlyEffective: query.onlyEffective || undefined,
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
  query.scope = ''
  query.priceType = ''
  query.supplierId = ''
  query.billNo = ''
  query.status = ''
  query.onlyEffective = false
  page.value = 1
  load()
}

// ==================== 表单打开与保存 ====================
function resetForm() {
  editingId.value = ''
  currentDetail.value = null
  form.billNo = ''
  form.name = ''
  form.scope = 'supplier'
  form.supplierId = ''
  form.priceType = 'purchase'
  form.isDefault = false
  form.currencyCode = 'CNY'
  form.taxIncluded = true
  form.effectiveFrom = todayStr()
  form.effectiveTo = addDaysStr(180)
  form.replacedFromId = ''
  form.replacedFromBillNo = ''
  form.remark = ''
  form.items = [emptyLine()]
}

function applyDetailToForm(d: PurPriceList) {
  currentDetail.value = d
  editingId.value = d.id
  form.billNo = d.billNo
  form.name = d.name || ''
  form.scope = (d.scope as 'supplier' | 'general') || (d.supplierId ? 'supplier' : 'general')
  form.supplierId = d.supplierId || ''
  form.priceType = (d.priceType as 'purchase' | 'outsource' | 'vmi') || 'purchase'
  form.isDefault = Boolean(d.isDefault)
  form.currencyCode = d.currencyCode || 'CNY'
  form.taxIncluded = Boolean(d.taxIncluded)
  form.effectiveFrom = formatDate(d.effectiveFrom) === '-' ? todayStr() : formatDate(d.effectiveFrom)
  form.effectiveTo = d.effectiveTo ? formatDate(d.effectiveTo) : ''
  form.replacedFromId = d.replacedFromId || ''
  form.replacedFromBillNo = d.replacedFromBillNo || ''
  form.remark = d.remark || ''
  const rawItems: PurPriceListItem[] = d.items || []
  form.items = rawItems.map((it) => ({
    id: it.id,
    itemId: it.itemId,
    unitId: it.unitId || '',
    minQty: String(it.minQty ?? '1'),
    price: it.price !== null && it.price !== undefined ? String(it.price) : '0',
    taxRate: String(it.taxRate ?? defaultTaxRate.value),
    priceWithTax:
      it.priceWithTax !== null && it.priceWithTax !== undefined ? String(it.priceWithTax) : '0',
    leadTimeDays: it.leadTimeDays ?? 7,
    closed: Boolean(it.closed),
    changeStatus: it.changeStatus || 'none',
    changeBillNo: it.changeBillNo || '',
    changeSeq: it.changeSeq || 0,
    changeCount: it.changeCount || 0,
    remark: it.remark || '',
  }))
  if (!form.items.length) {
    form.items = [emptyLine()]
  }
}

function openCreate(defaultScope: 'supplier' | 'general' = 'supplier') {
  resetForm()
  form.scope = defaultScope
  readonlyMode.value = false
  drawerVisible.value = true
}

async function openDetailById(id: string, editAfterLoad = false) {
  drawerVisible.value = true
  drawerLoading.value = true
  readonlyMode.value = !editAfterLoad
  relatedChanges.value = []
  try {
    const d = await getPriceList(id)
    applyDetailToForm(d)
    void loadRelatedChanges(d.id)
  } finally {
    drawerLoading.value = false
  }
}

async function loadRelatedChanges(priceListId: string) {
  if (!priceListId) {
    relatedChanges.value = []
    return
  }
  relatedChangesLoading.value = true
  try {
    const res = await listPriceChanges({ priceListId, page: 1, pageSize: 50 })
    relatedChanges.value = res.list || []
  } catch {
    relatedChanges.value = []
  } finally {
    relatedChangesLoading.value = false
  }
}

function openTrace(row: PurPriceList) {
  traceBillId.value = row.id
  traceBillNo.value = row.billNo
  traceVisible.value = true
}

function openItemImport() {
  if (!editingId.value) {
    ElMessage.warning('请先保存采购价目表草稿，再导入子项行项目明细')
    return
  }
  impMergeMode.value = 'upsert'
  impVisible.value = true
}

async function handleItemsImported() {
  await load()
  if (editingId.value) {
    await openDetailById(editingId.value, !readonlyMode.value)
  }
}

function openDetail(row: PurPriceList, editAfterLoad = false) {
  void openDetailById(row.id, editAfterLoad)
}

async function openReplace(row: PurPriceList) {
  drawerVisible.value = true
  drawerLoading.value = true
  readonlyMode.value = false
  try {
    const d = await getPriceList(row.id)
    resetForm()
    form.scope = (d.scope as 'supplier' | 'general') || (d.supplierId ? 'supplier' : 'general')
    form.supplierId = form.scope === 'general' ? '' : d.supplierId || ''
    form.name = d.name ? `${d.name}（新期）` : ''
    form.priceType = (d.priceType as 'purchase' | 'outsource' | 'vmi') || 'purchase'
    form.isDefault = Boolean(d.isDefault)
    form.currencyCode = d.currencyCode || 'CNY'
    form.taxIncluded = Boolean(d.taxIncluded)
    const oldEnd = d.effectiveTo ? formatDate(d.effectiveTo) : ''
    if (oldEnd && oldEnd !== '-') {
      const nextDay = new Date(`${oldEnd}T00:00:00Z`)
      nextDay.setUTCDate(nextDay.getUTCDate() + 1)
      form.effectiveFrom = nextDay.toISOString().slice(0, 10)
    } else {
      form.effectiveFrom = todayStr()
    }
    form.effectiveTo = ''
    form.replacedFromId = d.id
    form.replacedFromBillNo = d.billNo
    form.remark = `替换旧价目表 ${d.billNo}`
    const rawItems = (d.items || []).filter((it) => !it.closed)
    form.items = rawItems.map((it) => ({
      itemId: it.itemId,
      unitId: it.unitId || '',
      minQty: String(it.minQty ?? '1'),
      price: it.price !== null && it.price !== undefined ? String(it.price) : '0',
      taxRate: String(it.taxRate ?? defaultTaxRate.value),
      priceWithTax:
        it.priceWithTax !== null && it.priceWithTax !== undefined ? String(it.priceWithTax) : '0',
      leadTimeDays: it.leadTimeDays ?? 7,
      remark: it.remark || '',
    }))
    if (!form.items.length) form.items = [emptyLine()]
  } finally {
    drawerLoading.value = false
  }
}

async function handleSave() {
  if (form.scope === 'supplier' && !form.supplierId) {
    ElMessage.warning('供应商价目表必须选择供应商')
    return
  }
  if (!form.effectiveFrom) {
    ElMessage.warning('请选择生效开始日期')
    return
  }
  const validLines = form.items.filter((l) => l.itemId)
  if (!validLines.length) {
    ElMessage.warning('至少保留一条物料报价明细')
    return
  }
  for (let i = 0; i < validLines.length; i++) {
    const l = validLines[i]
    if (toNumber(l.minQty) <= 0) {
      ElMessage.warning(`第 ${i + 1} 行起订量必须大于 0`)
      return
    }
    if (toNumber(l.price) <= 0 && toNumber(l.priceWithTax) <= 0) {
      ElMessage.warning(`第 ${i + 1} 行请填写有效采购单价`)
      return
    }
  }

  saving.value = true
  try {
    const payload = {
      name: form.name.trim(),
      scope: form.scope,
      supplierId: form.scope === 'general' ? null : form.supplierId,
      priceType: form.priceType,
      isDefault: form.isDefault,
      currencyCode: form.currencyCode || 'CNY',
      taxIncluded: form.taxIncluded,
      effectiveFrom: `${form.effectiveFrom}T00:00:00Z`,
      effectiveTo: form.effectiveTo ? `${form.effectiveTo}T23:59:59Z` : null,
      replacedFromId: form.replacedFromId || null,
      remark: form.remark.trim(),
      items: validLines.map((l) => ({
        itemId: l.itemId,
        unitId: l.unitId || itemMap.value.get(l.itemId)?.baseUnitId || '',
        minQty: l.minQty || '1',
        price: l.price || '0',
        taxRate: l.taxRate || '0',
        priceWithTax: l.priceWithTax || '0',
        leadTimeDays: Number(l.leadTimeDays || 0),
        remark: l.remark.trim(),
      })),
    }

    const saved = editingId.value
      ? await updatePriceList(editingId.value, payload)
      : await createPriceList(payload)
    ElMessage.success(editingId.value ? '更新成功' : '创建成功')
    applyDetailToForm(saved)
    readonlyMode.value = true
    await load()
  } finally {
    saving.value = false
  }
}

// ==================== 审批与生命周期动作（无反审核） ====================
async function handleSubmit(row: PurPriceList) {
  await ElMessageBox.confirm(`确认提交价目表「${row.billNo}」进入审批流程吗？`, '提交审批', {
    type: 'info',
  })
  const updated = await submitPriceList(row.id)
  ElMessage.success('已提交审批')
  if (drawerVisible.value && currentDetail.value?.id === row.id) {
    applyDetailToForm(updated)
  }
  await load()
}

async function handleDelete(row: PurPriceList) {
  await ElMessageBox.confirm(`确认删除价目表「${row.billNo}」？删除后不可恢复。`, '删除确认', {
    type: 'warning',
  })
  await deletePriceList(row.id)
  ElMessage.success('已删除')
  if (drawerVisible.value && currentDetail.value?.id === row.id) {
    drawerVisible.value = false
  }
  await load()
}

function openCloseDialog(row: PurPriceList) {
  closeTarget.value = row
  closeForm.mode = 'immediate'
  closeForm.effectiveTo = row.effectiveTo && formatDate(row.effectiveTo) !== '-' ? formatDate(row.effectiveTo) : todayStr()
  closeForm.reason = ''
  closeVisible.value = true
}

async function confirmClose() {
  if (!closeTarget.value) return
  if (closeForm.mode === 'date' && !closeForm.effectiveTo) {
    ElMessage.warning('请选择截止日期')
    return
  }
  closing.value = true
  try {
    const updated = await closePriceList(closeTarget.value.id, {
      immediate: closeForm.mode === 'immediate',
      effectiveTo: closeForm.mode === 'date' ? `${closeForm.effectiveTo}T23:59:59Z` : null,
      reason: closeForm.reason.trim(),
    })
    ElMessage.success(closeForm.mode === 'immediate' ? '已立即截止停用' : '已更新截止日期')
    closeVisible.value = false
    if (drawerVisible.value && currentDetail.value?.id === updated.id) {
      applyDetailToForm(updated)
    }
    await load()
  } finally {
    closing.value = false
  }
}

function goPriceChange(row: PurPriceList) {
  void router.push({ path: '/pur/price-change', query: { priceListId: row.id } })
}

function openLineChange(line: EditablePriceLine) {
  if (!line.id) return
  const it = itemMap.value.get(line.itemId)
  lineChangeLineId.value = line.id
  lineChangeLabel.value = it ? `${it.itemCode} ${it.itemName}` : ''
  lineChangeVisible.value = true
}

function canLaunchChangeOrReplace(row: PurPriceList): boolean {
  return row.docStatus === 'approved' && !row.closed
}

function sanitizeFilename(name: string): string {
  return name
    .replace(/[/\\:*?"<>|]/g, '_')
    .replace(/^[\s.]+|[\s.]+$/g, '')
}

async function handleExport(target?: PurPriceList) {
  exporting.value = true
  try {
    if (target?.id) {
      const baseName = sanitizeFilename(target.name?.trim() || target.billNo || '采购价目表')
      const res = await exportProvider('pur.price_list_item', { priceListId: target.id }, false, `${baseName}.xlsx`)
      if (res.async) {
        ElMessage.info('导出任务已提交，完成后可在「附件管理」下载')
      } else {
        ElMessage.success('导出成功')
      }
      return
    }
    const payload = {
      scope: query.scope || undefined,
      priceType: query.priceType || undefined,
      supplierId: query.scope === 'general' ? undefined : query.supplierId || undefined,
      billNo: query.billNo.trim() || undefined,
      status: query.status || undefined,
      onlyEffective: query.onlyEffective || undefined,
    }
    const res = await exportProvider('pur.price_list', payload, false, '采购价目表汇总.xlsx')
    if (res.async) {
      ElMessage.info('导出任务已提交，完成后可在「附件管理」下载')
    } else {
      ElMessage.success('导出成功')
    }
  } finally {
    exporting.value = false
  }
}

const listColumnDefs: ColumnDef[] = [
  { key: 'billNo', label: '价目表编号', locked: true },
  { key: 'nameScope', label: '名称 / 范围' },
  { key: 'supplier', label: '供应商' },
  { key: 'priceType', label: '价格类型' },
  { key: 'currencyTax', label: '币别 / 口径' },
  { key: 'effectiveRange', label: '有效期' },
  { key: 'docStatus', label: '审批状态' },
  { key: 'effectiveStatus', label: '时效状态' },
  { key: 'itemCount', label: '行数' },
]

const {
  visibleKeys: listVisibleKeys,
  isVisible: isListColVisible,
  resetColumns: resetListColumns,
} = useColumnConfig('pur.price_list.list', listColumnDefs)

type RowActionKey = 'edit' | 'submit' | 'change' | 'replace' | 'close' | 'trace' | 'export' | 'delete'

interface RowActionItem {
  key: RowActionKey
  label: string
  type?: 'primary' | 'success' | 'warning' | 'danger' | 'info'
  danger?: boolean
  divided?: boolean
}

function getRowActionLayout(row: PurPriceList): {
  primary: RowActionItem | null
  inlineExtra: RowActionItem | null
  more: RowActionItem[]
} {
  const candidates: RowActionItem[] = []
  const editable = row.docStatus === 'draft' || row.docStatus === 'rejected'
  if (editable && hasPerm('pur:price_list:edit')) {
    candidates.push({ key: 'edit', label: '编辑', type: 'primary' })
  }
  if (editable && hasPerm('pur:price_list:submit')) {
    candidates.push({ key: 'submit', label: '提交审批', type: 'primary' })
  }
  if (canLaunchChangeOrReplace(row) && hasPerm('pur:price_change:add')) {
    candidates.push({ key: 'change', label: '发起调价', type: 'warning' })
  }
  if (row.docStatus === 'approved' && hasPerm('pur:price_list:add')) {
    candidates.push({ key: 'replace', label: '到期替换', type: 'success' })
  }
  if (canLaunchChangeOrReplace(row) && hasPerm('pur:price_list:close')) {
    candidates.push({ key: 'close', label: '截止', type: 'danger', danger: true })
  }
  if (hasPerm('pur:price_list:export')) {
    candidates.push({ key: 'export', label: '导出明细', type: 'primary' })
  }
  candidates.push({ key: 'trace', label: '单据追溯', type: 'info' })
  if (editable && hasPerm('pur:price_list:remove')) {
    candidates.push({ key: 'delete', label: '删除', type: 'danger', danger: true, divided: true })
  }

  const primaryOrder: RowActionKey[] = ['edit', 'submit', 'change', 'replace']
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

function rowActionsOf(row: PurPriceList) {
  return rowActionMap.value.get(row.id) ?? getRowActionLayout(row)
}

const actionColWidth = useRowActionColWidth(rows, rowActionsOf)

function triggerRowAction(row: PurPriceList, key: RowActionKey) {
  switch (key) {
    case 'edit':
      openDetail(row, true)
      break
    case 'submit':
      void handleSubmit(row)
      break
    case 'change':
      goPriceChange(row)
      break
    case 'replace':
      void openReplace(row)
      break
    case 'close':
      openCloseDialog(row)
      break
    case 'trace':
      openTrace(row)
      break
    case 'export':
      void handleExport(row)
      break
    case 'delete':
      void handleDelete(row)
      break
  }
}

function handleMoreCommand(row: PurPriceList, cmd: string | number | Record<string, unknown>) {
  triggerRowAction(row, cmd as RowActionKey)
}

onMounted(async () => {
  if (typeof route.query.billNo === 'string' && route.query.billNo) {
    query.billNo = route.query.billNo
  }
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
        <el-form-item label="价目范围">
          <el-select v-model="query.scope" clearable placeholder="全部" style="width: 135px" @change="load">
            <el-option
              v-for="opt in PRICE_SCOPE_OPTIONS"
              :key="opt.value"
              :label="opt.label"
              :value="opt.value"
            />
          </el-select>
        </el-form-item>
        <el-form-item label="价格类型">
          <el-select v-model="query.priceType" clearable placeholder="全部" style="width: 110px" @change="load">
            <el-option
              v-for="opt in PRICE_TYPE_OPTIONS"
              :key="opt.value"
              :label="opt.label"
              :value="opt.value"
            />
          </el-select>
        </el-form-item>
        <el-form-item v-if="query.scope !== 'general'" label="供应商">
          <el-select
            v-model="query.supplierId"
            filterable
            clearable
            placeholder="全部供应商"
            style="width: 200px"
            @change="load"
          >
            <el-option
              v-for="s in suppliers"
              :key="s.id"
              :label="`${s.supplierCode} ${s.supplierName}`"
              :value="s.id"
            />
          </el-select>
        </el-form-item>
        <el-form-item label="单号/名称">
          <el-input
            v-model="query.billNo"
            clearable
            placeholder="单号 / 价目表名称"
            style="width: 185px"
            @keyup.enter="load"
            @clear="load"
          />
        </el-form-item>
        <el-form-item label="状态">
          <el-select v-model="query.status" clearable placeholder="全部" style="width: 115px" @change="load">
            <el-option
              v-for="opt in PRICE_LIST_STATUS_OPTIONS"
              :key="opt.value"
              :label="opt.label"
              :value="opt.value"
            />
          </el-select>
        </el-form-item>
        <el-form-item>
          <el-checkbox v-model="query.onlyEffective" @change="load">仅看当前生效</el-checkbox>
        </el-form-item>
        <el-form-item>
          <el-button type="primary" :icon="Search" @click="load">查询</el-button>
          <el-button :icon="Refresh" @click="resetQuery">重置</el-button>
        </el-form-item>
      </el-form>
    </template>

    <template #toolbar>
      <el-button v-perm="'pur:price_list:add'" type="primary" :icon="Plus" @click="openCreate('supplier')">
        新增供应商价目表
      </el-button>
      <el-button v-perm="'pur:price_list:add'" type="success" plain :icon="Plus" @click="openCreate('general')">
        新增通用价目表
      </el-button>
      <el-button v-perm="'pur:price_list:export'" :icon="Download" :loading="exporting" @click="handleExport()">
        导出汇总
      </el-button>
    </template>

    <el-table v-loading="loading" :data="rows" height="100%" border stripe>
      <el-table-column v-if="isListColVisible('billNo')" prop="billNo" label="价目表编号" width="180" fixed="left">
        <template #default="{ row }">
          <div class="flex items-center gap-1">
            <el-link type="primary" underline="never" @click="openDetail(row)">{{ row.billNo }}</el-link>
            <el-tag v-if="row.changed" size="small" type="warning" effect="plain">已调价</el-tag>
          </div>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('nameScope')" label="名称 / 范围" min-width="200" show-overflow-tooltip>
        <template #default="{ row }">
          <div class="flex items-center gap-1.5">
            <el-tag :type="row.scope === 'general' ? 'success' : 'primary'" size="small" effect="plain">
              {{ metaOf(PRICE_SCOPE_OPTIONS, row.scope || 'supplier').label }}
            </el-tag>
            <el-tag v-if="row.isDefault" size="small" type="warning" effect="light">默认</el-tag>
            <span class="truncate font-medium">{{ row.name || (row.scope === 'general' ? '通用采购价目表' : row.supplierName) }}</span>
          </div>
          <div v-if="row.replacedFromBillNo" class="text-xs text-gray-400">
            替换自 {{ row.replacedFromBillNo }}
          </div>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('supplier')" label="供应商" min-width="180" show-overflow-tooltip>
        <template #default="{ row }">
          <span v-if="row.scope === 'general'" class="text-emerald-700">全供应商通用</span>
          <span v-else>{{ row.supplierCode }} {{ row.supplierName }}</span>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('priceType')" label="价格类型" width="85" align="center">
        <template #default="{ row }">
          <el-tag :type="metaOf(PRICE_TYPE_OPTIONS, row.priceType).tagType" size="small">
            {{ metaOf(PRICE_TYPE_OPTIONS, row.priceType).label }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('currencyTax')" label="币别 / 口径" width="105" align="center">
        <template #default="{ row }">
          <span>{{ row.currencyCode }}</span>
          <span class="mx-1 text-gray-300">/</span>
          <span>{{ row.taxIncluded ? '含税' : '未税' }}</span>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('effectiveRange')" label="有效期" min-width="195">
        <template #default="{ row }">
          <span class="tabular-nums">
            {{ formatDate(row.effectiveFrom) }} ~ {{ row.effectiveTo ? formatDate(row.effectiveTo) : '长期' }}
          </span>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('docStatus')" label="状态" width="90" align="center">
        <template #default="{ row }">
          <el-tag :type="unifiedStatusMeta(row.status, row.statusLabel, row.statusTag).tagType" size="small">
            {{ unifiedStatusMeta(row.status, row.statusLabel, row.statusTag).label }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('effectiveStatus')" label="时效状态" width="90" align="center">
        <template #default="{ row }">
          <el-tag
            v-if="row.docStatus === 'approved' && row.effectiveStatus"
            :type="metaOf(PRICE_LIST_EFF_STATUS_OPTIONS, row.effectiveStatus).tagType"
            size="small"
          >
            {{ metaOf(PRICE_LIST_EFF_STATUS_OPTIONS, row.effectiveStatus).label }}
          </el-tag>
          <span v-else class="text-gray-400">-</span>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('itemCount')" prop="itemCount" label="行数" width="65" align="center" />
      <el-table-column label="操作" :width="actionColWidth" fixed="right">
        <template #default="{ row }">
          <div class="erp-row-actions">
            <el-button link type="primary" @click="openDetail(row)">详情</el-button>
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
    <!-- 6 段式价目表抽屉 -->
    <DocFormDrawer
      v-model="drawerVisible"
      title="采购价目表"
      :mode="drawerMode"
      :loading="drawerLoading"
      bill-type="pur_price_list"
      :bill-id="currentDetail?.id || ''"
      :bill-no="form.billNo"
      :doc-status="currentDetail?.docStatus || ''"
      :change-label="currentDetail?.changed ? `已调价 (${currentDetail.lastChangeBillNo || ''})` : ''"
      change-tag-type="warning"
      :closed="Boolean(currentDetail?.closed)"
      :close-reason="currentDetail?.closeReason || ''"
      :badges="headerBadges"
      :source-ref="sourceRef"
      :body-tabs="bodyTabs"
      detail-tab-label="物料报价分录"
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
            v-if="currentDetail.docStatus === 'draft' || currentDetail.docStatus === 'rejected'"
            v-perm="'pur:price_list:edit'"
            size="small"
            type="primary"
            plain
            @click="readonlyMode = false"
          >
            编辑
          </el-button>
          <el-button
            v-perm="'pur:price_list:export'"
            size="small"
            :loading="exporting"
            @click="handleExport(currentDetail)"
          >
            导出
          </el-button>
          <el-button
            v-if="currentDetail.docStatus === 'draft' || currentDetail.docStatus === 'rejected'"
            v-perm="'pur:price_list:submit'"
            size="small"
            type="primary"
            @click="handleSubmit(currentDetail)"
          >
            提交审批
          </el-button>
          <el-button
            v-if="canLaunchChangeOrReplace(currentDetail)"
            v-perm="'pur:price_change:add'"
            size="small"
            type="warning"
            @click="goPriceChange(currentDetail)"
          >
            发起价目变更
          </el-button>
          <el-button
            v-if="currentDetail.docStatus === 'approved'"
            v-perm="'pur:price_list:add'"
            size="small"
            type="success"
            plain
            @click="openReplace(currentDetail)"
          >
            整表到期替换
          </el-button>
          <el-button
            v-if="canLaunchChangeOrReplace(currentDetail)"
            v-perm="'pur:price_list:close'"
            size="small"
            type="danger"
            plain
            @click="openCloseDialog(currentDetail)"
          >
            手动截止
          </el-button>
          <el-button
            v-if="currentDetail.docStatus === 'draft' || currentDetail.docStatus === 'rejected'"
            v-perm="'pur:price_list:remove'"
            size="small"
            type="danger"
            plain
            @click="handleDelete(currentDetail)"
          >
            删除
          </el-button>
        </template>
      </template>

      <template #header>
        <el-alert
          v-if="!readonlyMode && form.replacedFromBillNo"
          type="info"
          :closable="false"
          class="mb-3"
          :title="`正在基于旧价目表「${form.replacedFromBillNo}」创建下期替换表：新表审核后不会自动修改旧表截止日期，如需停用旧表请在旧表点击「手动截止」。`"
        />
        <el-form :model="form" label-width="84px" size="small" :disabled="readonlyMode">
          <div class="grid grid-cols-1 gap-x-4 md:grid-cols-4">
            <el-form-item label="价目范围" required>
              <el-radio-group v-model="form.scope" @change="onScopeChange">
                <el-radio-button value="supplier">供应商</el-radio-button>
                <el-radio-button value="general">通用</el-radio-button>
              </el-radio-group>
            </el-form-item>
            <el-form-item v-if="form.scope === 'supplier'" label="供应商" required>
              <el-select
                v-model="form.supplierId"
                filterable
                placeholder="选择供应商"
                style="width: 100%"
                @change="onSupplierChange"
              >
                <el-option
                  v-for="s in suppliers"
                  :key="s.id"
                  :label="`${s.supplierCode} ${s.supplierName}`"
                  :value="s.id"
                />
              </el-select>
            </el-form-item>
            <el-form-item v-else label="适用范围">
              <el-input model-value="全供应商通用（优先级低于供应商专属价目表）" disabled />
            </el-form-item>
            <el-form-item label="价目表名称">
              <el-input v-model="form.name" placeholder="如：2026Q1框架协议价 / 通用标准价" />
            </el-form-item>
            <el-form-item label="价格类型" required>
              <el-select v-model="form.priceType" style="width: 100%">
                <el-option
                  v-for="opt in PRICE_TYPE_OPTIONS"
                  :key="opt.value"
                  :label="opt.label"
                  :value="opt.value"
                />
              </el-select>
            </el-form-item>
            <el-form-item v-if="canViewPurPrice" label="币别" required>
              <el-select v-model="form.currencyCode" style="width: 100%">
                <el-option
                  v-for="c in currencies"
                  :key="c.currencyCode"
                  :label="`${c.currencyCode} ${c.currencyName}`"
                  :value="c.currencyCode"
                />
              </el-select>
            </el-form-item>
            <el-form-item v-if="canViewPurPrice" label="含税口径">
              <el-switch v-model="form.taxIncluded" active-text="含税定价" inactive-text="未税定价" />
            </el-form-item>
            <el-form-item label="默认价目表">
              <el-switch v-model="form.isDefault" active-text="是（同范围优先）" inactive-text="否" />
            </el-form-item>
            <el-form-item label="生效开始" required>
              <el-date-picker
                v-model="form.effectiveFrom"
                type="date"
                value-format="YYYY-MM-DD"
                style="width: 100%"
              />
            </el-form-item>
            <el-form-item label="生效截止">
              <el-date-picker
                v-model="form.effectiveTo"
                type="date"
                clearable
                placeholder="留空表示长期有效"
                value-format="YYYY-MM-DD"
                style="width: 100%"
              />
            </el-form-item>
            <el-form-item label="备注" class="md:col-span-3">
              <el-input v-model="form.remark" placeholder="调价背景、框架协议编号等说明" />
            </el-form-item>
          </div>
        </el-form>
      </template>

      <template #detail-toolbar>
        <div class="flex flex-wrap items-center gap-2">
          <el-button v-if="!readonlyMode" type="primary" plain size="small" @click="addLine">
            + 新增物料报价
          </el-button>
          <el-button
            v-if="!readonlyMode"
            v-perm="'pur:price_list:import'"
            size="small"
            :icon="Upload"
            @click="openItemImport"
          >
            导入明细
          </el-button>
          <el-button
            v-if="currentDetail?.id"
            v-perm="'pur:price_list:export'"
            size="small"
            :icon="Download"
            :loading="exporting"
            @click="handleExport(currentDetail)"
          >
            导出明细
          </el-button>
          <el-button v-if="!readonlyMode && canViewPurPrice" size="small" @click="calcBatchViaKit(form.taxIncluded)">
            按当前口径重算含/未税价
          </el-button>
          <span class="text-xs text-gray-500">
            同一物料可按不同起订量设置多段阶梯价；「基础资料参考价」仅供人工参考，不会自动作为正式报价带入
          </span>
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

      <el-table :data="form.items" border stripe size="small">
        <el-table-column type="index" label="#" width="45" align="center" />
        <el-table-column label="物料" min-width="230">
          <template #default="{ row }">
            <el-select
              v-if="!readonlyMode"
              v-model="row.itemId"
              filterable
              placeholder="选择物料"
              style="width: 100%"
              @change="onItemChange(row)"
            >
              <el-option
                v-for="it in items"
                :key="it.id"
                :label="`${it.itemCode} ${it.itemName}${it.spec ? ' (' + it.spec + ')' : ''}`"
                :value="it.id"
              />
            </el-select>
            <div v-else :class="row.closed ? 'line-through text-gray-400' : ''">
              {{ itemMap.get(row.itemId)?.itemCode || '' }}
              {{ itemMap.get(row.itemId)?.itemName || '' }}
              <span v-if="itemMap.get(row.itemId)?.spec" class="text-xs text-gray-400">
                ({{ itemMap.get(row.itemId)?.spec }})
              </span>
            </div>
          </template>
        </el-table-column>
        <el-table-column v-if="isColVisible('unit')" label="单位" width="75" align="center">
          <template #default="{ row }">
            {{ itemMap.get(row.itemId)?.baseUnitName || '-' }}
          </template>
        </el-table-column>
        <el-table-column label="起订量(≥)" width="105" align="right">
          <template #default="{ row }">
            <el-input v-if="!readonlyMode" v-model="row.minQty" size="small" />
            <span v-else class="tabular-nums">{{ formatQty(row.minQty) }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="readonlyMode && isColVisible('changeStatus')" label="行状态 / 变更" width="125" align="center">
          <template #default="{ row }">
            <div class="flex items-center justify-center gap-1">
              <el-tag v-if="row.closed" type="danger" size="small">已停用</el-tag>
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
              <span v-else-if="!row.closed" class="text-gray-400">生效中</span>
            </div>
          </template>
        </el-table-column>
        <el-table-column v-if="canViewPurPrice && isColVisible('refPurPrice')" label="基础资料参考价(未税)" width="140" align="right">
          <template #default="{ row }">
            <span class="font-mono text-gray-400">{{ refPriceText(row.itemId) }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="canViewPurPrice" label="未税单价" width="115" align="right">
          <template #default="{ row }">
            <el-input
              v-if="!readonlyMode && !form.taxIncluded"
              v-model="row.price"
              size="small"
              @change="recalcSingleLine(row, false)"
            />
            <span v-else class="font-mono text-gray-600">{{ formatPrice(row.price) }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="isColVisible('taxRate')" label="税率%" width="85" align="right">
          <template #default="{ row }">
            <el-input
              v-if="!readonlyMode"
              v-model="row.taxRate"
              size="small"
              @change="recalcSingleLine(row, form.taxIncluded)"
            />
            <span v-else class="tabular-nums">{{ row.taxRate }}%</span>
          </template>
        </el-table-column>
        <el-table-column v-if="canViewPurPrice" label="含税单价" width="115" align="right">
          <template #default="{ row }">
            <el-input
              v-if="!readonlyMode && form.taxIncluded"
              v-model="row.priceWithTax"
              size="small"
              @change="recalcSingleLine(row, true)"
            />
            <span v-else class="font-mono font-medium text-blue-600">{{ formatPrice(row.priceWithTax) }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="isColVisible('leadTimeDays')" label="交期(天)" width="90" align="center">
          <template #default="{ row }">
            <el-input-number
              v-if="!readonlyMode"
              v-model="row.leadTimeDays"
              :min="0"
              :controls="false"
              size="small"
              style="width: 72px"
            />
            <span v-else class="tabular-nums">{{ row.leadTimeDays }} 天</span>
          </template>
        </el-table-column>
        <el-table-column v-if="isColVisible('remark')" label="备注" min-width="120">
          <template #default="{ row }">
            <el-input v-if="!readonlyMode" v-model="row.remark" size="small" />
            <span v-else>{{ row.remark || '-' }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="!readonlyMode" label="操作" width="60" align="center" fixed="right">
          <template #default="{ $index }">
            <el-button
              link
              type="danger"
              size="small"
              :disabled="form.items.length <= 1"
              @click="removeLine($index)"
            >
              删
            </el-button>
          </template>
        </el-table-column>
      </el-table>

      <template #body-tab-changes>
        <div class="mb-2 flex items-center justify-between">
          <span class="text-xs text-gray-500">关联价目变更单（{{ relatedChanges.length }}）</span>
          <el-button
            v-if="currentDetail && canLaunchChangeOrReplace(currentDetail)"
            v-perm="'pur:price_change:add'"
            link
            type="warning"
            size="small"
            @click="goPriceChange(currentDetail)"
          >
            + 发起新价目变更
          </el-button>
        </div>
        <el-table v-loading="relatedChangesLoading" :data="relatedChanges" border stripe size="small" empty-text="暂无关联价目变更单">
          <el-table-column label="变更单号" width="180">
            <template #default="{ row }">
              <el-link
                type="primary"
                underline="never"
                @click="router.push({ path: '/pur/price-change', query: { id: row.id } })"
              >
                {{ row.billNo }}
              </el-link>
              <el-tag size="small" type="warning" effect="plain" class="ml-1">第{{ row.changeSeq }}次</el-tag>
            </template>
          </el-table-column>
          <el-table-column label="变更日期" width="105" align="center">
            <template #default="{ row }">{{ formatDate(row.billDate) }}</template>
          </el-table-column>
          <el-table-column prop="itemCount" label="行数" width="65" align="center" />
          <el-table-column prop="changeReason" label="调价原因" min-width="160" show-overflow-tooltip />
          <el-table-column label="状态" width="90" align="center">
            <template #default="{ row }">
              <el-tag :type="metaOf(DOC_STATUS_OPTIONS, row.docStatus).tagType" size="small">
                {{ metaOf(DOC_STATUS_OPTIONS, row.docStatus).label }}
              </el-tag>
            </template>
          </el-table-column>
          <el-table-column label="生效时间" width="150">
            <template #default="{ row }">{{ formatDate(row.approvedAt) }}</template>
          </el-table-column>
        </el-table>
      </template>
    </DocFormDrawer>

    <!-- 手动截止弹窗 -->
    <el-dialog v-model="closeVisible" title="手动截止采购价目表" width="480px" destroy-on-close>
      <el-form :model="closeForm" label-width="95px">
        <el-form-item label="目标价目表">
          <el-input :model-value="`${closeTarget?.billNo || ''} ${closeTarget?.name || ''}`" disabled />
        </el-form-item>
        <el-form-item label="截止方式" required>
          <el-radio-group v-model="closeForm.mode">
            <el-radio value="immediate">立即停用（closed=true）</el-radio>
            <el-radio value="date">设置失效日期（effectiveTo）</el-radio>
          </el-radio-group>
        </el-form-item>
        <el-form-item v-if="closeForm.mode === 'date'" label="失效日期" required>
          <el-date-picker
            v-model="closeForm.effectiveTo"
            type="date"
            value-format="YYYY-MM-DD"
            style="width: 100%"
          />
        </el-form-item>
        <el-form-item label="截止说明">
          <el-input
            v-model="closeForm.reason"
            type="textarea"
            :rows="2"
            placeholder="如：新期价目表 PPL-xxx 已启用 / 供应商调价替换"
          />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="closeVisible = false">取消</el-button>
        <el-button type="danger" :loading="closing" @click="confirmClose">确认截止</el-button>
      </template>
    </el-dialog>

    <ImpExpDialog
      v-model="impVisible"
      provider-key="pur.price_list_item"
      title="导入价目表子项明细"
      tip="请下载纯子项行项目模板（无需填主表信息），按物料编码、起订量、单价填写后上传。"
      :extra="impExtra"
      :show-dedup="false"
      @imported="handleItemsImported"
    >
      <template #options>
        <div class="flex items-center gap-3 rounded bg-gray-50 px-3 py-2 text-xs">
          <span class="font-medium text-gray-600">合并方式：</span>
          <el-radio-group v-model="impMergeMode" size="small">
            <el-radio value="upsert">按物料+起订量覆盖并追加（推荐）</el-radio>
            <el-radio value="append">仅追加新行</el-radio>
            <el-radio value="replace">清空后全量重导</el-radio>
          </el-radio-group>
        </div>
      </template>
    </ImpExpDialog>
    <DocTraceDrawer
      v-model="traceVisible"
      bill-type="pur_price_list"
      :bill-id="traceBillId"
      :bill-no="traceBillNo"
    />
    <LineChangeDrawer
      v-model="lineChangeVisible"
      src-type="pur_price_list"
      :src-line-id="lineChangeLineId"
      :item-label="lineChangeLabel"
    />
    </template>
  </ListPageLayout>
</template>
