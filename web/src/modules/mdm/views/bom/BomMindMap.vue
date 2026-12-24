<script setup lang="ts">
import { computed, nextTick, onMounted, onUnmounted, reactive, ref, watch } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import {
  Close,
  CopyDocument,
  Delete,
  Edit,
  FullScreen,
  Plus,
  Refresh,
  Search,
  TopRight,
  ZoomIn,
  ZoomOut,
} from '@element-plus/icons-vue'
import { hasPerm } from '@/kernel/directives/perm'
import { useFieldPerm } from '@/erp-kit'
import {
  auditBom,
  BOM_DOC_STATUS_OPTIONS,
  BOM_ITEM_ROLE_OPTIONS,
  BOM_SUB_TYPE_OPTIONS,
  BOM_TYPE_OPTIONS,
  cloneBom,
  deleteBom,
  getBom,
  getItemBomMindMap,
  labelOf,
  listBomsByParent,
  listItems,
  listUnits,
  setDefaultBom,
  submitBom,
  unauditBom,
  unwrapList,
  updateBom,
  type BomMindMapBomBranch,
  type BomMindMapItemNode,
  type BomMindMapResp,
  type BomMindMapSubstituteNode,
  type MdmBom,
  type MdmBomItem,
  type MdmBomSubstitute,
  type MdmItem,
  type MdmUnit,
  getMdmOptions,
} from '../../api'

const props = withDefaults(
  defineProps<{
    itemId: string
    focusBomId?: string | null
    height?: string
    showToolbarAdd?: boolean
    items?: MdmItem[]
    units?: MdmUnit[]
  }>(),
  {
    focusBomId: null,
    height: '100%',
    showToolbarAdd: true,
    items: undefined,
    units: undefined,
  },
)

const emit = defineEmits<{
  (e: 'create-bom', parentItemId: string): void
  (e: 'edit-bom', bomId: string): void
  (e: 'compare-boms', bomIds: string[]): void
  (e: 'navigate-item', payload: { itemId: string; itemLabel?: string; bomId?: string }): void
  (e: 'changed'): void
}>()

const { canViewInvCost } = useFieldPerm()

const loading = ref(false)
const savingNode = ref(false)
const mindMap = ref<BomMindMapResp | null>(null)
const displayMode = ref<'TREE' | 'LR' | 'TB'>('TREE')
const layoutDirection = ref<'LR' | 'TB'>('LR')
const treeTableRef = ref<any>(null)
const treeDefaultExpandAll = ref(true)
const treeTableRenderKey = ref(0)
const isFullscreen = ref(false)
const onlyDefault = ref(false)
const showSubstitutes = ref(true)
const searchKeyword = ref('')
const selectedCompareIds = ref<string[]>([])

// 字典缓存（供节点内直接编辑/新增子件与替代料使用）
const localItems = ref<MdmItem[]>([])
const localUnits = ref<MdmUnit[]>([])
const allItems = computed(() => (props.items && props.items.length ? props.items : localItems.value))
const allUnits = computed(() => (props.units && props.units.length ? props.units : localUnits.value))
const itemMap = computed(() => {
  const m = new Map<string, MdmItem>()
  for (const it of allItems.value) m.set(it.id, it)
  return m
})
const childBomOptionsCache = reactive<Record<string, MdmBom[]>>({})

// 折叠控制
const collapsedNodeKeys = ref<Set<string>>(new Set())
const collapsedSubKeys = ref<Set<string>>(new Set())
// 动态切换子件子 BOM 映射：bomItemId -> childBomId
const childBomOverrides = reactive<Record<string, string>>({})

// ==================== 树形编辑弹窗状态 ====================

// 快速新增 / 编辑子件弹窗（树形视图支持新增与编辑）
const addItemDialogVisible = ref(false)
const addItemTargetBomId = ref('')
const addItemEditingId = ref<string | null>(null)
const addItemForm = reactive({
  childItemId: '',
  unitId: '',
  qty: '1',
  scrapRate: '0',
  positionNo: '',
  isKey: false,
  itemRole: 'required',
  optionGroup: '',
  childBomId: '' as string | null,
})

const addSubDialogVisible = ref(false)
const addSubTargetBomId = ref('')
const addSubTargetItemId = ref('')
const addSubTargetItemName = ref('')
const addSubForm = reactive({
  subItemId: '',
  conversionRate: '1',
  priority: 1,
  subType: 'replace',
  groupNo: '',
  status: 'active',
  remark: '',
})

// 克隆派生弹窗（支持顶层 BOM 克隆，也支持子件关联的子 BOM 派生定制并自动回绑）
const cloneVisible = ref(false)
const cloneLoading = ref(false)
const cloneSource = ref<{ id: string; bomCode: string; bomName: string; version: string; remark?: string } | null>(null)
const cloneBindTarget = ref<{
  parentBomId: string
  parentBomItemId: string
  childItemId: string
  childItemLabel: string
  usedByCount: number
} | null>(null)
const cloneNavigateAfter = ref(true)
const cloneForm = reactive({
  bomCode: '',
  bomName: '',
  bomType: 'customer',
  version: '',
  remark: '',
})

// 画布平移与缩放状态
const viewportRef = ref<HTMLElement | null>(null)
const scale = ref(1)
const panX = ref(40)
const panY = ref(40)
const dragging = ref(false)
let dragStartX = 0
let dragStartY = 0
let panStartX = 0
let panStartY = 0

// ==================== 基础数据与脑图加载 ====================

async function ensureDictsLoaded() {
  if (
    (!props.items?.length && localItems.value.length === 0) ||
    (!props.units?.length && localUnits.value.length === 0)
  ) {
    const opts = await getMdmOptions()
    if (!props.items?.length && localItems.value.length === 0) localItems.value = opts.items || []
    if (!props.units?.length && localUnits.value.length === 0) localUnits.value = opts.units || []
  }
}

async function ensureChildBomOptions(childItemId: string) {
  if (!childItemId || childBomOptionsCache[childItemId]) return
  try {
    const list = await listBomsByParent(childItemId)
    childBomOptionsCache[childItemId] = list.filter((b) => b.docStatus !== 'voided')
  } catch {
    childBomOptionsCache[childItemId] = []
  }
}

function serializeOverrides(): string | undefined {
  const entries = Object.entries(childBomOverrides).filter(([, v]) => !!v)
  if (!entries.length) return undefined
  return entries.map(([k, v]) => `${k}:${v}`).join(',')
}

async function loadMindMap(autoFit = false) {
  if (!props.itemId) {
    mindMap.value = null
    return
  }
  loading.value = true
  try {
    mindMap.value = await getItemBomMindMap(props.itemId, {
      bomId: props.focusBomId || undefined,
      maxDepth: 8,
      includeSubstitutes: true,
      childBomOverrides: serializeOverrides(),
    })
    const validIds = new Set((mindMap.value?.boms || []).map((b) => b.id))
    selectedCompareIds.value = selectedCompareIds.value.filter((id) => validIds.has(id))
    if (autoFit) {
      await nextTick()
      fitToView()
    }
  } finally {
    loading.value = false
  }
}

watch(
  () => [props.itemId, props.focusBomId],
  () => {
    for (const k of Object.keys(childBomOverrides)) delete childBomOverrides[k]
    collapsedNodeKeys.value = new Set()
    collapsedSubKeys.value = new Set()
    selectedCompareIds.value = []
    loadMindMap(displayMode.value !== 'TREE')
  },
  { immediate: true },
)

defineExpose({ reload: () => loadMindMap(false), fitToView })

function isEditableDocStatus(status?: string): boolean {
  return status === 'draft' || status === 'rejected'
}

// 记录各 BOM ID 的可编辑状态（草稿/驳回态且具备编辑权限）
const editableBomMap = computed(() => {
  const m = new Map<string, boolean>()
  const canEditPerm = hasPerm('mdm:bom:edit')
  for (const b of mindMap.value?.boms || []) {
    m.set(b.id, canEditPerm && isEditableDocStatus(b.docStatus))
  }
  return m
})

function isBomEditable(bomId?: string): boolean {
  if (!bomId) return false
  return !!editableBomMap.value.get(bomId)
}

function isSubBomEditable(it: BomMindMapItemNode): boolean {
  return hasPerm('mdm:bom:edit') && isEditableDocStatus(it.activeChildBomDocStatus)
}

// ==================== 双方向树布局引擎（LR 左右 / TB 上下） ====================

type LayoutNodeKind = 'root' | 'bom' | 'item' | 'sub'

interface LayoutNode {
  key: string
  kind: LayoutNodeKind
  x: number
  y: number
  w: number
  h: number
  matched: boolean
  rootData?: BomMindMapResp
  bomData?: BomMindMapBomBranch
  itemData?: BomMindMapItemNode
  subData?: BomMindMapSubstituteNode
  parentBomId?: string
  parentBomItemId?: string
  hasChildren: boolean
  isCollapsed: boolean
  subCount: number
  isSubCollapsed: boolean
}

interface LayoutEdge {
  id: string
  path: string
  kind: 'bom' | 'item' | 'sub'
  highlighted: boolean
  label?: string
  labelX?: number
  labelY?: number
}

interface RawTreeNode {
  key: string
  kind: LayoutNodeKind
  w: number
  h: number
  matched: boolean
  rootData?: BomMindMapResp
  bomData?: BomMindMapBomBranch
  itemData?: BomMindMapItemNode
  subData?: BomMindMapSubstituteNode
  parentBomId?: string
  parentBomItemId?: string
  hasChildren: boolean
  isCollapsed: boolean
  subCount: number
  isSubCollapsed: boolean
  edgeLabel?: string
  children: RawTreeNode[]
  subtreeSpan: number
}

const LR_H_GAP = 68
const LR_V_GAP = 16
const TB_H_GAP = 20
const TB_V_GAP = 64
const CANVAS_PAD = 48

function keywordMatches(text: string): boolean {
  const kw = searchKeyword.value.trim().toLowerCase()
  if (!kw) return false
  return text.toLowerCase().includes(kw)
}

function estimateBomSize(b: BomMindMapBomBranch): { w: number; h: number } {
  let h = 92
  if (canViewInvCost.value) h += 20
  if (b.customAttrs && Object.keys(b.customAttrs).length > 0) h += 24
  if (b.sourceBomCode) h += 18
  return { w: 280, h }
}

function estimateItemSize(it: BomMindMapItemNode): { w: number; h: number } {
  let h = 88
  if (it.availableChildBoms && it.availableChildBoms.length > 0) h += 46
  if (it.optionGroup || it.positionNo || it.cycleDetected) h += 18
  if ((it.substitutes?.length || 0) > 0 || it.level > 1) h += 22
  return { w: 268, h }
}

