<script setup lang="ts">
import { ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { listDocLogs, type BillDocLog } from '@/modules/erp/bill/api'
import { formatDateTime } from '../../utils/date'

const props = withDefaults(
  defineProps<{
    billType: string
    billId: string
    variant?: 'timeline' | 'compact'
  }>(),
  {
    variant: 'timeline',
  },
)

const { t, te } = useI18n()

const loading = ref(false)
const logs = ref<BillDocLog[]>([])

const ACTION_TYPE: Record<string, 'primary' | 'success' | 'warning' | 'danger' | 'info'> = {
  create: 'info',
  update: 'info',
  submit: 'primary',
  audit: 'success',
  approve: 'success',
  reject: 'danger',
  unaudit: 'warning',
  close: 'info',
  reopen: 'primary',
  void: 'danger',
  push: 'primary',
  change: 'warning',
  attach_add: 'primary',
  attach_remove: 'warning',
  dispatch: 'primary',
  deliver: 'success',
}

function actionMeta(action: string) {
  const key = `erpKit.logs.actions.${action}`
  return {
    label: te(key) ? t(key) : action || t('erpKit.logs.defaultAction'),
    type: ACTION_TYPE[action] || ('info' as const),
  }
}

function statusText(s?: string) {
  if (!s) return '-'
  const key = s === 'approved' ? 'erpKit.status.approvedSimple' : `erpKit.status.${s}`
  return te(key) ? t(key) : s
}

async function load() {
  if (!props.billType || !props.billId) {
    logs.value = []
    return
  }
  loading.value = true
  try {
    const res = await listDocLogs({
      billType: props.billType,
      billId: props.billId,
      page: 1,
      pageSize: 50,
    })
    logs.value = res.list || []
  } catch {
    logs.value = []
  } finally {
    loading.value = false
  }
}

watch(() => [props.billType, props.billId], load, { immediate: true })
</script>

<template>
  <div v-loading="loading" class="py-1">
    <div class="mb-2 flex items-center justify-between">
      <span class="text-xs text-gray-500">{{ t('erpKit.logs.totalCount', { count: logs.length }) }}</span>
      <el-button size="small" @click="load">{{ t('erpKit.logs.refresh') }}</el-button>
    </div>

    <el-empty v-if="!loading && !logs.length" :description="t('erpKit.logs.empty')" :image-size="60" />

    <div v-else-if="variant === 'compact'" class="divide-y divide-slate-100">
      <div
        v-for="item in logs"
        :key="item.id"
        class="flex flex-wrap items-baseline gap-x-3.5 gap-y-1 py-2.5 text-xs"
      >
        <span class="erp-num w-[144px] shrink-0 text-slate-500">{{ formatDateTime(item.createdAt) }}</span>
        <span class="w-[76px] shrink-0 truncate font-semibold text-slate-900">{{ item.operatorName || t('erpKit.logs.system') }}</span>
        <div class="flex min-w-0 flex-1 flex-wrap items-center gap-2 text-slate-700">
          <el-tag :type="actionMeta(item.action).type" size="small" effect="light">
            {{ actionMeta(item.action).label }}
          </el-tag>
          <span v-if="item.fromStatus || item.toStatus" class="text-slate-500">
            {{ statusText(item.fromStatus) }} → <b class="font-medium text-slate-800">{{ statusText(item.toStatus) }}</b>
          </span>
          <span v-if="item.comment" class="text-slate-600">{{ item.comment }}</span>
        </div>
      </div>
    </div>

    <el-timeline v-else class="pl-1">
      <el-timeline-item
        v-for="item in logs"
        :key="item.id"
        :type="actionMeta(item.action).type"
        :timestamp="formatDateTime(item.createdAt)"
        placement="top"
      >
        <div class="rounded border border-gray-100 bg-gray-50/70 px-3 py-2 text-xs">
          <div class="flex flex-wrap items-center gap-2">
            <el-tag :type="actionMeta(item.action).type" size="small">
              {{ actionMeta(item.action).label }}
            </el-tag>
            <span v-if="item.fromStatus || item.toStatus" class="text-gray-600">
              {{ statusText(item.fromStatus) }} → <b>{{ statusText(item.toStatus) }}</b>
            </span>
            <span class="ml-auto text-gray-500">{{ t('erpKit.logs.operator', { name: item.operatorName || t('erpKit.logs.system') }) }}</span>
          </div>
          <div v-if="item.comment" class="mt-1 text-gray-600">{{ t('erpKit.logs.comment', { comment: item.comment }) }}</div>
        </div>
      </el-timeline-item>
    </el-timeline>
  </div>
</template>
