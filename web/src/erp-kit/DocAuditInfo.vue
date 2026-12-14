<script setup lang="ts">
import { formatDateTime } from './date'

export interface AuditInfoDoc {
  deptName?: string | null
  createdByName?: string | null
  createdAt?: string | null
  updatedByName?: string | null
  updatedAt?: string | null
  approvedByName?: string | null
  approvedAt?: string | null
}

defineProps<{
  doc?: AuditInfoDoc | null
  title?: string
}>()
</script>

<template>
  <div v-if="doc" class="mt-4">
    <div class="mb-2 text-xs font-medium text-gray-500">{{ title || '操作与审计信息' }}</div>
    <el-descriptions :column="3" border size="small">
      <el-descriptions-item label="创建人">{{ doc.createdByName || '-' }}</el-descriptions-item>
      <el-descriptions-item label="所属部门">{{ doc.deptName || '-' }}</el-descriptions-item>
      <el-descriptions-item label="创建时间">{{ formatDateTime(doc.createdAt) }}</el-descriptions-item>
      <el-descriptions-item label="最后修改人">{{ doc.updatedByName || '-' }}</el-descriptions-item>
      <el-descriptions-item label="最后修改时间">{{ formatDateTime(doc.updatedAt) }}</el-descriptions-item>
      <el-descriptions-item label="审核人 / 审核时间">
        <span v-if="doc.approvedAt || doc.approvedByName">
          {{ doc.approvedByName || '-' }} · {{ formatDateTime(doc.approvedAt) }}
        </span>
        <span v-else>-</span>
      </el-descriptions-item>
    </el-descriptions>
  </div>
</template>
