<script setup lang="ts">
import { ref, watch } from 'vue'
import { listDocLogs, type BillDocLog } from '@/modules/bill/api'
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

const loading = ref(false)
const logs = ref<BillDocLog[]>([])

const ACTION_LABEL: Record<string, { label: string; type: 'primary' | 'success' | 'warning' | 'danger' | 'info' }> = {
  create: { label: '创建单据', type: 'info' },
  update: { label: '修改单据', type: 'info' },
  submit: { label: '提交审批', type: 'primary' },
  audit: { label: '审核通过', type: 'success' },
  approve: { label: '审批通过', type: 'success' },
  reject: { label: '驳回单据', type: 'danger' },
  unaudit: { label: '反审核', type: 'warning' },
  close: { label: '关闭单据', type: 'info' },
  reopen: { label: '反关闭', type: 'primary' },
  void: { label: '作废单据', type: 'danger' },
  push: { label: '下推下游', type: 'primary' },
  change: { label: '变更生效', type: 'warning' },
  attach_add: { label: '上传凭证', type: 'primary' },
  attach_remove: { label: '删除凭证', type: 'warning' },
  dispatch: { label: '确认发运', type: 'primary' },
  deliver: { label: '确认签收', type: 'success' },
}

const STATUS_LABEL: Record<string, string> = {
  draft: '草稿',
  pending: '审批中',
  approved: '已审核',
  rejected: '已驳回',
  voided: '已作废',
}

function actionMeta(action: string) {
  return ACTION_LABEL[action] || { label: action || '操作', type: 'info' as const }
}

function statusText(s?: string) {
  if (!s) return '-'
  return STATUS_LABEL[s] || s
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
      <span class="text-xs text-gray-500">共 {{ logs.length }} 条生命周期流转记录</span>
      <el-button size="small" @click="load">刷新</el-button>
    </div>

    <el-empty v-if="!loading && !logs.length" description="暂无单据操作日志" :image-size="60" />

    <div v-else-if="variant === 'compact'" class="divide-y divide-slate-100">
      <div
        v-for="item in logs"
        :key="item.id"
        class="flex flex-wrap items-baseline gap-x-3.5 gap-y-1 py-2.5 text-xs"
      >
        <span class="erp-num w-[144px] shrink-0 text-slate-500">{{ formatDateTime(item.createdAt) }}</span>
        <span class="w-[76px] shrink-0 truncate font-semibold text-slate-900">{{ item.operatorName || '系统' }}</span>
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
            <span class="ml-auto text-gray-500">操作人：{{ item.operatorName || '系统' }}</span>
          </div>
          <div v-if="item.comment" class="mt-1 text-gray-600">说明：{{ item.comment }}</div>
        </div>
      </el-timeline-item>
    </el-timeline>
  </div>
</template>
