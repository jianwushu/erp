<script setup lang="ts">
/**
 * 单据专属页面壳（新建 / 编辑页复用）：顶部固定操作栏（返回、标题、单号、状态徽标、操作按钮）+ 可滚动内容区。
 * 页面内容由默认插槽提供，各单据在表单组件内自行渲染表头卡片、明细页签与合计栏。
 */
import { computed, inject, onActivated, watch } from 'vue'
import { useRoute } from 'vue-router'
import { ArrowLeft, TopRight } from '@element-plus/icons-vue'

export type DocFormPageStatusType = 'primary' | 'success' | 'warning' | 'danger' | 'info' | 'teal'

export interface DocFormPageStatusMeta {
  label: string
  tagType?: DocFormPageStatusType
}

export interface DocFormPageBadge {
  label: string
  type?: DocFormPageStatusType
  effect?: 'dark' | 'light' | 'plain'
}

export interface DocFormPageSourceRef {
  label: string
  billNo: string
  sourceLabel?: string
  onClick?: () => void
}

const props = withDefaults(
  defineProps<{
    title: string
    mode?: 'create' | 'edit' | 'view'
    billNo?: string
    loading?: boolean
    /** 统一主状态（优先于 docStatus；与 docStatus 共用唯一主状态徽标位，避免重复渲染） */
    status?: DocFormPageStatusMeta | null
    /** 仅含基础审批态的简单单据可传原始 docStatus */
    docStatus?: string
    /** 独立业务副状态（如退料进度、价目时效、在途状态），与主状态分属不同维度时才传 */
    subStatus?: DocFormPageStatusMeta | null
    changeLabel?: string
    changeTagType?: DocFormPageStatusType
    closed?: boolean
    badges?: DocFormPageBadge[]
    /** 编辑态是否存在未保存更改 */
    dirty?: boolean
    /** 源单跳转胶囊 */
    sourceRef?: DocFormPageSourceRef | null
  }>(),
  {
    mode: 'create',
    billNo: '',
    loading: false,
    status: null,
    docStatus: '',
    subStatus: null,
    changeLabel: '',
    changeTagType: 'warning',
    closed: false,
    badges: () => [],
    dirty: false,
    sourceRef: null,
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

const primaryStatus = computed<DocFormPageStatusMeta | null>(() => {
  if (props.status?.label) return props.status
  if (!props.docStatus) return null
  const m = DOC_STATUS_MAP[props.docStatus]
  return m ? { label: m.label, tagType: m.type } : { label: props.docStatus, tagType: 'info' }
})

const visibleSubStatus = computed<DocFormPageStatusMeta | null>(() => {
  if (!props.subStatus?.label) return null
  if (props.subStatus.label === primaryStatus.value?.label) return null
  return props.subStatus
})

function badgeSemanticClass(type?: DocFormPageStatusType, label?: string): string {
  if (type === 'teal') return 'is-partial'
  if (type === 'success') return 'is-success'
  if (type === 'warning') {
    if (label && (label.includes('部分') || label.includes('在途'))) return 'is-partial'
    return 'is-warning'
  }
  if (type === 'danger') return 'is-danger'
  if (type === 'primary') return 'is-primary'
  return 'is-neutral'
}

const route = useRoute()
const ownPath = route.path
const setTabTitle = inject<((path: string, title: string) => void) | null>('erp:setTabTitle', null)

function syncTabTitle() {
  if (!setTabTitle || !props.title) return
  const prefix = props.mode === 'create' ? '新建' : props.mode === 'view' ? '查看' : '编辑'
  const base = `${prefix}${props.title}`
  setTabTitle(ownPath, props.billNo ? `${base} · ${props.billNo}` : base)
}

watch(() => [props.title, props.mode, props.billNo] as const, syncTabTitle, { immediate: true })
onActivated(syncTabTitle)
</script>

<template>
  <div v-loading="loading" class="erp-doc-form-page flex h-full min-h-0 flex-col bg-[#f4f6f9]">
    <div class="shrink-0 border-b border-slate-200 bg-white/95 px-5 py-3 backdrop-blur-md">
      <div class="flex flex-wrap items-center justify-between gap-3">
        <div class="flex min-w-0 items-center gap-2.5">
          <el-button text :icon="ArrowLeft" class="!h-8 !w-8 !p-0 text-slate-600 hover:!bg-slate-100" title="返回列表" @click="emit('back')" />
          <div class="flex flex-wrap items-center gap-2">
            <span class="text-[17px] font-semibold tracking-tight text-slate-900">{{ title }}</span>
            <span
              v-if="billNo"
              class="rounded-[5px] border border-slate-200 bg-slate-100 px-1.5 py-0.5 font-mono text-xs font-semibold text-slate-700"
            >
              {{ billNo }}
            </span>
            <span v-if="primaryStatus" class="erp-status-badge" :class="badgeSemanticClass(primaryStatus.tagType, primaryStatus.label)">
              <i class="dot" />{{ primaryStatus.label }}
            </span>
            <span v-if="visibleSubStatus" class="erp-status-badge" :class="badgeSemanticClass(visibleSubStatus.tagType, visibleSubStatus.label)">
              <i class="dot" />{{ visibleSubStatus.label }}
            </span>
            <span v-if="changeLabel" class="erp-status-badge" :class="badgeSemanticClass(changeTagType, changeLabel)">
              <i class="dot" />{{ changeLabel }}
            </span>
            <span v-if="closed" class="erp-status-badge is-neutral">
              <i class="dot" />已关闭
            </span>
            <template v-if="sourceRef">
              <button
                type="button"
                class="inline-flex h-6 items-center gap-1 rounded-md border border-slate-200 bg-white px-2 text-xs text-slate-600 transition hover:border-blue-200 hover:bg-blue-50 hover:text-blue-600"
                :title="`打开源单${sourceRef.label}${sourceRef.sourceLabel ? '（来源：' + sourceRef.sourceLabel + '）' : ''}`"
                @click="sourceRef.onClick?.()"
              >
                <span>源单</span>
                <b class="font-mono font-semibold">{{ sourceRef.billNo }}</b>
                <el-icon :size="12"><TopRight /></el-icon>
              </button>
              <span v-if="sourceRef.sourceLabel" class="text-[11px] text-slate-500">{{ sourceRef.sourceLabel }}</span>
            </template>
            <span v-if="mode === 'create'" class="erp-status-badge is-primary">
              <i class="dot" />新建
            </span>
            <span v-else-if="mode === 'edit'" class="erp-status-badge is-editing">
              <i class="dot" />编辑中
            </span>
            <span v-else-if="!primaryStatus && !visibleSubStatus" class="erp-status-badge is-neutral">
              查看
            </span>
            <span v-if="mode !== 'view' && dirty" class="erp-dirty-flag">未保存</span>
            <el-tag
              v-for="(b, idx) in badges"
              :key="idx"
              :type="b.type === 'teal' ? 'primary' : b.type || 'info'"
              :effect="b.effect || 'plain'"
              size="small"
            >
              {{ b.label }}
            </el-tag>
          </div>
        </div>
        <div class="flex flex-wrap items-center gap-2">
          <slot name="actions" />
        </div>
      </div>
    </div>

    <div class="min-h-0 flex-1 overflow-y-auto px-6 py-4">
      <div class="mx-auto flex w-full max-w-[1560px] flex-col gap-3.5">
        <slot />
      </div>
    </div>
  </div>
</template>
