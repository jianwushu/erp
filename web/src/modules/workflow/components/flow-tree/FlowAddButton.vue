<script setup lang="ts">
import { ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { Connection, Cpu, Plus, Promotion, Share, User } from '@element-plus/icons-vue'
import type { NodePresetMeta, NodeType } from '@/modules/workflow/api'

const props = withDefaults(
  defineProps<{
    presets?: NodePresetMeta[]
    readonly?: boolean
    draggingNodeId?: string
    disableDrop?: boolean
  }>(),
  {
    presets: () => [],
    readonly: false,
    draggingNodeId: '',
    disableDrop: false,
  },
)

const emit = defineEmits<{
  (e: 'add', type: NodeType, preset?: NodePresetMeta): void
  (e: 'drop-node', dragNodeId: string): void
}>()

const { t } = useI18n()

const visible = ref(false)
const isDragOver = ref(false)

function pick(type: NodeType, preset?: NodePresetMeta) {
  visible.value = false
  emit('add', type, preset)
}

function onDragOver(ev: DragEvent) {
  if (props.readonly || props.disableDrop || !props.draggingNodeId) return
  ev.preventDefault()
  if (ev.dataTransfer) ev.dataTransfer.dropEffect = 'move'
  isDragOver.value = true
}

function onDragLeave() {
  isDragOver.value = false
}

function onDrop(ev: DragEvent) {
  isDragOver.value = false
  if (props.readonly || props.disableDrop) return
  ev.preventDefault()
  const id = ev.dataTransfer?.getData('text/plain') || props.draggingNodeId
  if (id) emit('drop-node', id)
}
</script>

<template>
  <div class="wf-add-wrap">
    <div class="wf-v-line" />
    <!-- 拖拽节点时的投放槽 -->
    <div
      v-if="!readonly && draggingNodeId && !disableDrop"
      class="wf-drop-slot"
      :class="{ 'is-over': isDragOver }"
      @dragover="onDragOver"
      @dragenter.prevent="onDragOver"
      @dragleave="onDragLeave"
      @drop="onDrop"
    >
      {{ isDragOver ? t('workflow.flow.dropRelease') : t('workflow.flow.dropHere') }}
    </div>

    <el-popover
      v-else-if="!readonly"
      v-model:visible="visible"
      placement="right"
      :width="presets.length ? 300 : 240"
      trigger="click"
      popper-class="wf-add-popover"
    >
      <template #reference>
        <button type="button" class="wf-add-btn" :title="t('workflow.flow.addNode')">
          <el-icon :size="14"><Plus /></el-icon>
        </button>
      </template>

      <div class="wf-add-menu">
        <div class="wf-add-group-title">{{ t('workflow.flow.basicNodes') }}</div>
        <div class="wf-add-grid">
          <button type="button" class="wf-add-item" @click="pick('approve')">
            <span class="wf-add-icon is-approve"><el-icon><User /></el-icon></span>
            <span>{{ t('workflow.nodeType.approve') }}</span>
          </button>
          <button type="button" class="wf-add-item" @click="pick('cc')">
            <span class="wf-add-icon is-cc"><el-icon><Promotion /></el-icon></span>
            <span>{{ t('workflow.nodeType.cc') }}</span>
          </button>
          <button type="button" class="wf-add-item" @click="pick('condition')">
            <span class="wf-add-icon is-cond"><el-icon><Share /></el-icon></span>
            <span>{{ t('workflow.nodeType.condition') }}</span>
          </button>
          <button type="button" class="wf-add-item" @click="pick('parallel')">
            <span class="wf-add-icon is-para"><el-icon><Connection /></el-icon></span>
            <span>{{ t('workflow.nodeType.parallel') }}</span>
          </button>
        </div>

        <template v-if="presets.length > 0">
          <div class="wf-add-group-title mt-3">{{ t('workflow.flow.customBizNodes') }}</div>
          <div class="wf-preset-list">
            <button
              v-for="p in presets"
              :key="p.key"
              type="button"
              class="wf-preset-item"
              @click="pick(p.nodeType, p)"
            >
              <span class="wf-add-icon" :class="p.nodeType === 'service' ? 'is-service' : 'is-biz'">
                <el-icon><Cpu v-if="p.nodeType === 'service'" /><User v-else /></el-icon>
              </span>
              <div class="wf-preset-info">
                <div class="wf-preset-name">{{ p.name }}</div>
                <div v-if="p.description" class="wf-preset-desc">{{ p.description }}</div>
              </div>
            </button>
          </div>
        </template>
      </div>
    </el-popover>
    <div class="wf-v-line" />
  </div>
</template>

<style scoped>
.wf-add-wrap {
  display: flex;
  flex-direction: column;
  align-items: center;
  position: relative;
}
.wf-v-line {
  width: 2px;
  height: 18px;
  background: #cbd5e1;
}
.wf-add-btn {
  width: 26px;
  height: 26px;
  border-radius: 9999px;
  border: none;
  background: #3370ff;
  color: #fff;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  cursor: pointer;
  box-shadow: 0 2px 8px rgba(51, 112, 255, 0.3);
  transition: transform 0.15s ease, background 0.15s ease;
}
.wf-add-btn:hover {
  transform: scale(1.12);
  background: #245bdb;
}
.wf-drop-slot {
  min-width: 124px;
  height: 30px;
  padding: 0 12px;
  border-radius: 9999px;
  border: 1.5px dashed #3370ff;
  background: rgba(51, 112, 255, 0.08);
  color: #3370ff;
  font-size: 12px;
  font-weight: 500;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  transition: all 0.15s ease;
}
.wf-drop-slot.is-over {
  background: #3370ff;
  color: #ffffff;
  transform: scale(1.06);
  box-shadow: 0 4px 12px rgba(51, 112, 255, 0.32);
}
.wf-add-group-title {
  font-size: 12px;
  font-weight: 600;
  color: #64748b;
  margin-bottom: 8px;
}
.wf-add-grid {
  display: grid;
  grid-template-columns: repeat(2, 1fr);
  gap: 8px;
}
.wf-add-item {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 8px 10px;
  border-radius: 8px;
  border: 1px solid #e2e8f0;
  background: #fff;
  cursor: pointer;
  font-size: 13px;
  color: #1e293b;
  transition: all 0.15s;
}
.wf-add-item:hover {
  border-color: #3370ff;
  background: #f0f5ff;
}
.wf-add-icon {
  width: 26px;
  height: 26px;
  border-radius: 6px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  color: #fff;
  flex-shrink: 0;
}
.wf-add-icon.is-approve { background: #f59e0b; }
.wf-add-icon.is-cc { background: #3b82f6; }
.wf-add-icon.is-cond { background: #06b6d4; }
.wf-add-icon.is-para { background: #8b5cf6; }
.wf-add-icon.is-service { background: #10b981; }
.wf-add-icon.is-biz { background: #6366f1; }

.wf-preset-list {
  display: flex;
  flex-direction: column;
  gap: 6px;
  max-height: 220px;
  overflow-y: auto;
}
.wf-preset-item {
  display: flex;
  align-items: center;
  gap: 10px;
  padding: 8px 10px;
  border-radius: 8px;
  border: 1px solid #e2e8f0;
  background: #fff;
  cursor: pointer;
  text-align: left;
  transition: all 0.15s;
}
.wf-preset-item:hover {
  border-color: #6366f1;
  background: #eef2ff;
}
.wf-preset-info {
  min-width: 0;
  flex: 1;
}
.wf-preset-name {
  font-size: 13px;
  font-weight: 500;
  color: #1e293b;
}
.wf-preset-desc {
  font-size: 11px;
  color: #64748b;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
</style>
