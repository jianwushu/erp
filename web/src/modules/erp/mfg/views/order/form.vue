<script setup lang="ts">
/**
 * 生产订单表单主体（新建 / 编辑 / 查看共用，专属页面 edit/index.vue 使用）。
 * 保留全部业务能力：BOM 选版与展料、库存与缺料实时计算、缺料采购/自制补产弹窗、
 * 替代料一键替换弹窗、成本对比、变更记录、凭证附件、关联追溯、操作日志与审计信息。
 */
import { computed, onMounted, reactive, ref, watch } from 'vue'
import { useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { ElMessage, ElMessageBox } from 'element-plus'
import { Delete, Plus } from '@element-plus/icons-vue'
import { useAuthStore } from '@/kernel/stores/auth'
import {
  DocHeaderCard,
  DocKvField,
  DocBodyCard,
  DocColumnSelector,
  DocProgressCell,
  RemoteSelect,
  useColumnConfig,
  useFieldPerm,
  type DocBodyTabDef,
  type DocTotalItem,
} from '@/erp-kit'
import { hasPerm } from '@/kernel/directives/perm'
import { pickDefaultWarehouse, type MdmBom } from '@/modules/erp/mdm/api'
import {
  applyMfgSubstitute,
  listMfgBomOptions,
  createMfgOrder,
  createSubOrderFromShortage,
  getMfgOrder,
  listMfgOrderChanges,
  listMfgOrgOptions,
  listMfgSubstitutes,
  pageMfgItems,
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
} from '@/modules/erp/mfg/api'

const props = withDefaults(
  defineProps<{
    /** 空表示新建，否则为生产订单 ID */
    docId?: string
    /** 复制来源工单 ID（仅新建态有效） */
    copyFromId?: string
    /** 只读查看模式 */
    readonly?: boolean
  }>(),
  { docId: '', copyFromId: '', readonly: false },
)

const emit = defineEmits<{
  (e: 'saved', doc: MfgOrderDetailResp | null): void
  (e: 'loaded', doc: MfgOrderDetailResp | null, changes: MfgOrderChange[]): void
  (e: 'loading', v: boolean): void
  (e: 'dirtyChange', dirty: boolean): void
}>()

const router = useRouter()
const { t } = useI18n()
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
  { value: 'draft', get label() { return t('mfg.common.docStatus.draft') }, type: 'info' as const },
  { value: 'pending', get label() { return t('mfg.common.docStatus.pending') }, type: 'warning' as const },
  { value: 'approved', get label() { return t('mfg.common.docStatus.approved') }, type: 'success' as const },
  { value: 'rejected', get label() { return t('mfg.common.docStatus.rejected') }, type: 'danger' as const },
  { value: 'voided', get label() { return t('mfg.common.docStatus.voided') }, type: 'info' as const },
]
const docStatusMetaOf = (s?: string) =>
  DOC_STATUS_OPTIONS.find((o) => o.value === s) || { value: s || '', label: s || '-', type: 'info' as const }
const sourceChannelLabel = (s?: string) =>
  ({
    manual: t('mfg.common.sourceChannel.manual'),
    push: t('mfg.common.sourceChannel.push'),
    import: t('mfg.common.sourceChannel.import'),
    mcp: t('mfg.common.sourceChannel.mcp'),
    system: t('mfg.common.sourceChannel.system'),
  })[s || ''] ||
  s ||
  '-'
const supplyTypeLabel = (type?: string) =>
  ({
    make: t('mfg.common.supplyType.make'),
    buy: t('mfg.common.supplyType.buy'),
    outsource: t('mfg.common.supplyType.outsource'),
  })[type || ''] || t('mfg.common.supplyType.buy')
const supplyTypeTag = (type?: string): any => ({ make: 'warning', buy: 'success', outsource: 'info' }[type || ''] || 'info')
const docTypeLabel = (type: string) =>
  type === 'mfg_order' ? t('mfg.common.docType.mfgOrder') : t('mfg.common.docType.purRequisition')
const docStatusLabel = (s: string) =>
  ({
    draft: t('mfg.common.docStatus.draft'),
    pending: t('mfg.common.docStatus.pending'),
    approved: t('mfg.common.docStatus.approved'),
    rejected: t('mfg.common.docStatus.rejected'),
    voided: t('mfg.common.docStatus.voided'),
    deleted: t('mfg.common.docStatus.deleted'),
  })[s] || s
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
  if (!summary.total) return { label: '—', tag: 'info' as any, detail: t('mfg.order.stockStatus.notExpanded') }
  if (summary.shortageCount === 0) {
    return {
      label: t('mfg.order.stockStatus.ready'),
      tag: 'success' as any,
      detail: t('mfg.order.stockStatus.readyDetail', { ready: summary.ready, total: summary.total }),
    }
  }
  if (summary.ready === 0) {
    return {
      label: t('mfg.order.stockStatus.shortage'),
      tag: 'danger' as any,
      detail: t('mfg.order.stockStatus.shortageDetail', { shortage: summary.shortageCount, total: summary.total }),
    }
  }
  return {
    label: t('mfg.order.stockStatus.partial'),
    tag: 'warning' as any,
    detail: t('mfg.order.stockStatus.partialDetail', {
      ready: summary.ready,
      total: summary.total,
      shortage: summary.shortageCount,
    }),
  }
}

// ==================== 引用选项（按需裁剪 + 懒加载） ====================

const itemCache = ref<Map<string, MfgItemOption>>(new Map())
const warehouses = ref<MfgWarehouseOption[]>([])
const orgUsers = ref<MfgOrgUser[]>([])
const orgDepts = ref<MfgOrgDept[]>([])
const itemBoms = ref<MdmBom[]>([])
const bomOptionsLoading = ref(false)
let warehousesLoaded = false
let deptsLoaded = false
let usersLoaded = false

const itemInfoOf = (id?: string | null) => (id ? itemCache.value.get(id) : undefined)
const warehouseNameOf = (id?: string | null) => (id ? warehouses.value.find((w) => w.id === id)?.whName || '' : '')

