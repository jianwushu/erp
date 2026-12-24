<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { Search, Refresh, Plus } from '@element-plus/icons-vue'
import { useI18n } from 'vue-i18n'
import { ListPageLayout, useActionColWidth, useColumnConfig } from '@/erp-kit'
import DictTag from '@/kernel/components/DictTag.vue'
import { useDict } from '@/kernel/composables/useDict'
import { useTable } from '@/kernel/composables/useTable'
import { hasPerm } from '@/kernel/directives/perm'
import { resolveDictLabel } from '@/kernel/i18n'
import { formatDateTime } from '@/utils/time'
import {
  listDeptOptions,
  listEnabledDefinitions,
  listMyInstances,
  listUserOptions,
  startInstance,
  withdrawInstance,
  type DeptOption,
  type FormField,
  type UserOption,
  type WfDefinition,
  type WfInstance,
} from '@/modules/workflow/api'
import InstanceDetailDrawer from '../components/InstanceDetailDrawer.vue'

const { t } = useI18n()
const statusDict = useDict('wf_instance_status')
const { loading, list, total, page, pageSize, query, load, search, reset } = useTable(listMyInstances, {
  keyword: '',
  status: '',
})

const { columns, visibleKeys, isVisible, resetColumns } = useColumnConfig('workflow.mine.list', [
  { key: 'title', label: t('workflow.common.title'), locked: true },
  { key: 'definitionName', label: t('workflow.common.definition') },
  { key: 'currentNodeName', label: t('workflow.common.currentNode') },
  { key: 'status', label: t('workflow.common.status') },
  { key: 'createdAt', label: t('workflow.common.createdAt') },
])

const actionColWidth = useActionColWidth(list, (row) => {
  const labels = [t('workflow.common.detail')]
  if (row.status === 'pending' && hasPerm('workflow:instance:withdraw')) {
    labels.push(t('workflow.common.withdraw'))
  }
  return labels
})

const drawerVisible = ref(false)
const activeInstanceId = ref('')

const startVisible = ref(false)
const saving = ref(false)
const enabledDefs = ref<WfDefinition[]>([])
const userOptions = ref<UserOption[]>([])
const deptOptions = ref<DeptOption[]>([])
const orgOptionsLoaded = ref({ users: false, depts: false })
const startForm = reactive({
  definitionId: '',
  title: '',
  summary: '',
  formData: {} as Record<string, any>,
})

const selectedDef = computed(() => enabledDefs.value.find((d) => d.id === startForm.definitionId) || null)

function getDictOptions(dictCode?: string) {
  return dictCode ? useDict(dictCode).value : []
}

async function ensureFieldOptions(fields: FormField[] = selectedDef.value?.formSchema || []) {
  const tasks: Promise<void>[] = []
  if (!orgOptionsLoaded.value.users && fields.some((f) => f.type === 'user')) {
    tasks.push(
      listUserOptions()
        .then((res) => {
          userOptions.value = res || []
          orgOptionsLoaded.value.users = true
        })
        .catch(() => {}),
    )
  }
  if (!orgOptionsLoaded.value.depts && fields.some((f) => f.type === 'dept')) {
    tasks.push(
      listDeptOptions()
        .then((res) => {
          deptOptions.value = res || []
          orgOptionsLoaded.value.depts = true
        })
        .catch(() => {}),
    )
  }
  if (tasks.length > 0) await Promise.all(tasks)
}

function isEmptyFieldValue(val: unknown): boolean {
  if (val === undefined || val === null) return true
  if (typeof val === 'string') return val.trim() === ''
  if (Array.isArray(val)) return val.length === 0
  return false
}

async function openStartDialog() {
  enabledDefs.value = (await listEnabledDefinitions().catch(() => [])) || []
  startForm.definitionId = enabledDefs.value[0]?.id || ''
  startForm.title = ''
  startForm.summary = ''
  startForm.formData = {}
  await ensureFieldOptions()
  startVisible.value = true
}

function onDefChange() {
  startForm.formData = {}
  void ensureFieldOptions()
}

