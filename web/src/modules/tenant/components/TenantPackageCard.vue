<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { formatDateTime } from '@/utils/time'
import { useCurrentTenant } from '@/modules/tenant/composables/useCurrentTenant'

defineProps<{
  payload?: Record<string, any>
}>()

const { t } = useI18n()
const { currentTenant, hasPackage, remainingDays, isExpired, isExpiringSoon } = useCurrentTenant()

const statusTagType = computed<'danger' | 'warning' | 'success'>(() => {
  if (isExpired.value) return 'danger'
  if (isExpiringSoon.value) return 'warning'
  return 'success'
})

const statusTagText = computed(() => {
  if (!currentTenant.value?.expireAt) return t('tenant.list.neverExpire')
  if (isExpired.value) return t('tenant.currentPackage.expired')
  if (remainingDays.value === 0) return t('tenant.currentPackage.expiresToday')
  return t('tenant.currentPackage.daysLeft', { days: remainingDays.value })
})
</script>

<template>
  <el-card v-if="hasPackage && currentTenant?.package" shadow="never">
    <template #header>
      <div class="flex items-center justify-between gap-2">
        <span class="font-medium text-slate-800">{{ t('tenant.currentPackage.title') }}</span>
        <el-tag :type="statusTagType" size="small" effect="light">{{ statusTagText }}</el-tag>
      </div>
    </template>

    <el-descriptions :column="2" size="small" border>
      <el-descriptions-item :label="t('tenant.pkg.name')">
        <span class="font-medium text-slate-800">{{ currentTenant.package.name }}</span>
      </el-descriptions-item>
      <el-descriptions-item :label="t('tenant.currentPackage.tenant')">
        {{ currentTenant.name }}
        <span class="text-xs text-slate-400 ml-1">({{ currentTenant.code }})</span>
      </el-descriptions-item>
      <el-descriptions-item :label="t('tenant.currentPackage.expireAt')" :span="currentTenant.package.remark ? 1 : 2">
        <span :class="isExpired ? 'text-red-600 font-medium' : isExpiringSoon ? 'text-amber-600 font-medium' : ''">
          {{ currentTenant.expireAt ? formatDateTime(currentTenant.expireAt) : t('tenant.list.neverExpire') }}
        </span>
      </el-descriptions-item>
      <el-descriptions-item v-if="currentTenant.package.remark" :label="t('tenant.pkg.remark')">
        {{ currentTenant.package.remark }}
      </el-descriptions-item>
    </el-descriptions>
  </el-card>
</template>
