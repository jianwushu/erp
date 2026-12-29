<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import { ElMessage } from 'element-plus'
import { ArrowLeft, Check, DocumentAdd } from '@element-plus/icons-vue'
import {
  getDefinition,
  getInstanceDetail,
  getOrgOptions,
  predictPath,
  resubmitInstance,
  startInstance,
  type FlowNode,
  type FormField,
  type OrgOptions,
  type PredictedStep,
  type WfDefinition,
} from '@/modules/workflow/api'
import { useAuthStore } from '@/kernel/stores/auth'
import { useTabActions } from '@/kernel/composables/useTabs'
import ProcessTimeline from '@/modules/workflow/components/doc/ProcessTimeline.vue'
import WorkflowDocument from '@/modules/workflow/components/doc/WorkflowDocument.vue'

const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const auth = useAuthStore()
const tabActions = useTabActions()
const defId = computed(() => String(route.query.defId || ''))
const draftId = computed(() => String(route.query.draftId || ''))
const resubmitId = computed(() => String(route.query.resubmitId || ''))
const editingDraftId = ref('')
const sourceInstanceId = ref('')

const loading = ref(false)
const predicting = ref(false)
const submitting = ref(false)
const def = ref<WfDefinition | null>(null)
const snapshotForm = ref<FormField[] | null>(null)
const snapshotFlow = ref<FlowNode | null>(null)
const activeFormFields = computed<FormField[]>(() =>
  snapshotForm.value !== null ? snapshotForm.value : def.value?.publishedForm || [],
)
const activeFlowTree = computed<FlowNode | null>(() =>
  snapshotFlow.value !== null ? snapshotFlow.value : def.value?.publishedFlow || null,
)
const title = ref('')
const summary = ref('')
const formData = ref<Record<string, any>>({})
const selfAssignees = ref<Record<string, string[]>>({})
const predicted = ref<PredictedStep[]>([])
const org = ref<OrgOptions>({ users: [], roles: [], depts: [] })

const selfSelectNodes = computed(() => {
  const result: Array<{ id: string; name: string }> = []
  const seen = new Set<string>()
  const walk = (n: FlowNode | null | undefined) => {
    for (let cur = n; cur; cur = cur.next) {
      if ((cur.type === 'approve' || cur.type === 'cc') && cur.approver?.type === 'initiator_self' && !seen.has(cur.id)) {
        seen.add(cur.id)
        result.push({ id: cur.id, name: cur.name })
      }
      if (cur.branches) {
        for (const br of cur.branches) walk(br.next)
      }
    }
  }
  walk(activeFlowTree.value)
  return result
})

let predictTimer: number | null = null
function schedulePredict() {
  if (!def.value) return
  if (predictTimer) window.clearTimeout(predictTimer)
  predictTimer = window.setTimeout(async () => {
    if (!def.value) return
    predicting.value = true
    try {
      predicted.value = (await predictPath(def.value.id, formData.value, false)) || []
    } catch {
      // 忽略预览异常
    } finally {
      predicting.value = false
    }
  }, 300)
}

watch(formData, schedulePredict, { deep: true })

