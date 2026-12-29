<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { Close, Cpu, Plus, Promotion, User, VideoPlay } from '@element-plus/icons-vue'
import type {
  ApproverResolverMeta,
  FlowBranch,
  FlowNode,
  NodePresetMeta,
  NodeType,
  RoleOption,
  UserOption,
} from '@/modules/workflow/api'
import { summarizeApprover } from '@/modules/workflow/utils/tree'
import FlowAddButton from './FlowAddButton.vue'

defineOptions({ name: 'FlowNodeBranch' })

const props = withDefaults(
  defineProps<{
    node: FlowNode
    selectedId?: string
    errorIds?: string[]
    readonly?: boolean
    draggingNodeId?: string
    presets?: NodePresetMeta[]
    resolvers?: ApproverResolverMeta[]
    users?: UserOption[]
    roles?: RoleOption[]
    nodeStatuses?: Record<string, 'done' | 'active' | 'rejected' | 'pending'>
  }>(),
  {
    selectedId: '',
    errorIds: () => [],
    readonly: false,
    draggingNodeId: '',
    presets: () => [],
    resolvers: () => [],
    users: () => [],
    roles: () => [],
    nodeStatuses: undefined,
  },
)

const emit = defineEmits<{
  (e: 'select-node', nodeId: string): void
  (e: 'select-branch', branchId: string): void
  (e: 'add-after', nodeId: string, type: NodeType, preset?: NodePresetMeta): void
  (e: 'add-in-branch', branchId: string, type: NodeType, preset?: NodePresetMeta): void
  (e: 'remove-node', nodeId: string): void
  (e: 'add-branch', containerId: string): void
  (e: 'remove-branch', containerId: string, branchId: string): void
  (e: 'drag-start', nodeId: string): void
  (e: 'drag-end'): void
  (e: 'move-after', dragNodeId: string, targetNodeId: string): void
  (e: 'move-in-branch', dragNodeId: string, targetBranchId: string): void
}>()

const { t } = useI18n()

function onNodeDragStart(ev: DragEvent, nodeId: string) {
  if (props.readonly) return
  if (ev.dataTransfer) {
    ev.dataTransfer.effectAllowed = 'move'
    ev.dataTransfer.setData('text/plain', nodeId)
  }
  emit('drag-start', nodeId)
}

function isError(id: string): boolean {
  return props.errorIds.includes(id)
}

function getRunStatus(nodeId: string): 'done' | 'active' | 'rejected' | 'pending' | '' {
  if (!props.nodeStatuses) return ''
  return props.nodeStatuses[nodeId] || 'pending'
}

const runStatusLabelMap = computed<Record<string, string>>(() => ({
  done: t('workflow.flow.runDone'),
  active: t('workflow.flow.runActive'),
  rejected: t('workflow.flow.runRejected'),
}))

function headerClass(n: FlowNode): string {
  if (n.type === 'start') return 'is-start'
  if (n.type === 'cc') return 'is-cc'
  if (n.type === 'service') return 'is-service'
  if (n.presetKey) return 'is-biz'
  return 'is-approve'
}

function nodeBodyText(n: FlowNode): string {
  if (n.type === 'start') return t('workflow.flow.startBody')
  if (n.type === 'service') {
    const p = props.presets.find((x) => x.key === n.presetKey)
    return p ? t('workflow.flow.serviceBody', { name: p.name }) : n.presetKey || t('workflow.flow.serviceEmpty')
  }
  return summarizeApprover(n.approver, props.users, props.roles, props.resolvers, t)
}

const opSymbolMap = computed<Record<string, string>>(() => ({
  eq: '=',
  ne: '≠',
  gt: '>',
  gte: '≥',
  lt: '<',
  lte: '≤',
  in: t('workflow.flow.opIn'),
  not_in: t('workflow.flow.opNotIn'),
  contains: t('workflow.flow.opContains'),
  exists: t('workflow.flow.opExists'),
}))

