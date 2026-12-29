<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import { ArrowLeft, Check, Close, Edit, Plus, RefreshRight, Switch } from '@element-plus/icons-vue'
import {
  getInstanceDetail,
  getOrgOptions,
  handleTask,
  remindInstance,
  withdrawInstance,
  type AttachmentRef,
  type InstanceDetail,
  type OrgOptions,
} from '@/modules/workflow/api'
import { useAuthStore } from '@/kernel/stores/auth'
import { useTabActions } from '@/kernel/composables/useTabs'
import AttachmentField from '@/modules/workflow/components/doc/AttachmentField.vue'
import ProcessTimeline from '@/modules/workflow/components/doc/ProcessTimeline.vue'
import WorkflowDocument from '@/modules/workflow/components/doc/WorkflowDocument.vue'

const route = useRoute()
const router = useRouter()
const auth = useAuthStore()
const tabActions = useTabActions()

const instanceId = computed(() => String(route.query.id || ''))

const loading = ref(false)
const submitting = ref(false)
const detail = ref<InstanceDetail | null>(null)
const formDraft = ref<Record<string, any>>({})
const comment = ref('')
const commentFiles = ref<AttachmentRef[]>([])
const org = ref<OrgOptions>({ users: [], roles: [], depts: [] })

const extraMode = ref<'' | 'transfer' | 'add_sign'>('')
const targetUserId = ref('')
const addSignType = ref<'before' | 'after'>('before')
const addSignUsers = ref<string[]>([])

const statusMap: Record<string, { label: string; type: 'info' | 'primary' | 'success' | 'danger' | 'warning' }> = {
  draft: { label: '草稿', type: 'info' },
  running: { label: '审批中', type: 'primary' },
  approved: { label: '已通过', type: 'success' },
  rejected: { label: '已驳回', type: 'danger' },
  withdrawn: { label: '已撤回', type: 'warning' },
  terminated: { label: '已终止', type: 'info' },
}

const canHandle = computed(() => Boolean(detail.value?.currentTask && detail.value?.instance.status === 'running'))
const isInitiator = computed(() =>
  Boolean(detail.value?.instance.initiatorId && auth.user?.id && detail.value.instance.initiatorId === auth.user.id),
)
const canResubmit = computed(() =>
  Boolean(
    isInitiator.value &&
      (detail.value?.instance.status === 'rejected' || detail.value?.instance.status === 'withdrawn'),
  ),
)

async function load() {
  if (!instanceId.value) {
    router.replace('/workflow/center')
    return
  }
  loading.value = true
  try {
    const [d, o] = await Promise.all([
      getInstanceDetail(instanceId.value),
      org.value.users.length ? Promise.resolve(org.value) : getOrgOptions(),
    ])
    detail.value = d
    org.value = o
    if (d.instance.instNo) {
      tabActions?.setTabTitle(route.path, `审批详情 · ${d.instance.instNo}`)
    }
    formDraft.value = JSON.parse(JSON.stringify(d.instance.formData || {}))
    comment.value = ''
    commentFiles.value = []
  } finally {
    loading.value = false
  }
}

onMounted(load)
watch(instanceId, (id, prev) => {
  if (id && id !== prev) load()
})

function buildEditablePatch(): Record<string, any> | undefined {
  const perms = detail.value?.currentFieldPerms
  if (!perms) return undefined
  const patch: Record<string, any> = {}
  for (const [k, p] of Object.entries(perms)) {
    if (p === 'edit') patch[k] = formDraft.value[k]
  }
  return Object.keys(patch).length ? patch : undefined
}

async function doAction(action: 'approve' | 'reject') {
  if (!detail.value?.currentTask) return
  if (action === 'reject' && !comment.value.trim()) {
    ElMessage.warning('请填写驳回意见')
    return
  }
  submitting.value = true
  try {
    await handleTask(detail.value.currentTask.id, {
      action,
      comment: comment.value.trim(),
      attachments: commentFiles.value,
      formDataPatch: action === 'approve' ? buildEditablePatch() : undefined,
    })
    ElMessage.success(action === 'approve' ? '已同意' : '已驳回')
    await load()
  } finally {
    submitting.value = false
  }
}

