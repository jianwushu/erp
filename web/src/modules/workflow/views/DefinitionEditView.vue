<script setup lang="ts">
import { computed, inject, onMounted, reactive, ref, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import { ArrowLeft, ArrowUp, ArrowDown, View, Download } from '@element-plus/icons-vue'
import { useI18n } from 'vue-i18n'
import { useDict } from '@/kernel/composables/useDict'
import { hasPerm } from '@/kernel/directives/perm'
import { resolveDictLabel } from '@/kernel/i18n'
import {
  createDefinition,
  getDefinition,
  listBizObjectOptions,
  listDeptOptions,
  listRoleOptions,
  listUserOptions,
  normalizeFieldOptions,
  updateDefinition,
  type BizObjectOption,
  type DeptOption,
  type FormField,
  type FormFieldType,
  type RoleOption,
  type UserOption,
  type WfDefinition,
  type WorkflowGraph,
} from '@/modules/workflow/api'
import { createDefaultGraph, resolveDefinitionGraph } from '../utils/graph'
import FlowCanvas from '../components/FlowCanvas.vue'
import SimulateDialog from '../components/SimulateDialog.vue'
import FormDataView from '../components/FormDataView.vue'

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
const bizObjectOptions = ref<BizObjectOption[]>([])
const previewVisible = ref(false)

const FIELD_TYPES: FormFieldType[] = [
  'text',
  'textarea',
  'number',
  'money',
  'date',
  'datetime',
  'select',
  'dict',
  'user',
  'dept',
  'switch',
]

interface EditableFormField {
  key: string
  label: string
  type: FormFieldType
  required: boolean
  placeholder: string
  optionsText: string
  dictCode: string
  unit: string
  precision?: number
  group: string
  span: number
  readonly: boolean
}

const form = reactive({
  code: '',
  name: '',
  bizType: '',
  category: 'general',
  description: '',
  status: 0,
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
  if (
    userOptions.value.length === 0 ||
    roleOptions.value.length === 0 ||
    deptOptions.value.length === 0 ||
    bizObjectOptions.value.length === 0
  ) {
    const [users, roles, depts, bizObjs] = await Promise.all([
      listUserOptions().catch(() => []),
      listRoleOptions().catch(() => []),
      listDeptOptions().catch(() => []),
      listBizObjectOptions().catch(() => []),
    ])
    userOptions.value = users || []
    roleOptions.value = roles || []
    deptOptions.value = depts || []
    bizObjectOptions.value = bizObjs || []
  }
}

function applyDefinitionToForm(row?: WfDefinition) {
  form.code = row?.code || ''
  form.name = row?.name || ''
  form.bizType = row?.bizType || ''
  form.category = row?.category || 'general'
  form.description = row?.description || ''
  form.status = row?.status ?? 0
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
    optionsText: normalizeFieldOptions(f.options)
      .map((o) => (o.label === o.value ? o.value : `${o.label}:${o.value}`))
      .join(','),
    dictCode: f.dictCode || '',
    unit: f.unit || '',
    precision: f.precision,
    group: f.group || '',
    span: f.span || 1,
    readonly: !!f.readonly,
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
    dictCode: '',
    unit: '',
    precision: undefined,
    group: '',
    span: 1,
    readonly: false,
  })
}

function moveFormField(idx: number, delta: number) {
  const target = idx + delta
  if (target < 0 || target >= form.formFields.length) return
  const tmp = form.formFields[idx]
  form.formFields[idx] = form.formFields[target]
  form.formFields[target] = tmp
}

async function importFieldsFromBizObject() {
  if (!form.bizType) return
  const obj = bizObjectOptions.value.find((b) => b.code === form.bizType)
  const fields = obj?.formSchema || []
  if (!obj || fields.length === 0) {
    ElMessage.info(t('workflow.biz.noDefaultFields'))
    return
  }
  try {
    await ElMessageBox.confirm(
      t('workflow.biz.importFieldsConfirm', { name: obj.name }),
      t('common.confirmTitle'),
      { type: 'info' },
    )
  } catch {
    return
  }
  const existing = new Set(form.formFields.map((f) => f.key.trim()))
  let added = 0
  for (const f of fields) {
    if (existing.has(f.key)) continue
    existing.add(f.key)
    form.formFields.push({
      key: f.key,
      label: f.label,
      type: f.type || 'text',
      required: !!f.required,
      placeholder: f.placeholder || '',
      optionsText: normalizeFieldOptions(f.options)
        .map((o) => (o.label === o.value ? o.value : `${o.label}:${o.value}`))
        .join(','),
      dictCode: f.dictCode || '',
      unit: f.unit || '',
      precision: f.precision,
      group: f.group || '',
      span: f.span || 1,
      readonly: !!f.readonly,
    })
    added++
  }
  ElMessage.success(t('workflow.biz.importFieldsDone', { count: added }))
}

