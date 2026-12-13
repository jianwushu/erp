<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { useI18n } from 'vue-i18n'
import DictTag from '@/kernel/components/DictTag.vue'
import { useTable } from '@/kernel/composables/useTable'
import { formatDateTime } from '@/utils/time'
import { listJobs, runJob, updateJob, type JobDefinition } from '../api'

const { t } = useI18n()
const { loading, list, total, page, pageSize, query, load, search, reset } = useTable(
  listJobs,
  { keyword: '', status: '' },
)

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
  <el-card shadow="never">
    <div class="flex flex-wrap items-center justify-between gap-2 mb-4">
      <el-form inline @submit.prevent="search">
        <el-form-item :label="t('scheduler.keyword')">
          <el-input v-model="query.keyword" :placeholder="t('scheduler.keywordPlaceholder')" clearable />
        </el-form-item>
        <el-form-item :label="t('common.status')">
          <el-select v-model="query.status" :placeholder="t('common.all')" clearable style="width: 120px">
            <el-option :label="t('scheduler.enabled')" value="1" />
            <el-option :label="t('scheduler.disabled')" value="0" />
          </el-select>
        </el-form-item>
        <el-form-item>
          <el-button type="primary" native-type="submit">{{ t('common.search') }}</el-button>
          <el-button @click="reset">{{ t('common.reset') }}</el-button>
        </el-form-item>
      </el-form>
    </div>

    <el-table :data="list" v-loading="loading" border stripe>
      <el-table-column prop="jobKey" :label="t('scheduler.jobKey')" min-width="180" show-overflow-tooltip />
      <el-table-column prop="name" :label="t('scheduler.jobName')" min-width="150" show-overflow-tooltip />
      <el-table-column prop="cronExpr" :label="t('scheduler.cronExpr')" width="150">
        <template #default="{ row }">
          <code>{{ row.cronExpr }}</code>
        </template>
      </el-table-column>
      <el-table-column :label="t('common.status')" width="90">
        <template #default="{ row }">
          <el-tag size="small" :type="row.status === 1 ? 'success' : 'info'">
            {{ row.status === 1 ? t('scheduler.enabled') : t('scheduler.disabled') }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column :label="t('scheduler.lastRunAt')" width="175">
        <template #default="{ row }">{{ row.lastRunAt ? formatDateTime(row.lastRunAt) : '-' }}</template>
      </el-table-column>
      <el-table-column :label="t('scheduler.lastStatus')" width="100">
        <template #default="{ row }">
          <DictTag v-if="row.lastStatus" code="job_run_status" :value="row.lastStatus" />
          <span v-else>-</span>
        </template>
      </el-table-column>
      <el-table-column :label="t('scheduler.lastDuration')" width="100">
        <template #default="{ row }">{{ row.lastRunAt ? `${row.lastDurationMs} ms` : '-' }}</template>
      </el-table-column>
      <el-table-column prop="lastError" :label="t('scheduler.lastError')" min-width="200" show-overflow-tooltip>
        <template #default="{ row }">
          <span v-if="row.lastError" class="text-red-500">{{ row.lastError }}</span>
          <span v-else>-</span>
        </template>
      </el-table-column>
      <el-table-column :label="t('common.actions')" width="160" fixed="right">
        <template #default="{ row }">
          <el-button v-perm="'scheduler:job:edit'" link type="primary" @click="openEdit(row)">{{ t('common.edit') }}</el-button>
          <el-button v-perm="'scheduler:job:run'" link type="warning" @click="onRun(row)">{{ t('scheduler.runNow') }}</el-button>
        </template>
      </el-table-column>
    </el-table>

    <div class="flex justify-end mt-4">
      <el-pagination
        v-model:current-page="page"
        v-model:page-size="pageSize"
        :total="total"
        layout="total, prev, pager, next"
        @change="load"
      />
    </div>
  </el-card>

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
