<script setup lang="ts">
import { onMounted } from 'vue'
import { useI18n } from 'vue-i18n'
import DictTag from '@/kernel/components/DictTag.vue'
import { useDict } from '@/kernel/composables/useDict'
import { useTable } from '@/kernel/composables/useTable'
import { resolveDictLabel } from '@/kernel/i18n'
import { formatDateTime } from '@/utils/time'
import { listJobLogs } from '../api'

const { t } = useI18n()
const statusDict = useDict('job_run_status')
const { loading, list, total, page, pageSize, query, load, search, reset } = useTable(
  listJobLogs,
  { jobKey: '', status: '' },
)

onMounted(load)
</script>

<template>
  <el-card shadow="never">
    <div class="flex flex-wrap items-center justify-between gap-2 mb-4">
      <el-form inline @submit.prevent="search">
        <el-form-item :label="t('scheduler.jobKey')">
          <el-input v-model="query.jobKey" :placeholder="t('scheduler.jobKeyPlaceholder')" clearable />
        </el-form-item>
        <el-form-item :label="t('common.status')">
          <el-select v-model="query.status" :placeholder="t('common.all')" clearable style="width: 130px">
            <el-option v-for="d in statusDict" :key="d.value" :label="resolveDictLabel(d)" :value="d.value" />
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
      <el-table-column prop="jobName" :label="t('scheduler.jobName')" min-width="150" show-overflow-tooltip />
      <el-table-column :label="t('scheduler.triggerType')" width="110">
        <template #default="{ row }">
          <DictTag code="job_trigger_type" :value="row.triggerType" />
        </template>
      </el-table-column>
      <el-table-column :label="t('common.status')" width="100">
        <template #default="{ row }">
          <DictTag code="job_run_status" :value="row.status" />
        </template>
      </el-table-column>
      <el-table-column :label="t('scheduler.startedAt')" width="175">
        <template #default="{ row }">{{ formatDateTime(row.startedAt) }}</template>
      </el-table-column>
      <el-table-column :label="t('scheduler.finishedAt')" width="175">
        <template #default="{ row }">{{ row.finishedAt ? formatDateTime(row.finishedAt) : '-' }}</template>
      </el-table-column>
      <el-table-column :label="t('scheduler.duration')" width="100">
        <template #default="{ row }">{{ `${row.durationMs} ms` }}</template>
      </el-table-column>
      <el-table-column prop="errorMsg" :label="t('scheduler.errorMsg')" min-width="220" show-overflow-tooltip>
        <template #default="{ row }">
          <span v-if="row.errorMsg" class="text-red-500">{{ row.errorMsg }}</span>
          <span v-else>-</span>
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
</template>
