<script setup lang="ts">
/**
 * 单据专属页面壳（新建 / 编辑页复用）：顶部固定操作栏（返回、标题、单号、状态徽标、操作按钮）+ 可滚动内容区。
 * 页面内容由默认插槽提供，各单据在表单组件内自行渲染表头卡片、明细页签与合计栏。
 */
import { computed, onActivated, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute } from 'vue-router'
import { ArrowLeft, Guide, TopRight } from '@element-plus/icons-vue'
import { useTabActions } from '@/kernel'
import { PageTour, usePageTour, type TourStepConfig } from '@/kit'

export type DocFormPageStatusType = 'primary' | 'success' | 'warning' | 'danger' | 'info' | 'teal'

export interface DocFormPageTourCtx {
  pageEl: HTMLElement | null
  titleBarEl: HTMLElement | null
  actionsBarEl: HTMLElement | null
}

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
    /** 是否禁用默认单据范式引导 */
    disableTour?: boolean
    /** 业务自定义漫游引导唯一键（不传时复用全局默认 erp.doc.form） */
    tourKey?: string
    /** 业务自定义漫游引导版本号 */
    tourVersion?: number
    /** 业务自定义漫游引导步骤工厂（随业务页面 tour.ts 就近定义） */
    tourSteps?: (ctx: DocFormPageTourCtx) => TourStepConfig[]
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
    disableTour: false,
    tourKey: '',
    tourVersion: 1,
    tourSteps: undefined,
  },
)

const emit = defineEmits<{
  (e: 'back'): void
}>()

const { t } = useI18n()

const DOC_STATUS_TYPE_MAP: Record<string, { key: string; type: DocFormPageStatusType }> = {
  draft: { key: 'erpKit.status.draft', type: 'info' },
  pending: { key: 'erpKit.status.pending', type: 'warning' },
  approved: { key: 'erpKit.status.approvedSimple', type: 'success' },
  rejected: { key: 'erpKit.status.rejected', type: 'danger' },
  voided: { key: 'erpKit.status.voided', type: 'info' },
}

const primaryStatus = computed<DocFormPageStatusMeta | null>(() => {
  if (props.status?.label) return props.status
  if (!props.docStatus) return null
  const m = DOC_STATUS_TYPE_MAP[props.docStatus]
  return m ? { label: t(m.key), tagType: m.type } : { label: props.docStatus, tagType: 'info' }
})

const visibleSubStatus = computed<DocFormPageStatusMeta | null>(() => {
  if (!props.subStatus?.label) return null
  if (props.subStatus.label === primaryStatus.value?.label) return null
  return props.subStatus
})

const showClosedBadge = computed(() => {
  if (!props.closed) return false
  const closedText = t('erpKit.formPage.closed')
  if (primaryStatus.value?.label === closedText || visibleSubStatus.value?.label === closedText) {
    return false
  }
  return true
})

function badgeSemanticClass(type?: DocFormPageStatusType, label?: string): string {
  if (type === 'teal') return 'is-partial'
  if (type === 'success') return 'is-success'
  if (type === 'warning') {
    const low = label ? label.toLowerCase() : ''
    if (label && (label.includes('部分') || label.includes('在途') || low.includes('partial') || low.includes('transit'))) return 'is-partial'
    return 'is-warning'
  }
  if (type === 'danger') return 'is-danger'
  if (type === 'primary') return 'is-primary'
  return 'is-neutral'
}

const route = useRoute()
const ownPath = route.path
const setTabTitle = useTabActions()?.setTabTitle ?? null

const pageRef = ref<HTMLElement | null>(null)
const titleBarRef = ref<HTMLElement | null>(null)
const actionsBarRef = ref<HTMLElement | null>(null)

const docTour = usePageTour({
  key: props.tourKey || 'erp.doc.form',
  version: props.tourVersion ?? 1,
  autoStart: !props.disableTour,
  delay: 650,
  steps: () => {
    if (props.tourSteps) {
      return props.tourSteps({
        pageEl: pageRef.value,
        titleBarEl: titleBarRef.value,
        actionsBarEl: actionsBarRef.value,
      })
    }
    return [
      {
        target: () => titleBarRef.value,
        title: t('erpKit.formPage.tourTitleBarTitle'),
        description: t('erpKit.formPage.tourTitleBarDesc'),
        placement: 'bottom-start',
      },
      {
        target: () => pageRef.value?.querySelector<HTMLElement>('.erp-header-card') ?? null,
        title: t('erpKit.formPage.tourHeaderTitle'),
        description: t('erpKit.formPage.tourHeaderDesc'),
        placement: 'bottom',
      },
      {
        target: () => pageRef.value?.querySelector<HTMLElement>('.erp-detail-tabs-wrap') ?? null,
        title: t('erpKit.formPage.tourBodyTitle'),
        description: t('erpKit.formPage.tourBodyDesc'),
        placement: 'top',
      },
      {
        target: () => actionsBarRef.value,
        title: t('erpKit.formPage.tourActionsTitle'),
        description: t('erpKit.formPage.tourActionsDesc'),
        placement: 'bottom-end',
      },
    ]
  },
})

