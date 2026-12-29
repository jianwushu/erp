<script setup lang="ts">
import { computed, onBeforeUnmount, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { Minus, Plus, Refresh } from '@element-plus/icons-vue'
import type {
  ApproverResolverMeta,
  FlowNode,
  NodePresetMeta,
  NodeType,
  RoleOption,
  UserOption,
} from '@/modules/workflow/api'
import {
  addBranchToContainer,
  createNodeByType,
  insertAfterNode,
  insertInBranchHead,
  moveNodeAfter,
  moveNodeToBranchHead,
  removeBranchFromContainer,
  removeNode,
} from '@/modules/workflow/utils/tree'
import FlowNodeBranch from './FlowNodeBranch.vue'

export type FlowNodeRunStatus = 'done' | 'active' | 'rejected' | 'pending'

const props = withDefaults(
  defineProps<{
    modelValue: FlowNode
    selectedId?: string
    errorIds?: string[]
    readonly?: boolean
    presets?: NodePresetMeta[]
    resolvers?: ApproverResolverMeta[]
    users?: UserOption[]
    roles?: RoleOption[]
    /** 运行期节点流转状态映射（仅只读预览实例进度时传入） */
    nodeStatuses?: Record<string, FlowNodeRunStatus>
  }>(),
  {
    selectedId: '',
    errorIds: () => [],
    readonly: false,
    presets: () => [],
    resolvers: () => [],
    users: () => [],
    roles: () => [],
    nodeStatuses: undefined,
  },
)

const emit = defineEmits<{
  (e: 'update:modelValue', v: FlowNode): void
  (e: 'select-node', nodeId: string): void
  (e: 'select-branch', branchId: string): void
  (e: 'clear-select'): void
}>()

const { t } = useI18n()

const MIN_ZOOM = 30
const MAX_ZOOM = 200
const INTERACTIVE_SELECTOR =
  '.wf-node-card, .wf-cond-card, .wf-add-btn, .wf-branch-add-btn, .wf-drop-slot, .wf-zoom-bar, button, a, input, textarea, select'

const shellRef = ref<HTMLElement | null>(null)
const zoom = ref(100)
const panX = ref(0)
const panY = ref(0)
const isPanning = ref(false)
const draggingNodeId = ref('')
const zoomBarVisible = ref(false)
const zoomBarHovered = ref(false)

let panStartX = 0
let panStartY = 0
let panOriginX = 0
let panOriginY = 0
let panMoved = false
let hideZoomBarTimer: ReturnType<typeof setTimeout> | null = null

function clearHideZoomBarTimer() {
  if (hideZoomBarTimer) {
    clearTimeout(hideZoomBarTimer)
    hideZoomBarTimer = null
  }
}

function scheduleHideZoomBar() {
  clearHideZoomBarTimer()
  if (zoomBarHovered.value || isPanning.value) return
  hideZoomBarTimer = setTimeout(() => {
    zoomBarVisible.value = false
    hideZoomBarTimer = null
  }, 1800)
}

function revealZoomBar() {
  zoomBarVisible.value = true
  scheduleHideZoomBar()
}

function onZoomBarEnter() {
  zoomBarHovered.value = true
  clearHideZoomBarTimer()
}

function onZoomBarLeave() {
  zoomBarHovered.value = false
  if (zoomBarVisible.value) scheduleHideZoomBar()
}

const shellBgStyle = computed(() => {
  const step = Math.max(8, 20 * (zoom.value / 100))
  return {
    backgroundSize: `${step}px ${step}px`,
    backgroundPosition: `${panX.value}px ${panY.value}px`,
  }
})

const stageStyle = computed(() => ({
  transform: `translate3d(${panX.value}px, ${panY.value}px, 0) scale(${zoom.value / 100})`,
}))

function zoomIn() {
  zoom.value = Math.min(MAX_ZOOM, zoom.value + 10)
  revealZoomBar()
}
function zoomOut() {
  zoom.value = Math.max(MIN_ZOOM, zoom.value - 10)
  revealZoomBar()
}
function zoomReset() {
  zoom.value = 100
  panX.value = 0
  panY.value = 0
  revealZoomBar()
}

function onCanvasMouseDown(ev: MouseEvent) {
  if (ev.button !== 0) return
  const target = ev.target as HTMLElement | null
  if (target?.closest(INTERACTIVE_SELECTOR)) return

  isPanning.value = true
  panMoved = false
  panStartX = ev.clientX
  panStartY = ev.clientY
  panOriginX = panX.value
  panOriginY = panY.value

  window.addEventListener('mousemove', onWindowMouseMove)
  window.addEventListener('mouseup', onWindowMouseUp)
}

function onWindowMouseMove(ev: MouseEvent) {
  if (!isPanning.value) return
  const dx = ev.clientX - panStartX
  const dy = ev.clientY - panStartY
  if (Math.abs(dx) > 3 || Math.abs(dy) > 3) {
    panMoved = true
    zoomBarVisible.value = true
    clearHideZoomBarTimer()
  }
  panX.value = panOriginX + dx
  panY.value = panOriginY + dy
}

function onWindowMouseUp() {
  isPanning.value = false
  window.removeEventListener('mousemove', onWindowMouseMove)
  window.removeEventListener('mouseup', onWindowMouseUp)
  if (zoomBarVisible.value) scheduleHideZoomBar()
}

function onCanvasClick() {
  if (panMoved) {
    panMoved = false
    return
  }
  emit('clear-select')
}

function onCanvasWheel(ev: WheelEvent) {
  const shell = shellRef.value
  if (!shell) return
  const rect = shell.getBoundingClientRect()
  const cursorX = ev.clientX - rect.left - rect.width / 2
  const cursorY = ev.clientY - rect.top - 32

  const prevScale = zoom.value / 100
  const step = ev.ctrlKey ? 8 : 10
  const delta = ev.deltaY < 0 ? step : -step
  const nextZoom = Math.min(MAX_ZOOM, Math.max(MIN_ZOOM, zoom.value + delta))
  if (nextZoom === zoom.value) return

  const nextScale = nextZoom / 100
  const ratio = nextScale / prevScale
  panX.value = cursorX - (cursorX - panX.value) * ratio
  panY.value = cursorY - (cursorY - panY.value) * ratio
  zoom.value = nextZoom
  revealZoomBar()
}

onBeforeUnmount(() => {
  clearHideZoomBarTimer()
  window.removeEventListener('mousemove', onWindowMouseMove)
  window.removeEventListener('mouseup', onWindowMouseUp)
})

function onAddAfter(nodeId: string, type: NodeType, preset?: NodePresetMeta) {
  const created = createNodeByType(type, preset)
  const next = insertAfterNode(props.modelValue, nodeId, created)
  emit('update:modelValue', next)
  if (created.type !== 'condition' && created.type !== 'parallel') {
    emit('select-node', created.id)
  }
}

function onAddInBranch(branchId: string, type: NodeType, preset?: NodePresetMeta) {
  const created = createNodeByType(type, preset)
  const next = insertInBranchHead(props.modelValue, branchId, created)
  emit('update:modelValue', next)
  if (created.type !== 'condition' && created.type !== 'parallel') {
    emit('select-node', created.id)
  }
}

function onRemoveNode(nodeId: string) {
  emit('update:modelValue', removeNode(props.modelValue, nodeId))
  if (props.selectedId === nodeId) emit('clear-select')
}

function onAddBranch(containerId: string) {
  emit('update:modelValue', addBranchToContainer(props.modelValue, containerId))
}

function onRemoveBranch(containerId: string, branchId: string) {
  emit('update:modelValue', removeBranchFromContainer(props.modelValue, containerId, branchId))
  if (props.selectedId === branchId) emit('clear-select')
}

function onMoveAfter(dragNodeId: string, targetNodeId: string) {
  draggingNodeId.value = ''
  emit('update:modelValue', moveNodeAfter(props.modelValue, dragNodeId, targetNodeId))
}

function onMoveInBranch(dragNodeId: string, targetBranchId: string) {
  draggingNodeId.value = ''
  emit('update:modelValue', moveNodeToBranchHead(props.modelValue, dragNodeId, targetBranchId))
}
</script>

<template>
  <div
    ref="shellRef"
    class="wf-canvas-shell"
    :class="{ 'is-panning': isPanning }"
    :style="shellBgStyle"
    @mousedown="onCanvasMouseDown"
    @click="onCanvasClick"
    @wheel.prevent="onCanvasWheel"
  >
    <!-- 顶部浮动缩放控制条（默认隐藏，缩放/拖拽变动时浮现，静止片刻后淡出） -->
    <div
      class="wf-zoom-bar"
      :class="{ 'is-visible': zoomBarVisible }"
      @click.stop
      @mousedown.stop
      @mouseenter="onZoomBarEnter"
      @mouseleave="onZoomBarLeave"
    >
      <el-button size="small" text :icon="Minus" @click="zoomOut" />
      <span class="wf-zoom-text">{{ zoom }}%</span>
      <el-button size="small" text :icon="Plus" @click="zoomIn" />
      <el-button size="small" text :icon="Refresh" :title="t('workflow.flow.resetZoom')" @click="zoomReset" />
    </div>

    <div class="wf-canvas-viewport">
      <div class="wf-canvas-stage" :class="{ 'is-panning': isPanning }" :style="stageStyle">
        <FlowNodeBranch
          :node="modelValue"
          :selected-id="selectedId"
          :error-ids="errorIds"
          :readonly="readonly"
          :dragging-node-id="draggingNodeId"
          :presets="presets"
          :resolvers="resolvers"
          :users="users"
          :roles="roles"
          :node-statuses="nodeStatuses"
          @select-node="(id) => emit('select-node', id)"
          @select-branch="(id) => emit('select-branch', id)"
          @add-after="onAddAfter"
          @add-in-branch="onAddInBranch"
          @remove-node="onRemoveNode"
          @add-branch="onAddBranch"
          @remove-branch="onRemoveBranch"
          @drag-start="(id) => (draggingNodeId = id)"
          @drag-end="draggingNodeId = ''"
          @move-after="onMoveAfter"
          @move-in-branch="onMoveInBranch"
        />

        <!-- 流程结束节点 -->
        <div class="wf-end-pill">{{ t('workflow.flow.endPill') }}</div>
      </div>
    </div>
  </div>
</template>

<style scoped>
.wf-canvas-shell {
  position: relative;
  width: 100%;
  height: 100%;
  background-color: #f6f8fb;
  background-image: radial-gradient(#d5dde8 1px, transparent 1px);
  overflow: hidden;
  user-select: none;
  cursor: grab;
}
.wf-canvas-shell.is-panning {
  cursor: grabbing;
}
.wf-zoom-bar {
  position: absolute;
  top: 14px;
  right: 16px;
  z-index: 10;
  display: inline-flex;
  align-items: center;
  gap: 2px;
  padding: 4px 8px;
  border-radius: 999px;
  background: rgba(255, 255, 255, 0.92);
  border: 1px solid #e2e8f0;
  box-shadow: 0 2px 10px rgba(15, 23, 42, 0.06);
  backdrop-filter: blur(6px);
  cursor: default;
  opacity: 0;
  pointer-events: none;
  transform: translateY(-4px);
  transition: opacity 0.22s ease, transform 0.22s ease;
}
.wf-zoom-bar.is-visible {
  opacity: 1;
  pointer-events: auto;
  transform: translateY(0);
}
.wf-zoom-text {
  font-size: 12px;
  font-weight: 500;
  color: #475569;
  min-width: 38px;
  text-align: center;
}
.wf-canvas-viewport {
  width: 100%;
  height: 100%;
  display: flex;
  justify-content: center;
  align-items: flex-start;
  padding-top: 32px;
  overflow: hidden;
}
.wf-canvas-stage {
  display: flex;
  flex-direction: column;
  align-items: center;
  transform-origin: top center;
  transition: transform 0.12s ease-out;
  will-change: transform;
  min-width: max-content;
}
.wf-canvas-stage.is-panning {
  transition: none;
}
.wf-end-pill {
  padding: 6px 20px;
  border-radius: 9999px;
  background: #e2e8f0;
  color: #475569;
  font-size: 12px;
  font-weight: 600;
}
</style>
