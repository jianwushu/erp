<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { Plus, Refresh, Search } from '@element-plus/icons-vue'
import { useI18n } from 'vue-i18n'
import DictTag from '@/kernel/components/DictTag.vue'
import { useTable } from '@/kernel/composables/useTable'
import { AuditColumns, ListPageLayout, sortNumeric, useColumnConfig, type ColumnDef } from '@/kit'
import { formatDateTime } from '@/utils/time'
import ParamForm from '../components/ParamForm.vue'
import {
  createJob,
  deleteJob,
  listJobTypes,
  listJobs,
  runJob,
  syncJobs,
  updateJob,
  type JobDefinition,
  type JobTypeInfo,
  type UpdateJobPayload,
} from '../api'

const { t } = useI18n()
const { loading, list, total, page, pageSize, query, load, search, reset } = useTable(
  listJobs,
  { keyword: '', status: '' },
)

const jobTypes = ref<JobTypeInfo[]>([])
const jobTypeMap = computed(() => new Map(jobTypes.value.map(j => [j.key, j])))

async function loadJobTypes() {
  jobTypes.value = (await listJobTypes()) || []
}

function defaultsFor(type?: JobTypeInfo): Record<string, any> {
  const out: Record<string, any> = {}
  if (!type) return out
  for (const p of type.params || []) {
    if (p.default !== undefined && p.default !== null) out[p.key] = p.default
  }
  return out
}

const listColumnDefs = computed<ColumnDef[]>(() => ([
  { key: 'jobKey', label: t('scheduler.jobKey'), locked: true },
  { key: 'name', label: t('scheduler.jobName') },
  { key: 'cronExpr', label: t('scheduler.cronExpr') },
  { key: 'timeoutSec', label: t('scheduler.timeoutSec') },
  { key: 'status', label: t('common.status') },
  { key: 'lastRunAt', label: t('scheduler.lastRunAt') },
  { key: 'lastStatus', label: t('scheduler.lastStatus') },
  { key: 'lastDuration', label: t('scheduler.lastDuration') },
  { key: 'lastError', label: t('scheduler.lastError') },
  { key: 'createdBy', label: t('common.createdBy'), defaultVisible: false },
  { key: 'createdAt', label: t('common.createdAt'), defaultVisible: false },
  { key: 'updatedBy', label: t('common.updatedBy'), defaultVisible: false },
  { key: 'updatedAt', label: t('common.updatedAt'), defaultVisible: false },
]))

const {
  visibleKeys: listVisibleKeys,
  isVisible: isColVisible,
  resetColumns: resetListColumns,
} = useColumnConfig('scheduler.job.list', listColumnDefs)

const dialogVisible = ref(false)
const dialogMode = ref<'create' | 'edit'>('create')
const saving = ref(false)
const editingId = ref('')
const editingKey = ref('')
const editingVersion = ref(1)
const form = reactive({
  name: '',
  cronExpr: '',
  timeoutSec: 300,
  status: 0,
  remark: '',
  params: {} as Record<string, any>,
})
const currentType = computed(() => (editingKey.value ? jobTypeMap.value.get(editingKey.value) : undefined))

async function openCreate() {
  if (!jobTypes.value.length) await loadJobTypes()
  dialogMode.value = 'create'
  editingId.value = ''
  editingKey.value = ''
  editingVersion.value = 1
  Object.assign(form, { name: '', cronExpr: '', timeoutSec: 300, status: 0, remark: '', params: {} })
  dialogVisible.value = true
}

function onJobTypeChange(key: string) {
  editingKey.value = key
  const type = jobTypeMap.value.get(key)
  if (!type) return
  form.name = type.name
  form.cronExpr = type.defaultCron || ''
  form.timeoutSec = type.defaultTimeoutSec || 300
  form.params = defaultsFor(type)
}

