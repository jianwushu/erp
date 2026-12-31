<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import { useTable } from '@/kernel/composables/useTable'
import { DictTag } from '@/kernel'
import { ListPageLayout } from '@/kit'
import {
  copyPrintTemplate,
  createPrintTemplate,
  deletePrintTemplate,
  exportPrintTemplate,
  importPrintTemplate,
  listPrintBizTypes,
  listPrintTemplates,
  setDefaultPrintTemplate,
  updatePrintTemplate,
  type PrintBizMeta,
  type PrintTemplateItem,
  type TemplateType,
} from '@/modules/print/api'
import { buildPresetSchema } from '@/modules/print/engine/presets'
import { ensurePrintRegistryLoaded } from '@/modules/print/composables/usePrintRegistry'

const route = useRoute()
const router = useRouter()
const bizTypes = ref<PrintBizMeta[]>([])
const importInputRef = ref<HTMLInputElement | null>(null)

const MODULE_LABELS: Record<string, string> = {
  pur: '采购管理',
  sal: '销售管理',
  inv: '库存管理',
  mfg: '生产管理',
  mdm: '主数据 / 标签',
}

const MODULE_ORDER = ['pur', 'sal', 'inv', 'mfg', 'mdm']

const groupedBizTypes = computed(() => {
  const groups = new Map<string, PrintBizMeta[]>()
  for (const item of bizTypes.value) {
    const mod = item.module || 'other'
    if (!groups.has(mod)) groups.set(mod, [])
    groups.get(mod)!.push(item)
  }
  const keys = Array.from(groups.keys()).sort((a, b) => {
    const ia = MODULE_ORDER.indexOf(a)
    const ib = MODULE_ORDER.indexOf(b)
    if (ia !== -1 && ib !== -1) return ia - ib
    if (ia !== -1) return -1
    if (ib !== -1) return 1
    return a.localeCompare(b)
  })
  return keys.map((mod) => ({
    module: mod,
    label: MODULE_LABELS[mod] || mod,
    items: groups.get(mod) || [],
  }))
})

const { query, list, total, loading, load, search, reset } = useTable<PrintTemplateItem>(
  (params) => listPrintTemplates(params),
  {
    keyword: '',
    bizType: '',
    templateType: '',
    status: undefined as number | undefined,
  },
)

const dialogVisible = ref(false)
const dialogMode = ref<'create' | 'edit'>('create')
const saving = ref(false)
const editingId = ref('')
const editingVersion = ref(1)

const form = reactive({
  code: '',
  name: '',
  bizType: '',
  templateType: 'doc' as TemplateType,
  paperWidthMm: 210,
  paperHeightMm: 297,
  orientation: 'portrait' as 'portrait' | 'landscape',
  isDefault: false,
  status: 1,
  remark: '',
})

const copyVisible = ref(false)
const copySrcId = ref('')
const copyForm = reactive({ code: '', name: '' })

function onTemplateTypeChange(t: TemplateType) {
  if (t === 'label') {
    form.paperWidthMm = 60
    form.paperHeightMm = 40
  } else if (t === 'overlay') {
    form.paperWidthMm = 241
    form.paperHeightMm = 140
  } else {
    form.paperWidthMm = 210
    form.paperHeightMm = 297
  }
}

function openCreate() {
  dialogMode.value = 'create'
  editingId.value = ''
  form.code = ''
  form.name = ''
  const preferred =
    (query.bizType && bizTypes.value.find((b) => b.bizType === query.bizType)) ||
    bizTypes.value[0]
  form.bizType = preferred?.bizType || ''
  const defaultType = (preferred?.supportedTypes?.[0] || 'doc') as TemplateType
  form.templateType = defaultType
  onTemplateTypeChange(defaultType)
  form.orientation = 'portrait'
  form.isDefault = false
  form.status = 1
  form.remark = ''
  dialogVisible.value = true
}

