<script setup lang="ts">
import { computed, inject, onMounted, reactive, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ElMessage } from 'element-plus'
import { ArrowLeft } from '@element-plus/icons-vue'
import { useI18n } from 'vue-i18n'
import { useDict } from '@/kernel/composables/useDict'
import { hasPerm } from '@/kernel/directives/perm'
import { resolveDictLabel } from '@/kernel/i18n'
import {
  createDefinition,
  getDefinition,
  listDeptOptions,
  listRoleOptions,
  listUserOptions,
  updateDefinition,
  type DeptOption,
  type FormField,
  type RoleOption,
  type UserOption,
  type WfDefinition,
  type WorkflowGraph,
} from '../api'
import { convertV1NodesToGraph, createDefaultGraph, ensureGraphLayout } from '../utils/graph'
import FlowCanvas from '../components/FlowCanvas.vue'
import SimulateDialog from '../components/SimulateDialog.vue'

const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const catDict = useDict('wf_category')
const closeRouteTab = inject<((path: string, fallbackTo?: string) => void) | null>('erp:closeRouteTab', null)

const loading = ref(false)
const saving = ref(false)
const loadFailed = ref(false)

const simulateVisible = ref(false)
const simulateGraph = ref<WorkflowGraph>(createDefaultGraph())
const simulateFormSchema = ref<FormField[]>([])

const userOptions = ref<UserOption[]>([])
const roleOptions = ref<RoleOption[]>([])
const deptOptions = ref<DeptOption[]>([])

interface EditableFormField extends Omit<FormField, 'options'> {
  optionsText: string
}

const form = reactive({
  code: '',
  name: '',
  category: 'general',
  description: '',
  status: 1,
  version: 1,
  allowWithdrawAfterFirstApprove: false,
  graph: createDefaultGraph() as WorkflowGraph,
  formFields: [] as EditableFormField[],
})

const editingId = computed(() => {
  const raw = route.query.id
  return typeof raw === 'string' ? raw.trim() : ''
})

const canAccess = computed(() => {
  if (editingId.value) {
    return hasPerm(['workflow:definition:edit', 'workflow:definition:list'])
  }
  return hasPerm('workflow:definition:add')
})

const canSave = computed(() =>
  editingId.value ? hasPerm('workflow:definition:edit') : hasPerm('workflow:definition:add'),
)

async function ensureOptionsLoaded() {
  if (userOptions.value.length === 0 || roleOptions.value.length === 0 || deptOptions.value.length === 0) {
    const [users, roles, depts] = await Promise.all([
      listUserOptions().catch(() => []),
      listRoleOptions().catch(() => []),
      listDeptOptions().catch(() => []),
    ])
    userOptions.value = users || []
    roleOptions.value = roles || []
    deptOptions.value = depts || []
  }
}

function resolveDefinitionGraph(row?: WfDefinition): WorkflowGraph {
  if (!row) return createDefaultGraph()
  if (row.graph && row.graph.nodes && row.graph.nodes.length > 0) {
    return ensureGraphLayout(row.graph)
  }
  return convertV1NodesToGraph(row.nodes || [])
}

function applyDefinitionToForm(row?: WfDefinition) {
  form.code = row?.code || ''
  form.name = row?.name || ''
  form.category = row?.category || 'general'
  form.description = row?.description || ''
  form.status = row?.status ?? 1
  form.version = row?.version ?? 1
  form.allowWithdrawAfterFirstApprove = !!(
    row?.settings?.allowWithdrawAfterFirstApprove || row?.settings?.allowWithdraw
  )
  form.graph = resolveDefinitionGraph(row)
  form.formFields = (row?.formSchema || []).map((f) => ({
    key: f.key,
    label: f.label,
    type: f.type || 'text',
    required: !!f.required,
    placeholder: f.placeholder || '',
    optionsText: (f.options || []).join(','),
  }))
}

async function initPage() {
  loadFailed.value = false
  if (!canAccess.value) return

  loading.value = true
  try {
    const id = editingId.value
    const [def] = await Promise.all([
      id ? getDefinition(id) : Promise.resolve(undefined),
      ensureOptionsLoaded(),
    ])
    applyDefinitionToForm(def)
  } catch {
    loadFailed.value = true
  } finally {
    loading.value = false
  }
}