async function openEdit(row: JobDefinition) {
  if (!jobTypes.value.length) await loadJobTypes()
  dialogMode.value = 'edit'
  editingId.value = row.id
  editingKey.value = row.jobKey
  editingVersion.value = row.version
  Object.assign(form, {
    name: row.name,
    cronExpr: row.cronExpr,
    timeoutSec: row.timeoutSec || 300,
    status: row.status,
    remark: row.remark || '',
    params: { ...(row.params || {}) },
  })
  dialogVisible.value = true
}

async function submit() {
  if (dialogMode.value === 'create' && !editingKey.value) {
    ElMessage.warning(t('scheduler.selectJobType'))
    return
  }
  saving.value = true
  try {
    if (dialogMode.value === 'create') {
      await createJob({
        jobKey: editingKey.value,
        name: form.name,
        cronExpr: form.cronExpr,
        timeoutSec: form.timeoutSec,
        params: form.params,
        status: form.status,
        remark: form.remark,
      })
      ElMessage.success(t('scheduler.created'))
    } else {
      const payload: UpdateJobPayload = {
        name: form.name,
        cronExpr: form.cronExpr,
        timeoutSec: form.timeoutSec,
        status: form.status,
        remark: form.remark,
        version: editingVersion.value,
      }
      if (currentType.value) payload.params = form.params
      await updateJob(editingId.value, payload)
      ElMessage.success(t('scheduler.updated'))
    }
    dialogVisible.value = false
    await Promise.all([load(), loadJobTypes()])
  } finally {
    saving.value = false
  }
}

const syncing = ref(false)
async function onSync() {
  syncing.value = true
  try {
    const res = await syncJobs()
    ElMessage.success(t('scheduler.syncResult', { created: res?.created ?? 0 }))
    await Promise.all([load(), loadJobTypes()])
  } finally {
    syncing.value = false
  }
}

async function onDelete(row: JobDefinition) {
  try {
    await ElMessageBox.confirm(
      t('scheduler.deleteConfirm', { name: row.name || row.jobKey }),
      t('common.confirmTitle'),
      { type: 'warning' },
    )
  } catch {
    return
  }
  await deleteJob(row.id)
  ElMessage.success(t('scheduler.deleted'))
  await Promise.all([load(), loadJobTypes()])
}

const runVisible = ref(false)
const runTarget = ref<JobDefinition | null>(null)
const runParams = ref<Record<string, any>>({})
const running = ref(false)
const runType = computed(() => (runTarget.value ? jobTypeMap.value.get(runTarget.value.jobKey) : undefined))

function openRun(row: JobDefinition) {
  runTarget.value = row
  const type = jobTypeMap.value.get(row.jobKey)
  runParams.value = { ...defaultsFor(type), ...(row.params || {}) }
  runVisible.value = true
}

async function confirmRun() {
  if (!runTarget.value) return
  running.value = true
  try {
    await runJob(runTarget.value.id, runParams.value)
    ElMessage.success(t('scheduler.runTriggered'))
    runVisible.value = false
    await load()
  } finally {
    running.value = false
  }
}

onMounted(async () => {
  await Promise.all([load(), loadJobTypes()])
})
</script>

