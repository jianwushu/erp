<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { ElMessage } from 'element-plus'
import { useI18n } from 'vue-i18n'
import DictTag from '@/kernel/components/DictTag.vue'
import { formatDateTime } from '@/utils/time'
import {
  addSignTask,
  approveTask,
  getInstanceDetail,
  listUserOptions,
  rejectTask,
  returnTask,
  transferTask,
  type InstanceDetail,
  type UserOption,
} from '@/modules/workflow/api'
import { ensureGraphLayout } from '../utils/graph'
import FlowCanvas from './FlowCanvas.vue'
import FormDataView from './FormDataView.vue'

const props = defineProps<{
  modelValue: boolean
  instanceId: string
  taskId?: string
}>()

const emit = defineEmits<{
  (e: 'update:modelValue', v: boolean): void
  (e: 'handled'): void
}>()

const { t } = useI18n()
const loading = ref(false)
const detail = ref<InstanceDetail | null>(null)
const comment = ref('')
const submitting = ref(false)
const activeTab = ref<'detail' | 'graph'>('detail')

// 转办
const transferVisible = ref(false)
const transferTargetId = ref('')
const transferComment = ref('')

// 退回
const returnVisible = ref(false)
const returnTargetNodeId = ref('')
const returnComment = ref('')

// 加签
const addSignVisible = ref(false)
const addSignMode = ref<'before' | 'after'>('before')
const addSignUserIds = ref<string[]>([])
const addSignComment = ref('')

const userOptions = ref<UserOption[]>([])

const visible = computed({
  get: () => props.modelValue,
  set: (v) => emit('update:modelValue', v),
})

const hasGraph = computed(() => {
  const g = detail.value?.instance?.graphSnapshot
  return !!(g && g.nodes && g.nodes.length > 0)
})

const displayGraph = computed(() => {
  const g = detail.value?.instance?.graphSnapshot
  if (!g || !g.nodes || g.nodes.length === 0) return { nodes: [], edges: [] }
  return ensureGraphLayout(g)
})

const activeNodeIds = computed(() => detail.value?.instance?.activeNodes || [])

const visitedNodeIds = computed(() => {
  const ids = new Set<string>(['start'])
  const activeSet = new Set(activeNodeIds.value)
  for (const h of detail.value?.history || []) {
    if (h.nodeKey && !activeSet.has(h.nodeKey)) {
      ids.add(h.nodeKey)
    }
  }
  for (const task of detail.value?.tasks || []) {
    const nid = task.nodeId || task.nodeKey
    if (nid && task.status === 'approved' && !activeSet.has(nid)) {
      ids.add(nid)
    }
  }
  if (detail.value?.instance?.status === 'approved') {
    for (const n of displayGraph.value.nodes) {
      if (n.type === 'end') ids.add(n.id)
    }
  }
  return Array.from(ids)
})

const returnableNodes = computed(() => detail.value?.returnableNodes || [])

const activeStep = computed(() => {
  const inst = detail.value?.instance
  if (!inst) return 0
  if (inst.status === 'approved') return (inst.nodesSnapshot || []).length
  if (inst.currentNodeIndex >= 0) return inst.currentNodeIndex
  return (inst.nodesSnapshot || []).length
})

const stepProcessStatus = computed<'wait' | 'process' | 'finish' | 'error' | 'success'>(() => {
  const st = detail.value?.instance?.status
  if (st === 'approved') return 'success'
  if (st === 'rejected') return 'error'
  return 'process'
})

async function ensureUsersLoaded() {
  if (userOptions.value.length === 0) {
    userOptions.value = (await listUserOptions().catch(() => [])) || []
  }
}

async function loadDetail() {
  if (!props.instanceId) return
  loading.value = true
  comment.value = ''
  activeTab.value = 'detail'
  try {
    detail.value = await getInstanceDetail(props.instanceId)
  } finally {
    loading.value = false
  }
}

watch(
  () => [props.modelValue, props.instanceId],
  ([open, id]) => {
    if (open && id) {
      loadDetail()
    }
  },
  { immediate: true },
)

