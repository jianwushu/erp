<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import DictTag from '@/kernel/components/DictTag.vue'
import { formatDate, formatDateTime } from '@/utils/time'
import { latestNotices, type NoticeItem } from '@/modules/system/api/notice'

defineProps<{
  payload?: Record<string, any>
}>()

const { t } = useI18n()
const items = ref<NoticeItem[]>([])
const detailVisible = ref(false)
const active = ref<NoticeItem | null>(null)

onMounted(async () => {
  items.value = (await latestNotices(5).catch(() => [])) || []
})

function openDetail(item: NoticeItem) {
  active.value = item
  detailVisible.value = true
}
</script>

<template>
  <el-card shadow="never" :header="t('system.notice.latestTitle')">
    <div v-if="items.length === 0" class="text-sm text-slate-400 py-4 text-center">{{ t('system.notice.empty') }}</div>
    <ul v-else class="divide-y divide-slate-100">
      <li
        v-for="it in items"
        :key="it.id"
        class="py-2.5 -mx-2 px-2 rounded flex items-center justify-between gap-2 cursor-pointer hover:bg-slate-50"
        @click="openDetail(it)"
      >
        <div class="flex items-center gap-2 min-w-0">
          <DictTag code="notice_type" :value="it.type" />
          <span class="text-sm text-slate-700 truncate">{{ it.title }}</span>
        </div>
        <span class="text-xs text-slate-400 shrink-0">{{ formatDate(it.createdAt) }}</span>
      </li>
    </ul>
  </el-card>

  <el-dialog v-model="detailVisible" :title="t('system.notice.detail')" width="600px" append-to-body>
    <template v-if="active">
      <h3 class="text-base font-semibold text-slate-800">{{ active.title }}</h3>
      <div class="flex items-center gap-2 mt-2">
        <DictTag code="notice_type" :value="active.type" />
        <span class="text-xs text-slate-400">{{ formatDateTime(active.createdAt) }}</span>
      </div>
      <div class="mt-3 text-sm text-slate-700 leading-6 whitespace-pre-wrap">{{ active.content || t('system.notice.noContent') }}</div>
    </template>
    <template #footer>
      <el-button @click="detailVisible = false">{{ t('system.notice.close') }}</el-button>
    </template>
  </el-dialog>
</template>