function branchSummary(br: FlowBranch, isParallel: boolean): string {
  if (isParallel) return t('workflow.flow.parallelSummary')
  if (br.isDefault) return t('workflow.flow.defaultBranchSummary')
  const rules = br.condition?.rules || []
  if (!rules.length) return t('workflow.flow.emptyCondSummary')
  return rules
    .slice(0, 2)
    .map((r) => `${r.field} ${opSymbolMap.value[r.operator] || r.operator} ${Array.isArray(r.value) ? r.value.join(',') : r.value ?? ''}`)
    .join(br.condition?.logic === 'or' ? t('workflow.flow.logicOr') : t('workflow.flow.logicAnd'))
}
</script>

<template>
  <div class="wf-chain">
    <!-- 1. 条件分支 / 并行分支容器 -->
    <template v-if="node.type === 'condition' || node.type === 'parallel'">
      <div class="wf-branch-wrap">
        <div class="wf-branch-toolbar">
          <button
            v-if="!readonly"
            type="button"
            class="wf-branch-add-btn"
            @click="emit('add-branch', node.id)"
          >
            <el-icon :size="12"><Plus /></el-icon>
            <span>{{ node.type === 'condition' ? t('workflow.flow.addCondition') : t('workflow.flow.addParallelBranch') }}</span>
          </button>
        </div>

        <div class="wf-branches-row">
          <div
            v-for="(br, idx) in node.branches || []"
            :key="br.id"
            class="wf-branch-col"
            :class="{
              'is-first': idx === 0,
              'is-last': idx === (node.branches?.length || 1) - 1,
            }"
          >
            <!-- 分支顶部卡片 -->
            <div
              class="wf-cond-card"
              :class="{
                'is-selected': selectedId === br.id,
                'is-error': isError(br.id),
                'is-parallel': node.type === 'parallel',
              }"
              @click.stop="emit('select-branch', br.id)"
            >
              <div class="wf-cond-header">
                <span class="wf-cond-title">{{ br.name }}</span>
                <span v-if="node.type === 'condition' && !br.isDefault" class="wf-cond-prio">
                  {{ t('workflow.flow.priority', { n: br.priority || idx + 1 }) }}
                </span>
                <span v-else-if="br.isDefault" class="wf-cond-prio is-default">{{ t('workflow.flow.defaultTag') }}</span>
                <button
                  v-if="!readonly && !br.isDefault"
                  type="button"
                  class="wf-card-del"
                  @click.stop="emit('remove-branch', node.id, br.id)"
                >
                  <el-icon :size="12"><Close /></el-icon>
                </button>
              </div>
              <div class="wf-cond-body">{{ branchSummary(br, node.type === 'parallel') }}</div>
            </div>

            <!-- 分支头部加号 / 拖拽投放槽 -->
            <FlowAddButton
              :presets="presets"
              :readonly="readonly"
              :dragging-node-id="draggingNodeId"
              @add="(t, p) => emit('add-in-branch', br.id, t, p)"
              @drop-node="(dragId) => emit('move-in-branch', dragId, br.id)"
            />

            <!-- 分支内部递归节点链 -->
            <FlowNodeBranch
              v-if="br.next"
              :node="br.next"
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
              @add-after="(id, t, p) => emit('add-after', id, t, p)"
              @add-in-branch="(id, t, p) => emit('add-in-branch', id, t, p)"
              @remove-node="(id) => emit('remove-node', id)"
              @add-branch="(id) => emit('add-branch', id)"
              @remove-branch="(cid, bid) => emit('remove-branch', cid, bid)"
              @drag-start="(id) => emit('drag-start', id)"
              @drag-end="emit('drag-end')"
              @move-after="(d, t) => emit('move-after', d, t)"
              @move-in-branch="(d, b) => emit('move-in-branch', d, b)"
            />

            <!-- 自动拉伸至底部汇合横线的竖向连接线，确保高低分支永不断线 -->
            <div class="wf-branch-tail" />
          </div>
        </div>
      </div>

      <!-- 汇合后的加号 / 拖拽投放槽（可拖至此成为分支共同下游节点） -->
      <FlowAddButton
        :presets="presets"
        :readonly="readonly"
        :dragging-node-id="draggingNodeId"
        @add="(t, p) => emit('add-after', node.id, t, p)"
        @drop-node="(dragId) => emit('move-after', dragId, node.id)"
      />
    </template>

    <!-- 2. 普通节点卡片（发起 / 审批 / 业务审批 / 抄送 / 自动服务，支持结构化槽位拖拽） -->
    <template v-else>
      <div
        class="wf-node-card"
        :class="{
          'is-selected': selectedId === node.id,
          'is-error': isError(node.id),
          'is-draggable': !readonly && node.type !== 'start',
          'is-dragging': draggingNodeId === node.id,
          'is-run-done': getRunStatus(node.id) === 'done',
          'is-run-active': getRunStatus(node.id) === 'active',
          'is-run-rejected': getRunStatus(node.id) === 'rejected',
          'is-run-pending': getRunStatus(node.id) === 'pending',
        }"
        :draggable="!readonly && node.type !== 'start'"
        @dragstart="(e) => onNodeDragStart(e, node.id)"
        @dragend="emit('drag-end')"
        @click.stop="emit('select-node', node.id)"
      >
        <div class="wf-node-header" :class="headerClass(node)">
          <el-icon :size="14">
            <VideoPlay v-if="node.type === 'start'" />
            <Promotion v-else-if="node.type === 'cc'" />
            <Cpu v-else-if="node.type === 'service'" />
            <User v-else />
          </el-icon>
          <span class="wf-node-title">{{ node.name }}</span>
          <span
            v-if="runStatusLabelMap[getRunStatus(node.id)]"
            class="wf-run-badge"
            :class="`is-${getRunStatus(node.id)}`"
          >
            {{ node.type === 'start' && getRunStatus(node.id) === 'done' ? t('workflow.flow.runStarted') : runStatusLabelMap[getRunStatus(node.id)] }}
          </span>
          <span v-else-if="node.presetKey" class="wf-preset-badge">{{ t('workflow.flow.bizBadge') }}</span>
          <button
            v-if="!readonly && node.type !== 'start'"
            type="button"
            class="wf-card-del is-light"
            @click.stop="emit('remove-node', node.id)"
          >
            <el-icon :size="12"><Close /></el-icon>
          </button>
        </div>
        <div class="wf-node-body">
          <span class="wf-node-summary">{{ nodeBodyText(node) }}</span>
          <span v-if="node.type === 'approve' && node.multiMode && node.multiMode !== 'any'" class="wf-mode-tag">
            {{ node.multiMode === 'all' ? t('workflow.flow.modeAll') : node.multiMode === 'sequential' ? t('workflow.flow.modeSequential') : `${node.passThreshold || 60}%` }}
          </span>
        </div>
      </div>

      <FlowAddButton
        :presets="presets"
        :readonly="readonly"
        :dragging-node-id="draggingNodeId"
        :disable-drop="draggingNodeId === node.id"
        @add="(t, p) => emit('add-after', node.id, t, p)"
        @drop-node="(dragId) => emit('move-after', dragId, node.id)"
      />
    </template>

    <!-- 3. 递归渲染后继节点 -->
    <FlowNodeBranch
      v-if="node.next"
      :node="node.next"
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
      @add-after="(id, t, p) => emit('add-after', id, t, p)"
      @add-in-branch="(id, t, p) => emit('add-in-branch', id, t, p)"
      @remove-node="(id) => emit('remove-node', id)"
      @add-branch="(id) => emit('add-branch', id)"
      @remove-branch="(cid, bid) => emit('remove-branch', cid, bid)"
      @drag-start="(id) => emit('drag-start', id)"
      @drag-end="emit('drag-end')"
      @move-after="(d, t) => emit('move-after', d, t)"
      @move-in-branch="(d, b) => emit('move-in-branch', d, b)"
    />
  </div>
