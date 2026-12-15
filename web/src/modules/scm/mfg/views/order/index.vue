<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import { ArrowDown, Download, Plus, Refresh, Search, Upload } from '@element-plus/icons-vue'
import { hasPerm } from '@/kernel/directives/perm'
import { useAuthStore } from '@/kernel/stores/auth'
import { useTable } from '@/kernel/composables/useTable'
import {
  DocColumnSelector,
  DocFormDrawer,
  DocTraceDrawer,
  ImpExpDialog,
  ListPageLayout,
  useColumnConfig,
  useFieldPerm,
  useRowActionColWidth,
  type ColumnDef,
  type DocTabItem,
  type DocTotalItem,
} from '@/erp-kit'
import { useBillNoQuery } from '../../../components/useBillNoQuery'
import { exportProvider } from '@/modules/impexp/api'
import {
  listItems,
  listBomsByParent,
  listWarehouses,
  pickDefaultWarehouse,
  unwrapList,
  type MdmBom,
  type MdmItem,
  type MdmWarehouse,
} from '@/modules/mdm/api'
import {
  applyMfgSubstitute,
  auditMfgOrder,
  closeMfgOrder,
  createMfgOrder,
  createSubOrderFromShortage,
  deleteMfgOrder,
  getMfgOrder,
  listMfgOrderChanges,
  listMfgOrders,
  listMfgOrgOptions,
  listMfgSubstitutes,
  pushPickFromOrder,
  reReserveMfgOrder,
  releaseMfgOrder,
  submitMfgOrder,
  triggerShortagePr,
  unauditMfgOrder,
  updateMfgOrder,
  type BomRelatedDoc,
  type MfgOrderBomView,
  type MfgOrderChange,
  type MfgOrderDetailResp,
  type MfgOrderStockLine,
  type MfgOrderView,
  type MfgOrgDept,
  type MfgOrgUser,
  type SubstituteCandidate,
} from '../../api'

const router = useRouter()
const authStore = useAuthStore()
const { canViewInvCost } = useFieldPerm()

// ==================== 格式化与状态映射 ====================

const fmtQty = (v?: string | number | null) => {
  if (v === null || v === undefined || v === '') return '0'
  const n = Number(v)
  if (!Number.isFinite(n)) return String(v)
  return String(Math.round(n * 1e6) / 1e6)
}
const fmtMoney = (v?: string | number | null) => {
  if (v === null || v === undefined || v === '') return '0.00'
  const n = Number(v)
  if (!Number.isFinite(n)) return String(v)
  return n.toFixed(2)
}
const fmtDate = (v?: string | null) => (v ? String(v).slice(0, 10) : '-')
const todayStr = () => new Date().toISOString().slice(0, 10)
const addDaysStr = (days: number) => {
  const d = new Date()
  d.setDate(d.getDate() + days)
  return d.toISOString().slice(0, 10)
}

const DOC_STATUS_OPTIONS = [
  { value: 'draft', label: '草稿', type: 'info' as const },
  { value: 'pending', label: '审批中', type: 'warning' as const },
  { value: 'approved', label: '已审核', type: 'success' as const },
  { value: 'rejected', label: '已驳回', type: 'danger' as const },
  { value: 'voided', label: '已作废', type: 'info' as const },
]
const MFG_STATUS_OPTIONS = [
  { value: 'planned', label: '计划中' },
  { value: 'released', label: '已下达' },
  { value: 'started', label: '已开工' },
  { value: 'finished', label: '已完工' },
  { value: 'closed', label: '已结案' },
]

const docStatusMetaOf = (s?: string) =>
  DOC_STATUS_OPTIONS.find((o) => o.value === s) || { value: s || '', label: s || '-', type: 'info' as const }
const mfgStatusLabel = (s: string) =>
  ({ planned: '计划中', released: '已下达', started: '已开工', finished: '已完工', closed: '已结案' }[s] || s)
const mfgStatusTag = (s: string): any =>
  ({ planned: 'info', released: 'primary', started: 'warning', finished: 'success', closed: 'info' }[s] || 'info')
const sourceChannelLabel = (s?: string) =>
  ({ manual: '人工录入', push: '上游下推', import: 'Excel 导入', mcp: 'AI/MCP', system: '系统自动' }[s || ''] || s || '-')
const supplyTypeLabel = (t?: string) => ({ make: '自制', buy: '外购', outsource: '委外' }[t || ''] || '外购')
const supplyTypeTag = (t?: string): any => ({ make: 'warning', buy: 'success', outsource: 'info' }[t || ''] || 'info')
const docTypeLabel = (t: string) => (t === 'mfg_order' ? '生产订单' : '采购申请')
const docStatusLabel = (s: string) =>
  ({ draft: '草稿', pending: '审批中', approved: '已审核', rejected: '已驳回', voided: '已作废', deleted: '已删除' }[s] || s)
const docTagType = (doc: { docType: string; docStatus: string }): any =>
  doc.docStatus === 'approved' ? (doc.docType === 'mfg_order' ? 'warning' : 'success') : 'info'

// ==================== 库存准备状态（前台实时计算） ====================

interface StockSummary {
  total: number
  ready: number
  shortageCount: number
  shortageQty: number
}

function summaryFromStockLines(lines: MfgOrderStockLine[]): StockSummary {
  let ready = 0
  let shortageCount = 0
  let shortageQty = 0
  for (const l of lines) {
    const need = Math.max(0, Number(l.needQty || 0))
    const cover = Math.max(0, Number(l.availableQty || 0)) + Math.max(0, Number(l.reservedQty || 0))
    const sh = Math.max(0, need - cover)
    if (sh > 1e-9) {
      shortageCount++
      shortageQty += sh
    } else {
      ready++
    }
  }
  return { total: lines.length, ready, shortageCount, shortageQty }
}

/** 剩余需求量：应领量 − 已领料 + 已退料。 */
function calcNeedQty(b: any): number {
  return Math.max(0, Number(b.requiredQty || 0) - Number(b.issuedQty || 0) + Number(b.returnedQty || 0))
}
/** 覆盖量：可用库存 + 本单已预扣（未领用部分）。 */
function calcCoverQty(b: any): number {
  return Math.max(0, Number(b.availableQty || 0)) + Math.max(0, Number(b.reservedQty || 0))
}
/** 缺料量由前台按 需求 − 库存 实时计算。 */
function calcShortageQty(b: any): number {
  return Math.max(0, calcNeedQty(b) - calcCoverQty(b))
}

function summaryFromBoms(boms: MfgOrderBomView[]): StockSummary {
  let ready = 0
  let shortageCount = 0
  let shortageQty = 0
  for (const b of boms) {
    const sh = calcShortageQty(b)
    if (sh > 1e-9) {
      shortageCount++
      shortageQty += sh
    } else {
      ready++
    }
  }
  return { total: boms.length, ready, shortageCount, shortageQty }
}

function orderStockSummary(row?: MfgOrderView | MfgOrderDetailResp | null): StockSummary {
  if (!row) return { total: 0, ready: 0, shortageCount: 0, shortageQty: 0 }
  const lines = row.stockLines || []
  if (lines.length) return summaryFromStockLines(lines)
  const boms = (row as MfgOrderDetailResp).boms
  if (boms && boms.length) return summaryFromBoms(boms)
  return { total: 0, ready: 0, shortageCount: 0, shortageQty: 0 }
}

function stockStatusMetaOf(summary: StockSummary) {
  if (!summary.total) return { label: '—', tag: 'info' as any, detail: '未展开用料' }
  if (summary.shortageCount === 0) {
    return { label: '齐备', tag: 'success' as any, detail: `${summary.ready}/${summary.total} 项满足` }
  }
  if (summary.ready === 0) {
    return { label: '缺料', tag: 'danger' as any, detail: `${summary.shortageCount}/${summary.total} 项缺料` }
  }
  return {
    label: '部分缺料',
    tag: 'warning' as any,
    detail: `${summary.ready}/${summary.total} 项满足 · 缺 ${summary.shortageCount} 项`,
  }
}

const hasStockShortage = (row?: MfgOrderView | null) =>
  Boolean(row) && orderStockSummary(row).shortageCount > 0

// ==================== 列表查询 ====================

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
} = useTable<MfgOrderView>(listMfgOrders, {
  billNo: '',
  itemId: '',
  planTrackNo: '',
  docStatus: '',
  mfgStatus: '',
})

