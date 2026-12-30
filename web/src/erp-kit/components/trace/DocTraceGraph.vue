<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRouter } from 'vue-router'
import { ElMessage } from 'element-plus'
import {
  Aim,
  Check,
  CopyDocument,
  FullScreen,
  Minus,
  Plus,
  Refresh,
  TopRight,
} from '@element-plus/icons-vue'
import {
  getTraceNodeDetail,
  traceBill,
  type TraceDetail,
  type TraceGraph,
  type TraceNode,
} from '@/modules/erp/bill/api'
import {
  aggregateEdges,
  buildMindmapLayout,
  collectNodePath,
  computeDefaultCollapsedKeys,
  type MindmapEdgeLayout,
  type MindmapNodeLayout,
  type TraceViewMode,
} from './traceMindmap'

const { t, te } = useI18n()
const router = useRouter()

const props = withDefaults(
  defineProps<{
    billType: string
    billId: string
    maxHops?: number
    /** 内嵌模式（在表单页签中展示时更紧凑） */
    embedded?: boolean
  }>(),
  {
    maxHops: 10,
    embedded: false,
  },
)

const emit = defineEmits<{
  (e: 'navigate', node: TraceNode): void
}>()

const loading = ref(false)
const graph = ref<TraceGraph>({ nodes: [], edges: [] })

// 视图模式：默认聚焦当前单据上下游主链路，可一键切换全链路全景
const viewMode = ref<TraceViewMode>('focus')
const collapsedKeys = ref<Set<string>>(new Set())

// 选中状态与悬停状态：默认选中当前单据；点击节点选中路径（带流转动画），点击跳转按钮才跳转
const selectedNodeKey = ref<string | null>(null)
const hoveredNodeKey = ref<string | null>(null)

// 复制单号成功态
const copiedKey = ref<string | null>(null)
let copiedTimer: ReturnType<typeof setTimeout> | null = null

// 鼠标长驻留明细浮卡状态（按需懒加载 + 前端内存缓存）
const dwellNodeKey = ref<string | null>(null)
const dwellPos = ref<{ x: number; y: number }>({ x: 0, y: 0 })
const popoverRef = ref<HTMLElement | null>(null)
const detailCache = ref<Map<string, TraceDetail>>(new Map())
const detailLoadingKey = ref<string | null>(null)
const detailFailedKey = ref<string | null>(null)
let dwellShowTimer: ReturnType<typeof setTimeout> | null = null
let dwellHideTimer: ReturnType<typeof setTimeout> | null = null

// 画布平移与缩放状态
const viewportRef = ref<HTMLElement | null>(null)
const scale = ref(1)
const translateX = ref(0)
const translateY = ref(0)
const isDragging = ref(false)
let dragStartX = 0
let dragStartY = 0
let dragOriginX = 0
let dragOriginY = 0
let didDragMove = false

const BILL_ROUTE_MAP: Record<string, string> = {
  pur_price_list: '/pur/price-list',
  pur_price_change: '/pur/price-change',
  pur_requisition: '/pur/requisition',
  pur_rfq: '/pur/rfq',
  pur_quote: '/pur/quote',
  pur_order: '/pur/order',
  pur_order_change: '/pur/order-change',
  pur_receive: '/pur/receive',
  pur_receipt: '/pur/receipt',
  pur_shipment: '/logistics/pur-shipment',
  pur_return: '/pur/return',
  sal_quotation: '/sal/quotation',
  sal_price_list: '/sal/price-list',
  sal_order: '/sal/order',
  sal_order_change: '/sal/order-change',
  sal_outbound: '/sal/outbound',
  sal_shipment: '/logistics/sal-shipment',
  sal_return: '/sal/return',
  mfg_order: '/mfg/order',
  mfg_order_change: '/mfg/order-change',
  mfg_pick: '/mfg/pick',
  mfg_return: '/mfg/return',
  mfg_receipt: '/mfg/receipt',
  fin_ap: '/fin/ap',
  fin_ar: '/fin/ar',
}

interface DomainTheme {
  accentBg: string
  badgeBg: string
  badgeText: string
}

function getDomainTheme(billType: string): DomainTheme {
  if (billType.startsWith('mfg_')) {
    return { accentBg: 'bg-indigo-500', badgeBg: 'bg-indigo-50', badgeText: 'text-indigo-700' }
  }
  if (billType.startsWith('pur_')) {
    return { accentBg: 'bg-sky-500', badgeBg: 'bg-sky-50', badgeText: 'text-sky-700' }
  }
  if (billType.startsWith('sal_')) {
    return { accentBg: 'bg-emerald-500', badgeBg: 'bg-emerald-50', badgeText: 'text-emerald-700' }
  }
  if (billType.startsWith('inv_')) {
    return { accentBg: 'bg-teal-500', badgeBg: 'bg-teal-50', badgeText: 'text-teal-700' }
  }
  if (billType.startsWith('plan_')) {
    return { accentBg: 'bg-violet-500', badgeBg: 'bg-violet-50', badgeText: 'text-violet-700' }
  }
  if (billType.startsWith('fin_')) {
    return { accentBg: 'bg-amber-500', badgeBg: 'bg-amber-50', badgeText: 'text-amber-700' }
  }
  return { accentBg: 'bg-slate-400', badgeBg: 'bg-slate-100', badgeText: 'text-slate-700' }
}

function statusLabel(s?: string) {
  if (!s) return ''
  const key = `erpKit.trace.status.${s}`
  return te(key) ? t(key) : s
}

function statusTagType(s?: string): 'success' | 'warning' | 'danger' | 'info' {
  if (s === 'approved' || s === 'delivered') return 'success'
  if (s === 'pending' || s === 'shipped') return 'warning'
  if (s === 'rejected' || s === 'cancelled' || s === 'voided') return 'danger'
  return 'info'
}

interface StatusBadgeInfo {
  label: string
  tagType: 'primary' | 'success' | 'warning' | 'danger' | 'info'
}

const STATUS_TAG_TYPES = new Set(['primary', 'success', 'warning', 'danger', 'info'])

// 主状态：统一状态投影（后端 docstate.Project，单一状态，已含审批/执行/关闭/作废语义）
// 缺省回退旧 docStatus，兼容未接入统一状态的单据
function getStatusBadge(node: TraceNode): StatusBadgeInfo | null {
  if (node.statusLabel) {
    const tagType =
      node.statusTag && STATUS_TAG_TYPES.has(node.statusTag) ? node.statusTag : 'info'
    return { label: node.statusLabel, tagType: tagType as StatusBadgeInfo['tagType'] }
  }
  if (!node.docStatus) return null
  return { label: statusLabel(node.docStatus), tagType: statusTagType(node.docStatus) }
}

