<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { ElMessage } from 'element-plus'
import { Refresh, VideoPlay, CircleCheck, WarningFilled } from '@element-plus/icons-vue'
import { formatDateTime } from '@/utils/time'
import { listReconcileLogs, runReconcile, type ReconcileReport } from '../api'

const loading = ref(false)
const running = ref(false)
const logs = ref<ReconcileReport[]>([])
const total = ref(0)
const selected = ref<ReconcileReport | null>(null)

const query = reactive({
  status: '',
  triggerType: '',
  page: 1,
  pageSize: 10,
})

const triggerLabels: Record<string, string> = {
  scheduled: '定时任务 (02:00)',
  manual: '手动触发',
  period_close: '关账前强检',
}

async function loadList() {
  loading.value = true
  try {
    const res = await listReconcileLogs({
      status: query.status || undefined,
      triggerType: query.triggerType || undefined,
      page: query.page,
      pageSize: query.pageSize,
    })
    logs.value = res.list || []
    total.value = res.total || 0
    if (logs.value.length > 0 && (!selected.value || !logs.value.some((r) => r.id === selected.value?.id))) {
      selected.value = logs.value[0]
    }
  } catch (e: any) {
    ElMessage.error(e?.message || '加载对账记录失败')
  } finally {
    loading.value = false
  }
}

async function handleRun() {
  running.value = true
  try {
    const rep = await runReconcile()
    selected.value = rep
    if (rep.status === 'passed') {
      ElMessage.success(`对账通过（${rep.runNo}）：${rep.passedChecks}/${rep.totalChecks} 项 0 差异`)
    } else {
      ElMessage.warning(`对账完成（${rep.runNo}）：发现 ${rep.diffCount} 项差异`)
    }
    query.page = 1
    await loadList()
  } catch (e: any) {
    ElMessage.error(e?.message || '执行对账失败')
  } finally {
    running.value = false
  }
}

onMounted(loadList)
</script>

<template>
  <div class="space-y-4">
    <!-- 顶部说明与操作栏 -->
    <el-card shadow="never">
      <div class="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h2 class="text-base font-semibold text-slate-800">每日不变式对账报告（inv.reconcile.daily）</h2>
          <p class="text-xs text-slate-500 mt-1">
            每日凌晨 02:00 自动执行，并在会计期间关账前强制校验 I1~I10 全部核心数据不变式；要求关账前差异必须为 0。
          </p>
        </div>
        <div class="flex items-center gap-2">
          <el-select v-model="query.status" placeholder="全部状态" clearable size="small" style="width: 120px" @change="loadList">
            <el-option label="通过 (0差异)" value="passed" />
            <el-option label="发现差异" value="failed" />
          </el-select>
          <el-select v-model="query.triggerType" placeholder="全部触发方式" clearable size="small" style="width: 140px" @change="loadList">
            <el-option label="定时任务" value="scheduled" />
            <el-option label="手动触发" value="manual" />
            <el-option label="关账前强检" value="period_close" />
          </el-select>
          <el-button size="small" :icon="Refresh" :loading="loading" @click="loadList">刷新</el-button>
          <el-button
            v-perm="'bill:reconcile:run'"
            type="primary"
            size="small"
            :icon="VideoPlay"
            :loading="running"
            @click="handleRun"
          >
            立即执行对账
          </el-button>
        </div>
      </div>
    </el-card>

    <!-- 当前选中批次检查项明细 -->
    <el-card v-if="selected" shadow="never">
      <template #header>
        <div class="flex flex-wrap items-center justify-between gap-2">
          <div class="flex items-center gap-2">
            <el-icon :size="20" :class="selected.status === 'passed' ? 'text-emerald-500' : 'text-red-500'">
              <CircleCheck v-if="selected.status === 'passed'" />
              <WarningFilled v-else />
            </el-icon>
            <span class="font-semibold">批次 {{ selected.runNo }}</span>
            <el-tag size="small" :type="selected.status === 'passed' ? 'success' : 'danger'">
              {{ selected.status === 'passed' ? '0 差异通过' : `存在 ${selected.diffCount} 项差异` }}
            </el-tag>
            <el-tag size="small" type="info">{{ triggerLabels[selected.triggerType] || selected.triggerType }}</el-tag>
          </div>
          <div class="text-xs text-slate-500 tabular-nums">
            通过 {{ selected.passedChecks }}/{{ selected.totalChecks }} 项 · 耗时 {{ selected.durationMs }} ms ·
            {{ formatDateTime(selected.startedAt) }}
          </div>
        </div>
      </template>

      <el-table :data="selected.items || []" size="small" border row-key="code">
        <el-table-column type="expand">
          <template #default="{ row }">
            <div class="px-4 py-2 bg-slate-50">
              <div v-if="row.error" class="text-xs text-red-600 mb-2">执行错误：{{ row.error }}</div>
              <el-table v-if="row.samples && row.samples.length > 0" :data="row.samples" size="small" border>
                <el-table-column prop="key" label="对象键 / 单号" min-width="200" />
                <el-table-column prop="summary" label="差异说明" min-width="220" />
                <el-table-column prop="expected" label="期望值" width="160" />
                <el-table-column prop="actual" label="实际值" width="160" />
                <el-table-column prop="diff" label="差额" width="120" />
              </el-table>
              <div v-else class="text-xs text-slate-400">无差异样例</div>
            </div>
          </template>
        </el-table-column>
        <el-table-column prop="code" label="编号" width="110" />
        <el-table-column prop="module" label="模块" width="90" />
        <el-table-column prop="name" label="不变式检查项" min-width="280" />
        <el-table-column label="状态" width="110" align="center">
          <template #default="{ row }">
            <el-tag size="small" :type="row.status === 'passed' ? 'success' : 'danger'">
              {{ row.status === 'passed' ? '通过' : '异常' }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column prop="diffCount" label="差异数" width="100" align="right" />
      </el-table>
    </el-card>

    <!-- 历史对账批次列表 -->
    <el-card shadow="never">
      <template #header>
        <span class="font-medium text-slate-700">历史对账记录</span>
      </template>
      <el-table
        v-loading="loading"
        :data="logs"
        size="small"
        stripe
        highlight-current-row
        @current-change="(row: ReconcileReport | null) => { if (row) selected = row }"
      >
        <el-table-column prop="runNo" label="批次号" width="210" />
        <el-table-column label="触发方式" width="140">
          <template #default="{ row }">{{ triggerLabels[row.triggerType] || row.triggerType }}</template>
        </el-table-column>
        <el-table-column label="状态" width="110" align="center">
          <template #default="{ row }">
            <el-tag size="small" :type="row.status === 'passed' ? 'success' : 'danger'">
              {{ row.status === 'passed' ? '通过' : '发现差异' }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column label="通过项 / 总项" width="130" align="right">
          <template #default="{ row }">{{ row.passedChecks }} / {{ row.totalChecks }}</template>
        </el-table-column>
        <el-table-column prop="diffCount" label="差异总数" width="100" align="right" />
        <el-table-column prop="durationMs" label="耗时 (ms)" width="100" align="right" />
        <el-table-column label="开始时间" min-width="170">
          <template #default="{ row }">{{ formatDateTime(row.startedAt) }}</template>
        </el-table-column>
      </el-table>

      <div class="flex justify-end mt-3">
        <el-pagination
          v-model:current-page="query.page"
          v-model:page-size="query.pageSize"
          :total="total"
          layout="total, prev, pager, next"
          size="small"
          @current-change="loadList"
        />
      </div>
    </el-card>
  </div>
</template>