useBillNoQuery(query, search)

const items = ref<MdmItem[]>([])
const warehouses = ref<MdmWarehouse[]>([])
const orgUsers = ref<MfgOrgUser[]>([])
const orgDepts = ref<MfgOrgDept[]>([])

const itemMap = computed(() => {
  const m = new Map<string, MdmItem>()
  for (const it of items.value) m.set(it.id, it)
  return m
})
const itemInfoOf = (id?: string | null) => (id ? itemMap.value.get(id) : undefined)
const warehouseNameOf = (id?: string | null) =>
  (id ? warehouses.value.find((w) => w.id === id)?.whName || '' : '')

async function loadRefs() {
  const [itemRes, whRes, orgRes] = await Promise.all([
    listItems({ page: 1, pageSize: 500 }),
    listWarehouses(),
    listMfgOrgOptions().catch(() => ({ users: [], depts: [] })),
  ])
  items.value = unwrapList<MdmItem>(itemRes)
  warehouses.value = unwrapList<MdmWarehouse>(whRes)
  orgUsers.value = orgRes?.users || []
  orgDepts.value = orgRes?.depts || []
}

onMounted(() => {
  loadRefs()
  refresh()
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
  'mfg_order_boms',
  [
    { key: 'item', label: '子件物料', group: '核心字段', locked: true },
    { key: 'supplyType', label: '补货方式', group: '核心字段', defaultVisible: true },
    { key: 'demand', label: '需求量', group: '核心字段', locked: true },
    { key: 'stock', label: '可用库存', group: '库存与缺料', defaultVisible: true },
    { key: 'shortage', label: '缺料', group: '库存与缺料', defaultVisible: true },
    { key: 'warehouse', label: '发料仓', group: '库存与缺料', defaultVisible: false },
    { key: 'issuedQty', label: '已领料', group: '执行进度', defaultVisible: false },
    { key: 'reservedQty', label: '已预扣', group: '执行进度', defaultVisible: false },
    { key: 'relatedDocs', label: '补料安排', group: '执行进度', defaultVisible: false },
    { key: 'remark', label: '行备注', group: '其他信息', defaultVisible: false },
  ],
  [
    { key: 'all', label: '全部', keys: '*' },
    { key: 'compact', label: '精简', keys: ['item', 'demand', 'stock', 'shortage'] },
    {
      key: 'stock',
      label: '备料状态',
      keys: ['item', 'supplyType', 'demand', 'stock', 'shortage', 'relatedDocs'],
    },
    {
      key: 'progress',
      label: '执行进度',
      keys: ['item', 'demand', 'issuedQty', 'reservedQty', 'relatedDocs'],
    },
  ],
)

// ==================== 6 段式编辑 / 详情抽屉 ====================

interface FormBomLine {
  id?: string
  lineNo?: number
  bomItemId?: string | null
  childItemId: string
  unitId: string
  requiredQty: string
  qtyPer?: string
  scrapRate?: string
  issueWhId: string
  remark: string
  itemCode?: string
  itemName?: string
  spec?: string
  unitName?: string
  supplyType?: string
  issuedQty?: string
  returnedQty?: string
  reservedQty?: string
  shortageQty?: string
  availableQty?: string
  onHandQty?: string
  inTransitQty?: string
  pendingQty?: string
  relatedDocs?: BomRelatedDoc[]
  issueWhName?: string
  isSubstituted?: boolean
}

const drawerVisible = ref(false)
const drawerLoading = ref(false)
const drawerMode = ref<'create' | 'edit' | 'view'>('create')
const saving = ref(false)
const editingId = ref('')
const currentOrder = ref<MfgOrderDetailResp | null>(null)
const orderChanges = ref<MfgOrderChange[]>([])
// 产成品可选 BOM 列表（用于新建/编辑时默认选中默认 BOM 并支持改选）
const itemBoms = ref<MdmBom[]>([])
const bomOptionsLoading = ref(false)

const form = reactive({
  billDate: todayStr(),
  itemId: '',
  unitId: '',
  bomId: '',
  planQty: '10',
  planStartDate: todayStr(),
  planEndDate: addDaysStr(7),
  targetWhId: '',
  ownerId: '',
  deptId: '',
  priority: 5,
  planTrackNo: '',
  remark: '',
  boms: [] as FormBomLine[],
})

const headerTabs: DocTabItem[] = [{ name: 'extra', label: '备注与来源' }]

const bodyTabs = computed<DocTabItem[]>(() => {
  if (drawerMode.value === 'create' || !currentOrder.value) return []
  const tabs: DocTabItem[] = []
  if (canViewInvCost.value) tabs.push({ name: 'variance', label: '成本对比' })
  tabs.push({ name: 'changes', label: '变更记录', badge: orderChanges.value.length || undefined })
  return tabs
})

const execStatusMeta = computed(() => {
  if (!currentOrder.value) return { label: '', tagType: 'info' as any }
  return {
    label: `生产：${mfgStatusLabel(currentOrder.value.mfgStatus)}`,
    tagType: mfgStatusTag(currentOrder.value.mfgStatus),
  }
})

const changeStatusMeta = computed(() => {
  if (!orderChanges.value.length) return { label: '', tagType: 'warning' as any }
  const pending = orderChanges.value.find((c) => c.docStatus === 'draft' || c.docStatus === 'pending')
  const approvedCount = orderChanges.value.filter((c) => c.docStatus === 'approved').length
  if (pending) return { label: pending.docStatus === 'pending' ? '变更审批中' : '有草稿变更', tagType: 'warning' as any }
  if (approvedCount > 0) return { label: `已变更 ${approvedCount} 次`, tagType: 'warning' as any }
  return { label: '', tagType: 'warning' as any }
})

const drawerBoms = computed<any[]>(() =>
  drawerMode.value === 'view' ? currentOrder.value?.boms || [] : form.boms,
)

const currentStockMeta = computed(() => stockStatusMetaOf(orderStockSummary(currentOrder.value)))

const totalBarItems = computed<DocTotalItem[]>(() => {
  const arr: DocTotalItem[] = []
  if (drawerMode.value === 'view' && currentOrder.value) {
    arr.push({ label: '用料行数', value: currentOrder.value.boms?.length || 0 })
    const sm = orderStockSummary(currentOrder.value)
    if (sm.total > 0) {
      arr.push({ label: '库存状态', value: `${currentStockMeta.value.label}（${currentStockMeta.value.detail}）` })
    }
    if (canViewInvCost.value) {
      arr.push({ label: '预计总成本', value: `¥${fmtMoney(currentOrder.value.estTotalCost)}`, highlight: true })
    }
    return arr
  }
  arr.push({ label: '用料行数', value: form.boms.length })
  const totalNeed = form.boms.reduce((sum, l) => sum + Number(l.requiredQty || 0), 0)
  arr.push({ label: '需求总量', value: fmtQty(totalNeed) })
  return arr
})

// ==================== 状态动作可用性 ====================

function canSubmitDoc(row?: MfgOrderView | null) {
  return !!row && (row.docStatus === 'draft' || row.docStatus === 'rejected')
}
function canEditDoc(row?: MfgOrderView | null) {
  return canSubmitDoc(row)
}
function canUnauditOrder(row?: MfgOrderView | null) {
  return (
    !!row &&
    row.docStatus === 'approved' &&
    !row.closed &&
    (row.mfgStatus === 'planned' || row.mfgStatus === 'released')
  )
}
function canReleaseOrder(row?: MfgOrderView | null) {
  return !!row && row.docStatus === 'approved' && !row.closed && row.mfgStatus === 'planned'
}
function canPushPick(row?: MfgOrderView | null) {
  return (
    !!row &&
    row.docStatus === 'approved' &&
    !row.closed &&
    row.mfgStatus !== 'planned' &&
    row.mfgStatus !== 'finished' &&
    row.mfgStatus !== 'closed' &&
    Number(row.remainPickQty || 0) > 0
  )
}
function canContinueOrder(row?: MfgOrderView | null) {
  return !!row && row.docStatus === 'approved' && !row.closed && row.mfgStatus !== 'finished' && row.mfgStatus !== 'closed'
}
function canOpenShortage(row?: MfgOrderView | null) {
  return (
    !!row &&
    row.docStatus === 'approved' &&
    !row.closed &&
    (row.mfgStatus === 'released' || row.mfgStatus === 'started') &&
    hasStockShortage(row)
  )
}
function canReReserve(row?: MfgOrderView | null) {
  return !!row && !row.closed && row.mfgStatus === 'released' && hasStockShortage(row)
}
function canSubstitute(row?: MfgOrderView | null) {
  return canReReserve(row)
}
function canCloseOrder(row?: MfgOrderView | null) {
  return !!row && row.docStatus === 'approved' && !row.closed
}

// ==================== 打开 / 保存 ====================

function emptyBomLine(): FormBomLine {
  return {
    childItemId: '',
    unitId: '',
    requiredQty: '1',
    issueWhId: form.targetWhId || '',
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
    itemId: '',
    unitId: '',
    bomId: '',
    planQty: '10',
    planStartDate: todayStr(),
    planEndDate: addDaysStr(7),
    targetWhId: pickDefaultWarehouse(warehouses.value)?.id || '',
    ownerId: authStore.user?.id || '',
    deptId: '',
    priority: 5,
    planTrackNo: '',
    remark: '',
    boms: [],
  })
  itemBoms.value = []
  drawerVisible.value = true
}