function removeFormField(idx: number) {
  form.formFields.splice(idx, 1)
}

function buildFormSchema(): FormField[] {
  return form.formFields
    .filter((f) => f.key.trim() !== '' && f.label.trim() !== '')
    .map((f, idx) => ({
      key: f.key.trim(),
      label: f.label.trim(),
      type: f.type,
      required: f.required,
      placeholder: f.placeholder || undefined,
      options:
        f.type === 'select'
          ? f.optionsText
              .split(',')
              .map((s) => s.trim())
              .filter(Boolean)
              .map((item) => {
                const colon = item.indexOf(':')
                if (colon > 0) {
                  return {
                    label: item.slice(0, colon).trim(),
                    value: item.slice(colon + 1).trim(),
                  }
                }
                return { label: item, value: item }
              })
          : undefined,
      dictCode: f.type === 'dict' && f.dictCode.trim() ? f.dictCode.trim() : undefined,
      unit: (f.type === 'money' || f.type === 'number') && f.unit.trim() ? f.unit.trim() : undefined,
      precision: f.type === 'money' || f.type === 'number' ? f.precision : undefined,
      group: f.group.trim() || undefined,
      span: f.span > 1 ? f.span : undefined,
      readonly: f.readonly || undefined,
      sort: idx + 1,
    }))
}

const mergedFieldOptions = computed<FormField[]>(() => {
  const map = new Map<string, FormField>()
  for (const f of buildFormSchema()) {
    map.set(f.key, f)
  }
  if (form.bizType) {
    const obj = bizObjectOptions.value.find((b) => b.code === form.bizType)
    for (const f of obj?.formSchema || []) {
      if (!map.has(f.key)) {
        map.set(f.key, f)
      }
    }
  }
  return Array.from(map.values())
})