function goBack() {
  if (closeRouteTab) {
    closeRouteTab('/workflow/definitions/design', '/workflow/definitions')
  } else {
    router.push('/workflow/definitions')
  }
}

function openSimulateFromEditor() {
  simulateGraph.value = form.graph
  simulateFormSchema.value = buildFormSchema()
  simulateVisible.value = true
}

function addFormField() {
  form.formFields.push({
    key: '',
    label: '',
    type: 'text',
    required: false,
    placeholder: '',
    optionsText: '',
  })
}

function removeFormField(idx: number) {
  form.formFields.splice(idx, 1)
}

function buildFormSchema(): FormField[] {
  return form.formFields
    .filter((f) => f.key.trim() !== '' && f.label.trim() !== '')
    .map((f) => ({
      key: f.key.trim(),
      label: f.label.trim(),
      type: f.type,
      required: f.required,
      placeholder: f.placeholder,
      options:
        f.type === 'select'
          ? f.optionsText
              .split(',')
              .map((s) => s.trim())
              .filter(Boolean)
          : undefined,
    }))
}

async function submit() {
  if (!form.code.trim() || !form.name.trim()) {
    ElMessage.warning(t('workflow.def.codeNameRequired'))
    return
  }

  const cleanedGraph: WorkflowGraph = {
    nodes: (form.graph.nodes || []).map((n) => ({
      ...n,
      name: (n.name || '').trim() || n.id,
    })),
    edges: (form.graph.edges || []).map((e) => ({
      ...e,
      conditions: (e.conditions || []).filter((c) => c.field.trim() !== ''),
    })),
  }

  const payload = {
    code: form.code.trim(),
    name: form.name.trim(),
    category: form.category,
    description: form.description.trim(),
    status: form.status,
    version: form.version,
    settings: {
      allowWithdrawAfterFirstApprove: form.allowWithdrawAfterFirstApprove,
    },
    graph: cleanedGraph,
    formSchema: buildFormSchema(),
  }

  saving.value = true
  try {
    if (editingId.value) {
      await updateDefinition(editingId.value, payload)
      ElMessage.success(t('workflow.def.updated'))
    } else {
      await createDefinition(payload)
      ElMessage.success(t('workflow.def.created'))
    }
    goBack()
  } finally {
    saving.value = false
  }
}

watch(
  () => route.query.id,
  (nextId, prevId) => {
    if (route.path === '/workflow/definitions/design' && nextId !== prevId) {
      initPage()
    }
  },
)

onMounted(initPage)
</script>

