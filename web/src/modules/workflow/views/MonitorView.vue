<script setup lang="ts">
import { onActivated, onMounted, ref } from 'vue'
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

const router = useRouter()

const loading = ref(false)
const keyword = ref('')
const status = ref('')
const page = ref(1)
const pageSize = ref(20)
const total = ref(0)
const list = ref<WfInstance[]>([])
const selectedIds = ref<string[]>([])

const statusMap: Record<string, { label: string; type: 'info' | 'primary' | 'success' | 'danger' | 'warning' }> = {
  running: { label: '审批中', type: 'primary' },
  approved: { label: '已通过', type: 'success' },
  rejected: { label: '已驳回', type: 'danger' },
  withdrawn: { label: '已撤回', type: 'warning' },
  terminated: { label: '已终止', type: 'info' },
}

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

function openDetail(id: string) {
  router.push({
    path: '/workflow/instances/detail',
    query: { id, from: '/workflow/monitor' },
  })
}

async function onTerminate(row: WfInstance) {
  const { value } = await ElMessageBox.prompt('请输入强制终止原因', '强制终止审批', {
    inputPlaceholder: '管理员手动终止',
  })
  await terminateInstance(row.id, value || '管理员强制终止')
  ElMessage.success('已终止')
  await load()
}

async function onPurge() {
  if (!selectedIds.value.length) return
  await ElMessageBox.confirm(`确认永久清理选中的 ${selectedIds.value.length} 条终态实例？`, '实例清理', {
    type: 'warning',
  })
  const res = await purgeInstances(selectedIds.value)
  ElMessage.success(`已清理 ${res.deleted} 条实例`)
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
          placeholder="搜索单号、标题、发起人..."
          :prefix-icon="Search"
          clearable
          class="!w-60"
          @keyup.enter="load"
          @clear="load"
        />
        <el-select v-model="status" clearable placeholder="全部状态" class="!w-32" @change="load">
          <el-option label="审批中" value="running" />
          <el-option label="已通过" value="approved" />
          <el-option label="已驳回" value="rejected" />
          <el-option label="已撤回" value="withdrawn" />
          <el-option label="已终止" value="terminated" />
        </el-select>
      </div>
      <div class="flex items-center gap-2">
        <el-button :icon="Download" @click="onExportCSV">导出 CSV</el-button>
        <el-button type="danger" plain :icon="Delete" :disabled="!selectedIds.length" @click="onPurge">
          清理选中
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
        <el-table-column prop="instNo" label="单号" width="160" />
        <el-table-column label="申请标题" min-width="200">
          <template #default="{ row }">
            <el-button link type="primary" @click="openDetail(row.id)">{{ row.title }}</el-button>
          </template>
        </el-table-column>
        <el-table-column prop="defName" label="流程名称" width="140" />
        <el-table-column prop="initiatorName" label="发起人" width="100" />
        <el-table-column label="状态" width="95">
          <template #default="{ row }">
            <el-tag size="small" :type="statusMap[row.status]?.type || 'info'">
              {{ statusMap[row.status]?.label || row.status }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column prop="currentNodeNames" label="当前节点" width="140" />
        <el-table-column label="发起时间" width="165">
          <template #default="{ row }">{{ (row.startedAt || row.createdAt)?.slice(0, 19).replace('T', ' ') }}</template>
        </el-table-column>
        <el-table-column label="操作" width="130" fixed="right">
          <template #default="{ row }">
            <el-button size="small" type="primary" link @click="openDetail(row.id)">详情</el-button>
            <el-button
              v-if="row.status === 'running'"
              size="small"
              type="danger"
              link
              @click="onTerminate(row)"
            >
              终止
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