function estimateSubSize(): { w: number; h: number } {
  return { w: 236, h: 72 }
}

function buildItemRawNode(
  it: BomMindMapItemNode,
  parentBomId: string,
  pathKey: string,
): RawTreeNode {
  const key = `${pathKey}/item:${it.id}`
  const isCollapsed = collapsedNodeKeys.value.has(key)
  const subs = it.substitutes || []
  const isSubCollapsed = collapsedSubKeys.value.has(key)
  const rawChildren: RawTreeNode[] = []

  if (!isCollapsed) {
    if (showSubstitutes.value && !isSubCollapsed && subs.length > 0) {
      for (const s of subs) {
        const subKey = `${key}/sub:${s.id}`
        const subSz = estimateSubSize()
        rawChildren.push({
          key: subKey,
          kind: 'sub',
          w: subSz.w,
          h: subSz.h,
          matched: keywordMatches(`${s.subItemCode} ${s.subItemName} ${s.subSpec} ${s.groupNo}`),
          subData: s,
          parentBomId: it.bomId,
          parentBomItemId: it.id,
          hasChildren: false,
          isCollapsed: false,
          subCount: 0,
          isSubCollapsed: false,
          edgeLabel: `替代 P${s.priority}`,
          children: [],
          subtreeSpan: 0,
        })
      }
    }
    if (it.children && it.children.length > 0) {
      for (const ch of it.children) {
        rawChildren.push(buildItemRawNode(ch, parentBomId, key))
      }
    }
  }

  const sz = estimateItemSize(it)
  return {
    key,
    kind: 'item',
    w: sz.w,
    h: sz.h,
    matched: keywordMatches(`${it.itemCode} ${it.itemName} ${it.spec} ${it.optionGroup} ${it.positionNo}`),
    itemData: it,
    parentBomId: it.bomId,
    hasChildren: (it.children?.length || 0) > 0,
    isCollapsed,
    subCount: subs.length,
    isSubCollapsed,
    children: rawChildren,
    subtreeSpan: 0,
  }
}

const layoutResult = computed(() => {
  const data = mindMap.value
  if (!data) {
    return { nodes: [] as LayoutNode[], edges: [] as LayoutEdge[], width: 800, height: 480 }
  }

  const visibleBoms = (data.boms || []).filter((b) => !onlyDefault.value || b.isDefault)
  const bomRawNodes: RawTreeNode[] = visibleBoms.map((b) => {
    const key = `bom:${b.id}`
    const isCollapsed = collapsedNodeKeys.value.has(key)
    const children: RawTreeNode[] = isCollapsed
      ? []
      : (b.children || []).map((ch) => buildItemRawNode(ch, b.id, key))
    const attrText = b.customAttrs
      ? Object.entries(b.customAttrs)
          .map(([k, v]) => `${k}:${v}`)
          .join(' ')
      : ''
    const sz = estimateBomSize(b)
    return {
      key,
      kind: 'bom',
      w: sz.w,
      h: sz.h,
      matched: keywordMatches(`${b.bomCode} ${b.bomName} ${b.version} ${attrText}`),
      bomData: b,
      parentBomId: b.id,
      hasChildren: (b.children?.length || 0) > 0,
      isCollapsed,
      subCount: b.substituteCount || 0,
      isSubCollapsed: false,
      children,
      subtreeSpan: 0,
    }
  })

  const rootRaw: RawTreeNode = {
    key: `root:${data.itemId}`,
    kind: 'root',
    w: 244,
    h: 118,
    matched: keywordMatches(`${data.itemCode} ${data.itemName} ${data.spec}`),
    rootData: data,
    hasChildren: bomRawNodes.length > 0,
    isCollapsed: false,
    subCount: 0,
    isSubCollapsed: false,
    children: bomRawNodes,
    subtreeSpan: 0,
  }

  const nodes: LayoutNode[] = []
  const edges: LayoutEdge[] = []
  let maxX = 0
  let maxY = 0

  if (layoutDirection.value === 'LR') {
    // ===== 左右布局 =====
    function measureLR(node: RawTreeNode): number {
      if (node.children.length === 0) {
        node.subtreeSpan = node.h
        return node.subtreeSpan
      }
      let total = 0
      for (let i = 0; i < node.children.length; i++) {
        total += measureLR(node.children[i])
        if (i > 0) total += LR_V_GAP
      }
      node.subtreeSpan = Math.max(node.h, total)
      return node.subtreeSpan
    }
    measureLR(rootRaw)

    function placeLR(node: RawTreeNode, x: number, topY: number) {
      const y = topY + (node.subtreeSpan - node.h) / 2
      nodes.push({
        key: node.key,
        kind: node.kind,
        x,
        y,
        w: node.w,
        h: node.h,
        matched: node.matched,
        rootData: node.rootData,
        bomData: node.bomData,
        itemData: node.itemData,
        subData: node.subData,
        parentBomId: node.parentBomId,
        parentBomItemId: node.parentBomItemId,
        hasChildren: node.hasChildren,
        isCollapsed: node.isCollapsed,
        subCount: node.subCount,
        isSubCollapsed: node.isSubCollapsed,
      })
      maxX = Math.max(maxX, x + node.w)
      maxY = Math.max(maxY, y + node.h)

      if (node.children.length === 0) return

      let childrenTotal = 0
      for (let i = 0; i < node.children.length; i++) {
        childrenTotal += node.children[i].subtreeSpan
        if (i > 0) childrenTotal += LR_V_GAP
      }
      let curY = topY + (node.subtreeSpan - childrenTotal) / 2
      const childX = x + node.w + LR_H_GAP
      const srcX = x + node.w
      const srcY = y + node.h / 2

      for (const ch of node.children) {
        const dstY = curY + (ch.subtreeSpan - ch.h) / 2 + ch.h / 2
        const dstX = childX
        const midX = (srcX + dstX) / 2
        edges.push({
          id: `${node.key}->${ch.key}`,
          path: `M ${srcX} ${srcY} C ${midX} ${srcY}, ${midX} ${dstY}, ${dstX} ${dstY}`,
          kind: ch.kind === 'sub' ? 'sub' : ch.kind === 'bom' ? 'bom' : 'item',
          highlighted: ch.matched || (ch.kind === 'bom' && !!ch.bomData?.isDefault),
          label: ch.edgeLabel,
          labelX: midX,
          labelY: (srcY + dstY) / 2 - 6,
        })
        placeLR(ch, childX, curY)
        curY += ch.subtreeSpan + LR_V_GAP
      }
    }
    placeLR(rootRaw, CANVAS_PAD, CANVAS_PAD)
  } else {
    // ===== 上下布局 =====
    function measureTB(node: RawTreeNode): number {
      if (node.children.length === 0) {
        node.subtreeSpan = node.w
        return node.subtreeSpan
      }
      let total = 0
      for (let i = 0; i < node.children.length; i++) {
        total += measureTB(node.children[i])
        if (i > 0) total += TB_H_GAP
      }
      node.subtreeSpan = Math.max(node.w, total)
      return node.subtreeSpan
    }
    measureTB(rootRaw)

    function placeTB(node: RawTreeNode, leftX: number, y: number) {
      const x = leftX + (node.subtreeSpan - node.w) / 2
      nodes.push({
        key: node.key,
        kind: node.kind,
        x,
        y,
        w: node.w,
        h: node.h,
        matched: node.matched,
        rootData: node.rootData,
        bomData: node.bomData,
        itemData: node.itemData,
        subData: node.subData,
        parentBomId: node.parentBomId,
        parentBomItemId: node.parentBomItemId,
        hasChildren: node.hasChildren,
        isCollapsed: node.isCollapsed,
        subCount: node.subCount,
        isSubCollapsed: node.isSubCollapsed,
      })
      maxX = Math.max(maxX, x + node.w)
      maxY = Math.max(maxY, y + node.h)

      if (node.children.length === 0) return

      let childrenTotal = 0
      for (let i = 0; i < node.children.length; i++) {
        childrenTotal += node.children[i].subtreeSpan
        if (i > 0) childrenTotal += TB_H_GAP
      }
      let curX = leftX + (node.subtreeSpan - childrenTotal) / 2
      const childY = y + node.h + TB_V_GAP
      const srcX = x + node.w / 2
      const srcY = y + node.h

      for (const ch of node.children) {
        const dstX = curX + (ch.subtreeSpan - ch.w) / 2 + ch.w / 2
        const dstY = childY
        const midY = (srcY + dstY) / 2
        edges.push({
          id: `${node.key}->${ch.key}`,
          path: `M ${srcX} ${srcY} C ${srcX} ${midY}, ${dstX} ${midY}, ${dstX} ${dstY}`,
          kind: ch.kind === 'sub' ? 'sub' : ch.kind === 'bom' ? 'bom' : 'item',
          highlighted: ch.matched || (ch.kind === 'bom' && !!ch.bomData?.isDefault),
          label: ch.edgeLabel,
          labelX: (srcX + dstX) / 2,
          labelY: midY - 6,
        })
        placeTB(ch, curX, childY)
        curX += ch.subtreeSpan + TB_H_GAP
      }
    }
    placeTB(rootRaw, CANVAS_PAD, CANVAS_PAD)
  }

  return {
    nodes,
    edges,
    width: Math.max(maxX + CANVAS_PAD, 720),
    height: Math.max(maxY + CANVAS_PAD, 420),
  }
})

// ==================== 树形结构表格数据 ====================

interface BomTreeRow {
  rowKey: string
  kind: 'bom' | 'item' | 'sub'
  level: number
  code: string
  name: string
  spec: string
  matched: boolean
  bomData?: BomMindMapBomBranch
  itemData?: BomMindMapItemNode
  subData?: BomMindMapSubstituteNode
  parentBomId?: string
  parentBomItemId?: string
  children?: BomTreeRow[]
}

function buildItemTreeRow(it: BomMindMapItemNode, pathKey: string): BomTreeRow {
  const rowKey = `${pathKey}/item:${it.id}`
  const children: BomTreeRow[] = []

  if (showSubstitutes.value && it.substitutes && it.substitutes.length > 0) {
    for (const s of it.substitutes) {
      children.push({
        rowKey: `${rowKey}/sub:${s.id}`,
        kind: 'sub',
        level: it.level,
        code: s.subItemCode,
        name: s.subItemName,
        spec: s.subSpec || '',
        matched: keywordMatches(`${s.subItemCode} ${s.subItemName} ${s.subSpec} ${s.groupNo}`),
        subData: s,
        parentBomId: it.bomId,
        parentBomItemId: it.id,
      })
    }
  }

  if (it.children && it.children.length > 0) {
    for (const ch of it.children) {
      children.push(buildItemTreeRow(ch, rowKey))
    }
  }

  return {
    rowKey,
    kind: 'item',
    level: it.level,
    code: it.itemCode,
    name: it.itemName,
    spec: it.spec || '',
    matched: keywordMatches(`${it.itemCode} ${it.itemName} ${it.spec} ${it.optionGroup} ${it.positionNo}`),
    itemData: it,
    parentBomId: it.bomId,
    children: children.length > 0 ? children : undefined,
  }
}

