<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import { useTabActions } from '@/kernel/composables/useTabs'
import { ElMessage, ElMessageBox } from 'element-plus'
import { ArrowLeft, Check, CircleCheck, Download, MagicStick, RefreshLeft, Upload, VideoPlay } from '@element-plus/icons-vue'
import {
  exportDefinition,
  getDefinition,
  getExtensions,
  getOrgOptions,
  publishDefinition,
  saveDesign,
  validateDesign,
  type ExtensionCatalog,
  type FlowBranch,
  type FlowNode,
  type FormField,
  type OrgOptions,
  type ValidationIssue,
  type WfDefinition,
} from '@/modules/workflow/api'
import AiJsonImportDialog from '@/modules/workflow/components/AiJsonImportDialog.vue'
import SimulateDialog from '@/modules/workflow/components/SimulateDialog.vue'
import FlowTreeCanvas from '@/modules/workflow/components/flow-tree/FlowTreeCanvas.vue'
import NodeConfigDrawer from '@/modules/workflow/components/flow-tree/NodeConfigDrawer.vue'
import FormBuilder from '@/modules/workflow/components/form-builder/FormBuilder.vue'
import {
  createDefaultFlow,
  findBranchById,
  findNodeById,
  updateBranch,
  updateNode,
} from '@/modules/workflow/utils/tree'

const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const tabActions = useTabActions()
const defId = computed(() => String(route.query.id || ''))

const loading = ref(false)
const saving = ref(false)
const publishing = ref(false)
const activeTab = ref<'flow' | 'form'>('flow')
const viewMode = ref<'draft' | 'published'>('draft')

const def = ref<WfDefinition | null>(null)
const flow = ref<FlowNode>(createDefaultFlow())
const formSchema = ref<FormField[]>([])
const issues = ref<ValidationIssue[]>([])

const hasPublished = computed(() => Boolean((def.value?.publishedVersion || 0) > 0 && def.value?.publishedFlow))
const isViewingPublished = computed(() => viewMode.value === 'published' && hasPublished.value)
const displayFlow = computed<FlowNode>(() =>
  isViewingPublished.value && def.value?.publishedFlow ? def.value.publishedFlow : flow.value,
)
const displayForm = computed<FormField[]>(() =>
  isViewingPublished.value ? def.value?.publishedForm || [] : formSchema.value,
)
const hasUnpublishedChanges = computed(() => {
  if (!hasPublished.value || !def.value) return false
  return (
    JSON.stringify(flow.value) !== JSON.stringify(def.value.publishedFlow) ||
    JSON.stringify(formSchema.value) !== JSON.stringify(def.value.publishedForm || [])
  )
})

const org = ref<OrgOptions>({ users: [], roles: [], depts: [] })
const ext = ref<ExtensionCatalog>({ bizObjects: [], nodePresets: [], approverResolvers: [], dataLoaders: [] })

const selectedId = ref('')
const selectedKind = ref<'' | 'node' | 'branch'>('')
const drawerVisible = ref(false)
const importVisible = ref(false)
const simulateVisible = ref(false)

const selectedNode = computed(() =>
  selectedKind.value === 'node' ? findNodeById(displayFlow.value, selectedId.value) : null,
)
const selectedBranchInfo = computed(() =>
  selectedKind.value === 'branch' ? findBranchById(displayFlow.value, selectedId.value) : null,
)
const errorIds = computed(() => issues.value.filter((i) => i.level === 'error' && i.targetId).map((i) => i.targetId!))

async function load() {
  if (!defId.value) {
    router.replace('/workflow/definitions')
    return
  }
  loading.value = true
  selectedId.value = ''
  selectedKind.value = ''
  drawerVisible.value = false
  try {
    const [d, o] = await Promise.all([getDefinition(defId.value), getOrgOptions()])
    def.value = d
    org.value = o
    flow.value = d.draftFlow || d.publishedFlow || createDefaultFlow()
    formSchema.value = d.draftForm || d.publishedForm || []
    ext.value = await getExtensions(d.bizType || '')
  } finally {
    loading.value = false
  }
}

watch(defId, load, { immediate: true })

function goBack() {
  if (tabActions) {
    tabActions.closeRouteTab(route.path, '/workflow/definitions')
  } else {
    router.push('/workflow/definitions')
  }
}

function onSelectNode(nodeId: string) {
  selectedId.value = nodeId
  selectedKind.value = 'node'
  drawerVisible.value = true
}