function getSubBadge(node: TraceNode): { label: string; className: string } | null {
  const s = node.execStatus
  if (!s || s === 'none') return null
  let key = ''
  if (node.billType === 'pur_receipt') {
    key = s === 'done' ? 'erpKit.trace.subStatus.doneReturnPur' : s === 'partial' ? 'erpKit.trace.subStatus.partialReturnPur' : ''
  } else if (node.billType === 'sal_outbound') {
    key = s === 'done' ? 'erpKit.trace.subStatus.doneReturnSal' : s === 'partial' ? 'erpKit.trace.subStatus.partialReturnSal' : ''
  }
  if (!key) return null
  return {
    label: t(key),
    className:
      s === 'done'
        ? 'border-emerald-200 bg-emerald-50 text-emerald-700'
        : 'border-amber-200 bg-amber-50 text-amber-700',
  }
}

function formatQty(val?: string | number) {
  const n = Number(val || 0)
  if (Number.isNaN(n)) return String(val || '0')
  return Number.isInteger(n) ? String(n) : n.toFixed(4).replace(/\.?0+$/, '')
}

function hasPositiveNumber(val?: string) {
  if (!val) return false
  const n = Number(val)
  return !Number.isNaN(n) && n > 0
}

function canNavigateNode(node: TraceNode): boolean {
  return Boolean(BILL_ROUTE_MAP[node.billType] && !node.isCenter)
}

const layout = computed(() =>
  buildMindmapLayout(graph.value, viewMode.value, collapsedKeys.value),
)

const nodeMap = computed(() => {
  const m = new Map<string, TraceNode>()
  for (const n of graph.value.nodes) m.set(n.key, n)
  return m
})

const allAggregatedEdges = computed(() => aggregateEdges(graph.value.edges))

// 选中节点路径（驱动流转动画）
const selectedPath = computed(() => {
  if (!selectedNodeKey.value) return null
  return collectNodePath(selectedNodeKey.value, allAggregatedEdges.value)
})

// 当前视觉高亮路径（优先选中路径；未选中时跟随悬停）
const activePath = computed(() => {
  if (selectedPath.value) return selectedPath.value
  if (hoveredNodeKey.value) return collectNodePath(hoveredNodeKey.value, allAggregatedEdges.value)
  return null
})

// 鼠标长驻留浮卡的概览数据（主数据来自按需缓存接口，加载前先用节点摘要兜底）
const dwellNode = computed(() => {
  if (!dwellNodeKey.value) return null
  return nodeMap.value.get(dwellNodeKey.value) || null
})

const dwellDetail = computed<TraceDetail | null>(() => {
  if (!dwellNodeKey.value) return null
  return detailCache.value.get(dwellNodeKey.value) || null
})

const dwellOverviewFields = computed(() => {
  const node = dwellNode.value
  if (!node) return []
  const detail = dwellDetail.value
  const list: Array<{ label: string; value: string; muted?: boolean; emphasize?: boolean }> = []

  // 优先展示业务主表核心维度（供应商/客户/仓库/业务员/交期/主产品等）
  if (detail?.fields?.length) {
    for (const f of detail.fields) {
      if (f.value) list.push({ label: f.label, value: f.value })
    }
  } else if (node.extra) {
    for (const [k, v] of Object.entries(node.extra)) {
      if (!v || k === 'mfgStatus') continue
      list.push({ label: k, value: v })
    }
  }

  // 补充关键日期/数量/金额概览（避免重复字段）
  const hasLabel = (lbl: string) => list.some((it) => it.label === lbl)
  const billDate = detail?.billDate || node.billDate
  if (billDate && !hasLabel('业务日期') && !hasLabel(t('erpKit.trace.fieldBillDate'))) {
    list.push({ label: t('erpKit.trace.fieldBillDate'), value: billDate })
  }
  const totalQty = detail?.totalQty || node.totalQty
  if (hasPositiveNumber(totalQty) && !hasLabel('单据数量')) {
    list.push({ label: t('erpKit.trace.fieldTotalQty'), value: formatQty(totalQty) })
  }
  if (detail?.amountMasked) {
    list.push({ label: t('erpKit.trace.fieldAmount'), value: '***', muted: true })
  } else {
    const amt = detail?.amountWithTax ?? (hasPositiveNumber(node.amountWithTax) ? node.amountWithTax : '')
    if (hasPositiveNumber(amt)) {
      list.push({ label: t('erpKit.trace.fieldAmountWithTax'), value: `¥${amt}`, emphasize: true })
    }
  }
  return list
})

const dwellShowLineAmount = computed(() => {
  const detail = dwellDetail.value
  if (!detail || detail.amountMasked || !detail.lines?.length) return false
  return detail.lines.some((l) => l.amount !== undefined && l.amount !== '')
})

const dwellRemark = computed(() => {
  const raw = (dwellDetail.value?.remark || dwellNode.value?.remark || '').trim()
  return raw
})

// 按深度汇总当前视图的业务阶段链
const stageBreadcrumbs = computed(() => {
  const byDepth = new Map<number, string[]>()
  for (const item of layout.value.nodes) {
    const label = item.node.billTypeName || item.node.billType
    if (!byDepth.has(item.depth)) byDepth.set(item.depth, [])
    const arr = byDepth.get(item.depth)!
    if (!arr.includes(label)) arr.push(label)
  }
  return Array.from(byDepth.entries())
    .sort((a, b) => a[0] - b[0])
    .map(([depth, labels]) => ({
      depth,
      label:
        labels.length <= 2
          ? labels.join(' / ')
          : `${labels.slice(0, 2).join(' / ')} +${labels.length - 2}`,
    }))
})

const hasHiddenBranches = computed(
  () => layout.value.totalNodeCount > layout.value.modeNodeCount,
)

const hasCollapsibleNodes = computed(() =>
  layout.value.nodes.some((n) => n.treeChildKeys.length > 0),
)

async function loadTrace() {
  if (!props.billType || !props.billId) {
    graph.value = { nodes: [], edges: [] }
    selectedNodeKey.value = null
    return
  }
  loading.value = true
  try {
    graph.value = await traceBill(props.billType, props.billId, props.maxHops)
    detailCache.value = new Map()
    detailLoadingKey.value = null
    detailFailedKey.value = null
    viewMode.value = 'focus'
    collapsedKeys.value = new Set()
    const center = graph.value.nodes.find((n) => n.isCenter) || graph.value.nodes[0]
    selectedNodeKey.value = center?.key || null
    clearDwell()
    await nextTick()
    fitView()
  } finally {
    loading.value = false
  }
}

