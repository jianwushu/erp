<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { Refresh, Search } from '@element-plus/icons-vue'
import { useI18n } from 'vue-i18n'
import DictTag from '@/kernel/components/DictTag.vue'
import { useTable } from '@/kernel/composables/useTable'
import { ListPageLayout, useColumnConfig, type ColumnDef } from '@/erp-kit'
import { formatDateTime } from '@/utils/time'
import { listJobs, runJob, updateJob, type JobDefinition } from '@/modules/scheduler/api'

const { t } = useI18n()
const { loading, list, total, page, pageSize, query, load, search, reset } = useTable(
  listJobs,
  { keyword: '', status: '' },
)

const listColumnDefs: ColumnDef[] = [
  { key: 'jobKey', label: t('scheduler.jobKey'), locked: true },
  { key: 'name', label: t('scheduler.jobName') },
  { key: 'cronExpr', label: t('scheduler.cronExpr') },
  { key: 'status', label: t('common.status') },
  { key: 'lastRunAt', label: t('scheduler.lastRunAt') },
  { key: 'lastStatus', label: t('scheduler.lastStatus') },
  { key: 'lastDuration', label: t('scheduler.lastDuration') },
  { key: 'lastError', label: t('scheduler.lastError') },
]

const {
  visibleKeys: listVisibleKeys,
  isVisible: isColVisible,
  resetColumns: resetListColumns,
} = useColumnConfig('scheduler.job.list', listColumnDefs)

const dialogVisible = ref(false)
const saving = ref(false)
const editingId = ref('')
const editingKey = ref('')
const form = reactive({
  name: '',
  cronExpr: '',
  status: 1,
  remark: '',
  version: 1,
})

function openEdit(row: JobDefinition) {
  editingId.value = row.id
  editingKey.value = row.jobKey
  Object.assign(form, {
    name: row.name,
    cronExpr: row.cronExpr,
    status: row.status,
    remark: row.remark || '',
    version: row.version,
  })
  dialogVisible.value = true
}

async function submit() {
  saving.value = true
  try {
    await updateJob(editingId.value, {
      name: form.name,
      cronExpr: form.cronExpr,
      status: form.status,
      remark: form.remark,
      version: form.version,
    })
    ElMessage.success(t('scheduler.updated'))
    dialogVisible.value = false
    await load()
  } finally {
    saving.value = false
  }
}

async function onRun(row: JobDefinition) {
  try {
    await ElMessageBox.confirm(
      t('scheduler.runConfirm', { name: row.name || row.jobKey }),
      t('common.confirmTitle'),
      { type: 'warning' },
    )
  } catch {
    return
  }
  await runJob(row.id)
  ElMessage.success(t('scheduler.runTriggered'))
  await load()
}

onMounted(load)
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

    <el-table :data="list" v-loading="loading" height="100%" border stripe>
      <el-table-column v-if="isColVisible('jobKey')" prop="jobKey" :label="t('scheduler.jobKey')" min-width="180" show-overflow-tooltip />
      <el-table-column v-if="isColVisible('name')" prop="name" :label="t('scheduler.jobName')" min-width="150" show-overflow-tooltip />
      <el-table-column v-if="isColVisible('cronExpr')" prop="cronExpr" :label="t('scheduler.cronExpr')" width="150">
        <template #default="{ row }">
          <code>{{ row.cronExpr }}</code>
        </template>
      </el-table-column>
      <el-table-column v-if="isColVisible('status')" :label="t('common.status')" width="95">
        <template #default="{ row }">
          <el-tag size="small" :type="row.status === 1 ? 'success' : 'info'">
            {{ row.status === 1 ? t('scheduler.enabled') : t('scheduler.disabled') }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column v-if="isColVisible('lastRunAt')" :label="t('scheduler.lastRunAt')" width="175">
        <template #default="{ row }">{{ row.lastRunAt ? formatDateTime(row.lastRunAt) : '-' }}</template>
      </el-table-column>
      <el-table-column v-if="isColVisible('lastStatus')" :label="t('scheduler.lastStatus')" width="100">
        <template #default="{ row }">
          <DictTag v-if="row.lastStatus" code="job_run_status" :value="row.lastStatus" />
          <span v-else>-</span>
        </template>
      </el-table-column>
      <el-table-column v-if="isColVisible('lastDuration')" :label="t('scheduler.lastDuration')" width="100">
        <template #default="{ row }">{{ row.lastRunAt ? `${row.lastDurationMs} ms` : '-' }}</template>
      </el-table-column>
      <el-table-column v-if="isColVisible('lastError')" prop="lastError" :label="t('scheduler.lastError')" min-width="200" show-overflow-tooltip>
        <template #default="{ row }">
          <span v-if="row.lastError" class="text-red-500">{{ row.lastError }}</span>
          <span v-else>-</span>
        </template>
      </el-table-column>
      <el-table-column :label="t('common.actions')" width="150" fixed="right">
        <template #default="{ row }">
          <div class="erp-row-actions">
            <el-button v-perm="'scheduler:job:edit'" link type="primary" @click="openEdit(row)">{{ t('common.edit') }}</el-button>
            <el-button v-perm="'scheduler:job:run'" link type="warning" @click="onRun(row)">{{ t('scheduler.runNow') }}</el-button>
          </div>
        </template>
      </el-table-column>
    </el-table>

    <template #extra>
      <el-dialog v-model="dialogVisible" :title="t('scheduler.editJob')" width="520px">
        <el-form :model="form" label-width="108px">
          <el-form-item :label="t('scheduler.jobKey')">
            <el-input :model-value="editingKey" disabled />
          </el-form-item>
          <el-form-item :label="t('scheduler.jobName')" required>
            <el-input v-model="form.name" />
          </el-form-item>
          <el-form-item :label="t('scheduler.cronExpr')" required>
            <el-input v-model="form.cronExpr" :placeholder="t('scheduler.cronPlaceholder')" />
          </el-form-item>
          <el-form-item :label="t('common.status')">
            <el-radio-group v-model="form.status">
              <el-radio :value="1">{{ t('scheduler.enabled') }}</el-radio>
              <el-radio :value="0">{{ t('scheduler.disabled') }}</el-radio>
            </el-radio-group>
          </el-form-item>
          <el-form-item :label="t('scheduler.remark')">
            <el-input v-model="form.remark" type="textarea" :rows="3" />
          </el-form-item>
        </el-form>
        <template #footer>
          <el-button @click="dialogVisible = false">{{ t('common.cancel') }}</el-button>
          <el-button type="primary" :loading="saving" @click="submit">{{ t('common.save') }}</el-button>
        </template>
      </el-dialog>
    </template>
  </ListPageLayout>
</template>