function onSelectBranch(branchId: string) {
  selectedId.value = branchId
  selectedKind.value = 'branch'
  drawerVisible.value = true
}

function onUpdateNode(updated: FlowNode) {
  flow.value = updateNode(flow.value, updated)
}

function onUpdateBranch(branchId: string, patch: Partial<FlowBranch>) {
  flow.value = updateBranch(flow.value, branchId, patch)
}

async function handleSave() {
  if (!def.value) return
  saving.value = true
  try {
    const res = await saveDesign(def.value.id, { flow: flow.value, form: formSchema.value })
    def.value = res.definition
    issues.value = res.issues || []
    ElMessage.success(t('workflow.def.draftSaved'))
  } finally {
    saving.value = false
  }
}

async function handleValidate() {
  if (!def.value) return
  const res = await validateDesign(def.value.id, { flow: flow.value, form: formSchema.value })
  issues.value = res.issues || []
  if (res.valid) ElMessage.success(t('workflow.def.validatePass'))
  else ElMessage.warning(t('workflow.def.validateIssues', { count: issues.value.length }))
}

async function handlePublish() {
  if (!def.value) return
  publishing.value = true
  try {
    const saved = await saveDesign(def.value.id, { flow: flow.value, form: formSchema.value })
    issues.value = saved.issues || []
    if (issues.value.some((i) => i.level === 'error')) {
      ElMessage.warning(t('workflow.def.validateIssues', { count: issues.value.length }))
      return
    }
    def.value = await publishDefinition(def.value.id, true)
    issues.value = []
    ElMessage.success(t('workflow.def.publishedMsg', { version: def.value.publishedVersion }))
  } finally {
    publishing.value = false
  }
}

async function handleRestorePublished() {
  if (!def.value?.publishedFlow) return
  await ElMessageBox.confirm(
    t('workflow.def.restoreConfirm'),
    t('workflow.def.restoreTitle'),
    { type: 'warning' },
  )
  selectedId.value = ''
  selectedKind.value = ''
  drawerVisible.value = false
  flow.value = JSON.parse(JSON.stringify(def.value.publishedFlow))
  formSchema.value = JSON.parse(JSON.stringify(def.value.publishedForm || []))
  viewMode.value = 'draft'
  await handleSave()
}

async function handleExport() {
  if (!def.value) return
  const pkg = await exportDefinition(def.value.id)
  const blob = new Blob([JSON.stringify(pkg, null, 2)], { type: 'application/json' })
  const url = URL.createObjectURL(blob)
  const a = document.createElement('a')
  a.href = url
  a.download = `${def.value.code}.workflow.json`
  a.click()
  URL.revokeObjectURL(url)
}
</script>

