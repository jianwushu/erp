<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import {
  Check,
  Clock,
  Close,
  CopyDocument,
  Cpu,
  Document,
  Download,
  Flag,
  FullScreen,
  Promotion,
  User,
  View,
} from '@element-plus/icons-vue'
import {
  fetchAttachmentBlob,
  type ApproverType,
  type AttachmentRef,
  type FlowNode,
  type MultiMode,
  type PredictedStep,
  type RoleOption,
  type UserOption,
  type WfHistory,
  type WfTask,
} from '@/modules/workflow/api'
import FlowTreeCanvas from '@/modules/workflow/components/flow-tree/FlowTreeCanvas.vue'
import { formatDateTime } from '@/utils/time'

const props = withDefaults(
  defineProps<{
    histories?: WfHistory[]
    tasks?: WfTask[]
    predictedPath?: PredictedStep[]
    instanceId?: string
    instanceStatus?: string
    loading?: boolean
    initiatorName?: string
    flowTree?: FlowNode | null
    users?: UserOption[]
    roles?: RoleOption[]
  }>(),
  {
    histories: () => [],
    tasks: () => [],
    predictedPath: () => [],
    instanceId: '',
    instanceStatus: '',
    loading: false,
    initiatorName: '',
    flowTree: null,
    users: () => [],
    roles: () => [],
  },
)

const { t } = useI18n()

const displayMode = ref<'timeline' | 'tree'>('timeline')
const treeDialogVisible = ref(false)

/** 根据运行轨迹与待办任务计算每个流程节点的实时流转状态，供流程图树高亮渲染 */
const nodeStatuses = computed<Record<string, 'done' | 'active' | 'rejected' | 'pending'> | undefined>(() => {
  if (isPreview.value) return undefined
  let map: Record<string, 'done' | 'active' | 'rejected' | 'pending'> = { start: 'done' }
  for (const h of props.histories) {
    if (h.action === 'resubmit') {
      // 重新发起后重置历史驳回状态，按新一轮流转重新累计
      map = { start: 'done' }
      continue
    }
    if (!h.nodeId || h.action === 'remind') continue
    if (h.action === 'reject' || h.action === 'terminate') {
      map[h.nodeId] = 'rejected'
    } else {
      map[h.nodeId] = 'done'
    }
  }
  for (const t of pendingTasks.value) {
    if (t.nodeId) map[t.nodeId] = 'active'
  }
  return map
})

const isPreview = computed(() => !props.instanceId || props.instanceStatus === 'draft')
const isFinished = computed(() =>
  ['approved', 'rejected', 'withdrawn', 'terminated'].includes(props.instanceStatus || ''),
)

const mainHistories = computed(() => props.histories.filter((h) => h.action !== 'remind'))
const pendingTasks = computed(() => props.tasks.filter((t) => t.status === 'pending'))
const visitedNodeIds = computed(() => {
  const s = new Set<string>(['start'])
  for (const h of mainHistories.value) if (h.nodeId) s.add(h.nodeId)
  for (const t of pendingTasks.value) s.add(t.nodeId)
  return s
})

const upcomingSteps = computed(() => {
  if (props.instanceStatus && props.instanceStatus !== 'running' && props.instanceStatus !== 'draft') {
    return []
  }
  return props.predictedPath.filter((st) => !visitedNodeIds.value.has(st.nodeId))
})

const totalStepCount = computed(() => {
  if (isPreview.value) return upcomingSteps.value.length
  return mainHistories.value.length + pendingTasks.value.length + upcomingSteps.value.length
})

const doneStepCount = computed(() => mainHistories.value.length)

function latestRemindAt(t: WfTask): string {
  let latest = ''
  for (const h of props.histories) {
    if (h.action !== 'remind') continue
    if (h.nodeName && t.nodeName && !h.nodeName.includes(t.nodeName)) continue
    if (!latest || h.createdAt > latest) latest = h.createdAt
  }
  if (!latest) {
    for (const h of props.histories) {
      if (h.action === 'remind' && (!latest || h.createdAt > latest)) {
        latest = h.createdAt
      }
    }
  }
  return latest
}

