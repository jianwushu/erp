<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { ElMessage } from 'element-plus'
import { Search, Refresh } from '@element-plus/icons-vue'
import { useI18n } from 'vue-i18n'
import { ListPageLayout, useColumnConfig } from '@/erp-kit'
import DictTag from '@/kernel/components/DictTag.vue'
import { useTable } from '@/kernel/composables/useTable'
import { formatDateTime } from '@/utils/time'
import { listMyCC, markCCRead, type WfCC } from '@/modules/workflow/api'
import InstanceDetailDrawer from '../components/InstanceDetailDrawer.vue'

const { t } = useI18n()
const { loading, list, total, page, pageSize, query, load, search, reset } = useTable(listMyCC, {
  keyword: '',
  isRead: '',
})

const { columns, visibleKeys, isVisible, resetColumns } = useColumnConfig('workflow.cc.list', [
  { key: 'title', label: t('workflow.common.title'), locked: true },
  { key: 'definitionName', label: t('workflow.common.definition') },
  { key: 'nodeName', label: t('workflow.common.node') },
  { key: 'initiatorName', label: t('workflow.common.initiator') },
  { key: 'instanceStatus', label: t('workflow.common.status') },
  { key: 'isRead', label: t('workflow.cc.readStatus') },
  { key: 'createdAt', label: t('workflow.cc.ccTime') },
])

const drawerVisible = ref(false)
const activeInstanceId = ref('')

async function openDetail(row: WfCC) {
  activeInstanceId.value = row.instanceId
  drawerVisible.value = true
  if (!row.isRead) {
    try {
      await markCCRead(row.id)
      row.isRead = true
      row.readAt = new Date().toISOString()
    } catch {
      // 忽略自动已读失败，仍允许查看详情
    }
  }
}

async function onMarkRead(row: WfCC) {
  await markCCRead(row.id)
  ElMessage.success(t('workflow.cc.markedRead'))
  await load()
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
        <el-form-item :label="t('workflow.cc.readStatus')">
          <el-select v-model="query.isRead" :placeholder="t('common.all')" clearable style="width: 130px">
            <el-option :label="t('workflow.cc.unread')" value="false" />
            <el-option :label="t('workflow.cc.read')" value="true" />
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
          <el-link type="primary" underline="never" @click="openDetail(row)">
            <span :class="!row.isRead ? 'font-semibold' : ''">{{ row.title || row.instanceId }}</span>
          </el-link>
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
      <el-table-column
        v-if="isVisible('instanceStatus')"
        :label="t('workflow.common.status')"
        width="105"
        align="center"
      >
        <template #default="{ row }">
          <DictTag v-if="row.instanceStatus" code="wf_instance_status" :value="row.instanceStatus" />
          <span v-else>-</span>
        </template>
      </el-table-column>
      <el-table-column v-if="isVisible('isRead')" :label="t('workflow.cc.readStatus')" width="95" align="center">
        <template #default="{ row }">
          <el-tag size="small" :type="row.isRead ? 'success' : 'warning'">
            {{ row.isRead ? t('workflow.cc.read') : t('workflow.cc.unread') }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column v-if="isVisible('createdAt')" :label="t('workflow.cc.ccTime')" width="175">
        <template #default="{ row }">{{ formatDateTime(row.createdAt) }}</template>
      </el-table-column>
      <el-table-column :label="t('common.actions')" width="150" fixed="right">
        <template #default="{ row }">
          <div class="erp-row-actions">
            <el-button link type="primary" @click="openDetail(row)">{{ t('workflow.common.detail') }}</el-button>
            <el-button
              v-if="!row.isRead"
              v-perm="'workflow:cc:list'"
              link
              type="success"
              @click="onMarkRead(row)"
            >
              {{ t('workflow.cc.markRead') }}
            </el-button>
          </div>
        </template>
      </el-table-column>
    </el-table>

    <template #extra>
      <InstanceDetailDrawer v-model="drawerVisible" :instance-id="activeInstanceId" />
    </template>
  </ListPageLayout>
</template>