function formatHistoryComment(raw: string) {
  if (raw === 'condition_skipped') return t('workflow.detail.conditionSkipped')
  if (raw === 'empty_approver_skipped') return t('workflow.detail.emptyApproverSkipped')
  if (raw === 'dedupe_initiator_skipped') return t('workflow.detail.dedupeInitiatorSkipped')
  if (raw === 'dedupe_adjacent_skipped') return t('workflow.detail.dedupeAdjacentSkipped')
  return raw
}

function actionLabel(action: string): string {
  const key = `workflow.action.${action}`
  const translated = t(key)
  return translated === key ? action : translated
}

function actionTagType(action: string): 'primary' | 'success' | 'warning' | 'danger' | 'info' {
  switch (action) {
    case 'approve':
      return 'success'
    case 'reject':
      return 'danger'
    case 'return':
    case 'return_to':
      return 'warning'
    case 'add_sign':
      return 'primary'
    case 'transfer':
    case 'delegate':
      return 'warning'
    case 'withdraw':
    case 'auto_pass':
    case 'cc':
      return 'info'
    default:
      return 'primary'
  }
}

async function onApprove() {
  if (!props.taskId) return
  submitting.value = true
  try {
    await approveTask(props.taskId, comment.value)
    ElMessage.success(t('workflow.task.approved'))
    visible.value = false
    emit('handled')
  } finally {
    submitting.value = false
  }
}

async function onReject() {
  if (!props.taskId) return
  if (!comment.value.trim()) {
    ElMessage.warning(t('workflow.task.rejectReasonRequired'))
    return
  }
  submitting.value = true
  try {
    await rejectTask(props.taskId, comment.value)
    ElMessage.success(t('workflow.task.rejected'))
    visible.value = false
    emit('handled')
  } finally {
    submitting.value = false
  }
}

async function openTransfer() {
  transferTargetId.value = ''
  transferComment.value = comment.value
  await ensureUsersLoaded()
  transferVisible.value = true
}

async function onConfirmTransfer() {
  if (!props.taskId || !transferTargetId.value) {
    ElMessage.warning(t('workflow.task.selectTargetUser'))
    return
  }
  submitting.value = true
  try {
    await transferTask(props.taskId, transferTargetId.value, transferComment.value)
    ElMessage.success(t('workflow.task.transferred'))
    transferVisible.value = false
    visible.value = false
    emit('handled')
  } finally {
    submitting.value = false
  }
}

function openReturn() {
  returnTargetNodeId.value = returnableNodes.value[0]?.nodeId || ''
  returnComment.value = comment.value
  returnVisible.value = true
}

async function onConfirmReturn() {
  if (!props.taskId || !returnTargetNodeId.value) {
    ElMessage.warning(t('workflow.task.selectReturnNode'))
    return
  }
  submitting.value = true
  try {
    await returnTask(props.taskId, returnTargetNodeId.value, returnComment.value)
    ElMessage.success(t('workflow.task.returned'))
    returnVisible.value = false
    visible.value = false
    emit('handled')
  } finally {
    submitting.value = false
  }
}

async function openAddSign() {
  addSignMode.value = 'before'
  addSignUserIds.value = []
  addSignComment.value = comment.value
  await ensureUsersLoaded()
  addSignVisible.value = true
}

async function onConfirmAddSign() {
  if (!props.taskId || addSignUserIds.value.length === 0) {
    ElMessage.warning(t('workflow.task.selectAddSignUsers'))
    return
  }
  submitting.value = true
  try {
    await addSignTask(props.taskId, addSignMode.value, addSignUserIds.value, addSignComment.value)
    ElMessage.success(t('workflow.task.addSigned'))
    addSignVisible.value = false
    visible.value = false
    emit('handled')
  } finally {
    submitting.value = false
  }
}
</script>