const treeTableRows = computed<BomTreeRow[]>(() => {
  const data = mindMap.value
  if (!data) return []
  const visibleBoms = onlyDefault.value
    ? data.boms.filter((b) => b.isDefault || b.id === data.defaultBomId)
    : data.boms

  return visibleBoms.map((b) => {
    const bomKey = `bom:${b.id}`
    const children = (b.children || []).map((it) => buildItemTreeRow(it, bomKey))
    return {
      rowKey: bomKey,
      kind: 'bom',
      level: 0,
      code: b.bomCode,
      name: b.bomName,
      spec: b.version,
      matched: keywordMatches(`${b.bomCode} ${b.bomName} ${b.version} ${Object.values(b.customAttrs || {}).join(' ')}`),
      bomData: b,
      children: children.length > 0 ? children : undefined,
    }
  })
})

function treeRowClassName({ row }: { row: BomTreeRow }): string {
  const classes: string[] = []
  if (row.kind === 'bom') classes.push('!bg-blue-50/40')
  else if (row.kind === 'sub') classes.push('!bg-amber-50/40')
  if (row.matched) classes.push('!bg-yellow-50')
  return classes.join(' ')
}

// ==================== 布局切换 / 全屏 / 画布交互 ====================

function setDisplayMode(mode: 'LR' | 'TB' | 'TREE') {
  if (displayMode.value === mode) return
  displayMode.value = mode
  if (mode === 'LR' || mode === 'TB') {
    layoutDirection.value = mode
    nextTick(() => fitToView())
  }
}

function toggleFullscreen() {
  isFullscreen.value = !isFullscreen.value
  if (displayMode.value !== 'TREE') {
    nextTick(() => fitToView())
  }
}

function fitToView() {
  const el = viewportRef.value
  if (!el) return
  const vw = el.clientWidth || 900
  const vh = el.clientHeight || 560
  const cw = layoutResult.value.width
  const ch = layoutResult.value.height
  const nextScale = Math.min(1, Math.max(0.38, Math.min((vw - 32) / cw, (vh - 32) / ch)))
  scale.value = Number(nextScale.toFixed(2))
  panX.value = Math.max(16, Math.round((vw - cw * scale.value) / 2))
  panY.value = Math.max(16, Math.round((vh - ch * scale.value) / 2))
}

function zoomBy(delta: number) {
  scale.value = Number(Math.min(1.8, Math.max(0.35, scale.value + delta)).toFixed(2))
}

function resetZoom() {
  scale.value = 1
  panX.value = 24
  panY.value = 24
}

function onWheel(e: WheelEvent) {
  e.preventDefault()
  zoomBy(e.deltaY < 0 ? 0.08 : -0.08)
}

function onCanvasMouseDown(e: MouseEvent) {
  if (e.button !== 0) return
  dragging.value = true
  dragStartX = e.clientX
  dragStartY = e.clientY
  panStartX = panX.value
  panStartY = panY.value
}

function onWindowMouseMove(e: MouseEvent) {
  if (!dragging.value) return
  panX.value = panStartX + (e.clientX - dragStartX)
  panY.value = panStartY + (e.clientY - dragStartY)
}

function onWindowMouseUp() {
  dragging.value = false
}

function onWindowKeyDown(e: KeyboardEvent) {
  if (e.key === 'Escape' && isFullscreen.value) {
    isFullscreen.value = false
    nextTick(() => fitToView())
  }
}

onMounted(() => {
  window.addEventListener('mousemove', onWindowMouseMove)
  window.addEventListener('mouseup', onWindowMouseUp)
  window.addEventListener('keydown', onWindowKeyDown)
})

onUnmounted(() => {
  window.removeEventListener('mousemove', onWindowMouseMove)
  window.removeEventListener('mouseup', onWindowMouseUp)
  window.removeEventListener('keydown', onWindowKeyDown)
})

// ==================== 节点内直接增 / 删 / 改 ====================

function buildUpdatePayloadFromDetail(detail: MdmBom): Partial<MdmBom> {
  return {
    bomCode: detail.bomCode,
    parentItemId: detail.parentItemId,
    bomName: detail.bomName,
    bomType: detail.bomType,
    version: detail.version,
    isDefault: detail.isDefault,
    baseQty: String(detail.baseQty ?? '1'),
    effectiveFrom: detail.effectiveFrom || null,
    effectiveTo: detail.effectiveTo || null,
    coverFileId: detail.coverFileId || null,
    sourceBomId: detail.sourceBomId || null,
    customAttrs: detail.customAttrs || {},
    remark: detail.remark || '',
    items: (detail.items || []).map((it, idx) => ({
      lineNo: idx + 1,
      childItemId: it.childItemId,
      unitId: it.unitId,
      qty: String(it.qty),
      scrapRate: String(it.scrapRate ?? '0'),
      positionNo: it.positionNo || '',
      isKey: !!it.isKey,
      itemRole: it.itemRole || 'required',
      optionGroup: it.optionGroup || '',
      sort: idx,
      issueWhId: it.issueWhId || null,
      childBomId: it.childBomId || null,
      remark: it.remark || '',
      substitutes: (it.substitutes || []).map((s, sIdx) => ({
        subItemId: s.subItemId,
        conversionRate: String(s.conversionRate ?? '1'),
        priority: s.priority || sIdx + 1,
        subType: s.subType || 'replace',
        groupNo: s.groupNo || '',
        status: s.status || 'active',
        remark: s.remark || '',
      })),
    })),
    images: (detail.images || []).map((img, idx) => ({
      fileId: img.fileId,
      tag: img.tag || 'assembly',
      caption: img.caption || '',
      version: img.version || detail.version,
      isCover: !!img.isCover,
      sort: idx,
    })),
  }
}

async function mutateBomAndReload(bomId: string, mutator: (detail: MdmBom) => void, successMsg: string) {
  savingNode.value = true
  try {
    const detail = await getBom(bomId)
    mutator(detail)
    await updateBom(bomId, buildUpdatePayloadFromDetail(detail))
    ElMessage.success(successMsg)
    await loadMindMap(false)
    emit('changed')
  } finally {
    savingNode.value = false
  }
}

async function deleteItemNode(it: BomMindMapItemNode) {
  if (!isBomEditable(it.bomId)) return
  await ElMessageBox.confirm(`确认从当前 BOM 移除子件「${it.itemCode} - ${it.itemName}」？`, '删除子件节点', {
    type: 'warning',
  })
  await mutateBomAndReload(
    it.bomId,
    (detail) => {
      detail.items = (detail.items || []).filter((row) => row.id !== it.id)
    },
    '子件节点已删除',
  )
}

// 3. 在 BOM 节点下新增 / 编辑子件弹窗
async function openAddItemDialog(bomId: string) {
  if (!isBomEditable(bomId)) return
  await ensureDictsLoaded()
  addItemTargetBomId.value = bomId
  addItemEditingId.value = null
  Object.assign(addItemForm, {
    childItemId: '',
    unitId: '',
    qty: '1',
    scrapRate: '0',
    positionNo: '',
    isKey: false,
    itemRole: 'required',
    optionGroup: '',
    childBomId: null,
  })
  addItemDialogVisible.value = true
}

async function openEditItemDialog(it: BomMindMapItemNode) {
  if (!isBomEditable(it.bomId)) return
  await ensureDictsLoaded()
  await ensureChildBomOptions(it.childItemId)
  addItemTargetBomId.value = it.bomId
  addItemEditingId.value = it.id
  Object.assign(addItemForm, {
    childItemId: it.childItemId,
    unitId: it.unitId,
    qty: String(it.qty),
    scrapRate: String(it.scrapRate ?? '0'),
    positionNo: it.positionNo || '',
    isKey: !!it.isKey,
    itemRole: it.itemRole || 'required',
    optionGroup: it.optionGroup || '',
    childBomId: it.childBomId || null,
  })
  addItemDialogVisible.value = true
}

async function onAddItemChildChange(childId: string) {
  const found = itemMap.value.get(childId)
  if (found) {
    addItemForm.unitId = found.baseUnitId
    addItemForm.childBomId = null
    await ensureChildBomOptions(childId)
  }
}

async function confirmAddItemNode() {
  if (!addItemForm.childItemId) {
    ElMessage.warning('请选择子件物料')
    return
  }
  const editingId = addItemEditingId.value
  await mutateBomAndReload(
    addItemTargetBomId.value,
    (detail) => {
      if (!detail.items) detail.items = []
      if (editingId) {
        const target = detail.items.find((row) => row.id === editingId)
        if (!target) return
        target.childItemId = addItemForm.childItemId
        target.unitId = addItemForm.unitId
        target.qty = addItemForm.qty || '1'
        target.scrapRate = addItemForm.scrapRate || '0'
        target.positionNo = addItemForm.positionNo.trim()
        target.isKey = !!addItemForm.isKey
        target.itemRole = addItemForm.itemRole || 'required'
        target.optionGroup = addItemForm.optionGroup.trim()
        target.childBomId = addItemForm.childBomId || null
      } else {
        const newLine: MdmBomItem = {
          lineNo: detail.items.length + 1,
          childItemId: addItemForm.childItemId,
          unitId: addItemForm.unitId,
          qty: addItemForm.qty || '1',
          scrapRate: addItemForm.scrapRate || '0',
          positionNo: addItemForm.positionNo.trim(),
          isKey: !!addItemForm.isKey,
          itemRole: addItemForm.itemRole || 'required',
          optionGroup: addItemForm.optionGroup.trim(),
          sort: detail.items.length,
          childBomId: addItemForm.childBomId || null,
          substitutes: [],
        }
        detail.items.push(newLine)
      }
    },
    editingId ? '子件节点已更新' : '已新增子件节点',
  )
  addItemDialogVisible.value = false
  addItemEditingId.value = null
}

