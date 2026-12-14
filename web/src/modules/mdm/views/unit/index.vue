<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { ImpExpDialog } from '@/erp-kit'
import { exportProvider } from '@/modules/impexp/api'
import {
  createUnit,
  deleteUnit,
  listUnits,
  unwrapList,
  updateUnit,
  type MdmUnit,
} from '../../api'

const loading = ref(false)
const keyword = ref('')
const rows = ref<MdmUnit[]>([])
const importVisible = ref(false)
const exporting = ref(false)

const dialogVisible = ref(false)
const saving = ref(false)
const isEdit = ref(false)
const form = reactive({
  id: '',
  unitCode: '',
  unitName: '',
  precision: 2,
  remark: '',
})

const filtered = computed(() => {
  const kw = keyword.value.trim().toLowerCase()
  if (!kw) return rows.value
  return rows.value.filter(
    (r) =>
      r.unitCode.toLowerCase().includes(kw) || r.unitName.toLowerCase().includes(kw),
  )
})

async function load() {
  loading.value = true
  try {
    rows.value = unwrapList(await listUnits())
  } finally {
    loading.value = false
  }
}

function openCreate() {
  isEdit.value = false
  Object.assign(form, {
    id: '',
    unitCode: '',
    unitName: '',
    precision: 2,
    remark: '',
  })
  dialogVisible.value = true
}

function openEdit(row: MdmUnit) {
  isEdit.value = true
  Object.assign(form, {
    id: row.id,
    unitCode: row.unitCode,
    unitName: row.unitName,
    precision: row.precision ?? 2,
    remark: row.remark || '',
  })
  dialogVisible.value = true
}

async function save() {
  if (!form.unitCode.trim() || !form.unitName.trim()) {
    ElMessage.warning('请填写单位编码与单位名称')
    return
  }
  saving.value = true
  try {
    const payload = {
      unitCode: form.unitCode.trim(),
      unitName: form.unitName.trim(),
      precision: Number(form.precision),
      remark: form.remark.trim(),
    }
    if (isEdit.value) {
      await updateUnit(form.id, payload)
      ElMessage.success('单位已更新')
    } else {
      await createUnit(payload)
      ElMessage.success('单位已创建')
    }
    dialogVisible.value = false
    await load()
  } finally {
    saving.value = false
  }
}

async function handleDelete(row: MdmUnit) {
  await ElMessageBox.confirm(`确认删除计量单位「${row.unitName}」？`, '删除确认', {
    type: 'warning',
  })
  await deleteUnit(row.id)
  ElMessage.success('已删除')
  await load()
}

async function handleExport() {
  exporting.value = true
  try {
    const res = await exportProvider('mdm.unit', { keyword: keyword.value || undefined })
    if (res.async) ElMessage.info('导出任务已提交，完成后可在「附件管理」下载')
  } finally {
    exporting.value = false
  }
}

onMounted(load)
</script>

<template>
  <div class="p-4">
    <el-card shadow="never">
      <div class="mb-4 flex flex-wrap items-center justify-between gap-3">
        <div class="flex items-center gap-2">
          <el-input
            v-model="keyword"
            placeholder="搜索单位编码 / 名称"
            clearable
            style="width: 240px"
          />
          <el-button @click="load">刷新</el-button>
        </div>
        <div class="flex items-center gap-2">
          <el-button v-perm="'mdm:unit:add'" type="primary" @click="openCreate">新增单位</el-button>
          <el-button v-perm="'mdm:unit:import'" @click="importVisible = true">导入</el-button>
          <el-button v-perm="'mdm:unit:export'" :loading="exporting" @click="handleExport">
            导出
          </el-button>
        </div>
      </div>

      <el-table v-loading="loading" :data="filtered" border stripe size="small">
        <el-table-column prop="unitCode" label="单位编码" width="160" />
        <el-table-column prop="unitName" label="单位名称" width="180" />
        <el-table-column prop="precision" label="小数精度" width="110" align="center">
          <template #default="{ row }">
            <el-tag size="small" type="info">{{ row.precision }} 位</el-tag>
          </template>
        </el-table-column>
        <el-table-column prop="remark" label="备注" min-width="220" show-overflow-tooltip />
        <el-table-column label="操作" width="140" fixed="right" align="center">
          <template #default="{ row }">
            <el-button v-perm="'mdm:unit:edit'" link type="primary" @click="openEdit(row)">
              编辑
            </el-button>
            <el-button v-perm="'mdm:unit:remove'" link type="danger" @click="handleDelete(row)">
              删除
            </el-button>
          </template>
        </el-table-column>
      </el-table>
    </el-card>

    <el-dialog v-model="dialogVisible" :title="isEdit ? '编辑计量单位' : '新增计量单位'" width="460px">
      <el-form label-width="90px" size="small">
        <el-form-item label="单位编码" required>
          <el-input v-model="form.unitCode" :disabled="isEdit" placeholder="如 PCS / KG / M" />
        </el-form-item>
        <el-form-item label="单位名称" required>
          <el-input v-model="form.unitName" placeholder="如 个 / 千克 / 米" />
        </el-form-item>
        <el-form-item label="小数精度" required>
          <el-input-number v-model="form.precision" :min="0" :max="6" />
          <span class="ml-2 text-xs text-gray-400">数量截位存储精度（0~6 位）</span>
        </el-form-item>
        <el-form-item label="备注">
          <el-input v-model="form.remark" type="textarea" :rows="2" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="dialogVisible = false">取消</el-button>
        <el-button type="primary" :loading="saving" @click="save">保存</el-button>
      </template>
    </el-dialog>

    <ImpExpDialog
      v-model="importVisible"
      provider-key="mdm.unit"
      title="导入计量单位"
      @imported="load"
    />
  </div>
</template>