function openEdit(row: PrintTemplateItem) {
  dialogMode.value = 'edit'
  editingId.value = row.id
  editingVersion.value = row.version
  form.code = row.code
  form.name = row.name
  form.bizType = row.bizType
  form.templateType = row.templateType
  form.paperWidthMm = Number(row.paperWidthMm)
  form.paperHeightMm = Number(row.paperHeightMm)
  form.orientation = row.orientation
  form.isDefault = row.isDefault
  form.status = row.status
  form.remark = row.remark || ''
  dialogVisible.value = true
}

async function submitForm() {
  if (!form.code.trim() || !form.name.trim() || !form.bizType) {
    ElMessage.warning('请填写模板编码、名称和业务类型')
    return
  }
  saving.value = true
  try {
    if (dialogMode.value === 'create') {
      const biz = bizTypes.value.find((b) => b.bizType === form.bizType)
      const schemaJson = buildPresetSchema(biz, form.templateType, form.paperWidthMm, form.paperHeightMm)
      const created = await createPrintTemplate({
        code: form.code.trim(),
        name: form.name.trim(),
        bizType: form.bizType,
        templateType: form.templateType,
        paperWidthMm: form.paperWidthMm,
        paperHeightMm: form.paperHeightMm,
        orientation: form.orientation,
        isDefault: form.isDefault,
        status: form.status,
        remark: form.remark.trim(),
        schemaJson,
      })
      ElMessage.success('模板创建成功，可点击「设计」进入可视化画布')
      dialogVisible.value = false
      void ensurePrintRegistryLoaded(true)
      load()
      // 询问是否立即进入设计器
      ElMessageBox.confirm('模板已创建并生成初始布局，是否立即打开可视化设计器？', '提示', {
        confirmButtonText: '立即设计',
        cancelButtonText: '稍后再说',
        type: 'info',
      })
        .then(() => openDesigner(created.id))
        .catch(() => {})
    } else {
      await updatePrintTemplate(editingId.value, {
        name: form.name.trim(),
        templateType: form.templateType,
        paperWidthMm: form.paperWidthMm,
        paperHeightMm: form.paperHeightMm,
        orientation: form.orientation,
        status: form.status,
        version: editingVersion.value,
        remark: form.remark.trim(),
      })
      ElMessage.success('保存成功')
      dialogVisible.value = false
      void ensurePrintRegistryLoaded(true)
      load()
    }
  } finally {
    saving.value = false
  }
}

function openDesigner(id: string) {
  router.push({ path: '/print/templates/design', query: { id } })
}

function openCopy(row: PrintTemplateItem) {
  copySrcId.value = row.id
  copyForm.code = `${row.code}_copy`
  copyForm.name = `${row.name}（副本）`
  copyVisible.value = true
}

async function submitCopy() {
  if (!copyForm.code.trim() || !copyForm.name.trim()) {
    ElMessage.warning('请输入新模板编码和名称')
    return
  }
  await copyPrintTemplate(copySrcId.value, {
    code: copyForm.code.trim(),
    name: copyForm.name.trim(),
  })
  ElMessage.success('复制成功')
  copyVisible.value = false
  void ensurePrintRegistryLoaded(true)
  load()
}

async function handleSetDefault(row: PrintTemplateItem) {
  await setDefaultPrintTemplate(row.id)
  ElMessage.success(`已将「${row.name}」设为默认模板`)
  load()
}

async function handleDelete(row: PrintTemplateItem) {
  await ElMessageBox.confirm(`确认删除打印模板「${row.name}」吗？`, '删除确认', { type: 'warning' })
  await deletePrintTemplate(row.id)
  ElMessage.success('已删除')
  void ensurePrintRegistryLoaded(true)
  load()
}

async function handleExport(row: PrintTemplateItem) {
  const data = await exportPrintTemplate(row.id)
  const blob = new Blob([JSON.stringify(data, null, 2)], { type: 'application/json;charset=utf-8' })
  const url = URL.createObjectURL(blob)
  const a = document.createElement('a')
  a.href = url
  a.download = `print-template-${row.code}.json`
  a.click()
  URL.revokeObjectURL(url)
}

function triggerImport() {
  importInputRef.value?.click()
}

