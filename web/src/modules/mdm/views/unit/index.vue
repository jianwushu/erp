<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { Download, Plus, Refresh, Search, Upload } from '@element-plus/icons-vue'
import { ImpExpDialog, ListPageLayout, useColumnConfig, type ColumnDef } from '@/erp-kit'
import { exportProvider } from '@/modules/platform/api'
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

const listColumnDefs: ColumnDef[] = [
  { key: 'unitCode', label: '单位编码', locked: true },
  { key: 'unitName', label: '单位名称' },
  { key: 'precision', label: '小数精度' },
  { key: 'remark', label: '备注' },
]

const {
  visibleKeys: listVisibleKeys,
  isVisible: isListColVisible,
  resetColumns: resetListColumns,
} = useColumnConfig('mdm.unit.list', listColumnDefs)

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
            placeholder="单位编码 / 名称"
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
      <el-button v-perm="'mdm:unit:add'" type="primary" :icon="Plus" @click="openCreate">
        新增单位
      </el-button>
      <el-button v-perm="'mdm:unit:import'" :icon="Upload" @click="importVisible = true">
        导入
      </el-button>
      <el-button
        v-perm="'mdm:unit:export'"
        :icon="Download"
        :loading="exporting"
        @click="handleExport"
      >
        导出
      </el-button>
    </template>

    <el-table v-loading="loading" :data="filtered" height="100%" border stripe>
      <el-table-column v-if="isListColVisible('unitCode')" prop="unitCode" label="单位编码" width="160" />
      <el-table-column
        v-if="isListColVisible('unitName')"
        prop="unitName"
        label="单位名称"
        min-width="180"
        show-overflow-tooltip
      />
      <el-table-column
        v-if="isListColVisible('precision')"
        prop="precision"
        label="小数精度"
        width="110"
        align="center"
      >
        <template #default="{ row }">
          <el-tag size="small" type="info">{{ row.precision }} 位</el-tag>
        </template>
      </el-table-column>
      <el-table-column
        v-if="isListColVisible('remark')"
        prop="remark"
        label="备注"
        min-width="220"
        show-overflow-tooltip
      />
      <el-table-column label="操作" width="120" fixed="right">
        <template #default="{ row }">
          <div class="erp-row-actions">
            <el-button v-perm="'mdm:unit:edit'" link type="primary" @click="openEdit(row)">
              编辑
            </el-button>
            <el-button v-perm="'mdm:unit:remove'" link type="danger" @click="handleDelete(row)">
              删除
            </el-button>
          </div>
        </template>
      </el-table-column>
    </el-table>

    <template #extra>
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
    </template>
  </ListPageLayout>
</template>
