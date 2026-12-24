<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { Search, Refresh } from '@element-plus/icons-vue'
import { useI18n } from 'vue-i18n'
import { ListPageLayout, useActionColWidth, useColumnConfig } from '@/erp-kit'
import DictTag from '@/kernel/components/DictTag.vue'
import { useDict } from '@/kernel/composables/useDict'
import { useTable } from '@/kernel/composables/useTable'
import { resolveDictLabel } from '@/kernel/i18n'
import { formatDateTime } from '@/utils/time'
import {
  GENERAL_BIZ_TYPE_FILTER,
  listAllInstances,
  listBizObjectOptions,
  type BizObjectOption,
  type WfInstance,
} from '@/modules/workflow/api'
import InstanceDetailDrawer from '../components/InstanceDetailDrawer.vue'

const { t } = useI18n()
const statusDict = useDict('wf_instance_status')
const bizObjectOptions = ref<BizObjectOption[]>([])
const { loading, list, total, page, pageSize, query, load, search, reset } = useTable(listAllInstances, {
  keyword: '',
  bizType: '',
  definitionCode: '',
  status: '',
})

const { columns, visibleKeys, isVisible, resetColumns } = useColumnConfig('workflow.instance.list', [
  { key: 'title', label: t('workflow.common.title'), locked: true },
  { key: 'definitionName', label: t('workflow.common.definition') },
  { key: 'initiatorName', label: t('workflow.common.initiator') },
  { key: 'currentNodeName', label: t('workflow.common.currentNode') },
  { key: 'status', label: t('workflow.common.status') },
  { key: 'createdAt', label: t('workflow.common.createdAt') },
  { key: 'finishedAt', label: t('workflow.common.finishedAt') },
])

const actionColWidth = useActionColWidth(list, () => [t('workflow.common.detail')])

const drawerVisible = ref(false)
const activeInstanceId = ref('')

function openDetail(row: WfInstance) {
  activeInstanceId.value = row.id
  drawerVisible.value = true
}

onMounted(async () => {
  bizObjectOptions.value = (await listBizObjectOptions().catch(() => [])) || []
  await load()
})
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
        <el-form-item :label="t('workflow.biz.label')">
          <el-select v-model="query.bizType" :placeholder="t('workflow.biz.allPlaceholder')" clearable filterable style="width: 170px">
            <el-option :label="t('workflow.biz.general')" :value="GENERAL_BIZ_TYPE_FILTER" />
            <el-option v-for="b in bizObjectOptions" :key="b.code" :label="b.name" :value="b.code" />
          </el-select>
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
        v-if="isVisible('initiatorName')"
        prop="initiatorName"
        :label="t('workflow.common.initiator')"
        width="110"
      />
      <el-table-column
        v-if="isVisible('currentNodeName')"
        :label="t('workflow.common.currentNode')"
        min-width="140"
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
      <el-table-column v-if="isVisible('finishedAt')" :label="t('workflow.common.finishedAt')" width="175">
        <template #default="{ row }">{{ row.finishedAt ? formatDateTime(row.finishedAt) : '-' }}</template>
      </el-table-column>
      <el-table-column :label="t('common.actions')" :width="actionColWidth" fixed="right" align="center">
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