const previewSampleData = computed(() => {
  const data: Record<string, any> = {}
  for (const f of buildFormSchema()) {
    switch (f.type) {
      case 'money':
        data[f.key] = 12345.67
        break
      case 'number':
        data[f.key] = 42
        break
      case 'switch':
        data[f.key] = true
        break
      case 'date':
        data[f.key] = '2026-12-20'
        break
      case 'datetime':
        data[f.key] = '2026-12-20 10:30:00'
        break
      case 'select':
        data[f.key] = f.options?.[0] ? (typeof f.options[0] === 'string' ? f.options[0] : f.options[0].value) : ''
        break
      default:
        data[f.key] = `${f.label} 示例`
    }
  }
  return data
})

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

  const payload: Record<string, any> = {
    code: form.code.trim(),
    name: form.name.trim(),
    bizType: form.bizType.trim(),
    category: form.category,
    description: form.description.trim(),
    version: form.version,
    settings: {
      allowWithdrawAfterFirstApprove: form.allowWithdrawAfterFirstApprove,
    },
    graph: cleanedGraph,
    formSchema: buildFormSchema(),
  }
  if (!editingId.value) {
    payload.status = 0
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
            <el-form-item :label="t('workflow.biz.label')">
              <el-select
                v-model="form.bizType"
                clearable
                filterable
                :placeholder="t('workflow.biz.general')"
                class="w-full"
              >
                <el-option :label="t('workflow.biz.general')" value="" />
                <el-option
                  v-for="b in bizObjectOptions"
                  :key="b.code"
                  :label="`${b.name} (${b.code})`"
                  :value="b.code"
                />
              </el-select>
            </el-form-item>
            <el-form-item :label="t('workflow.common.category')">
              <el-select v-model="form.category" class="w-full">
                <el-option v-for="d in catDict" :key="d.value" :label="resolveDictLabel(d)" :value="d.value" />
              </el-select>
            </el-form-item>
          </div>

          <div class="grid grid-cols-1 md:grid-cols-2 xl:grid-cols-4 gap-x-4 items-center">
            <el-form-item :label="t('workflow.def.description')" class="xl:col-span-2">
              <el-input v-model="form.description" :placeholder="t('workflow.def.description')" />
            </el-form-item>
            <el-form-item :label="t('common.status')">
              <div class="flex items-center gap-2">
                <el-tag size="small" :type="form.status === 1 ? 'success' : 'info'">
                  {{ form.status === 1 ? t('common.enabled') : t('common.disabled') }}
                </el-tag>
                <span class="text-xs text-slate-400">{{ t('workflow.statusSwitch.editStatusHint') }}</span>
              </div>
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
            :field-options="mergedFieldOptions"
            height="520px"
          />
        </div>

        <!-- 表单字段配置 -->
        <div class="border rounded-md p-3 bg-slate-50/60">
          <div class="flex flex-wrap items-center justify-between gap-2 mb-2">
            <span class="text-sm font-semibold text-slate-700">{{ t('workflow.def.formTitle') }}</span>
            <div class="flex items-center gap-2">
              <el-button
                v-if="form.bizType"
                size="small"
                plain
                type="primary"
                :icon="Download"
                @click="importFieldsFromBizObject"
              >
                {{ t('workflow.biz.importFields') }}
              </el-button>
              <el-button
                size="small"
                plain
                :icon="View"
                @click="previewVisible = true"
              >
                {{ t('workflow.formView.preview') }}
              </el-button>
              <el-button size="small" plain @click="addFormField">{{ t('workflow.def.addField') }}</el-button>
            </div>
          </div>

          <el-table v-if="form.formFields.length > 0" :data="form.formFields" border size="small">
            <el-table-column :label="t('workflow.def.fieldLabel')" min-width="130">
              <template #default="{ row }">
                <el-input v-model="row.label" size="small" :placeholder="t('workflow.def.fieldLabel')" />
              </template>
            </el-table-column>
            <el-table-column :label="t('workflow.def.fieldKey')" min-width="130">
              <template #default="{ row }">
                <el-input v-model="row.key" size="small" :placeholder="t('workflow.def.fieldKey')" />
              </template>
            </el-table-column>
            <el-table-column label="Type" width="120">
              <template #default="{ row }">
                <el-select v-model="row.type" size="small" class="w-full">
                  <el-option v-for="tp in FIELD_TYPES" :key="tp" :label="tp" :value="tp" />
                </el-select>
              </template>
            </el-table-column>
            <el-table-column :label="t('workflow.def.fieldRequired')" width="68" align="center">
              <template #default="{ row }">
                <el-checkbox v-model="row.required" size="small" />
              </template>
            </el-table-column>
            <el-table-column :label="`${t('workflow.formView.options')} / ${t('workflow.formView.dictCode')} / ${t('workflow.formView.unit')}`" min-width="190">
              <template #default="{ row }">
                <el-input
                  v-if="row.type === 'select'"
                  v-model="row.optionsText"
                  size="small"
                  placeholder="标签:值,标签2:值2"
                />
                <el-input
                  v-else-if="row.type === 'dict'"
                  v-model="row.dictCode"
                  size="small"
                  :placeholder="t('workflow.formView.dictCode')"
                />
                <div v-else-if="row.type === 'money' || row.type === 'number'" class="flex items-center gap-1">
                  <el-input v-model="row.unit" size="small" :placeholder="t('workflow.formView.unit')" style="width: 72px" />
                  <el-input-number
                    v-model="row.precision"
                    size="small"
                    :min="0"
                    :max="6"
                    controls-position="right"
                    :placeholder="t('workflow.formView.precision')"
                    style="width: 90px"
                  />
                </div>
                <span v-else class="text-xs text-slate-400">-</span>
              </template>
            </el-table-column>
            <el-table-column :label="t('workflow.formView.group')" width="120">
              <template #default="{ row }">
                <el-input v-model="row.group" size="small" :placeholder="t('workflow.formView.group')" />
              </template>
            </el-table-column>
            <el-table-column :label="t('workflow.formView.span')" width="84">
              <template #default="{ row }">
                <el-select v-model="row.span" size="small" class="w-full">
                  <el-option :label="'1'" :value="1" />
                  <el-option :label="'2'" :value="2" />
                  <el-option :label="'3'" :value="3" />
                </el-select>
              </template>
            </el-table-column>
            <el-table-column :label="t('common.actions')" width="110" align="center" fixed="right">
              <template #default="{ $index }">
                <el-button link size="small" :icon="ArrowUp" :disabled="$index === 0" @click="moveFormField($index, -1)" />
                <el-button
                  link
                  size="small"
                  :icon="ArrowDown"
                  :disabled="$index === form.formFields.length - 1"
                  @click="moveFormField($index, 1)"
                />
                <el-button link size="small" type="danger" @click="removeFormField($index)">
                  {{ t('common.delete') }}
                </el-button>
              </template>
            </el-table-column>
          </el-table>
        </div>
      </div>
    </el-card>

    <SimulateDialog
      v-model="simulateVisible"
      :graph="simulateGraph"
      :form-schema="simulateFormSchema"
      :dept-options="deptOptions"
    />

    <el-dialog v-model="previewVisible" :title="t('workflow.formView.preview')" width="680px">
      <FormDataView
        v-if="buildFormSchema().length > 0"
        :schema="buildFormSchema()"
        :data="previewSampleData"
        :users="userOptions"
        :depts="deptOptions"
      />
      <el-empty v-else :description="t('workflow.formView.emptyPreview')" />
    </el-dialog>
  </div>
</template>