function rememberItem(item?: MfgItemOption | null) {
  if (!item?.id) return
  const next = new Map(itemCache.value)
  next.set(item.id, item)
  itemCache.value = next
}

async function ensureWarehouses() {
  if (warehousesLoaded) return
  const orgRes = await listMfgOrgOptions(['warehouses']).catch(() => ({ warehouses: [] as MfgWarehouseOption[] }))
  warehouses.value = orgRes?.warehouses || []
  warehousesLoaded = true
}

async function ensureDepts() {
  if (deptsLoaded) return
  const orgRes = await listMfgOrgOptions(['depts']).catch(() => ({ depts: [] as MfgOrgDept[] }))
  orgDepts.value = orgRes?.depts || []
  deptsLoaded = true
}

async function ensureUsers() {
  if (usersLoaded) return
  const orgRes = await listMfgOrgOptions(['users']).catch(() => ({ users: [] as MfgOrgUser[] }))
  orgUsers.value = orgRes?.users || []
  usersLoaded = true
}

const headItemFallback = computed(() => {
  if (!form.itemId) return null
  const cached = itemInfoOf(form.itemId)
  if (cached) return { value: form.itemId, label: `${cached.itemCode} ${cached.itemName}`.trim() }
  if (currentOrder.value?.itemId === form.itemId) {
    const label = `${currentOrder.value.itemCode || ''} ${currentOrder.value.itemName || ''}`.trim()
    if (label) return { value: form.itemId, label }
  }
  return null
})

function bomLineFallback(row: FormBomLine) {
  if (!row.childItemId) return null
  const label = `${row.itemCode || ''} ${row.itemName || ''}`.trim()
  if (label) return { value: row.childItemId, label }
  const cached = itemInfoOf(row.childItemId)
  if (cached) return { value: row.childItemId, label: `${cached.itemCode} ${cached.itemName}`.trim() }
  return null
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
    { key: 'item', get label() { return t('mfg.common.fields.childItem') }, get group() { return t('mfg.common.columnGroups.core') }, locked: true },
    { key: 'supplyType', get label() { return t('mfg.order.columns.supplyType') }, get group() { return t('mfg.common.columnGroups.core') }, defaultVisible: true },
    { key: 'demand', get label() { return t('mfg.order.columns.demand') }, get group() { return t('mfg.common.columnGroups.core') }, locked: true },
    { key: 'stock', get label() { return t('mfg.order.columns.availableStock') }, get group() { return t('mfg.common.columnGroups.stockShortage') }, defaultVisible: true },
    { key: 'shortage', get label() { return t('mfg.order.columns.shortage') }, get group() { return t('mfg.common.columnGroups.stockShortage') }, defaultVisible: true },
    { key: 'warehouse', get label() { return t('mfg.order.columns.issueWh') }, get group() { return t('mfg.common.columnGroups.stockShortage') }, defaultVisible: false },
    { key: 'issuedQty', get label() { return t('mfg.order.columns.issuedQty') }, get group() { return t('mfg.common.columnGroups.progress') }, defaultVisible: false },
    { key: 'reservedQty', get label() { return t('mfg.order.columns.reservedQty') }, get group() { return t('mfg.common.columnGroups.progress') }, defaultVisible: false },
    { key: 'relatedDocs', get label() { return t('mfg.order.columns.relatedDocs') }, get group() { return t('mfg.common.columnGroups.progress') }, defaultVisible: false },
    { key: 'remark', get label() { return t('mfg.common.fields.lineRemark') }, get group() { return t('mfg.common.columnGroups.other') }, defaultVisible: false },
  ],
  [
    { key: 'all', get label() { return t('mfg.common.presets.all') }, keys: '*' },
    { key: 'compact', get label() { return t('mfg.common.presets.compact') }, keys: ['item', 'demand', 'stock', 'shortage'] },
    {
      key: 'stock',
      get label() { return t('mfg.common.presets.stock') },
      keys: ['item', 'supplyType', 'demand', 'stock', 'shortage', 'relatedDocs'],
    },
    {
      key: 'progress',
      get label() { return t('mfg.common.presets.progress') },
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
const bomStatusFilter = ref<'all' | 'shortage' | 'ready'>('all')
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
    arr.push({ label: t('mfg.order.body.bomLineCountLabel'), value: currentOrder.value.boms?.length || 0 })
    const sm = orderStockSummary(currentOrder.value)
    if (sm.total > 0) {
      arr.push({
        label: t('mfg.order.columns.stockStatus'),
        value: `${currentStockMeta.value.label} (${currentStockMeta.value.detail})`,
      })
    }
    if (canViewInvCost.value) {
      arr.push({
        label: t('mfg.order.body.estTotalCostLabel'),
        value: `¥${fmtMoney(currentOrder.value.estTotalCost)}`,
        highlight: true,
      })
    }
    return arr
  }
  arr.push({ label: t('mfg.order.body.bomLineCountLabel'), value: form.boms.length })
  const totalNeed = form.boms.reduce((sum, l) => sum + Number(l.requiredQty || 0), 0)
  arr.push({ label: t('mfg.order.body.totalDemandLabel'), value: fmtQty(totalNeed) })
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
  bomStatusFilter.value = 'all'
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
  emit('dirtyChange', false)
  emit('loaded', null, [])
}

async function loadOrder(id: string) {
  loading.value = true
  emit('loading', true)
  try {
    if (!props.readonly) {
      void ensureWarehouses()
    }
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
    if (!props.readonly && detail.itemId) {
      try {
        itemBoms.value = await listMfgBomOptions(detail.itemId)
      } catch {
        itemBoms.value = []
      }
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
    emit('dirtyChange', false)
    emit('loaded', detail, orderChanges.value)
  } finally {
    loading.value = false
    emit('loading', false)
  }
}

async function loadCopyFrom(id: string) {
  loading.value = true
  emit('loading', true)
  try {
    void ensureWarehouses()
    const detail = await getMfgOrder(id)
    currentOrder.value = null
    orderChanges.value = []
    if (detail.itemId && (detail.itemCode || detail.itemName)) {
      rememberItem({
        id: detail.itemId,
        itemCode: detail.itemCode || '',
        itemName: detail.itemName || '',
        spec: detail.spec,
        itemType: '',
        supplyType: '',
        baseUnitId: detail.unitId || '',
        trackMode: '',
        defaultWhId: detail.targetWhId || null,
      })
    }
    try {
      itemBoms.value = await listMfgBomOptions(detail.itemId)
    } catch {
      itemBoms.value = []
    }
    Object.assign(form, {
      billDate: todayStr(),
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
      })),
    })
    emit('loaded', null, [])
    initialSnapshot = snapshot()
    emit('dirtyChange', true)
  } finally {
    loading.value = false
    emit('loading', false)
  }
}

