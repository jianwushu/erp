<script setup lang="ts">
import { computed, onActivated, onMounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRoute, useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import { Refresh, Search, Switch } from '@element-plus/icons-vue'
import { formatDateTime } from '@/utils/time'
import {
  deleteDraftInstance,
  getCenterCounts,
  listDoneTasks,
  listMyCC,
  listMyInstances,
  listTodoTasks,
  markCCRead,
  withdrawInstance,
  type CCItem,
  type CenterCounts,
  type TaskItem,
  type WfInstance,
} from '@/modules/workflow/api'
import DelegateDialog from '@/modules/workflow/components/DelegateDialog.vue'

const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const VALID_TABS = ['todo', 'done', 'cc', 'mine'] as const
type CenterTab = (typeof VALID_TABS)[number]
function normalizeTab(v: unknown): CenterTab {
  const s = String(v || '')
  return (VALID_TABS as readonly string[]).includes(s) ? (s as CenterTab) : 'todo'
}
const activeTab = ref<CenterTab>(normalizeTab(route.query.tab))
const keyword = ref('')
const mineStatus = ref('')
const doneStatus = ref('')
const ccUnreadOnly = ref<'all' | 'unread'>('all')
const loading = ref(false)
const page = ref(1)
const pageSize = ref(20)
const total = ref(0)

const counts = ref<CenterCounts>({ todo: 0, unreadCC: 0, activeMine: 0 })
const todoList = ref<TaskItem[]>([])
const doneList = ref<TaskItem[]>([])
const ccList = ref<CCItem[]>([])
const mineList = ref<WfInstance[]>([])

const delegateOpen = ref(false)

const statusMap = computed<Record<string, { label: string; type: 'info' | 'primary' | 'success' | 'danger' | 'warning' }>>(() => ({
  draft: { label: t('workflow.status.draft'), type: 'info' },
  running: { label: t('workflow.status.running'), type: 'primary' },
  approved: { label: t('workflow.status.approved'), type: 'success' },
  rejected: { label: t('workflow.status.rejected'), type: 'danger' },
  withdrawn: { label: t('workflow.status.withdrawn'), type: 'warning' },
  terminated: { label: t('workflow.status.terminated'), type: 'info' },
}))

const mineStatusOptions = computed(() => [
  { label: t('workflow.status.draft'), value: 'draft' },
  { label: t('workflow.status.running'), value: 'running' },
  { label: t('workflow.status.approved'), value: 'approved' },
  { label: t('workflow.status.rejected'), value: 'rejected' },
  { label: t('workflow.status.withdrawn'), value: 'withdrawn' },
  { label: t('workflow.status.terminated'), value: 'terminated' },
])

const doneStatusOptions = computed(() => [
  { label: t('workflow.doneStatus.approved'), value: 'approved' },
  { label: t('workflow.doneStatus.rejected'), value: 'rejected' },
  { label: t('workflow.doneStatus.transferred'), value: 'transferred' },
])

const tabOptions = computed(() => [
  { label: t('workflow.center.tabTodo'), value: 'todo', count: counts.value.todo, tone: 'danger' },
  { label: t('workflow.center.tabDone'), value: 'done', count: 0, tone: 'info' },
  { label: t('workflow.center.tabCC'), value: 'cc', count: counts.value.unreadCC, tone: 'warning' },
  { label: t('workflow.center.tabMine'), value: 'mine', count: counts.value.activeMine, tone: 'primary' },
])

let loadSeq = 0

async function loadCounts() {
  try {
    const res = await getCenterCounts()
    if (res) counts.value = res
  } catch {
    // 静默忽略计数拉取异常
  }
}

async function load() {
  const seq = ++loadSeq
  const tab = activeTab.value
  loading.value = true
  void loadCounts()
  try {
    const kw = keyword.value.trim() || undefined
    if (tab === 'todo') {
      const res = await listTodoTasks({ page: page.value, pageSize: pageSize.value, keyword: kw })
      if (seq !== loadSeq) return
      todoList.value = res.list || []
      total.value = res.total || 0
    } else if (tab === 'done') {
      const res = await listDoneTasks({
        page: page.value,
        pageSize: pageSize.value,
        keyword: kw,
        status: doneStatus.value || undefined,
      })
      if (seq !== loadSeq) return
      doneList.value = res.list || []
      total.value = res.total || 0
    } else if (tab === 'cc') {
      const res = await listMyCC({
        page: page.value,
        pageSize: pageSize.value,
        keyword: kw,
        unreadOnly: ccUnreadOnly.value === 'unread' ? true : undefined,
      })
      if (seq !== loadSeq) return
      ccList.value = res.list || []
      total.value = res.total || 0
    } else {
      const res = await listMyInstances({
        page: page.value,
        pageSize: pageSize.value,
        keyword: kw,
        status: mineStatus.value || undefined,
      })
      if (seq !== loadSeq) return
      mineList.value = res.list || []
      total.value = res.total || 0
    }
  } finally {
    if (seq === loadSeq) {
      loading.value = false
    }
  }
}

function onSearch() {
  page.value = 1
  load()
}

watch(activeTab, () => {
  page.value = 1
  total.value = 0
  load()
})

watch(
  () => route.query.tab,
  (tab) => {
    if (!tab) return
    const next = normalizeTab(tab)
    if (next !== activeTab.value) activeTab.value = next
  },
)

onMounted(load)
onActivated(load)

function openDetail(instanceId: string) {
  router.push({
    path: '/workflow/instances/detail',
    query: { id: instanceId },
  })
}

function editDraft(row: WfInstance) {
  router.push({
    path: '/workflow/apply/create',
    query: { defId: row.defId, draftId: row.id },
  })
}

function resubmitRejected(row: WfInstance) {
  router.push({
    path: '/workflow/apply/create',
    query: { defId: row.defId, resubmitId: row.id },
  })
}

async function onWithdrawMine(row: WfInstance) {
  try {
    await ElMessageBox.confirm(t('workflow.detail.withdrawConfirm'), t('workflow.detail.withdrawTitle'), {
      type: 'warning',
    })
  } catch {
    return
  }
  await withdrawInstance(row.id, t('workflow.detail.withdrawReason'))
  ElMessage.success(t('workflow.detail.withdrawn'))
  await load()
}

async function onDeleteDraft(row: WfInstance) {
  try {
    await ElMessageBox.confirm(
      t('workflow.center.deleteDraftConfirm', { title: row.title }),
      t('workflow.center.deleteDraftTitle'),
      { type: 'warning' },
    )
  } catch {
    return
  }
  await deleteDraftInstance(row.id)
  ElMessage.success(t('workflow.common.deleted'))
  await load()
}

async function openCC(item: CCItem) {
  if (!item.cc.isRead) {
    await markCCRead(item.cc.id)
    item.cc.isRead = true
    counts.value.unreadCC = Math.max(0, counts.value.unreadCC - 1)
    ElMessage.success(t('workflow.center.markedRead'))
  }
  openDetail(item.instance.id)
}

function sortInstanceStartedAt(a: WfInstance, b: WfInstance): number {
  return String(a.startedAt || a.createdAt || '').localeCompare(String(b.startedAt || b.createdAt || ''))
}

function badgeClass(tone: string, isActive: boolean): string {
  if (isActive) return 'bg-white/25 text-white'
  if (tone === 'danger') return 'bg-red-500 text-white'
  if (tone === 'warning') return 'bg-amber-500 text-white'
  return 'bg-[var(--el-color-primary-light-8)] text-[var(--el-color-primary)]'
}
</script>

<template>
  <div class="p-3 sm:p-5">
    <div class="mb-4 flex flex-wrap items-center justify-between gap-3">
      <el-segmented v-model="activeTab" :options="tabOptions">
        <template #default="{ item }">
          <span class="inline-flex items-center gap-1.5">
            <span>{{ item.label }}</span>
            <span
              v-if="item.count > 0"
              class="inline-flex min-w-[18px] h-[18px] items-center justify-center rounded-full px-1 text-[11px] font-semibold leading-none"
              :class="badgeClass(item.tone, activeTab === item.value)"
            >
              {{ item.count > 99 ? '99+' : item.count }}
            </span>
          </span>
        </template>
      </el-segmented>

      <div class="flex flex-wrap items-center gap-2">
        <!-- 我发起的：状态筛选 -->
        <el-select
          v-if="activeTab === 'mine'"
          v-model="mineStatus"
          :placeholder="t('workflow.center.allStatus')"
          clearable
          class="!w-32"
          @change="onSearch"
        >
          <el-option v-for="o in mineStatusOptions" :key="o.value" :label="o.label" :value="o.value" />
        </el-select>

        <!-- 我已审批：结果筛选 -->
        <el-select
          v-else-if="activeTab === 'done'"
          v-model="doneStatus"
          :placeholder="t('workflow.center.allResult')"
          clearable
          class="!w-32"
          @change="onSearch"
        >
          <el-option v-for="o in doneStatusOptions" :key="o.value" :label="o.label" :value="o.value" />
        </el-select>

        <!-- 抄送我的：已读/未读筛选 -->
        <el-select
          v-else-if="activeTab === 'cc'"
          v-model="ccUnreadOnly"
          class="!w-28"
          @change="onSearch"
        >
          <el-option :label="t('workflow.center.allCC')" value="all" />
          <el-option :label="t('workflow.center.unreadOnly')" value="unread" />
        </el-select>

        <el-input
          v-model="keyword"
          :placeholder="t('workflow.center.searchPlaceholder')"
          :prefix-icon="Search"
          clearable
          class="!w-56 sm:!w-60"
          @keyup.enter="onSearch"
          @clear="onSearch"
        />
        <el-button :icon="Refresh" :loading="loading" :title="t('workflow.common.refresh')" @click="load" />
        <el-button v-perm="'workflow:delegate:manage'" :icon="Switch" @click="delegateOpen = true">{{ t('workflow.center.delegateBtn') }}</el-button>
      </div>
    </div>

    <div class="rounded-xl border border-slate-200 bg-white p-3 sm:p-4">
      <!-- 1. 待我审批 / 我已审批 -->
      <el-table
        v-if="activeTab === 'todo' || activeTab === 'done'"
        v-loading="loading"
        :data="activeTab === 'todo' ? todoList : doneList"
        stripe
      >
        <el-table-column prop="instance.instNo" :label="t('workflow.center.colInstNo')" width="160" sortable>
          <template #default="{ row }">
            <span class="font-mono text-xs text-slate-600">{{ row.instance.instNo }}</span>
          </template>
        </el-table-column>
        <el-table-column prop="instance.title" :label="t('workflow.center.colTitle')" min-width="200" sortable>
          <template #default="{ row }">
            <el-button link type="primary" @click="openDetail(row.instance.id)">{{ row.instance.title }}</el-button>
          </template>
        </el-table-column>
        <el-table-column prop="instance.defName" :label="t('workflow.center.colDefName')" width="140" sortable>
          <template #default="{ row }">{{ row.instance.defName }}</template>
        </el-table-column>
        <el-table-column prop="instance.initiatorName" :label="t('workflow.center.colInitiator')" width="110" sortable>
          <template #default="{ row }">{{ row.instance.initiatorName }}</template>
        </el-table-column>
        <el-table-column prop="task.nodeName" :label="t('workflow.center.colNode')" width="140" sortable>
          <template #default="{ row }">{{ row.task.nodeName }}</template>
        </el-table-column>
        <el-table-column prop="task.createdAt" :label="t('workflow.center.colArrivedAt')" width="165" sortable>
          <template #default="{ row }">{{ formatDateTime(row.task.createdAt) }}</template>
        </el-table-column>
        <el-table-column :label="t('workflow.common.actions')" width="100" fixed="right">
          <template #default="{ row }">
            <el-button size="small" type="primary" link @click="openDetail(row.instance.id)">
              {{ activeTab === 'todo' ? t('workflow.center.goApprove') : t('workflow.common.view') }}
            </el-button>
          </template>
        </el-table-column>
      </el-table>

      <!-- 2. 抄送我的 -->
      <el-table v-else-if="activeTab === 'cc'" v-loading="loading" :data="ccList" stripe>
        <el-table-column prop="cc.isRead" :label="t('workflow.common.status')" width="80" sortable>
          <template #default="{ row }">
            <el-tag size="small" :type="row.cc.isRead ? 'info' : 'warning'">
              {{ row.cc.isRead ? t('workflow.center.read') : t('workflow.center.unread') }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column prop="instance.title" :label="t('workflow.center.colTitle')" min-width="200" sortable>
          <template #default="{ row }">
            <el-button link type="primary" @click="openCC(row)">{{ row.instance.title }}</el-button>
          </template>
        </el-table-column>
        <el-table-column prop="instance.initiatorName" :label="t('workflow.center.colInitiator')" width="110" sortable>
          <template #default="{ row }">{{ row.instance.initiatorName }}</template>
        </el-table-column>
        <el-table-column prop="cc.nodeName" :label="t('workflow.center.colCCNode')" width="140" sortable>
          <template #default="{ row }">{{ row.cc.nodeName }}</template>
        </el-table-column>
        <el-table-column prop="cc.createdAt" :label="t('workflow.center.colCCTime')" width="165" sortable>
          <template #default="{ row }">{{ formatDateTime(row.cc.createdAt) }}</template>
        </el-table-column>
      </el-table>

      <!-- 3. 我发起的 -->
      <el-table v-else v-loading="loading" :data="mineList" stripe>
        <el-table-column prop="instNo" :label="t('workflow.center.colInstNo')" width="160" sortable />
        <el-table-column prop="title" :label="t('workflow.center.colTitle')" min-width="200" sortable>
          <template #default="{ row }">
            <el-button link type="primary" @click="openDetail(row.id)">{{ row.title }}</el-button>
          </template>
        </el-table-column>
        <el-table-column prop="defName" :label="t('workflow.center.colDefName')" width="140" sortable />
        <el-table-column prop="status" :label="t('workflow.common.status')" width="100" sortable>
          <template #default="{ row }">
            <el-tag size="small" :type="statusMap[row.status]?.type || 'info'">
              {{ statusMap[row.status]?.label || row.status }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column prop="currentNodeNames" :label="t('workflow.center.colCurrentNode')" width="150" sortable />
        <el-table-column prop="startedAt" :label="t('workflow.center.colStartedAt')" width="165" sortable :sort-method="sortInstanceStartedAt">
          <template #default="{ row }">{{ formatDateTime(row.startedAt || row.createdAt) }}</template>
        </el-table-column>
        <el-table-column :label="t('workflow.common.actions')" width="190" fixed="right">
          <template #default="{ row }">
            <div class="flex items-center gap-2">
              <template v-if="row.status === 'draft'">
                <el-button v-perm="'workflow:instance:start'" size="small" type="primary" link @click="editDraft(row)">
                  {{ t('workflow.center.continueEdit') }}
                </el-button>
                <el-button v-perm="'workflow:instance:start'" size="small" type="danger" link @click="onDeleteDraft(row)">
                  {{ t('workflow.common.delete') }}
                </el-button>
              </template>
              <el-button
                v-else-if="row.status === 'running'"
                v-perm="'workflow:instance:withdraw'"
                size="small"
                type="warning"
                link
                @click="onWithdrawMine(row)"
              >
                {{ t('workflow.center.withdraw') }}
              </el-button>
              <el-button
                v-else-if="(row.status === 'rejected' || row.status === 'withdrawn') && !row.bizType && !row.bizId"
                v-perm="'workflow:instance:start'"
                size="small"
                type="warning"
                link
                @click="resubmitRejected(row)"
              >
                {{ t('workflow.center.resubmit') }}
              </el-button>
              <el-button size="small" type="primary" link @click="openDetail(row.id)">{{ t('workflow.common.view') }}</el-button>
            </div>
          </template>
        </el-table-column>
      </el-table>

      <div class="mt-4 flex justify-end">
        <el-pagination
          v-model:current-page="page"
          v-model:page-size="pageSize"
          :total="total"
          layout="total, prev, pager, next"
          @current-change="load"
        />
      </div>
    </div>

    <DelegateDialog v-model="delegateOpen" />
  </div>
</template>
