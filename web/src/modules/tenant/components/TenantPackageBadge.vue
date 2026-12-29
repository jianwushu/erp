<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { Medal } from '@element-plus/icons-vue'
import { formatDate, formatDateTime } from '@/utils/time'
import { useCurrentTenant } from '@/modules/tenant/composables/useCurrentTenant'

defineProps<{
  payload?: Record<string, any>
}>()

const { t } = useI18n()
const { currentTenant, hasPackage, remainingDays, isExpired, isExpiringSoon } = useCurrentTenant()

const tagType = computed<'danger' | 'warning' | 'primary'>(() => {
  if (isExpired.value) return 'danger'
  if (isExpiringSoon.value) return 'warning'
  return 'primary'
})

const shortValidity = computed(() => {
  if (!currentTenant.value?.expireAt) return t('tenant.list.neverExpire')
  if (isExpired.value) return t('tenant.currentPackage.expired')
  if (remainingDays.value === 0) return t('tenant.currentPackage.expiresToday')
  if (remainingDays.value !== null && remainingDays.value <= 30) {
    return t('tenant.currentPackage.daysLeft', { days: remainingDays.value })
  }
  return formatDate(currentTenant.value.expireAt)
})
</script>

<template>
  <div v-if="hasPackage && currentTenant?.package" class="-order-1 inline-flex items-center">
    <el-popover placement="bottom-end" :width="280" trigger="hover">
      <template #reference>
        <el-tag
          :type="tagType"
          effect="light"
          round
          class="cursor-pointer select-none !inline-flex items-center gap-1"
        >
          <el-icon :size="14"><Medal /></el-icon>
          <span class="font-medium max-w-[84px] sm:max-w-[120px] truncate">{{ currentTenant.package.name }}</span>
          <span class="hidden md:inline text-xs opacity-75">· {{ shortValidity }}</span>
        </el-tag>
      </template>

      <div class="space-y-2.5 text-sm">
        <div class="flex items-center justify-between border-b border-slate-100 pb-2">
          <span class="font-semibold text-slate-800">{{ t('tenant.currentPackage.title') }}</span>
          <el-tag :type="tagType" size="small" effect="light">
            {{ currentTenant.package.name }}
          </el-tag>
        </div>

        <div class="space-y-1.5 text-xs">
          <div class="flex items-center justify-between gap-2">
            <span class="text-slate-500 shrink-0">{{ t('tenant.currentPackage.tenant') }}</span>
            <span class="text-slate-700 font-medium truncate">
              {{ currentTenant.name }}
              <span class="text-slate-400 font-normal">({{ currentTenant.code }})</span>
            </span>
          </div>

          <div class="flex items-center justify-between gap-2">
            <span class="text-slate-500 shrink-0">{{ t('tenant.currentPackage.expireAt') }}</span>
            <span :class="isExpired ? 'text-red-600 font-medium' : isExpiringSoon ? 'text-amber-600 font-medium' : 'text-slate-700'">
              {{ currentTenant.expireAt ? formatDateTime(currentTenant.expireAt) : t('tenant.list.neverExpire') }}
            </span>
          </div>

          <div v-if="currentTenant.expireAt && remainingDays !== null" class="flex items-center justify-between gap-2">
            <span class="text-slate-500 shrink-0">{{ t('tenant.currentPackage.remaining') }}</span>
            <span :class="isExpired ? 'text-red-600 font-medium' : isExpiringSoon ? 'text-amber-600 font-medium' : 'text-slate-700'">
              {{
                isExpired
                  ? t('tenant.currentPackage.expired')
                  : remainingDays === 0
                    ? t('tenant.currentPackage.expiresToday')
                    : t('tenant.currentPackage.daysLeft', { days: remainingDays })
              }}
            </span>
          </div>

          <div v-if="currentTenant.package.remark" class="pt-1 border-t border-slate-100 text-slate-500 leading-5">
            {{ currentTenant.package.remark }}
          </div>
        </div>
      </div>
    </el-popover>
  </div>
</template>
