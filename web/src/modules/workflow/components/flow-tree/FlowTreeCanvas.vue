<script setup lang="ts">
import { ref } from 'vue'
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

const zoom = ref(100)
const draggingNodeId = ref('')

function zoomIn() {
  zoom.value = Math.min(150, zoom.value + 10)
}
function zoomOut() {
  zoom.value = Math.max(50, zoom.value - 10)
}
function zoomReset() {
  zoom.value = 100
}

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
  <div class="wf-canvas-shell" @click="emit('clear-select')">
    <!-- 顶部浮动缩放控制条 -->
    <div class="wf-zoom-bar" @click.stop>
      <el-button size="small" text :icon="Minus" @click="zoomOut" />
      <span class="wf-zoom-text">{{ zoom }}%</span>
      <el-button size="small" text :icon="Plus" @click="zoomIn" />
      <el-button size="small" text :icon="Refresh" title="重置缩放" @click="zoomReset" />
    </div>

    <div class="wf-canvas-scroll">
      <div class="wf-canvas-stage" :style="{ transform: `scale(${zoom / 100})` }">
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
        <div class="wf-end-pill">流程结束</div>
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
  background-size: 20px 20px;
  overflow: hidden;
  user-select: none;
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
}
.wf-zoom-text {
  font-size: 12px;
  font-weight: 500;
  color: #475569;
  min-width: 38px;
  text-align: center;
}
.wf-canvas-scroll {
  width: 100%;
  height: 100%;
  overflow: auto;
  padding: 40px 48px 80px;
}
.wf-canvas-stage {
  display: flex;
  flex-direction: column;
  align-items: center;
  transform-origin: top center;
  transition: transform 0.15s ease;
  min-width: max-content;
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
