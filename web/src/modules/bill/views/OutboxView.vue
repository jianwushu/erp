<script setup lang="ts">
import { ElMessage } from 'element-plus'
import { useTable } from '@/kernel/composables/useTable'
import { formatDateTime } from '@/utils/time'
import { listOutbox, retryOutbox, type BillOutbox } from '../api'

const { loading, list, total, page, pageSize, query, load, search, reset } = useTable<BillOutbox>(
  listOutbox,
  { status: '', topic: '' },
)

async function handleRetry(row: BillOutbox) {
  await retryOutbox(row.id)
  ElMessage.success('已触发重新投递')
  await load()
}

function statusTagType(s: string) {
  if (s === 'sent') return 'success'
  if (s === 'dead') return 'danger'
  return 'warning'
}
</script>

<template>
  <div class="p-4">
    <el-card shadow="never">
      <div class="mb-4 flex flex-wrap items-center gap-2">
        <el-select v-model="query.status" clearable placeholder="状态" style="width: 140px" @change="search">
          <el-option label="待投递 (pending)" value="pending" />
          <el-option label="已投递 (sent)" value="sent" />
          <el-option label="死信 (dead)" value="dead" />
        </el-select>
        <el-input
          v-model="query.topic"
          placeholder="主题如 bill.doc.approved"
          clearable
          style="width: 240px"
          @keyup.enter="search"
        />
        <el-button type="primary" @click="search">查询</el-button>
        <el-button @click="reset">重置</el-button>
      </div>

      <el-table v-loading="loading" :data="list" border stripe size="small">
        <el-table-column prop="topic" label="事件主题" width="200" />
        <el-table-column label="状态" width="90" align="center">
          <template #default="{ row }">
            <el-tag :type="statusTagType(row.status)" size="small">{{ row.status }}</el-tag>
          </template>
        </el-table-column>
        <el-table-column prop="retryCount" label="重试次数" width="90" align="center" />
        <el-table-column label="下次重试时间" width="170">
          <template #default="{ row }">{{ formatDateTime(row.nextRetryAt) }}</template>
        </el-table-column>
        <el-table-column label="载荷" min-width="220" show-overflow-tooltip>
          <template #default="{ row }">{{ JSON.stringify(row.payload) }}</template>
        </el-table-column>
        <el-table-column prop="lastError" label="最近错误" min-width="200" show-overflow-tooltip />
        <el-table-column label="创建时间" width="170">
          <template #default="{ row }">{{ formatDateTime(row.createdAt) }}</template>
        </el-table-column>
        <el-table-column label="操作" width="90" fixed="right" align="center">
          <template #default="{ row }">
            <el-button
              v-if="row.status !== 'sent'"
              v-perm="'bill:outbox:retry'"
              link
              type="primary"
              @click="handleRetry(row)"
            >
              重试
            </el-button>
          </template>
        </el-table-column>
      </el-table>

      <div class="mt-4 flex justify-end">
        <el-pagination
          v-model:current-page="page"
          v-model:page-size="pageSize"
          :total="total"
          layout="total, sizes, prev, pager, next"
          @current-change="load"
          @size-change="load"
        />
      </div>
    </el-card>
  </div>
</template>
