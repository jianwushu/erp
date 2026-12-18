<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { Download, Plus, Refresh, Search, Upload } from '@element-plus/icons-vue'
import { ImpExpDialog, ListPageLayout, useColumnConfig, type ColumnDef } from '@/erp-kit'
import { exportProvider } from '@/modules/platform/api'
import {
  createCategory,
  deleteCategory,
  listCategories,
  unwrapList,
  updateCategory,
  type MdmCategory,
} from '../../api'

const loading = ref(false)
const keyword = ref('')
const rawList = ref<MdmCategory[]>([])
const importVisible = ref(false)
const exporting = ref(false)

const dialogVisible = ref(false)
const saving = ref(false)
const isEdit = ref(false)
const form = reactive({
  id: '',
  catCode: '',
  catName: '',
  parentId: '' as string | null,
  sort: 0,
  remark: '',
})

function buildTree(flat: MdmCategory[]): MdmCategory[] {
  // 若后端已返回树结构则直接使用
  if (flat.some((item) => item.children && item.children.length > 0)) {
    return flat
  }
  const map = new Map<string, MdmCategory>()
  const roots: MdmCategory[] = []
  for (const item of flat) {
    map.set(item.id, { ...item, children: [] })
  }
  for (const node of map.values()) {
    if (node.parentId && map.has(node.parentId)) {
      map.get(node.parentId)!.children!.push(node)
    } else {
      roots.push(node)
    }
  }
  const sortNodes = (nodes: MdmCategory[]) => {
    nodes.sort((a, b) => (a.sort ?? 0) - (b.sort ?? 0) || a.catCode.localeCompare(b.catCode))
    nodes.forEach((n) => n.children && sortNodes(n.children))
  }
  sortNodes(roots)
  return roots
}

const treeData = computed(() => {
  const tree = buildTree(rawList.value)
  const kw = keyword.value.trim().toLowerCase()
  if (!kw) return tree
  const filterNodes = (nodes: MdmCategory[]): MdmCategory[] => {
    const out: MdmCategory[] = []
    for (const n of nodes) {
      const children = n.children ? filterNodes(n.children) : []
      const hit =
        n.catCode.toLowerCase().includes(kw) || n.catName.toLowerCase().includes(kw)
      if (hit || children.length > 0) {
        out.push({ ...n, children })
      }
    }
    return out
  }
  return filterNodes(tree)
})

async function load() {
  loading.value = true
  try {
    const res = await listCategories()
    rawList.value = unwrapList(res)
  } finally {
    loading.value = false
  }
}

function openCreate(parentId: string | null = null) {
  isEdit.value = false
  Object.assign(form, {
    id: '',
    catCode: '',
    catName: '',
    parentId,
    sort: 0,
    remark: '',
  })
  dialogVisible.value = true
}

function openEdit(row: MdmCategory) {
  isEdit.value = true
  Object.assign(form, {
    id: row.id,
    catCode: row.catCode,
    catName: row.catName,
    parentId: row.parentId || null,
    sort: row.sort ?? 0,
    remark: row.remark || '',
  })
  dialogVisible.value = true
}

async function save() {
  if (!form.catCode.trim() || !form.catName.trim()) {
    ElMessage.warning('请填写分类编码与分类名称')
    return
  }
  if (isEdit.value && form.parentId === form.id) {
    ElMessage.warning('上级分类不能选择自身')
    return
  }
  saving.value = true
  try {
    const payload = {
      catCode: form.catCode.trim(),
      catName: form.catName.trim(),
      parentId: form.parentId || null,
      sort: Number(form.sort) || 0,
      remark: form.remark.trim(),
    }
    if (isEdit.value) {
      await updateCategory(form.id, payload)
      ElMessage.success('分类已更新')
    } else {
      await createCategory(payload)
      ElMessage.success('分类已创建')
    }
    dialogVisible.value = false
    await load()
  } finally {
    saving.value = false
  }
}