const progressPercent = computed(() => {
  if (isPreview.value || totalStepCount.value === 0) return 0
  if (isFinished.value) return 100
  return Math.min(95, Math.round((doneStepCount.value / totalStepCount.value) * 100))
})

const actionLabelMap = computed<Record<string, string>>(() => ({
  submit: t('workflow.action.submit'),
  resubmit: t('workflow.action.resubmit'),
  approve: t('workflow.action.approve'),
  reject: t('workflow.action.reject'),
  withdraw: t('workflow.action.withdraw'),
  terminate: t('workflow.action.terminate'),
  transfer: t('workflow.action.transfer'),
  add_sign: t('workflow.action.add_sign'),
  cc: t('workflow.action.cc'),
  service: t('workflow.action.service'),
  auto_pass: t('workflow.action.auto_pass'),
  remind: t('workflow.action.remind'),
}))

const approverTypeLabelMap = computed<Record<ApproverType, string>>(() => ({
  user: t('workflow.timeline.approverType.user'),
  role: t('workflow.timeline.approverType.role'),
  dept_leader: t('workflow.timeline.approverType.dept_leader'),
  multi_dept_leader: t('workflow.timeline.approverType.multi_dept_leader'),
  form_field: t('workflow.timeline.approverType.form_field'),
  custom_resolver: t('workflow.timeline.approverType.custom_resolver'),
  initiator_self: t('workflow.timeline.approverType.initiator_self'),
}))

const multiModeLabelMap = computed<Record<MultiMode, string>>(() => ({
  any: t('workflow.timeline.multiMode.any'),
  all: t('workflow.timeline.multiMode.all'),
  percent: t('workflow.timeline.multiMode.percent'),
  sequential: t('workflow.timeline.multiMode.sequential'),
}))

function nodeTypeTag(type?: string): { label: string; type: 'primary' | 'success' | 'warning' | 'info' } {
  if (type === 'cc') return { label: t('workflow.timeline.tagCC'), type: 'warning' }
  if (type === 'service') return { label: t('workflow.timeline.tagService'), type: 'info' }
  return { label: t('workflow.timeline.tagApprove'), type: 'primary' }
}

function dotClass(action: string): string {
  if (action === 'reject' || action === 'terminate') return 'bg-red-500 text-white ring-red-100'
  if (action === 'withdraw') return 'bg-amber-500 text-white ring-amber-100'
  return 'bg-emerald-500 text-white ring-emerald-100'
}

function actionTagClass(action: string): string {
  if (action === 'reject' || action === 'terminate') return 'bg-red-50 text-red-600 border-red-100'
  if (action === 'withdraw') return 'bg-amber-50 text-amber-700 border-amber-100'
  if (action === 'approve' || action === 'auto_pass') return 'bg-emerald-50 text-emerald-700 border-emerald-100'
  return 'bg-slate-100 text-slate-600 border-slate-200/70'
}

function formatDuration(sec?: number): string {
  if (!sec || sec <= 0) return ''
  if (sec < 60) return t('workflow.timeline.durSec', { n: sec })
  const mins = Math.floor(sec / 60)
  if (mins < 60) return t('workflow.timeline.durMin', { n: mins })
  const hours = Math.floor(mins / 60)
  const remMins = mins % 60
  if (hours < 24) return remMins > 0 ? t('workflow.timeline.durHourMin', { h: hours, m: remMins }) : t('workflow.timeline.durHour', { h: hours })
  const days = Math.floor(hours / 24)
  const remHours = hours % 24
  return remHours > 0 ? t('workflow.timeline.durDayHour', { d: days, h: remHours }) : t('workflow.timeline.durDay', { d: days })
}

function canPreview(mime?: string): boolean {
  if (!mime) return false
  return mime.startsWith('image/') || mime === 'application/pdf'
}