watch(() => [props.billType, props.billId], loadTrace, { immediate: true })

function switchMode(mode: TraceViewMode) {
  if (viewMode.value === mode) return
  viewMode.value = mode
  clearDwell()
  if (mode === 'full') {
    collapsedKeys.value = computeDefaultCollapsedKeys(graph.value, 8)
  } else {
    collapsedKeys.value = new Set()
  }
  nextTick(() => fitView())
}

function expandFromHiddenBranch(nodeKey: string) {
  viewMode.value = 'full'
  clearDwell()
  const nextCollapsed = computeDefaultCollapsedKeys(graph.value, 8)
  nextCollapsed.delete(nodeKey)
  collapsedKeys.value = nextCollapsed
  selectedNodeKey.value = nodeKey
  nextTick(() => focusOnNode(nodeKey))
}

function toggleCollapse(key: string) {
  clearDwell()
  const next = new Set(collapsedKeys.value)
  if (next.has(key)) {
    next.delete(key)
  } else {
    next.add(key)
  }
  collapsedKeys.value = next
}

function expandAll() {
  clearDwell()
  collapsedKeys.value = new Set()
  nextTick(() => fitView())
}

function collapseNonCenterBranches() {
  clearDwell()
  collapsedKeys.value = computeDefaultCollapsedKeys(graph.value, 0)
  nextTick(() => fitView())
}

function fitView() {
  clearDwell()
  const el = viewportRef.value
  const { width, height } = layout.value
  if (!el || width <= 0 || height <= 0) {
    scale.value = 1
    translateX.value = 0
    translateY.value = 0
    return
  }
  const rect = el.getBoundingClientRect()
  if (rect.width <= 0 || rect.height <= 0) return

  const pad = 24
  const scaleX = (rect.width - pad * 2) / width
  const scaleY = (rect.height - pad * 2) / height
  const nextScale = Math.max(0.48, Math.min(1, Math.min(scaleX, scaleY)))
  scale.value = Math.round(nextScale * 100) / 100
  translateX.value = Math.round((rect.width - width * scale.value) / 2)
  translateY.value = Math.round((rect.height - height * scale.value) / 2)
}

function focusOnNode(targetKey?: string | null) {
  clearDwell()
  const el = viewportRef.value
  const key = targetKey || layout.value.centerNodeKey
  if (!el || !key) return
  const item = layout.value.nodes.find((n) => n.key === key)
  if (!item) return
  selectedNodeKey.value = key
  const rect = el.getBoundingClientRect()
  const cx = item.x + item.width / 2
  const cy = item.y + item.height / 2
  if (scale.value < 0.85) scale.value = 0.95
  translateX.value = Math.round(rect.width / 2 - cx * scale.value)
  translateY.value = Math.round(rect.height / 2 - cy * scale.value)
}

function zoomBy(delta: number) {
  clearDwell()
  const el = viewportRef.value
  const prevScale = scale.value
  const nextScale = Math.max(0.35, Math.min(1.6, Math.round((prevScale + delta) * 100) / 100))
  if (nextScale === prevScale) return
  if (el) {
    const rect = el.getBoundingClientRect()
    const cx = rect.width / 2
    const cy = rect.height / 2
    const ratio = nextScale / prevScale
    translateX.value = Math.round(cx - (cx - translateX.value) * ratio)
    translateY.value = Math.round(cy - (cy - translateY.value) * ratio)
  }
  scale.value = nextScale
}

function handleWheel(e: WheelEvent) {
  e.preventDefault()
  clearDwell()
  const el = viewportRef.value
  const prevScale = scale.value
  const factor = e.deltaY < 0 ? 0.1 : -0.1
  const nextScale = Math.max(0.35, Math.min(1.6, Math.round((prevScale + factor) * 100) / 100))
  if (nextScale === prevScale) return

  if (el) {
    const rect = el.getBoundingClientRect()
    const mx = e.clientX - rect.left
    const my = e.clientY - rect.top
    const ratio = nextScale / prevScale
    translateX.value = Math.round(mx - (mx - translateX.value) * ratio)
    translateY.value = Math.round(my - (my - translateY.value) * ratio)
  }
  scale.value = nextScale
}

function handleMouseDown(e: MouseEvent) {
  if (e.button !== 0) return
  isDragging.value = true
  didDragMove = false
  dragStartX = e.clientX
  dragStartY = e.clientY
  dragOriginX = translateX.value
  dragOriginY = translateY.value
  window.addEventListener('mousemove', handleWindowMouseMove)
  window.addEventListener('mouseup', handleWindowMouseUp)
}

function handleWindowMouseMove(e: MouseEvent) {
  if (!isDragging.value) return
  const dx = e.clientX - dragStartX
  const dy = e.clientY - dragStartY
  if (Math.abs(dx) > 4 || Math.abs(dy) > 4) {
    didDragMove = true
    clearDwell()
  }
  translateX.value = dragOriginX + dx
  translateY.value = dragOriginY + dy
}

function handleWindowMouseUp() {
  isDragging.value = false
  window.removeEventListener('mousemove', handleWindowMouseMove)
  window.removeEventListener('mouseup', handleWindowMouseUp)
}

function handleCanvasClick() {
  if (didDragMove) return
  // 点击画布空白处取消路径锁定，恢复全局视角
  selectedNodeKey.value = null
  clearDwell()
}

// 节点点击：只选中并高亮流转路径（带流转动画），不再直接跳转
function handleNodeSelect(item: MindmapNodeLayout) {
  if (didDragMove) return
  selectedNodeKey.value = item.key
}

// 显式点击跳转按钮才导航至对应单据页面
function navigateToNode(node: TraceNode) {
  clearDwell()
  emit('navigate', node)
  const path = BILL_ROUTE_MAP[node.billType]
  if (path && !node.isCenter) {
    router.push({ path, query: node.billNo ? { billNo: node.billNo } : undefined })
  }
}

// 单号一键复制
async function copyBillNo(node: TraceNode) {
  const text = node.billNo || node.billId
  if (!text) return
  try {
    if (navigator.clipboard && window.isSecureContext) {
      await navigator.clipboard.writeText(text)
    } else {
      const ta = document.createElement('textarea')
      ta.value = text
      ta.style.position = 'fixed'
      ta.style.opacity = '0'
      document.body.appendChild(ta)
      ta.select()
      document.execCommand('copy')
      document.body.removeChild(ta)
    }
    copiedKey.value = node.key
    if (copiedTimer) clearTimeout(copiedTimer)
    copiedTimer = setTimeout(() => {
      copiedKey.value = null
    }, 1500)
    ElMessage.success(t('erpKit.trace.copySuccess', { text }))
  } catch {
    ElMessage.error(t('erpKit.trace.copyFailed'))
  }
}

