<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { hasPerm } from '@/kernel/directives/perm'
import { formatDate } from '@/utils/time'
import { listTodoTasks, type TaskItem } from '@/modules/workflow/api'
import InstanceDetailDrawer from './InstanceDetailDrawer.vue'

defineProps<{
  payload?: Record<string, any>
}>()

const { t } = useI18n()
const router = useRouter()
const canViewTodo = computed(() => hasPerm('workflow:todo:list'))
const items = ref<TaskItem[]>([])
const total = ref(0)
const drawerVisible = ref(false)
const activeInstanceId = ref('')
const activeTaskId = ref('')

async function load() {
  if (!canViewTodo.value) return
  const res = await listTodoTasks({ page: 1, pageSize: 5 }).catch(() => null)
  items.value = res?.list || []
  total.value = res?.total || 0
}

function openTask(it: TaskItem) {
  activeInstanceId.value = it.instanceId
  activeTaskId.value = it.id
  drawerVisible.value = true
}

function goTodo() {
  router.push('/workflow/todo')
}

onMounted(load)
</script>

<template>
  <el-card v-if="canViewTodo" shadow="never">
    <template #header>
      <div class="flex items-center justify-between">
        <div class="flex items-center gap-2">
          <span>{{ t('workflow.card.title') }}</span>
          <el-tag v-if="total > 0" size="small" type="warning">{{ total }}</el-tag>
        </div>
        <el-link type="primary" underline="never" @click="goTodo">{{ t('workflow.card.goTodo') }}</el-link>
      </div>
    </template>

    <div v-if="items.length === 0" class="text-sm text-slate-400 py-4 text-center">
      {{ t('workflow.card.empty') }}
    </div>
    <ul v-else class="divide-y divide-slate-100">
      <li
        v-for="it in items"
        :key="it.id"
        class="py-2.5 -mx-2 px-2 rounded flex items-center justify-between gap-2 cursor-pointer hover:bg-slate-50"
        @click="openTask(it)"
      >
        <div class="flex items-center gap-2 min-w-0">
          <el-tag size="small" type="warning">{{ it.nodeName }}</el-tag>
          <span class="text-sm text-slate-700 truncate">{{ it.title }}</span>
        </div>
        <span class="text-xs text-slate-400 shrink-0">{{ it.initiatorName }} · {{ formatDate(it.createdAt) }}</span>
      </li>
    </ul>
  </el-card>

  <InstanceDetailDrawer
    v-model="drawerVisible"
    :instance-id="activeInstanceId"
    :task-id="activeTaskId"
    @handled="load"
  />
</template>
