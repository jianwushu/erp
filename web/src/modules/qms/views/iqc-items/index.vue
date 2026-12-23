<template>
  <div class="qms-iqc-items-page">
    <el-card shadow="never">
      <el-form inline class="search-form" @submit.prevent="search">
        <el-form-item label="物料编码 (IPN)">
          <el-input v-model="query.itemCode" placeholder="输入物料编码查询" clearable @keyup.enter="search" />
        </el-form-item>
        <el-form-item>
          <el-button type="primary" @click="search">查询</el-button>
          <el-button @click="resetQuery">重置</el-button>
        </el-form-item>
      </el-form>

      <div class="toolbar-row mb-12">
        <div class="toolbar-left">
          <el-button v-perm="'qms:iqc_template:save'" type="primary" @click="openCreate">新增物料检验项</el-button>
          <el-button v-perm="'qms:iqc_template:import'" type="success" plain @click="importOpen = true">Excel 导入</el-button>
          <el-button v-perm="'qms:iqc_template:import'" @click="downloadIqcTemplateFile">下载导入模板</el-button>
        </div>
      </div>

      <el-table v-loading="loading" :data="templates" border stripe row-key="itemCode">
        <el-table-column type="expand">
          <template #default="{ row }">
            <el-table :data="row.items" border size="small" class="item-preview">
              <el-table-column type="index" label="顺序" width="70" />
              <el-table-column prop="category" label="类别" width="110" />
              <el-table-column prop="itemName" label="检验项目" min-width="150" />
              <el-table-column prop="standard" label="检验要求（尺寸实测，mm）" min-width="240" />
              <el-table-column prop="lowerLimit" label="下限" min-width="95" />
              <el-table-column prop="upperLimit" label="上限" min-width="95" />
              <el-table-column prop="fixedValue" label="固定值" min-width="95" />
              <el-table-column prop="method" label="检验方法" min-width="140" />
              <el-table-column prop="tool" label="工具" min-width="120" />
              <el-table-column prop="suggestedSampleSize" label="建议抽样数目" min-width="130" />
            </el-table>
          </template>
        </el-table-column>
        <el-table-column prop="itemCode" label="物料编码 (IPN)" min-width="180" show-overflow-tooltip />
        <el-table-column prop="itemName" label="物料名称" min-width="180" show-overflow-tooltip />
        <el-table-column label="检验项数" width="100" align="center">
          <template #default="{ row }">{{ row.items.length }}</template>
        </el-table-column>
        <el-table-column prop="updateEmp" label="更新人" width="130" />
        <el-table-column label="更新时间" width="180">
          <template #default="{ row }">{{ formatDateTime(row.updatedAt) }}</template>
        </el-table-column>
        <el-table-column label="操作" width="150" fixed="right" align="center">
          <template #default="{ row }">
            <el-button v-perm="'qms:iqc_template:save'" link type="primary" @click="openEdit(row)">维护</el-button>
            <el-button v-perm="'qms:iqc_template:remove'" link type="danger" @click="removeTemplate(row)">删除</el-button>
          </template>
        </el-table-column>
      </el-table>

      <div class="pagination-bar">
        <el-pagination
          v-model:current-page="page.page"
          v-model:page-size="page.pageSize"
          :page-sizes="[10, 20, 50, 100]"
          :total="total"
          layout="total, sizes, prev, pager, next"
          @current-change="loadTemplates"
          @size-change="search"
        />
      </div>
    </el-card>

    <!-- Excel 导入弹窗 -->
    <el-dialog v-model="importOpen" title="导入 IQC 检验项" width="520px" destroy-on-close>
      <el-alert
        type="info"
        :closable="false"
        class="mb-12"
        title="每行填写一个检验项，同一物料编码（IPN）可填写多行，按表格行顺序保存。类别填写来料、外观、尺寸或功能。勾选更新将整组替换已有配置。"
      />
      <el-form label-width="100px">
        <el-form-item label="选择文件">
          <input ref="importFileInput" type="file" accept=".xlsx" @change="onImportFileChange" />
        </el-form-item>
        <el-form-item label="覆盖策略">
          <el-checkbox v-model="importUpdateSupport">更新已有物料编码（IPN）的整组检验项</el-checkbox>
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="downloadIqcTemplateFile">下载导入模板</el-button>
        <el-button @click="importOpen = false">取消</el-button>
        <el-button type="primary" :loading="importing" @click="submitImport">开始导入</el-button>
      </template>
    </el-dialog>

    <!-- 新增/维护检验项弹窗 -->
    <el-dialog
      v-model="visible"
      :title="editing ? '维护 IQC 检验项' : '新增物料 IQC 检验项'"
      width="min(1400px, 95vw)"
      destroy-on-close
      :close-on-click-modal="false"
    >
      <el-form label-width="115px" @submit.prevent>
        <el-form-item label="物料编码 (IPN)" required>
          <el-select
            v-if="!editing"
            v-model="form.itemCode"
            placeholder="选择或输入基础资料中已有的物料编码"
            filterable
            allow-create
            default-first-option
            style="width: 360px"
            @change="onSelectItemCode"
          >
            <el-option v-for="it in itemOptions" :key="it.id" :label="`${it.itemCode} - ${it.itemName}`" :value="it.itemCode" />
          </el-select>
          <el-input v-else v-model="form.itemCode" disabled style="width: 360px" />
        </el-form-item>
        <el-form-item v-if="form.itemName" label="物料名称">{{ form.itemName }}</el-form-item>
      </el-form>

      <div class="toolbar-row mb-8">
        <span style="font-weight: 600">检验项明细</span>
        <el-button type="primary" plain @click="addItem">新增检验项</el-button>
      </div>

      <el-table :data="pagedFormItems" border>
        <el-table-column type="index" label="顺序" width="65" :index="formItemIndex" />
        <el-table-column label="类别" width="125">
          <template #default="{ row }">
            <el-select v-model="row.category" placeholder="选择类别" clearable>
              <el-option v-for="category in categories" :key="category" :label="category" :value="category" />
            </el-select>
          </template>
        </el-table-column>
        <el-table-column label="检验项目" min-width="150">
          <template #default="{ row }"><el-input v-model="row.itemName" placeholder="如外观、尺寸" /></template>
        </el-table-column>
        <el-table-column label="检验要求（尺寸实测，mm）" min-width="230">
          <template #default="{ row }">
            <el-input v-model="row.standard" type="textarea" :autosize="{ minRows: 1, maxRows: 4 }" placeholder="输入规格要求或判定标准" />
          </template>
        </el-table-column>
        <el-table-column label="下限" min-width="105">
          <template #default="{ row }"><el-input v-model="row.lowerLimit" placeholder="如 9.5" /></template>
        </el-table-column>
        <el-table-column label="上限" min-width="105">
          <template #default="{ row }"><el-input v-model="row.upperLimit" placeholder="如 10.5" /></template>
        </el-table-column>
        <el-table-column label="固定值" min-width="105">
          <template #default="{ row }"><el-input v-model="row.fixedValue" placeholder="如 10" /></template>
        </el-table-column>
        <el-table-column label="检验方法" min-width="140">
          <template #default="{ row }"><el-input v-model="row.method" /></template>
        </el-table-column>
        <el-table-column label="工具" min-width="120">
          <template #default="{ row }"><el-input v-model="row.tool" /></template>
        </el-table-column>
        <el-table-column label="建议抽样数目" min-width="140">
          <template #default="{ row }"><el-input v-model="row.suggestedSampleSize" placeholder="数量或抽样说明" /></template>
        </el-table-column>
        <el-table-column label="操作" width="165" align="center">
          <template #default="{ row }">
            <el-button link type="primary" :disabled="form.items.indexOf(row) === 0" @click="moveItem(row, -1)">上移</el-button>
            <el-button link type="primary" :disabled="form.items.indexOf(row) === form.items.length - 1" @click="moveItem(row, 1)">下移</el-button>
            <el-button link type="danger" @click="removeFormItem(row)">删除</el-button>
          </template>
        </el-table-column>
      </el-table>

      <div class="pagination-bar">
        <el-pagination
          v-model:current-page="itemsPage.page"
          v-model:page-size="itemsPage.pageSize"
          :page-sizes="[10, 20, 50, 100]"
          :total="form.items.length"
          layout="total, sizes, prev, pager, next"
          @size-change="itemsPage.page = 1"
        />
      </div>

      <template #footer>
        <el-button @click="visible = false">取消</el-button>
        <el-button type="primary" :loading="saving" @click="save">保存</el-button>
      </template>
    </el-dialog>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import {
  deleteIqcTemplate,
  downloadIqcTemplateFile,
  getIqcOptions,
  getIqcTemplateByCode,
  importIqcTemplates,
  listIqcTemplates,
  saveIqcTemplate,
  type IqcInspectionTemplate,
  type IqcItemOption,
} from '../../api/iqc'