<template>
  <ListPageLayout
    v-model:visible-keys="listVisibleKeys"
    v-model:page="page"
    v-model:page-size="pageSize"
    :loading="loading"
    :columns="listColumnDefs"
    :total="total"
    @refresh="load"
    @page-change="load"
    @reset-columns="resetListColumns"
  >
    <template #search>
      <el-form :inline="true" @submit.prevent="search">
        <el-form-item :label="t('scheduler.keyword')">
          <el-input v-model="query.keyword" :placeholder="t('scheduler.keywordPlaceholder')" clearable style="width: 200px" @keyup.enter="search" />
        </el-form-item>
        <el-form-item :label="t('common.status')">
          <el-select v-model="query.status" :placeholder="t('common.all')" clearable style="width: 120px">
            <el-option :label="t('scheduler.enabled')" value="1" />
            <el-option :label="t('scheduler.disabled')" value="0" />
          </el-select>
        </el-form-item>
        <el-form-item>
          <el-button type="primary" :icon="Search" native-type="submit">{{ t('common.search') }}</el-button>
          <el-button :icon="Refresh" @click="reset">{{ t('common.reset') }}</el-button>
        </el-form-item>
      </el-form>
    </template>

    <template #toolbar>
      <el-button v-perm="'scheduler:job:create'" type="primary" :icon="Plus" @click="openCreate">{{ t('scheduler.addJob') }}</el-button>
      <el-button v-perm="'scheduler:job:sync'" :icon="Refresh" :loading="syncing" @click="onSync">{{ t('scheduler.syncDefaults') }}</el-button>
    </template>

    <el-table :data="list" v-loading="loading" height="100%" border stripe>
      <el-table-column v-if="isColVisible('jobKey')" prop="jobKey" :label="t('scheduler.jobKey')" min-width="180" show-overflow-tooltip sortable />
      <el-table-column v-if="isColVisible('name')" prop="name" :label="t('scheduler.jobName')" min-width="180" show-overflow-tooltip sortable>
        <template #default="{ row }">
          <span>{{ row.name }}</span>
          <el-tag v-if="row.registered === false" size="small" type="warning" style="margin-left: 6px">{{ t('scheduler.jobOffline') }}</el-tag>
        </template>
      </el-table-column>
      <el-table-column v-if="isColVisible('cronExpr')" prop="cronExpr" :label="t('scheduler.cronExpr')" width="150" sortable>
        <template #default="{ row }">
          <code>{{ row.cronExpr }}</code>
        </template>
      </el-table-column>
      <el-table-column v-if="isColVisible('timeoutSec')" prop="timeoutSec" :label="t('scheduler.timeoutSec')" width="100" sortable :sort-method="sortNumeric('timeoutSec')">
        <template #default="{ row }">{{ row.timeoutSec }} s</template>
      </el-table-column>
      <el-table-column v-if="isColVisible('status')" prop="status" :label="t('common.status')" width="95" sortable>
        <template #default="{ row }">
          <el-tag size="small" :type="row.status === 1 ? 'success' : 'info'">
            {{ row.status === 1 ? t('scheduler.enabled') : t('scheduler.disabled') }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column v-if="isColVisible('lastRunAt')" prop="lastRunAt" :label="t('scheduler.lastRunAt')" width="175" sortable>
        <template #default="{ row }">{{ row.lastRunAt ? formatDateTime(row.lastRunAt) : '-' }}</template>
      </el-table-column>
      <el-table-column v-if="isColVisible('lastStatus')" prop="lastStatus" :label="t('scheduler.lastStatus')" width="100" sortable>
        <template #default="{ row }">
          <DictTag v-if="row.lastStatus" code="job_run_status" :value="row.lastStatus" />
          <span v-else>-</span>
        </template>
      </el-table-column>
      <el-table-column v-if="isColVisible('lastDuration')" prop="lastDurationMs" :label="t('scheduler.lastDuration')" width="100" sortable :sort-method="sortNumeric('lastDurationMs')">
        <template #default="{ row }">{{ row.lastRunAt ? `${row.lastDurationMs} ms` : '-' }}</template>
      </el-table-column>
      <el-table-column v-if="isColVisible('lastError')" prop="lastError" :label="t('scheduler.lastError')" min-width="200" show-overflow-tooltip>
        <template #default="{ row }">
          <span v-if="row.lastError" class="text-red-500">{{ row.lastError }}</span>
          <span v-else>-</span>
        </template>
      </el-table-column>
      <AuditColumns :is-visible="isColVisible" />
      <el-table-column :label="t('common.actions')" width="190" fixed="right">
        <template #default="{ row }">
          <div class="ba-row-actions">
            <el-button v-perm="'scheduler:job:edit'" link type="primary" @click="openEdit(row)">{{ t('common.edit') }}</el-button>
            <el-button v-perm="'scheduler:job:run'" link type="warning" :disabled="row.registered === false" @click="openRun(row)">{{ t('scheduler.runNow') }}</el-button>
            <el-button v-perm="'scheduler:job:remove'" link type="danger" @click="onDelete(row)">{{ t('common.delete') }}</el-button>
          </div>
        </template>
      </el-table-column>
    </el-table>

    <template #extra>
      <el-dialog v-model="dialogVisible" :title="dialogMode === 'create' ? t('scheduler.addJob') : t('scheduler.editJob')" width="560px">
        <el-form :model="form" label-width="108px">
          <el-form-item :label="t('scheduler.jobType')" required>
            <el-select
              v-if="dialogMode === 'create'"
              v-model="editingKey"
              :placeholder="t('scheduler.selectJobType')"
              style="width: 100%"
              @change="onJobTypeChange"
            >
              <el-option
                v-for="jt in jobTypes"
                :key="jt.key"
                :label="`${jt.name}（${jt.key}）`"
                :value="jt.key"
                :disabled="jt.instantiated"
              />
            </el-select>
            <el-input v-else :model-value="editingKey" disabled />
          </el-form-item>
          <el-form-item v-if="dialogMode === 'create' && currentType?.description" :label="t('scheduler.jobDesc')">
            <span class="scheduler-job-desc">{{ currentType.description }}</span>
          </el-form-item>
          <el-form-item :label="t('scheduler.jobName')" required>
            <el-input v-model="form.name" />
          </el-form-item>
          <el-form-item :label="t('scheduler.cronExpr')" required>
            <el-input v-model="form.cronExpr" :placeholder="t('scheduler.cronPlaceholder')" />
          </el-form-item>
          <el-form-item :label="t('scheduler.timeoutSec')" required>
            <el-input-number v-model="form.timeoutSec" :min="1" :max="86400" style="width: 180px" />
            <span class="scheduler-timeout-unit">{{ t('scheduler.timeoutUnit') }}</span>
          </el-form-item>
          <el-form-item :label="t('common.status')">
            <el-radio-group v-model="form.status">
              <el-radio :value="1">{{ t('scheduler.enabled') }}</el-radio>
              <el-radio :value="0">{{ t('scheduler.disabled') }}</el-radio>
            </el-radio-group>
          </el-form-item>
          <template v-if="currentType && currentType.params && currentType.params.length">
            <el-divider content-position="left">{{ t('scheduler.defaultParams') }}</el-divider>
            <ParamForm v-model="form.params" :schema="currentType.params" />
          </template>
          <el-form-item :label="t('scheduler.remark')">
            <el-input v-model="form.remark" type="textarea" :rows="3" />
          </el-form-item>
        </el-form>
        <template #footer>
          <el-button @click="dialogVisible = false">{{ t('common.cancel') }}</el-button>
          <el-button type="primary" :loading="saving" @click="submit">{{ t('common.save') }}</el-button>
        </template>
      </el-dialog>

      <el-dialog v-model="runVisible" :title="t('scheduler.runJobTitle', { name: runTarget?.name || runTarget?.jobKey || '' })" width="520px">
        <template v-if="runType && runType.params && runType.params.length">
          <el-form label-width="108px">
            <ParamForm v-model="runParams" :schema="runType.params" />
          </el-form>
        </template>
        <div v-else class="scheduler-run-tip">{{ t('scheduler.noParamsTip') }}</div>
        <template #footer>
          <el-button @click="runVisible = false">{{ t('common.cancel') }}</el-button>
          <el-button type="warning" :loading="running" @click="confirmRun">{{ t('scheduler.runNow') }}</el-button>
        </template>
      </el-dialog>
    </template>
  </ListPageLayout>
</template>

<style scoped>
.scheduler-job-desc {
  font-size: 13px;
  color: var(--el-text-color-secondary);
}
.scheduler-timeout-unit {
  margin-left: 8px;
  color: var(--el-text-color-secondary);
}
.scheduler-run-tip {
  padding: 8px 0;
  color: var(--el-text-color-regular);
}
</style>
