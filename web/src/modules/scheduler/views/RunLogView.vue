<script setup lang="ts">
import { computed, onMounted } from 'vue'
import { Refresh, Search } from '@element-plus/icons-vue'
import { useI18n } from 'vue-i18n'
import DictTag from '@/kernel/components/DictTag.vue'
import { useDict } from '@/kernel/composables/useDict'
import { useTable } from '@/kernel/composables/useTable'
import { resolveDictLabel } from '@/kernel/i18n'
import { ListPageLayout, sortNumeric, useColumnConfig, type ColumnDef } from '@/kit'
import { formatDateTime } from '@/utils/time'
import { listJobLogs } from '../api'

const { t } = useI18n()
const statusDict = useDict('job_run_status')
const { loading, list, total, page, pageSize, query, load, search, reset } = useTable(
  listJobLogs,
  { jobKey: '', status: '' },
)

const listColumnDefs = computed<ColumnDef[]>(() => ([
  { key: 'jobKey', label: t('scheduler.jobKey'), locked: true },
  { key: 'jobName', label: t('scheduler.jobName') },
  { key: 'triggerType', label: t('scheduler.triggerType') },
  { key: 'triggeredBy', label: t('scheduler.triggeredBy') },
  { key: 'status', label: t('common.status') },
  { key: 'params', label: t('scheduler.params') },
  { key: 'timeoutSec', label: t('scheduler.timeoutSec') },
  { key: 'startedAt', label: t('scheduler.startedAt') },
  { key: 'finishedAt', label: t('scheduler.finishedAt') },
  { key: 'duration', label: t('scheduler.duration') },
  { key: 'errorMsg', label: t('scheduler.errorMsg') },
]))

function formatParams(params?: Record<string, any>) {
  if (!params || Object.keys(params).length === 0) return '-'
  return JSON.stringify(params)
}

const {
  visibleKeys: listVisibleKeys,
  isVisible: isColVisible,
  resetColumns: resetListColumns,
} = useColumnConfig('scheduler.run_log.list', listColumnDefs)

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
        <el-form-item :label="t('scheduler.jobKey')">
          <el-input v-model="query.jobKey" :placeholder="t('scheduler.jobKeyPlaceholder')" clearable style="width: 200px" @keyup.enter="search" />
        </el-form-item>
        <el-form-item :label="t('common.status')">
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

    <el-table :data="list" v-loading="loading" height="100%" border stripe>
      <el-table-column v-if="isColVisible('jobKey')" prop="jobKey" :label="t('scheduler.jobKey')" min-width="180" show-overflow-tooltip sortable />
      <el-table-column v-if="isColVisible('jobName')" prop="jobName" :label="t('scheduler.jobName')" min-width="150" show-overflow-tooltip sortable />
      <el-table-column v-if="isColVisible('triggerType')" prop="triggerType" :label="t('scheduler.triggerType')" width="110" sortable>
        <template #default="{ row }">
          <DictTag code="job_trigger_type" :value="row.triggerType" />
        </template>
      </el-table-column>
      <el-table-column v-if="isColVisible('status')" prop="status" :label="t('common.status')" width="100" sortable>
        <template #default="{ row }">
          <DictTag code="job_run_status" :value="row.status" />
        </template>
      </el-table-column>
      <el-table-column v-if="isColVisible('triggeredBy')" prop="triggeredByName" :label="t('scheduler.triggeredBy')" width="120" show-overflow-tooltip sortable>
        <template #default="{ row }">{{ row.triggeredByName || '-' }}</template>
      </el-table-column>
      <el-table-column v-if="isColVisible('params')" :label="t('scheduler.params')" min-width="180" show-overflow-tooltip>
        <template #default="{ row }">{{ formatParams(row.params) }}</template>
      </el-table-column>
      <el-table-column v-if="isColVisible('timeoutSec')" prop="timeoutSec" :label="t('scheduler.timeoutSec')" width="100" sortable :sort-method="sortNumeric('timeoutSec')">
        <template #default="{ row }">{{ row.timeoutSec ? `${row.timeoutSec} s` : '-' }}</template>
      </el-table-column>
      <el-table-column v-if="isColVisible('startedAt')" prop="startedAt" :label="t('scheduler.startedAt')" width="175" sortable>
        <template #default="{ row }">{{ formatDateTime(row.startedAt) }}</template>
      </el-table-column>
      <el-table-column v-if="isColVisible('finishedAt')" prop="finishedAt" :label="t('scheduler.finishedAt')" width="175" sortable>
        <template #default="{ row }">{{ row.finishedAt ? formatDateTime(row.finishedAt) : '-' }}</template>
      </el-table-column>
      <el-table-column v-if="isColVisible('duration')" prop="durationMs" :label="t('scheduler.duration')" width="100" sortable :sort-method="sortNumeric('durationMs')">
        <template #default="{ row }">{{ `${row.durationMs} ms` }}</template>
      </el-table-column>
      <el-table-column v-if="isColVisible('errorMsg')" prop="errorMsg" :label="t('scheduler.errorMsg')" min-width="220" show-overflow-tooltip>
        <template #default="{ row }">
          <span v-if="row.errorMsg" class="text-red-500">{{ row.errorMsg }}</span>
          <span v-else>-</span>
        </template>
      </el-table-column>
    </el-table>
  </ListPageLayout>
</template>
