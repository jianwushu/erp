<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { Plus, Refresh, Search } from '@element-plus/icons-vue'
import { ListPageLayout, useColumnConfig, type ColumnDef } from '@/erp-kit'
import {
  createPaymentTerm,
  deletePaymentTerm,
  listPaymentTerms,
  unwrapList,
  updatePaymentTerm,
  type MdmPaymentTerm,
  type PaymentStage,
} from '../../api'

const loading = ref(false)
const keyword = ref('')
const rows = ref<MdmPaymentTerm[]>([])

const dialogVisible = ref(false)
const saving = ref(false)
const isEdit = ref(false)
const form = reactive({
  id: '',
  termCode: '',
  termName: '',
  creditDays: 30,
  stages: [] as PaymentStage[],
  remark: '',
})

const filtered = computed(() => {
  const kw = keyword.value.trim().toLowerCase()
  if (!kw) return rows.value
  return rows.value.filter(
    (r) => r.termCode.toLowerCase().includes(kw) || r.termName.toLowerCase().includes(kw),
  )
})

const stageRatioSum = computed(() =>
  form.stages.reduce((acc, s) => acc + (Number(s.ratio) || 0), 0),
)

async function load() {
  loading.value = true
  try {
    rows.value = unwrapList(await listPaymentTerms())
  } finally {
    loading.value = false
  }
}

function openCreate() {
  isEdit.value = false
  Object.assign(form, {
    id: '',
    termCode: '',
    termName: '',
    creditDays: 30,
    stages: [],
    remark: '',
  })
  dialogVisible.value = true
}

function openEdit(row: MdmPaymentTerm) {
  isEdit.value = true
  Object.assign(form, {
    id: row.id,
    termCode: row.termCode,
    termName: row.termName,
    creditDays: row.creditDays ?? 0,
    stages: (row.stages || []).map((s) => ({ ...s })),
    remark: row.remark || '',
  })
  dialogVisible.value = true
}

function addStage() {
  const remain = Math.max(0, 100 - stageRatioSum.value)
  form.stages.push({
    name: `第 ${form.stages.length + 1} 期`,
    ratio: remain,
    days: 0,
    remark: '',
  })
}

function removeStage(idx: number) {
  form.stages.splice(idx, 1)
}

async function save() {
  if (!form.termCode.trim() || !form.termName.trim()) {
    ElMessage.warning('请填写结算编码与名称')
    return
  }
  if (form.stages.length > 0 && Math.abs(stageRatioSum.value - 100) > 0.001) {
    ElMessage.warning(`分期比例合计须为 100%，当前为 ${stageRatioSum.value}%`)
    return
  }
  saving.value = true
  try {
    const payload = {
      termCode: form.termCode.trim(),
      termName: form.termName.trim(),
      creditDays: Number(form.creditDays) || 0,
      stages: form.stages.map((s) => ({
        name: s.name.trim(),
        ratio: String(Number(s.ratio) || 0),
        days: Number(s.days) || 0,
        remark: (s.remark || '').trim(),
      })),
      remark: form.remark.trim(),
    }
    if (isEdit.value) {
      await updatePaymentTerm(form.id, payload)
      ElMessage.success('结算条件已更新')
    } else {
      await createPaymentTerm(payload)
      ElMessage.success('结算条件已创建')
    }
    dialogVisible.value = false
    await load()
  } finally {
    saving.value = false
  }
}

async function handleDelete(row: MdmPaymentTerm) {
  await ElMessageBox.confirm(`确认删除结算条件「${row.termName}」？`, '删除确认', {
    type: 'warning',
  })
  await deletePaymentTerm(row.id)
  ElMessage.success('已删除')
  await load()
}

function formatStages(stages?: PaymentStage[]) {
  if (!stages?.length) return '一次性结算'
  return stages.map((s) => `${s.name} ${s.ratio}% (+${s.days}天)`).join(' / ')
}

const listColumnDefs: ColumnDef[] = [
  { key: 'termCode', label: '编码', locked: true },
  { key: 'termName', label: '名称' },
  { key: 'creditDays', label: '账期（天）' },
  { key: 'stages', label: '分期规则' },
  { key: 'remark', label: '备注' },
]

const {
  visibleKeys: listVisibleKeys,
  isVisible: isListColVisible,
  resetColumns: resetListColumns,
} = useColumnConfig('mdm.payment_term.list', listColumnDefs)

function resetSearch() {
  keyword.value = ''
}

onMounted(load)
</script>