const categories = ['来料', '外观', '尺寸', '功能']
const query = reactive({ itemCode: '' })
const page = reactive({ page: 1, pageSize: 10 })
const templates = ref<IqcInspectionTemplate[]>([])
const itemOptions = ref<IqcItemOption[]>([])
const total = ref(0)
const loading = ref(false)
const saving = ref(false)
const visible = ref(false)
const editing = ref(false)

// Import dialog
const importOpen = ref(false)
const importing = ref(false)
const importUpdateSupport = ref(true)
const importFile = ref<File | null>(null)
const importFileInput = ref<HTMLInputElement | null>(null)

const form = reactive<IqcInspectionTemplate>({ itemCode: '', itemName: '', items: [] })
const itemsPage = reactive({ page: 1, pageSize: 10 })
const pagedFormItems = computed(() => {
  const start = (itemsPage.page - 1) * itemsPage.pageSize
  return form.items.slice(start, start + itemsPage.pageSize)
})

function formatDateTime(v?: string) {
  if (!v) return '-'
  const d = new Date(v)
  if (Number.isNaN(d.getTime())) return v
  return d.toLocaleString('zh-CN', { hour12: false })
}

async function loadTemplates() {
  loading.value = true
  try {
    const res = await listIqcTemplates({ ...query, ...page })
    templates.value = res.list || []
    total.value = res.total || 0
  } finally {
    loading.value = false
  }
}