// 4. 替代料新增 / 删除
async function deleteSubNode(bomId: string, bomItemId: string, sub: BomMindMapSubstituteNode) {
  if (!isBomEditable(bomId)) return
  await ElMessageBox.confirm(`确认移除替代料「${sub.subItemCode} - ${sub.subItemName}」？`, '删除替代料', {
    type: 'warning',
  })
  await mutateBomAndReload(
    bomId,
    (detail) => {
      const itemRow = (detail.items || []).find((i) => i.id === bomItemId)
      if (!itemRow) return
      itemRow.substitutes = (itemRow.substitutes || []).filter((s) => s.id !== sub.id)
    },
    '替代料已移除',
  )
}

async function openAddSubDialog(it: BomMindMapItemNode) {
  if (!isBomEditable(it.bomId)) return
  await ensureDictsLoaded()
  addSubTargetBomId.value = it.bomId
  addSubTargetItemId.value = it.id
  addSubTargetItemName.value = `${it.itemCode} - ${it.itemName}`
  Object.assign(addSubForm, {
    subItemId: '',
    conversionRate: '1',
    priority: (it.substitutes?.length || 0) + 1,
    subType: 'replace',
    groupNo: '',
    status: 'active',
    remark: '',
  })
  addSubDialogVisible.value = true
}

async function confirmAddSubNode() {
  if (!addSubForm.subItemId) {
    ElMessage.warning('请选择替代物料')
    return
  }
  await mutateBomAndReload(
    addSubTargetBomId.value,
    (detail) => {
      const itemRow = (detail.items || []).find((i) => i.id === addSubTargetItemId.value)
      if (!itemRow) return
      if (!itemRow.substitutes) itemRow.substitutes = []
      const newSub: MdmBomSubstitute = {
        subItemId: addSubForm.subItemId,
        conversionRate: addSubForm.conversionRate || '1',
        priority: addSubForm.priority || itemRow.substitutes.length + 1,
        subType: addSubForm.subType || 'replace',
        groupNo: addSubForm.groupNo.trim(),
        status: addSubForm.status || 'active',
        remark: addSubForm.remark.trim(),
      }
      itemRow.substitutes.push(newSub)
    },
    '已新增替代料节点',
  )
  addSubDialogVisible.value = false
}

// ==================== BOM 状态流转与折叠操作 ====================

function toggleCollapse(key: string) {
  const next = new Set(collapsedNodeKeys.value)
  if (next.has(key)) next.delete(key)
  else next.add(key)
  collapsedNodeKeys.value = next
}

function toggleSubCollapse(key: string) {
  const next = new Set(collapsedSubKeys.value)
  if (next.has(key)) next.delete(key)
  else next.add(key)
  collapsedSubKeys.value = next
}

function expandAll() {
  collapsedNodeKeys.value = new Set()
  collapsedSubKeys.value = new Set()
  if (displayMode.value === 'TREE') {
    treeDefaultExpandAll.value = true
    treeTableRenderKey.value += 1
  } else {
    nextTick(() => fitToView())
  }
}

function collapseToBoms() {
  const next = new Set<string>()
  for (const b of mindMap.value?.boms || []) {
    next.add(`bom:${b.id}`)
  }
  collapsedNodeKeys.value = next
  if (displayMode.value === 'TREE') {
    treeDefaultExpandAll.value = false
    treeTableRenderKey.value += 1
  } else {
    nextTick(() => fitToView())
  }
}

function toggleCompare(bomId: string) {
  const idx = selectedCompareIds.value.indexOf(bomId)
  if (idx >= 0) {
    selectedCompareIds.value.splice(idx, 1)
  } else {
    if (selectedCompareIds.value.length >= 4) {
      ElMessage.warning('最多同时选择 4 个 BOM 对比')
      return
    }
    selectedCompareIds.value.push(bomId)
  }
}

async function onSwitchChildBom(itemNode: BomMindMapItemNode, nextBomId: string) {
  childBomOverrides[itemNode.id] = nextBomId
  await loadMindMap(false)
}

async function handleSubmitBom(b: BomMindMapBomBranch) {
  await submitBom(b.id)
  ElMessage.success('已提交审核')
  await loadMindMap(false)
  emit('changed')
}

async function handleAudit(b: BomMindMapBomBranch) {
  await ElMessageBox.confirm(`确认审核通过 BOM「${b.bomName} (${b.version})」？`, '审核确认', {
    type: 'warning',
  })
  await auditBom(b.id)
  ElMessage.success('审核通过')
  await loadMindMap(false)
  emit('changed')
}

async function handleUnaudit(b: BomMindMapBomBranch) {
  await ElMessageBox.confirm(`确认反审核 BOM「${b.bomName} (${b.version})」以解锁编辑？`, '反审核确认', {
    type: 'warning',
  })
  await unauditBom(b.id)
  ElMessage.success('已反审核回草稿，可直接编辑节点')
  await loadMindMap(false)
  emit('changed')
}

async function handleSetDefault(b: BomMindMapBomBranch) {
  await setDefaultBom(b.id)
  ElMessage.success(`已将「${b.bomName} (${b.version})」设为默认 BOM`)
  await loadMindMap(false)
  emit('changed')
}

async function handleDeleteBom(b: BomMindMapBomBranch) {
  await ElMessageBox.confirm(`确认删除 BOM「${b.bomName} (${b.version})」？`, '删除确认', {
    type: 'warning',
  })
  await deleteBom(b.id)
  ElMessage.success('BOM 已删除')
  await loadMindMap(false)
  emit('changed')
}

function openCloneDialog(b: BomMindMapBomBranch) {
  cloneSource.value = {
    id: b.id,
    bomCode: b.bomCode,
    bomName: b.bomName,
    version: b.version,
    remark: b.remark,
  }
  cloneBindTarget.value = null
  const suffix = new Date().toISOString().slice(11, 19).replace(/:/g, '').slice(-4)
  Object.assign(cloneForm, {
    bomCode: `${b.bomCode}-C${suffix}`,
    bomName: `${b.bomName} (定制)`,
    bomType: 'customer',
    version: `${b.version}-C`,
    remark: b.remark || '',
  })
  cloneVisible.value = true
}

function openCloneChildBomDialog(it: BomMindMapItemNode) {
  if (!it.activeChildBomId || !isBomEditable(it.bomId)) return
  const matchedSub = (it.availableChildBoms || []).find((cb) => cb.id === it.activeChildBomId)
  const srcCode = matchedSub?.bomCode || it.activeChildBomCode || it.itemCode
  const srcName = matchedSub?.bomName || it.activeChildBomName || it.itemName
  const srcVer = matchedSub?.version || it.activeChildBomVersion || 'V1.0'
  cloneSource.value = {
    id: it.activeChildBomId,
    bomCode: srcCode,
    bomName: srcName,
    version: srcVer,
  }
  cloneBindTarget.value = {
    parentBomId: it.bomId,
    parentBomItemId: it.id,
    childItemId: it.childItemId,
    childItemLabel: `${it.itemCode} - ${it.itemName}`,
    usedByCount: it.activeChildBomUsedByCount ?? matchedSub?.usedByCount ?? 0,
  }
  cloneNavigateAfter.value = true
  const suffix = new Date().toISOString().slice(11, 19).replace(/:/g, '').slice(-4)
  Object.assign(cloneForm, {
    bomCode: `${srcCode}-C${suffix}`,
    bomName: `${srcName} (定制)`,
    bomType: 'customer',
    version: `${srcVer}-C`,
    remark: `由主 BOM 派生定制（源子 BOM：${srcCode} ${srcVer}）`,
  })
  cloneVisible.value = true
}

function navigateToChildBomMindMap(it: BomMindMapItemNode) {
  if (!it.childItemId) return
  emit('navigate-item', {
    itemId: it.childItemId,
    itemLabel: `${it.itemCode} - ${it.itemName}`,
    bomId: it.activeChildBomId || undefined,
  })
}

function navigateToOwnerBom(it: BomMindMapItemNode) {
  if (it.ownerParentItemId) {
    const ownerItem = itemMap.value.get(it.ownerParentItemId)
    const label = ownerItem
      ? `${ownerItem.itemCode} - ${ownerItem.itemName}`
      : [it.ownerBomCode, it.ownerBomName].filter(Boolean).join(' · ')
    emit('navigate-item', {
      itemId: it.ownerParentItemId,
      itemLabel: label,
      bomId: it.bomId,
    })
    return
  }
  emit('edit-bom', it.bomId)
}

async function confirmClone() {
  if (!cloneSource.value) return
  if (!cloneForm.bomCode.trim() || !cloneForm.bomName.trim()) {
    ElMessage.warning('请填写新 BOM 编码与名称')
    return
  }
  cloneLoading.value = true
  try {
    const created = await cloneBom(cloneSource.value.id, {
      bomCode: cloneForm.bomCode.trim(),
      bomName: cloneForm.bomName.trim(),
      bomType: cloneForm.bomType,
      version: cloneForm.version.trim() || 'V1.0',
      remark: cloneForm.remark.trim(),
    })

    const bind = cloneBindTarget.value
    if (bind && created?.id) {
      const detail = await getBom(bind.parentBomId)
      const targetRow = (detail.items || []).find((row) => row.id === bind.parentBomItemId)
      if (targetRow) {
        targetRow.childBomId = created.id
        await updateBom(bind.parentBomId, buildUpdatePayloadFromDetail(detail))
      }
      delete childBomOverrides[bind.parentBomItemId]
      delete childBomOptionsCache[bind.childItemId]
      cloneVisible.value = false
      ElMessage.success('已派生专属子 BOM（草稿态）并绑定到当前主 BOM 行')
      emit('changed')
      if (cloneNavigateAfter.value) {
        emit('navigate-item', {
          itemId: bind.childItemId,
          itemLabel: bind.childItemLabel,
          bomId: created.id,
        })
      } else {
        await loadMindMap(false)
      }
    } else {
      cloneVisible.value = false
      ElMessage.success('已克隆派生新 BOM（草稿态），可直接在脑图上编辑节点')
      await loadMindMap(false)
      emit('changed')
    }
  } finally {
    cloneLoading.value = false
  }
}

// ==================== 展示格式化 ====================

function bomTypeTag(type: string) {
  return (BOM_TYPE_OPTIONS.find((o) => o.value === type)?.tagType || 'info') as
    | 'primary'
    | 'success'
    | 'warning'
    | 'info'
    | 'danger'
}

function docStatusTag(status: string) {
  return (BOM_DOC_STATUS_OPTIONS.find((o) => o.value === status)?.tagType || 'info') as
    | 'primary'
    | 'success'
    | 'warning'
    | 'info'
    | 'danger'
}

function itemRoleTag(role: string) {
  return (BOM_ITEM_ROLE_OPTIONS.find((o) => o.value === role)?.tagType || 'info') as
    | 'primary'
    | 'success'
    | 'warning'
    | 'info'
    | 'danger'
}