</template>

<style scoped>
.wf-chain {
  display: flex;
  flex-direction: column;
  align-items: center;
}

.wf-node-card {
  width: 236px;
  border-radius: 10px;
  background: #ffffff;
  border: 1.5px solid #e2e8f0;
  box-shadow: 0 2px 8px rgba(15, 23, 42, 0.05);
  cursor: pointer;
  transition: all 0.18s ease;
  overflow: hidden;
}
.wf-node-card:hover {
  border-color: #93c5fd;
  box-shadow: 0 6px 16px rgba(51, 112, 255, 0.12);
  transform: translateY(-1px);
}
.wf-node-card.is-selected {
  border-color: #3370ff;
  box-shadow: 0 0 0 3px rgba(51, 112, 255, 0.16);
}
.wf-node-card.is-error {
  border-color: #ef4444;
  box-shadow: 0 0 0 3px rgba(239, 68, 68, 0.15);
}
.wf-node-card.is-draggable {
  cursor: grab;
}
.wf-node-card.is-draggable:active {
  cursor: grabbing;
}
.wf-node-card.is-dragging {
  opacity: 0.45;
  transform: scale(0.97);
}

.wf-node-header {
  display: flex;
  align-items: center;
  gap: 6px;
  padding: 7px 12px;
  color: #fff;
  font-size: 13px;
  font-weight: 600;
}
.wf-node-header.is-start { background: linear-gradient(135deg, #3b82f6, #2563eb); }
.wf-node-header.is-approve { background: linear-gradient(135deg, #f59e0b, #d97706); }
.wf-node-header.is-biz { background: linear-gradient(135deg, #6366f1, #4f46e5); }
.wf-node-header.is-cc { background: linear-gradient(135deg, #0ea5e9, #0284c7); }
.wf-node-header.is-service { background: linear-gradient(135deg, #10b981, #059669); }

.wf-node-title {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.wf-preset-badge {
  font-size: 10px;
  padding: 1px 5px;
  border-radius: 4px;
  background: rgba(255, 255, 255, 0.22);
}

.wf-node-body {
  padding: 12px;
  font-size: 13px;
  color: #334155;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  min-height: 44px;
}
.wf-node-summary {
  flex: 1;
  line-height: 1.4;
  word-break: break-word;
}
.wf-mode-tag {
  font-size: 11px;
  padding: 2px 6px;
  border-radius: 999px;
  background: #fef3c7;
  color: #b45309;
  flex-shrink: 0;
}

/* 分支容器与对称连接线（飞书经典布局） */
.wf-branch-wrap {
  display: flex;
  flex-direction: column;
  align-items: center;
  position: relative;
}
.wf-branch-toolbar {
  position: relative;
  z-index: 2;
  margin-bottom: -13px;
}
.wf-branch-add-btn {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  padding: 3px 12px;
  border-radius: 9999px;
  border: 1px solid #cbd5e1;
  background: #ffffff;
  color: #3370ff;
  font-size: 12px;
  font-weight: 500;
  cursor: pointer;
  box-shadow: 0 2px 6px rgba(15, 23, 42, 0.06);
  transition: all 0.15s;
}
.wf-branch-add-btn:hover {
  border-color: #3370ff;
  background: #f0f5ff;
}

.wf-branches-row {
  display: flex;
  align-items: stretch;
  position: relative;
}

.wf-branch-col {
  display: flex;
  flex-direction: column;
  align-items: center;
  position: relative;
  padding: 26px 24px 0;
}
.wf-branch-tail {
  flex: 1 1 auto;
  width: 2px;
  min-height: 16px;
  background: #cbd5e1;
}
/* 顶横线与底横线 */
.wf-branch-col::before,
.wf-branch-col::after {
  content: '';
  position: absolute;
  left: 0;
  right: 0;
  height: 2px;
  background: #cbd5e1;
}
.wf-branch-col::before { top: 0; }
.wf-branch-col::after { bottom: 0; }
.wf-branch-col.is-first::before,
.wf-branch-col.is-first::after { left: 50%; }
.wf-branch-col.is-last::before,
.wf-branch-col.is-last::after { right: 50%; }

/* 顶部连接到卡片的竖线 + 底部延伸到底横线的竖线 */
.wf-branch-col > .wf-cond-card::before {
  content: '';
  position: absolute;
  top: -26px;
  left: 50%;
  width: 2px;
  height: 26px;
  background: #cbd5e1;
  transform: translateX(-50%);
}

.wf-cond-card {
  position: relative;
  width: 216px;
  border-radius: 10px;
  background: #ffffff;
  border: 1.5px solid #e2e8f0;
  box-shadow: 0 2px 8px rgba(15, 23, 42, 0.04);
  cursor: pointer;
  transition: all 0.18s;
}
.wf-cond-card:hover {
  border-color: #06b6d4;
  box-shadow: 0 6px 14px rgba(6, 182, 212, 0.12);
}
.wf-cond-card.is-parallel:hover {
  border-color: #8b5cf6;
}
.wf-cond-card.is-selected {
  border-color: #3370ff;
  box-shadow: 0 0 0 3px rgba(51, 112, 255, 0.16);
}
.wf-cond-card.is-error {
  border-color: #ef4444;
}

.wf-cond-header {
  display: flex;
  align-items: center;
  gap: 6px;
  padding: 7px 10px;
  border-bottom: 1px solid #f1f5f9;
}
.wf-cond-title {
  flex: 1;
  font-size: 13px;
  font-weight: 600;
  color: #0f766e;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.wf-cond-card.is-parallel .wf-cond-title {
  color: #6d28d9;
}
.wf-cond-prio {
  font-size: 11px;
  color: #64748b;
  background: #f1f5f9;
  padding: 1px 6px;
  border-radius: 4px;
}
.wf-cond-prio.is-default {
  color: #0369a1;
  background: #e0f2fe;
}
.wf-cond-body {
  padding: 10px;
  font-size: 12px;
  color: #475569;
  line-height: 1.45;
  min-height: 40px;
}

.wf-card-del {
  border: none;
  background: transparent;
  color: #94a3b8;
  cursor: pointer;
  padding: 2px;
  display: inline-flex;
  align-items: center;
  border-radius: 4px;
  opacity: 0;
  transition: opacity 0.15s, background 0.15s;
}
.wf-card-del.is-light {
  color: rgba(255, 255, 255, 0.85);
}
.wf-node-card:hover .wf-card-del,
.wf-cond-card:hover .wf-card-del {
  opacity: 1;
}
.wf-card-del:hover {
  background: rgba(0, 0, 0, 0.12);
}

/* 运行态流转状态高亮 */
.wf-node-card.is-run-done {
  border-color: #10b981;
  box-shadow: 0 2px 10px rgba(16, 185, 129, 0.18);
}
.wf-node-card.is-run-done .wf-node-header {
  background: #10b981;
}
.wf-node-card.is-run-active {
  border-color: var(--el-color-primary, #409eff);
  box-shadow: 0 0 0 4px var(--el-color-primary-light-8, rgba(64, 158, 255, 0.25));
}
.wf-node-card.is-run-active .wf-node-header {
  background: var(--el-color-primary, #409eff);
}
.wf-node-card.is-run-rejected {
  border-color: #ef4444;
  box-shadow: 0 2px 10px rgba(239, 68, 68, 0.22);
}
.wf-node-card.is-run-rejected .wf-node-header {
  background: #ef4444;
}
.wf-node-card.is-run-pending {
  opacity: 0.58;
  border-style: dashed;
}
.wf-run-badge {
  font-size: 10px;
  line-height: 1;
  padding: 2px 6px;
  border-radius: 9999px;
  background: rgba(255, 255, 255, 0.24);
  color: #ffffff;
  font-weight: 600;
  flex-shrink: 0;
}
</style>