// 鼠标长驻留浮卡控制
function clearDwellTimers() {
  if (dwellShowTimer) {
    clearTimeout(dwellShowTimer)
    dwellShowTimer = null
  }
  if (dwellHideTimer) {
    clearTimeout(dwellHideTimer)
    dwellHideTimer = null
  }
}

function clearDwell() {
  clearDwellTimers()
  dwellNodeKey.value = null
}

function computeDwellPosition(item: MindmapNodeLayout, measuredH?: number) {
  const el = viewportRef.value
  if (!el) return { x: 16, y: 16 }
  const rect = el.getBoundingClientRect()
  const popW = Math.min(392, Math.max(280, rect.width - 20))
  const popH = measuredH || 260
  const nodeLeft = translateX.value + item.x * scale.value
  const nodeTop = translateY.value + item.y * scale.value
  const nodeRight = nodeLeft + item.width * scale.value
  const nodeBottom = nodeTop + item.height * scale.value

  // 优先放在节点正下方，空间不足放上方，再不足放右侧或左侧
  let x = nodeLeft
  let y = nodeBottom + 10
  if (y + popH > rect.height - 10) {
    const aboveY = nodeTop - popH - 10
    if (aboveY >= 10) {
      y = aboveY
    } else {
      y = Math.max(10, Math.min(rect.height - popH - 10, nodeTop))
      x = nodeRight + 12 + popW <= rect.width - 10 ? nodeRight + 12 : Math.max(10, nodeLeft - popW - 12)
    }
  }
  x = Math.max(10, Math.min(rect.width - popW - 10, x))
  return { x: Math.round(x), y: Math.round(y) }
}

function adjustDwellPosition(item: MindmapNodeLayout) {
  nextTick(() => {
    if (dwellNodeKey.value !== item.key || !popoverRef.value) return
    const h = popoverRef.value.offsetHeight
    if (h > 0) {
      dwellPos.value = computeDwellPosition(item, h)
    }
  })
}

async function ensureDwellDetail(item: MindmapNodeLayout) {
  const { node } = item
  if (detailCache.value.has(node.key)) {
    adjustDwellPosition(item)
    return
  }
  detailLoadingKey.value = node.key
  detailFailedKey.value = null
  try {
    const detail = await getTraceNodeDetail(node.billType, node.billId, 5)
    const next = new Map(detailCache.value)
    next.set(node.key, detail)
    detailCache.value = next
  } catch {
    detailFailedKey.value = node.key
  } finally {
    if (detailLoadingKey.value === node.key) {
      detailLoadingKey.value = null
    }
    adjustDwellPosition(item)
  }
}

function handleNodeMouseEnter(item: MindmapNodeLayout) {
  hoveredNodeKey.value = item.key
  if (dwellHideTimer) {
    clearTimeout(dwellHideTimer)
    dwellHideTimer = null
  }
  if (dwellNodeKey.value === item.key) return
  if (dwellShowTimer) clearTimeout(dwellShowTimer)
  dwellShowTimer = setTimeout(() => {
    if (isDragging.value) return
    dwellPos.value = computeDwellPosition(item)
    dwellNodeKey.value = item.key
    adjustDwellPosition(item)
    void ensureDwellDetail(item)
  }, 450)
}

function handleNodeMouseLeave() {
  hoveredNodeKey.value = null
  if (dwellShowTimer) {
    clearTimeout(dwellShowTimer)
    dwellShowTimer = null
  }
  dwellHideTimer = setTimeout(() => {
    dwellNodeKey.value = null
  }, 180)
}

function handlePopoverMouseEnter() {
  if (dwellHideTimer) {
    clearTimeout(dwellHideTimer)
    dwellHideTimer = null
  }
}

function handlePopoverMouseLeave() {
  dwellHideTimer = setTimeout(() => {
    dwellNodeKey.value = null
  }, 160)
}

onBeforeUnmount(() => {
  clearDwellTimers()
  if (copiedTimer) clearTimeout(copiedTimer)
  window.removeEventListener('mousemove', handleWindowMouseMove)
  window.removeEventListener('mouseup', handleWindowMouseUp)
})

function isEdgeOnSelectedPath(e: MindmapEdgeLayout): boolean {
  return Boolean(selectedPath.value?.edges.has(e.id))
}

function isEdgeHighlighted(e: MindmapEdgeLayout): boolean {
  if (activePath.value) return activePath.value.edges.has(e.id)
  return viewMode.value === 'full' ? e.onCenterPath : true
}

function isEdgeDimmed(e: MindmapEdgeLayout): boolean {
  if (activePath.value) return !activePath.value.edges.has(e.id)
  return false
}

function isNodeDimmed(n: MindmapNodeLayout): boolean {
  if (activePath.value) return !activePath.value.nodes.has(n.key)
  return false
}

function edgeStrokeColor(e: MindmapEdgeLayout): string {
  if (isEdgeOnSelectedPath(e)) {
    return e.edge.traceOnly ? '#6366f1' : e.isCrossEdge ? '#0284c7' : '#2563eb'
  }
  if (isEdgeHighlighted(e)) {
    if (e.edge.traceOnly) return '#64748b'
    return e.isCrossEdge ? '#0ea5e9' : '#3b82f6'
  }
  return e.edge.traceOnly ? '#cbd5e1' : '#94a3b8'
}

function edgeLabelText(e: MindmapEdgeLayout): string {
  const qty = formatQty(e.edge.displayQty)
  if (e.edge.traceOnly) {
    return e.edge.displayQty > 0 ? t('erpKit.trace.edgeLinkQty', { qty }) : t('erpKit.trace.edgeLink')
  }
  if (e.edge.parentActiveOutCount > 1 && e.edge.ratioPct > 0) {
    return `${qty} · ${e.edge.ratioPct}%`
  }
  return qty
}

