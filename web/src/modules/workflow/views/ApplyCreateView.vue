<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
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

const route = useRoute()
const router = useRouter()
const auth = useAuthStore()
const tabActions = useTabActions()
const defId = String(route.query.defId || '')
const draftId = String(route.query.draftId || '')
const resubmitId = String(route.query.resubmitId || '')
const editingDraftId = ref(draftId)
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
const predicted = ref<PredictedStep[]>([])
const org = ref<OrgOptions>({ users: [], roles: [], depts: [] })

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

onMounted(async () => {
  if (!defId && !draftId && !resubmitId) {
    router.replace('/workflow/apply')
    return
  }
  loading.value = true
  try {
    const existingId = resubmitId || draftId
    if (existingId) {
      const [detail, o] = await Promise.all([getInstanceDetail(existingId), getOrgOptions()])
      const inst = detail.instance
      const d = await getDefinition(inst.defId)
      def.value = d
      org.value = o
      if (draftId && !resubmitId) editingDraftId.value = inst.id
      sourceInstanceId.value = inst.id
      if (resubmitId) {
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
    const [d, o] = await Promise.all([getDefinition(defId), getOrgOptions()])
    def.value = d
    org.value = o
    title.value = d.name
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
})

function validateRequired(): boolean {
  for (const f of activeFormFields.value) {
    if (!f.required || f.readonly) continue
    const v = formData.value[f.key]
    if (v === undefined || v === null || v === '' || (Array.isArray(v) && v.length === 0)) {
      ElMessage.warning(`请填写必填项「${f.label}」`)
      return false
    }
  }
  return true
}

function goBack() {
  const target = draftId || resubmitId ? '/workflow/center?tab=mine' : '/workflow/apply'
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
  try {
    if (resubmitId && !saveAsDraft) {
      await resubmitInstance(resubmitId, {
        title: title.value.trim() || def.value.name,
        summary: summary.value.trim(),
        formData: formData.value,
      })
      ElMessage.success('已重新提交审批')
      exitToCenter()
      return
    }
    await startInstance({
      defId: def.value.id,
      draftId: editingDraftId.value || undefined,
      title: title.value.trim() || def.value.name,
      summary: summary.value.trim(),
      formData: formData.value,
      saveAsDraft,
    })
    ElMessage.success(saveAsDraft ? '已暂存草稿' : '审批申请已提交')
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
        <el-button size="small" :icon="ArrowLeft" @click="goBack">返回</el-button>
        <div class="min-w-0">
          <h2 class="text-base font-bold text-slate-800 truncate">{{ def?.name || '填写申请' }}</h2>
          <p v-if="def?.description" class="text-xs text-slate-400 truncate">{{ def.description }}</p>
        </div>
      </div>
      <div class="flex items-center gap-2 shrink-0">
        <el-button v-if="!resubmitId" :icon="DocumentAdd" :loading="submitting" @click="submit(true)">暂存草稿</el-button>
        <el-button type="primary" :icon="Check" :loading="submitting" @click="submit(false)">
          {{ resubmitId ? '重新提交' : '提交申请' }}
        </el-button>
      </div>
    </div>

    <div v-if="def" class="grid grid-cols-1 gap-4 sm:gap-5 lg:grid-cols-12">
      <!-- 左侧：单据标题 + 统一单据表单（含预加载指标、明细子表、附件） -->
      <div class="space-y-4 lg:col-span-8">
        <section class="rounded-xl border border-slate-200 bg-white px-3.5 sm:px-5 py-4 shadow-2xs">
          <div class="grid grid-cols-1 gap-3 sm:grid-cols-2">
            <div>
              <label class="mb-1 block text-xs font-medium text-slate-500">申请标题</label>
              <el-input v-model="title" placeholder="请输入申请标题" />
            </div>
            <div>
              <label class="mb-1 block text-xs font-medium text-slate-500">简要说明（可选）</label>
              <el-input v-model="summary" placeholder="列表摘要展示用" />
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