<template>
  <ListPageLayout
    v-model:visible-keys="listVisibleKeys"
    :loading="loading"
    :columns="listColumnDefs"
    @refresh="load"
    @reset-columns="resetListColumns"
  >
    <template #search>
      <el-form :inline="true" @submit.prevent="load">
        <el-form-item label="关键词">
          <el-input
            v-model="keyword"
            placeholder="编码 / 名称"
            clearable
            style="width: 220px"
            @keyup.enter="load"
          />
        </el-form-item>
        <el-form-item>
          <el-button type="primary" :icon="Search" @click="load">查询</el-button>
          <el-button :icon="Refresh" @click="resetSearch">重置</el-button>
        </el-form-item>
      </el-form>
    </template>

    <template #toolbar>
      <el-button v-perm="'mdm:payment_term:add'" type="primary" :icon="Plus" @click="openCreate">
        新增结算条件
      </el-button>
    </template>

    <el-table v-loading="loading" :data="filtered" height="100%" border stripe>
      <el-table-column v-if="isListColVisible('termCode')" prop="termCode" label="编码" width="140" />
      <el-table-column
        v-if="isListColVisible('termName')"
        prop="termName"
        label="名称"
        min-width="180"
        show-overflow-tooltip
      />
      <el-table-column
        v-if="isListColVisible('creditDays')"
        prop="creditDays"
        label="账期（天）"
        width="110"
        align="center"
      />
      <el-table-column
        v-if="isListColVisible('stages')"
        label="分期规则"
        min-width="260"
        show-overflow-tooltip
      >
        <template #default="{ row }">
          <span class="text-xs text-gray-600">{{ formatStages(row.stages) }}</span>
        </template>
      </el-table-column>
      <el-table-column
        v-if="isListColVisible('remark')"
        prop="remark"
        label="备注"
        min-width="160"
        show-overflow-tooltip
      />
      <el-table-column label="操作" width="120" fixed="right">
        <template #default="{ row }">
          <div class="erp-row-actions">
            <el-button v-perm="'mdm:payment_term:edit'" link type="primary" @click="openEdit(row)">
              编辑
            </el-button>
            <el-button
              v-perm="'mdm:payment_term:remove'"
              link
              type="danger"
              @click="handleDelete(row)"
            >
              删除
            </el-button>
          </div>
        </template>
      </el-table-column>
    </el-table>

    <template #extra>
      <el-dialog
        v-model="dialogVisible"
        :title="isEdit ? '编辑结算条件' : '新增结算条件'"
        width="680px"
      >
      <el-form label-width="90px" size="small">
        <div class="grid grid-cols-2 gap-3">
          <el-form-item label="编码" required>
            <el-input v-model="form.termCode" :disabled="isEdit" placeholder="如 NET30 / 30-70" />
          </el-form-item>
          <el-form-item label="名称" required>
            <el-input v-model="form.termName" placeholder="如 月结30天 / 预付30%货到70%" />
          </el-form-item>
          <el-form-item label="账期天数">
            <el-input-number v-model="form.creditDays" :min="0" :max="3650" />
          </el-form-item>
          <el-form-item label="备注">
            <el-input v-model="form.remark" />
          </el-form-item>
        </div>

        <div class="mt-2">
          <div class="mb-2 flex items-center justify-between">
            <span class="text-xs font-medium text-gray-700">
              分期配置（可选，合计须为 100%，当前：{{ stageRatioSum }}%）
            </span>
            <el-button type="primary" link size="small" @click="addStage">+ 添加分期</el-button>
          </div>
          <el-table :data="form.stages" border size="small" empty-text="未配置分期（按账期一次性结算）">
            <el-table-column label="期次名称" min-width="130">
              <template #default="{ row }">
                <el-input v-model="row.name" size="small" placeholder="预付款/尾款" />
              </template>
            </el-table-column>
            <el-table-column label="比例 (%)" width="110">
              <template #default="{ row }">
                <el-input-number
                  v-model="row.ratio"
                  :min="0"
                  :max="100"
                  :precision="2"
                  :controls="false"
                  size="small"
                  style="width: 100%"
                />
              </template>
            </el-table-column>
            <el-table-column label="账期天数" width="110">
              <template #default="{ row }">
                <el-input-number
                  v-model="row.days"
                  :min="0"
                  :max="3650"
                  :controls="false"
                  size="small"
                  style="width: 100%"
                />
              </template>
            </el-table-column>
            <el-table-column label="备注" min-width="130">
              <template #default="{ row }">
                <el-input v-model="row.remark" size="small" placeholder="触发说明" />
              </template>
            </el-table-column>
            <el-table-column label="操作" width="70" align="center">
              <template #default="{ $index }">
                <el-button link type="danger" size="small" @click="removeStage($index)">删</el-button>
              </template>
            </el-table-column>
          </el-table>
        </div>
      </el-form>
      <template #footer>
        <el-button @click="dialogVisible = false">取消</el-button>
        <el-button type="primary" :loading="saving" @click="save">保存</el-button>
      </template>
      </el-dialog>
    </template>
  </ListPageLayout>
</template>
