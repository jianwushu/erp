<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import { Refresh, Check, Delete, Link } from '@element-plus/icons-vue'
import { formatDateTime } from '@/utils/time'
import { confirmAIDraft, listAIDrafts, voidAIDraft, type BillAIDraft } from '../api'

const router = useRouter()

const loading = ref(false)
const rows = ref<BillAIDraft[]>([])
const total = ref(0)

const query = reactive({
  status: 'pending',
  billType: '',
  keyword: '',
  page: 1,
  pageSize: 20,
})

const billTypeLabels: Record<string, string> = {
  pur_requisition: '采购申请单',
  pur_order: '采购订单',
  sal_forecast: '销售计划',
  sal_order: '销售订单',
  plan_demand: '手工需求单',
  mfg_order: '生产订单',
}

const statusMap: Record<string, { label: string; type: 'warning' | 'success' | 'info' }> = {
  pending: { label: '待人工确认', type: 'warning' },
  confirmed: { label: '已人工确认', type: 'success' },
  voided: { label: '已作废丢弃', type: 'info' },
}

async function load() {
  loading.value = true
  try {
    const res = await listAIDrafts({
      status: query.status || undefined,
      billType: query.billType || undefined,
      keyword: query.keyword || undefined,
      page: query.page,
      pageSize: query.pageSize,
    })
    rows.value = res.list || []
    total.value = res.total || 0
  } catch (e: any) {
    ElMessage.error(e?.message || '加载 AI 草稿箱失败')
  } finally {
    loading.value = false
  }
}

function handleTabChange() {
  query.page = 1
  load()
}

async function handleConfirm(row: BillAIDraft) {
  try {
    const { value } = await ElMessageBox.prompt(
      `确认由 AI（${row.toolName}）生成的草稿单据 ${row.billNo}？确认后可前往业务页面提交审批。`,
      '人工确认 AI 草稿',
      {
        inputPlaceholder: '可选填写核对意见',
        confirmButtonText: '确认放行',
        cancelButtonText: '取消',
      },
    )
    await confirmAIDraft(row.id, value || '')
    ElMessage.success(`已确认 AI 草稿 ${row.billNo}`)
    await load()
  } catch (e: any) {
    if (e !== 'cancel' && e !== 'close') {
      ElMessage.error(e?.message || '确认失败')
    }
  }
}

async function handleVoid(row: BillAIDraft) {
  try {
    const { value } = await ElMessageBox.prompt(
      `确认作废/丢弃 AI 草稿 ${row.billNo}？`,
      '作废 AI 草稿',
      {
        inputPlaceholder: '可选填写作废原因',
        confirmButtonText: '确认作废',
        cancelButtonText: '取消',
        type: 'warning',
      },
    )
    await voidAIDraft(row.id, value || '')
    ElMessage.success(`已作废 AI 草稿 ${row.billNo}`)
    await load()
  } catch (e: any) {
    if (e !== 'cancel' && e !== 'close') {
      ElMessage.error(e?.message || '作废失败')
    }
  }
}

onMounted(load)
</script>

<template>
  <div class="space-y-4">
    <el-alert
      type="warning"
      show-icon
      :closable="false"
      title="AI / MCP 安全护栏：外部 Agent 仅允许创建草稿单据，禁止直接提交审批或过账；必须由人工核对明细与右侧预估结果后在此确认放行。"
    />

    <el-card shadow="never">
      <div class="flex flex-wrap items-center justify-between gap-3 mb-3">
        <el-radio-group v-model="query.status" size="small" @change="handleTabChange">
          <el-radio-button value="pending">待人工确认</el-radio-button>
          <el-radio-button value="confirmed">已确认</el-radio-button>
          <el-radio-button value="voided">已作废</el-radio-button>
          <el-radio-button value="">全部</el-radio-button>
        </el-radio-group>

        <div class="flex flex-wrap items-center gap-2">
          <el-select v-model="query.billType" placeholder="全部单据类型" clearable size="small" style="width: 140px" @change="handleTabChange">
            <el-option v-for="(label, key) in billTypeLabels" :key="key" :label="label" :value="key" />
          </el-select>
          <el-input
            v-model="query.keyword"
            placeholder="搜索单号/标题/意图摘要"
            clearable
            size="small"
            style="width: 220px"
            @keyup.enter="handleTabChange"
            @clear="handleTabChange"
          />
          <el-button size="small" :icon="Refresh" :loading="loading" @click="load">刷新</el-button>
        </div>
      </div>

      <el-table v-loading="loading" :data="rows" size="small" border stripe>
        <el-table-column label="单据类型" width="115">
          <template #default="{ row }">
            <el-tag size="small" effect="plain">{{ billTypeLabels[row.billType] || row.billType }}</el-tag>
          </template>
        </el-table-column>
        <el-table-column prop="billNo" label="单据编号" width="175" />
        <el-table-column prop="title" label="草稿摘要" min-width="200" show-overflow-tooltip />
        <el-table-column prop="promptSummary" label="AI 对话意图" min-width="180" show-overflow-tooltip />
        <el-table-column prop="toolName" label="调用工具" width="210" show-overflow-tooltip>
          <template #default="{ row }">
            <code class="text-xs">{{ row.toolName }}</code>
          </template>
        </el-table-column>
        <el-table-column prop="tokenName" label="PAT 令牌" width="120" show-overflow-tooltip />
        <el-table-column label="状态" width="110" align="center">
          <template #default="{ row }">
            <el-tag size="small" :type="statusMap[row.status]?.type || 'info'">
              {{ statusMap[row.status]?.label || row.status }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column label="生成时间" width="165">
          <template #default="{ row }">{{ formatDateTime(row.createdAt) }}</template>
        </el-table-column>
        <el-table-column label="操作" width="220" fixed="right">
          <template #default="{ row }">
            <el-button v-if="row.confirmUrl" link type="primary" :icon="Link" @click="router.push(row.confirmUrl)">
              前往单据
            </el-button>
            <el-button
              v-if="row.status === 'pending'"
              v-perm="'bill:ai_draft:confirm'"
              link
              type="success"
              :icon="Check"
              @click="handleConfirm(row)"
            >
              人工确认
            </el-button>
            <el-button
              v-if="row.status === 'pending'"
              v-perm="'bill:ai_draft:confirm'"
              link
              type="danger"
              :icon="Delete"
              @click="handleVoid(row)"
            >
              作废
            </el-button>
          </template>
        </el-table-column>
      </el-table>

      <div class="flex justify-end mt-3">
        <el-pagination
          v-model:current-page="query.page"
          v-model:page-size="query.pageSize"
          :total="total"
          layout="total, prev, pager, next"
          size="small"
          @current-change="load"
        />
      </div>
    </el-card>
  </div>
</template>