async function submitStart() {
  if (!startForm.definitionId) {
    ElMessage.warning(t('workflow.instance.selectDef'))
    return
  }
  if (!startForm.title.trim()) {
    ElMessage.warning(t('workflow.instance.titlePlaceholder'))
    return
  }
  const fields = selectedDef.value?.formSchema || []
  for (const f of fields) {
    if (f.required && isEmptyFieldValue(startForm.formData[f.key])) {
      ElMessage.warning(`${f.label}（${t('workflow.def.fieldRequired')}）`)
      return
    }
  }
  saving.value = true
  try {
    await startInstance({
      definitionId: startForm.definitionId,
      title: startForm.title.trim(),
      summary: startForm.summary.trim(),
      formData: startForm.formData,
    })
    ElMessage.success(t('workflow.instance.started'))
    startVisible.value = false
    await load()
  } finally {
    saving.value = false
  }
}

async function onWithdraw(row: WfInstance) {
  try {
    await ElMessageBox.confirm(t('workflow.instance.withdrawConfirm', { title: row.title }), t('common.confirmTitle'), {
      type: 'warning',
    })
  } catch {
    return
  }
  await withdrawInstance(row.id)
  ElMessage.success(t('workflow.instance.withdrawn'))
  await load()
}

function openDetail(row: WfInstance) {
  activeInstanceId.value = row.id
  drawerVisible.value = true
}

onMounted(load)
</script>

