<script setup lang="ts">
/**
 * 生产订单表单主体（新建 / 编辑 / 查看共用，专属页面 edit/index.vue 使用）。
 * 保留全部业务能力：BOM 选版与展料、库存与缺料实时计算、缺料采购/自制补产弹窗、
 * 替代料一键替换弹窗、成本对比、变更记录、凭证附件、关联追溯、操作日志与审计信息。
 */
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import { useAuthStore } from '@/kernel/stores/auth'
import {
  DocAttachmentsPanel,
  DocAuditInfo,
  DocColumnSelector,
  DocLogsPanel,
  DocTraceGraph,
  useColumnConfig,
  useFieldPerm,
  type DocTotalItem,
} from '@/erp-kit'
import { hasPerm } from '@/kernel/directives/perm'
import { pickDefaultWarehouse, type MdmBom } from '@/modules/mdm/api'
import {
  applyMfgSubstitute,
  listMfgBomOptions,
  createMfgOrder,
  createSubOrderFromShortage,
  getMfgOrder,
  listMfgOrderChanges,
  listMfgOrgOptions,
  listMfgSubstitutes,
  submitMfgOrder,
  triggerShortagePr,
  updateMfgOrder,
  type BomRelatedDoc,
  type MfgItemOption,
  type MfgOrderBomView,
  type MfgOrderChange,
  type MfgOrderDetailResp,
  type MfgOrderStockLine,
  type MfgOrgDept,
  type MfgOrgUser,
  type MfgWarehouseOption,
  type SubstituteCandidate,
} from '../../api'

const props = withDefaults(
  defineProps<{
    /** 空表示新建，否则为生产订单 ID */
    docId?: string
    /** 只读查看模式 */
    readonly?: boolean
  }>(),
  { docId: '', readonly: false },
)

const emit = defineEmits<{
  (e: 'saved', doc: MfgOrderDetailResp | null): void
  (e: 'loaded', doc: MfgOrderDetailResp | null, changes: MfgOrderChange[]): void
  (e: 'loading', v: boolean): void
}>()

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
const docStatusMetaOf = (s?: string) =>
  DOC_STATUS_OPTIONS.find((o) => o.value === s) || { value: s || '', label: s || '-', type: 'info' as const }
const sourceChannelLabel = (s?: string) =>
  ({ manual: '人工录入', push: '上游下推', import: 'Excel 导入', mcp: 'AI/MCP', system: '系统自动' }[s || ''] ||
  s ||
  '-')
const supplyTypeLabel = (t?: string) => ({ make: '自制', buy: '外购', outsource: '委外' }[t || ''] || '外购')
const supplyTypeTag = (t?: string): any => ({ make: 'warning', buy: 'success', outsource: 'info' }[t || ''] || 'info')
const docTypeLabel = (t: string) => (t === 'mfg_order' ? '生产订单' : '采购申请')
const docStatusLabel = (s: string) =>
  ({ draft: '草稿', pending: '审批中', approved: '已审核', rejected: '已驳回', voided: '已作废', deleted: '已删除' }[
    s
  ] || s)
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

function calcNeedQty(b: any): number {
  return Math.max(0, Number(b.requiredQty || 0) - Number(b.issuedQty || 0) + Number(b.returnedQty || 0))
}
function calcCoverQty(b: any): number {
  return Math.max(0, Number(b.availableQty || 0)) + Math.max(0, Number(b.reservedQty || 0))
}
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