<template>
  <div v-loading="loading" class="flex h-[calc(100vh-132px)] min-h-[560px] flex-col bg-white">
    <!-- 顶部清爽导航栏 -->
    <header class="flex h-14 shrink-0 items-center justify-between border-b border-slate-200 px-4">
      <div class="flex items-center gap-3">
        <el-button size="small" :icon="ArrowLeft" @click="goBack">{{ t('workflow.common.back') }}</el-button>
        <div>
          <div class="flex items-center gap-2">
            <span class="text-sm font-bold text-slate-900">{{ def?.name || t('workflow.def.designerTitle') }}</span>
            <el-tag v-if="def?.publishedVersion" size="small" type="success">{{ t('workflow.def.publishedTag', { version: def.publishedVersion }) }}</el-tag>
            <el-tag v-else size="small" type="warning">{{ t('workflow.def.unpublished') }}</el-tag>
            <el-tag v-if="hasUnpublishedChanges" size="small" type="warning" effect="plain">{{ t('workflow.def.unpublishedChanges') }}</el-tag>
          </div>
        </div>
        <el-radio-group v-if="hasPublished" v-model="viewMode" size="small">
          <el-radio-button value="draft">{{ t('workflow.def.editDraft') }}</el-radio-button>
          <el-radio-button value="published">{{ t('workflow.def.viewPublished', { version: def?.publishedVersion }) }}</el-radio-button>
        </el-radio-group>
      </div>

      <el-segmented
        v-model="activeTab"
        :options="[
          { label: t('workflow.def.tabForm'), value: 'form' },
          { label: t('workflow.def.tabFlow'), value: 'flow' },
        ]"
      />

      <div class="flex items-center gap-2">
        <el-button size="small" :icon="VideoPlay" @click="simulateVisible = true">{{ t('workflow.def.simulateBtn') }}</el-button>
        <template v-if="isViewingPublished">
          <el-button v-perm="'workflow:definition:edit'" size="small" type="warning" plain :icon="RefreshLeft" @click="handleRestorePublished">
            {{ t('workflow.def.restorePublished') }}
          </el-button>
          <el-button size="small" type="primary" @click="viewMode = 'draft'">{{ t('workflow.def.backToDraft') }}</el-button>
        </template>
        <template v-else>
          <el-button v-perm="'workflow:definition:io'" size="small" :icon="MagicStick" @click="importVisible = true">{{ t('workflow.def.aiImportShort') }}</el-button>
          <el-button v-perm="'workflow:definition:io'" size="small" :icon="Download" @click="handleExport">{{ t('workflow.def.exportJson') }}</el-button>
          <el-button v-perm="'workflow:definition:edit'" size="small" :icon="CircleCheck" @click="handleValidate">{{ t('workflow.def.validateBtn') }}</el-button>
          <el-button v-perm="'workflow:definition:edit'" size="small" :icon="Check" :loading="saving" @click="handleSave">{{ t('workflow.def.saveDraft') }}</el-button>
          <el-button v-perm="'workflow:definition:publish'" size="small" type="primary" :icon="Upload" :loading="publishing" @click="handlePublish">
            {{ t('workflow.def.publishBtn') }}
          </el-button>
        </template>
      </div>
    </header>

    <!-- 生效版只读提示条 -->
    <div v-if="isViewingPublished" class="border-b border-blue-200 bg-blue-50 px-4 py-2 text-xs text-blue-800">
      {{ t('workflow.def.viewingPublishedBanner', { version: def?.publishedVersion }) }}
    </div>

    <!-- 校验问题提示条 -->
    <div v-if="issues.length > 0" class="border-b border-amber-200 bg-amber-50 px-4 py-2 text-xs text-amber-800">
      <span class="font-semibold">{{ t('workflow.def.validateBanner', { count: issues.length }) }}</span>
      <span>{{ issues.map((i) => i.message).join('；') }}</span>
    </div>

    <!-- 主设计工作区 -->
    <div class="relative flex-1 overflow-hidden">
      <FormBuilder
        v-if="activeTab === 'form'"
        :model-value="displayForm"
        :data-loaders="ext.dataLoaders"
        :readonly="isViewingPublished"
        @update:model-value="(v) => { if (!isViewingPublished) formSchema = v }"
      />
      <FlowTreeCanvas
        v-else
        :model-value="displayFlow"
        :selected-id="selectedId"
        :error-ids="isViewingPublished ? [] : errorIds"
        :readonly="isViewingPublished"
        :presets="ext.nodePresets"
        :resolvers="ext.approverResolvers"
        :users="org.users"
        :roles="org.roles"
        @update:model-value="(v) => { if (!isViewingPublished) flow = v }"
        @select-node="onSelectNode"
        @select-branch="onSelectBranch"
        @clear-select="drawerVisible = false; selectedId = ''"
      />
    </div>

    <!-- 飞书风右侧配置抽屉 -->
    <NodeConfigDrawer
      v-model:visible="drawerVisible"
      :node="selectedNode"
      :branch="selectedBranchInfo?.branch || null"
      :is-parallel-branch="selectedBranchInfo?.container.type === 'parallel'"
      :form-schema="displayForm"
      :readonly="isViewingPublished"
      :presets="ext.nodePresets"
      :resolvers="ext.approverResolvers"
      :users="org.users"
      :roles="org.roles"
      @update-node="onUpdateNode"
      @update-branch="onUpdateBranch"
    />

    <!-- AI 规范与 JSON 导入覆盖弹窗 -->
    <AiJsonImportDialog
      v-model="importVisible"
      :target-id="def?.id || ''"
      :biz-type="def?.bizType || ''"
      @imported="load"
    />

    <!-- 流程模拟试跑弹窗 -->
    <SimulateDialog
      v-model="simulateVisible"
      :def-id="def?.id || ''"
      :def-code="def?.code || ''"
      :biz-type="def?.bizType || ''"
      :flow="displayFlow"
      :form-schema="displayForm"
      :use-draft="!isViewingPublished"
      :users="org.users"
      :depts="org.depts"
    />
  </div>
</template>