function syncTabTitle() {
  if (!setTabTitle || !props.title) return
  const prefix =
    props.mode === 'create'
      ? t('erpKit.formPage.modeCreate')
      : props.mode === 'view'
        ? t('erpKit.formPage.modeView')
        : t('erpKit.formPage.modeEdit')
  const base = `${prefix} ${props.title}`.trim()
  setTabTitle(ownPath, props.billNo ? `${base} · ${props.billNo}` : base)
}

watch(() => [props.title, props.mode, props.billNo] as const, syncTabTitle, { immediate: true })
onActivated(syncTabTitle)
</script>

<template>
  <div ref="pageRef" v-loading="loading" class="erp-doc-form-page flex h-full min-h-0 flex-col bg-[#f4f6f9]">
    <div class="shrink-0 border-b border-slate-200 bg-white/95 px-5 py-3 backdrop-blur-md">
      <div class="flex flex-wrap items-center justify-between gap-3">
        <div ref="titleBarRef" class="flex min-w-0 items-center gap-2.5">
          <el-button text :icon="ArrowLeft" class="!h-8 !w-8 !p-0 text-slate-600 hover:!bg-slate-100" :title="t('erpKit.formPage.backToList')" @click="emit('back')" />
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
            <span v-if="showClosedBadge" class="erp-status-badge is-neutral">
              <i class="dot" />{{ t('erpKit.formPage.closed') }}
            </span>
            <template v-if="sourceRef">
              <button
                type="button"
                class="inline-flex h-6 items-center gap-1 rounded-md border border-slate-200 bg-white px-2 text-xs text-slate-600 transition hover:border-blue-200 hover:bg-blue-50 hover:text-blue-600"
                :title="sourceRef.sourceLabel ? t('erpKit.formPage.openSourceBillWithSource', { label: sourceRef.label, source: sourceRef.sourceLabel }) : t('erpKit.formPage.openSourceBill', { label: sourceRef.label })"
                @click="sourceRef.onClick?.()"
              >
                <span>{{ t('erpKit.formPage.sourceBill') }}</span>
                <b class="font-mono font-semibold">{{ sourceRef.billNo }}</b>
                <el-icon :size="12"><TopRight /></el-icon>
              </button>
              <span v-if="sourceRef.sourceLabel" class="text-[11px] text-slate-500">{{ sourceRef.sourceLabel }}</span>
            </template>
            <span v-if="mode === 'create'" class="erp-status-badge is-primary">
              <i class="dot" />{{ t('erpKit.formPage.modeCreate') }}
            </span>
            <span v-else-if="mode === 'edit'" class="erp-status-badge is-editing">
              <i class="dot" />{{ t('erpKit.formPage.modeEditing') }}
            </span>
            <span v-else-if="!primaryStatus && !visibleSubStatus" class="erp-status-badge is-neutral">
              {{ t('erpKit.formPage.modeView') }}
            </span>
            <span v-if="mode !== 'view' && dirty" class="erp-dirty-flag">{{ t('erpKit.formPage.unsaved') }}</span>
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
        <div ref="actionsBarRef" class="flex flex-wrap items-center gap-2">
          <slot name="actions" />
          <el-tooltip v-if="!disableTour" :content="t('common.pageGuide')" placement="bottom">
            <el-button
              text
              circle
              :icon="Guide"
              class="!h-8 !w-8 text-slate-500 hover:!bg-slate-100 hover:text-blue-600"
              @click="docTour.start()"
            />
          </el-tooltip>
        </div>
      </div>
    </div>

    <div class="min-h-0 flex-1 overflow-y-auto px-6 py-4">
      <div class="mx-auto flex w-full max-w-[1560px] flex-col gap-3.5">
        <slot />
      </div>
    </div>

    <PageTour
      v-if="!disableTour"
      v-model="docTour.open.value"
      :steps="docTour.resolvedSteps.value"
      @finish="docTour.handleFinish"
      @close="docTour.handleClose"
    />
  </div>
</template>