async function confirmExtra() {
  if (!detail.value?.currentTask) return
  submitting.value = true
  try {
    if (extraMode.value === 'transfer') {
      if (!targetUserId.value) {
        ElMessage.warning('请选择转办人员')
        return
      }
      await handleTask(detail.value.currentTask.id, {
        action: 'transfer',
        comment: comment.value.trim(),
        targetUserId: targetUserId.value,
      })
      ElMessage.success('已转办')
    } else if (extraMode.value === 'add_sign') {
      if (!addSignUsers.value.length) {
        ElMessage.warning('请选择加签人员')
        return
      }
      await handleTask(detail.value.currentTask.id, {
        action: 'add_sign',
        comment: comment.value.trim(),
        addSignType: addSignType.value,
        addSignUsers: addSignUsers.value,
      })
      ElMessage.success('已加签')
    }
    extraMode.value = ''
    await load()
  } finally {
    submitting.value = false
  }
}

function goBack() {
  const from = typeof route.query.from === 'string' && route.query.from.startsWith('/') ? route.query.from : '/workflow/center'
  if (tabActions) {
    tabActions.closeRouteTab(route.path, from)
  } else {
    router.push(from)
  }
}

function onEditDraft() {
  if (!detail.value) return
  const target = `/workflow/apply/create?defId=${encodeURIComponent(detail.value.instance.defId)}&draftId=${encodeURIComponent(detail.value.instance.id)}`
  if (tabActions) {
    tabActions.closeRouteTab(route.path, target)
  } else {
    router.push(target)
  }
}

function onResubmit() {
  if (!detail.value) return
  const target = `/workflow/apply/create?defId=${encodeURIComponent(detail.value.instance.defId)}&resubmitId=${encodeURIComponent(detail.value.instance.id)}`
  if (tabActions) {
    tabActions.closeRouteTab(route.path, target)
  } else {
    router.push(target)
  }
}

async function onWithdraw() {
  if (!detail.value) return
  try {
    await ElMessageBox.confirm('确认撤回该审批申请？', '撤回确认', { type: 'warning' })
  } catch {
    return
  }
  await withdrawInstance(detail.value.instance.id, '发起人主动撤回')
  ElMessage.success('已撤回')
  await load()
}

async function onRemind() {
  if (!detail.value) return
  await remindInstance(detail.value.instance.id)
  ElMessage.success('已向当前审批人发送催办提醒')
}
</script>

