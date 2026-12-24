<script setup lang="ts">
import { computed, onBeforeUnmount, ref } from 'vue'
import { ElMessage } from 'element-plus'
import { useI18n } from 'vue-i18n'
import type {
  ApproverType,
  ConditionRule,
  DeptOption,
  FormField,
  GraphEdge,
  GraphNode,
  GraphNodeType,
  RoleOption,
  UserOption,
  WorkflowGraph,
} from '@/modules/workflow/api'
import { autoLayoutGraph, NODE_HEIGHT, NODE_WIDTH } from '../utils/graph'

const props = withDefaults(
  defineProps<{
    modelValue: WorkflowGraph
    readonly?: boolean
    highlightNodeIds?: string[]
    highlightEdgeIds?: string[]
    activeNodeIds?: string[]
    userOptions?: UserOption[]
    roleOptions?: RoleOption[]
    deptOptions?: DeptOption[]
    fieldOptions?: FormField[]
    height?: string
  }>(),
  {
    readonly: false,
    highlightNodeIds: () => [],
    highlightEdgeIds: () => [],
    activeNodeIds: () => [],
    userOptions: () => [],
    roleOptions: () => [],
    deptOptions: () => [],
    fieldOptions: () => [],
    height: '480px',
  },
)

const emit = defineEmits<{
  (e: 'update:modelValue', value: WorkflowGraph): void
}>()

const { t } = useI18n()

const selectedNodeId = ref<string>('')
const selectedEdgeId = ref<string>('')
const connectMode = ref(false)
const connectFromId = ref<string>('')

// 拖拽状态
const draggingNodeId = ref<string>('')
let dragStartMouseX = 0
let dragStartMouseY = 0
let dragStartNodeX = 0
let dragStartNodeY = 0
let didDragMove = false

const operators: Array<{ label: string; value: ConditionRule['operator'] }> = [
  { label: '=', value: 'eq' },
  { label: '!=', value: 'ne' },
  { label: '>', value: 'gt' },
  { label: '>=', value: 'gte' },
  { label: '<', value: 'lt' },
  { label: '<=', value: 'lte' },
  { label: 'in', value: 'in' },
  { label: 'not in', value: 'not_in' },
  { label: 'contains', value: 'contains' },
  { label: 'exists', value: 'exists' },
]

const nodes = computed(() => props.modelValue?.nodes || [])
const edges = computed(() => props.modelValue?.edges || [])

const nodeMap = computed(() => {
  const m = new Map<string, GraphNode>()
  for (const n of nodes.value) m.set(n.id, n)
  return m
})

const highlightNodeSet = computed(() => new Set(props.highlightNodeIds || []))
const highlightEdgeSet = computed(() => new Set(props.highlightEdgeIds || []))
const activeNodeSet = computed(() => new Set(props.activeNodeIds || []))

const selectedNode = computed(() => nodes.value.find((n) => n.id === selectedNodeId.value) || null)
const selectedEdge = computed(() => edges.value.find((e) => e.id === selectedEdgeId.value) || null)

const rejectableNodes = computed(() =>
  nodes.value.filter(
    (n) => n.type === 'approval' && n.id !== selectedNodeId.value,
  ),
)

const canvasWidth = computed(() => {
  let maxX = 860
  for (const n of nodes.value) {
    const right = (n.x ?? 0) + NODE_WIDTH + 80
    if (right > maxX) maxX = right
  }
  return maxX
})

const canvasHeight = computed(() => {
  let maxY = 400
  for (const n of nodes.value) {
    const bottom = (n.y ?? 0) + NODE_HEIGHT + 80
    if (bottom > maxY) maxY = bottom
  }
  return maxY
})

function updateGraph(next: WorkflowGraph) {
  emit('update:modelValue', next)
}

function genId(prefix: string): string {
  return `${prefix}_${Date.now().toString(36)}_${Math.random().toString(36).slice(2, 6)}`
}

function nodeTypeMeta(type: GraphNodeType | string) {
  switch (type) {
    case 'start':
      return {
        label: t('workflow.graph.nodeStart'),
        badge: 'bg-emerald-100 text-emerald-700',
        border: 'border-emerald-300',
        dot: 'bg-emerald-500',
      }
    case 'approval':
    case 'approve':
      return {
        label: t('workflow.graph.nodeApproval'),
        badge: 'bg-blue-100 text-blue-700',
        border: 'border-blue-300',
        dot: 'bg-blue-500',
      }
    case 'exclusive_gateway':
    case 'condition':
    case 'exclusive':
      return {
        label: t('workflow.graph.nodeExclusive'),
        badge: 'bg-amber-100 text-amber-700',
        border: 'border-amber-300',
        dot: 'bg-amber-500',
      }
    case 'parallel_gateway':
    case 'parallel':
      return {
        label: t('workflow.graph.nodeParallel'),
        badge: 'bg-purple-100 text-purple-700',
        border: 'border-purple-300',
        dot: 'bg-purple-500',
      }
    case 'cc':
      return {
        label: t('workflow.graph.nodeCC'),
        badge: 'bg-cyan-100 text-cyan-700',
        border: 'border-cyan-300',
        dot: 'bg-cyan-500',
      }
    case 'end':
      return {
        label: t('workflow.graph.nodeEnd'),
        badge: 'bg-rose-100 text-rose-700',
        border: 'border-rose-300',
        dot: 'bg-rose-500',
      }
    default:
      return {
        label: type || t('workflow.graph.nodeApproval'),
        badge: 'bg-slate-100 text-slate-700',
        border: 'border-slate-300',
        dot: 'bg-slate-500',
      }
  }
}