async function loadPage() {
  if (!defId.value && !draftId.value && !resubmitId.value) {
    router.replace('/workflow/apply')
    return
  }
  loading.value = true
  snapshotForm.value = null
  snapshotFlow.value = null
  editingDraftId.value = ''
  sourceInstanceId.value = ''
  selfAssignees.value = {}
  try {
    const existingId = resubmitId.value || draftId.value
    if (existingId) {
      const [detail, o] = await Promise.all([getInstanceDetail(existingId), getOrgOptions()])
      const inst = detail.instance
      if (inst.bizType || inst.bizId) {
        ElMessage.warning(t('workflow.apply.bizResubmitNotAllowed'))
        router.replace({ path: '/workflow/instances/detail', query: { id: inst.id } })
        return
      }
      const d = await getDefinition(inst.defId)
      def.value = d
      org.value = o
      if (draftId.value && !resubmitId.value) editingDraftId.value = inst.id
      sourceInstanceId.value = inst.id
      if (resubmitId.value) {
        snapshotForm.value = inst.formSnapshot || d.publishedForm || []
        snapshotFlow.value = inst.flowSnapshot || d.publishedFlow || null
      }
      title.value = inst.title || d.name
      summary.value = inst.summary || ''
      const init: Record<string, any> = {}
      for (const f of activeFormFields.value) {
        if (f.defaultValue !== undefined) init[f.key] = f.defaultValue
        else if (f.type === 'subtable') init[f.key] = []
        else if (f.type === 'attachment') init[f.key] = []
      }
      formData.value = { ...init, ...(inst.formData || {}) }
      schedulePredict()
      return
    }
    const [d, o] = await Promise.all([getDefinition(defId.value), getOrgOptions()])
    def.value = d
    org.value = o
    title.value = d.name
    summary.value = ''
    const init: Record<string, any> = {}
    for (const f of d.publishedForm || []) {
      if (f.defaultValue !== undefined) init[f.key] = f.defaultValue
      else if (f.type === 'subtable') init[f.key] = []
      else if (f.type === 'attachment') init[f.key] = []
    }
    formData.value = init
    schedulePredict()
  } finally {
    loading.value = false
  }
}

watch([defId, draftId, resubmitId], loadPage, { immediate: true })

function validateRequired(): boolean {
  for (const f of activeFormFields.value) {
    if (!f.required || f.readonly || f.hidden) continue
    const v = formData.value[f.key]
    if (v === undefined || v === null || v === '' || (Array.isArray(v) && v.length === 0)) {
      ElMessage.warning(t('workflow.apply.requiredTip', { label: f.label }))
      return false
    }
  }
  for (const n of selfSelectNodes.value) {
    if (!selfAssignees.value[n.id]?.length) {
      ElMessage.warning(t('workflow.apply.selfAssigneesRequired', { nodeName: n.name }))
      return false
    }
  }
  return true
}

function goBack() {
  const target = draftId.value || resubmitId.value ? '/workflow/center?tab=mine' : '/workflow/apply'
  if (tabActions) {
    tabActions.closeRouteTab(route.path, target)
  } else {
    router.push(target)
  }
}

function exitToCenter() {
  const target = '/workflow/center?tab=mine'
  if (tabActions) {
    tabActions.closeRouteTab(route.path, target)
  } else {
    router.push(target)
  }
}

async function submit(saveAsDraft: boolean) {
  if (!def.value) return
  if (!saveAsDraft && !validateRequired()) return
  submitting.value = true
  const assigneesPayload = Object.keys(selfAssignees.value).length ? selfAssignees.value : undefined
  try {
    if (resubmitId.value && !saveAsDraft) {
      await resubmitInstance(resubmitId.value, {
        title: title.value.trim() || def.value.name,
        summary: summary.value.trim(),
        formData: formData.value,
        selfAssignees: assigneesPayload,
      })
      ElMessage.success(t('workflow.apply.resubmitted'))
      exitToCenter()
      return
    }
    await startInstance({
      defId: def.value.id,
      draftId: editingDraftId.value || undefined,
      title: title.value.trim() || def.value.name,
      summary: summary.value.trim(),
      formData: formData.value,
      selfAssignees: assigneesPayload,
      saveAsDraft,
    })
    ElMessage.success(saveAsDraft ? t('workflow.apply.draftSaved') : t('workflow.apply.submitted'))
    exitToCenter()
  } finally {
    submitting.value = false
  }
}
</script>

