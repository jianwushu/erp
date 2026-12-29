<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import { Delete, Download, EditPen, MagicStick, Plus, Search } from '@element-plus/icons-vue'
import {
  createDefinition,
  deleteDefinition,
  exportDefinition,
  getExtensions,
  listDefinitions,
  setDefinitionStatus,
  type BizObjectOption,
  type WfDefinition,
} from '@/modules/workflow/api'
import AiJsonImportDialog from '@/modules/workflow/components/AiJsonImportDialog.vue'

const router = useRouter()
const loading = ref(false)
const keyword = ref('')
const page = ref(1)
const pageSize = ref(20)
const total = ref(0)
const list = ref<WfDefinition[]>([])
const bizObjects = ref<BizObjectOption[]>([])

const createVisible = ref(false)
const importVisible = ref(false)
const creating = ref(false)
const createForm = ref({
  code: '',
  name: '',
  bizType: '',
  category: 'general',
  description: '',
})

async function load() {
  loading.value = true
  try {
    const res = await listDefinitions({
      page: page.value,
      pageSize: pageSize.value,
      keyword: keyword.value.trim() || undefined,
    })
    list.value = res.list || []
    total.value = res.total || 0
  } finally {
    loading.value = false
  }
}

async function loadBizObjects() {
  try {
    const ext = await getExtensions()
    bizObjects.value = ext.bizObjects || []
  } catch {
    // 忽略
  }
}

function openCreateDialog() {
  createVisible.value = true
  void loadBizObjects()
}

onMounted(async () => {
  await load()
  await loadBizObjects()
})

async function submitCreate() {
  if (!createForm.value.code.trim() || !createForm.value.name.trim()) {
    ElMessage.warning('请填写流程编码和名称')
    return
  }
  creating.value = true
  try {
    const def = await createDefinition({
      code: createForm.value.code.trim(),
      name: createForm.value.name.trim(),
      bizType: createForm.value.bizType,
      category: createForm.value.category,
      description: createForm.value.description.trim(),
    })
    createVisible.value = false
    createForm.value = { code: '', name: '', bizType: '', category: 'general', description: '' }
    ElMessage.success('已创建流程，正在打开设计器')
    router.push({ path: '/workflow/definitions/design', query: { id: def.id } })
  } finally {
    creating.value = false
  }
}

function openDesign(def: WfDefinition) {
  router.push({ path: '/workflow/definitions/design', query: { id: def.id } })
}

async function toggleStatus(def: WfDefinition, val: boolean) {
  await setDefinitionStatus(def.id, val ? 1 : 0)
  ElMessage.success(val ? '已启用' : '已停用')
  await load()
}

async function handleExport(def: WfDefinition) {
  const pkg = await exportDefinition(def.id)
  const blob = new Blob([JSON.stringify(pkg, null, 2)], { type: 'application/json' })
  const url = URL.createObjectURL(blob)
  const a = document.createElement('a')
  a.href = url
  a.download = `${def.code}.workflow.json`
  a.click()
  URL.revokeObjectURL(url)
}

async function handleDelete(def: WfDefinition) {
  await ElMessageBox.confirm(`确认删除流程「${def.name}」？`, '删除确认', { type: 'warning' })
  await deleteDefinition(def.id)
  ElMessage.success('已删除')
  await load()
}
</script>

<template>
  <div class="p-5">
    <div class="mb-4 flex flex-wrap items-center justify-between gap-3">
      <el-input
        v-model="keyword"
        placeholder="搜索流程编码或名称..."
        :prefix-icon="Search"
        clearable
        class="!w-64"
        @keyup.enter="load"
        @clear="load"
      />
      <div class="flex items-center gap-2">
        <el-button :icon="MagicStick" @click="importVisible = true">AI 规范 / JSON 导入</el-button>
        <el-button type="primary" :icon="Plus" @click="openCreateDialog">新建流程</el-button>
      </div>
    </div>

    <div class="rounded-xl border border-slate-200 bg-white p-4">
      <el-table v-loading="loading" :data="list" stripe>
        <el-table-column prop="name" label="流程名称" min-width="160" />
        <el-table-column prop="code" label="编码" width="160" />
        <el-table-column label="业务对象" width="130">
          <template #default="{ row }">
            <el-tag v-if="row.bizType" size="small" type="info" effect="plain">{{ row.bizType }}</el-tag>
            <span v-else class="text-xs text-slate-400">通用手工发起</span>
          </template>
        </el-table-column>
        <el-table-column label="已发布版本" width="110" align="center">
          <template #default="{ row }">
            <el-tag v-if="row.publishedVersion > 0" size="small" type="success">v{{ row.publishedVersion }}</el-tag>
            <el-tag v-else size="small" type="warning">未发布</el-tag>
          </template>
        </el-table-column>
        <el-table-column label="启用状态" width="100" align="center">
          <template #default="{ row }">
            <el-switch
              :model-value="row.status === 1"
              @change="(v: any) => toggleStatus(row, Boolean(v))"
            />
          </template>
        </el-table-column>
        <el-table-column label="更新时间" width="165">
          <template #default="{ row }">{{ row.updatedAt?.slice(0, 19).replace('T', ' ') }}</template>
        </el-table-column>
        <el-table-column label="操作" width="210" fixed="right">
          <template #default="{ row }">
            <el-button size="small" type="primary" link :icon="EditPen" @click="openDesign(row)">设计</el-button>
            <el-button size="small" link :icon="Download" @click="handleExport(row)">导出</el-button>
            <el-button size="small" type="danger" link :icon="Delete" @click="handleDelete(row)">删除</el-button>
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

    <!-- 新建流程弹窗 -->
    <el-dialog v-model="createVisible" title="新建审批流程" width="460px" destroy-on-close>
      <el-form label-position="top">
        <el-form-item label="流程名称" required>
          <el-input v-model="createForm.name" placeholder="如：员工请假申请 / 采购申请单" />
        </el-form-item>
        <el-form-item label="流程编码" required>
          <el-input v-model="createForm.code" placeholder="唯一英文编码，如 oa_leave_request" />
        </el-form-item>
        <el-form-item label="分类">
          <el-select v-model="createForm.category" class="w-full">
            <el-option label="通用" value="general" />
            <el-option label="人事" value="hr" />
            <el-option label="财务" value="finance" />
            <el-option label="采购" value="purchase" />
            <el-option label="其他" value="other" />
          </el-select>
        </el-form-item>
        <el-form-item v-if="bizObjects.length > 0" label="绑定业务对象（可选）">
          <el-select v-model="createForm.bizType" clearable placeholder="留空表示通用手工发起流程" class="w-full">
            <el-option v-for="b in bizObjects" :key="b.code" :label="`${b.name} (${b.code})`" :value="b.code" />
          </el-select>
        </el-form-item>
        <el-form-item label="说明">
          <el-input v-model="createForm.description" type="textarea" :rows="2" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="createVisible = false">取消</el-button>
        <el-button type="primary" :loading="creating" @click="submitCreate">创建并设计</el-button>
      </template>
    </el-dialog>

    <AiJsonImportDialog
      v-model="importVisible"
      @imported="(def) => { load(); openDesign(def) }"
    />
  </div>
</template>