async function onOrderItemChange() {
  const info = itemMap.value.get(form.itemId)
  form.unitId = info?.baseUnitId || ''
  form.bomId = ''
  if (!form.targetWhId && info?.defaultWhId) form.targetWhId = info.defaultWhId
  form.boms = []
  itemBoms.value = []
  if (!form.itemId) return
  // 加载该产成品的 BOM 列表并默认选中默认 BOM（已审核优先）
  bomOptionsLoading.value = true
  try {
    const list = await listBomsByParent(form.itemId)
    itemBoms.value = list
    const preferred =
      list.find((b) => b.isDefault && b.docStatus === 'approved') ||
      list.find((b) => b.isDefault) ||
      list.find((b) => b.docStatus === 'approved') ||
      list[0]
    // 仅在手工录入用料行为空时按默认 BOM 预选；已有手工行时保持 bomId 为空表示手工用料
    if (preferred && form.boms.length === 0) form.bomId = preferred.id
  } catch {
    itemBoms.value = []
  } finally {
    bomOptionsLoading.value = false
  }
}

function onBomChange(bomId: string) {
  form.bomId = bomId || ''
  // 改选 BOM 后清空手工用料行，保存时由后端按所选 BOM 重新展开
  form.boms = []
  const bom = itemBoms.value.find((b) => b.id === bomId)
  if (bom && form.planQty && Number(form.planQty) > 0) {
    ElMessage.info(`已选择 BOM ${bom.version}，保存时按该版本展开用料`)
  }
}

function addBomLine() {
  form.boms.push(emptyBomLine())
}

function removeBomLine(index: number) {
  form.boms.splice(index, 1)
}

function onBomItemChange(line: FormBomLine) {
  const info = itemMap.value.get(line.childItemId)
  if (info) {
    line.unitId = info.baseUnitId || ''
    if (!line.requiredQty || Number(line.requiredQty) <= 0) line.requiredQty = '1'
  }
}

async function openDetail(row: MfgOrderView | { id: string }, mode: 'edit' | 'view') {
  drawerMode.value = mode
  editingId.value = row.id
  drawerVisible.value = true
  drawerLoading.value = true
  try {
    const [detail, chgRes] = await Promise.all([
      getMfgOrder(row.id),
      listMfgOrderChanges({ orderId: row.id, page: 1, pageSize: 50 }).catch(() => ({
        list: [] as MfgOrderChange[],
        total: 0,
        page: 1,
        pageSize: 50,
      })),
    ])
    currentOrder.value = detail
    orderChanges.value = (chgRes.list || []).filter((c) => c.orderId === detail.id)
    // 加载该产成品的 BOM 列表，便于编辑时改选版本
    try {
      itemBoms.value = await listBomsByParent(detail.itemId)
    } catch {
      itemBoms.value = []
    }
    Object.assign(form, {
      billDate: detail.billDate ? fmtDate(detail.billDate) : todayStr(),
      itemId: detail.itemId,
      unitId: detail.unitId || '',
      bomId: detail.bomId || '',
      planQty: String(detail.planQty ?? '1'),
      planStartDate: detail.planStartDate ? fmtDate(detail.planStartDate) : '',
      planEndDate: detail.planEndDate ? fmtDate(detail.planEndDate) : '',
      targetWhId: detail.targetWhId || '',
      ownerId: detail.ownerId || '',
      deptId: detail.deptId || '',
      priority: detail.priority || 5,
      planTrackNo: detail.planTrackNo || '',
      remark: detail.remark || '',
      boms: (detail.boms || []).map((b) => ({
        id: b.id,
        lineNo: b.lineNo,
        bomItemId: b.bomItemId || null,
        childItemId: b.childItemId,
        unitId: b.unitId || '',
        requiredQty: String(b.requiredQty ?? '0'),
        qtyPer: String(b.qtyPer ?? '0'),
        scrapRate: String(b.scrapRate ?? '0'),
        issueWhId: b.issueWhId || '',
        remark: b.remark || '',
        itemCode: b.itemCode,
        itemName: b.itemName,
        spec: b.spec,
        unitName: b.unitName,
        supplyType: b.supplyType,
        issuedQty: b.issuedQty,
        returnedQty: b.returnedQty,
        reservedQty: b.reservedQty,
        shortageQty: b.shortageQty,
        availableQty: b.availableQty,
        onHandQty: b.onHandQty,
        inTransitQty: b.inTransitQty,
        pendingQty: b.pendingQty,
        relatedDocs: b.relatedDocs,
        issueWhName: b.issueWhName,
        isSubstituted: b.isSubstituted,
      })),
    })
  } finally {
    drawerLoading.value = false
  }
}

async function reloadIfOpen(id: string) {
  if (drawerVisible.value && currentOrder.value?.id === id) {
    await openDetail(currentOrder.value, 'view')
  }
}

async function handleSave() {
  if (!form.itemId) {
    ElMessage.warning('请选择产成品')
    return
  }
  if (!(Number(form.planQty) > 0)) {
    ElMessage.warning('计划产量必须大于 0')
    return
  }
  for (let i = 0; i < form.boms.length; i++) {
    const l = form.boms[i]
    if (!l.childItemId) {
      ElMessage.warning(`第 ${i + 1} 行请选择子件物料`)
      return
    }
    if (!(Number(l.requiredQty) > 0)) {
      ElMessage.warning(`第 ${i + 1} 行需求量必须大于 0`)
      return
    }
  }
  saving.value = true
  try {
    const payload = {
      billDate: form.billDate ? `${form.billDate}T00:00:00Z` : undefined,
      itemId: form.itemId,
      unitId: form.unitId || undefined,
      bomId: form.bomId || undefined,
      planQty: form.planQty,
      planStartDate: form.planStartDate ? `${form.planStartDate}T00:00:00Z` : null,
      planEndDate: form.planEndDate ? `${form.planEndDate}T00:00:00Z` : null,
      targetWhId: form.targetWhId || null,
      ownerId: form.ownerId || null,
      deptId: form.deptId || null,
      priority: form.priority || 5,
      planTrackNo: form.planTrackNo.trim(),
      remark: form.remark.trim(),
      boms: form.boms.map((l) => ({
        bomItemId: l.bomItemId || undefined,
        childItemId: l.childItemId,
        unitId: l.unitId || itemInfoOf(l.childItemId)?.baseUnitId || undefined,
        requiredQty: l.requiredQty,
        qtyPer: l.qtyPer || undefined,
        scrapRate: l.scrapRate || '0',
        issueWhId: l.issueWhId || null,
        remark: l.remark || '',
      })),
    }
    if (drawerMode.value === 'create') {
      await createMfgOrder(payload)
      ElMessage.success('生产订单草稿已创建')
    } else {
      await updateMfgOrder(editingId.value, payload)
      ElMessage.success('生产订单已更新')
    }
    drawerVisible.value = false
    await refresh()
  } finally {
    saving.value = false
  }
}

// ==================== 列表 / 抽屉动作 ====================