<template>
  <el-drawer v-model="visible" :title="t('workflow.common.detail')" size="760px" destroy-on-close>
    <div v-loading="loading" class="space-y-4">
      <template v-if="detail">
        <!-- 切换标签：详情 / 可视化流程图 -->
        <el-tabs v-if="hasGraph" v-model="activeTab">
          <el-tab-pane :label="t('workflow.detail.tabDetail')" name="detail" />
          <el-tab-pane :label="t('workflow.detail.tabGraph')" name="graph" />
        </el-tabs>

        <!-- 可视化流程图视图 -->
        <div v-if="hasGraph && activeTab === 'graph'" class="space-y-2">
          <div class="flex items-center gap-4 text-xs text-slate-500">
            <span class="flex items-center gap-1.5">
              <span class="inline-block w-2.5 h-2.5 rounded-full bg-emerald-500" />
              {{ t('workflow.graph.legendVisited') }}
            </span>
            <span class="flex items-center gap-1.5">
              <span class="inline-block w-2.5 h-2.5 rounded-full bg-blue-500" />
              {{ t('workflow.graph.legendActive') }}
            </span>
          </div>
          <FlowCanvas
            :model-value="displayGraph"
            readonly
            height="420px"
            :highlight-node-ids="visitedNodeIds"
            :active-node-ids="activeNodeIds"
          />
        </div>

        <!-- 详情视图 -->
        <div v-show="!hasGraph || activeTab === 'detail'" class="space-y-5">
          <!-- 基本信息 -->
          <div>
            <h4 class="text-sm font-semibold text-slate-700 mb-2">{{ t('workflow.detail.basicInfo') }}</h4>
            <el-descriptions :column="2" border size="small">
              <el-descriptions-item :label="t('workflow.common.title')" :span="2">
                {{ detail.instance.title }}
              </el-descriptions-item>
              <el-descriptions-item :label="t('workflow.common.definition')">
                {{ detail.instance.definitionName }}
              </el-descriptions-item>
              <el-descriptions-item :label="t('workflow.common.status')">
                <DictTag code="wf_instance_status" :value="detail.instance.status" />
              </el-descriptions-item>
              <el-descriptions-item :label="t('workflow.common.initiator')">
                {{ detail.instance.initiatorName }}
              </el-descriptions-item>
              <el-descriptions-item :label="t('workflow.common.createdAt')">
                {{ formatDateTime(detail.instance.createdAt) }}
              </el-descriptions-item>
              <el-descriptions-item v-if="detail.instance.summary" :label="t('workflow.common.summary')" :span="2">
                {{ detail.instance.summary }}
              </el-descriptions-item>
            </el-descriptions>
          </div>

          <!-- 表单数据 -->
          <div v-if="Object.keys(detail.instance.formData || {}).length > 0 || (detail.formSchema && detail.formSchema.length > 0)">
            <h4 class="text-sm font-semibold text-slate-700 mb-2">{{ t('workflow.detail.formData') }}</h4>
            <FormDataView
              :schema="detail.formSchema || []"
              :data="detail.instance.formData || {}"
              :users="userOptions"
            />
          </div>

          <!-- V1 线性节点进度（无 graphSnapshot 时展示） -->
          <div v-if="!hasGraph && (detail.instance.nodesSnapshot || []).length > 0">
            <h4 class="text-sm font-semibold text-slate-700 mb-3">{{ t('workflow.detail.progress') }}</h4>
            <el-steps :active="activeStep" :process-status="stepProcessStatus" finish-status="success" align-center>
              <el-step
                v-for="node in detail.instance.nodesSnapshot"
                :key="node.key"
                :title="node.name"
                :description="node.approveMode === 'all' ? t('workflow.common.modeAll') : t('workflow.common.modeAny')"
              />
            </el-steps>
          </div>

          <!-- 当前/历史任务明细（含代审、加签标识） -->
          <div v-if="detail.tasks && detail.tasks.length > 0">
            <h4 class="text-sm font-semibold text-slate-700 mb-2">{{ t('workflow.detail.tasksTitle') }}</h4>
            <el-table :data="detail.tasks" size="small" border>
              <el-table-column prop="nodeName" :label="t('workflow.common.node')" min-width="120" />
              <el-table-column :label="t('workflow.def.approvers')" min-width="150">
                <template #default="{ row }">
                  <span>{{ row.assigneeName }}</span>
                  <el-tag v-if="row.originalAssigneeName" size="small" type="warning" class="ml-1">
                    {{ t('workflow.task.delegatedFrom', { name: row.originalAssigneeName }) }}
                  </el-tag>
                  <el-tag v-if="row.addSignType" size="small" type="primary" class="ml-1">
                    {{
                      row.addSignType === 'before'
                        ? t('workflow.task.addSignBefore')
                        : t('workflow.task.addSignAfter')
                    }}
                  </el-tag>
                </template>
              </el-table-column>
              <el-table-column :label="t('workflow.common.status')" width="100">
                <template #default="{ row }">
                  <DictTag code="wf_task_status" :value="row.status" />
                </template>
              </el-table-column>
              <el-table-column :label="t('workflow.common.handledAt')" width="160">
                <template #default="{ row }">{{ row.handledAt ? formatDateTime(row.handledAt) : '-' }}</template>
              </el-table-column>
            </el-table>
          </div>

          <!-- 抄送记录 -->
          <div v-if="detail.ccs && detail.ccs.length > 0">
            <h4 class="text-sm font-semibold text-slate-700 mb-2">{{ t('workflow.detail.ccRecords') }}</h4>
            <el-table :data="detail.ccs" size="small" border>
              <el-table-column prop="nodeName" :label="t('workflow.common.node')" width="140" />
              <el-table-column prop="userName" :label="t('workflow.cc.recipient')" width="120" />
              <el-table-column :label="t('workflow.cc.readStatus')" width="95">
                <template #default="{ row }">
                  <el-tag size="small" :type="row.isRead ? 'success' : 'warning'">
                    {{ row.isRead ? t('workflow.cc.read') : t('workflow.cc.unread') }}
                  </el-tag>
                </template>
              </el-table-column>
              <el-table-column :label="t('workflow.cc.readAt')" min-width="160">
                <template #default="{ row }">{{ row.readAt ? formatDateTime(row.readAt) : '-' }}</template>
              </el-table-column>
            </el-table>
          </div>

          <!-- 流转时间线 -->
          <div>
            <h4 class="text-sm font-semibold text-slate-700 mb-3">{{ t('workflow.detail.timeline') }}</h4>
            <el-timeline>
              <el-timeline-item
                v-for="h in detail.history"
                :key="h.id"
                :timestamp="formatDateTime(h.createdAt)"
                placement="top"
              >
                <div class="flex items-center gap-2">
                  <el-tag size="small" :type="actionTagType(h.action)">
                    {{ actionLabel(h.action) }}
                  </el-tag>
                  <span class="text-sm font-medium text-slate-700">{{ h.nodeName }}</span>
                  <span class="text-xs text-slate-500">{{ h.operatorName }}</span>
                </div>
                <div v-if="h.comment" class="text-xs text-slate-600 mt-1">
                  {{ formatHistoryComment(h.comment) }}
                </div>
              </el-timeline-item>
            </el-timeline>
          </div>
        </div>

        <!-- 待办审批操作区 -->
        <div v-if="taskId && detail.instance.status === 'pending'" class="border-t pt-4">
          <h4 class="text-sm font-semibold text-slate-700 mb-2">{{ t('workflow.detail.handleTitle') }}</h4>
          <el-input
            v-model="comment"
            type="textarea"
            :rows="3"
            :placeholder="t('workflow.common.commentPlaceholder')"
            class="mb-3"
          />
          <div class="flex flex-wrap items-center gap-2">
            <el-button v-perm="'workflow:task:handle'" type="success" :loading="submitting" @click="onApprove">
              {{ t('workflow.common.approve') }}
            </el-button>
            <el-button v-perm="'workflow:task:handle'" type="danger" :loading="submitting" @click="onReject">
              {{ t('workflow.common.reject') }}
            </el-button>
            <el-button
              v-perm="'workflow:task:handle'"
              type="warning"
              plain
              :disabled="returnableNodes.length === 0"
              :loading="submitting"
              @click="openReturn"
            >
              {{ t('workflow.common.return') }}
            </el-button>
            <el-button v-perm="'workflow:task:handle'" type="primary" plain :loading="submitting" @click="openAddSign">
              {{ t('workflow.common.addSign') }}
            </el-button>
            <el-button v-perm="'workflow:task:handle'" :loading="submitting" @click="openTransfer">
              {{ t('workflow.common.transfer') }}
            </el-button>
          </div>
        </div>
      </template>
    </div>
  </el-drawer>

  <!-- 转办弹窗 -->
  <el-dialog v-model="transferVisible" :title="t('workflow.task.transferTitle')" width="420px" append-to-body>
    <el-form label-width="84px">
      <el-form-item :label="t('workflow.task.targetUser')" required>
        <el-select v-model="transferTargetId" filterable :placeholder="t('workflow.task.selectTargetUser')" class="w-full">
          <el-option
            v-for="u in userOptions"
            :key="u.id"
            :label="u.nickname ? `${u.nickname} (${u.username})` : u.username"
            :value="u.id"
          />
        </el-select>
      </el-form-item>
      <el-form-item :label="t('workflow.common.comment')">
        <el-input v-model="transferComment" type="textarea" :rows="2" :placeholder="t('workflow.common.commentPlaceholder')" />
      </el-form-item>
    </el-form>
    <template #footer>
      <el-button @click="transferVisible = false">{{ t('common.cancel') }}</el-button>
      <el-button type="primary" :loading="submitting" @click="onConfirmTransfer">{{ t('common.confirm') }}</el-button>
    </template>
  </el-dialog>

  <!-- 退回弹窗 -->
  <el-dialog v-model="returnVisible" :title="t('workflow.task.returnTitle')" width="420px" append-to-body>
    <el-form label-width="88px">
      <el-form-item :label="t('workflow.task.returnTargetNode')" required>
        <el-select v-model="returnTargetNodeId" :placeholder="t('workflow.task.selectReturnNode')" class="w-full">
          <el-option v-for="n in returnableNodes" :key="n.nodeId" :label="n.nodeName" :value="n.nodeId" />
        </el-select>
      </el-form-item>
      <el-form-item :label="t('workflow.common.comment')">
        <el-input v-model="returnComment" type="textarea" :rows="2" :placeholder="t('workflow.common.commentPlaceholder')" />
      </el-form-item>
    </el-form>
    <template #footer>
      <el-button @click="returnVisible = false">{{ t('common.cancel') }}</el-button>
      <el-button type="warning" :loading="submitting" @click="onConfirmReturn">{{ t('common.confirm') }}</el-button>
    </template>
  </el-dialog>

  <!-- 加签弹窗 -->
  <el-dialog v-model="addSignVisible" :title="t('workflow.task.addSignTitle')" width="460px" append-to-body>
    <el-form label-width="88px">
      <el-form-item :label="t('workflow.task.addSignMode')" required>
        <el-radio-group v-model="addSignMode">
          <el-radio value="before">{{ t('workflow.task.addSignBefore') }}</el-radio>
          <el-radio value="after">{{ t('workflow.task.addSignAfter') }}</el-radio>
        </el-radio-group>
      </el-form-item>
      <el-form-item :label="t('workflow.task.addSignUsers')" required>
        <el-select
          v-model="addSignUserIds"
          multiple
          filterable
          :placeholder="t('workflow.task.selectAddSignUsers')"
          class="w-full"
        >
          <el-option
            v-for="u in userOptions"
            :key="u.id"
            :label="u.nickname ? `${u.nickname} (${u.username})` : u.username"
            :value="u.id"
          />
        </el-select>
      </el-form-item>
      <el-form-item :label="t('workflow.common.comment')">
        <el-input v-model="addSignComment" type="textarea" :rows="2" :placeholder="t('workflow.common.commentPlaceholder')" />
      </el-form-item>
    </el-form>
    <template #footer>
      <el-button @click="addSignVisible = false">{{ t('common.cancel') }}</el-button>
      <el-button type="primary" :loading="submitting" @click="onConfirmAddSign">{{ t('common.confirm') }}</el-button>
    </template>
  </el-dialog>
</template>