function fmtMoney(v?: string | number | null): string {
  if (v === null || v === undefined || v === '') return '-'
  const n = Number(v)
  return Number.isNaN(n) ? String(v) : n.toFixed(2)
}

function fmtNum(v?: string | number | null): string {
  if (v === null || v === undefined || v === '') return '-'
  const n = Number(v)
  return Number.isNaN(n) ? String(v) : Number(n.toFixed(4)).toString()
}
</script>

<template>
  <Teleport to="body" :disabled="!isFullscreen">
    <div
      class="flex flex-col overflow-hidden bg-slate-50"
      :class="
        isFullscreen
          ? 'fixed inset-0 z-[2500] h-screen w-screen'
          : 'rounded-lg border border-gray-200'
      "
      :style="isFullscreen ? undefined : { height }"
    >
      <!-- 顶部脑图控制栏 -->
      <div class="flex flex-wrap items-center justify-between gap-2 border-b border-gray-200 bg-white px-3 py-2">
        <div class="flex flex-wrap items-center gap-2">
          <el-input
            v-model="searchKeyword"
            :prefix-icon="Search"
            placeholder="高亮定位节点（编码 / 名称 / 位号 / 特征）"
            size="small"
            clearable
            style="width: 235px"
          />
          <el-radio-group :model-value="displayMode" size="small" @change="(v: any) => setDisplayMode(v)">
            <el-radio-button value="TREE">树形结构</el-radio-button>
            <el-radio-button value="LR">脑图(左右)</el-radio-button>
            <el-radio-button value="TB">脑图(上下)</el-radio-button>
          </el-radio-group>
          <el-checkbox v-model="onlyDefault" size="small">仅默认 BOM</el-checkbox>
          <el-checkbox v-model="showSubstitutes" size="small">显示替代料</el-checkbox>
          <el-button-group size="small">
            <el-button @click="expandAll">全展开</el-button>
            <el-button @click="collapseToBoms">折至 BOM</el-button>
          </el-button-group>
        </div>

        <div class="flex flex-wrap items-center gap-2">
          <el-button
            v-if="selectedCompareIds.length >= 2"
            type="warning"
            size="small"
            @click="emit('compare-boms', [...selectedCompareIds])"
          >
            并排对比 ({{ selectedCompareIds.length }})
          </el-button>
          <el-button
            v-if="showToolbarAdd && itemId"
            v-perm="'mdm:bom:add'"
            type="primary"
            size="small"
            :icon="Plus"
            @click="emit('create-bom', itemId)"
          >
            新增 BOM
          </el-button>
          <el-button-group v-if="displayMode !== 'TREE'" size="small">
            <el-button :icon="ZoomOut" title="缩小" @click="zoomBy(-0.1)" />
            <el-button title="重置 100%" @click="resetZoom">{{ Math.round(scale * 100) }}%</el-button>
            <el-button :icon="ZoomIn" title="放大" @click="zoomBy(0.1)" />
            <el-button title="适应画布" @click="fitToView">适配</el-button>
          </el-button-group>
          <el-button
            size="small"
            :type="isFullscreen ? 'primary' : 'default'"
            :icon="isFullscreen ? Close : FullScreen"
            @click="toggleFullscreen"
          >
            {{ isFullscreen ? '退出全屏' : '全屏' }}
          </el-button>
          <el-button size="small" :icon="Refresh" :loading="loading" @click="loadMindMap(false)" />
        </div>
      </div>

      <!-- 图例与操作提示 -->
      <div class="flex flex-wrap items-center gap-4 border-b border-gray-100 bg-white/80 px-3 py-1 text-[11px] text-gray-500">
        <span class="flex items-center gap-1.5">
          <span class="inline-block h-2.5 w-2.5 rounded-sm bg-indigo-600" />
          物料根节点
        </span>
        <span class="flex items-center gap-1.5">
          <span class="inline-block h-2.5 w-2.5 rounded-sm bg-blue-500" />
          同物料多 BOM
        </span>
        <span class="flex items-center gap-1.5">
          <span class="inline-block h-2.5 w-2.5 rounded-sm bg-emerald-500" />
          子件
        </span>
        <span class="flex items-center gap-1.5">
          <span class="inline-block h-0.5 w-4 border-t-2 border-dashed border-amber-500" />
          同 BOM 替代料
        </span>
        <span class="ml-auto text-gray-400">
          {{
            displayMode === 'TREE'
              ? '提示：树形表格按层级展示主 BOM、子 BOM 与替代料 · 草稿/驳回态可直接增删改子件'
              : '提示：脑图仅作只读可视化展示（拖拽平移 / 滚轮缩放） · 如需编辑请切换至「树形结构」'
          }}
        </span>
      </div>

      <!-- 树形结构表格视图 -->
      <div
        v-if="displayMode === 'TREE'"
        v-loading="loading || savingNode"
        class="flex min-h-0 flex-1 flex-col bg-white p-3"
      >
        <div
          v-if="mindMap"
          class="mb-2.5 flex flex-wrap items-center justify-between gap-2 rounded-md border border-indigo-100 bg-indigo-50/50 px-3 py-2 text-xs"
        >
          <div class="flex flex-wrap items-center gap-2">
            <span class="rounded bg-indigo-600 px-1.5 py-0.5 text-[10px] font-semibold text-white">当前物料</span>
            <span class="font-semibold text-gray-800">{{ mindMap.itemCode }} · {{ mindMap.itemName }}</span>
            <span v-if="mindMap.spec || mindMap.model" class="text-gray-500">
              {{ [mindMap.spec, mindMap.model].filter(Boolean).join(' / ') }}
            </span>
          </div>
          <div class="text-gray-500">
            基本单位：{{ mindMap.baseUnitName || '-' }} · 共 {{ mindMap.bomCount }} 个 BOM
          </div>
        </div>

        <el-table
          v-if="treeTableRows.length > 0"
          :key="treeTableRenderKey"
          ref="treeTableRef"
          :data="treeTableRows"
          row-key="rowKey"
          :tree-props="{ children: 'children' }"
          :default-expand-all="treeDefaultExpandAll"
          :row-class-name="treeRowClassName"
          border
          height="100%"
          size="small"
          class="min-h-0 flex-1"
        >
          <el-table-column label="层级 / 编码与名称" min-width="300" fixed="left">
            <template #default="{ row }">
              <div v-if="row.kind === 'bom' && row.bomData" class="inline-flex flex-wrap items-center gap-1.5 align-middle">
                <el-checkbox
                  :model-value="selectedCompareIds.includes(row.bomData.id)"
                  size="small"
                  title="勾选参与并排对比"
                  @change="toggleCompare(row.bomData.id)"
                  @click.stop
                />
                <span class="rounded bg-blue-600 px-1.5 py-0.5 text-[10px] font-semibold text-white">BOM</span>
                <span class="font-semibold text-gray-800">{{ row.bomData.bomCode }} · {{ row.bomData.bomName }}</span>
                <el-tag size="small" effect="plain">{{ row.bomData.version }}</el-tag>
                <el-tag v-if="row.bomData.isDefault" size="small" type="success" effect="dark">默认</el-tag>
                <el-tag size="small" :type="docStatusTag(row.bomData.docStatus)">
                  {{ labelOf(BOM_DOC_STATUS_OPTIONS, row.bomData.docStatus) }}
                </el-tag>
              </div>
              <div v-else-if="row.kind === 'item' && row.itemData" class="inline-flex flex-wrap items-center gap-1.5 align-middle">
                <span
                  class="rounded px-1.5 py-0.5 text-[10px] font-semibold"
                  :class="row.level === 1 ? 'bg-emerald-500 text-white' : 'bg-slate-200 text-slate-700'"
                >
                  L{{ row.level }}
                </span>
                <span class="font-medium text-gray-800">{{ row.itemData.itemName }}</span>
                <span class="text-xs text-gray-400">{{ row.itemData.itemCode }}</span>
                <el-tag v-if="row.itemData.isKey" size="small" type="danger" effect="plain">关键</el-tag>
                <el-tag v-if="row.itemData.cycleDetected" size="small" type="danger">循环引用</el-tag>
              </div>
              <div v-else-if="row.kind === 'sub' && row.subData" class="inline-flex flex-wrap items-center gap-1.5 align-middle">
                <el-tag size="small" type="warning" effect="plain">替代 P{{ row.subData.priority }}</el-tag>
                <span class="font-medium text-amber-900">{{ row.subData.subItemName }}</span>
                <span class="text-xs text-amber-700/80">{{ row.subData.subItemCode }}</span>
              </div>
            </template>
          </el-table-column>

          <el-table-column label="规格 / 属性" min-width="170" show-overflow-tooltip>
            <template #default="{ row }">
              <div v-if="row.kind === 'bom' && row.bomData" class="flex flex-wrap items-center gap-1.5 text-xs text-gray-600">
                <el-tag size="small" :type="bomTypeTag(row.bomData.bomType)">
                  {{ labelOf(BOM_TYPE_OPTIONS, row.bomData.bomType) }}
                </el-tag>
                <span>基准 {{ fmtNum(row.bomData.baseQty) }}</span>
                <span class="text-gray-400">· {{ row.bomData.itemCount }} 项 / {{ row.bomData.substituteCount }} 替代</span>
              </div>
              <div v-else-if="row.kind === 'item' && row.itemData" class="flex flex-wrap items-center gap-1 text-xs text-gray-600">
                <span v-if="row.itemData.spec">{{ row.itemData.spec }}</span>
                <el-tag
                  v-if="row.itemData.itemRole && row.itemData.itemRole !== 'required'"
                  size="small"
                  :type="itemRoleTag(row.itemData.itemRole)"
                >
                  {{ labelOf(BOM_ITEM_ROLE_OPTIONS, row.itemData.itemRole) }}
                </el-tag>
                <span v-if="row.itemData.positionNo" class="text-gray-400">位号 {{ row.itemData.positionNo }}</span>
                <span v-if="row.itemData.optionGroup" class="text-purple-600">组:{{ row.itemData.optionGroup }}</span>
                <span
                  v-if="!row.itemData.spec && !row.itemData.positionNo && !row.itemData.optionGroup && (!row.itemData.itemRole || row.itemData.itemRole === 'required')"
                  class="text-gray-300"
                >
                  -
                </span>
              </div>
              <div v-else-if="row.kind === 'sub' && row.subData" class="flex flex-wrap items-center gap-1 text-xs text-amber-800">
                <span v-if="row.subData.subSpec">{{ row.subData.subSpec }}</span>
                <span>{{ labelOf(BOM_SUB_TYPE_OPTIONS, row.subData.subType) }}</span>
                <span v-if="row.subData.groupNo" class="text-amber-600">组:{{ row.subData.groupNo }}</span>
              </div>
            </template>
          </el-table-column>

          <el-table-column label="用量 / 损耗" width="135" align="right">
            <template #default="{ row }">
              <div v-if="row.kind === 'item' && row.itemData" class="text-xs">
                <div class="font-semibold text-emerald-700">
                  {{ fmtNum(row.itemData.qty) }} {{ row.itemData.unitName }}
                </div>
                <div v-if="Number(row.itemData.scrapRate) > 0" class="text-[11px] text-gray-400">
                  损耗 {{ fmtNum(row.itemData.scrapRate) }}%
                </div>
              </div>
              <div v-else-if="row.kind === 'sub' && row.subData" class="text-xs text-amber-700">
                换算 ×{{ fmtNum(row.subData.conversionRate) }}
              </div>
              <span v-else class="text-xs text-gray-300">-</span>
            </template>
          </el-table-column>

          <el-table-column label="子 BOM / 来源" min-width="280">
            <template #default="{ row }">
              <div v-if="row.kind === 'item' && row.itemData" class="space-y-1">
                <div
                  v-if="row.itemData.availableChildBoms && row.itemData.availableChildBoms.length > 0"
                  class="flex flex-wrap items-center gap-1.5"
                >
                  <el-select
                    :model-value="row.itemData.activeChildBomId || ''"
                    size="small"
                    style="width: 175px"
                    @change="(val: string) => onSwitchChildBom(row.itemData!, val)"
                  >
                    <el-option
                      v-for="cb in row.itemData.availableChildBoms"
                      :key="cb.id"
                      :label="`${cb.version}${cb.isDefault ? '(默认)' : ''} · ${cb.bomName}`"
                      :value="cb.id"
                    />
                  </el-select>
                  <span
                    v-if="(row.itemData.activeChildBomUsedByCount || 0) > 0"
                    class="rounded px-1.5 py-0.5 text-[10px]"
                    :class="
                      (row.itemData.activeChildBomUsedByCount || 0) > 1
                        ? 'bg-amber-50 text-amber-700'
                        : 'bg-gray-100 text-gray-500'
                    "
                  >
                    {{ row.itemData.activeChildBomUsedByCount }} 父BOM引用
                  </span>
                  <el-button
                    v-if="row.itemData.activeChildBomId"
                    link
                    type="primary"
                    size="small"
                    :icon="TopRight"
                    @click="navigateToChildBomMindMap(row.itemData)"
                  >
                    子结构
                  </el-button>
                  <el-button
                    v-if="
                      row.itemData.activeChildBomId &&
                      isBomEditable(row.itemData.bomId) &&
                      isSubBomEditable(row.itemData)
                    "
                    link
                    type="primary"
                    size="small"
                    @click="emit('edit-bom', row.itemData.activeChildBomId!)"
                  >
                    属性
                  </el-button>
                  <el-button
                    v-if="
                      row.itemData.activeChildBomId &&
                      isBomEditable(row.itemData.bomId) &&
                      hasPerm('mdm:bom:add')
                    "
                    link
                    type="warning"
                    size="small"
                    :icon="CopyDocument"
                    @click="openCloneChildBomDialog(row.itemData)"
                  >
                    派生定制
                  </el-button>
                </div>
                <div
                  v-if="row.itemData.level > 1"
                  class="flex items-center gap-1.5 text-[11px] text-gray-400"
                >
                  <span class="truncate">
                    来自子BOM {{ row.itemData.ownerBomCode || ''
                    }}{{ row.itemData.ownerBomVersion ? `(${row.itemData.ownerBomVersion})` : '' }}
                  </span>
                  <el-button
                    link
                    type="primary"
                    size="small"
                    class="!p-0 !text-[11px]"
                    @click="navigateToOwnerBom(row.itemData)"
                  >
                    {{ isEditableDocStatus(row.itemData.ownerBomDocStatus) ? '前往维护' : '前往查看' }}
                  </el-button>
                </div>
                <span
                  v-if="
                    !(row.itemData.availableChildBoms && row.itemData.availableChildBoms.length > 0) &&
                    row.itemData.level <= 1
                  "
                  class="text-xs text-gray-300"
                >
                  -
                </span>
              </div>
              <div v-else-if="row.kind === 'bom' && row.bomData?.sourceBomCode" class="text-xs text-purple-600">
                派生自 {{ row.bomData.sourceBomCode }}
              </div>
              <span v-else class="text-xs text-gray-300">-</span>
            </template>
          </el-table-column>

          <el-table-column v-if="canViewInvCost" label="参考成本" width="130" align="right">
            <template #default="{ row }">
              <div v-if="row.kind === 'bom' && row.bomData" class="text-[11px]">
                <div class="text-blue-600">未税 ¥{{ fmtMoney(row.bomData.estCostExclTax) }}</div>
                <div class="text-orange-600">含税 ¥{{ fmtMoney(row.bomData.estCostInclTax) }}</div>
              </div>
              <span v-else-if="row.kind === 'item' && row.itemData" class="text-xs text-gray-600">
                ¥{{ fmtMoney(row.itemData.refCost) }}
              </span>
              <span v-else-if="row.kind === 'sub' && row.subData" class="text-xs text-amber-700">
                ¥{{ fmtMoney(row.subData.refCost) }}
              </span>
              <span v-else class="text-xs text-gray-300">-</span>
            </template>
          </el-table-column>

          <el-table-column label="操作" width="215" fixed="right">
            <template #default="{ row }">
              <div v-if="row.kind === 'bom' && row.bomData" class="flex flex-wrap items-center gap-1">
                <template v-if="isBomEditable(row.bomData.id)">
                  <el-button link type="success" size="small" :icon="Plus" @click="openAddItemDialog(row.bomData.id)">
                    子件
                  </el-button>
                  <el-button link type="primary" size="small" @click="emit('edit-bom', row.bomData.id)">
                    属性
                  </el-button>
                  <el-button link type="primary" size="small" @click="handleSubmitBom(row.bomData)">
                    提交
                  </el-button>
                </template>
                <el-button
                  v-if="row.bomData.docStatus === 'pending' && hasPerm('mdm:bom:audit')"
                  link
                  type="success"
                  size="small"
                  @click="handleAudit(row.bomData)"
                >
                  审核
                </el-button>
                <el-button
                  v-if="row.bomData.docStatus === 'approved' && hasPerm('mdm:bom:unaudit')"
                  link
                  type="warning"
                  size="small"
                  @click="handleUnaudit(row.bomData)"
                >
                  反审核
                </el-button>
                <el-button
                  v-if="row.bomData.docStatus === 'approved' && !row.bomData.isDefault && hasPerm('mdm:bom:edit')"
                  link
                  type="primary"
                  size="small"
                  @click="handleSetDefault(row.bomData)"
                >
                  设为默认
                </el-button>
                <el-button
                  v-if="hasPerm('mdm:bom:add')"
                  link
                  type="primary"
                  size="small"
                  @click="openCloneDialog(row.bomData)"
                >
                  克隆
                </el-button>
                <el-button
                  v-if="isBomEditable(row.bomData.id) && hasPerm('mdm:bom:remove')"
                  link
                  type="danger"
                  size="small"
                  @click="handleDeleteBom(row.bomData)"
                >
                  删除
                </el-button>
              </div>
              <div
                v-else-if="row.kind === 'item' && row.itemData && isBomEditable(row.itemData.bomId)"
                class="flex items-center gap-1"
              >
                <el-button link type="warning" size="small" :icon="Plus" @click="openAddSubDialog(row.itemData)">
                  替代
                </el-button>
                <el-button link type="primary" size="small" :icon="Edit" @click="openEditItemDialog(row.itemData)">
                  编辑
                </el-button>
                <el-button link type="danger" size="small" :icon="Delete" @click="deleteItemNode(row.itemData)">
                  删除
                </el-button>
              </div>
              <div
                v-else-if="
                  row.kind === 'sub' &&
                  row.subData &&
                  row.parentBomId &&
                  row.parentBomItemId &&
                  isBomEditable(row.parentBomId)
                "
                class="flex items-center gap-1"
              >
                <el-button
                  link
                  type="danger"
                  size="small"
                  :icon="Delete"
                  @click="deleteSubNode(row.parentBomId, row.parentBomItemId, row.subData)"
                >
                  删除
                </el-button>
              </div>
              <span v-else class="text-xs text-gray-300">-</span>
            </template>
          </el-table-column>
        </el-table>

        <div v-else-if="!loading" class="flex flex-1 items-center justify-center">
          <el-empty description="该物料暂未配置 BOM">
            <el-button
              v-if="itemId"
              v-perm="'mdm:bom:add'"
              type="primary"
              size="small"
              @click="emit('create-bom', itemId)"
            >
              立即创建 BOM
            </el-button>
          </el-empty>
        </div>
      </div>

      <!-- 画布视口（纯只读数据展示） -->
      <div
        v-else
        ref="viewportRef"
        v-loading="loading"
        class="relative flex-1 overflow-hidden select-none"
        :class="dragging ? 'cursor-grabbing' : 'cursor-grab'"
        @wheel="onWheel"
        @mousedown="onCanvasMouseDown"
      >
        <el-empty
          v-if="!itemId"
          description="请选择成品或半成品以脑图形式查看 BOM 结构"
          class="h-full"
        />
        <el-empty
          v-else-if="!loading && mindMap && mindMap.boms.length === 0"
          description="该物料暂未配置 BOM"
          class="h-full"
        />

        <div
          v-else-if="mindMap"
          class="relative origin-top-left"
          :style="{
            width: `${layoutResult.width}px`,
            height: `${layoutResult.height}px`,
            transform: `translate(${panX}px, ${panY}px) scale(${scale})`,
          }"
        >
          <!-- SVG 贝塞尔连线层 -->
          <svg
            class="pointer-events-none absolute inset-0"
            :width="layoutResult.width"
            :height="layoutResult.height"
          >
            <g v-for="edge in layoutResult.edges" :key="edge.id">
              <path
                :d="edge.path"
                fill="none"
                :stroke="
                  edge.kind === 'sub'
                    ? '#f59e0b'
                    : edge.highlighted
                      ? '#4f46e5'
                      : edge.kind === 'bom'
                        ? '#60a5fa'
                        : '#cbd5e1'
                "
                :stroke-width="edge.highlighted ? 2.2 : edge.kind === 'sub' ? 1.8 : 1.6"
                :stroke-dasharray="edge.kind === 'sub' ? '5 4' : undefined"
              />
              <text
                v-if="edge.label && edge.labelX !== undefined && edge.labelY !== undefined"
                :x="edge.labelX"
                :y="edge.labelY"
                text-anchor="middle"
                font-size="10"
                fill="#d97706"
                font-weight="600"
              >
                {{ edge.label }}
              </text>
            </g>
          </svg>

          <!-- HTML 节点层 -->
          <div
            v-for="node in layoutResult.nodes"
            :key="node.key"
            class="absolute"
            :style="{
              left: `${node.x}px`,
              top: `${node.y}px`,
              width: `${node.w}px`,
              minHeight: `${node.h}px`,
            }"
            @mousedown.stop
          >
            <!-- 1. 物料根节点 -->
            <div
              v-if="node.kind === 'root' && node.rootData"
              class="flex h-full flex-col justify-between rounded-xl border-2 bg-gradient-to-br from-indigo-600 to-blue-600 p-3 text-white shadow-md"
              :class="node.matched ? 'border-amber-300 ring-4 ring-amber-200/70' : 'border-indigo-700'"
            >
              <div>
                <div class="flex items-center justify-between gap-1 text-[11px] text-indigo-100">
                  <span class="font-mono">{{ node.rootData.itemCode }}</span>
                  <span class="rounded bg-white/20 px-1.5 py-0.5 font-medium">
                    共 {{ node.rootData.bomCount }} 个 BOM
                  </span>
                </div>
                <div class="mt-1 truncate text-sm font-bold" :title="node.rootData.itemName">
                  {{ node.rootData.itemName }}
                </div>
                <div class="mt-0.5 truncate text-xs text-indigo-100/90">
                  {{ [node.rootData.spec, node.rootData.model].filter(Boolean).join(' · ') || '主物料节点' }}
                </div>
              </div>
              <div class="mt-2 flex items-center justify-between text-[11px] text-indigo-100">
                <span>基本单位：{{ node.rootData.baseUnitName || '-' }}</span>
              </div>
            </div>

            <!-- 2. 同物料多 BOM 分支节点（纯展示） -->
            <div
              v-else-if="node.kind === 'bom' && node.bomData"
              class="relative flex h-full flex-col justify-between rounded-xl border bg-white p-2.5 shadow-sm transition hover:shadow-md"
              :class="[
                node.matched
                  ? 'border-amber-400 ring-2 ring-amber-200'
                  : node.bomData.isDefault
                    ? 'border-blue-500 ring-1 ring-blue-100'
                    : 'border-gray-200',
              ]"
            >
              <div>
                <div class="flex items-start justify-between gap-1.5">
                  <div class="min-w-0 flex-1">
                    <div class="flex items-center gap-1">
                      <span class="truncate text-xs font-bold text-gray-800" :title="node.bomData.bomName">
                        {{ node.bomData.bomName }}
                      </span>
                      <el-tag size="small" effect="plain">{{ node.bomData.version }}</el-tag>
                      <el-tag v-if="node.bomData.isDefault" size="small" type="success" effect="dark">默认</el-tag>
                    </div>
                    <div class="mt-0.5 flex flex-wrap items-center gap-1 text-[11px]">
                      <span class="font-mono text-gray-400">{{ node.bomData.bomCode }}</span>
                      <el-tag size="small" :type="bomTypeTag(node.bomData.bomType)">
                        {{ labelOf(BOM_TYPE_OPTIONS, node.bomData.bomType) }}
                      </el-tag>
                      <el-tag size="small" :type="docStatusTag(node.bomData.docStatus)">
                        {{ labelOf(BOM_DOC_STATUS_OPTIONS, node.bomData.docStatus) }}
                      </el-tag>
                    </div>
                  </div>
                  <el-checkbox
                    :model-value="selectedCompareIds.includes(node.bomData.id)"
                    size="small"
                    title="勾选参与并排对比"
                    @change="toggleCompare(node.bomData.id)"
                  />
                </div>

                <div v-if="node.bomData.sourceBomCode" class="mt-1 text-[10px] text-indigo-500">
                  派生自：{{ node.bomData.sourceBomCode }}
                </div>

                <div
                  v-if="node.bomData.customAttrs && Object.keys(node.bomData.customAttrs).length > 0"
                  class="mt-1 flex flex-wrap gap-1"
                >
                  <span
                    v-for="(v, k) in node.bomData.customAttrs"
                    :key="String(k)"
                    class="rounded bg-indigo-50 px-1.5 py-0.5 text-[10px] text-indigo-700"
                  >
                    {{ k }}: {{ v }}
                  </span>
                </div>

                <div class="mt-1.5 flex items-center justify-between text-[11px] text-gray-500">
                  <span>
                    基准 {{ fmtNum(node.bomData.baseQty) }} · 子件 {{ node.bomData.itemCount }} · 替代
                    {{ node.bomData.substituteCount }}
                  </span>
                </div>
                <div v-if="canViewInvCost" class="mt-0.5 flex items-center justify-between text-[11px]">
                  <span class="text-blue-600">未税 ¥{{ fmtMoney(node.bomData.estCostExclTax) }}</span>
                  <span class="text-orange-600">含税 ¥{{ fmtMoney(node.bomData.estCostInclTax) }}</span>
                </div>
              </div>

              <!-- 折叠/展开按钮 -->
              <button
                v-if="node.hasChildren"
                type="button"
                class="absolute flex h-5 w-5 cursor-pointer items-center justify-center rounded-full border border-blue-400 bg-white text-xs font-bold text-blue-600 shadow-sm hover:bg-blue-50"
                :class="
                  layoutDirection === 'LR'
                    ? '-right-3 top-1/2 -translate-y-1/2'
                    : '-bottom-3 left-1/2 -translate-x-1/2'
                "
                :title="node.isCollapsed ? '展开子件' : '折叠子件'"
                @click="toggleCollapse(node.key)"
              >
                {{ node.isCollapsed ? '+' : '−' }}
              </button>
            </div>

            <!-- 3. 子件节点（纯展示 + 子 BOM 预览切换） -->
            <div
              v-else-if="node.kind === 'item' && node.itemData"
              class="relative flex h-full flex-col justify-between rounded-lg border bg-white p-2.5 shadow-sm transition hover:shadow"
              :class="[
                node.matched
                  ? 'border-amber-400 ring-2 ring-amber-200'
                  : node.itemData.isKey
                    ? 'border-emerald-400'
                    : 'border-gray-200',
              ]"
            >
              <div>
                <div class="flex items-center justify-between gap-1">
                  <span class="truncate text-xs font-semibold text-gray-800" :title="node.itemData.itemName">
                    {{ node.itemData.itemName }}
                  </span>
                  <div class="flex shrink-0 items-center gap-1">
                    <el-tag v-if="node.itemData.isKey" size="small" type="danger" effect="plain">关键</el-tag>
                    <el-tag
                      v-if="node.itemData.itemRole && node.itemData.itemRole !== 'required'"
                      size="small"
                      :type="itemRoleTag(node.itemData.itemRole)"
                    >
                      {{ labelOf(BOM_ITEM_ROLE_OPTIONS, node.itemData.itemRole) }}
                    </el-tag>
                  </div>
                </div>
                <div class="mt-0.5 flex items-center justify-between text-[11px] text-gray-400">
                  <span class="truncate font-mono">{{ node.itemData.itemCode }}</span>
                  <span v-if="canViewInvCost && node.itemData.refCost != null" class="text-gray-500">
                    ¥{{ fmtMoney(node.itemData.refCost) }}
                  </span>
                </div>
                <div class="mt-1 flex flex-wrap items-center gap-x-2 gap-y-0.5 text-[11px] text-gray-600">
                  <span>
                    用量 <strong class="text-blue-600">{{ fmtNum(node.itemData.qty) }}</strong>
                    {{ node.itemData.unitName }}
                  </span>
                  <span v-if="Number(node.itemData.scrapRate) > 0" class="text-gray-400">
                    损耗 {{ fmtNum(node.itemData.scrapRate) }}%
                  </span>
                  <span v-if="node.itemData.positionNo" class="text-gray-400">位号 {{ node.itemData.positionNo }}</span>
                  <span
                    v-if="node.itemData.optionGroup"
                    class="rounded bg-amber-50 px-1 text-[10px] text-amber-700"
                  >
                    组: {{ node.itemData.optionGroup }}
                  </span>
                </div>

                <!-- 子件级多 BOM 动态预览切换 -->
                <div
                  v-if="node.itemData.availableChildBoms && node.itemData.availableChildBoms.length > 0"
                  class="mt-1.5 space-y-1"
                >
                  <div class="flex items-center gap-1">
                    <span class="shrink-0 text-[10px] text-gray-400">子BOM:</span>
                    <el-select
                      :model-value="node.itemData.activeChildBomId || ''"
                      size="small"
                      class="w-full"
                      @change="(val: string) => onSwitchChildBom(node.itemData!, val)"
                    >
                      <el-option
                        v-for="cb in node.itemData.availableChildBoms"
                        :key="cb.id"
                        :label="`${cb.version}${cb.isDefault ? '(默认)' : ''} · ${cb.bomName}`"
                        :value="cb.id"
                      />
                    </el-select>
                  </div>
                  <div
                    v-if="node.itemData.activeChildBomId"
                    class="flex items-center justify-between gap-1 text-[10px]"
                  >
                    <span
                      v-if="(node.itemData.activeChildBomUsedByCount || 0) > 0"
                      class="truncate rounded px-1 py-0.5"
                      :class="
                        (node.itemData.activeChildBomUsedByCount || 0) > 1
                          ? 'bg-amber-50 text-amber-700'
                          : 'bg-gray-100 text-gray-500'
                      "
                    >
                      被 {{ node.itemData.activeChildBomUsedByCount }} 个父BOM引用
                    </span>
                    <span v-else class="text-gray-400">子BOM</span>
                    <el-button
                      link
                      type="primary"
                      size="small"
                      :icon="TopRight"
                      title="下钻查看该子 BOM 结构"
                      @click="navigateToChildBomMindMap(node.itemData)"
                    >
                      查看子结构
                    </el-button>
                  </div>
                </div>

                <div v-if="node.itemData.cycleDetected" class="mt-1 text-[10px] font-medium text-red-500">
                  检测到循环引用，已停止展开
                </div>
              </div>

              <!-- 底部栏：替代料展开 + 子 BOM 来源标注 -->
              <div
                v-if="node.subCount > 0 || node.itemData.level > 1"
                class="mt-1.5 flex items-center justify-between gap-1 border-t border-gray-100 pt-1"
              >
                <div class="shrink-0">
                  <button
                    v-if="node.subCount > 0"
                    type="button"
                    class="cursor-pointer rounded-full border border-amber-300 bg-amber-50 px-2 py-0.5 text-[10px] font-medium text-amber-700 hover:bg-amber-100"
                    @click="toggleSubCollapse(node.key)"
                  >
                    替代 {{ node.subCount }} {{ showSubstitutes && !node.isSubCollapsed ? '▾' : '▸' }}
                  </button>
                </div>
                <div
                  v-if="node.itemData.level > 1"
                  class="flex min-w-0 items-center gap-1 text-[10px] text-gray-400"
                >
                  <span class="truncate">
                    来自子BOM {{ node.itemData.ownerBomCode || ''
                    }}{{ node.itemData.ownerBomVersion ? `(${node.itemData.ownerBomVersion})` : '' }}
                  </span>
                </div>
              </div>

              <!-- 子件下级折叠按钮 -->
              <button
                v-if="node.hasChildren"
                type="button"
                class="absolute flex h-5 w-5 cursor-pointer items-center justify-center rounded-full border border-emerald-400 bg-white text-xs font-bold text-emerald-600 shadow-sm hover:bg-emerald-50"
                :class="
                  layoutDirection === 'LR'
                    ? '-right-3 top-1/2 -translate-y-1/2'
                    : '-bottom-3 left-1/2 -translate-x-1/2'
                "
                :title="node.isCollapsed ? '展开下级' : '折叠下级'"
                @click="toggleCollapse(node.key)"
              >
                {{ node.isCollapsed ? '+' : '−' }}
              </button>
            </div>

            <!-- 4. 同 BOM 替代料节点（纯展示） -->
            <div
              v-else-if="node.kind === 'sub' && node.subData"
              class="flex h-full flex-col justify-between rounded-lg border border-dashed p-2 shadow-sm"
              :class="[
                node.matched
                  ? 'border-amber-500 bg-amber-50 ring-2 ring-amber-200'
                  : node.subData.status === 'disabled'
                    ? 'border-gray-300 bg-gray-50 opacity-65'
                    : 'border-amber-400 bg-amber-50/70',
              ]"
            >
              <div>
                <div class="flex items-center justify-between gap-1">
                  <span class="truncate text-xs font-semibold text-amber-900" :title="node.subData.subItemName">
                    {{ node.subData.subItemName }}
                  </span>
                  <span class="shrink-0 rounded bg-amber-200/80 px-1.5 py-0.5 text-[10px] font-bold text-amber-900">
                    P{{ node.subData.priority }}
                  </span>
                </div>
                <div class="flex items-center justify-between text-[10px] text-amber-800/80">
                  <span class="truncate font-mono">{{ node.subData.subItemCode }}</span>
                  <span>{{ labelOf(BOM_SUB_TYPE_OPTIONS, node.subData.subType) }}</span>
                </div>
                <div class="mt-0.5 flex items-center justify-between text-[11px] text-amber-900">
                  <span>
                    换算 <strong>1:{{ fmtNum(node.subData.conversionRate) }}</strong> {{ node.subData.subUnitName }}
                  </span>
                  <span v-if="node.subData.groupNo" class="text-[10px]">组 {{ node.subData.groupNo }}</span>
                  <span v-else-if="canViewInvCost && node.subData.refCost != null" class="text-[10px]">
                    ¥{{ fmtMoney(node.subData.refCost) }}
                  </span>
                </div>
              </div>
            </div>
          </div>
        </div>
      </div>

      <!-- 快速新增 / 编辑子件节点弹窗 -->
      <el-dialog
        v-model="addItemDialogVisible"
        :title="addItemEditingId ? '编辑子件节点' : '新增子件节点'"
        width="520px"
        append-to-body
      >
        <el-form label-width="92px" size="small">
          <el-form-item label="子件物料" required>
            <el-select
              v-model="addItemForm.childItemId"
              filterable
              class="w-full"
              placeholder="选择子件物料"
              @change="onAddItemChildChange"
            >
              <el-option
                v-for="it in allItems"
                :key="it.id"
                :label="`${it.itemCode} - ${it.itemName}`"
                :value="it.id"
              />
            </el-select>
          </el-form-item>
          <div class="grid grid-cols-2 gap-x-3">
            <el-form-item label="用量" required>
              <el-input v-model="addItemForm.qty" placeholder="1" />
            </el-form-item>
            <el-form-item label="计量单位">
              <el-select v-model="addItemForm.unitId" class="w-full">
                <el-option v-for="u in allUnits" :key="u.id" :label="u.unitName" :value="u.id" />
              </el-select>
            </el-form-item>
            <el-form-item label="损耗率 (%)">
              <el-input v-model="addItemForm.scrapRate" placeholder="0" />
            </el-form-item>
            <el-form-item label="位号">
              <el-input v-model="addItemForm.positionNo" placeholder="如 U1" />
            </el-form-item>
            <el-form-item label="子件角色">
              <el-select v-model="addItemForm.itemRole" class="w-full">
                <el-option v-for="o in BOM_ITEM_ROLE_OPTIONS" :key="o.value" :label="o.label" :value="o.value" />
              </el-select>
            </el-form-item>
            <el-form-item label="选配分组">
              <el-input v-model="addItemForm.optionGroup" placeholder="如 电池方案" />
            </el-form-item>
          </div>
          <el-form-item
            v-if="addItemForm.childItemId && (childBomOptionsCache[addItemForm.childItemId]?.length || 0) > 0"
            label="指定子 BOM"
          >
            <el-select v-model="addItemForm.childBomId" clearable class="w-full" placeholder="默认跟随该子件默认 BOM">
              <el-option
                v-for="cb in childBomOptionsCache[addItemForm.childItemId]"
                :key="cb.id"
                :label="`${cb.version}${cb.isDefault ? '(默认)' : ''} · ${cb.bomName}`"
                :value="cb.id"
              />
            </el-select>
          </el-form-item>
          <el-form-item label="关键件">
            <el-switch v-model="addItemForm.isKey" />
          </el-form-item>
        </el-form>
        <template #footer>
          <el-button @click="addItemDialogVisible = false">取消</el-button>
          <el-button type="primary" :loading="savingNode" @click="confirmAddItemNode">
            {{ addItemEditingId ? '保存修改' : '确定新增' }}
          </el-button>
        </template>
      </el-dialog>

      <!-- 快速新增替代料节点弹窗 -->
      <el-dialog
        v-model="addSubDialogVisible"
        :title="`添加替代料 — ${addSubTargetItemName}`"
        width="500px"
        append-to-body
      >
        <el-form label-width="92px" size="small">
          <el-form-item label="替代物料" required>
            <el-select v-model="addSubForm.subItemId" filterable class="w-full" placeholder="选择替代物料">
              <el-option
                v-for="it in allItems"
                :key="it.id"
                :label="`${it.itemCode} - ${it.itemName}`"
                :value="it.id"
              />
            </el-select>
          </el-form-item>
          <div class="grid grid-cols-2 gap-x-3">
            <el-form-item label="换算比例">
              <el-input v-model="addSubForm.conversionRate" placeholder="1" />
            </el-form-item>
            <el-form-item label="优先级">
              <el-input-number v-model="addSubForm.priority" :min="1" controls-position="right" class="w-full" />
            </el-form-item>
            <el-form-item label="替代类型">
              <el-select v-model="addSubForm.subType" class="w-full">
                <el-option v-for="o in BOM_SUB_TYPE_OPTIONS" :key="o.value" :label="o.label" :value="o.value" />
              </el-select>
            </el-form-item>
            <el-form-item label="替代组号">
              <el-input v-model="addSubForm.groupNo" placeholder="如 G1" />
            </el-form-item>
          </div>
          <el-form-item label="备注">
            <el-input v-model="addSubForm.remark" />
          </el-form-item>
        </el-form>
        <template #footer>
          <el-button @click="addSubDialogVisible = false">取消</el-button>
          <el-button type="primary" :loading="savingNode" @click="confirmAddSubNode">确定添加</el-button>
        </template>
      </el-dialog>

      <!-- 克隆派生定制 BOM 弹窗 -->
      <el-dialog
        v-model="cloneVisible"
        :title="cloneBindTarget ? '派生专属子 BOM 并绑定到当前主 BOM' : '克隆派生自定义 BOM'"
        width="520px"
        append-to-body
      >
        <el-alert
          v-if="cloneBindTarget"
          type="info"
          :closable="false"
          show-icon
          class="mb-3"
          :title="
            cloneBindTarget.usedByCount > 1
              ? `源子 BOM 当前被 ${cloneBindTarget.usedByCount} 个父 BOM 共用，派生后仅替换当前主 BOM 行的引用，不影响其他产品。`
              : '派生后将创建一份新的草稿态子 BOM，并自动替换当前主 BOM 行的子 BOM 引用。'
          "
        />
        <el-form label-width="96px" size="small">
          <el-form-item label="来源 BOM">
            <span class="text-sm font-medium text-gray-700">
              {{ cloneSource?.bomCode }} · {{ cloneSource?.bomName }} ({{ cloneSource?.version }})
            </span>
          </el-form-item>
          <el-form-item label="新 BOM 编码" required>
            <el-input v-model="cloneForm.bomCode" />
          </el-form-item>
          <el-form-item label="新 BOM 名称" required>
            <el-input v-model="cloneForm.bomName" />
          </el-form-item>
          <el-form-item label="BOM 类型">
            <el-select v-model="cloneForm.bomType" class="w-full">
              <el-option v-for="o in BOM_TYPE_OPTIONS" :key="o.value" :label="o.label" :value="o.value" />
            </el-select>
          </el-form-item>
          <el-form-item label="新版本号">
            <el-input v-model="cloneForm.version" placeholder="如 V1.1 / V1.0-C" />
          </el-form-item>
          <el-form-item label="备注">
            <el-input v-model="cloneForm.remark" type="textarea" :rows="2" />
          </el-form-item>
          <el-form-item v-if="cloneBindTarget" label="派生后操作">
            <el-checkbox v-model="cloneNavigateAfter">立即进入新子 BOM 结构编辑子件关系</el-checkbox>
          </el-form-item>
        </el-form>
        <template #footer>
          <el-button @click="cloneVisible = false">取消</el-button>
          <el-button type="primary" :loading="cloneLoading" @click="confirmClone">
            {{ cloneBindTarget ? '确认派生并绑定' : '确认派生' }}
          </el-button>
        </template>
      </el-dialog>
    </div>
  </Teleport>
</template>
