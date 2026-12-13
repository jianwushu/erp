<script setup lang="ts">
import { computed, ref } from 'vue'

export interface FlowStepItem {
  key: string
  title: string
  description?: string
}

const props = withDefaults(
  defineProps<{
    title: string
    billNo?: string
    docStatus?: string
    execStatus?: string
    sourceChannel?: string
    aiConfirmed?: boolean
    closed?: boolean
    loading?: boolean
    showRightPanel?: boolean
    rightPanelTitle?: string
    steps?: FlowStepItem[]
    activeStep?: number
  }>(),
  {
    billNo: '',
    docStatus: 'draft',
    execStatus: '',
    sourceChannel: 'manual',
    aiConfirmed: true,
    closed: false,
    loading: false,
    showRightPanel: true,
    rightPanelTitle: '任务结果预览',
    steps: () => [
      { key: 'draft', title: '草稿录入' },
      { key: 'pending', title: '审批中' },
      { key: 'approved', title: '已审核' },
      { key: 'done', title: '执行完成' },
    ],
    activeStep: -1,
  },
)

const emit = defineEmits<{
  (e: 'back'): void
  (e: 'confirmAi'): void
  (e: 'openTrace'): void
}>()

const rightCollapsed = ref(false)

const computedStep = computed(() => {
  if (props.activeStep >= 0) return props.activeStep
  if (props.closed || props.execStatus === 'done') return 4
  switch (props.docStatus) {
    case 'draft':
    case 'rejected':
      return 0
    case 'pending':
      return 1
    case 'approved':
      return props.execStatus === 'partial' ? 3 : 2
    default:
      return 0
  }
})

const statusTagType = computed(() => {
  switch (props.docStatus) {
    case 'approved':
      return 'success'
    case 'pending':
      return 'warning'
    case 'rejected':
      return 'danger'
    default:
      return 'info'
  }
})

const statusLabel = computed(() => {
  const map: Record<string, string> = {
    draft: '草稿',
    pending: '审批中',
    rejected: '已驳回',
    approved: '已审核',
    voided: '已作废',
  }
  return map[props.docStatus] || props.docStatus
})

const isUnconfirmedAI = computed(
  () => props.sourceChannel === 'mcp' && !props.aiConfirmed && props.docStatus === 'draft',
)
</script>

<template>
  <div v-loading="loading" class="erp-doc-page flex flex-col gap-3 p-4">
    <!-- AI/MCP 未确认草稿警示横幅 -->
    <el-alert
      v-if="isUnconfirmedAI"
      type="warning"
      show-icon
      :closable="false"
      title="本草稿由 AI/MCP 自动生成，请核对明细与右侧预估结果后人工确认提交"
    >
      <template #default>
        <div class="mt-1 flex items-center gap-3">
          <span class="text-xs text-gray-600">AI 生成的单据无法自动提交审批，必须经过人工复核确认。</span>
          <el-button type="warning" size="small" @click="emit('confirmAi')">确认 AI 草稿</el-button>
        </div>
      </template>
    </el-alert>

    <!-- 顶部标题、状态、步骤条与操作栏 -->
    <el-card shadow="never" class="doc-header-card">
      <div class="flex flex-wrap items-center justify-between gap-3">
        <div class="flex items-center gap-2">
          <el-button size="small" @click="emit('back')">返回</el-button>
          <span class="text-base font-semibold text-gray-800">{{ title }}</span>
          <span v-if="billNo" class="font-mono text-sm text-gray-500">{{ billNo }}</span>
          <el-tag :type="statusTagType" size="small">{{ statusLabel }}</el-tag>
          <el-tag v-if="closed" type="info" size="small" effect="dark">已关闭</el-tag>
          <el-tag v-if="sourceChannel === 'mcp'" type="primary" size="small">AI 草稿</el-tag>
        </div>

        <div class="flex flex-wrap items-center gap-2">
          <slot name="actions" />
          <el-button v-if="billNo" size="small" @click="emit('openTrace')">全链路追溯</el-button>
          <el-button
            v-if="showRightPanel"
            size="small"
            @click="rightCollapsed = !rightCollapsed"
          >
            {{ rightCollapsed ? '展开右侧预览' : '收起右侧预览' }}
          </el-button>
        </div>
      </div>

      <div v-if="steps.length" class="mt-3 border-t border-gray-100 pt-3">
        <el-steps :active="computedStep" finish-status="success" simple>
          <el-step v-for="s in steps" :key="s.key" :title="s.title" />
        </el-steps>
      </div>
    </el-card>

    <!-- 主区 75% + 右侧预览面板 25% -->
    <div class="flex flex-col gap-3 lg:flex-row">
      <div class="min-w-0 flex-1 space-y-3">
        <el-card v-if="$slots.header" shadow="never">
          <slot name="header" />
        </el-card>
        <el-card shadow="never">
          <slot />
        </el-card>
        <el-card v-if="$slots.footer" shadow="never">
          <slot name="footer" />
        </el-card>
      </div>

      <div
        v-if="showRightPanel && !rightCollapsed"
        class="w-full shrink-0 lg:w-[340px] xl:w-[380px]"
      >
        <el-card shadow="never" class="sticky top-4">
          <template #header>
            <div class="flex items-center justify-between">
              <span class="font-medium text-gray-700">{{ rightPanelTitle }}</span>
              <slot name="right-header" />
            </div>
          </template>
          <slot name="right" />
        </el-card>
      </div>
    </div>
  </div>
</template>