async function handleSubmit(row: MfgOrderView | MfgOrderDetailResp) {
  await ElMessageBox.confirm(
    `确认提交生产订单「${row.billNo}」审批？提交后将按审批流规则流转给对应审批人。`,
    '提交审批',
  )
  try {
    const res = await submitMfgOrder(row.id)
    ElMessage.success(res.docStatus === 'pending' ? '已提交审批，等待审批人处理' : '无审批流，已直接审核通过')
  } finally {
    await refresh()
    await reloadIfOpen(row.id)
  }
}

async function handleAudit(row: MfgOrderView | MfgOrderDetailResp) {
  await ElMessageBox.confirm(`确认直接审核生产订单「${row.billNo}」？`, '审核确认')
  try {
    await auditMfgOrder(row.id)
    ElMessage.success('审核完成')
  } finally {
    await refresh()
    await reloadIfOpen(row.id)
  }
}

async function handleUnaudit(row: MfgOrderView | MfgOrderDetailResp) {
  await ElMessageBox.confirm(
    `确认反审核生产订单「${row.billNo}」？反审核后将释放库存预扣并回到草稿，可修改或删除。`,
    '反审核确认',
    { type: 'warning' },
  )
  await unauditMfgOrder(row.id)
  ElMessage.success('已反审核并回到草稿，可修改或删除')
  await refresh()
  await reloadIfOpen(row.id)
}

async function handleRelease(row: MfgOrderView | MfgOrderDetailResp) {
  try {
    const res = await releaseMfgOrder(row.id)
    const shortageCount = res?.shortages?.length || 0
    ElMessage.success(shortageCount > 0 ? `下达完成，缺料 ${shortageCount} 项，可在详情中补料` : '下达预扣完成')
  } finally {
    await refresh()
    await reloadIfOpen(row.id)
  }
}

async function handleReReserve(row: MfgOrderView | MfgOrderDetailResp) {
  await reReserveMfgOrder(row.id)
  ElMessage.success('缺料再预扣完成')
  await refresh()
  await reloadIfOpen(row.id)
}

async function handlePushPick(row: MfgOrderView | MfgOrderDetailResp) {
  const res = await pushPickFromOrder(row.id)
  ElMessage.success(`已下推生产领料单 ${res.billNo}（草稿），请在「生产领料」中核对过账`)
  await refresh()
  await reloadIfOpen(row.id)
}

async function handleClose(row: MfgOrderView | MfgOrderDetailResp) {
  const { value } = await ElMessageBox.prompt('请输入结案原因（选填）', `结案生产订单 ${row.billNo}`, {
    inputPlaceholder: '例如：工单完工结案核算',
    type: 'warning',
  })
  await closeMfgOrder(row.id, { reason: value || '' })
  ElMessage.success('已结案并生成工单成本差异记录')
  await refresh()
  await reloadIfOpen(row.id)
}

async function handleDelete(row: MfgOrderView | MfgOrderDetailResp) {
  await ElMessageBox.confirm(`确认删除生产订单草稿「${row.billNo}」？`, '删除确认', { type: 'warning' })
  await deleteMfgOrder(row.id)
  ElMessage.success('已删除')
  if (drawerVisible.value && currentOrder.value?.id === row.id) drawerVisible.value = false
  await refresh()
}

function goOrderChange(id: string) {
  drawerVisible.value = false
  router.push({ path: '/mfg/order-change', query: { orderId: id } })
}

const traceVisible = ref(false)
const traceBillId = ref('')
function openTrace(row: { id: string }) {
  traceBillId.value = row.id
  traceVisible.value = true
}

// ==================== 列表行操作排版 ====================

type RowActionKey =
  | 'edit'
  | 'submit'
  | 'audit'
  | 'release'
  | 'pushPick'
  | 'unaudit'
  | 'change'
  | 'shortage'
  | 'rereserve'
  | 'substitute'
  | 'close'
  | 'trace'
  | 'delete'

interface RowActionItem {
  key: RowActionKey
  label: string
  type?: 'primary' | 'success' | 'warning' | 'danger' | 'info'
  danger?: boolean
  divided?: boolean
}