<template>
  <div v-loading="loading" class="p-3 sm:p-5">
    <div class="sticky top-0 z-10 -mx-3 sm:-mx-5 -mt-3 sm:-mt-5 mb-4 flex flex-wrap items-center justify-between gap-3 border-b border-slate-200 bg-white/95 backdrop-blur px-3 sm:px-5 py-3">
      <div class="flex items-center gap-2.5 sm:gap-3 min-w-0">
        <el-button size="small" :icon="ArrowLeft" @click="goBack">{{ t('workflow.common.back') }}</el-button>
        <div class="min-w-0">
          <h2 class="text-base font-bold text-slate-800 truncate">{{ def?.name || t('workflow.apply.createTitle') }}</h2>
          <p v-if="def?.description" class="text-xs text-slate-400 truncate">{{ def.description }}</p>
        </div>
      </div>
      <div class="flex items-center gap-2 shrink-0">
        <el-button v-if="!resubmitId" :icon="DocumentAdd" :loading="submitting" @click="submit(true)">{{ t('workflow.apply.saveDraft') }}</el-button>
        <el-button type="primary" :icon="Check" :loading="submitting" @click="submit(false)">
          {{ resubmitId ? t('workflow.apply.resubmitApply') : t('workflow.apply.submitApply') }}
        </el-button>
      </div>
    </div>

    <div v-if="def" class="grid grid-cols-1 gap-4 sm:gap-5 lg:grid-cols-12">
      <!-- 左侧：单据标题 + 统一单据表单（含预加载指标、明细子表、附件） -->
      <div class="space-y-4 lg:col-span-8">
        <section class="rounded-xl border border-slate-200 bg-white px-3.5 sm:px-5 py-4 shadow-2xs">
          <div class="grid grid-cols-1 gap-3 sm:grid-cols-2">
            <div>
              <label class="mb-1 block text-xs font-medium text-slate-500">{{ t('workflow.apply.applyTitle') }}</label>
              <el-input v-model="title" :placeholder="t('workflow.apply.applyTitlePlaceholder')" />
            </div>
            <div>
              <label class="mb-1 block text-xs font-medium text-slate-500">{{ t('workflow.apply.summary') }}</label>
              <el-input v-model="summary" :placeholder="t('workflow.apply.summaryPlaceholder')" />
            </div>
          </div>
        </section>

        <WorkflowDocument
          v-model="formData"
          :fields="activeFormFields"
          mode="create"
          :def-code="def.code"
          :biz-type="def.bizType"
          :instance-id="sourceInstanceId"
          :users="org.users"
          :depts="org.depts"
        />

        <!-- 发起人自选审批人区块 -->
        <section
          v-if="selfSelectNodes.length > 0"
          class="rounded-xl border border-slate-200 bg-white px-3.5 sm:px-5 py-4 shadow-2xs"
        >
          <div class="mb-3 flex items-center gap-2 border-b border-slate-100 pb-2">
            <span class="h-3.5 w-1 rounded-full bg-[var(--el-color-primary)]" />
            <span class="text-sm font-semibold text-slate-800">{{ t('workflow.apply.selfAssigneesTitle') }}</span>
          </div>
          <div class="grid grid-cols-1 gap-3 sm:grid-cols-2">
            <div v-for="node in selfSelectNodes" :key="node.id">
              <label class="mb-1 flex items-center gap-1 text-xs font-medium text-slate-500">
                <span class="text-red-500">*</span>
                <span>{{ node.name }}</span>
              </label>
              <el-select
                v-model="selfAssignees[node.id]"
                multiple
                filterable
                :placeholder="t('workflow.apply.selfAssigneesPlaceholder')"
                class="w-full"
              >
                <el-option v-for="u in org.users" :key="u.id" :label="u.nickname || u.username" :value="u.id" />
              </el-select>
            </div>
          </div>
        </section>
      </div>

      <!-- 右侧：实时预测审批流程明细（大屏吸顶跟随） -->
      <div class="lg:col-span-4 lg:self-start lg:sticky lg:top-16">
        <ProcessTimeline
          :predicted-path="predicted"
          :loading="predicting"
          :initiator-name="auth.user?.nickname || auth.user?.username || ''"
          :flow-tree="activeFlowTree"
          :users="org.users"
          :roles="org.roles"
          instance-status="draft"
        />
      </div>
    </div>
  </div>
</template>
