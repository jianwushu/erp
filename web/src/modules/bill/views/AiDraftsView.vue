<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import { Search, Refresh, Check, Delete, Link } from '@element-plus/icons-vue'
import { hasPerm } from '@/kernel/directives/perm'
import { ListPageLayout, useActionColWidth, useColumnConfig, type ActionLabelInput } from '@/erp-kit'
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

const { columns, visibleKeys, isVisible, resetColumns } = useColumnConfig('bill.ai_drafts.list', [
  { key: 'billNo', label: '单据编号', locked: true },
  { key: 'billType', label: '单据类型' },
  { key: 'title', label: '草稿摘要' },
  { key: 'promptSummary', label: 'AI 对话意图' },
  { key: 'toolName', label: '调用工具' },
  { key: 'tokenName', label: 'PAT 令牌' },
  { key: 'status', label: '状态' },
  { key: 'createdAt', label: '生成时间' },
])

const actionColWidth = useActionColWidth(rows, (row) => {
  const labels: ActionLabelInput[] = []
  if (row.confirmUrl) labels.push({ label: '前往单据', iconWidth: 20 })
  if (row.status === 'pending' && hasPerm('bill:ai_draft:confirm')) {
    labels.push({ label: '人工确认', iconWidth: 20 }, { label: '作废', iconWidth: 20 })
  }
  return labels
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

function handleReset() {
  query.status = 'pending'
  query.billType = ''
  query.keyword = ''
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
  <ListPageLayout
    :loading="loading"
    :columns="columns"
    v-model:visible-keys="visibleKeys"
    v-model:page="query.page"
    v-model:page-size="query.pageSize"
    :total="total"
    @reset-columns="resetColumns"
    @refresh="load"
    @page-change="load"
  >
    <template #search>
      <el-form :inline="true" @submit.prevent="handleTabChange">
        <el-form-item label="单据类型">
          <el-select
            v-model="query.billType"
            placeholder="全部单据类型"
            clearable
            style="width: 150px"
            @change="handleTabChange"
          >
            <el-option v-for="(label, key) in billTypeLabels" :key="key" :label="label" :value="key" />
          </el-select>
        </el-form-item>
        <el-form-item label="关键词">
          <el-input
            v-model="query.keyword"
            placeholder="搜索单号/标题/意图摘要"
            clearable
            style="width: 240px"
            @clear="handleTabChange"
          />
        </el-form-item>
        <el-form-item>
          <el-button type="primary" :icon="Search" native-type="submit">查询</el-button>
          <el-button :icon="Refresh" @click="handleReset">重置</el-button>
        </el-form-item>
      </el-form>
    </template>

    <template #header>
      <el-alert
        type="warning"
        show-icon
        :closable="false"
        title="AI / MCP 安全护栏：外部 Agent 仅允许创建草稿单据，禁止直接提交审批或过账；必须由人工核对明细与右侧预估结果后在此确认放行。"
      />
    </template>

    <template #toolbar>
      <el-radio-group v-model="query.status" @change="handleTabChange">
        <el-radio-button value="pending">待人工确认</el-radio-button>
        <el-radio-button value="confirmed">已确认</el-radio-button>
        <el-radio-button value="voided">已作废</el-radio-button>
        <el-radio-button value="">全部</el-radio-button>
      </el-radio-group>
    </template>

    <el-table v-loading="loading" :data="rows" border stripe height="100%">
      <el-table-column prop="billNo" label="单据编号" min-width="175" show-overflow-tooltip />
      <el-table-column v-if="isVisible('billType')" label="单据类型" width="120">
        <template #default="{ row }">
          <el-tag size="small" effect="plain">{{ billTypeLabels[row.billType] || row.billType }}</el-tag>
        </template>
      </el-table-column>
      <el-table-column
        v-if="isVisible('title')"
        prop="title"
        label="草稿摘要"
        min-width="200"
        show-overflow-tooltip
      />
      <el-table-column
        v-if="isVisible('promptSummary')"
        prop="promptSummary"
        label="AI 对话意图"
        min-width="180"
        show-overflow-tooltip
      />
      <el-table-column
        v-if="isVisible('toolName')"
        prop="toolName"
        label="调用工具"
        min-width="180"
        show-overflow-tooltip
      >
        <template #default="{ row }">
          <code class="text-xs">{{ row.toolName }}</code>
        </template>
      </el-table-column>
      <el-table-column
        v-if="isVisible('tokenName')"
        prop="tokenName"
        label="PAT 令牌"
        width="120"
        show-overflow-tooltip
      />
      <el-table-column v-if="isVisible('status')" label="状态" width="110" align="center">
        <template #default="{ row }">
          <el-tag size="small" :type="statusMap[row.status]?.type || 'info'">
            {{ statusMap[row.status]?.label || row.status }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column v-if="isVisible('createdAt')" label="生成时间" width="165">
        <template #default="{ row }">{{ formatDateTime(row.createdAt) }}</template>
      </el-table-column>
      <el-table-column label="操作" :width="actionColWidth" fixed="right">
        <template #default="{ row }">
          <div class="erp-row-actions">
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
          </div>
        </template>
      </el-table-column>
    </el-table>
  </ListPageLayout>
</template>