function getRowActionLayout(row: MfgOrderView): {
  primary: RowActionItem | null
  inlineExtra: RowActionItem | null
  more: RowActionItem[]
} {
  const candidates: RowActionItem[] = []
  if (canEditDoc(row) && hasPerm('mfg:order:edit')) {
    candidates.push({ key: 'edit', label: '编辑', type: 'primary' })
  }
  if (canSubmitDoc(row) && hasPerm('mfg:order:submit')) {
    candidates.push({ key: 'submit', label: '提交审批', type: 'primary' })
  }
  if (canSubmitDoc(row) && hasPerm('mfg:order:audit')) {
    candidates.push({ key: 'audit', label: '直审', type: 'success' })
  }
  if (canReleaseOrder(row) && hasPerm('mfg:order:release')) {
    candidates.push({ key: 'release', label: '下达预扣', type: 'warning' })
  }
  if (canPushPick(row) && hasPerm('mfg:pick:add')) {
    candidates.push({ key: 'pushPick', label: '下推领料', type: 'primary' })
  }
  if (canUnauditOrder(row) && hasPerm('mfg:order:unaudit')) {
    candidates.push({ key: 'unaudit', label: '反审核', type: 'warning' })
  }
  if (canContinueOrder(row)) {
    candidates.push({ key: 'change', label: '发起变更' })
  }
  if (canOpenShortage(row)) {
    candidates.push({ key: 'shortage', label: '补料' })
  }
  if (canReReserve(row)) {
    candidates.push({ key: 'rereserve', label: '再预扣' })
  }
  if (canSubstitute(row)) {
    candidates.push({ key: 'substitute', label: '替代料' })
  }
  if (canCloseOrder(row)) {
    candidates.push({ key: 'close', label: '结案' })
  }
  candidates.push({ key: 'trace', label: '追溯' })
  if (canSubmitDoc(row) && hasPerm('mfg:order:remove')) {
    candidates.push({ key: 'delete', label: '删除', type: 'danger', danger: true, divided: true })
  }

  const primaryOrder: RowActionKey[] = ['edit', 'submit', 'release', 'pushPick']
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

function rowActionsOf(row: MfgOrderView) {
  return rowActionMap.value.get(row.id) ?? getRowActionLayout(row)
}

const actionColWidth = useRowActionColWidth(rows, rowActionsOf)

function triggerRowAction(row: MfgOrderView, key: RowActionKey) {
  switch (key) {
    case 'edit':
      void openDetail(row, 'edit')
      break
    case 'submit':
      void handleSubmit(row)
      break
    case 'audit':
      void handleAudit(row)
      break
    case 'release':
      void handleRelease(row)
      break
    case 'pushPick':
      void handlePushPick(row)
      break
    case 'unaudit':
      void handleUnaudit(row)
      break
    case 'change':
      goOrderChange(row.id)
      break
    case 'shortage':
      void openShortage(row.id)
      break
    case 'rereserve':
      void handleReReserve(row)
      break
    case 'substitute':
      void openSubstitutes(row.id)
      break
    case 'close':
      void handleClose(row)
      break
    case 'trace':
      openTrace(row)
      break
    case 'delete':
      void handleDelete(row)
      break
  }
}

// ==================== 缺料补料处理 ====================

const shortageVisible = ref(false)
const shortageDetail = ref<MfgOrderDetailResp | null>(null)
const shortageTableRef = ref<any>()
const selectedPurchaseBoms = ref<MfgOrderBomView[]>([])
const mergingPr = ref(false)
const pendingBomId = ref('')

const shortageLines = computed(() =>
  (shortageDetail.value?.boms || []).filter((b) => Number(b.shortageQty) > 0),
)
const shortageActionable = computed(() => {
  const d = shortageDetail.value
  return !!d && !d.closed && (d.mfgStatus === 'released' || d.mfgStatus === 'started')
})
const pendingOf = (row: MfgOrderBomView) => Number(row.pendingQty || 0)
const canLinePurchase = (row: MfgOrderBomView) =>
  shortageActionable.value && row.supplyType !== 'make' && pendingOf(row) > 0
const canLineMake = (row: MfgOrderBomView) =>
  shortageActionable.value && row.supplyType === 'make' && pendingOf(row) > 0

const selectedPurchaseShortage = computed(() =>
  selectedPurchaseBoms.value.reduce((sum, row) => sum + Number(row.pendingQty || 0), 0).toFixed(2),
)

function onShortageSelect(rows: MfgOrderBomView[]) {
  selectedPurchaseBoms.value = rows.filter(canLinePurchase)
}

function selectAllPurchasable() {
  shortageLines.value.filter(canLinePurchase).forEach((row) => shortageTableRef.value?.toggleRowSelection(row, true))
}

async function openShortage(id: string) {
  selectedPurchaseBoms.value = []
  shortageDetail.value = await getMfgOrder(id)
  shortageVisible.value = true
}

async function reloadShortage() {
  const id = shortageDetail.value?.id
  if (!id) return
  shortageDetail.value = await getMfgOrder(id)
  await refresh()
  await reloadIfOpen(id)
}

async function handleMergePurchase() {
  if (!shortageDetail.value || !selectedPurchaseBoms.value.length) {
    return ElMessage.warning('请勾选需要采购补料的用料行')
  }
  mergingPr.value = true
  try {
    const res = await triggerShortagePr(
      shortageDetail.value.id,
      selectedPurchaseBoms.value.map((row) => row.id),
    )
    ElMessage.success(
      res.generatedPrNo
        ? `已合并生成采购申请 ${res.generatedPrNo}（${res.shortageCount || selectedPurchaseBoms.value.length} 行）`
        : res.message || '当前无新增缺口，已发送缺料提醒',
    )
    await reloadShortage()
  } finally {
    mergingPr.value = false
  }
}

async function handleLinePurchase(row: MfgOrderBomView) {
  if (!shortageDetail.value) return
  pendingBomId.value = row.id
  try {
    const res = await triggerShortagePr(shortageDetail.value.id, [row.id])
    ElMessage.success(res.generatedPrNo ? `已生成采购申请 ${res.generatedPrNo}` : '当前无新增缺口，已发送缺料提醒')
    await reloadShortage()
  } finally {
    pendingBomId.value = ''
  }
}

async function handleLineMake(row: MfgOrderBomView) {
  if (!shortageDetail.value) return
  pendingBomId.value = row.id
  try {
    const res = await createSubOrderFromShortage(shortageDetail.value.id, row.id)
    ElMessage.success(`已生成下级生产订单 ${res.billNo}`)
    await reloadShortage()
  } finally {
    pendingBomId.value = ''
  }
}

function jumpRelatedDoc(doc: { docType: string; billNo: string }) {
  drawerVisible.value = false
  shortageVisible.value = false
  const path = doc.docType === 'mfg_order' ? { path: '/mfg/order', query: { billNo: doc.billNo } } : { path: '/pur/requisition', query: { billNo: doc.billNo } }
  router.push(path)
}

// ==================== 替代料 ====================

const subVisible = ref(false)
const subOrderId = ref('')
const substitutes = ref<SubstituteCandidate[]>([])

async function openSubstitutes(id: string) {
  subOrderId.value = id
  substitutes.value = (await listMfgSubstitutes(id)) || []
  if (!substitutes.value.length) {
    ElMessage.info('当前缺料行暂未配置可用替代料')
    return
  }
  subVisible.value = true
}

async function handleApplySub(row: SubstituteCandidate) {
  await applyMfgSubstitute(subOrderId.value, { orderBomId: row.orderBomId, subItemId: row.subItemId })
  ElMessage.success(`已替换为替代料 ${row.subItemCode} 并重新预扣`)
  subVisible.value = false
  await refresh()
  await reloadIfOpen(subOrderId.value)
}

// ==================== 导入导出 ====================

const importVisible = ref(false)
async function handleExport() {
  await exportProvider('mfg.order', { docStatus: query.docStatus || '' })
  ElMessage.success('导出任务已完成')
}

// ==================== 列表列显隐配置 ====================

const listColumnDefs: ColumnDef[] = [
  { key: 'billNo', label: '生产单号', locked: true },
  { key: 'billDate', label: '订单日期' },
  { key: 'item', label: '产成品' },
  { key: 'bomVersion', label: 'BOM版本' },
  { key: 'qty', label: '计划 / 完工' },
  { key: 'stockStatus', label: '库存状态' },
  { key: 'docStatus', label: '审批状态' },
  { key: 'mfgStatus', label: '生产状态' },
]

const {
  visibleKeys: listVisibleKeys,
  isVisible: isListColVisible,
  resetColumns: resetListColumns,
} = useColumnConfig('mfg.order.list', listColumnDefs)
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
        <el-form-item label="生产单号">
          <el-input v-model="query.billNo" placeholder="MO..." clearable style="width: 170px" @keyup.enter="search" />
        </el-form-item>
        <el-form-item label="产成品">
          <el-select v-model="query.itemId" placeholder="全部产成品" clearable filterable style="width: 180px">
            <el-option v-for="it in items" :key="it.id" :label="`${it.itemCode} ${it.itemName}`" :value="it.id" />
          </el-select>
        </el-form-item>
        <el-form-item label="跟踪号">
          <el-input v-model="query.planTrackNo" placeholder="MTO 跟踪号" clearable style="width: 140px" @keyup.enter="search" />
        </el-form-item>
        <el-form-item label="审批状态">
          <el-select v-model="query.docStatus" placeholder="全部" clearable style="width: 120px">
            <el-option v-for="o in DOC_STATUS_OPTIONS" :key="o.value" :label="o.label" :value="o.value" />
          </el-select>
        </el-form-item>
        <el-form-item label="生产状态">
          <el-select v-model="query.mfgStatus" placeholder="全部" clearable style="width: 120px">
            <el-option v-for="o in MFG_STATUS_OPTIONS" :key="o.value" :label="o.label" :value="o.value" />
          </el-select>
        </el-form-item>
        <el-form-item>
          <el-button type="primary" :icon="Search" @click="search">查询</el-button>
          <el-button :icon="Refresh" @click="reset">重置</el-button>
        </el-form-item>
      </el-form>
    </template>

    <template #toolbar>
      <el-button v-perm="'mfg:order:add'" type="primary" :icon="Plus" @click="openCreate">新建生产订单</el-button>
      <el-button v-perm="'mfg:order:import'" :icon="Upload" @click="importVisible = true">导入</el-button>
      <el-button v-perm="'mfg:order:export'" :icon="Download" @click="handleExport">导出</el-button>
    </template>

    <el-table v-loading="loading" :data="rows" height="100%" border stripe>
      <el-table-column v-if="isListColVisible('billNo')" prop="billNo" label="生产单号" width="165" fixed="left" show-overflow-tooltip>
        <template #default="{ row }">
          <el-link type="primary" @click="openDetail(row, 'view')">{{ row.billNo }}</el-link>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('billDate')" label="订单日期" width="110">
        <template #default="{ row }">{{ fmtDate(row.billDate) }}</template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('item')" label="产成品" min-width="200" show-overflow-tooltip>
        <template #default="{ row }">
          <div>{{ row.itemCode }} {{ row.itemName }}</div>
          <div v-if="row.spec" class="text-xs text-gray-400">{{ row.spec }}</div>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('bomVersion')" prop="bomVersion" label="BOM版本" width="90" align="center" />
      <el-table-column v-if="isListColVisible('qty')" label="计划 / 完工" width="130" align="right">
        <template #default="{ row }">
          <span class="tabular-nums font-medium">{{ fmtQty(row.planQty) }}</span>
          <span class="mx-1 text-gray-400">/</span>
          <span class="tabular-nums text-emerald-700">{{ fmtQty(row.completedQty) }}</span>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('stockStatus')" label="库存状态" min-width="165" align="center">
        <template #default="{ row }">
          <template v-if="orderStockSummary(row).total > 0">
            <el-tag :type="stockStatusMetaOf(orderStockSummary(row)).tag" size="small">
              {{ stockStatusMetaOf(orderStockSummary(row)).label }}
            </el-tag>
            <div class="mt-0.5 text-[11px] leading-none text-gray-400">
              {{ stockStatusMetaOf(orderStockSummary(row)).detail }}
            </div>
          </template>
          <span v-else class="text-gray-400">—</span>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('docStatus')" label="审批状态" width="95" align="center">
        <template #default="{ row }">
          <el-tag :type="docStatusMetaOf(row.docStatus).type" size="small">
            {{ docStatusMetaOf(row.docStatus).label }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column v-if="isListColVisible('mfgStatus')" label="生产状态" width="95" align="center">
        <template #default="{ row }">
          <el-tag :type="mfgStatusTag(row.mfgStatus)" size="small">{{ mfgStatusLabel(row.mfgStatus) }}</el-tag>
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
              @command="(cmd: RowActionKey) => triggerRowAction(row, cmd)"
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

    <!-- 6 段式标准 ERP 单据抽屉 -->
    <DocFormDrawer
      v-model="drawerVisible"
      title="生产订单"
      :mode="drawerMode"
      :loading="drawerLoading"
      bill-type="mfg_order"
      :bill-id="currentOrder?.id || ''"
      :bill-no="currentOrder?.billNo || ''"
      :doc-status="currentOrder?.docStatus || ''"
      :exec-label="execStatusMeta.label"
      :exec-tag-type="execStatusMeta.tagType"
      :change-label="changeStatusMeta.label"
      :change-tag-type="changeStatusMeta.tagType"
      :closed="Boolean(currentOrder?.closed)"
      :header-tabs="headerTabs"
      :header-tabs-default-open="true"
      :body-tabs="bodyTabs"
      :totals="totalBarItems"
      :audit-doc="currentOrder"
      size="92%"
    >
      <!-- 段 1：工具栏动作 -->
      <template #toolbar>
        <template v-if="drawerMode !== 'view'">
          <el-button size="small" type="primary" :loading="saving" @click="handleSave">保存</el-button>
          <el-button size="small" @click="drawerVisible = false">取消</el-button>
        </template>
        <template v-else-if="currentOrder">
          <el-button
            v-if="canEditDoc(currentOrder)"
            v-perm="'mfg:order:edit'"
            size="small"
            type="primary"
            plain
            @click="drawerMode = 'edit'"
          >
            编辑
          </el-button>
          <el-button
            v-if="canSubmitDoc(currentOrder)"
            v-perm="'mfg:order:submit'"
            size="small"
            type="primary"
            @click="handleSubmit(currentOrder)"
          >
            提交审批
          </el-button>
          <el-button
            v-if="canSubmitDoc(currentOrder)"
            v-perm="'mfg:order:audit'"
            size="small"
            type="success"
            @click="handleAudit(currentOrder)"
          >
            直审
          </el-button>
          <el-button
            v-if="canReleaseOrder(currentOrder)"
            v-perm="'mfg:order:release'"
            size="small"
            type="warning"
            plain
            @click="handleRelease(currentOrder)"
          >
            下达预扣
          </el-button>
          <el-button
            v-if="canUnauditOrder(currentOrder)"
            v-perm="'mfg:order:unaudit'"
            size="small"
            type="warning"
            plain
            @click="handleUnaudit(currentOrder)"
          >
            反审核
          </el-button>
          <el-button
            v-if="canPushPick(currentOrder)"
            v-perm="'mfg:pick:add'"
            size="small"
            type="primary"
            @click="handlePushPick(currentOrder)"
          >
            下推领料
          </el-button>
          <el-button
            v-if="canContinueOrder(currentOrder)"
            v-perm="'mfg:order_change:add'"
            size="small"
            type="warning"
            plain
            @click="goOrderChange(currentOrder.id)"
          >
            发起变更
          </el-button>
          <el-button
            v-if="canOpenShortage(currentOrder)"
            size="small"
            type="primary"
            plain
            @click="openShortage(currentOrder.id)"
          >
            补料
          </el-button>
          <el-button
            v-if="canReReserve(currentOrder)"
            v-perm="'mfg:order:reserve'"
            size="small"
            type="primary"
            plain
            @click="handleReReserve(currentOrder)"
          >
            再预扣
          </el-button>
          <el-button
            v-if="canSubstitute(currentOrder)"
            v-perm="'mfg:order:substitute'"
            size="small"
            type="warning"
            plain
            @click="openSubstitutes(currentOrder.id)"
          >
            替代料
          </el-button>
          <el-button
            v-if="canCloseOrder(currentOrder)"
            v-perm="'mfg:order:close'"
            size="small"
            type="info"
            plain
            @click="handleClose(currentOrder)"
          >
            结案
          </el-button>
          <el-button size="small" plain @click="openTrace(currentOrder)">追溯</el-button>
          <el-button
            v-if="drawerMode === 'view' && canEditDoc(currentOrder)"
            v-perm="'mfg:order:remove'"
            size="small"
            type="danger"
            plain
            @click="handleDelete(currentOrder)"
          >
            删除
          </el-button>
        </template>
      </template>

      <!-- 段 2：表头核心字段 -->
      <template #header-extra>
        <div v-if="drawerMode === 'view' && currentOrder" class="flex items-center gap-2 text-xs text-gray-500">
          <span>库存状态</span>
          <el-tag :type="currentStockMeta.tag" size="small">{{ currentStockMeta.label }}</el-tag>
          <span>{{ currentStockMeta.detail }}</span>
        </div>
      </template>
      <template #header>
        <el-form :model="form" label-width="86px" size="small" :disabled="drawerMode === 'view'">
          <div class="grid grid-cols-1 gap-x-4 md:grid-cols-4">
            <el-form-item label="产成品" required>
              <el-select
                v-model="form.itemId"
                filterable
                placeholder="选择产成品"
                style="width: 100%"
                @change="onOrderItemChange"
              >
                <el-option v-for="it in items" :key="it.id" :label="`${it.itemCode} ${it.itemName}`" :value="it.id" />
              </el-select>
            </el-form-item>
            <el-form-item label="计划产量" required>
              <el-input v-model="form.planQty" placeholder="计划生产数量" />
            </el-form-item>
            <el-form-item label="BOM 版本">
              <el-select
                v-model="form.bomId"
                filterable
                clearable
                :loading="bomOptionsLoading"
                placeholder="默认 BOM（可改选）"
                style="width: 100%"
                @change="onBomChange"
              >
                <el-option
                  v-for="b in itemBoms"
                  :key="b.id"
                  :label="`${b.version}${b.isDefault ? '（默认）' : ''}${b.docStatus === 'approved' ? '' : '（未审核）'}`"
                  :value="b.id"
                />
              </el-select>
            </el-form-item>
            <el-form-item label="完工入库仓">
              <el-select v-model="form.targetWhId" filterable clearable placeholder="选择仓库" style="width: 100%">
                <el-option v-for="w in warehouses" :key="w.id" :label="w.whName" :value="w.id" />
              </el-select>
            </el-form-item>
            <el-form-item label="计划开工日">
              <el-date-picker v-model="form.planStartDate" type="date" value-format="YYYY-MM-DD" style="width: 100%" />
            </el-form-item>
            <el-form-item label="计划完工日">
              <el-date-picker v-model="form.planEndDate" type="date" value-format="YYYY-MM-DD" style="width: 100%" />
            </el-form-item>
            <el-form-item label="优先级">
              <el-input-number v-model="form.priority" :min="1" :max="9" style="width: 100%" />
            </el-form-item>
            <el-form-item label="跟踪号">
              <el-input v-model="form.planTrackNo" placeholder="MTO 计划跟踪号" />
            </el-form-item>
          </div>
          <div class="mt-0.5 border-t border-dashed border-gray-100 pt-3">
            <div class="mb-2 text-xs font-medium text-gray-500">生产归属与计划信息</div>
            <div class="grid grid-cols-1 gap-x-4 md:grid-cols-4">
              <el-form-item label="归属部门">
                <el-select v-model="form.deptId" filterable clearable placeholder="选择部门" style="width: 100%">
                  <el-option v-for="d in orgDepts" :key="d.id" :label="d.name" :value="d.id" />
                </el-select>
              </el-form-item>
              <el-form-item label="生产负责人">
                <el-select v-model="form.ownerId" filterable clearable placeholder="默认当前用户" style="width: 100%">
                  <el-option
                    v-for="u in orgUsers"
                    :key="u.id"
                    :label="`${u.nickname || u.username}${u.deptName ? '（' + u.deptName + '）' : ''}`"
                    :value="u.id"
                  />
                </el-select>
              </el-form-item>
              <el-form-item label="来源渠道">
                <el-tag size="small">{{ sourceChannelLabel(currentOrder?.sourceChannel || 'manual') }}</el-tag>
              </el-form-item>
              <el-form-item label="单据状态">
                <el-tag :type="docStatusMetaOf(currentOrder?.docStatus || 'draft').type" size="small">
                  {{ docStatusMetaOf(currentOrder?.docStatus || 'draft').label }}
                </el-tag>
              </el-form-item>
            </div>
          </div>
        </el-form>
      </template>

      <!-- 段 3：表头页签 -->
      <template #header-tab-extra>
        <el-form :model="form" label-width="86px" size="small" :disabled="drawerMode === 'view'">
          <div class="grid grid-cols-1 gap-x-4 md:grid-cols-3">
            <el-form-item v-if="currentOrder?.closed" label="结案原因" class="md:col-span-3">
              <span class="text-xs text-gray-600">{{ currentOrder.closeReason || '无' }}</span>
            </el-form-item>
            <el-form-item label="整单备注" class="md:col-span-3">
              <el-input v-model="form.remark" placeholder="备注说明" />
            </el-form-item>
          </div>
        </el-form>
      </template>

      <!-- 段 4：表体明细工具栏 + 列筛选 -->
      <template #detail-toolbar>
        <div class="flex flex-wrap items-center gap-2">
          <el-button v-if="drawerMode !== 'view'" size="small" type="primary" plain @click="addBomLine">
            + 添加用料行
          </el-button>
          <span class="text-xs text-gray-500">
            {{ drawerMode === 'view' ? '缺料 = 剩余需求量 − 可用库存 − 本单已预扣（前台实时计算）' : '未手工添加用料行时，保存将按产成品默认 BOM 自动展开' }}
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

      <!-- 明细表 -->
      <el-table :data="drawerBoms" border stripe size="small">
        <el-table-column type="index" label="#" width="45" align="center" />
        <el-table-column label="子件物料" min-width="210">
          <template #default="{ row }">
            <template v-if="drawerMode === 'view'">
              <div class="flex items-center gap-1">
                <span>{{ row.itemCode }} {{ row.itemName }}</span>
                <el-tag v-if="row.isSubstituted" size="small" type="warning">已替代</el-tag>
              </div>
              <div v-if="row.spec" class="text-xs text-gray-400">{{ row.spec }}</div>
            </template>
            <el-select
              v-else
              v-model="row.childItemId"
              filterable
              placeholder="选择子件物料"
              size="small"
              style="width: 100%"
              @change="onBomItemChange(row)"
            >
              <el-option v-for="it in items" :key="it.id" :label="`${it.itemCode} ${it.itemName}`" :value="it.id" />
            </el-select>
          </template>
        </el-table-column>
        <el-table-column v-if="isColVisible('supplyType')" label="补货方式" width="86" align="center">
          <template #default="{ row }">
            <el-tag
              size="small"
              :type="supplyTypeTag(row.supplyType || itemInfoOf(row.childItemId)?.supplyType)"
            >
              {{ supplyTypeLabel(row.supplyType || itemInfoOf(row.childItemId)?.supplyType) }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column label="需求量" width="125" align="right">
          <template #default="{ row }">
            <el-input v-if="drawerMode !== 'view'" v-model="row.requiredQty" size="small" />
            <span v-else class="tabular-nums font-medium">{{ fmtQty(row.requiredQty) }}</span>
          </template>
        </el-table-column>
        <el-table-column
          v-if="drawerMode === 'view' && isColVisible('stock')"
          label="可用库存"
          width="125"
          align="right"
        >
          <template #default="{ row }">
            <el-tooltip
              placement="top"
              :content="`现存 ${fmtQty(row.onHandQty)} / 可用 ${fmtQty(row.availableQty)} / 在途 ${fmtQty(row.inTransitQty)} / 本单已预扣 ${fmtQty(row.reservedQty)}`"
            >
              <div class="text-right">
                <span
                  class="tabular-nums font-medium"
                  :class="Number(row.availableQty || 0) > 0 ? 'text-emerald-700' : 'text-red-600'"
                >
                  {{ fmtQty(row.availableQty) }}
                </span>
                <div v-if="Number(row.reservedQty || 0) > 0" class="text-[11px] leading-none text-gray-400">
                  本单已预扣 {{ fmtQty(row.reservedQty) }}
                </div>
                <div v-else class="text-[11px] leading-none text-gray-400">
                  现存 {{ fmtQty(row.onHandQty) }}
                  <span v-if="Number(row.inTransitQty || 0) > 0"> · 在途 {{ fmtQty(row.inTransitQty) }}</span>
                </div>
              </div>
            </el-tooltip>
          </template>
        </el-table-column>
        <el-table-column
          v-if="drawerMode === 'view' && isColVisible('shortage')"
          label="缺料"
          width="105"
          align="center"
        >
          <template #default="{ row }">
            <el-tooltip content="缺料 = 剩余需求量 − 可用库存 − 本单已预扣（前台实时计算）" placement="top">
              <el-tag v-if="calcShortageQty(row) > 0" type="danger" size="small" effect="plain">
                缺 {{ fmtQty(calcShortageQty(row)) }}
              </el-tag>
              <el-tag v-else type="success" size="small" effect="plain">充足</el-tag>
            </el-tooltip>
          </template>
        </el-table-column>
        <el-table-column
          v-if="drawerMode !== 'view' || isColVisible('warehouse')"
          label="发料仓"
          width="145"
        >
          <template #default="{ row }">
            <el-select
              v-if="drawerMode !== 'view'"
              v-model="row.issueWhId"
              filterable
              clearable
              placeholder="默认 MRP 仓"
              size="small"
              style="width: 100%"
            >
              <el-option v-for="w in warehouses" :key="w.id" :label="w.whName" :value="w.id" />
            </el-select>
            <span v-else class="text-xs">{{ row.issueWhName || warehouseNameOf(row.issueWhId) || '-' }}</span>
          </template>
        </el-table-column>
        <el-table-column
          v-if="drawerMode === 'view' && isColVisible('issuedQty')"
          label="已领料"
          width="100"
          align="right"
        >
          <template #default="{ row }">
            <span class="tabular-nums">{{ fmtQty(row.issuedQty) }}</span>
            <span v-if="Number(row.returnedQty || 0) > 0" class="ml-1 text-xs text-gray-400">
              退 {{ fmtQty(row.returnedQty) }}
            </span>
          </template>
        </el-table-column>
        <el-table-column
          v-if="drawerMode === 'view' && isColVisible('reservedQty')"
          label="已预扣"
          width="95"
          align="right"
        >
          <template #default="{ row }">
            <span class="tabular-nums text-blue-700">{{ fmtQty(row.reservedQty) }}</span>
          </template>
        </el-table-column>
        <el-table-column
          v-if="drawerMode === 'view' && isColVisible('relatedDocs')"
          label="补料安排"
          min-width="200"
        >
          <template #default="{ row }">
            <template v-if="row.relatedDocs && row.relatedDocs.length">
              <el-tag
                v-for="doc in row.relatedDocs"
                :key="doc.docType + doc.docId"
                size="small"
                class="mr-1 cursor-pointer"
                :type="doc.active ? docTagType(doc) : 'info'"
                @click="jumpRelatedDoc(doc)"
              >
                {{ docTypeLabel(doc.docType) }} {{ doc.billNo }}
                <span v-if="!doc.active">（{{ docStatusLabel(doc.docStatus) }}）</span>
              </el-tag>
            </template>
            <span v-else class="text-xs text-gray-400">未发起补料</span>
            <div v-if="Number(row.pendingQty || 0) > 0" class="text-[11px] text-amber-600">
              待安排 {{ fmtQty(row.pendingQty) }}
            </div>
          </template>
        </el-table-column>
        <el-table-column
          v-if="drawerMode !== 'view' || isColVisible('remark')"
          label="行备注"
          min-width="130"
        >
          <template #default="{ row }">
            <el-input v-if="drawerMode !== 'view'" v-model="row.remark" size="small" placeholder="备注" />
            <span v-else>{{ row.remark || '-' }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="drawerMode !== 'view'" label="" width="55" align="center" fixed="right">
          <template #default="{ $index }">
            <el-button link type="danger" size="small" @click="removeBomLine($index)">删</el-button>
          </template>
        </el-table-column>
      </el-table>

      <!-- 成本对比页签 -->
      <template #body-tab-variance>
        <div v-if="currentOrder" class="grid grid-cols-2 gap-4 rounded-lg border border-gray-100 bg-gray-50 p-4 text-sm md:grid-cols-4">
          <div>
            <div class="text-xs text-gray-500">预估材料成本</div>
            <div class="mt-1 text-base font-semibold tabular-nums">¥{{ fmtMoney(currentOrder.estMaterialCost) }}</div>
          </div>
          <div>
            <div class="text-xs text-gray-500">预估人工 / 制造费用</div>
            <div class="mt-1 text-base font-semibold tabular-nums text-blue-700">
              ¥{{ fmtMoney(currentOrder.estLaborCost) }} / ¥{{ fmtMoney(currentOrder.estOverheadCost) }}
            </div>
          </div>
          <div>
            <div class="text-xs text-gray-500">预估总成本 / 单位成本</div>
            <div class="mt-1 text-base font-bold tabular-nums text-blue-700">
              ¥{{ fmtMoney(currentOrder.estTotalCost) }} / ¥{{ fmtMoney(currentOrder.estUnitCost) }}
            </div>
          </div>
          <div>
            <div class="text-xs text-gray-500">实际已归集总成本</div>
            <div class="mt-1 text-base font-semibold tabular-nums text-amber-700">
              ¥{{ fmtMoney(currentOrder.actualTotalCost) }}
            </div>
            <div class="text-xs text-gray-400">
              材料 ¥{{ fmtMoney(currentOrder.actualMaterialCost) }} · 人工 ¥{{ fmtMoney(currentOrder.actualLaborCost) }} · 制费 ¥{{ fmtMoney(currentOrder.actualOverheadCost) }}
            </div>
            <div class="text-xs text-gray-400">实际入库成本 ¥{{ fmtMoney(currentOrder.actualReceiptCost) }}</div>
          </div>
        </div>
      </template>

      <!-- 变更记录页签 -->
      <template #body-tab-changes>
        <div class="mb-2 flex items-center justify-between">
          <span class="text-xs text-gray-500">共关联 {{ orderChanges.length }} 张生产订单变更单</span>
          <el-button
            v-if="canContinueOrder(currentOrder)"
            v-perm="'mfg:order_change:add'"
            size="small"
            type="warning"
            plain
            @click="currentOrder && goOrderChange(currentOrder.id)"
          >
            + 发起新变更
          </el-button>
        </div>
        <el-empty v-if="!orderChanges.length" description="本订单暂无变更记录" :image-size="60" />
        <el-table v-else :data="orderChanges" border size="small">
          <el-table-column label="次序" width="75" align="center">
            <template #default="{ row }">第 {{ row.changeSeq }} 次</template>
          </el-table-column>
          <el-table-column prop="billNo" label="变更单号" width="165" />
          <el-table-column label="变更日期" width="105">
            <template #default="{ row }">{{ fmtDate(row.billDate) }}</template>
          </el-table-column>
          <el-table-column label="计划产量变化" width="145" align="right">
            <template #default="{ row }">{{ fmtQty(row.oldPlanQty) }} → {{ fmtQty(row.newPlanQty) }}</template>
          </el-table-column>
          <el-table-column prop="changeReason" label="变更原因" min-width="160" show-overflow-tooltip />
          <el-table-column label="状态" width="90" align="center">
            <template #default="{ row }">
              <el-tag :type="docStatusMetaOf(row.docStatus).type" size="small">
                {{ docStatusMetaOf(row.docStatus).label }}
              </el-tag>
            </template>
          </el-table-column>
        </el-table>
      </template>
    </DocFormDrawer>

    <!-- 缺料补料处理：外购走采购申请、自制走下级生产订单 -->
    <el-dialog v-model="shortageVisible" title="缺料补料处理（按用料行）" width="1040px" @opened="selectAllPurchasable">
      <div class="mb-2 text-xs text-gray-500">
        缺口量只有「再预扣」扣到库存或领料后才会减少；这里只是安排补料：外购/委外生成采购申请草稿（尚未到货，不算补齐），自制生成下级生产订单草稿。关联单据被删除或作废后，可在此再次发起。
      </div>
      <div class="mb-2 flex flex-wrap items-center gap-2">
        <el-button
          v-perm="'mfg:shortage:trigger'"
          type="primary"
          size="small"
          :disabled="!selectedPurchaseBoms.length"
          :loading="mergingPr"
          @click="handleMergePurchase"
        >
          合并生成采购申请（{{ selectedPurchaseBoms.length }} 行）
        </el-button>
        <span class="text-xs text-gray-500">
          已选待安排缺口合计 {{ selectedPurchaseShortage }}；合并后只生成一张采购申请草稿
        </span>
      </div>
      <el-table
        ref="shortageTableRef"
        :data="shortageLines"
        border
        stripe
        size="small"
        empty-text="该工单当前无缺料"
        @selection-change="onShortageSelect"
      >
        <el-table-column type="selection" width="46" :selectable="canLinePurchase" />
        <el-table-column prop="lineNo" label="#" width="50" />
        <el-table-column label="子件物料" min-width="190">
          <template #default="{ row }">{{ row.itemCode }} {{ row.itemName }}</template>
        </el-table-column>
        <el-table-column label="补货方式" width="90" align="center">
          <template #default="{ row }">
            <el-tag size="small" :type="supplyTypeTag(row.supplyType)">
              {{ supplyTypeLabel(row.supplyType) }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column prop="shortageQty" label="缺口量" width="85" align="right" />
        <el-table-column prop="pendingQty" label="待安排" width="85" align="right" />
        <el-table-column label="关联单据" min-width="240">
          <template #default="{ row }">
            <template v-if="row.relatedDocs && row.relatedDocs.length">
              <el-tag
                v-for="doc in row.relatedDocs"
                :key="doc.docType + doc.docId"
                size="small"
                class="mr-1 cursor-pointer"
                :type="doc.active ? docTagType(doc) : 'info'"
                @click="jumpRelatedDoc(doc)"
              >
                {{ docTypeLabel(doc.docType) }} {{ doc.billNo }}
                <span v-if="!doc.active">（{{ docStatusLabel(doc.docStatus) }}）</span>
              </el-tag>
            </template>
            <span v-else class="text-xs text-gray-400">未发起补料</span>
          </template>
        </el-table-column>
        <el-table-column label="操作" width="120" align="center">
          <template #default="{ row }">
            <el-button
              v-if="canLinePurchase(row)"
              v-perm="'mfg:shortage:trigger'"
              type="primary"
              size="small"
              :loading="pendingBomId === row.id"
              @click="handleLinePurchase(row)"
            >
              采购补料
            </el-button>
            <el-button
              v-else-if="canLineMake(row)"
              v-perm="'mfg:shortage:sub-mo'"
              type="warning"
              size="small"
              :loading="pendingBomId === row.id"
              @click="handleLineMake(row)"
            >
              下达生产
            </el-button>
            <span v-else class="text-xs text-gray-400">已安排</span>
          </template>
        </el-table-column>
      </el-table>
      <template #footer>
        <el-button @click="shortageVisible = false">关闭</el-button>
      </template>
    </el-dialog>

    <!-- 替代料一键替换弹窗 -->
    <el-dialog v-model="subVisible" title="缺料替代料方案（一键替换并预扣）" width="700px">
      <div class="mb-2 text-xs text-gray-500">
        每个缺料行只列出该用料行在 BOM 中声明过的替代料；如需换用其他 BOM 的结构，请改选 BOM 版本而非混搭用料。
      </div>
      <el-table :data="substitutes" border stripe size="small">
        <el-table-column label="缺料主件" min-width="140">
          <template #default="{ row }">{{ row.mainItemCode }} {{ row.mainItemName }} (缺 {{ row.shortageQty }})</template>
        </el-table-column>
        <el-table-column label="推荐替代料" min-width="150">
          <template #default="{ row }">{{ row.subItemCode }} {{ row.subItemName }}</template>
        </el-table-column>
        <el-table-column prop="conversionRate" label="换算比" width="75" align="right" />
        <el-table-column prop="subRequiredQty" label="需替代量" width="90" align="right" />
        <el-table-column prop="subAvailable" label="替代料可用" width="95" align="right" />
        <el-table-column label="操作" width="100" align="center">
          <template #default="{ row }">
            <el-button type="primary" size="small" @click="handleApplySub(row)">一键替换</el-button>
          </template>
        </el-table-column>
      </el-table>
    </el-dialog>

    <DocTraceDrawer v-model="traceVisible" bill-type="mfg_order" :bill-id="traceBillId" />
    <ImpExpDialog v-model="importVisible" provider-key="mfg.order" title="导入生产订单" @imported="refresh" />
    </template>
  </ListPageLayout>
</template>