async function init() {
  if (!props.readonly) {
    void ensureWarehouses()
  }
  if (props.docId) {
    await loadOrder(props.docId)
  } else if (props.copyFromId) {
    await loadCopyFrom(props.copyFromId)
  } else {
    await ensureWarehouses()
    resetForCreate()
  }
}

onMounted(() => {
  void init()
})

watch(
  () => props.readonly,
  (ro) => {
    if (!ro) {
      void ensureWarehouses()
      if (form.itemId && itemBoms.value.length === 0) {
        void listMfgBomOptions(form.itemId).then((list) => {
          itemBoms.value = list
        }).catch(() => {})
      }
    }
  },
)

watch(
  () => [props.docId, props.copyFromId] as const,
  ([id, copyId], [prevId, prevCopy]) => {
    if (id === prevId && copyId === prevCopy) return
    if (id) {
      void loadOrder(id)
    } else if (copyId) {
      void loadCopyFrom(copyId)
    } else {
      resetForCreate()
    }
  },
)

// ==================== 表单交互 ====================

async function onOrderItemChange(_val?: string, item?: MfgItemOption) {
  if (item) rememberItem(item)
  const info = item || itemInfoOf(form.itemId)
  form.unitId = info?.baseUnitId || ''
  form.bomId = ''
  if (info?.defaultWhId) form.targetWhId = info.defaultWhId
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
    ElMessage.info(t('mfg.order.messages.bomSelectedInfo', { version: bom.version }))
  }
}

function addBomLine() {
  form.boms.push(emptyBomLine())
}

function removeBomLine(index: number) {
  form.boms.splice(index, 1)
}

function onBomItemChange(line: FormBomLine, item?: MfgItemOption) {
  if (item) rememberItem(item)
  const info = item || itemInfoOf(line.childItemId)
  if (info) {
    line.unitId = info.baseUnitId || ''
    line.itemCode = info.itemCode
    line.itemName = info.itemName
    line.spec = info.spec
    line.supplyType = info.supplyType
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
    ElMessage.warning(t('mfg.order.messages.selectItem'))
    return false
  }
  if (!(Number(form.planQty) > 0)) {
    ElMessage.warning(t('mfg.order.messages.planQtyPositive'))
    return false
  }
  for (let i = 0; i < form.boms.length; i++) {
    const l = form.boms[i]
    if (!l.childItemId) {
      ElMessage.warning(t('mfg.order.messages.lineChildItemRequired', { line: i + 1 }))
      return false
    }
    if (!(Number(l.requiredQty) > 0)) {
      ElMessage.warning(t('mfg.order.messages.lineRequiredQtyPositive', { line: i + 1 }))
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
      ElMessage.success(t('mfg.order.messages.created'))
    } else {
      await updateMfgOrder(props.docId, payload)
      ElMessage.success(t('mfg.order.messages.updated'))
    }
    initialSnapshot = snapshot()
    emit('dirtyChange', false)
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
    t('mfg.order.confirm.submit', { billNo: currentOrder.value.billNo }),
    t('mfg.common.confirm.submitTitle'),
  )
  if (!props.readonly) {
    const ok = await save()
    if (!ok) return false
  }
  const res = await submitMfgOrder(props.docId)
  ElMessage.success(
    res.docStatus === 'pending'
      ? t('mfg.order.messages.submittedPending')
      : t('mfg.order.messages.submittedDirectApproved'),
  )
  emit('saved', currentOrder.value)
  return true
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

const bomFilterStats = computed(() => {
  const rows = displayBoms.value
  let shortage = 0
  let ready = 0
  for (const r of rows) {
    if (calcShortageQty(r) > 0) shortage += 1
    else ready += 1
  }
  return { all: rows.length, shortage, ready }
})

const bomFilterChips = computed(() => {
  if (!props.readonly || bomFilterStats.value.all <= 1) return []
  const subs: Array<{ key: 'all' | 'shortage' | 'ready'; label: string; count: number; dotClass?: string }> = []
  if (bomFilterStats.value.shortage > 0) {
    subs.push({
      key: 'shortage',
      label: t('mfg.order.stockStatus.shortage'),
      count: bomFilterStats.value.shortage,
      dotClass: 'is-amber',
    })
  }
  if (bomFilterStats.value.ready > 0) {
    subs.push({
      key: 'ready',
      label: t('mfg.order.stockStatus.sufficient'),
      count: bomFilterStats.value.ready,
      dotClass: 'is-green',
    })
  }
  if (subs.length < 2) return []
  return [{ key: 'all' as const, label: t('mfg.common.fields.all'), count: bomFilterStats.value.all }, ...subs]
})

watch(bomFilterChips, (chips) => {
  if (!chips.some((c) => c.key === bomStatusFilter.value)) bomStatusFilter.value = 'all'
})

const filteredBoms = computed(() => {
  if (!props.readonly || bomStatusFilter.value === 'all') return displayBoms.value
  return displayBoms.value.filter((r) =>
    bomStatusFilter.value === 'shortage' ? calcShortageQty(r) > 0 : calcShortageQty(r) <= 0,
  )
})

const extraTabs = computed<DocBodyTabDef[]>(() => [
  { name: 'variance', label: t('mfg.order.variance.tabLabel'), visible: Boolean(currentOrder.value && canViewInvCost.value) },
  {
    name: 'changes',
    label: t('mfg.order.changes.tabLabel'),
    count: orderChanges.value.length || undefined,
    visible: Boolean(currentOrder.value),
  },
])

const itemViewLabel = computed(() => {
  if (currentOrder.value?.itemCode || currentOrder.value?.itemName) {
    return `${currentOrder.value.itemCode || ''} ${currentOrder.value.itemName || ''}`.trim()
  }
  const it = itemInfoOf(form.itemId)
  return it ? `${it.itemCode} ${it.itemName}` : ''
})

const bomViewLabel = computed(() => {
  if (currentOrder.value?.bomVersion) return currentOrder.value.bomVersion
  const b = itemBoms.value.find((x) => x.id === form.bomId)
  return b ? b.version : t('mfg.order.header.defaultBom')
})

const deptViewLabel = computed(() => {
  if (currentOrder.value?.deptName && currentOrder.value.deptId === form.deptId) return currentOrder.value.deptName
  return orgDepts.value.find((d) => d.id === form.deptId)?.name || currentOrder.value?.deptName || ''
})

const ownerViewLabel = computed(() => {
  const u = orgUsers.value.find((x) => x.id === form.ownerId)
  if (u) return `${u.nickname || u.username}${u.deptName ? `（${u.deptName}）` : ''}`
  if (currentOrder.value?.ownerName && currentOrder.value.ownerId === form.ownerId) return currentOrder.value.ownerName
  if (form.ownerId && authStore.user?.id === form.ownerId) return authStore.user.nickname || authStore.user.username || ''
  return currentOrder.value?.ownerName || ''
})

const execProgress = computed(() => {
  const d = currentOrder.value
  const total = Number(d?.planQty || 0)
  const completed = Number(d?.completedQty || 0)
  const show = Boolean(
    props.readonly &&
      d &&
      total > 0 &&
      (d.docStatus === 'approved' || d.status === 'in_progress' || d.status === 'done' || d.closed),
  )
  return { show, completed, total }
})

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
    return ElMessage.warning(t('mfg.order.messages.selectShortageLine'))
  }
  mergingPr.value = true
  try {
    const res = await triggerShortagePr(
      shortageDetail.value.id,
      selectedPurchaseBoms.value.map((row) => row.id),
    )
    ElMessage.success(
      res.generatedPrNo
        ? t('mfg.order.messages.mergedPrSuccess', {
            billNo: res.generatedPrNo,
            count: res.shortageCount || selectedPurchaseBoms.value.length,
          })
        : res.message || t('mfg.order.messages.noNewShortageNotified'),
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
    ElMessage.success(
      res.generatedPrNo
        ? t('mfg.order.messages.linePrSuccess', { billNo: res.generatedPrNo })
        : t('mfg.order.messages.noNewShortageNotified'),
    )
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
    ElMessage.success(t('mfg.order.messages.subOrderSuccess', { billNo: res.billNo }))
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
    ElMessage.info(t('mfg.order.messages.noSubstitutes'))
    return
  }
  subVisible.value = true
}

