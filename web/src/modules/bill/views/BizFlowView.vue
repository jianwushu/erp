<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import {
  applyBizFlowTemplate,
  listBillTypes,
  listBizFlows,
  upsertBizFlow,
  type BillBizFlow,
  type BillTypeMeta,
  type BizAction,
} from '../api'

const loading = ref(false)
const rows = ref<BillBizFlow[]>([])
const billTypes = ref<BillTypeMeta[]>([])
const filterBillType = ref('')

const dialogVisible = ref(false)
const saving = ref(false)
const form = reactive<BillBizFlow>({
  billType: '',
  triggerEvent: 'on_approve',
  name: '',
  actions: [],
  enabled: true,
  remark: '',
  version: 0,
})

const actionTypeOptions = [
  { value: 'auto_push', label: '自动下推下游草稿 (auto_push)' },
  { value: 'auto_reserve', label: '自动锁库/预扣 (auto_reserve)' },
  { value: 'auto_draft_pr', label: '缺料自动建采购申请草稿 (auto_draft_pr)' },
  { value: 'notify', label: '发送业务通知 (notify)' },
  { value: 'emit_fin', label: '推送财务待生成队列 (emit_fin)' },
]

async function load() {
  loading.value = true
  try {
    rows.value = await listBizFlows(filterBillType.value || undefined)
  } finally {
    loading.value = false
  }
}

function openCreate() {
  Object.assign(form, {
    billType: '',
    triggerEvent: 'on_approve',
    name: '',
    actions: [{ type: 'notify', bestEffort: true, condition: '', ruleCode: '' }],
    enabled: true,
    remark: '',
    version: 0,
  })
  dialogVisible.value = true
}

function openEdit(row: BillBizFlow) {
  Object.assign(form, {
    ...row,
    actions: (row.actions || []).map((a) => ({ ...a })),
  })
  dialogVisible.value = true
}

function addAction() {
  form.actions.push({ type: 'notify', bestEffort: true, condition: '', ruleCode: '' } as BizAction)
}

function removeAction(idx: number) {
  form.actions.splice(idx, 1)
}

async function save() {
  saving.value = true
  try {
    await upsertBizFlow({
      billType: form.billType,
      triggerEvent: form.triggerEvent,
      name: form.name,
      actions: form.actions,
      enabled: form.enabled,
      remark: form.remark,
      version: form.version,
    })
    ElMessage.success('业务流程编排已保存')
    dialogVisible.value = false
    await load()
  } finally {
    saving.value = false
  }
}

async function applyTemplate(tpl: 'trade' | 'lean_mfg') {
  const label = tpl === 'trade' ? '标准贸易版' : '精益制造版'
  await ElMessageBox.confirm(`确认套用「${label}」预置业务流程模板？将更新对应单据的触发动作配置。`, '套用模板')
  await applyBizFlowTemplate(tpl)
  ElMessage.success(`已套用「${label}」模板`)
  await load()
}

onMounted(async () => {
  billTypes.value = await listBillTypes()
  await load()
})
</script>

<template>
  <div class="p-4">
    <el-card shadow="never">
      <div class="mb-4 flex flex-wrap items-center justify-between gap-3">
        <div class="flex items-center gap-2">
          <el-select v-model="filterBillType" clearable filterable placeholder="按单据类型筛选" style="width: 220px" @change="load">
            <el-option v-for="t in billTypes" :key="t.Code" :label="`${t.Name} (${t.Code})`" :value="t.Code" />
          </el-select>
          <el-button type="primary" @click="load">查询</el-button>
        </div>
        <div class="flex items-center gap-2">
          <el-button v-perm="'bill:biz_flow:edit'" @click="applyTemplate('trade')">套用标准贸易模板</el-button>
          <el-button v-perm="'bill:biz_flow:edit'" @click="applyTemplate('lean_mfg')">套用精益制造模板</el-button>
          <el-button v-perm="'bill:biz_flow:edit'" type="primary" @click="openCreate">新增流程编排</el-button>
        </div>
      </div>

      <el-table v-loading="loading" :data="rows" border stripe size="small">
        <el-table-column prop="billType" label="单据类型" width="160" />
        <el-table-column prop="triggerEvent" label="触发事件" width="130" />
        <el-table-column prop="name" label="编排名称" width="220" />
        <el-table-column label="动作流水线" min-width="280">
          <template #default="{ row }">
            <div class="flex flex-wrap gap-1">
              <el-tag v-for="(a, i) in row.actions || []" :key="i" size="small" type="primary">
                {{ i + 1 }}. {{ a.type }}<span v-if="a.ruleCode">({{ a.ruleCode }})</span>
              </el-tag>
            </div>
          </template>
        </el-table-column>
        <el-table-column label="状态" width="80" align="center">
          <template #default="{ row }">
            <el-tag :type="row.enabled ? 'success' : 'info'" size="small">
              {{ row.enabled ? '启用' : '停用' }}
            </el-tag>
          </template>
        </el-table-column>
        <el-table-column label="操作" width="90" fixed="right" align="center">
          <template #default="{ row }">
            <el-button v-perm="'bill:biz_flow:edit'" link type="primary" @click="openEdit(row)">
              编辑
            </el-button>
          </template>
        </el-table-column>
      </el-table>
    </el-card>

    <el-dialog v-model="dialogVisible" title="业务流程编排（审批流管人，业务流管单）" width="720px">
      <el-form :model="form" label-width="100px">
        <el-row :gutter="12">
          <el-col :span="12">
            <el-form-item label="单据类型">
              <el-select v-model="form.billType" filterable style="width: 100%">
                <el-option v-for="t in billTypes" :key="t.Code" :label="`${t.Name} (${t.Code})`" :value="t.Code" />
              </el-select>
            </el-form-item>
          </el-col>
          <el-col :span="12">
            <el-form-item label="触发事件">
              <el-select v-model="form.triggerEvent" style="width: 100%">
                <el-option label="审核通过 (on_approve)" value="on_approve" />
                <el-option label="反审核 (on_unaudit)" value="on_unaudit" />
                <el-option label="关闭 (on_close)" value="on_close" />
                <el-option label="缺料触发 (on_shortage)" value="on_shortage" />
              </el-select>
            </el-form-item>
          </el-col>
        </el-row>
        <el-form-item label="编排名称">
          <el-input v-model="form.name" />
        </el-form-item>
        <el-form-item label="启用">
          <el-switch v-model="form.enabled" />
        </el-form-item>
        <el-form-item label="动作列表">
          <div class="w-full space-y-2">
            <div
              v-for="(act, idx) in form.actions"
              :key="idx"
              class="flex items-center gap-2 rounded border border-gray-200 p-2"
            >
              <el-select v-model="act.type" style="width: 220px" size="small">
                <el-option v-for="o in actionTypeOptions" :key="o.value" :label="o.label" :value="o.value" />
              </el-select>
              <el-input v-model="act.ruleCode" placeholder="转换规则编码(可选)" size="small" style="width: 150px" />
              <el-input v-model="act.condition" placeholder="条件如 amount >= 10000" size="small" />
              <el-checkbox v-model="act.bestEffort" size="small">异步</el-checkbox>
              <el-button link type="danger" size="small" @click="removeAction(idx)">删除</el-button>
            </div>
            <el-button size="small" @click="addAction">+ 添加动作</el-button>
          </div>
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="dialogVisible = false">取消</el-button>
        <el-button type="primary" :loading="saving" @click="save">保存</el-button>
      </template>
    </el-dialog>
  </div>
</template>
