<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import DictTag from '@/kernel/components/DictTag.vue'
import { useDict } from '@/kernel/composables/useDict'
import { useTable } from '@/kernel/composables/useTable'
import { resolveDictLabel } from '@/kernel/i18n'
import { formatDateTime } from '@/utils/time'
import { listAllInstances, type WfInstance } from '../api'
import InstanceDetailDrawer from '../components/InstanceDetailDrawer.vue'

const { t } = useI18n()
const statusDict = useDict('wf_instance_status')
const { loading, list, total, page, pageSize, query, load, search, reset } = useTable(listAllInstances, {
  keyword: '',
  definitionCode: '',
  status: '',
})

const drawerVisible = ref(false)
const activeInstanceId = ref('')

function openDetail(row: WfInstance) {
  activeInstanceId.value = row.id
  drawerVisible.value = true
}

onMounted(load)
</script>

<template>
  <el-card shadow="never">
    <div class="flex flex-wrap items-center justify-between gap-2 mb-4">
      <el-form inline @submit.prevent="search">
        <el-form-item :label="t('workflow.common.keyword')">
          <el-input v-model="query.keyword" :placeholder="t('workflow.common.keywordPlaceholder')" clearable />
        </el-form-item>
        <el-form-item :label="t('workflow.instance.code')">
          <el-input v-model="query.definitionCode" clearable style="width: 150px" />
        </el-form-item>
        <el-form-item :label="t('workflow.common.status')">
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
      <el-table-column :label="t('workflow.common.title')" min-width="220">
        <template #default="{ row }">
          <el-link type="primary" underline="never" @click="openDetail(row)">{{ row.title }}</el-link>
        </template>
      </el-table-column>
      <el-table-column prop="definitionName" :label="t('workflow.common.definition')" width="150" />
      <el-table-column prop="initiatorName" :label="t('workflow.common.initiator')" width="110" />
      <el-table-column :label="t('workflow.common.currentNode')" width="140">
        <template #default="{ row }">{{ row.currentNodeName || '-' }}</template>
      </el-table-column>
      <el-table-column :label="t('workflow.common.status')" width="100">
        <template #default="{ row }"><DictTag code="wf_instance_status" :value="row.status" /></template>
      </el-table-column>
      <el-table-column :label="t('workflow.common.createdAt')" width="180">
        <template #default="{ row }">{{ formatDateTime(row.createdAt) }}</template>
      </el-table-column>
      <el-table-column :label="t('workflow.common.finishedAt')" width="180">
        <template #default="{ row }">{{ row.finishedAt ? formatDateTime(row.finishedAt) : '-' }}</template>
      </el-table-column>
      <el-table-column :label="t('common.actions')" width="100" fixed="right">
        <template #default="{ row }">
          <el-button link type="primary" @click="openDetail(row)">{{ t('workflow.common.detail') }}</el-button>
        </template>
      </el-table-column>
    </el-table>

    <div class="flex justify-end mt-4">
      <el-pagination
        v-model:current-page="page"
        v-model:page-size="pageSize"
        :total="total"
        layout="total, prev, pager, next"
        @current-change="load"
      />
    </div>
  </el-card>

  <InstanceDetailDrawer v-model="drawerVisible" :instance-id="activeInstanceId" />
</template>