<template>
  <div v-loading="loading" class="p-3 sm:p-5">
    <!-- 顶部吸顶标题与快捷操作栏 -->
    <div class="sticky top-0 z-10 -mx-3 sm:-mx-5 -mt-3 sm:-mt-5 mb-4 flex flex-wrap items-center justify-between gap-3 border-b border-slate-200 bg-white/95 backdrop-blur px-3 sm:px-5 py-3">
      <div class="flex flex-wrap items-center gap-2.5 min-w-0">
        <el-button size="small" :icon="ArrowLeft" @click="goBack">返回</el-button>
        <template v-if="detail">
          <h2 class="text-base font-bold text-slate-800 truncate max-w-[260px] sm:max-w-[420px]">
            {{ detail.instance.title }}
          </h2>
          <el-tag :type="statusMap[detail.instance.status]?.type || 'info'" size="small">
            {{ statusMap[detail.instance.status]?.label || detail.instance.status }}
          </el-tag>
          <span class="hidden sm:inline font-mono text-xs text-slate-400">{{ detail.instance.instNo }}</span>
        </template>
      </div>

      <div v-if="detail" class="flex flex-wrap items-center gap-2 shrink-0">
        <el-button
          v-if="detail.instance.status === 'draft' && isInitiator"
          size="small"
          type="primary"
          :icon="Edit"
          @click="onEditDraft"
        >
          继续编辑
        </el-button>
        <el-button
          v-if="canResubmit"
          size="small"
          type="primary"
          :icon="RefreshRight"
          @click="onResubmit"
        >
          重新发起
        </el-button>
        <template v-if="detail.instance.status === 'running' && isInitiator">
          <el-button size="small" @click="onRemind">催办</el-button>
          <el-button size="small" type="warning" plain @click="onWithdraw">撤回</el-button>
        </template>
      </div>
    </div>

    <div v-if="detail" class="grid grid-cols-1 gap-4 sm:gap-5 lg:grid-cols-12">
      <!-- 左侧：申请人信息 + 业务表单 + 审批处理区 -->
      <div class="space-y-4 lg:col-span-8">
        <WorkflowDocument
          v-model="formDraft"
          :fields="detail.instance.formSnapshot || []"
          :mode="canHandle ? 'approve' : 'view'"
          :field-perms="detail.currentFieldPerms"
          :instance-id="detail.instance.id"
          :users="org.users"
          :depts="org.depts"
          :applicant="{
            name: detail.instance.initiatorName,
            deptName: detail.instance.initiatorDeptName,
            instNo: detail.instance.instNo,
            startedAt: detail.instance.startedAt,
            status: detail.instance.status,
            bizType: detail.instance.bizType,
          }"
        />

        <!-- 当前审批处理区 -->
        <section
          v-if="canHandle"
          class="rounded-xl border border-[var(--el-color-primary-light-5)] bg-slate-50/70 dark:bg-slate-800/50 p-3.5 sm:p-4"
        >
          <div class="mb-2 text-sm font-semibold text-slate-800">
            当前审批处理 · {{ detail.currentTask?.nodeName }}
          </div>
          <el-input
            v-model="comment"
            type="textarea"
            :rows="3"
            placeholder="请输入审批意见（驳回时必填）"
          />
          <div class="mt-3">
            <AttachmentField v-model="commentFiles" :max-count="3" />
          </div>
          <div class="mt-4 flex flex-wrap items-center justify-end gap-2">
            <el-button :icon="Switch" @click="extraMode = 'transfer'">转办</el-button>
            <el-button :icon="Plus" @click="extraMode = 'add_sign'">加签</el-button>
            <el-button type="danger" plain :icon="Close" :loading="submitting" @click="doAction('reject')">驳回</el-button>
            <el-button type="primary" :icon="Check" :loading="submitting" @click="doAction('approve')">同意</el-button>
          </div>
        </section>
      </div>

      <!-- 右侧：流程明细时间轴 + 流程图 -->
      <div class="lg:col-span-4 lg:self-start lg:sticky lg:top-16">
        <ProcessTimeline
          :histories="detail.histories"
          :tasks="detail.tasks"
          :predicted-path="detail.predictedPath"
          :instance-id="detail.instance.id"
          :instance-status="detail.instance.status"
          :initiator-name="detail.instance.initiatorName"
          :flow-tree="detail.instance.flowSnapshot"
          :users="org.users"
          :roles="org.roles"
        />
      </div>
    </div>

    <!-- 转办 / 加签弹窗 -->
    <el-dialog
      :model-value="Boolean(extraMode)"
      :title="extraMode === 'transfer' ? '转办审批任务' : '加签审批人'"
      width="420px"
      append-to-body
      @update:model-value="extraMode = ''"
    >
      <el-form label-position="top">
        <el-form-item v-if="extraMode === 'transfer'" label="选择转办目标人">
          <el-select v-model="targetUserId" filterable class="w-full">
            <el-option v-for="u in org.users" :key="u.id" :label="u.nickname || u.username" :value="u.id" />
          </el-select>
        </el-form-item>
        <template v-else-if="extraMode === 'add_sign'">
          <el-form-item label="加签方式">
            <el-radio-group v-model="addSignType">
              <el-radio value="before">前加签（先由加签人审批再回到我）</el-radio>
              <el-radio value="after">后加签（我通过后由加签人继续）</el-radio>
            </el-radio-group>
          </el-form-item>
          <el-form-item label="选择加签人员">
            <el-select v-model="addSignUsers" multiple filterable class="w-full">
              <el-option v-for="u in org.users" :key="u.id" :label="u.nickname || u.username" :value="u.id" />
            </el-select>
          </el-form-item>
        </template>
      </el-form>
      <template #footer>
        <el-button @click="extraMode = ''">取消</el-button>
        <el-button type="primary" :loading="submitting" @click="confirmExtra">确定</el-button>
      </template>
    </el-dialog>
  </div>
</template>