function orderStockSummary(row?: MfgOrderDetailResp | null): StockSummary {
  if (!row) return { total: 0, ready: 0, shortageCount: 0, shortageQty: 0 }
  const lines = row.stockLines || []
  if (lines.length) return summaryFromStockLines(lines)
  const boms = row.boms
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

// ==================== 引用选项 ====================

const items = ref<MfgItemOption[]>([])
const warehouses = ref<MfgWarehouseOption[]>([])
const orgUsers = ref<MfgOrgUser[]>([])
const orgDepts = ref<MfgOrgDept[]>([])
const itemBoms = ref<MdmBom[]>([])
const bomOptionsLoading = ref(false)
let refsLoaded = false

const itemMap = computed(() => {
  const m = new Map<string, MfgItemOption>()
  for (const it of items.value) m.set(it.id, it)
  return m
})
const itemInfoOf = (id?: string | null) => (id ? itemMap.value.get(id) : undefined)
const warehouseNameOf = (id?: string | null) => (id ? warehouses.value.find((w) => w.id === id)?.whName || '' : '')

async function ensureRefs() {
  if (refsLoaded) return
  const orgRes = await listMfgOrgOptions().catch(() => ({
    users: [],
    depts: [],
    items: [],
    warehouses: [],
    locations: [],
  }))
  items.value = orgRes?.items || []
  warehouses.value = orgRes?.warehouses || []
  orgUsers.value = orgRes?.users || []
  orgDepts.value = orgRes?.depts || []
  refsLoaded = true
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

// ==================== 表单状态 ====================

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

const loading = ref(false)
const saving = ref(false)
const activeTab = ref('items')
const currentOrder = ref<MfgOrderDetailResp | null>(null)
const orderChanges = ref<MfgOrderChange[]>([])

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

let initialSnapshot = ''
function snapshot(): string {
  return JSON.stringify(form)
}

const displayBoms = computed<any[]>(() => (props.readonly ? currentOrder.value?.boms || [] : form.boms))
const currentStockMeta = computed(() => stockStatusMetaOf(orderStockSummary(currentOrder.value)))

const totalBarItems = computed<DocTotalItem[]>(() => {
  const arr: DocTotalItem[] = []
  if (props.readonly && currentOrder.value) {
    arr.push({ label: '用料行数', value: currentOrder.value.boms?.length || 0 })
    const sm = orderStockSummary(currentOrder.value)
    if (sm.total > 0) {
      arr.push({ label: '库存状态', value: `${currentStockMeta.value.label}（${currentStockMeta.value.detail}）` })
    }
    if (canViewInvCost.value) {
      arr.push({ label: '预计总成本(未税)', value: `¥${fmtMoney(currentOrder.value.estTotalCost)}`, highlight: true })
    }
    return arr
  }
  arr.push({ label: '用料行数', value: form.boms.length })
  const totalNeed = form.boms.reduce((sum, l) => sum + Number(l.requiredQty || 0), 0)
  arr.push({ label: '需求总量', value: fmtQty(totalNeed) })
  return arr
})

function canContinueOrder(row?: MfgOrderDetailResp | null) {
  return !!row && (row.status === 'approved' || row.status === 'in_progress')
}

function emptyBomLine(): FormBomLine {
  return {
    childItemId: '',
    unitId: '',
    requiredQty: '1',
    issueWhId: form.targetWhId || '',
    remark: '',
  }
}

function resetForCreate() {
  currentOrder.value = null
  orderChanges.value = []
  itemBoms.value = []
  activeTab.value = 'items'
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
  initialSnapshot = snapshot()
  emit('loaded', null, [])
}

async function loadOrder(id: string) {
  loading.value = true
  emit('loading', true)
  try {
    await ensureRefs()
    const [detail, chgRes] = await Promise.all([
      getMfgOrder(id),
      hasPerm('mfg:order_change:list')
        ? listMfgOrderChanges({ orderId: id, page: 1, pageSize: 50 }).catch(() => ({
            list: [] as MfgOrderChange[],
            total: 0,
            page: 1,
            pageSize: 50,
          }))
        : Promise.resolve({ list: [] as MfgOrderChange[], total: 0, page: 1, pageSize: 50 }),
    ])
    currentOrder.value = detail
    orderChanges.value = (chgRes.list || []).filter((c) => c.orderId === detail.id)
    try {
      itemBoms.value = await listMfgBomOptions(detail.itemId)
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
    initialSnapshot = snapshot()
    emit('loaded', detail, orderChanges.value)
  } finally {
    loading.value = false
    emit('loading', false)
  }
}

async function init() {
  await ensureRefs()
  if (props.docId) {
    await loadOrder(props.docId)
  } else {
    resetForCreate()
  }
}

onMounted(() => {
  void init()
})

watch(
  () => props.docId,
  (id, prev) => {
    if (id === prev) return
    if (id) {
      void loadOrder(id)
    } else {
      resetForCreate()
    }
  },
)

// ==================== 表单交互 ====================

async function onOrderItemChange() {
  const info = itemMap.value.get(form.itemId)
  form.unitId = info?.baseUnitId || ''
  form.bomId = ''
  if (!form.targetWhId && info?.defaultWhId) form.targetWhId = info.defaultWhId
  form.boms = []
  itemBoms.value = []
  if (!form.itemId) return
  bomOptionsLoading.value = true
  try {
    const list = await listMfgBomOptions(form.itemId)
    itemBoms.value = list
    const preferred =
      list.find((b) => b.isDefault && b.docStatus === 'approved') ||
      list.find((b) => b.isDefault) ||
      list.find((b) => b.docStatus === 'approved') ||
      list[0]
    if (preferred && form.boms.length === 0) form.bomId = preferred.id
  } catch {
    itemBoms.value = []
  } finally {
    bomOptionsLoading.value = false
  }
}

function onBomChange(bomId: string) {
  form.bomId = bomId || ''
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

function goOrderChange(id: string) {
  router.push({ path: '/mfg/order-change/edit', query: { orderId: id } })
}

function jumpRelatedDoc(doc: { docType: string; billNo: string }) {
  shortageVisible.value = false
  const target =
    doc.docType === 'mfg_order'
      ? { path: '/mfg/order', query: { billNo: doc.billNo } }
      : { path: '/pur/requisition', query: { billNo: doc.billNo } }
  router.push(target)
}

// ==================== 保存 / 提交审批 ====================

async function save(): Promise<boolean> {
  if (!form.itemId) {
    ElMessage.warning('请选择产成品')
    return false
  }
  if (!(Number(form.planQty) > 0)) {
    ElMessage.warning('计划产量必须大于 0')
    return false
  }
  for (let i = 0; i < form.boms.length; i++) {
    const l = form.boms[i]
    if (!l.childItemId) {
      ElMessage.warning(`第 ${i + 1} 行请选择子件物料`)
      return false
    }
    if (!(Number(l.requiredQty) > 0)) {
      ElMessage.warning(`第 ${i + 1} 行需求量必须大于 0`)
      return false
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
    if (!props.docId) {
      await createMfgOrder(payload)
      ElMessage.success('生产订单草稿已创建')
    } else {
      await updateMfgOrder(props.docId, payload)
      ElMessage.success('生产订单已更新')
    }
    initialSnapshot = snapshot()
    return true
  } finally {
    saving.value = false
  }
}

async function handleSave(): Promise<boolean> {
  const ok = await save()
  if (!ok) return false
  emit('saved', currentOrder.value)
  return true
}

async function handleSubmit(): Promise<boolean> {
  if (!props.docId || !currentOrder.value) return false
  await ElMessageBox.confirm(
    `确认提交生产订单「${currentOrder.value.billNo}」审批？提交后将按审批流规则流转给对应审批人。`,
    '提交审批',
  )
  if (!props.readonly) {
    const ok = await save()
    if (!ok) return false
  }
  const res = await submitMfgOrder(props.docId)
  ElMessage.success(res.docStatus === 'pending' ? '已提交审批，等待审批人处理' : '无审批流，已直接审核通过')
  emit('saved', currentOrder.value)
  return true
}

function isDirty(): boolean {
  if (props.readonly) return false
  return snapshot() !== initialSnapshot
}

async function reload() {
  if (props.docId) {
    await loadOrder(props.docId)
  }
}

// ==================== 缺料补料处理弹窗 ====================

const shortageVisible = ref(false)
const shortageDetail = ref<MfgOrderDetailResp | null>(null)
const shortageTableRef = ref<any>()
const selectedPurchaseBoms = ref<MfgOrderBomView[]>([])
const mergingPr = ref(false)
const pendingBomId = ref('')

const shortageLines = computed(() => (shortageDetail.value?.boms || []).filter((b) => Number(b.shortageQty) > 0))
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

async function openShortage(id?: string) {
  const targetId = id || props.docId
  if (!targetId) return
  selectedPurchaseBoms.value = []
  shortageDetail.value = await getMfgOrder(targetId)
  shortageVisible.value = true
}

async function reloadShortage() {
  const id = shortageDetail.value?.id
  if (!id) return
  shortageDetail.value = await getMfgOrder(id)
  if (props.docId === id) {
    await loadOrder(id)
  }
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

// ==================== 替代料弹窗 ====================

const subVisible = ref(false)
const subOrderId = ref('')
const substitutes = ref<SubstituteCandidate[]>([])

async function openSubstitutes(id?: string) {
  const targetId = id || props.docId
  if (!targetId) return
  subOrderId.value = targetId
  substitutes.value = (await listMfgSubstitutes(targetId)) || []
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
  if (props.docId === subOrderId.value) {
    await loadOrder(subOrderId.value)
  }
}

defineExpose({
  handleSave,
  handleSubmit,
  isDirty,
  reload,
  openShortage,
  openSubstitutes,
  saving,
})
</script>

<template>
  <div v-loading="loading" class="space-y-3">
    <!-- 表头卡片 -->
    <div class="rounded-lg border border-gray-200 bg-white px-4 pt-3.5 pb-3">
      <div
        v-if="readonly && currentOrder"
        class="mb-3 flex flex-wrap items-center justify-between gap-2 border-b border-gray-100 pb-2 text-xs text-gray-500"
      >
        <div class="flex flex-wrap items-center gap-3">
          <span>
            来源：<b class="font-medium text-gray-700">{{ sourceChannelLabel(currentOrder.sourceChannel || 'manual') }}</b>
          </span>
          <span v-if="currentOrder.closed && currentOrder.closeReason" class="text-amber-700">
            结案原因：{{ currentOrder.closeReason }}
          </span>
        </div>
        <div class="flex items-center gap-2">
          <span>库存状态</span>
          <el-tag :type="currentStockMeta.tag" size="small">{{ currentStockMeta.label }}</el-tag>
          <span>{{ currentStockMeta.detail }}</span>
        </div>
      </div>

      <el-form :model="form" label-width="84px" size="small" :disabled="readonly">
        <div class="grid grid-cols-1 gap-x-4 md:grid-cols-4">
          <el-form-item label="产成品" required>
            <el-select
              v-model="form.itemId"
              filterable
              :disabled="readonly || Boolean(currentOrder?.srcLineId || currentOrder?.srcId)"
              :title="currentOrder?.srcLineId || currentOrder?.srcId ? '关联上游销售订单，禁止更换产成品物料' : undefined"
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
          <el-form-item label="整单备注" class="md:col-span-2">
            <el-input v-model="form.remark" placeholder="备注说明" />
          </el-form-item>
        </div>
      </el-form>
    </div>

    <!-- 表体页签卡片 -->
    <div class="rounded-lg border border-gray-200 bg-white px-4 py-3">
      <el-tabs v-model="activeTab" class="erp-doc-body-tabs">
        <!-- 用料明细 -->
        <el-tab-pane label="用料明细" name="items">
          <div class="mb-2 flex flex-wrap items-center justify-between gap-2">
            <div class="flex flex-wrap items-center gap-2">
              <el-button v-if="!readonly" size="small" type="primary" plain @click="addBomLine">
                + 添加用料行
              </el-button>
              <span class="text-xs text-gray-500">
                {{
                  readonly
                    ? '缺料 = 剩余需求量 − 可用库存 − 本单已预扣（前台实时计算）'
                    : '未手工添加用料行时，保存将按产成品默认 BOM 自动展开'
                }}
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
          </div>

          <el-table :data="displayBoms" border stripe size="small">
            <el-table-column type="index" label="#" width="45" align="center" />
            <el-table-column label="子件物料" min-width="210">
              <template #default="{ row }">
                <template v-if="readonly">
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
                <el-tag size="small" :type="supplyTypeTag(row.supplyType || itemInfoOf(row.childItemId)?.supplyType)">
                  {{ supplyTypeLabel(row.supplyType || itemInfoOf(row.childItemId)?.supplyType) }}
                </el-tag>
              </template>
            </el-table-column>
            <el-table-column label="需求量" width="125" align="right">
              <template #default="{ row }">
                <el-input v-if="!readonly" v-model="row.requiredQty" size="small" />
                <span v-else class="tabular-nums font-medium">{{ fmtQty(row.requiredQty) }}</span>
              </template>
            </el-table-column>
            <el-table-column v-if="readonly && isColVisible('stock')" label="可用库存" width="125" align="right">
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
            <el-table-column v-if="readonly && isColVisible('shortage')" label="缺料" width="105" align="center">
              <template #default="{ row }">
                <el-tooltip content="缺料 = 剩余需求量 − 可用库存 − 本单已预扣（前台实时计算）" placement="top">
                  <el-tag v-if="calcShortageQty(row) > 0" type="danger" size="small" effect="plain">
                    缺 {{ fmtQty(calcShortageQty(row)) }}
                  </el-tag>
                  <el-tag v-else type="success" size="small" effect="plain">充足</el-tag>
                </el-tooltip>
              </template>
            </el-table-column>
            <el-table-column v-if="!readonly || isColVisible('warehouse')" label="发料仓" width="145">
              <template #default="{ row }">
                <el-select
                  v-if="!readonly"
                  v-model="row.issueWhId"
                  filterable
                  clearable
                  placeholder="自动选仓"
                  size="small"
                  style="width: 100%"
                >
                  <el-option v-for="w in warehouses" :key="w.id" :label="w.whName" :value="w.id" />
                </el-select>
                <span v-else class="text-xs">{{ row.issueWhName || warehouseNameOf(row.issueWhId) || '-' }}</span>
              </template>
            </el-table-column>
            <el-table-column v-if="readonly && isColVisible('issuedQty')" label="已领料" width="100" align="right">
              <template #default="{ row }">
                <span class="tabular-nums">{{ fmtQty(row.issuedQty) }}</span>
                <span v-if="Number(row.returnedQty || 0) > 0" class="ml-1 text-xs text-gray-400">
                  退 {{ fmtQty(row.returnedQty) }}
                </span>
              </template>
            </el-table-column>
            <el-table-column v-if="readonly && isColVisible('reservedQty')" label="已预扣" width="95" align="right">
              <template #default="{ row }">
                <span class="tabular-nums text-blue-700">{{ fmtQty(row.reservedQty) }}</span>
              </template>
            </el-table-column>
            <el-table-column v-if="readonly && isColVisible('relatedDocs')" label="补料安排" min-width="200">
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
            <el-table-column v-if="!readonly || isColVisible('remark')" label="行备注" min-width="130">
              <template #default="{ row }">
                <el-input v-if="!readonly" v-model="row.remark" size="small" placeholder="备注" />
                <span v-else>{{ row.remark || '-' }}</span>
              </template>
            </el-table-column>
            <el-table-column v-if="!readonly" label="" width="55" align="center" fixed="right">
              <template #default="{ $index }">
                <el-button link type="danger" size="small" @click="removeBomLine($index)">删</el-button>
              </template>
            </el-table-column>
          </el-table>

          <!-- 合计栏 -->
          <div
            class="mt-3 flex flex-wrap items-center justify-end gap-6 rounded-md border border-slate-200/80 bg-slate-50 px-4 py-2.5 text-sm"
          >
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

        <!-- 成本对比页签 -->
        <el-tab-pane v-if="currentOrder && canViewInvCost" label="成本对比" name="variance">
          <div class="grid grid-cols-2 gap-4 rounded-lg border border-gray-100 bg-gray-50 p-4 text-sm md:grid-cols-4">
            <div>
              <div class="text-xs text-gray-500">预估材料成本(未税)</div>
              <div class="mt-1 text-base font-semibold tabular-nums">¥{{ fmtMoney(currentOrder.estMaterialCost) }}</div>
            </div>
            <div>
              <div class="text-xs text-gray-500">预估人工 / 制造费用(未税)</div>
              <div class="mt-1 text-base font-semibold tabular-nums text-blue-700">
                ¥{{ fmtMoney(currentOrder.estLaborCost) }} / ¥{{ fmtMoney(currentOrder.estOverheadCost) }}
              </div>
            </div>
            <div>
              <div class="text-xs text-gray-500">预估总成本 / 单位成本(未税)</div>
              <div class="mt-1 text-base font-bold tabular-nums text-blue-700">
                ¥{{ fmtMoney(currentOrder.estTotalCost) }} / ¥{{ fmtMoney(currentOrder.estUnitCost) }}
              </div>
            </div>
            <div>
              <div class="text-xs text-gray-500">实际已归集总成本(未税)</div>
              <div class="mt-1 text-base font-semibold tabular-nums text-amber-700">
                ¥{{ fmtMoney(currentOrder.actualTotalCost) }}
              </div>
              <div class="text-xs text-gray-400">
                材料 ¥{{ fmtMoney(currentOrder.actualMaterialCost) }} · 人工 ¥{{ fmtMoney(currentOrder.actualLaborCost) }}
                · 制费 ¥{{ fmtMoney(currentOrder.actualOverheadCost) }}
              </div>
              <div class="text-xs text-gray-400">实际入库成本(未税) ¥{{ fmtMoney(currentOrder.actualReceiptCost) }}</div>
            </div>
          </div>
        </el-tab-pane>

        <!-- 变更记录页签 -->
        <el-tab-pane v-if="currentOrder" :label="`变更记录${orderChanges.length ? ` (${orderChanges.length})` : ''}`" name="changes">
          <div class="mb-2 flex items-center justify-between">
            <span class="text-xs text-gray-500">共关联 {{ orderChanges.length }} 张生产订单变更单</span>
            <el-button
              v-if="canContinueOrder(currentOrder)"
              v-perm="'mfg:order_change:add'"
              size="small"
              type="warning"
              plain
              @click="goOrderChange(currentOrder.id)"
            >
              + 发起新变更
            </el-button>
          </div>
          <el-empty v-if="!orderChanges.length" description="本订单暂无变更记录" :image-size="60" />
          <el-table v-else :data="orderChanges" border size="small">
            <el-table-column label="次序" width="75" align="center">
              <template #default="{ row }">第 {{ row.changeSeq }} 次</template>
            </el-table-column>
            <el-table-column prop="billNo" label="变更单号" width="165">
              <template #default="{ row }">
                <el-link
                  type="primary"
                  @click="router.push({ path: '/mfg/order-change/edit', query: { id: row.id, mode: 'view' } })"
                >
                  {{ row.billNo }}
                </el-link>
              </template>
            </el-table-column>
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
        </el-tab-pane>

        <!-- 凭证附件 -->
        <el-tab-pane v-if="currentOrder" label="凭证附件" name="attachments">
          <DocAttachmentsPanel
            v-if="activeTab === 'attachments'"
            bill-type="mfg_order"
            :bill-id="currentOrder.id"
            :bill-no="currentOrder.billNo"
            :readonly="readonly"
          />
        </el-tab-pane>

        <!-- 关联追溯（包含领料/退料/入库等上下游单据） -->
        <el-tab-pane v-if="currentOrder" label="关联追溯" name="trace">
          <DocTraceGraph v-if="activeTab === 'trace'" bill-type="mfg_order" :bill-id="currentOrder.id" embedded />
        </el-tab-pane>

        <!-- 操作日志与审计信息 -->
        <el-tab-pane v-if="currentOrder" label="操作日志" name="logs">
          <DocLogsPanel v-if="activeTab === 'logs'" bill-type="mfg_order" :bill-id="currentOrder.id" />
          <DocAuditInfo :doc="currentOrder" />
        </el-tab-pane>
      </el-tabs>
    </div>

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
            <el-button v-perm="'mfg:order:substitute'" type="primary" size="small" @click="handleApplySub(row)">一键替换</el-button>
          </template>
        </el-table-column>
      </el-table>
    </el-dialog>
  </div>
</template>

<style scoped>
.erp-doc-body-tabs :deep(.el-tabs__header) {
  margin-bottom: 12px;
}
</style>
