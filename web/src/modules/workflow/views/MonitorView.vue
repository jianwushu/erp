<script setup lang="ts">
import { computed, onActivated, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import { Delete, Download, Search } from '@element-plus/icons-vue'
import {
  exportInstancesCSV,
  listInstances,
  purgeInstances,
  terminateInstance,
  type WfInstance,
} from '@/modules/workflow/api'

const { t } = useI18n()
const router = useRouter()

const loading = ref(false)
const keyword = ref('')
const status = ref('')
const page = ref(1)
const pageSize = ref(20)
const total = ref(0)
const list = ref<WfInstance[]>([])
const selectedIds = ref<string[]>([])

const statusMap = computed<Record<string, { label: string; type: 'info' | 'primary' | 'success' | 'danger' | 'warning' }>>(() => ({
  running: { label: t('workflow.status.running'), type: 'primary' },
  approved: { label: t('workflow.status.approved'), type: 'success' },
  rejected: { label: t('workflow.status.rejected'), type: 'danger' },
  withdrawn: { label: t('workflow.status.withdrawn'), type: 'warning' },
  terminated: { label: t('workflow.status.terminated'), type: 'info' },
}))

async function load() {
  loading.value = true
  try {
    const res = await listInstances({
      page: page.value,
      pageSize: pageSize.value,
      keyword: keyword.value.trim() || undefined,
      status: status.value || undefined,
    })
    list.value = res.list || []
    total.value = res.total || 0
  } finally {
    loading.value = false
  }
}

onMounted(load)
onActivated(load)

function sortInstanceStartedAt(a: WfInstance, b: WfInstance): number {
  return String(a.startedAt || a.createdAt || '').localeCompare(String(b.startedAt || b.createdAt || ''))
}

function openDetail(id: string) {
  router.push({
    path: '/workflow/instances/detail',
    query: { id, from: '/workflow/monitor' },
  })
}

async function onTerminate(row: WfInstance) {
  const { value } = await ElMessageBox.prompt(t('workflow.monitor.terminatePrompt'), t('workflow.monitor.terminateTitle'), {
    inputPlaceholder: t('workflow.monitor.terminatePlaceholder'),
  })
  await terminateInstance(row.id, value || t('workflow.monitor.terminateDefaultReason'))
  ElMessage.success(t('workflow.monitor.terminatedMsg'))
  await load()
}

async function onPurge() {
  if (!selectedIds.value.length) return
  await ElMessageBox.confirm(t('workflow.monitor.purgeConfirm', { count: selectedIds.value.length }), t('workflow.monitor.purgeTitle'), {
    type: 'warning',
  })
  const res = await purgeInstances(selectedIds.value)
  ElMessage.success(t('workflow.monitor.purgedMsg', { count: res.deleted }))
  selectedIds.value = []
  await load()
}

async function onExportCSV() {
  const blob = await exportInstancesCSV({
    keyword: keyword.value.trim() || undefined,
    status: status.value || undefined,
  })
  const url = URL.createObjectURL(blob)
  const a = document.createElement('a')
  a.href = url
  a.download = `workflow_instances_${Date.now()}.csv`
  a.click()
  URL.revokeObjectURL(url)
}
</script>

<template>
  <div class="p-5">
    <div class="mb-4 flex flex-wrap items-center justify-between gap-3">
      <div class="flex items-center gap-2">
        <el-input
          v-model="keyword"
          :placeholder="t('workflow.monitor.searchPlaceholder')"
          :prefix-icon="Search"
          clearable
          class="!w-60"
          @keyup.enter="load"
          @clear="load"
        />
        <el-select v-model="status" clearable :placeholder="t('workflow.monitor.allStatus')" class="!w-32" @change="load">
          <el-option :label="t('workflow.status.running')" value="running" />
          <el-option :label="t('workflow.status.approved')" value="approved" />
          <el-option :label="t('workflow.status.rejected')" value="rejected" />
          <el-option :label="t('workflow.status.withdrawn')" value="withdrawn" />
          <el-option :label="t('workflow.status.terminated')" value="terminated" />
        </el-select>
      </div>
      <div class="flex items-center gap-2">
        <el-button v-perm="'workflow:instance:export'" :icon="Download" @click="onExportCSV">{{ t('workflow.monitor.exportCSV') }}</el-button>
        <el-button v-perm="'workflow:instance:remove'" type="danger" plain :icon="Delete" :disabled="!selectedIds.length" @click="onPurge">
          {{ t('workflow.monitor.purgeSelected') }}
        </el-button>
      </div>
    </div>

    <div class="rounded-xl border border-slate-200 bg-white p-4">
      <el-table
        v-loading="loading"
        :data="list"
        stripe
        @selection-change="(rows: WfInstance[]) => (selectedIds = rows.map((r) => r.id))"
      >
        <el-table-column type="selection" width="44" />
        <el-table-column prop="instNo" :label="t('workflow.center.colInstNo')" width="160" sortable />
        <el-table-column prop="title" :label="t('workflow.center.colTitle')" min-width="200" sortable>
          <template #default="{ row }">
            <el-button link type="primary" @click="openDetail(row.id)">{{ row.title }}</el-button>
          </template>
        </el-table-column>
        <el-table-column prop="defName" :label="t('workflow.center.colDefName')" width="140" sortable />
        <el-table-column prop="initiatorName" :label="t('workflow.center.colInitiator')" width="100" sortable />
        <el-table-column prop="status" :label="t('workflow.common.status')" width="95" sortable>
          <template #default="{ row }">
            <el-tag size="small" :type="statusMap[row.status]?.type || 'info'">
              {{ statusMap[row.status]?.label || row.status }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column prop="currentNodeNames" :label="t('workflow.center.colCurrentNode')" width="140" sortable />
        <el-table-column prop="startedAt" :label="t('workflow.center.colStartedAt')" width="165" sortable :sort-method="sortInstanceStartedAt">
          <template #default="{ row }">{{ (row.startedAt || row.createdAt)?.slice(0, 19).replace('T', ' ') }}</template>
        </el-table-column>
        <el-table-column :label="t('workflow.common.actions')" width="130" fixed="right">
          <template #default="{ row }">
            <el-button size="small" type="primary" link @click="openDetail(row.id)">{{ t('workflow.common.detail') }}</el-button>
            <el-button
              v-if="row.status === 'running'"
              v-perm="'workflow:instance:terminate'"
              size="small"
              type="danger"
              link
              @click="onTerminate(row)"
            >
              {{ t('workflow.monitor.terminateBtn') }}
            </el-button>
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
  </div>
</template>