function edgeTooltip(e: MindmapEdgeLayout): string {
  const parts: string[] = []
  parts.push(t('erpKit.trace.tooltipFlowQty', { qty: formatQty(e.edge.displayQty), lines: e.edge.lineCount }))
  if (e.edge.traceOnly) {
    parts.push(t('erpKit.trace.tooltipTraceOnly'))
  } else if (e.edge.parentActiveOutCount > 1) {
    parts.push(t('erpKit.trace.tooltipSplitRatio', { pct: e.edge.ratioPct }))
  } else {
    parts.push(t('erpKit.trace.tooltipActiveFlow'))
  }
  if (e.isCrossEdge) {
    parts.push(t('erpKit.trace.tooltipCrossMerge'))
  }
  return parts.join(' | ')
}

defineExpose({ reload: loadTrace, fitView })
</script>

<template>
  <div v-loading="loading" class="flex flex-col gap-2.5" :class="embedded ? '' : 'h-full'">
    <!-- 顶部控制栏：视图切换 + 统计 + 缩放/展开控制 -->
    <div
      class="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-slate-200/80 bg-slate-50/80 px-3 py-2 text-xs"
    >
      <div class="flex flex-wrap items-center gap-2.5">
        <el-segmented
          :model-value="viewMode"
          size="small"
          :options="[
            { label: t('erpKit.trace.modeFocus'), value: 'focus' },
            { label: t('erpKit.trace.modeFull', { count: layout.totalNodeCount }), value: 'full' },
          ]"
          @change="(v: string | number) => switchMode(v as TraceViewMode)"
        />
        <span class="hidden text-slate-500 sm:inline">
          {{ t('erpKit.trace.summaryDocs') }} <b class="text-slate-800">{{ layout.nodes.length }}</b>
          <template v-if="layout.nodes.length !== layout.totalNodeCount">
            / {{ layout.totalNodeCount }}
          </template>
          {{ t('erpKit.trace.summaryDocsUnit') }} · <b class="text-slate-800">{{ layout.edges.length }}</b> {{ t('erpKit.trace.summaryEdgesUnit') }}
        </span>
        <el-tag v-if="layout.splitNodeCount > 0" type="warning" size="small" effect="plain">
          {{ t('erpKit.trace.splitCount', { count: layout.splitNodeCount }) }}
        </el-tag>
        <el-tag v-if="layout.mergeNodeCount > 0" type="primary" size="small" effect="plain">
          {{ t('erpKit.trace.mergeCount', { count: layout.mergeNodeCount }) }}
        </el-tag>
      </div>

      <div class="flex flex-wrap items-center gap-1.5">
        <template v-if="viewMode === 'full' && hasCollapsibleNodes">
          <el-button size="small" plain @click="expandAll">{{ t('erpKit.trace.expandAll') }}</el-button>
          <el-button size="small" plain @click="collapseNonCenterBranches">{{ t('erpKit.trace.focusMainPath') }}</el-button>
        </template>
        <el-button-group size="small">
          <el-button :icon="Minus" :title="t('erpKit.trace.zoomOut')" @click="zoomBy(-0.15)" />
          <el-button :title="t('erpKit.trace.fitViewClick')" @click="fitView">
            {{ Math.round(scale * 100) }}%
          </el-button>
          <el-button :icon="Plus" :title="t('erpKit.trace.zoomIn')" @click="zoomBy(0.15)" />
        </el-button-group>
        <el-button size="small" :icon="FullScreen" :title="t('erpKit.trace.fitView')" @click="fitView" />
        <el-button size="small" :icon="Aim" :title="t('erpKit.trace.locateCurrent')" @click="focusOnNode()" />
        <el-button size="small" :icon="Refresh" :title="t('erpKit.trace.refresh')" @click="loadTrace" />
      </div>
    </div>

    <!-- 阶段递进脉络条 -->
    <div
      v-if="stageBreadcrumbs.length > 0"
      class="flex flex-wrap items-center gap-1.5 rounded-md border border-slate-100 bg-white px-3 py-1.5 text-xs text-slate-600"
    >
      <span class="font-medium text-slate-400">{{ t('erpKit.trace.flowStages') }}</span>
      <template v-for="(step, idx) in stageBreadcrumbs" :key="step.depth">
        <span class="rounded bg-slate-100 px-2 py-0.5 font-medium text-slate-700">
          {{ step.label }}
        </span>
        <span v-if="idx < stageBreadcrumbs.length - 1" class="text-slate-300">→</span>
      </template>
      <span v-if="hasHiddenBranches && viewMode === 'focus'" class="ml-auto text-[11px] text-slate-400">
        {{ t('erpKit.trace.hiddenBranchHint') }}
      </span>
    </div>

    <el-empty
      v-if="!loading && graph.nodes.length === 0"
      :description="t('erpKit.trace.empty')"
      :image-size="embedded ? 60 : 80"
    />

    <!-- 横向脑图交互画布 -->
    <div
      v-else
      ref="viewportRef"
      class="trace-mindmap-viewport relative overflow-hidden rounded-lg border border-slate-200 select-none"
      :class="[
        embedded ? 'h-[450px]' : 'min-h-[520px] flex-1',
        isDragging ? 'cursor-grabbing' : 'cursor-grab',
      ]"
      @mousedown="handleMouseDown"
      @wheel="handleWheel"
      @click="handleCanvasClick"
    >
      <!-- 可平移/缩放的脑图世界层 -->
      <div
        class="origin-top-left will-change-transform"
        :style="{
          width: `${layout.width}px`,
          height: `${layout.height}px`,
          transform: `translate(${translateX}px, ${translateY}px) scale(${scale})`,
        }"
      >
        <!-- SVG 贝塞尔曲线与流转动画层 -->
        <svg
          class="pointer-events-none absolute inset-0"
          :width="layout.width"
          :height="layout.height"
        >
          <defs>
            <marker
              id="trace-arrow-blue"
              viewBox="0 0 10 10"
              refX="8.5"
              refY="5"
              markerWidth="6"
              markerHeight="6"
              orient="auto-start-reverse"
            >
              <path d="M 0 1.5 L 9 5 L 0 8.5 z" fill="#2563eb" />
            </marker>
            <marker
              id="trace-arrow-indigo"
              viewBox="0 0 10 10"
              refX="8.5"
              refY="5"
              markerWidth="6"
              markerHeight="6"
              orient="auto-start-reverse"
            >
              <path d="M 0 1.5 L 9 5 L 0 8.5 z" fill="#6366f1" />
            </marker>
            <marker
              id="trace-arrow-sky"
              viewBox="0 0 10 10"
              refX="8.5"
              refY="5"
              markerWidth="6"
              markerHeight="6"
              orient="auto-start-reverse"
            >
              <path d="M 0 1.5 L 9 5 L 0 8.5 z" fill="#0284c7" />
            </marker>
            <marker
              id="trace-arrow-slate"
              viewBox="0 0 10 10"
              refX="8.5"
              refY="5"
              markerWidth="6"
              markerHeight="6"
              orient="auto-start-reverse"
            >
              <path d="M 0 1.5 L 9 5 L 0 8.5 z" fill="#94a3b8" />
            </marker>
          </defs>

          <g v-for="e in layout.edges" :key="e.id" :opacity="isEdgeDimmed(e) ? 0.2 : 1" class="transition-opacity duration-200">
            <!-- 选中路径的柔和底层光晕 -->
            <path
              v-if="isEdgeOnSelectedPath(e)"
              :d="e.path"
              fill="none"
              :stroke="e.edge.traceOnly ? '#a5b4fc' : '#93c5fd'"
              stroke-width="6"
              stroke-linecap="round"
              opacity="0.35"
            />

            <!-- 主连线 -->
            <path
              :d="e.path"
              fill="none"
              :stroke="edgeStrokeColor(e)"
              :stroke-width="isEdgeOnSelectedPath(e) ? 2.2 : isEdgeHighlighted(e) ? 1.8 : 1.4"
              :stroke-dasharray="e.edge.traceOnly ? '5 4' : e.isCrossEdge ? '7 3' : undefined"
              :marker-end="
                isEdgeOnSelectedPath(e)
                  ? e.edge.traceOnly
                    ? 'url(#trace-arrow-indigo)'
                    : e.isCrossEdge
                      ? 'url(#trace-arrow-sky)'
                      : 'url(#trace-arrow-blue)'
                  : isEdgeHighlighted(e)
                    ? e.edge.traceOnly
                      ? 'url(#trace-arrow-slate)'
                      : e.isCrossEdge
                        ? 'url(#trace-arrow-sky)'
                        : 'url(#trace-arrow-blue)'
                    : 'url(#trace-arrow-slate)'
              "
            />

            <!-- 选中路径的动态流转光束动画（沿上游→下游流动） -->
            <path
              v-if="isEdgeOnSelectedPath(e)"
              :d="e.path"
              fill="none"
              :stroke="e.edge.traceOnly ? '#eef2ff' : '#dbeafe'"
              stroke-width="2.4"
              stroke-linecap="round"
              class="trace-edge-flow-beam"
            />
          </g>
        </svg>

        <!-- 连线中点数量/关系胶囊标签 -->
        <div
          v-for="e in layout.edges"
          :key="`lbl-${e.id}`"
          :title="edgeTooltip(e)"
          class="absolute z-10 -translate-x-1/2 -translate-y-1/2 rounded-full border px-2 py-0.5 text-[11px] leading-none font-medium tabular-nums shadow-xs transition-all duration-150"
          :class="[
            isEdgeOnSelectedPath(e)
              ? e.edge.traceOnly
                ? 'border-indigo-300 bg-indigo-50 text-indigo-700'
                : 'border-blue-400 bg-blue-50 text-blue-700'
              : e.edge.traceOnly
                ? 'border-dashed border-slate-300 bg-white/95 text-slate-500'
                : e.edge.parentActiveOutCount > 1
                  ? 'border-amber-200 bg-amber-50/95 text-amber-700'
                  : 'border-blue-200 bg-white/95 text-blue-700',
            isEdgeDimmed(e) ? 'opacity-20' : 'opacity-100',
          ]"
          :style="{ left: `${e.labelX}px`, top: `${e.labelY}px` }"
        >
          {{ edgeLabelText(e) }}
        </div>

        <!-- 脑图单据节点卡片 -->
        <div
          v-for="item in layout.nodes"
          :key="item.key"
          class="group absolute z-20 flex flex-col justify-between rounded-lg border bg-white px-3 py-2 transition-all duration-150 cursor-pointer"
          :class="[
            selectedNodeKey === item.key
              ? 'border-blue-600 bg-blue-50/60 ring-2 ring-blue-500/30 shadow-md'
              : item.node.isCenter
                ? 'border-blue-400 bg-blue-50/30 shadow-sm hover:border-blue-500'
                : 'border-slate-200 shadow-xs hover:border-blue-400 hover:shadow-md',
            isNodeDimmed(item) ? 'opacity-30' : 'opacity-100',
          ]"
          :style="{
            left: `${item.x}px`,
            top: `${item.y}px`,
            width: `${item.width}px`,
            height: `${item.height}px`,
          }"
          @mouseenter="handleNodeMouseEnter(item)"
          @mouseleave="handleNodeMouseLeave"
          @click.stop="handleNodeSelect(item)"
        >
          <!-- 左侧业务域色条 -->
          <span
            class="absolute top-1.5 bottom-1.5 left-0 w-1 rounded-r"
            :class="
              selectedNodeKey === item.key || item.node.isCenter
                ? 'bg-blue-600'
                : getDomainTheme(item.node.billType).accentBg
            "
          />

          <!-- 顶行：单据类型 + 当前标记 + 审核状态 + 执行状态 -->
          <div class="flex items-center justify-between gap-1 pl-1">
            <div class="flex min-w-0 items-center gap-1">
              <span
                class="truncate rounded px-1.5 py-0.5 text-[11px] leading-none font-medium"
                :class="[
                  getDomainTheme(item.node.billType).badgeBg,
                  getDomainTheme(item.node.billType).badgeText,
                ]"
              >
                {{ item.node.billTypeName || item.node.billType }}
              </span>
              <span
                v-if="item.node.isCenter"
                class="shrink-0 rounded bg-blue-600 px-1 py-0.5 text-[10px] leading-none font-medium text-white"
              >
                {{ t('erpKit.trace.currentTag') }}
              </span>
            </div>

            <div class="flex shrink-0 items-center gap-1">
              <el-tag
                v-if="getStatusBadge(item.node)"
                size="small"
                :type="getStatusBadge(item.node)!.tagType"
                class="!h-[18px] !px-1.5 !text-[10px]"
              >
                {{ getStatusBadge(item.node)!.label }}
              </el-tag>
              <span
                v-if="getSubBadge(item.node)"
                class="rounded border px-1.5 py-0.5 text-[10px] leading-none font-medium"
                :class="getSubBadge(item.node)!.className"
              >
                {{ getSubBadge(item.node)!.label }}
              </span>
            </div>
          </div>

          <!-- 中行：单据号 + 复制按钮 + 跳转按钮 -->
          <div class="flex items-center justify-between gap-1 pl-1">
            <span
              class="truncate font-mono text-[13px] font-semibold tracking-tight"
              :class="
                selectedNodeKey === item.key || item.node.isCenter
                  ? 'text-blue-800'
                  : 'text-slate-900'
              "
              :title="item.node.billNo || item.node.billId"
            >
              {{ item.node.billNo || item.node.billId.slice(0, 8) }}
            </span>

            <div class="flex shrink-0 items-center gap-0.5">
              <button
                type="button"
                class="flex h-5 w-5 items-center justify-center rounded text-slate-400 transition hover:bg-slate-100 hover:text-blue-600"
                :class="copiedKey === item.key ? '!text-emerald-600' : ''"
                :title="t('erpKit.trace.copyBillNo')"
                @mousedown.stop
                @click.stop="copyBillNo(item.node)"
              >
                <el-icon :size="12">
                  <Check v-if="copiedKey === item.key" />
                  <CopyDocument v-else />
                </el-icon>
              </button>
              <button
                v-if="canNavigateNode(item.node)"
                type="button"
                class="flex h-5 w-5 items-center justify-center rounded text-slate-400 transition hover:bg-blue-50 hover:text-blue-600"
                :class="selectedNodeKey === item.key ? 'bg-blue-100/70 text-blue-600' : ''"
                :title="t('erpKit.trace.jumpToBill')"
                @mousedown.stop
                @click.stop="navigateToNode(item.node)"
              >
                <el-icon :size="13"><TopRight /></el-icon>
              </button>
            </div>
          </div>

          <!-- 底行：业务日期 + 拆/合单标记 + 金额 / 隐藏分支快捷展开 -->
          <div class="flex items-center justify-between gap-1.5 pl-1 text-[11px] text-slate-400">
            <div class="flex min-w-0 items-center gap-1.5">
              <span class="truncate tabular-nums">{{ item.node.billDate || '-' }}</span>
              <span
                v-if="item.activeOutCount > 1"
                class="shrink-0 rounded bg-amber-50 px-1 py-0.5 text-[10px] leading-none font-medium text-amber-700"
              >
                {{ t('erpKit.trace.splitTag', { count: item.activeOutCount }) }}
              </span>
              <span
                v-if="item.activeInCount > 1"
                class="shrink-0 rounded bg-sky-50 px-1 py-0.5 text-[10px] leading-none font-medium text-sky-700"
              >
                {{ t('erpKit.trace.mergeTag') }}
              </span>
            </div>

            <div class="flex shrink-0 items-center gap-1.5">
              <span
                v-if="hasPositiveNumber(item.node.amountWithTax)"
                class="font-medium tabular-nums text-slate-600"
              >
                ¥{{ item.node.amountWithTax }}
              </span>
              <button
                v-if="item.hiddenBranchCount > 0"
                type="button"
                class="rounded bg-slate-100 px-1.5 py-0.5 text-[10px] font-medium text-slate-600 transition hover:bg-blue-100 hover:text-blue-700"
                :title="t('erpKit.trace.moreBranchesTitle', { count: item.hiddenBranchCount })"
                @mousedown.stop
                @click.stop="expandFromHiddenBranch(item.key)"
              >
                {{ t('erpKit.trace.moreBranches', { count: item.hiddenBranchCount }) }}
              </button>
            </div>
          </div>

          <!-- 右边缘脑图展开/折叠圆钮 -->
          <button
            v-if="item.treeChildKeys.length > 0"
            type="button"
            class="absolute top-1/2 -right-3 z-30 flex h-5 min-w-5 -translate-y-1/2 items-center justify-center rounded-full border px-1 text-[10px] font-bold shadow-xs transition"
            :class="
              item.collapsed
                ? 'border-blue-500 bg-blue-600 text-white hover:bg-blue-700'
                : 'border-slate-300 bg-white text-slate-500 hover:border-blue-400 hover:text-blue-600'
            "
            :title="
              item.collapsed
                ? t('erpKit.trace.expandDownstreamTitle', { count: item.hiddenDescendantCount })
                : t('erpKit.trace.collapseDownstreamTitle')
            "
            @mousedown.stop
            @click.stop="toggleCollapse(item.key)"
          >
            {{ item.collapsed ? `+${item.hiddenDescendantCount}` : '−' }}
          </button>
        </div>
      </div>

      <!-- 鼠标长驻留单据概览浮卡（按需加载） -->
      <transition name="el-fade-in-linear">
        <div
          v-if="dwellNode"
          ref="popoverRef"
          class="absolute z-40 w-[392px] max-w-[calc(100%-20px)] rounded-xl border border-slate-200 bg-white/98 p-3.5 text-xs shadow-xl backdrop-blur-xs select-text"
          :style="{ left: `${dwellPos.x}px`, top: `${dwellPos.y}px` }"
          @mouseenter="handlePopoverMouseEnter"
          @mouseleave="handlePopoverMouseLeave"
          @mousedown.stop
          @click.stop
        >
          <!-- 紧凑头部：类型 + 单号 + 复制 + 状态 + 打开详情 -->
          <div class="flex items-start justify-between gap-2 border-b border-slate-100 pb-2">
            <div class="min-w-0">
              <div class="flex flex-wrap items-center gap-1.5">
                <span
                  class="rounded px-1.5 py-0.5 text-[11px] leading-none font-medium"
                  :class="[
                    getDomainTheme(dwellNode.billType).badgeBg,
                    getDomainTheme(dwellNode.billType).badgeText,
                  ]"
                >
                  {{ dwellNode.billTypeName || dwellNode.billType }}
                </span>
                <span
                  v-if="dwellNode.isCenter"
                  class="rounded bg-blue-600 px-1.5 py-0.5 text-[10px] leading-none font-medium text-white"
                >
                  {{ t('erpKit.trace.currentTag') }}
                </span>
                <el-tag
                  v-if="getStatusBadge(dwellNode)"
                  size="small"
                  :type="getStatusBadge(dwellNode)!.tagType"
                  class="!h-[18px] !px-1.5 !text-[10px]"
                >
                  {{ getStatusBadge(dwellNode)!.label }}
                </el-tag>
                <span
                  v-if="getSubBadge(dwellNode)"
                  class="rounded border px-1.5 py-0.5 text-[10px] leading-none font-medium"
                  :class="getSubBadge(dwellNode)!.className"
                >
                  {{ getSubBadge(dwellNode)!.label }}
                </span>
              </div>
              <div class="mt-1.5 flex items-center gap-1.5">
                <span class="truncate font-mono text-sm font-bold text-slate-900">
                  {{ dwellNode.billNo || dwellNode.billId.slice(0, 8) }}
                </span>
                <button
                  type="button"
                  class="inline-flex shrink-0 items-center gap-0.5 rounded bg-slate-100 px-1.5 py-0.5 text-[10px] text-slate-600 transition hover:bg-blue-50 hover:text-blue-600"
                  @click="copyBillNo(dwellNode)"
                >
                  <el-icon :size="11">
                    <Check v-if="copiedKey === dwellNode.key" />
                    <CopyDocument v-else />
                  </el-icon>
                  {{ copiedKey === dwellNode.key ? t('erpKit.trace.copied') : t('erpKit.trace.copy') }}
                </button>
              </div>
            </div>

            <el-button
              v-if="canNavigateNode(dwellNode)"
              size="small"
              type="primary"
              plain
              :icon="TopRight"
              class="shrink-0 !px-2"
              @click="navigateToNode(dwellNode)"
            >
              {{ t('erpKit.trace.open') }}
            </el-button>
          </div>

          <!-- 单据核心概览属性 -->
          <div
            v-if="dwellOverviewFields.length > 0"
            class="mt-2 grid grid-cols-2 gap-x-3 gap-y-1.5 text-[11px]"
          >
            <div
              v-for="item in dwellOverviewFields"
              :key="item.label"
              class="flex min-w-0 items-center justify-between gap-2"
            >
              <span class="shrink-0 text-slate-400">{{ item.label }}</span>
              <span
                class="truncate text-right tabular-nums"
                :class="
                  item.muted
                    ? 'text-slate-400'
                    : item.emphasize
                      ? 'font-semibold text-slate-800'
                      : 'font-medium text-slate-700'
                "
                :title="item.value"
              >
                {{ item.value }}
              </span>
            </div>
          </div>

          <!-- 单据物料明细概览（按需懒加载，最多显示前 5 行） -->
          <div
            v-if="detailLoadingKey === dwellNode.key || (dwellDetail && dwellDetail.lineCount > 0)"
            class="mt-2.5 border-t border-slate-100 pt-2 text-[11px]"
          >
            <div class="mb-1.5 flex items-center justify-between">
              <span class="font-medium text-slate-500">{{ t('erpKit.trace.lineOverview') }}</span>
              <span v-if="dwellDetail && dwellDetail.lineCount > 0" class="text-[10px] text-slate-400 tabular-nums">
                {{ t('erpKit.trace.totalLines', { count: dwellDetail.lineCount }) }}
              </span>
            </div>

            <!-- 首次加载局部占位 -->
            <div v-if="detailLoadingKey === dwellNode.key" class="space-y-1.5 py-1">
              <div class="h-5 animate-pulse rounded bg-slate-100" />
              <div class="h-5 animate-pulse rounded bg-slate-100/80" />
            </div>

            <div v-else-if="dwellDetail?.lines?.length" class="space-y-1">
              <div
                v-for="line in dwellDetail.lines"
                :key="line.lineNo"
                class="flex items-center justify-between gap-2 rounded-md bg-slate-50/90 px-2 py-1"
              >
                <div class="min-w-0 flex-1">
                  <div class="truncate font-medium text-slate-700" :title="line.itemName">
                    {{ line.itemName }}
                  </div>
                  <div
                    v-if="line.itemCode || line.spec"
                    class="truncate text-[10px] text-slate-400"
                    :title="[line.itemCode, line.spec].filter(Boolean).join(' · ')"
                  >
                    {{ [line.itemCode, line.spec].filter(Boolean).join(' · ') }}
                  </div>
                </div>
                <div class="flex shrink-0 items-center gap-2.5 tabular-nums">
                  <span class="font-medium text-slate-700">
                    {{ line.qty }}{{ line.unitName ? ` ${line.unitName}` : '' }}
                  </span>
                  <span
                    v-if="dwellShowLineAmount && line.amount"
                    class="min-w-[54px] text-right font-medium text-slate-600"
                  >
                    ¥{{ line.amount }}
                  </span>
                </div>
              </div>

              <div
                v-if="dwellDetail.lineCount > dwellDetail.lines.length"
                class="pt-0.5 text-center text-[10px] text-slate-400"
              >
                {{ t('erpKit.trace.onlyFirstLines', { count: dwellDetail.lines.length }) }}
                <button
                  v-if="canNavigateNode(dwellNode)"
                  type="button"
                  class="text-blue-600 hover:underline"
                  @click="navigateToNode(dwellNode)"
                >
                  {{ t('erpKit.trace.openToViewAll') }}
                </button>
                <span v-else>{{ t('erpKit.trace.remainingLines', { count: dwellDetail.lineCount }) }}</span>
              </div>
            </div>
          </div>

          <div
            v-else-if="detailFailedKey === dwellNode.key"
            class="mt-2 border-t border-slate-100 pt-1.5 text-[11px] text-slate-400"
          >
            {{ t('erpKit.trace.detailUnavailable') }}
          </div>

          <!-- 备注（单行截断） -->
          <div
            v-if="dwellRemark"
            class="mt-2 truncate rounded bg-slate-50 px-2 py-1 text-[11px] text-slate-500"
            :title="dwellRemark"
          >
            <span class="text-slate-400">{{ t('erpKit.trace.remarkPrefix') }}</span>{{ dwellRemark }}
          </div>
        </div>
      </transition>

      <!-- 左下角简洁图例与交互提示 -->
      <div
        class="pointer-events-none absolute bottom-2.5 left-3 flex flex-wrap items-center gap-3 rounded-md border border-slate-200/80 bg-white/90 px-2.5 py-1 text-[11px] text-slate-500 backdrop-blur-xs"
      >
        <span class="flex items-center gap-1.5">
          <span class="inline-block h-0.5 w-4 bg-blue-500" />
          {{ t('erpKit.trace.legendActive') }}
        </span>
        <span class="flex items-center gap-1.5">
          <span class="inline-block h-0.5 w-4 border-t-2 border-dashed border-slate-400" />
          {{ t('erpKit.trace.legendTraceOnly') }}
        </span>
        <span class="hidden text-slate-400 sm:inline">
          {{ t('erpKit.trace.legendInteraction') }}
        </span>
      </div>
    </div>
  </div>
</template>

<style scoped>
.trace-mindmap-viewport {
  background-color: #f8fafc;
  background-image: radial-gradient(#cbd5e1 1px, transparent 1px);
  background-size: 20px 20px;
}

.trace-edge-flow-beam {
  stroke-dasharray: 8 14;
  animation: trace-flow-dash 1.1s linear infinite;
}

@keyframes trace-flow-dash {
  from {
    stroke-dashoffset: 44;
  }
  to {
    stroke-dashoffset: 0;
  }
}
</style>