<template>
  <ListPageLayout
    :loading="loading"
    :columns="columns"
    v-model:visible-keys="visibleKeys"
    v-model:page="page"
    v-model:page-size="pageSize"
    :total="total"
    @reset-columns="resetColumns"
    @refresh="load"
    @page-change="load"
  >
    <template #search>
      <el-form :inline="true" @submit.prevent="search">
        <el-form-item :label="t('workflow.common.keyword')">
          <el-input v-model="query.keyword" :placeholder="t('workflow.common.keywordPlaceholder')" clearable />
        </el-form-item>
        <el-form-item :label="t('workflow.common.status')">
          <el-select v-model="query.status" :placeholder="t('common.all')" clearable style="width: 130px">
            <el-option v-for="d in statusDict" :key="d.value" :label="resolveDictLabel(d)" :value="d.value" />
          </el-select>
        </el-form-item>
        <el-form-item>
          <el-button type="primary" :icon="Search" native-type="submit">{{ t('common.search') }}</el-button>
          <el-button :icon="Refresh" @click="reset">{{ t('common.reset') }}</el-button>
        </el-form-item>
      </el-form>
    </template>

    <template #toolbar>
      <el-button v-perm="'workflow:instance:start'" type="primary" :icon="Plus" @click="openStartDialog">
        {{ t('workflow.common.start') }}
      </el-button>
    </template>

    <el-table :data="list" v-loading="loading" border stripe height="100%">
      <el-table-column :label="t('workflow.common.title')" min-width="220" show-overflow-tooltip>
        <template #default="{ row }">
          <el-link type="primary" underline="never" @click="openDetail(row)">{{ row.title }}</el-link>
        </template>
      </el-table-column>
      <el-table-column
        v-if="isVisible('definitionName')"
        prop="definitionName"
        :label="t('workflow.common.definition')"
        min-width="150"
        show-overflow-tooltip
      />
      <el-table-column
        v-if="isVisible('currentNodeName')"
        :label="t('workflow.common.currentNode')"
        min-width="150"
        show-overflow-tooltip
      >
        <template #default="{ row }">{{ row.currentNodeName || '-' }}</template>
      </el-table-column>
      <el-table-column v-if="isVisible('status')" :label="t('workflow.common.status')" width="105" align="center">
        <template #default="{ row }"><DictTag code="wf_instance_status" :value="row.status" /></template>
      </el-table-column>
      <el-table-column v-if="isVisible('createdAt')" :label="t('workflow.common.createdAt')" width="175">
        <template #default="{ row }">{{ formatDateTime(row.createdAt) }}</template>
      </el-table-column>
      <el-table-column :label="t('common.actions')" :width="actionColWidth" fixed="right">
        <template #default="{ row }">
          <div class="erp-row-actions">
            <el-button link type="primary" @click="openDetail(row)">{{ t('workflow.common.detail') }}</el-button>
            <el-button
              v-if="row.status === 'pending'"
              v-perm="'workflow:instance:withdraw'"
              link
              type="danger"
              @click="onWithdraw(row)"
            >
              {{ t('workflow.common.withdraw') }}
            </el-button>
          </div>
        </template>
      </el-table-column>
    </el-table>

    <template #extra>
      <el-dialog v-model="startVisible" :title="t('workflow.instance.startTitle')" width="560px" destroy-on-close>
        <div v-if="enabledDefs.length === 0" class="text-sm text-slate-500 py-4 text-center">
          {{ t('workflow.instance.noEnabledDefs') }}
        </div>
        <el-form v-else label-width="100px">
          <el-form-item :label="t('workflow.common.definition')" required>
            <el-select v-model="startForm.definitionId" class="w-full" @change="onDefChange">
              <el-option v-for="d in enabledDefs" :key="d.id" :label="`${d.name} (${d.code})`" :value="d.id" />
            </el-select>
          </el-form-item>
          <el-form-item :label="t('workflow.common.title')" required>
            <el-input v-model="startForm.title" :placeholder="t('workflow.instance.titlePlaceholder')" />
          </el-form-item>
          <el-form-item :label="t('workflow.common.summary')">
            <el-input
              v-model="startForm.summary"
              type="textarea"
              :rows="2"
              :placeholder="t('workflow.instance.summaryPlaceholder')"
            />
          </el-form-item>

          <!-- 动态表单字段 -->
          <template v-if="selectedDef && (selectedDef.formSchema || []).length > 0">
            <el-divider content-position="left">{{ t('workflow.detail.formData') }}</el-divider>
            <el-form-item
              v-for="field in selectedDef.formSchema"
              :key="field.key"
              :label="field.label"
              :required="field.required"
            >
              <el-input-number
                v-if="field.type === 'number' || field.type === 'money'"
                v-model="startForm.formData[field.key]"
                :precision="field.precision ?? (field.type === 'money' ? 2 : undefined)"
                class="w-full"
              />
              <el-switch
                v-else-if="field.type === 'switch'"
                v-model="startForm.formData[field.key]"
              />
              <el-select
                v-else-if="field.type === 'select'"
                v-model="startForm.formData[field.key]"
                class="w-full"
                clearable
              >
                <el-option
                  v-for="opt in field.options || []"
                  :key="typeof opt === 'string' ? opt : opt.value"
                  :label="typeof opt === 'string' ? opt : opt.label"
                  :value="typeof opt === 'string' ? opt : opt.value"
                />
              </el-select>
              <el-select
                v-else-if="field.type === 'dict'"
                v-model="startForm.formData[field.key]"
                class="w-full"
                clearable
                filterable
                :placeholder="field.placeholder"
              >
                <el-option
                  v-for="d in getDictOptions(field.dictCode)"
                  :key="d.value"
                  :label="resolveDictLabel(d)"
                  :value="d.value"
                />
              </el-select>
              <el-select
                v-else-if="field.type === 'user'"
                v-model="startForm.formData[field.key]"
                class="w-full"
                clearable
                filterable
                :placeholder="field.placeholder || t('workflow.def.selectUsers')"
              >
                <el-option
                  v-for="u in userOptions"
                  :key="u.id"
                  :label="u.nickname ? `${u.nickname} (${u.username})` : u.username"
                  :value="u.id"
                />
              </el-select>
              <el-select
                v-else-if="field.type === 'dept'"
                v-model="startForm.formData[field.key]"
                class="w-full"
                clearable
                filterable
                :placeholder="field.placeholder || t('workflow.simulate.initiatorDeptPlaceholder')"
              >
                <el-option
                  v-for="d in deptOptions"
                  :key="d.id"
                  :label="d.name"
                  :value="d.id"
                />
              </el-select>
              <el-date-picker
                v-else-if="field.type === 'date'"
                v-model="startForm.formData[field.key]"
                type="date"
                value-format="YYYY-MM-DD"
                class="w-full"
              />
              <el-date-picker
                v-else-if="field.type === 'datetime'"
                v-model="startForm.formData[field.key]"
                type="datetime"
                value-format="YYYY-MM-DD HH:mm:ss"
                class="w-full"
              />
              <el-input
                v-else-if="field.type === 'textarea'"
                v-model="startForm.formData[field.key]"
                type="textarea"
                :rows="2"
                :placeholder="field.placeholder"
              />
              <el-input v-else v-model="startForm.formData[field.key]" :placeholder="field.placeholder" />
            </el-form-item>
          </template>
        </el-form>
        <template #footer>
          <el-button @click="startVisible = false">{{ t('common.cancel') }}</el-button>
          <el-button type="primary" :disabled="enabledDefs.length === 0" :loading="saving" @click="submitStart">
            {{ t('common.confirm') }}
          </el-button>
        </template>
      </el-dialog>

      <InstanceDetailDrawer v-model="drawerVisible" :instance-id="activeInstanceId" />
    </template>
  </ListPageLayout>
</template>
