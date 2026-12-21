<script setup lang="ts">
/**
 * 单据专属页面壳（新建 / 编辑页复用）：顶部固定操作栏（返回、标题、单号、状态徽标、操作按钮）+ 可滚动内容区。
 * 页面内容由默认插槽提供，各单据在表单组件内自行渲染表头卡片、明细页签与合计栏。
 */
import { computed } from 'vue'
import { ArrowLeft } from '@element-plus/icons-vue'

export type DocFormPageStatusType = 'primary' | 'success' | 'warning' | 'danger' | 'info'

export interface DocFormPageBadge {
  label: string
  type?: DocFormPageStatusType
  effect?: 'dark' | 'light' | 'plain'
}

const props = withDefaults(
  defineProps<{
    title: string
    mode?: 'create' | 'edit' | 'view'
    billNo?: string
    loading?: boolean
    docStatus?: string
    execLabel?: string
    execTagType?: DocFormPageStatusType
    changeLabel?: string
    changeTagType?: DocFormPageStatusType
    closed?: boolean
    badges?: DocFormPageBadge[]
  }>(),
  {
    mode: 'create',
    billNo: '',
    loading: false,
    docStatus: '',
    execLabel: '',
    execTagType: 'info',
    changeLabel: '',
    changeTagType: 'warning',
    closed: false,
    badges: () => [],
  },
)

const emit = defineEmits<{
  (e: 'back'): void
}>()

const DOC_STATUS_MAP: Record<string, { label: string; type: DocFormPageStatusType }> = {
  draft: { label: '草稿', type: 'info' },
  pending: { label: '审批中', type: 'warning' },
  approved: { label: '已审核', type: 'success' },
  rejected: { label: '已驳回', type: 'danger' },
  voided: { label: '已作废', type: 'info' },
}

const docStatusMeta = computed(() => {
  if (!props.docStatus) return null
  return DOC_STATUS_MAP[props.docStatus] || { label: props.docStatus, type: 'info' as DocFormPageStatusType }
})
</script>

<template>
  <div v-loading="loading" class="erp-doc-form-page flex h-full min-h-0 flex-col bg-slate-50/70">
    <div class="shrink-0 border-b border-gray-200 bg-white px-5 py-3 shadow-2xs">
      <div class="flex flex-wrap items-center justify-between gap-3">
        <div class="flex min-w-0 flex-wrap items-center gap-2">
          <el-button text :icon="ArrowLeft" class="!px-2" title="返回列表" @click="emit('back')" />
          <span class="text-base font-semibold text-gray-900">{{ title }}</span>
          <span
            v-if="billNo"
            class="rounded bg-slate-100 px-2 py-0.5 font-mono text-xs font-semibold text-slate-700"
          >
            {{ billNo }}
          </span>
          <el-tag v-if="mode === 'create'" size="small" type="primary" effect="plain">新建</el-tag>
          <el-tag v-else-if="mode === 'edit'" size="small" type="warning" effect="plain">编辑中</el-tag>
          <el-tag v-else-if="mode === 'view'" size="small" type="info" effect="plain">查看</el-tag>
          <el-tag v-if="docStatusMeta" :type="docStatusMeta.type" size="small">{{ docStatusMeta.label }}</el-tag>
          <el-tag v-if="execLabel" :type="execTagType" size="small" effect="plain">{{ execLabel }}</el-tag>
          <el-tag v-if="changeLabel" :type="changeTagType" size="small" effect="light">{{ changeLabel }}</el-tag>
          <el-tag v-if="closed" type="info" size="small" effect="dark">已关闭</el-tag>
          <el-tag
            v-for="(b, idx) in badges"
            :key="idx"
            :type="b.type || 'info'"
            :effect="b.effect || 'plain'"
            size="small"
          >
            {{ b.label }}
          </el-tag>
        </div>
        <div class="flex flex-wrap items-center gap-2">
          <slot name="actions" />
        </div>
      </div>
    </div>

    <div class="min-h-0 flex-1 overflow-y-auto px-5 py-4">
      <slot />
    </div>
  </div>
</template>
