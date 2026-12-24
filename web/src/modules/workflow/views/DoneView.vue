<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { Search, Refresh } from '@element-plus/icons-vue'
import { useI18n } from 'vue-i18n'
import { ListPageLayout, useColumnConfig } from '@/erp-kit'
import DictTag from '@/kernel/components/DictTag.vue'
import { useDict } from '@/kernel/composables/useDict'
import { useTable } from '@/kernel/composables/useTable'
import { resolveDictLabel } from '@/kernel/i18n'
import { formatDateTime } from '@/utils/time'
import { listDoneTasks, type TaskItem } from '@/modules/workflow/api'
import InstanceDetailDrawer from '../components/InstanceDetailDrawer.vue'

const { t } = useI18n()
const taskStatusDict = useDict('wf_task_status')
const { loading, list, total, page, pageSize, query, load, search, reset } = useTable(listDoneTasks, {
  keyword: '',
  status: '',
})

const { columns, visibleKeys, isVisible, resetColumns } = useColumnConfig('workflow.done.list', [
  { key: 'title', label: t('workflow.common.title'), locked: true },
  { key: 'definitionName', label: t('workflow.common.definition') },
  { key: 'nodeName', label: t('workflow.common.node') },
  { key: 'initiatorName', label: t('workflow.common.initiator') },
  { key: 'status', label: t('workflow.common.status') },
  { key: 'comment', label: t('workflow.common.comment') },
  { key: 'handledAt', label: t('workflow.common.handledAt') },
])

const drawerVisible = ref(false)
const activeInstanceId = ref('')

function openDetail(row: TaskItem) {
  activeInstanceId.value = row.instanceId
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
            <el-option
              v-for="d in taskStatusDict.filter((x) => x.value !== 'pending')"
              :key="d.value"
              :label="resolveDictLabel(d)"
              :value="d.value"
            />
          </el-select>
        </el-form-item>
        <el-form-item>
          <el-button type="primary" :icon="Search" native-type="submit">{{ t('common.search') }}</el-button>
          <el-button :icon="Refresh" @click="reset">{{ t('common.reset') }}</el-button>
        </el-form-item>
      </el-form>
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
        v-if="isVisible('nodeName')"
        prop="nodeName"
        :label="t('workflow.common.node')"
        min-width="140"
        show-overflow-tooltip
      />
      <el-table-column
        v-if="isVisible('initiatorName')"
        prop="initiatorName"
        :label="t('workflow.common.initiator')"
        width="110"
      />
      <el-table-column v-if="isVisible('status')" :label="t('workflow.common.status')" width="105" align="center">
        <template #default="{ row }"><DictTag code="wf_task_status" :value="row.status" /></template>
      </el-table-column>
      <el-table-column
        v-if="isVisible('comment')"
        prop="comment"
        :label="t('workflow.common.comment')"
        min-width="180"
        show-overflow-tooltip
      />
      <el-table-column v-if="isVisible('handledAt')" :label="t('workflow.common.handledAt')" width="175">
        <template #default="{ row }">{{ row.handledAt ? formatDateTime(row.handledAt) : '-' }}</template>
      </el-table-column>
      <el-table-column :label="t('common.actions')" width="100" fixed="right" align="center">
        <template #default="{ row }">
          <div class="erp-row-actions">
            <el-button link type="primary" @click="openDetail(row)">{{ t('workflow.common.detail') }}</el-button>
          </div>
        </template>
      </el-table-column>
    </el-table>

    <template #extra>
      <InstanceDetailDrawer v-model="drawerVisible" :instance-id="activeInstanceId" />
    </template>
  </ListPageLayout>
</template>