async function handleDelete(row: MdmCategory) {
  await ElMessageBox.confirm(`确认删除分类「${row.catName}」？`, '删除确认', {
    type: 'warning',
  })
  await deleteCategory(row.id)
  ElMessage.success('已删除')
  await load()
}

async function handleExport() {
  exporting.value = true
  try {
    const res = await exportProvider('mdm.category', { keyword: keyword.value || undefined })
    if (res.async) ElMessage.info('导出任务已提交，完成后可在「附件管理」下载')
  } finally {
    exporting.value = false
  }
}

const listColumnDefs: ColumnDef[] = [
  { key: 'catCode', label: '分类编码', locked: true },
  { key: 'catName', label: '分类名称' },
  { key: 'sort', label: '排序' },
  { key: 'remark', label: '备注' },
]

const {
  visibleKeys: listVisibleKeys,
  isVisible: isListColVisible,
  resetColumns: resetListColumns,
} = useColumnConfig('mdm.category.list', listColumnDefs)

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
            placeholder="分类编码 / 名称"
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
      <el-button v-perm="'mdm:category:add'" type="primary" :icon="Plus" @click="openCreate(null)">
        新增分类
      </el-button>
      <el-button v-perm="'mdm:category:import'" :icon="Upload" @click="importVisible = true">
        导入
      </el-button>
      <el-button
        v-perm="'mdm:category:export'"
        :icon="Download"
        :loading="exporting"
        @click="handleExport"
      >
        导出
      </el-button>
    </template>

    <el-table
      v-loading="loading"
      :data="treeData"
      height="100%"
      row-key="id"
      default-expand-all
      border
      stripe
      :tree-props="{ children: 'children' }"
    >
      <el-table-column v-if="isListColVisible('catCode')" prop="catCode" label="分类编码" width="200" />
      <el-table-column
        v-if="isListColVisible('catName')"
        prop="catName"
        label="分类名称"
        min-width="220"
        show-overflow-tooltip
      />
      <el-table-column v-if="isListColVisible('sort')" prop="sort" label="排序" width="90" align="center" />
      <el-table-column
        v-if="isListColVisible('remark')"
        prop="remark"
        label="备注"
        min-width="200"
        show-overflow-tooltip
      />
      <el-table-column label="操作" width="180" fixed="right">
        <template #default="{ row }">
          <div class="erp-row-actions">
            <el-button v-perm="'mdm:category:add'" link type="primary" @click="openCreate(row.id)">
              新增下级
            </el-button>
            <el-button v-perm="'mdm:category:edit'" link type="primary" @click="openEdit(row)">
              编辑
            </el-button>
            <el-button v-perm="'mdm:category:remove'" link type="danger" @click="handleDelete(row)">
              删除
            </el-button>
          </div>
        </template>
      </el-table-column>
    </el-table>

    <template #extra>
      <el-dialog v-model="dialogVisible" :title="isEdit ? '编辑物料分类' : '新增物料分类'" width="500px">
      <el-form label-width="90px" size="small">
        <el-form-item label="上级分类">
          <el-tree-select
            v-model="form.parentId"
            :data="treeData"
            :props="{ value: 'id', label: 'catName', children: 'children' }"
            check-strictly
            clearable
            placeholder="顶级分类（留空）"
            style="width: 100%"
          />
        </el-form-item>
        <el-form-item label="分类编码" required>
          <el-input v-model="form.catCode" :disabled="isEdit" placeholder="如 CAT-RAW" />
        </el-form-item>
        <el-form-item label="分类名称" required>
          <el-input v-model="form.catName" placeholder="如 原材料" />
        </el-form-item>
        <el-form-item label="排序">
          <el-input-number v-model="form.sort" :min="0" :max="9999" />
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
        provider-key="mdm.category"
        title="导入物料分类"
        @imported="load"
      />
    </template>
  </ListPageLayout>
</template>