function nodeSubtitle(node: GraphNode): string {
  if (node.type === 'approval') {
    const modeMap: Record<string, string> = {
      any: t('workflow.common.modeAny'),
      all: t('workflow.common.modeAll'),
      percent: `${t('workflow.common.modePercent')} ${node.approvePercent ?? 50}%`,
      sequential: t('workflow.common.modeSequential'),
    }
    const typeMap: Record<string, string> = {
      user: t('workflow.def.typeUser'),
      role: t('workflow.def.typeRole'),
      dept_leader: t('workflow.def.typeDeptLeader'),
      multi_dept_leader: t('workflow.def.typeMultiDeptLeader'),
      form_field: t('workflow.def.typeFormField'),
      custom_resolver: t('workflow.def.typeCustomResolver'),
    }
    const modeText = modeMap[node.approveMode || 'any'] || ''
    const typeText = typeMap[node.approverType || 'user'] || ''
    return [typeText, modeText].filter(Boolean).join(' · ')
  }
  if (node.type === 'cc') {
    return t('workflow.graph.ccSubtitle')
  }
  if (node.type === 'exclusive_gateway') {
    return t('workflow.graph.exclusiveSubtitle')
  }
  if (node.type === 'parallel_gateway') {
    return t('workflow.graph.parallelSubtitle')
  }
  return ''
}

function addNode(type: GraphNodeType) {
  if (props.readonly) return
  if (type === 'start' && nodes.value.some((n) => n.type === 'start')) {
    ElMessage.warning(t('workflow.graph.onlyOneStart'))
    return
  }
  const idx = nodes.value.length + 1
  const meta = nodeTypeMeta(type)
  const baseNode: GraphNode = {
    id: type === 'start' ? 'start' : type === 'end' && !nodes.value.some((n) => n.id === 'end') ? 'end' : genId(type),
    type,
    name: `${meta.label}${type === 'start' || type === 'end' ? '' : ` ${idx}`}`,
    x: 60 + (idx % 4) * 210,
    y: 60 + Math.floor(idx / 4) * 105,
  }
  if (type === 'approval') {
    baseNode.approverType = 'user'
    baseNode.approverIds = []
    baseNode.approveMode = 'any'
    baseNode.emptyStrategy = 'auto_pass'
  } else if (type === 'cc') {
    baseNode.approverType = 'user'
    baseNode.approverIds = []
  }

  updateGraph({
    nodes: [...nodes.value, baseNode],
    edges: [...edges.value],
  })
  selectedEdgeId.value = ''
  selectedNodeId.value = baseNode.id
}

function handleAutoLayout() {
  if (props.readonly) return
  updateGraph(autoLayoutGraph(props.modelValue))
}

function toggleConnectMode() {
  connectMode.value = !connectMode.value
  connectFromId.value = ''
}

function deleteSelected() {
  if (props.readonly) return
  if (selectedNodeId.value) {
    const id = selectedNodeId.value
    updateGraph({
      nodes: nodes.value.filter((n) => n.id !== id),
      edges: edges.value.filter((e) => e.from !== id && e.to !== id),
    })
    selectedNodeId.value = ''
    return
  }
  if (selectedEdgeId.value) {
    const id = selectedEdgeId.value
    updateGraph({
      nodes: [...nodes.value],
      edges: edges.value.filter((e) => e.id !== id),
    })
    selectedEdgeId.value = ''
  }
}

function onCanvasBackgroundClick() {
  selectedNodeId.value = ''
  selectedEdgeId.value = ''
  if (connectMode.value) {
    connectFromId.value = ''
  }
}

