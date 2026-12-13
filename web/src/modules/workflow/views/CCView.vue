<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { ElMessage } from 'element-plus'
import { useI18n } from 'vue-i18n'
import DictTag from '@/kernel/components/DictTag.vue'
import { useTable } from '@/kernel/composables/useTable'
import { formatDateTime } from '@/utils/time'
import { listMyCC, markCCRead, type WfCC } from '../api'
import InstanceDetailDrawer from '../components/InstanceDetailDrawer.vue'

const { t } = useI18n()
const { loading, list, total, page, pageSize, query, load, search, reset } = useTable(listMyCC, {
  keyword: '',
  isRead: '',
})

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
  <el-card shadow="never">
    <div class="flex flex-wrap items-center justify-between gap-2 mb-4">
      <el-form inline @submit.prevent="search">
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
          <el-button type="primary" native-type="submit">{{ t('common.search') }}</el-button>
          <el-button @click="reset">{{ t('common.reset') }}</el-button>
        </el-form-item>
      </el-form>
    </div>

    <el-table :data="list" v-loading="loading" border stripe>
      <el-table-column :label="t('workflow.common.title')" min-width="220">
        <template #default="{ row }">
          <el-link type="primary" underline="never" @click="openDetail(row)">
            <span :class="!row.isRead ? 'font-semibold' : ''">{{ row.title || row.instanceId }}</span>
          </el-link>
        </template>
      </el-table-column>
      <el-table-column prop="definitionName" :label="t('workflow.common.definition')" width="150" />
      <el-table-column prop="nodeName" :label="t('workflow.common.node')" width="140" />
      <el-table-column prop="initiatorName" :label="t('workflow.common.initiator')" width="110" />
      <el-table-column :label="t('workflow.common.status')" width="100">
        <template #default="{ row }">
          <DictTag v-if="row.instanceStatus" code="wf_instance_status" :value="row.instanceStatus" />
          <span v-else>-</span>
        </template>
      </el-table-column>
      <el-table-column :label="t('workflow.cc.readStatus')" width="95">
        <template #default="{ row }">
          <el-tag size="small" :type="row.isRead ? 'success' : 'warning'">
            {{ row.isRead ? t('workflow.cc.read') : t('workflow.cc.unread') }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column :label="t('workflow.cc.ccTime')" width="180">
        <template #default="{ row }">{{ formatDateTime(row.createdAt) }}</template>
      </el-table-column>
      <el-table-column :label="t('common.actions')" width="160" fixed="right">
        <template #default="{ row }">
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