async function handleApplySub(row: SubstituteCandidate) {
  await applyMfgSubstitute(subOrderId.value, { orderBomId: row.orderBomId, subItemId: row.subItemId })
  ElMessage.success(t('mfg.order.messages.substituteApplied', { code: row.subItemCode }))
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
    <DocHeaderCard
      :closed="currentOrder?.closed"
      :close-reason="currentOrder?.closeReason"
      :audit-doc="currentOrder"
      :show-progress="execProgress.show"
      :progress-label="t('mfg.order.header.completionProgress')"
      :progress-current="execProgress.completed"
      :progress-total="execProgress.total"
    >
      <template #progress>
        <span>
          <b class="tabular-nums font-semibold text-gray-800">{{ fmtQty(execProgress.completed) }}</b>
          / {{ fmtQty(execProgress.total) }}
        </span>
        <span class="tabular-nums text-gray-500">
          {{ execProgress.total > 0 ? `${Math.min(100, Math.round((execProgress.completed / execProgress.total) * 100))}%` : '0%' }}
        </span>
      </template>

      <div
        v-if="readonly && currentOrder"
        class="span-4 flex flex-wrap items-center justify-between gap-2 rounded-md border border-slate-200/80 bg-slate-50/70 px-3 py-2 text-xs text-gray-600"
      >
        <div class="flex flex-wrap items-center gap-3">
          <span>
            {{ t('mfg.order.header.sourceChannel') }}<b class="font-medium text-gray-800">{{ sourceChannelLabel(currentOrder.sourceChannel || 'manual') }}</b>
          </span>
          <span v-if="Number(currentOrder.scrapQty || 0) > 0">
            {{ t('mfg.order.header.scrapQty') }}<b class="tabular-nums font-medium text-red-600">{{ fmtQty(currentOrder.scrapQty) }}</b>
          </span>
        </div>
        <div class="flex items-center gap-2">
          <span>{{ t('mfg.order.header.stockKitting') }}</span>
          <el-tag :type="currentStockMeta.tag" size="small">{{ currentStockMeta.label }}</el-tag>
          <span>{{ currentStockMeta.detail }}</span>
        </div>
      </div>

      <DocKvField
        :label="t('mfg.order.header.item')"
        required
        :readonly="readonly"
        :locked="!readonly && Boolean(currentOrder?.srcLineId || currentOrder?.srcId)"
        :value="itemViewLabel"
      >
        <RemoteSelect
          v-model="form.itemId"
          :fetcher="pageMfgItems"
          :label-formatter="(it: any) => `${it.itemCode} ${it.itemName}`"
          :fallback-option="headItemFallback"
          :disabled="Boolean(currentOrder?.srcLineId || currentOrder?.srcId)"
          :placeholder="t('mfg.order.header.itemPlaceholder')"
          style="width: 100%"
          @change="(val, item) => onOrderItemChange(val, item)"
        />
      </DocKvField>
      <DocKvField
        :label="t('mfg.order.header.planQty')"
        :hint="t('mfg.order.header.planQtyHint')"
        required
        :readonly="readonly"
        num
        :value="fmtQty(form.planQty)"
      >
        <el-input v-model="form.planQty" :placeholder="t('mfg.order.header.planQtyPlaceholder')" />
      </DocKvField>
      <DocKvField
        :label="t('mfg.order.header.bomVersion')"
        :hint="t('mfg.order.header.bomVersionHint')"
        :readonly="readonly"
        :value="bomViewLabel"
      >
        <el-select
          v-model="form.bomId"
          filterable
          clearable
          :loading="bomOptionsLoading"
          :placeholder="t('mfg.order.header.bomPlaceholder')"
          style="width: 100%"
          @change="onBomChange"
        >
          <el-option
            v-for="b in itemBoms"
            :key="b.id"
            :label="`${b.version}${b.isDefault ? t('mfg.order.header.defaultTag') : ''}${b.docStatus === 'approved' ? '' : t('mfg.order.header.unapprovedTag')}`"
            :value="b.id"
          />
        </el-select>
      </DocKvField>
      <DocKvField :label="t('mfg.order.header.targetWh')" :readonly="readonly" :value="currentOrder?.targetWhName || warehouseNameOf(form.targetWhId)">
        <el-select v-model="form.targetWhId" filterable clearable :placeholder="t('mfg.order.header.targetWhPlaceholder')" style="width: 100%">
          <el-option v-for="w in warehouses" :key="w.id" :label="w.whName" :value="w.id" />
        </el-select>
      </DocKvField>

      <DocKvField :label="t('mfg.order.header.planStartDate')" :readonly="readonly" mono :value="form.planStartDate">
        <el-date-picker v-model="form.planStartDate" type="date" value-format="YYYY-MM-DD" style="width: 100%" />
      </DocKvField>
      <DocKvField :label="t('mfg.order.header.planEndDate')" :readonly="readonly" mono :value="form.planEndDate">
        <el-date-picker v-model="form.planEndDate" type="date" value-format="YYYY-MM-DD" style="width: 100%" />
      </DocKvField>
      <DocKvField :label="t('mfg.order.header.priority')" :readonly="readonly" num :value="form.priority">
        <el-input-number v-model="form.priority" :min="1" :max="9" style="width: 100%" />
      </DocKvField>
      <DocKvField :label="t('mfg.order.header.trackNo')" :readonly="readonly" mono :value="form.planTrackNo">
        <el-input v-model="form.planTrackNo" :placeholder="t('mfg.order.header.trackNoPlaceholder')" />
      </DocKvField>

      <DocKvField :label="t('mfg.order.header.dept')" :readonly="readonly" :value="deptViewLabel">
        <el-select
          v-model="form.deptId"
          filterable
          clearable
          :placeholder="t('mfg.order.header.deptPlaceholder')"
          style="width: 100%"
          @visible-change="(v: boolean) => v && ensureDepts()"
        >
          <el-option
            v-if="form.deptId && !orgDepts.some((d) => d.id === form.deptId) && deptViewLabel"
            :label="deptViewLabel"
            :value="form.deptId"
          />
          <el-option v-for="d in orgDepts" :key="d.id" :label="d.name" :value="d.id" />
        </el-select>
      </DocKvField>
      <DocKvField :label="t('mfg.order.header.owner')" :readonly="readonly" :value="ownerViewLabel">
        <el-select
          v-model="form.ownerId"
          filterable
          clearable
          :placeholder="t('mfg.order.header.ownerPlaceholder')"
          style="width: 100%"
          @visible-change="(v: boolean) => v && ensureUsers()"
        >
          <el-option
            v-if="form.ownerId && !orgUsers.some((u) => u.id === form.ownerId) && ownerViewLabel"
            :label="ownerViewLabel"
            :value="form.ownerId"
          />
          <el-option
            v-for="u in orgUsers"
            :key="u.id"
            :label="`${u.nickname || u.username}${u.deptName ? '（' + u.deptName + '）' : ''}`"
            :value="u.id"
          />
        </el-select>
      </DocKvField>
      <DocKvField :label="t('mfg.common.fields.headerRemark')" :span="2" :readonly="readonly" :value="form.remark">
        <el-input v-model="form.remark" :placeholder="t('mfg.common.placeholders.remark')" />
      </DocKvField>
    </DocHeaderCard>

    <DocBodyCard
      v-model="activeTab"
      bill-type="mfg_order"
      :bill-id="currentOrder?.id"
      :bill-no="currentOrder?.billNo"
      :readonly="readonly"
      :items-label="t('mfg.order.body.itemsTab')"
      :items-count="displayBoms.length"
      :extra-tabs="extraTabs"
    >
      <template #toolbar>
        <div class="flex flex-wrap items-center gap-2.5">
          <div v-if="bomFilterChips.length" class="erp-filter-chips">
            <button
              v-for="c in bomFilterChips"
              :key="c.key"
              type="button"
              class="erp-chip"
              :class="{ 'is-active': bomStatusFilter === c.key }"
              @click="bomStatusFilter = c.key"
            >
              <i v-if="c.dotClass" class="erp-chip-dot" :class="c.dotClass" />
              <span>{{ c.label }}</span>
              <b>{{ c.count }}</b>
            </button>
          </div>
          <span v-if="!readonly" class="text-xs text-slate-400">{{ t('mfg.order.body.autoExpandHint') }}</span>
        </div>
        <div class="ml-auto flex items-center gap-2">
          <el-button v-if="!readonly" size="small" class="!border-dashed" :icon="Plus" @click="addBomLine">
            {{ t('mfg.order.actions.addBomLine') }}
          </el-button>
          <DocColumnSelector
            v-model="lineVisibleKeys"
            compact
            :columns="lineColumns"
            :presets="linePresets"
            :active-preset="lineActivePreset"
            @apply-preset="applyLinePreset"
            @reset="resetLineColumns"
          />
        </div>
      </template>

      <el-table :data="filteredBoms" class="erp-bill-table" :max-height="520" size="small" style="width: 100%">
        <el-table-column type="index" label="#" width="46" fixed="left" align="center" />
        <el-table-column :label="t('mfg.common.fields.childItem')" min-width="230" fixed="left">
          <template #default="{ row }">
            <div v-if="readonly" class="min-w-0 py-0.5">
              <div class="flex items-center gap-1.5">
                <span class="font-mono text-xs font-semibold leading-snug text-slate-900">{{ row.itemCode }}</span>
                <el-tag v-if="row.isSubstituted" size="small" type="warning">{{ t('mfg.order.stockStatus.substitutedTag') }}</el-tag>
              </div>
              <div class="mt-0.5 line-clamp-2 text-xs leading-snug text-slate-500">
                {{ row.itemName }}<span v-if="row.spec"> · {{ row.spec }}</span>
              </div>
            </div>
            <RemoteSelect
              v-else
              v-model="row.childItemId"
              :fetcher="pageMfgItems"
              :label-formatter="(it: any) => `${it.itemCode} ${it.itemName}`"
              :fallback-option="bomLineFallback(row)"
              :placeholder="t('mfg.order.body.selectChildItem')"
              size="small"
              class="erp-cell-select w-full"
              @change="(_val, item) => onBomItemChange(row, item)"
            />
          </template>
        </el-table-column>
        <el-table-column v-if="isColVisible('supplyType')" :label="t('mfg.order.columns.supplyType')" width="86" align="center">
          <template #default="{ row }">
            <el-tag size="small" :type="supplyTypeTag(row.supplyType || itemInfoOf(row.childItemId)?.supplyType)">
              {{ supplyTypeLabel(row.supplyType || itemInfoOf(row.childItemId)?.supplyType) }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column :label="t('mfg.order.columns.demand')" width="110" align="right">
          <template #default="{ row }">
            <el-input v-if="!readonly" v-model="row.requiredQty" size="small" class="erp-cell-input is-num" />
            <strong v-else class="erp-num font-semibold text-slate-900">{{ fmtQty(row.requiredQty) }}</strong>
          </template>
        </el-table-column>
        <el-table-column v-if="readonly && isColVisible('stock')" :label="t('mfg.order.columns.stockDetail')" width="146" align="right">
          <template #default="{ row }">
            <el-tooltip
              placement="top"
              :content="
                t('mfg.order.stockStatus.stockTooltip', {
                  onHand: fmtQty(row.onHandQty),
                  available: fmtQty(row.availableQty),
                  inTransit: fmtQty(row.inTransitQty),
                  reserved: fmtQty(row.reservedQty),
                })
              "
            >
              <div class="flex flex-col items-end gap-0.5">
                <template v-if="Number(row.reservedQty || 0) > 0 && calcShortageQty(row) <= 0">
                  <span class="erp-status-badge is-primary !py-0 !text-[11px]">
                    <i class="dot" />
                    {{ t('mfg.order.stockStatus.reservedTag', { qty: fmtQty(row.reservedQty) }) }}
                  </span>
                  <div class="text-[11px] leading-none text-slate-400">
                    {{ t('mfg.order.stockStatus.availableLabel', { qty: fmtQty(row.availableQty) }) }} ·
                    {{ t('mfg.order.stockStatus.onHandLabel', { qty: fmtQty(row.onHandQty) }) }}
                  </div>
                </template>
                <template v-else>
                  <span
                    class="erp-num font-medium"
                    :class="calcShortageQty(row) > 0 ? 'text-red-600' : 'text-emerald-700'"
                  >
                    {{ t('mfg.order.stockStatus.availableLabel', { qty: fmtQty(row.availableQty) }) }}
                  </span>
                  <div v-if="Number(row.reservedQty || 0) > 0" class="text-[11px] leading-none text-slate-400">
                    {{ t('mfg.order.stockStatus.reservedTag', { qty: fmtQty(row.reservedQty) }) }} ·
                    {{ t('mfg.order.stockStatus.onHandLabel', { qty: fmtQty(row.onHandQty) }) }}
                  </div>
                  <div v-else class="text-[11px] leading-none text-slate-400">
                    {{ t('mfg.order.stockStatus.onHandLabel', { qty: fmtQty(row.onHandQty) }) }}
                    <span v-if="Number(row.inTransitQty || 0) > 0">
                      · {{ t('mfg.order.stockStatus.inTransitLabel', { qty: fmtQty(row.inTransitQty) }) }}
                    </span>
                  </div>
                </template>
              </div>
            </el-tooltip>
          </template>
        </el-table-column>
        <el-table-column v-if="readonly && isColVisible('shortage')" :label="t('mfg.order.columns.kittingStatus')" width="102" align="center">
          <template #default="{ row }">
            <el-tooltip :content="t('mfg.order.stockStatus.shortageFormulaTooltip')" placement="top">
              <el-tag v-if="calcShortageQty(row) > 0" type="danger" size="small" effect="plain">
                {{ t('mfg.order.stockStatus.shortagePrefix', { qty: fmtQty(calcShortageQty(row)) }) }}
              </el-tag>
              <el-tag v-else type="success" size="small" effect="plain">{{ t('mfg.order.stockStatus.sufficient') }}</el-tag>
            </el-tooltip>
          </template>
        </el-table-column>
        <el-table-column v-if="!readonly || isColVisible('warehouse')" :label="t('mfg.order.columns.issueWh')" width="140">
          <template #default="{ row }">
            <el-select
              v-if="!readonly"
              v-model="row.issueWhId"
              filterable
              clearable
              :placeholder="t('mfg.order.body.autoSelectWh')"
              size="small"
              class="erp-cell-select w-full"
            >
              <el-option v-for="w in warehouses" :key="w.id" :label="w.whName" :value="w.id" />
            </el-select>
            <span v-else class="text-xs text-slate-700">{{ row.issueWhName || warehouseNameOf(row.issueWhId) || '—' }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="readonly && isColVisible('issuedQty')" :label="t('mfg.order.columns.pickProgress')" width="150">
          <template #default="{ row }">
            <DocProgressCell :current="row.issuedQty || 0" :total="row.requiredQty" />
          </template>
        </el-table-column>
        <el-table-column v-if="readonly && isColVisible('reservedQty')" :label="t('mfg.order.columns.reservedQty')" width="90" align="right">
          <template #default="{ row }">
            <span class="erp-num text-blue-700">{{ fmtQty(row.reservedQty) }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="readonly && isColVisible('relatedDocs')" :label="t('mfg.order.columns.relatedDocs')" min-width="200">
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
                <span v-if="!doc.active">({{ docStatusLabel(doc.docStatus) }})</span>
              </el-tag>
            </template>
            <span v-else class="text-xs text-slate-400">{{ t('mfg.order.body.notTriggered') }}</span>
            <div v-if="Number(row.pendingQty || 0) > 0" class="text-[11px] text-amber-600">
              {{ t('mfg.order.body.pendingQty', { qty: fmtQty(row.pendingQty) }) }}
            </div>
          </template>
        </el-table-column>
        <el-table-column v-if="!readonly || isColVisible('remark')" :label="t('mfg.common.fields.lineRemark')" min-width="120">
          <template #default="{ row }">
            <el-input v-if="!readonly" v-model="row.remark" size="small" :placeholder="t('mfg.common.placeholders.lineRemark')" class="erp-cell-input" />
            <span v-else class="text-slate-600">{{ row.remark || '—' }}</span>
          </template>
        </el-table-column>
        <el-table-column v-if="!readonly" :label="t('mfg.common.fields.operation')" width="60" align="center" fixed="right">
          <template #default="{ $index }">
            <el-button
              link
              size="small"
              :icon="Delete"
              :title="t('mfg.order.actions.deleteRowTitle')"
              class="!text-slate-500 hover:!text-red-600"
              @click="removeBomLine($index)"
            />
          </template>
        </el-table-column>
      </el-table>

      <template #footer-left>
        <span>
          {{ t('mfg.order.body.footerTotalPrefix') }}<strong class="font-semibold text-slate-900">{{ displayBoms.length }}</strong>{{ t('mfg.order.body.footerTotalSuffix') }}
        </span>
        <template v-if="bomStatusFilter !== 'all'">
          <span class="text-slate-300">·</span>
          <span>{{ t('mfg.order.body.footerShowing', { count: filteredBoms.length }) }}</span>
        </template>
      </template>

      <template #footer-right>
        <span
          v-for="(item, idx) in totalBarItems.filter((x) => x.label !== t('mfg.order.body.bomLineCountLabel'))"
          :key="idx"
          class="erp-summary-item"
          :class="{ 'is-total': item.highlight }"
        >
          {{ item.label }}<strong>{{ item.value }}</strong>
        </span>
      </template>

      <template #tab-variance>
        <div v-if="currentOrder" class="erp-kpi-grid">
          <div class="erp-kpi-card">
            <div class="erp-kpi-card__label">{{ t('mfg.order.variance.estMaterial') }}</div>
            <div class="erp-kpi-card__value tabular-nums">¥{{ fmtMoney(currentOrder.estMaterialCost) }}</div>
          </div>
          <div class="erp-kpi-card">
            <div class="erp-kpi-card__label">{{ t('mfg.order.variance.estLaborOverhead') }}</div>
            <div class="erp-kpi-card__value tabular-nums text-blue-700">
              ¥{{ fmtMoney(currentOrder.estLaborCost) }} / ¥{{ fmtMoney(currentOrder.estOverheadCost) }}
            </div>
          </div>
          <div class="erp-kpi-card">
            <div class="erp-kpi-card__label">{{ t('mfg.order.variance.estTotalUnit') }}</div>
            <div class="erp-kpi-card__value tabular-nums text-blue-700">
              ¥{{ fmtMoney(currentOrder.estTotalCost) }} / ¥{{ fmtMoney(currentOrder.estUnitCost) }}
            </div>
          </div>
          <div class="erp-kpi-card">
            <div class="erp-kpi-card__label">{{ t('mfg.order.variance.actualTotal') }}</div>
            <div class="erp-kpi-card__value tabular-nums text-amber-700">¥{{ fmtMoney(currentOrder.actualTotalCost) }}</div>
            <div class="erp-kpi-card__sub">
              {{
                t('mfg.order.variance.actualBreakdown', {
                  material: fmtMoney(currentOrder.actualMaterialCost),
                  labor: fmtMoney(currentOrder.actualLaborCost),
                  overhead: fmtMoney(currentOrder.actualOverheadCost),
                })
              }}
            </div>
            <div class="erp-kpi-card__sub">
              {{ t('mfg.order.variance.actualReceipt', { amount: fmtMoney(currentOrder.actualReceiptCost) }) }}
            </div>
          </div>
        </div>
      </template>

      <template #tab-changes>
        <template v-if="currentOrder">
          <div class="mb-3 flex items-center justify-between text-xs text-slate-500">
            <span>{{ t('mfg.order.changes.summary', { count: orderChanges.length }) }}</span>
            <el-button
              v-if="canContinueOrder(currentOrder)"
              v-perm="'mfg:order_change:add'"
              size="small"
              class="!border-dashed"
              :icon="Plus"
              @click="goOrderChange(currentOrder.id)"
            >
              {{ t('mfg.order.actions.createChange') }}
            </el-button>
          </div>
          <el-empty v-if="!orderChanges.length" :description="t('mfg.order.changes.empty')" :image-size="60" />
          <div v-else class="overflow-hidden rounded-[10px] border border-slate-200">
            <el-table :data="orderChanges" class="erp-bill-table" size="small">
              <el-table-column :label="t('mfg.order.changes.seqCol')" width="76" align="center">
                <template #default="{ row }">
                  <span class="text-slate-500">{{ t('mfg.order.changes.seqFormat', { seq: row.changeSeq }) }}</span>
                </template>
              </el-table-column>
              <el-table-column prop="billNo" :label="t('mfg.order.changes.billNoCol')" width="170">
                <template #default="{ row }">
                  <el-link
                    type="primary"
                    class="font-mono text-xs"
                    @click="router.push({ path: '/mfg/order-change/edit', query: { id: row.id, mode: 'view' } })"
                  >
                    {{ row.billNo }}
                  </el-link>
                </template>
              </el-table-column>
              <el-table-column :label="t('mfg.order.changes.billDateCol')" width="110">
                <template #default="{ row }">
                  <span class="erp-num">{{ fmtDate(row.billDate) }}</span>
                </template>
              </el-table-column>
              <el-table-column :label="t('mfg.order.changes.planQtyCol')" width="145" align="right">
                <template #default="{ row }">
                  <span class="erp-num">{{ fmtQty(row.oldPlanQty) }} → {{ fmtQty(row.newPlanQty) }}</span>
                </template>
              </el-table-column>
              <el-table-column prop="changeReason" :label="t('mfg.order.changes.reasonCol')" min-width="160" show-overflow-tooltip />
              <el-table-column :label="t('mfg.common.fields.status')" width="96" align="center">
                <template #default="{ row }">
                  <el-tag :type="docStatusMetaOf(row.docStatus).type" size="small">
                    {{ docStatusMetaOf(row.docStatus).label }}
                  </el-tag>
                </template>
              </el-table-column>
            </el-table>
          </div>
        </template>
      </template>
    </DocBodyCard>

    <!-- 缺料补料处理：外购走采购申请、自制走下级生产订单 -->
    <el-dialog v-model="shortageVisible" :title="t('mfg.order.shortageDialog.title')" width="1040px" @opened="selectAllPurchasable">
      <div class="mb-2 text-xs text-gray-500">
        {{ t('mfg.order.shortageDialog.hint') }}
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
          {{ t('mfg.order.shortageDialog.mergePrBtn', { count: selectedPurchaseBoms.length }) }}
        </el-button>
        <span class="text-xs text-gray-500">
          {{ t('mfg.order.shortageDialog.mergeSummary', { qty: selectedPurchaseShortage }) }}
        </span>
      </div>
      <el-table
        ref="shortageTableRef"
        :data="shortageLines"
        border
        stripe
        size="small"
        :empty-text="t('mfg.order.shortageDialog.emptyText')"
        @selection-change="onShortageSelect"
      >
        <el-table-column type="selection" width="46" :selectable="canLinePurchase" />
        <el-table-column prop="lineNo" label="#" width="50" />
        <el-table-column :label="t('mfg.common.fields.childItem')" min-width="190">
          <template #default="{ row }">{{ row.itemCode }} {{ row.itemName }}</template>
        </el-table-column>
        <el-table-column :label="t('mfg.order.columns.supplyType')" width="90" align="center">
          <template #default="{ row }">
            <el-tag size="small" :type="supplyTypeTag(row.supplyType)">
              {{ supplyTypeLabel(row.supplyType) }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column prop="shortageQty" :label="t('mfg.order.shortageDialog.shortageQty')" width="85" align="right" />
        <el-table-column prop="pendingQty" :label="t('mfg.order.shortageDialog.pendingQty')" width="85" align="right" />
        <el-table-column :label="t('mfg.order.shortageDialog.relatedDocs')" min-width="240">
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
                <span v-if="!doc.active">({{ docStatusLabel(doc.docStatus) }})</span>
              </el-tag>
            </template>
            <span v-else class="text-xs text-gray-400">{{ t('mfg.order.body.notTriggered') }}</span>
          </template>
        </el-table-column>
        <el-table-column :label="t('mfg.common.fields.operation')" width="120" align="center">
          <template #default="{ row }">
            <el-button
              v-if="canLinePurchase(row)"
              v-perm="'mfg:shortage:trigger'"
              type="primary"
              size="small"
              :loading="pendingBomId === row.id"
              @click="handleLinePurchase(row)"
            >
              {{ t('mfg.order.shortageDialog.purchaseAction') }}
            </el-button>
            <el-button
              v-else-if="canLineMake(row)"
              v-perm="'mfg:shortage:sub-mo'"
              type="warning"
              size="small"
              :loading="pendingBomId === row.id"
              @click="handleLineMake(row)"
            >
              {{ t('mfg.order.shortageDialog.makeAction') }}
            </el-button>
            <span v-else class="text-xs text-gray-400">{{ t('mfg.order.shortageDialog.arranged') }}</span>
          </template>
        </el-table-column>
      </el-table>
      <template #footer>
        <el-button @click="shortageVisible = false">{{ t('mfg.common.actions.close') }}</el-button>
      </template>
    </el-dialog>

    <!-- 替代料一键替换弹窗 -->
    <el-dialog v-model="subVisible" :title="t('mfg.order.substituteDialog.title')" width="700px">
      <div class="mb-2 text-xs text-gray-500">
        {{ t('mfg.order.substituteDialog.hint') }}
      </div>
      <el-table :data="substitutes" border stripe size="small">
        <el-table-column :label="t('mfg.order.substituteDialog.mainItem')" min-width="140">
          <template #default="{ row }">
            {{ row.mainItemCode }} {{ row.mainItemName }} {{ t('mfg.order.substituteDialog.mainItemShortage', { qty: row.shortageQty }) }}
          </template>
        </el-table-column>
        <el-table-column :label="t('mfg.order.substituteDialog.subItem')" min-width="150">
          <template #default="{ row }">{{ row.subItemCode }} {{ row.subItemName }}</template>
        </el-table-column>
        <el-table-column prop="conversionRate" :label="t('mfg.order.substituteDialog.conversionRate')" width="75" align="right" />
        <el-table-column prop="subRequiredQty" :label="t('mfg.order.substituteDialog.subRequiredQty')" width="90" align="right" />
        <el-table-column prop="subAvailable" :label="t('mfg.order.substituteDialog.subAvailable')" width="95" align="right" />
        <el-table-column :label="t('mfg.common.fields.operation')" width="100" align="center">
          <template #default="{ row }">
            <el-button v-perm="'mfg:order:substitute'" type="primary" size="small" @click="handleApplySub(row)">
              {{ t('mfg.order.substituteDialog.applyBtn') }}
            </el-button>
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
