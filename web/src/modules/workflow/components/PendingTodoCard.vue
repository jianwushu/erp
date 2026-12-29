<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { Bell } from '@element-plus/icons-vue'
import { listTodoTasks, type TaskItem } from '@/modules/workflow/api'

const router = useRouter()
const items = ref<TaskItem[]>([])
const total = ref(0)

onMounted(async () => {
  try {
    const res = await listTodoTasks({ page: 1, pageSize: 5 })
    items.value = res.list || []
    total.value = res.total || 0
  } catch {
    // 无权限时静默跳过
  }
})
</script>

<template>
  <el-card shadow="never" class="rounded-xl">
    <template #header>
      <div class="flex items-center justify-between">
        <div class="flex items-center gap-2 font-semibold text-slate-800">
          <el-icon class="text-blue-600"><Bell /></el-icon>
          <span>待我审批</span>
          <el-tag v-if="total > 0" size="small" type="warning" round>{{ total }}</el-tag>
        </div>
        <el-button size="small" text type="primary" @click="router.push('/workflow/center')">查看全部</el-button>
      </div>
    </template>
    <div v-if="items.length === 0" class="py-6 text-center text-xs text-slate-400">暂无待办审批</div>
    <div v-else class="space-y-2">
      <div
        v-for="it in items"
        :key="it.task.id"
        class="flex cursor-pointer items-center justify-between rounded-lg px-2.5 py-2 transition hover:bg-slate-50"
        @click="router.push('/workflow/center')"
      >
        <div class="min-w-0 flex-1">
          <div class="truncate text-sm font-medium text-slate-800">{{ it.instance.title }}</div>
          <div class="mt-0.5 text-xs text-slate-400">
            {{ it.instance.initiatorName }} · {{ it.task.nodeName }}
          </div>
        </div>
        <el-tag size="small" effect="plain">去处理</el-tag>
      </div>
    </div>
  </el-card>
</template>