function onNodeClick(node: GraphNode) {
  if (didDragMove) {
    didDragMove = false
    return
  }
  if (!props.readonly && connectMode.value) {
    if (!connectFromId.value) {
      if (node.type === 'end') {
        ElMessage.warning(t('workflow.graph.endCannotBeSource'))
        return
      }
      connectFromId.value = node.id
      return
    }
    if (connectFromId.value === node.id) {
      connectFromId.value = ''
      return
    }
    if (node.type === 'start') {
      ElMessage.warning(t('workflow.graph.startCannotBeTarget'))
      return
    }
    const exists = edges.value.some((e) => e.from === connectFromId.value && e.to === node.id)
    if (exists) {
      ElMessage.warning(t('workflow.graph.edgeExists'))
      connectFromId.value = ''
      return
    }
    const newEdge: GraphEdge = {
      id: genId('edge'),
      from: connectFromId.value,
      to: node.id,
      priority: edges.value.filter((e) => e.from === connectFromId.value).length + 1,
      conditions: [],
    }
    updateGraph({
      nodes: [...nodes.value],
      edges: [...edges.value, newEdge],
    })
    connectFromId.value = ''
    selectedNodeId.value = ''
    selectedEdgeId.value = newEdge.id
    return
  }

  selectedEdgeId.value = ''
  selectedNodeId.value = node.id
}

function onEdgeClick(edge: GraphEdge) {
  selectedNodeId.value = ''
  selectedEdgeId.value = edge.id
}

function onNodeMouseDown(e: MouseEvent, node: GraphNode) {
  if (props.readonly || connectMode.value || e.button !== 0) return
  draggingNodeId.value = node.id
  dragStartMouseX = e.clientX
  dragStartMouseY = e.clientY
  dragStartNodeX = node.x ?? 40
  dragStartNodeY = node.y ?? 40
  didDragMove = false
  window.addEventListener('mousemove', onWindowMouseMove)
  window.addEventListener('mouseup', onWindowMouseUp)
}

function onWindowMouseMove(e: MouseEvent) {
  if (!draggingNodeId.value) return
  const dx = e.clientX - dragStartMouseX
  const dy = e.clientY - dragStartMouseY
  if (Math.abs(dx) > 3 || Math.abs(dy) > 3) {
    didDragMove = true
  }
  const nextX = Math.max(16, Math.round(dragStartNodeX + dx))
  const nextY = Math.max(16, Math.round(dragStartNodeY + dy))
  const nextNodes = nodes.value.map((n) =>
    n.id === draggingNodeId.value ? { ...n, x: nextX, y: nextY } : n,
  )
  updateGraph({ nodes: nextNodes, edges: [...edges.value] })
}

function onWindowMouseUp() {
  draggingNodeId.value = ''
  window.removeEventListener('mousemove', onWindowMouseMove)
  window.removeEventListener('mouseup', onWindowMouseUp)
}

onBeforeUnmount(() => {
  window.removeEventListener('mousemove', onWindowMouseMove)
  window.removeEventListener('mouseup', onWindowMouseUp)
})

// 计算边的贝塞尔路径和中点
function edgeGeometry(edge: GraphEdge) {
  const from = nodeMap.value.get(edge.from)
  const to = nodeMap.value.get(edge.to)
  if (!from || !to) {
    return { d: '', midX: 0, midY: 0 }
  }
  const x1 = (from.x ?? 0) + NODE_WIDTH
  const y1 = (from.y ?? 0) + NODE_HEIGHT / 2
  const x2 = to.x ?? 0
  const y2 = (to.y ?? 0) + NODE_HEIGHT / 2

  if (x2 >= x1 + 20) {
    const dx = Math.max(40, (x2 - x1) * 0.5)
    const d = `M ${x1} ${y1} C ${x1 + dx} ${y1}, ${x2 - dx} ${y2}, ${x2} ${y2}`
    const midX = (x1 + x2) / 2
    const midY = (y1 + y2) / 2
    return { d, midX, midY }
  }

  // 回边或上下同列时绕行弧线
  const offset = 52
  const arcY = Math.min(y1, y2) - offset
  const d = `M ${x1} ${y1} C ${x1 + 60} ${arcY}, ${x2 - 60} ${arcY}, ${x2} ${y2}`
  const midX = (x1 + x2) / 2
  const midY = arcY + 12
  return { d, midX, midY }
}

function edgeLabelText(edge: GraphEdge): string {
  const parts: string[] = []
  if (edge.label) parts.push(edge.label)
  if (edge.isDefault) parts.push(t('workflow.graph.defaultBranch'))
  else if (edge.conditions && edge.conditions.length > 0 && !edge.label) {
    parts.push(`${edge.conditions.length} ${t('workflow.graph.condShort')}`)
  }
  return parts.join(' · ')
}

function patchSelectedNode(patch: Partial<GraphNode>) {
  if (!selectedNode.value) return
  const id = selectedNode.value.id
  const nextNodes = nodes.value.map((n) => (n.id === id ? { ...n, ...patch } : n))
  updateGraph({ nodes: nextNodes, edges: [...edges.value] })
}

function onNodeApproverTypeChange(val: ApproverType) {
  patchSelectedNode({
    approverType: val,
    approverIds: [],
    approverField: val === 'form_field' ? selectedNode.value?.approverField || '' : undefined,
    leaderLevel: val === 'multi_dept_leader' ? selectedNode.value?.leaderLevel || 2 : undefined,
    resolverKey: val === 'custom_resolver' ? selectedNode.value?.resolverKey || '' : undefined,
  })
}