async function openAttach(refItem: AttachmentRef, inline: boolean) {
  if (!props.instanceId) return
  const blob = await fetchAttachmentBlob(props.instanceId, refItem.fileId, inline)
  const url = URL.createObjectURL(blob)
  if (inline) {
    window.open(url, '_blank')
  } else {
    const a = document.createElement('a')
    a.href = url
    a.download = refItem.name || 'attachment'
    a.click()
  }
  setTimeout(() => URL.revokeObjectURL(url), 60_000)
}
</script>

<template>
  <div v-loading="loading" class="rounded-xl border border-slate-200 bg-white px-5 py-4 shadow-2xs">
    <!-- 顶部标题与进度摘要 -->
    <div class="mb-3.5 border-b border-slate-100 pb-3">
      <div class="flex items-center justify-between gap-2">
        <div class="flex items-center gap-2">
          <span class="h-3.5 w-1 rounded-full bg-emerald-500" />
          <span class="text-sm font-semibold text-slate-800">
            {{ isPreview ? t('workflow.timeline.previewTitle') : t('workflow.timeline.progressTitle') }}
          </span>
        </div>
        <div class="flex items-center gap-1.5">
          <el-radio-group v-if="flowTree" v-model="displayMode" size="small">
            <el-radio-button value="timeline">{{ t('workflow.timeline.modeTimeline') }}</el-radio-button>
            <el-radio-button value="tree">{{ t('workflow.timeline.modeTree') }}</el-radio-button>
          </el-radio-group>
          <span
            v-else-if="totalStepCount > 0"
            class="rounded-full bg-slate-100 px-2 py-0.5 text-[11px] font-medium text-slate-600"
          >
            {{ isPreview ? t('workflow.timeline.estimatedSteps', { count: totalStepCount }) : `${doneStepCount} / ${totalStepCount}` }}
          </span>
        </div>
      </div>

      <!-- 进行中 / 已完成时的进度条 -->
      <div v-if="!isPreview && totalStepCount > 0" class="mt-2.5">
        <el-progress
          :percentage="progressPercent"
          :stroke-width="5"
          :show-text="false"
          :status="
            instanceStatus === 'approved'
              ? 'success'
              : instanceStatus === 'rejected' || instanceStatus === 'terminated'
                ? 'exception'
                : undefined
          "
        />
      </div>
      <p v-else-if="isPreview" class="mt-1.5 text-[11px] text-slate-400">
        {{ t('workflow.timeline.previewHint') }}
      </p>
    </div>

    <!-- 树形流程图模式（复用流程定义画布，只读 + 流转状态高亮） -->
    <div v-if="displayMode === 'tree' && flowTree" class="space-y-2">
      <div class="flex flex-wrap items-center justify-between gap-2 text-[11px] text-slate-500">
        <div v-if="nodeStatuses" class="flex flex-wrap items-center gap-2.5">
          <span class="inline-flex items-center gap-1"><i class="inline-block h-2 w-2 rounded-full bg-emerald-500" />{{ t('workflow.timeline.legendDone') }}</span>
          <span class="inline-flex items-center gap-1"><i class="inline-block h-2 w-2 rounded-full bg-[var(--el-color-primary)]" />{{ t('workflow.timeline.legendActive') }}</span>
          <span class="inline-flex items-center gap-1"><i class="inline-block h-2 w-2 rounded-full bg-red-500" />{{ t('workflow.timeline.legendRejected') }}</span>
          <span class="inline-flex items-center gap-1"><i class="inline-block h-2 w-2 rounded-full bg-slate-300" />{{ t('workflow.timeline.legendPending') }}</span>
        </div>
        <span v-else class="text-slate-400">{{ t('workflow.timeline.readonlyBranchHint') }}</span>
        <el-button size="small" text type="primary" :icon="FullScreen" @click="treeDialogVisible = true">
          {{ t('workflow.timeline.zoomFull') }}
        </el-button>
      </div>
      <div class="h-[460px] rounded-lg border border-slate-200 overflow-hidden">
        <FlowTreeCanvas
          :model-value="flowTree"
          readonly
          :users="users"
          :roles="roles"
          :node-statuses="nodeStatuses"
        />
      </div>
    </div>

    <!-- 空状态 -->
    <div
      v-else-if="!mainHistories.length && !pendingTasks.length && !upcomingSteps.length"
      class="py-6 text-center text-xs text-slate-400"
    >
      {{ t('workflow.timeline.empty') }}
    </div>

    <!-- 节点时间轴 -->
    <div
      v-else
      class="relative space-y-3.5 pl-7 before:absolute before:top-2.5 before:bottom-2.5 before:left-[11px] before:w-[2px] before:bg-slate-200"
    >
      <!-- 预览模式：起始「发起申请」节点 -->
      <div v-if="isPreview" class="relative">
        <span
          class="absolute top-0.5 -left-7 flex h-6 w-6 items-center justify-center rounded-full bg-[var(--el-color-primary)] text-white ring-4 ring-[var(--el-color-primary-light-9)]"
        >
          <el-icon :size="12"><Promotion /></el-icon>
        </span>
        <div class="rounded-lg border border-slate-100 bg-slate-50 px-3 py-2">
          <div class="flex items-center justify-between gap-2">
            <span class="text-xs font-semibold text-slate-800">{{ t('workflow.timeline.startNode') }}</span>
            <span class="text-[10px] font-medium text-[var(--el-color-primary)]">{{ t('workflow.timeline.startTag') }}</span>
          </div>
          <div class="mt-0.5 text-[11px] text-slate-500">
            {{ initiatorName ? t('workflow.timeline.initiatorPrefix', { name: initiatorName }) : t('workflow.timeline.submitToStart') }}
          </div>
        </div>
      </div>

      <!-- 1. 已发生的审批轨迹（不含催办记录，催办聚合展示在当前待办卡片） -->
      <div v-for="h in mainHistories" :key="h.id" class="relative">
        <span
          class="absolute top-0.5 -left-7 flex h-6 w-6 items-center justify-center rounded-full ring-4"
          :class="dotClass(h.action)"
        >
          <el-icon :size="12">
            <Close v-if="h.action === 'reject' || h.action === 'terminate'" />
            <Check v-else />
          </el-icon>
        </span>

        <div class="rounded-lg border border-slate-100 bg-white px-3 py-2.5">
          <div class="flex flex-wrap items-center justify-between gap-1.5">
            <div class="flex items-center gap-1.5 min-w-0">
              <span class="text-xs font-semibold text-slate-800 truncate">{{ h.nodeName || t('workflow.timeline.defaultNodeName') }}</span>
              <span
                class="shrink-0 rounded border px-1.5 py-0.5 text-[10px] font-medium leading-none"
                :class="actionTagClass(h.action)"
              >
                {{ actionLabelMap[h.action] || h.action }}
              </span>
            </div>
            <span class="text-[11px] text-slate-400 tabular-nums">{{ formatDateTime(h.createdAt) }}</span>
          </div>

          <div class="mt-1 flex flex-wrap items-center justify-between gap-2 text-xs text-slate-600">
            <div class="flex items-center gap-1">
              <span>{{ h.operatorName || t('workflow.common.system') }}</span>
              <span v-if="h.targetInfo" class="text-slate-400">→ {{ h.targetInfo }}</span>
            </div>
            <span v-if="formatDuration(h.durationSec)" class="text-[11px] text-slate-400">
              {{ t('workflow.timeline.duration', { text: formatDuration(h.durationSec) }) }}
            </span>
          </div>

          <div v-if="h.comment" class="mt-1.5 rounded-md bg-slate-50 px-2.5 py-1.5 text-xs text-slate-700 leading-5">
            {{ h.comment }}
          </div>

          <div v-if="h.attachments?.length" class="mt-2 flex flex-wrap gap-1.5">
            <div
              v-for="att in h.attachments"
              :key="att.fileId"
              class="inline-flex items-center gap-1 rounded border border-slate-200 bg-slate-50 px-2 py-0.5 text-[11px] text-slate-700"
            >
              <el-icon class="text-[var(--el-color-primary)]"><Document /></el-icon>
              <span class="max-w-[140px] truncate">{{ att.name }}</span>
              <button
                v-if="instanceId && canPreview(att.mime)"
                type="button"
                class="ml-0.5 text-[var(--el-color-primary)] hover:underline cursor-pointer"
                :title="t('workflow.doc.preview')"
                @click="openAttach(att, true)"
              >
                <el-icon :size="12"><View /></el-icon>
              </button>
              <button
                v-if="instanceId"
                type="button"
                class="text-[var(--el-color-primary)] hover:underline cursor-pointer"
                :title="t('workflow.doc.download')"
                @click="openAttach(att, false)"
              >
                <el-icon :size="12"><Download /></el-icon>
              </button>
            </div>
          </div>
        </div>
      </div>

      <!-- 2. 当前待处理节点 -->
      <div v-for="tItem in pendingTasks" :key="tItem.id" class="relative">
        <span
          class="absolute top-0.5 -left-7 flex h-6 w-6 items-center justify-center rounded-full bg-[var(--el-color-primary)] text-white ring-4 ring-[var(--el-color-primary-light-8)]"
        >
          <el-icon :size="12"><Clock /></el-icon>
        </span>

        <div
          class="rounded-lg border px-3 py-2.5"
          :style="{
            borderColor: 'var(--el-color-primary-light-5)',
            backgroundColor: 'var(--el-color-primary-light-9)',
          }"
        >
          <div class="flex flex-wrap items-center justify-between gap-1.5">
            <div class="flex items-center gap-1.5">
              <span class="text-xs font-semibold text-slate-800">{{ tItem.nodeName }}</span>
              <el-tag size="small" effect="dark" class="!h-4 !px-1.5 !text-[10px]">{{ t('workflow.timeline.approving') }}</el-tag>
            </div>
            <span v-if="tItem.approveMode && multiModeLabelMap[tItem.approveMode]" class="text-[11px] text-slate-500">
              {{ multiModeLabelMap[tItem.approveMode] }}
            </span>
          </div>
          <div class="mt-1.5 flex flex-wrap items-center gap-x-3 gap-y-1 text-xs text-slate-600">
            <span>
              {{ t('workflow.timeline.assignee') }}<strong class="font-medium text-slate-800">{{ tItem.assigneeName }}</strong>
              <span v-if="tItem.originalAssigneeName" class="ml-1 text-slate-400">
                {{ t('workflow.timeline.delegatedFrom', { name: tItem.originalAssigneeName }) }}
              </span>
            </span>
            <span v-if="tItem.dueAt" class="text-[11px] text-amber-600">
              {{ t('workflow.timeline.dueAt', { time: formatDateTime(tItem.dueAt) }) }}
            </span>
            <span v-if="tItem.remindCount > 0" class="text-[11px] text-amber-600/90 tabular-nums">
              {{ t('workflow.timeline.remindedCount', { count: tItem.remindCount }) }}<template v-if="latestRemindAt(tItem)">{{ t('workflow.timeline.latestRemind', { time: formatDateTime(latestRemindAt(tItem)) }) }}</template>
            </span>
          </div>
        </div>
      </div>

      <!-- 3. 预测后续路径（清晰可读，不再整体发灰虚化） -->
      <div v-for="(st, idx) in upcomingSteps" :key="st.nodeId" class="relative">
        <span
          class="absolute top-0.5 -left-7 flex h-6 w-6 items-center justify-center rounded-full border-2 bg-white text-slate-500"
          :class="
            st.nodeType === 'cc'
              ? 'border-amber-300 text-amber-600'
              : st.nodeType === 'service'
                ? 'border-indigo-300 text-indigo-600'
                : 'border-slate-300 text-slate-500'
          "
        >
          <el-icon :size="12">
            <CopyDocument v-if="st.nodeType === 'cc'" />
            <Cpu v-else-if="st.nodeType === 'service'" />
            <User v-else />
          </el-icon>
        </span>

        <div class="rounded-lg border border-dashed border-slate-200 bg-slate-50/70 px-3 py-2">
          <div class="flex flex-wrap items-center justify-between gap-1.5">
            <div class="flex items-center gap-1.5 min-w-0">
              <span class="text-xs font-medium text-slate-800 truncate">{{ st.nodeName }}</span>
              <el-tag :type="nodeTypeTag(st.nodeType).type" size="small" effect="plain" class="!h-4 !px-1.5 !text-[10px]">
                {{ nodeTypeTag(st.nodeType).label }}
              </el-tag>
            </div>
            <span v-if="isPreview" class="text-[10px] text-slate-400">{{ t('workflow.timeline.stepIndex', { index: idx + 1 }) }}</span>
          </div>

          <div class="mt-1 flex flex-wrap items-center gap-1.5 text-[11px] text-slate-500">
            <span v-if="st.approverType && approverTypeLabelMap[st.approverType]">
              {{ approverTypeLabelMap[st.approverType] }}
            </span>
            <span
              v-if="st.nodeType === 'approve' && st.multiMode && multiModeLabelMap[st.multiMode]"
              class="rounded bg-white px-1.5 py-0.5 border border-slate-200 text-slate-600"
            >
              {{ multiModeLabelMap[st.multiMode] }}
            </span>
            <span
              v-if="st.branchName"
              class="rounded bg-blue-50 px-1.5 py-0.5 text-blue-600"
            >
              {{ t('workflow.timeline.branchPrefix', { name: st.branchName }) }}
            </span>
            <span v-if="!st.approverType && st.nodeType === 'cc'">{{ t('workflow.timeline.autoCC') }}</span>
            <span v-else-if="!st.approverType && st.nodeType === 'service'">{{ t('workflow.timeline.autoService') }}</span>
          </div>
        </div>
      </div>

      <!-- 4. 结束节点 -->
      <div class="relative">
        <span
          class="absolute top-0.5 -left-7 flex h-6 w-6 items-center justify-center rounded-full border-2"
          :class="
            instanceStatus === 'approved'
              ? 'border-emerald-500 bg-emerald-500 text-white'
              : instanceStatus === 'rejected' || instanceStatus === 'terminated'
                ? 'border-red-500 bg-red-500 text-white'
                : 'border-slate-300 bg-white text-slate-400'
          "
        >
          <el-icon :size="11"><Flag /></el-icon>
        </span>
        <div class="py-1 text-xs font-medium" :class="isFinished ? 'text-slate-700' : 'text-slate-400'">
          {{
            instanceStatus === 'approved'
              ? t('workflow.timeline.endApproved')
              : instanceStatus === 'rejected'
                ? t('workflow.timeline.endRejected')
                : instanceStatus === 'withdrawn'
                  ? t('workflow.timeline.endWithdrawn')
                  : instanceStatus === 'terminated'
                    ? t('workflow.timeline.endTerminated')
                    : t('workflow.timeline.endDefault')
          }}
        </div>
      </div>
    </div>

    <!-- 流程图放大预览弹窗 -->
    <el-dialog
      v-if="flowTree"
      v-model="treeDialogVisible"
      :title="t('workflow.timeline.treeDialogTitle')"
      width="min(1100px, 95vw)"
      append-to-body
    >
      <div class="h-[70vh] rounded-lg border border-slate-200 overflow-hidden">
        <FlowTreeCanvas
          :model-value="flowTree"
          readonly
          :users="users"
          :roles="roles"
          :node-statuses="nodeStatuses"
        />
      </div>
    </el-dialog>
  </div>
</template>