<template>
  <div class="space-y-4">
    <el-card shadow="never">
      <div class="flex flex-wrap items-center justify-between gap-3">
        <div class="flex items-center gap-3 min-w-0">
          <el-button :icon="ArrowLeft" @click="goBack">{{ t('workflow.def.backToList') }}</el-button>
          <div class="flex items-center gap-2 min-w-0">
            <span class="text-base font-semibold text-slate-800 truncate">
              {{ editingId ? t('workflow.def.edit') : t('workflow.def.add') }}
            </span>
            <el-tag v-if="editingId && form.version" size="small" type="info">v{{ form.version }}</el-tag>
            <el-tag v-if="form.code" size="small" effect="plain">{{ form.code }}</el-tag>
          </div>
        </div>
        <div class="flex items-center gap-2">
          <el-button
            v-if="canAccess && !loadFailed"
            type="success"
            plain
            @click="openSimulateFromEditor"
          >
            {{ t('workflow.simulate.btn') }}
          </el-button>
          <el-button @click="goBack">{{ t('common.cancel') }}</el-button>
          <el-button
            v-if="canSave && !loadFailed"
            type="primary"
            :loading="saving"
            @click="submit"
          >
            {{ t('common.save') }}
          </el-button>
        </div>
      </div>
    </el-card>

    <el-card v-if="!canAccess" shadow="never">
      <el-result icon="warning" :title="t('workflow.def.noPermission')">
        <template #extra>
          <el-button type="primary" @click="goBack">{{ t('workflow.def.backToList') }}</el-button>
        </template>
      </el-result>
    </el-card>

    <el-card v-else-if="loadFailed" shadow="never">
      <el-result icon="error" :title="t('workflow.def.notFound')">
        <template #extra>
          <el-button type="primary" @click="goBack">{{ t('workflow.def.backToList') }}</el-button>
        </template>
      </el-result>
    </el-card>

    <el-card v-else v-loading="loading" shadow="never">
      <div class="space-y-4">
        <el-form label-width="100px" size="small">
          <div class="grid grid-cols-1 md:grid-cols-2 xl:grid-cols-4 gap-x-4">
            <el-form-item :label="t('workflow.def.code')" required>
              <el-input v-model="form.code" :placeholder="t('workflow.def.codePlaceholder')" />
            </el-form-item>
            <el-form-item :label="t('workflow.def.name')" required>
              <el-input v-model="form.name" :placeholder="t('workflow.def.namePlaceholder')" />
            </el-form-item>
            <el-form-item :label="t('workflow.common.category')">
              <el-select v-model="form.category" class="w-full">
                <el-option v-for="d in catDict" :key="d.value" :label="resolveDictLabel(d)" :value="d.value" />
              </el-select>
            </el-form-item>
            <el-form-item :label="t('common.status')">
              <el-radio-group v-model="form.status">
                <el-radio :value="1">{{ t('common.enabled') }}</el-radio>
                <el-radio :value="0">{{ t('common.disabled') }}</el-radio>
              </el-radio-group>
            </el-form-item>
          </div>

          <div class="grid grid-cols-1 md:grid-cols-2 xl:grid-cols-4 gap-x-4 items-center">
            <el-form-item :label="t('workflow.def.description')" class="xl:col-span-3">
              <el-input v-model="form.description" :placeholder="t('workflow.def.description')" />
            </el-form-item>
            <el-form-item label-width="0">
              <el-checkbox v-model="form.allowWithdrawAfterFirstApprove">
                {{ t('workflow.def.allowWithdrawAfterFirstApprove') }}
              </el-checkbox>
            </el-form-item>
          </div>
        </el-form>

        <!-- 可视化 DAG 流程画布 -->
        <div>
          <div class="flex items-center justify-between mb-2">
            <span class="text-sm font-semibold text-slate-700">{{ t('workflow.graph.canvasTitle') }}</span>
            <el-button size="small" type="success" plain @click="openSimulateFromEditor">
              {{ t('workflow.simulate.btn') }}
            </el-button>
          </div>
          <FlowCanvas
            v-model="form.graph"
            :user-options="userOptions"
            :role-options="roleOptions"
            :dept-options="deptOptions"
            height="520px"
          />
        </div>

        <!-- 可选表单字段配置 -->
        <div class="border rounded-md p-3 bg-slate-50/60">
          <div class="flex items-center justify-between mb-2">
            <span class="text-sm font-semibold text-slate-700">{{ t('workflow.def.formTitle') }}</span>
            <el-button size="small" plain @click="addFormField">{{ t('workflow.def.addField') }}</el-button>
          </div>
          <div v-for="(f, fIdx) in form.formFields" :key="fIdx" class="flex flex-wrap items-center gap-2 mb-2">
            <el-input v-model="f.key" size="small" :placeholder="t('workflow.def.fieldKey')" style="width: 140px" />
            <el-input v-model="f.label" size="small" :placeholder="t('workflow.def.fieldLabel')" style="width: 150px" />
            <el-select v-model="f.type" size="small" style="width: 110px">
              <el-option label="text" value="text" />
              <el-option label="textarea" value="textarea" />
              <el-option label="number" value="number" />
              <el-option label="select" value="select" />
              <el-option label="date" value="date" />
            </el-select>
            <el-input
              v-if="f.type === 'select'"
              v-model="f.optionsText"
              size="small"
              :placeholder="t('workflow.def.fieldOptions')"
              style="width: 180px"
            />
            <el-checkbox v-model="f.required" size="small">{{ t('workflow.def.fieldRequired') }}</el-checkbox>
            <el-button size="small" link type="danger" @click="removeFormField(fIdx)">{{ t('common.delete') }}</el-button>
          </div>
        </div>
      </div>
    </el-card>

    <SimulateDialog
      v-model="simulateVisible"
      :graph="simulateGraph"
      :form-schema="simulateFormSchema"
      :dept-options="deptOptions"
    />
  </div>
</template>
