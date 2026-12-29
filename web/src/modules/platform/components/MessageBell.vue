<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { Bell } from '@element-plus/icons-vue'
import { ElMessage } from 'element-plus'
import DictTag from '@/kernel/components/DictTag.vue'
import { formatDateTime } from '@/utils/time'
import {
  getUnreadCount,
  listInbox,
  markAllInboxRead,
  markInboxRead,
  type InboxMessage,
} from '@/modules/platform/api'

defineProps<{
  payload?: Record<string, any>
}>()

const { t } = useI18n()
const router = useRouter()

const unreadCount = ref(0)
const popoverVisible = ref(false)
const loading = ref(false)
const items = ref<InboxMessage[]>([])
let timer: ReturnType<typeof setInterval> | null = null

async function fetchUnreadCount() {
  try {
    const res = await getUnreadCount()
    unreadCount.value = res?.count ?? 0
  } catch {
    // 静默处理轮询失败，避免打扰用户
  }
}

async function fetchRecentUnread() {
  loading.value = true
  try {
    const res = await listInbox({ page: 1, pageSize: 8, isRead: false })
    items.value = res?.list || []
  } catch {
    items.value = []
  } finally {
    loading.value = false
  }
}

async function onPopoverShow() {
  await Promise.all([fetchUnreadCount(), fetchRecentUnread()])
}

async function onItemClick(item: InboxMessage) {
  if (!item.isRead) {
    try {
      await markInboxRead(item.id)
      item.isRead = true
      items.value = items.value.filter((it) => it.id !== item.id)
      unreadCount.value = Math.max(0, unreadCount.value - 1)
    } catch {
      // ignore
    }
  }
  popoverVisible.value = false
  if (item.actionUrl) {
    router.push(item.actionUrl)
  } else {
    router.push('/message/inbox')
  }
}

async function onMarkAllRead() {
  await markAllInboxRead()
  unreadCount.value = 0
  items.value = []
  ElMessage.success(t('platform.message.inbox.markedAllRead'))
}

function goInbox() {
  popoverVisible.value = false
  router.push('/message/inbox')
}

onMounted(() => {
  fetchUnreadCount()
  timer = setInterval(fetchUnreadCount, 60_000)
})

onBeforeUnmount(() => {
  if (timer) {
    clearInterval(timer)
    timer = null
  }
})
</script>

<template>
  <el-popover
    v-model:visible="popoverVisible"
    placement="bottom-end"
    :width="360"
    trigger="click"
    @show="onPopoverShow"
  >
    <template #reference>
      <el-button text circle class="!w-8 !h-8 !p-0 !m-0">
        <el-badge :value="unreadCount" :hidden="unreadCount <= 0" :max="99">
          <el-icon :size="17"><Bell /></el-icon>
        </el-badge>
      </el-button>
    </template>

    <div class="flex items-center justify-between pb-2 mb-2 border-b border-slate-100">
      <span class="text-sm font-semibold text-slate-800">
        {{ t('platform.message.bell.title') }}
        <span v-if="unreadCount > 0" class="text-xs font-normal text-slate-400">({{ unreadCount }})</span>
      </span>
      <el-button
        v-if="unreadCount > 0"
        link
        type="primary"
        size="small"
        @click="onMarkAllRead"
      >
        {{ t('platform.message.bell.markAllRead') }}
      </el-button>
    </div>

    <div v-loading="loading" class="max-h-80 overflow-y-auto">
      <div v-if="items.length === 0" class="py-6 text-center text-sm text-slate-400">
        {{ t('platform.message.bell.empty') }}
      </div>
      <ul v-else class="divide-y divide-slate-100">
        <li
          v-for="item in items"
          :key="item.id"
          class="py-2.5 px-2 rounded cursor-pointer hover:bg-slate-50 transition-colors"
          @click="onItemClick(item)"
        >
          <div class="flex items-center justify-between gap-2">
            <div class="flex items-center gap-1.5 min-w-0">
              <DictTag code="msg_level" :value="item.level" />
              <span class="text-sm font-medium text-slate-800 truncate">{{ item.title }}</span>
            </div>
            <DictTag code="msg_category" :value="item.category" />
          </div>
          <p v-if="item.content" class="mt-1 text-xs text-slate-500 line-clamp-2">
            {{ item.content }}
          </p>
          <div class="mt-1 text-[11px] text-slate-400">
            {{ formatDateTime(item.createdAt) }}
          </div>
        </li>
      </ul>
    </div>

    <div class="pt-2 mt-2 border-t border-slate-100 text-center">
      <el-button link type="primary" size="small" @click="goInbox">
        {{ t('platform.message.bell.viewAll') }}
      </el-button>
    </div>
  </el-popover>
</template>