function patchSelectedEdge(patch: Partial<GraphEdge>) {
  if (!selectedEdge.value) return
  const id = selectedEdge.value.id
  const nextEdges = edges.value.map((e) => (e.id === id ? { ...e, ...patch } : e))
  updateGraph({ nodes: [...nodes.value], edges: nextEdges })
}

function addEdgeCondition() {
  if (!selectedEdge.value) return
  const nextConds: ConditionRule[] = [
    ...(selectedEdge.value.conditions || []),
    { field: '', operator: 'gt', value: '' },
  ]
  patchSelectedEdge({ conditions: nextConds })
}

function updateEdgeCondition(idx: number, patch: Partial<ConditionRule>) {
  if (!selectedEdge.value) return
  const nextConds = (selectedEdge.value.conditions || []).map((c, i) =>
    i === idx ? { ...c, ...patch } : c,
  )
  patchSelectedEdge({ conditions: nextConds })
}

function removeEdgeCondition(idx: number) {
  if (!selectedEdge.value) return
  const nextConds = (selectedEdge.value.conditions || []).filter((_, i) => i !== idx)
  patchSelectedEdge({ conditions: nextConds })
}
</script>

<template>
  <div class="border rounded-lg overflow-hidden bg-white flex flex-col">
    <!-- 顶部工具栏（仅编辑模式） -->
    <div
      v-if="!readonly"
      class="flex flex-wrap items-center justify-between gap-2 px-3 py-2 bg-slate-50 border-b text-xs"
    >
      <div class="flex flex-wrap items-center gap-1.5">
        <span class="text-slate-500 mr-1">{{ t('workflow.graph.addNode') }}:</span>
        <el-button size="small" plain @click="addNode('start')">{{ t('workflow.graph.nodeStart') }}</el-button>
        <el-button size="small" type="primary" plain @click="addNode('approval')">
          {{ t('workflow.graph.nodeApproval') }}
        </el-button>
        <el-button size="small" type="warning" plain @click="addNode('exclusive_gateway')">
          {{ t('workflow.graph.nodeExclusive') }}
        </el-button>
        <el-button size="small" plain @click="addNode('parallel_gateway')">
          {{ t('workflow.graph.nodeParallel') }}
        </el-button>
        <el-button size="small" type="info" plain @click="addNode('cc')">{{ t('workflow.graph.nodeCC') }}</el-button>
        <el-button size="small" type="danger" plain @click="addNode('end')">{{ t('workflow.graph.nodeEnd') }}</el-button>
      </div>
      <div class="flex items-center gap-1.5">
        <el-button
          size="small"
          :type="connectMode ? 'warning' : 'default'"
          @click="toggleConnectMode"
        >
          {{ connectMode ? t('workflow.graph.connecting') : t('workflow.graph.connectMode') }}
        </el-button>
        <el-button size="small" @click="handleAutoLayout">{{ t('workflow.graph.autoLayout') }}</el-button>
        <el-button
          size="small"
          type="danger"
          plain
          :disabled="!selectedNodeId && !selectedEdgeId"
          @click="deleteSelected"
        >
          {{ t('workflow.graph.deleteSelected') }}
        </el-button>
      </div>
    </div>

    <!-- 连线提示条 -->
    <div
      v-if="!readonly && connectMode"
      class="px-3 py-1.5 bg-amber-50 border-b border-amber-200 text-xs text-amber-800 flex items-center justify-between"
    >
      <span>
        {{
          connectFromId
            ? t('workflow.graph.connectStep2', { name: nodeMap.get(connectFromId)?.name || connectFromId })
            : t('workflow.graph.connectStep1')
        }}
      </span>
      <el-button size="small" link type="warning" @click="toggleConnectMode">
        {{ t('workflow.graph.exitConnect') }}
      </el-button>
    </div>

    <!-- 主体：左侧画布 + 右侧属性面板 -->
    <div class="flex flex-1 min-h-0" :style="{ height }">
      <!-- 画布容器 -->
      <div
        class="flex-1 overflow-auto relative select-none"
        style="background-image: radial-gradient(#cbd5e1 1px, transparent 1px); background-size: 20px 20px; background-color: #f8fafc;"
        @click.self="onCanvasBackgroundClick"
      >
        <div
          class="relative"
          :style="{ width: `${canvasWidth}px`, height: `${canvasHeight}px` }"
          @click.self="onCanvasBackgroundClick"
        >
          <!-- SVG 有向边层 -->
          <svg
            class="absolute inset-0 pointer-events-none"
            :width="canvasWidth"
            :height="canvasHeight"
          >
            <defs>
              <marker id="wf-arrow-default" markerWidth="10" markerHeight="10" refX="9" refY="3.5" orient="auto">
                <polygon points="0 0, 10 3.5, 0 7" fill="#94a3b8" />
              </marker>
              <marker id="wf-arrow-selected" markerWidth="10" markerHeight="10" refX="9" refY="3.5" orient="auto">
                <polygon points="0 0, 10 3.5, 0 7" fill="#2563eb" />
              </marker>
              <marker id="wf-arrow-highlight" markerWidth="10" markerHeight="10" refX="9" refY="3.5" orient="auto">
                <polygon points="0 0, 10 3.5, 0 7" fill="#16a34a" />
              </marker>
            </defs>

            <g v-for="edge in edges" :key="edge.id">
              <!-- 宽透明命中区，便于点击连线 -->
              <path
                :d="edgeGeometry(edge).d"
                fill="none"
                stroke="transparent"
                stroke-width="14"
                class="pointer-events-auto cursor-pointer"
                @click.stop="onEdgeClick(edge)"
              />
              <!-- 实际可见连线 -->
              <path
                :d="edgeGeometry(edge).d"
                fill="none"
                :stroke="
                  selectedEdgeId === edge.id
                    ? '#2563eb'
                    : highlightEdgeSet.has(edge.id)
                      ? '#16a34a'
                      : '#94a3b8'
                "
                :stroke-width="
                  selectedEdgeId === edge.id || highlightEdgeSet.has(edge.id) ? 2.5 : 1.75
                "
                :stroke-dasharray="edge.isDefault ? '5 3' : undefined"
                :marker-end="
                  selectedEdgeId === edge.id
                    ? 'url(#wf-arrow-selected)'
                    : highlightEdgeSet.has(edge.id)
                      ? 'url(#wf-arrow-highlight)'
                      : 'url(#wf-arrow-default)'
                "
                class="pointer-events-none transition-colors"
              />
            </g>
          </svg>

          <!-- 边标签浮层 -->
          <div
            v-for="edge in edges"
            :key="`label_${edge.id}`"
            v-show="edgeLabelText(edge)"
            class="absolute -translate-x-1/2 -translate-y-1/2 px-1.5 py-0.5 rounded text-[11px] leading-tight border cursor-pointer max-w-[140px] truncate"
            :class="
              selectedEdgeId === edge.id
                ? 'bg-blue-50 border-blue-400 text-blue-700 font-medium shadow-sm'
                : highlightEdgeSet.has(edge.id)
                  ? 'bg-emerald-50 border-emerald-400 text-emerald-700 font-medium'
                  : 'bg-white/95 border-slate-200 text-slate-600'
            "
            :style="{ left: `${edgeGeometry(edge).midX}px`, top: `${edgeGeometry(edge).midY}px` }"
            @click.stop="onEdgeClick(edge)"
          >
            {{ edgeLabelText(edge) }}
          </div>

          <!-- 节点卡片层 -->
          <div
            v-for="node in nodes"
            :key="node.id"
            class="absolute rounded-lg bg-white border-2 px-2.5 py-2 transition-shadow flex flex-col justify-between"
            :class="[
              !readonly && !connectMode ? 'cursor-move' : 'cursor-pointer',
              connectFromId === node.id
                ? 'border-amber-500 ring-2 ring-amber-200 shadow-md'
                : activeNodeSet.has(node.id)
                  ? 'border-blue-600 ring-2 ring-blue-200 bg-blue-50/40 shadow-md'
                  : selectedNodeId === node.id
                    ? 'border-blue-500 ring-2 ring-blue-100 shadow-md'
                    : highlightNodeSet.has(node.id)
                      ? 'border-emerald-500 bg-emerald-50/40 shadow-sm'
                      : `${nodeTypeMeta(node.type).border} hover:shadow-sm`,
            ]"
            :style="{
              left: `${node.x ?? 40}px`,
              top: `${node.y ?? 40}px`,
              width: `${NODE_WIDTH}px`,
              height: `${NODE_HEIGHT}px`,
            }"
            @mousedown="onNodeMouseDown($event, node)"
            @click.stop="onNodeClick(node)"
          >
            <div class="flex items-center justify-between gap-1">
              <span
                class="text-[10px] font-medium px-1.5 py-0.5 rounded leading-none"
                :class="nodeTypeMeta(node.type).badge"
              >
                {{ nodeTypeMeta(node.type).label }}
              </span>
              <span
                v-if="activeNodeSet.has(node.id)"
                class="inline-block w-2 h-2 rounded-full bg-blue-500 animate-pulse"
                :title="t('workflow.graph.activeNode')"
              />
              <span
                v-else-if="highlightNodeSet.has(node.id)"
                class="inline-block w-2 h-2 rounded-full bg-emerald-500"
              />
            </div>
            <div class="text-xs font-semibold text-slate-800 truncate" :title="node.name">
              {{ node.name || node.id }}
            </div>
            <div v-if="nodeSubtitle(node)" class="text-[10px] text-slate-400 truncate">
              {{ nodeSubtitle(node) }}
            </div>
          </div>
        </div>
      </div>

      <!-- 右侧属性面板（仅编辑模式） -->
      <div v-if="!readonly" class="w-[310px] shrink-0 border-l bg-white overflow-y-auto p-3 text-xs">
        <!-- 节点属性 -->
        <template v-if="selectedNode">
          <div class="flex items-center justify-between mb-3 pb-2 border-b">
            <span class="font-semibold text-slate-700 text-sm">{{ t('workflow.graph.nodeProps') }}</span>
            <el-tag size="small">{{ nodeTypeMeta(selectedNode.type).label }}</el-tag>
          </div>

          <el-form label-position="top" size="small" class="space-y-1">
            <el-form-item :label="t('workflow.graph.nodeId')">
              <el-input :model-value="selectedNode.id" disabled />
            </el-form-item>

            <el-form-item :label="t('workflow.def.nodeName')">
              <el-input
                :model-value="selectedNode.name"
                @update:model-value="(v: string) => patchSelectedNode({ name: v })"
              />
            </el-form-item>

            <!-- 审批节点 / 抄送节点人员配置 -->
            <template v-if="selectedNode.type === 'approval' || selectedNode.type === 'cc'">
              <el-form-item :label="t('workflow.def.approverType')">
                <el-select
                  :model-value="selectedNode.approverType || 'user'"
                  class="w-full"
                  @update:model-value="onNodeApproverTypeChange"
                >
                  <el-option :label="t('workflow.def.typeUser')" value="user" />
                  <el-option :label="t('workflow.def.typeRole')" value="role" />
                  <el-option :label="t('workflow.def.typeDeptLeader')" value="dept_leader" />
                  <el-option :label="t('workflow.def.typeMultiDeptLeader')" value="multi_dept_leader" />
                  <el-option :label="t('workflow.def.typeFormField')" value="form_field" />
                  <el-option :label="t('workflow.def.typeCustomResolver')" value="custom_resolver" />
                </el-select>
              </el-form-item>

              <el-form-item
                v-if="(selectedNode.approverType || 'user') === 'user'"
                :label="t('workflow.def.approvers')"
              >
                <el-select
                  :model-value="selectedNode.approverIds || []"
                  multiple
                  filterable
                  class="w-full"
                  :placeholder="t('workflow.def.selectUsers')"
                  @update:model-value="(v: string[]) => patchSelectedNode({ approverIds: v })"
                >
                  <el-option
                    v-for="u in userOptions"
                    :key="u.id"
                    :label="u.nickname ? `${u.nickname} (${u.username})` : u.username"
                    :value="u.id"
                  />
                </el-select>
              </el-form-item>

              <el-form-item
                v-else-if="selectedNode.approverType === 'role'"
                :label="t('workflow.def.approvers')"
              >
                <el-select
                  :model-value="selectedNode.approverIds || []"
                  multiple
                  filterable
                  class="w-full"
                  :placeholder="t('workflow.def.selectRoles')"
                  @update:model-value="(v: string[]) => patchSelectedNode({ approverIds: v })"
                >
                  <el-option
                    v-for="r in roleOptions"
                    :key="r.id"
                    :label="`${r.name} (${r.code})`"
                    :value="r.id"
                  />
                </el-select>
              </el-form-item>

              <template
                v-else-if="
                  selectedNode.approverType === 'dept_leader' ||
                  selectedNode.approverType === 'multi_dept_leader'
                "
              >
                <el-form-item :label="t('workflow.def.approvers')">
                  <el-select
                    :model-value="selectedNode.approverIds || []"
                    multiple
                    filterable
                    clearable
                    class="w-full"
                    :placeholder="t('workflow.def.selectDeptsOptional')"
                    @update:model-value="(v: string[]) => patchSelectedNode({ approverIds: v })"
                  >
                    <el-option
                      v-for="d in deptOptions"
                      :key="d.id"
                      :label="d.leader ? `${d.name} (${d.leader})` : d.name"
                      :value="d.id"
                    />
                  </el-select>
                </el-form-item>
                <el-form-item
                  v-if="selectedNode.approverType === 'multi_dept_leader'"
                  :label="t('workflow.graph.leaderLevel')"
                >
                  <el-input-number
                    :model-value="selectedNode.leaderLevel ?? 2"
                    :min="1"
                    :max="10"
                    class="w-full"
                    @update:model-value="(v: number | undefined) => patchSelectedNode({ leaderLevel: v ?? 2 })"
                  />
                </el-form-item>
              </template>

              <el-form-item
                v-else-if="selectedNode.approverType === 'form_field'"
                :label="t('workflow.graph.approverField')"
              >
                <el-select
                  v-if="fieldOptions.length > 0"
                  :model-value="selectedNode.approverField || ''"
                  filterable
                  allow-create
                  default-first-option
                  clearable
                  :placeholder="t('workflow.graph.approverFieldPlaceholder')"
                  class="w-full"
                  @update:model-value="(v: string) => patchSelectedNode({ approverField: v || '' })"
                >
                  <el-option
                    v-for="f in fieldOptions"
                    :key="f.key"
                    :label="`${f.label} (${f.key})`"
                    :value="f.key"
                  />
                </el-select>
                <el-input
                  v-else
                  :model-value="selectedNode.approverField || ''"
                  :placeholder="t('workflow.graph.approverFieldPlaceholder')"
                  @update:model-value="(v: string) => patchSelectedNode({ approverField: v })"
                />
              </el-form-item>

              <el-form-item
                v-else-if="selectedNode.approverType === 'custom_resolver'"
                :label="t('workflow.graph.resolverKey')"
              >
                <el-input
                  :model-value="selectedNode.resolverKey || ''"
                  :placeholder="t('workflow.graph.resolverKeyPlaceholder')"
                  @update:model-value="(v: string) => patchSelectedNode({ resolverKey: v })"
                />
              </el-form-item>
            </template>

            <!-- 仅审批节点拥有的高级策略 -->
            <template v-if="selectedNode.type === 'approval'">
              <el-form-item :label="t('workflow.common.mode')">
                <el-select
                  :model-value="selectedNode.approveMode || 'any'"
                  class="w-full"
                  @update:model-value="(v: any) => patchSelectedNode({ approveMode: v })"
                >
                  <el-option :label="t('workflow.common.modeAny')" value="any" />
                  <el-option :label="t('workflow.common.modeAll')" value="all" />
                  <el-option :label="t('workflow.common.modePercent')" value="percent" />
                  <el-option :label="t('workflow.common.modeSequential')" value="sequential" />
                </el-select>
              </el-form-item>

              <el-form-item
                v-if="selectedNode.approveMode === 'percent'"
                :label="t('workflow.graph.approvePercent')"
              >
                <el-input-number
                  :model-value="selectedNode.approvePercent ?? 50"
                  :min="1"
                  :max="100"
                  class="w-full"
                  @update:model-value="(v: number | undefined) => patchSelectedNode({ approvePercent: v ?? 50 })"
                />
              </el-form-item>

              <el-form-item :label="t('workflow.def.emptyStrategy')">
                <el-select
                  :model-value="selectedNode.emptyStrategy || 'auto_pass'"
                  class="w-full"
                  @update:model-value="(v: any) => patchSelectedNode({ emptyStrategy: v })"
                >
                  <el-option :label="t('workflow.def.emptyAutoPass')" value="auto_pass" />
                  <el-option :label="t('workflow.def.emptyReject')" value="reject" />
                  <el-option :label="t('workflow.def.emptyAssignAdmin')" value="assign_admin" />
                </el-select>
              </el-form-item>

              <el-form-item :label="t('workflow.graph.allowRejectTo')">
                <el-select
                  :model-value="selectedNode.allowRejectTo || []"
                  multiple
                  clearable
                  class="w-full"
                  :placeholder="t('workflow.graph.allowRejectToPlaceholder')"
                  @update:model-value="(v: string[]) => patchSelectedNode({ allowRejectTo: v })"
                >
                  <el-option
                    v-for="rn in rejectableNodes"
                    :key="rn.id"
                    :label="rn.name || rn.id"
                    :value="rn.id"
                  />
                </el-select>
              </el-form-item>

              <div class="grid grid-cols-2 gap-2">
                <el-form-item :label="t('workflow.graph.timeoutHours')">
                  <el-input-number
                    :model-value="selectedNode.timeoutHours ?? 0"
                    :min="0"
                    :max="720"
                    controls-position="right"
                    class="w-full"
                    @update:model-value="(v: number | undefined) => patchSelectedNode({ timeoutHours: v ?? 0 })"
                  />
                </el-form-item>
                <el-form-item :label="t('workflow.graph.timeoutAction')">
                  <el-select
                    :model-value="selectedNode.timeoutAction || 'remind'"
                    class="w-full"
                    @update:model-value="(v: any) => patchSelectedNode({ timeoutAction: v })"
                  >
                    <el-option :label="t('workflow.graph.timeoutRemind')" value="remind" />
                    <el-option :label="t('workflow.graph.timeoutEscalate')" value="escalate" />
                    <el-option :label="t('workflow.graph.timeoutAutoPass')" value="auto_pass" />
                  </el-select>
                </el-form-item>
              </div>

              <div class="flex flex-col gap-1.5 pt-1">
                <el-checkbox
                  :model-value="!!selectedNode.dedupeInitiator"
                  @update:model-value="(v: any) => patchSelectedNode({ dedupeInitiator: !!v })"
                >
                  {{ t('workflow.graph.dedupeInitiator') }}
                </el-checkbox>
                <el-checkbox
                  :model-value="!!selectedNode.dedupeAdjacent"
                  @update:model-value="(v: any) => patchSelectedNode({ dedupeAdjacent: !!v })"
                >
                  {{ t('workflow.graph.dedupeAdjacent') }}
                </el-checkbox>
              </div>
            </template>
          </el-form>
        </template>

        <!-- 连线属性 -->
        <template v-else-if="selectedEdge">
          <div class="flex items-center justify-between mb-3 pb-2 border-b">
            <span class="font-semibold text-slate-700 text-sm">{{ t('workflow.graph.edgeProps') }}</span>
            <span class="text-[11px] text-slate-400 truncate max-w-[160px]">
              {{ nodeMap.get(selectedEdge.from)?.name || selectedEdge.from }} →
              {{ nodeMap.get(selectedEdge.to)?.name || selectedEdge.to }}
            </span>
          </div>

          <el-form label-position="top" size="small" class="space-y-1">
            <el-form-item :label="t('workflow.graph.edgeLabel')">
              <el-input
                :model-value="selectedEdge.label || ''"
                :placeholder="t('workflow.graph.edgeLabelPlaceholder')"
                @update:model-value="(v: string) => patchSelectedEdge({ label: v })"
              />
            </el-form-item>

            <div class="grid grid-cols-2 gap-2 items-end">
              <el-form-item :label="t('workflow.graph.edgePriority')">
                <el-input-number
                  :model-value="selectedEdge.priority ?? 1"
                  :min="1"
                  :max="99"
                  controls-position="right"
                  class="w-full"
                  @update:model-value="(v: number | undefined) => patchSelectedEdge({ priority: v ?? 1 })"
                />
              </el-form-item>
              <el-form-item>
                <el-checkbox
                  :model-value="!!selectedEdge.isDefault"
                  @update:model-value="(v: any) => patchSelectedEdge({ isDefault: !!v })"
                >
                  {{ t('workflow.graph.defaultBranch') }}
                </el-checkbox>
              </el-form-item>
            </div>

            <div class="pt-2 border-t">
              <div class="flex items-center justify-between mb-2">
                <span class="font-medium text-slate-600">{{ t('workflow.graph.edgeConditions') }}</span>
                <el-button size="small" link type="primary" @click="addEdgeCondition">
                  + {{ t('workflow.def.addCondition') }}
                </el-button>
              </div>
              <div
                v-if="!selectedEdge.conditions || selectedEdge.conditions.length === 0"
                class="text-slate-400 text-[11px]"
              >
                {{ t('workflow.graph.noEdgeConditions') }}
              </div>
              <div
                v-for="(cond, idx) in selectedEdge.conditions || []"
                :key="idx"
                class="border rounded p-2 mb-2 bg-slate-50 space-y-1.5"
              >
                <div class="flex items-center gap-1">
                  <el-select
                    v-if="fieldOptions.length > 0"
                    :model-value="cond.field"
                    size="small"
                    filterable
                    allow-create
                    default-first-option
                    clearable
                    :placeholder="t('workflow.def.condField')"
                    class="flex-1 min-w-0"
                    @update:model-value="(v: string) => updateEdgeCondition(idx, { field: v || '' })"
                  >
                    <el-option
                      v-for="f in fieldOptions"
                      :key="f.key"
                      :label="`${f.label} (${f.key})`"
                      :value="f.key"
                    />
                  </el-select>
                  <el-input
                    v-else
                    :model-value="cond.field"
                    size="small"
                    :placeholder="t('workflow.def.condField')"
                    @update:model-value="(v: string) => updateEdgeCondition(idx, { field: v })"
                  />
                  <el-button size="small" link type="danger" @click="removeEdgeCondition(idx)">×</el-button>
                </div>
                <div class="flex items-center gap-1">
                  <el-select
                    :model-value="cond.operator"
                    size="small"
                    style="width: 96px"
                    @update:model-value="(v: any) => updateEdgeCondition(idx, { operator: v })"
                  >
                    <el-option v-for="op in operators" :key="op.value" :label="op.label" :value="op.value" />
                  </el-select>
                  <el-input
                    :model-value="cond.value"
                    size="small"
                    :placeholder="t('workflow.def.condValue')"
                    class="flex-1"
                    @update:model-value="(v: string) => updateEdgeCondition(idx, { value: v })"
                  />
                </div>
              </div>
            </div>
          </el-form>
        </template>

        <!-- 未选中提示 -->
        <div v-else class="h-full flex flex-col items-center justify-center text-slate-400 text-center px-4">
          <div class="text-sm font-medium text-slate-500 mb-1">{{ t('workflow.graph.emptySelectionTitle') }}</div>
          <div class="text-xs leading-relaxed">{{ t('workflow.graph.emptySelectionTip') }}</div>
        </div>
      </div>
    </div>
  </div>
</template>
