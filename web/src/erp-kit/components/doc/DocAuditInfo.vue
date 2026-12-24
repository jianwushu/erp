<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { formatDateTime } from '../../utils/date'

export interface AuditInfoDoc {
  deptName?: string | null
  createdByName?: string | null
  createdAt?: string | null
  updatedByName?: string | null
  updatedAt?: string | null
  approvedByName?: string | null
  approvedAt?: string | null
}

withDefaults(
  defineProps<{
    doc?: AuditInfoDoc | null
    title?: string
    variant?: 'table' | 'strip'
  }>(),
  {
    doc: null,
    title: '',
    variant: 'table',
  },
)

const { t } = useI18n()
</script>

<template>
  <template v-if="doc">
    <div v-if="variant === 'strip'" class="flex flex-wrap items-center gap-x-3.5 gap-y-1 text-xs text-slate-600">
      <span class="inline-flex items-center gap-1.5">
        <span class="text-slate-500">{{ t('erpKit.audit.created') }}</span>
        <strong class="font-semibold text-slate-900">{{ doc.createdByName || '-' }}</strong>
        <time class="erp-num text-slate-500">{{ formatDateTime(doc.createdAt) }}</time>
      </span>
      <span class="h-3 w-px bg-slate-200" />
      <span class="inline-flex items-center gap-1.5">
        <span class="text-slate-500">{{ t('erpKit.audit.approved') }}</span>
        <template v-if="doc.approvedAt || doc.approvedByName">
          <strong class="font-semibold text-slate-900">{{ doc.approvedByName || '-' }}</strong>
          <time class="erp-num text-slate-500">{{ formatDateTime(doc.approvedAt) }}</time>
        </template>
        <span v-else class="text-slate-400">{{ t('erpKit.audit.unapproved') }}</span>
      </span>
      <span class="h-3 w-px bg-slate-200" />
      <span class="inline-flex items-center gap-1.5">
        <span class="text-slate-500">{{ t('erpKit.audit.lastUpdated') }}</span>
        <strong class="font-semibold text-slate-900">{{ doc.updatedByName || doc.createdByName || '-' }}</strong>
        <time class="erp-num text-slate-500">{{ formatDateTime(doc.updatedAt || doc.createdAt) }}</time>
      </span>
    </div>

    <div v-else class="mt-4">
      <div class="mb-2 text-xs font-medium text-gray-500">{{ title || t('erpKit.audit.defaultTitle') }}</div>
      <el-descriptions :column="3" border size="small">
        <el-descriptions-item :label="t('erpKit.audit.createdBy')">{{ doc.createdByName || '-' }}</el-descriptions-item>
        <el-descriptions-item :label="t('erpKit.audit.dept')">{{ doc.deptName || '-' }}</el-descriptions-item>
        <el-descriptions-item :label="t('erpKit.audit.createdAt')">{{ formatDateTime(doc.createdAt) }}</el-descriptions-item>
        <el-descriptions-item :label="t('erpKit.audit.updatedBy')">{{ doc.updatedByName || '-' }}</el-descriptions-item>
        <el-descriptions-item :label="t('erpKit.audit.updatedAt')">{{ formatDateTime(doc.updatedAt) }}</el-descriptions-item>
        <el-descriptions-item :label="t('erpKit.audit.approvedByAt')">
          <span v-if="doc.approvedAt || doc.approvedByName">
            {{ doc.approvedByName || '-' }} · {{ formatDateTime(doc.approvedAt) }}
          </span>
          <span v-else>-</span>
        </el-descriptions-item>
      </el-descriptions>
    </div>
  </template>
</template>
