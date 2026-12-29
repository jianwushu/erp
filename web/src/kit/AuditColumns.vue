<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { formatDateTime } from '@/utils/time'

defineOptions({ name: 'AuditColumns' })

withDefaults(
  defineProps<{
    /** 列显隐判断（通常直接传入列表的 isColVisible） */
    isVisible?: (key: string) => boolean
  }>(),
  {
    isVisible: () => true,
  },
)

const { t } = useI18n()
</script>

<template>
  <el-table-column
    v-if="isVisible('createdBy')"
    prop="createdByName"
    :label="t('common.createdBy')"
    min-width="110"
    sortable
    show-overflow-tooltip
  >
    <template #default="{ row }">{{ row.createdByName || '-' }}</template>
  </el-table-column>
  <el-table-column v-if="isVisible('createdAt')" prop="createdAt" :label="t('common.createdAt')" width="170" sortable>
    <template #default="{ row }">{{ formatDateTime(row.createdAt) }}</template>
  </el-table-column>
  <el-table-column
    v-if="isVisible('updatedBy')"
    prop="updatedByName"
    :label="t('common.updatedBy')"
    min-width="110"
    sortable
    show-overflow-tooltip
  >
    <template #default="{ row }">{{ row.updatedByName || '-' }}</template>
  </el-table-column>
  <el-table-column v-if="isVisible('updatedAt')" prop="updatedAt" :label="t('common.updatedAt')" width="170" sortable>
    <template #default="{ row }">{{ formatDateTime(row.updatedAt) }}</template>
  </el-table-column>
</template>