async function onImportFileChange(e: Event) {
  const input = e.target as HTMLInputElement
  const file = input.files?.[0]
  input.value = ''
  if (!file) return
  try {
    const text = await file.text()
    const payload = JSON.parse(text)
    await importPrintTemplate(payload)
    ElMessage.success('模板导入成功')
    void ensurePrintRegistryLoaded(true)
    load()
  } catch (err: any) {
    ElMessage.error(err?.message || '模板 JSON 解析或导入失败')
  }
}

onMounted(async () => {
  if (typeof route.query.bizType === 'string' && route.query.bizType.trim()) {
    query.bizType = route.query.bizType.trim()
  }
  try {
    bizTypes.value = await listPrintBizTypes()
  } catch {
    bizTypes.value = []
  }
  load()
})
</script>

<template>
  <ListPageLayout
    v-model:page="query.page"
    v-model:page-size="query.pageSize"
    :total="total"
    @page-change="load"
  >
    <template #search>
      <el-form :inline="true" :model="query" @submit.prevent="search">
        <el-form-item label="关键词">
          <el-input v-model="query.keyword" clearable placeholder="编码 / 名称" style="width: 170px" />
        </el-form-item>
        <el-form-item label="业务类型">
          <el-select v-model="query.bizType" clearable filterable placeholder="全部业务" style="width: 190px">
            <el-option-group v-for="grp in groupedBizTypes" :key="grp.module" :label="grp.label">
              <el-option v-for="b in grp.items" :key="b.bizType" :label="b.name" :value="b.bizType" />
            </el-option-group>
          </el-select>
        </el-form-item>
        <el-form-item label="模板类型">
          <el-select v-model="query.templateType" clearable placeholder="全部类型" style="width: 130px">
            <el-option label="普通单据" value="doc" />
            <el-option label="套打模板" value="overlay" />
            <el-option label="热敏标签" value="label" />
          </el-select>
        </el-form-item>
        <el-form-item>
          <el-button type="primary" @click="search">查询</el-button>
          <el-button @click="reset">重置</el-button>
        </el-form-item>
      </el-form>
    </template>

    <template #toolbar>
      <el-button v-perm="'print:template:add'" type="primary" @click="openCreate">新增模板</el-button>
      <el-button v-perm="'print:template:io'" @click="triggerImport">导入模板 JSON</el-button>
      <input
        ref="importInputRef"
        type="file"
        accept="application/json,.json"
        class="hidden"
        @change="onImportFileChange"
      />
    </template>

    <el-table v-loading="loading" :data="list" border stripe height="100%">
      <el-table-column prop="code" label="模板编码" min-width="140" show-overflow-tooltip />
      <el-table-column prop="name" label="模板名称" min-width="180" show-overflow-tooltip>
        <template #default="{ row }">
          <span>{{ row.name }}</span>
          <el-tag v-if="row.isDefault" size="small" type="success" class="ml-1">默认</el-tag>
          <el-tag v-if="row.isSystem" size="small" type="info" class="ml-1">系统</el-tag>
        </template>
      </el-table-column>
      <el-table-column prop="bizName" label="业务类型" min-width="120">
        <template #default="{ row }">{{ row.bizName || row.bizType }}</template>
      </el-table-column>
      <el-table-column prop="templateType" label="模板类型" width="110" align="center">
        <template #default="{ row }">
          <DictTag code="print_template_type" :value="row.templateType" />
        </template>
      </el-table-column>
      <el-table-column label="纸张尺寸(mm)" width="135" align="center">
        <template #default="{ row }">
          {{ row.paperWidthMm }} × {{ row.paperHeightMm }}
        </template>
      </el-table-column>
      <el-table-column label="偏移校准(mm)" width="120" align="center">
        <template #default="{ row }">
          X:{{ row.offsetXMm }} / Y:{{ row.offsetYMm }}
        </template>
      </el-table-column>
      <el-table-column prop="status" label="状态" width="80" align="center">
        <template #default="{ row }">
          <el-tag :type="row.status === 1 ? 'success' : 'info'" size="small">
            {{ row.status === 1 ? '启用' : '停用' }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column prop="version" label="版本" width="70" align="center">
        <template #default="{ row }">v{{ row.version }}</template>
      </el-table-column>
      <el-table-column prop="updatedAt" label="更新时间" width="170" />
      <el-table-column label="操作" width="290" fixed="right">
        <template #default="{ row }">
          <el-button v-perm="'print:template:edit'" link type="primary" @click="openDesigner(row.id)">
            可视化设计
          </el-button>
          <el-button v-perm="'print:template:edit'" link type="primary" @click="openEdit(row)">
            属性
          </el-button>
          <el-button
            v-if="!row.isDefault"
            v-perm="'print:template:edit'"
            link
            type="success"
            @click="handleSetDefault(row)"
          >
            设默认
          </el-button>
          <el-button v-perm="'print:template:add'" link @click="openCopy(row)">复制</el-button>
          <el-button v-perm="'print:template:io'" link @click="handleExport(row)">导出</el-button>
          <el-button
            v-if="!row.isSystem"
            v-perm="'print:template:remove'"
            link
            type="danger"
            @click="handleDelete(row)"
          >
            删除
          </el-button>
        </template>
      </el-table-column>
    </el-table>

    <el-dialog
      v-model="dialogVisible"
      :title="dialogMode === 'create' ? '新增打印模板' : '编辑模板属性'"
      width="560px"
      destroy-on-close
    >
      <el-form label-width="105px">
        <el-form-item label="模板编码" required>
          <el-input v-model="form.code" :disabled="dialogMode === 'edit'" placeholder="如 pur_order_a4" />
        </el-form-item>
        <el-form-item label="模板名称" required>
          <el-input v-model="form.name" placeholder="如 采购订单标准 A4" />
        </el-form-item>
        <el-form-item label="业务类型" required>
          <el-select v-model="form.bizType" :disabled="dialogMode === 'edit'" filterable placeholder="请选择业务类型" style="width: 100%">
            <el-option-group v-for="grp in groupedBizTypes" :key="grp.module" :label="grp.label">
              <el-option v-for="b in grp.items" :key="b.bizType" :label="`${b.name} (${b.bizType})`" :value="b.bizType" />
            </el-option-group>
          </el-select>
        </el-form-item>
        <el-form-item label="模板类型" required>
          <el-radio-group v-model="form.templateType" @change="onTemplateTypeChange as any">
            <el-radio-button value="doc">普通单据</el-radio-button>
            <el-radio-button value="overlay">套打模板</el-radio-button>
            <el-radio-button value="label">热敏标签</el-radio-button>
          </el-radio-group>
        </el-form-item>
        <el-form-item label="纸张尺寸(mm)">
          <div class="flex items-center gap-2">
            <el-input-number v-model="form.paperWidthMm" :min="10" :max="1000" :precision="1" />
            <span>×</span>
            <el-input-number v-model="form.paperHeightMm" :min="10" :max="1000" :precision="1" />
          </div>
        </el-form-item>
        <el-form-item label="方向">
          <el-radio-group v-model="form.orientation">
            <el-radio value="portrait">纵向</el-radio>
            <el-radio value="landscape">横向</el-radio>
          </el-radio-group>
        </el-form-item>
        <el-form-item v-if="dialogMode === 'create'" label="设为默认">
          <el-switch v-model="form.isDefault" />
        </el-form-item>
        <el-form-item label="状态">
          <el-radio-group v-model="form.status">
            <el-radio :value="1">启用</el-radio>
            <el-radio :value="0">停用</el-radio>
          </el-radio-group>
        </el-form-item>
        <el-form-item label="备注">
          <el-input v-model="form.remark" type="textarea" :rows="2" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="dialogVisible = false">取消</el-button>
        <el-button type="primary" :loading="saving" @click="submitForm">确定</el-button>
      </template>
    </el-dialog>

    <el-dialog v-model="copyVisible" title="复制打印模板" width="440px" destroy-on-close>
      <el-form label-width="90px">
        <el-form-item label="新编码" required>
          <el-input v-model="copyForm.code" />
        </el-form-item>
        <el-form-item label="新名称" required>
          <el-input v-model="copyForm.name" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="copyVisible = false">取消</el-button>
        <el-button type="primary" @click="submitCopy">确定复制</el-button>
      </template>
    </el-dialog>
  </ListPageLayout>
</template>