async function loadItemOptions() {
  try {
    const res = await getIqcOptions()
    itemOptions.value = res.items || []
  } catch {
    // 忽略
  }
}

function search() {
  page.page = 1
  loadTemplates()
}

function resetQuery() {
  query.itemCode = ''
  search()
}

function onSelectItemCode(code: string) {
  const found = itemOptions.value.find((i) => i.itemCode === code)
  form.itemName = found?.itemName || ''
}

function addItem() {
  form.items.push({
    category: '来料',
    itemName: '',
    standard: '',
    lowerLimit: '',
    upperLimit: '',
    fixedValue: '',
    method: '',
    tool: '',
    suggestedSampleSize: '',
    severity: 'MAJOR',
  })
  itemsPage.page = Math.ceil(form.items.length / itemsPage.pageSize)
}

function formItemIndex(index: number) {
  return (itemsPage.page - 1) * itemsPage.pageSize + index + 1
}

function moveItem(item: IqcInspectionTemplate['items'][number], offset: number) {
  const index = form.items.indexOf(item)
  const target = index + offset
  if (index < 0 || target < 0 || target >= form.items.length) return
  form.items.splice(index, 1)
  form.items.splice(target, 0, item)
}

function removeFormItem(item: IqcInspectionTemplate['items'][number]) {
  const index = form.items.indexOf(item)
  if (index >= 0) form.items.splice(index, 1)
  const maxPage = Math.max(1, Math.ceil(form.items.length / itemsPage.pageSize))
  if (itemsPage.page > maxPage) itemsPage.page = maxPage
}

function openCreate() {
  editing.value = false
  Object.assign(form, { itemCode: '', itemName: '', items: [] })
  addItem()
  visible.value = true
}

function openEdit(row: IqcInspectionTemplate) {
  editing.value = true
  itemsPage.page = 1
  Object.assign(form, {
    itemCode: row.itemCode,
    itemName: row.itemName || '',
    items: row.items.map((item) => ({ ...item })),
  })
  visible.value = true
}

async function save() {
  form.itemCode = form.itemCode.trim()
  if (!form.itemCode || !form.items.length) {
    ElMessage.warning('请输入物料编码（IPN）并至少维护一个检验项')
    return
  }
  const names = new Set<string>()
  for (const item of form.items) {
    item.itemName = item.itemName.trim()
    item.standard = item.standard.trim()
    if (!item.itemName || !item.standard) {
      ElMessage.warning('请填写每行的检验项目和检验要求')
      return
    }
    const key = `${item.category || ''}\u0000${item.itemName}`
    if (names.has(key)) {
      ElMessage.warning(`检验项目重复，请检查 ${item.itemName}`)
      return
    }
    names.add(key)
  }
  saving.value = true
  try {
    if (!editing.value) {
      const existing = await getIqcTemplateByCode(form.itemCode)
      if (existing) {
        ElMessage.warning('该物料编码已有检验项，已载入现有配置，请编辑后保存')
        openEdit(existing)
        return
      }
    }
    await saveIqcTemplate({
      itemCode: form.itemCode,
      items: form.items.map((item) => ({ ...item })),
    })
    ElMessage.success('检验项已保存')
    visible.value = false
    await loadTemplates()
  } finally {
    saving.value = false
  }
}

async function removeTemplate(row: IqcInspectionTemplate) {
  try {
    await ElMessageBox.confirm(`确定删除物料 ${row.itemCode} 的全部 IQC 检验项配置吗？`, '删除确认', { type: 'warning' })
  } catch {
    return
  }
  await deleteIqcTemplate(row.itemCode)
  ElMessage.success('已删除')
  if (templates.value.length === 1 && page.page > 1) page.page--
  await loadTemplates()
}

function onImportFileChange(e: Event) {
  const input = e.target as HTMLInputElement
  importFile.value = input.files?.[0] || null
}

async function submitImport() {
  if (!importFile.value) {
    ElMessage.warning('请先选择 .xlsx 文件')
    return
  }
  importing.value = true
  try {
    const res = await importIqcTemplates(importFile.value, importUpdateSupport.value)
    ElMessage.success(res?.message || '导入成功')
    importOpen.value = false
    importFile.value = null
    if (importFileInput.value) importFileInput.value.value = ''
    search()
  } finally {
    importing.value = false
  }
}

onMounted(async () => {
  await Promise.all([loadItemOptions(), loadTemplates()])
})
</script>

<style scoped>
.qms-iqc-items-page {
  padding: 4px;
}
.mb-8 {
  margin-bottom: 8px;
}
.mb-12 {
  margin-bottom: 12px;
}
.toolbar-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
}
.toolbar-left {
  display: flex;
  align-items: center;
  gap: 8px;
}
.pagination-bar {
  display: flex;
  justify-content: flex-end;
  margin-top: 12px;
}
.item-preview {
  margin: 12px 24px;
  width: calc(100% - 48px);
}
</style>
