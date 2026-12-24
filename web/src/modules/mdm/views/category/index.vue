<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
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
} from '@/modules/mdm/api'

const { t } = useI18n()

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
    ElMessage.warning(t('mdm.category.requiredMsg'))
    return
  }
  if (isEdit.value && form.parentId === form.id) {
    ElMessage.warning(t('mdm.category.selfParentMsg'))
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
      ElMessage.success(t('mdm.category.updated'))
    } else {
      await createCategory(payload)
      ElMessage.success(t('mdm.category.created'))
    }
    dialogVisible.value = false
    await load()
  } finally {
    saving.value = false
  }
}

async function handleDelete(row: MdmCategory) {
  await ElMessageBox.confirm(t('mdm.category.deleteConfirm', { name: row.catName }), t('mdm.common.deleteConfirmTitle'), {
    type: 'warning',
  })
  await deleteCategory(row.id)
  ElMessage.success(t('mdm.common.deleted'))
  await load()
}

async function handleExport() {
  exporting.value = true
  try {
    const res = await exportProvider('mdm.category', { keyword: keyword.value || undefined })
    if (res.async) ElMessage.info(t('mdm.common.exportSubmitted'))
  } finally {
    exporting.value = false
  }
}

const listColumnDefs: ColumnDef[] = [
  { key: 'catCode', get label() { return t('mdm.category.code') }, locked: true },
  { key: 'catName', get label() { return t('mdm.category.name') } },
  { key: 'sort', get label() { return t('mdm.category.sort') } },
  { key: 'remark', get label() { return t('mdm.common.remark') } },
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
        <el-form-item :label="t('mdm.common.keyword')">
          <el-input
            v-model="keyword"
            :placeholder="t('mdm.category.keywordPlaceholder')"
            clearable
            style="width: 220px"
            @keyup.enter="load"
          />
        </el-form-item>
        <el-form-item>
          <el-button type="primary" :icon="Search" @click="load">{{ t('mdm.common.search') }}</el-button>
          <el-button :icon="Refresh" @click="resetSearch">{{ t('mdm.common.reset') }}</el-button>
        </el-form-item>
      </el-form>
    </template>

    <template #toolbar>
      <el-button v-perm="'mdm:category:add'" type="primary" :icon="Plus" @click="openCreate(null)">
        {{ t('mdm.category.add') }}
      </el-button>
      <el-button v-perm="'mdm:category:import'" :icon="Upload" @click="importVisible = true">
        {{ t('mdm.common.import') }}
      </el-button>
      <el-button
        v-perm="'mdm:category:export'"
        :icon="Download"
        :loading="exporting"
        @click="handleExport"
      >
        {{ t('mdm.common.export') }}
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
      <el-table-column v-if="isListColVisible('catCode')" prop="catCode" :label="t('mdm.category.code')" width="200" />
      <el-table-column
        v-if="isListColVisible('catName')"
        prop="catName"
        :label="t('mdm.category.name')"
        min-width="220"
        show-overflow-tooltip
      />
      <el-table-column v-if="isListColVisible('sort')" prop="sort" :label="t('mdm.category.sort')" width="90" align="center" />
      <el-table-column
        v-if="isListColVisible('remark')"
        prop="remark"
        :label="t('mdm.common.remark')"
        min-width="200"
        show-overflow-tooltip
      />
      <el-table-column :label="t('mdm.common.actions')" width="180" fixed="right">
        <template #default="{ row }">
          <div class="erp-row-actions">
            <el-button v-perm="'mdm:category:add'" link type="primary" @click="openCreate(row.id)">
              {{ t('mdm.category.addChild') }}
            </el-button>
            <el-button v-perm="'mdm:category:edit'" link type="primary" @click="openEdit(row)">
              {{ t('mdm.common.edit') }}
            </el-button>
            <el-button v-perm="'mdm:category:remove'" link type="danger" @click="handleDelete(row)">
              {{ t('mdm.common.delete') }}
            </el-button>
          </div>
        </template>
      </el-table-column>
    </el-table>

    <template #extra>
      <el-dialog v-model="dialogVisible" :title="isEdit ? t('mdm.category.editTitle') : t('mdm.category.createTitle')" width="500px">
      <el-form label-width="90px" size="small">
        <el-form-item :label="t('mdm.category.parent')">
          <el-tree-select
            v-model="form.parentId"
            :data="treeData"
            :props="{ value: 'id', label: 'catName', children: 'children' }"
            check-strictly
            clearable
            :placeholder="t('mdm.category.parentPlaceholder')"
            style="width: 100%"
          />
        </el-form-item>
        <el-form-item :label="t('mdm.category.code')" required>
          <el-input v-model="form.catCode" :disabled="isEdit" :placeholder="t('mdm.category.codePlaceholder')" />
        </el-form-item>
        <el-form-item :label="t('mdm.category.name')" required>
          <el-input v-model="form.catName" :placeholder="t('mdm.category.namePlaceholder')" />
        </el-form-item>
        <el-form-item :label="t('mdm.category.sort')">
          <el-input-number v-model="form.sort" :min="0" :max="9999" />
        </el-form-item>
        <el-form-item :label="t('mdm.common.remark')">
          <el-input v-model="form.remark" type="textarea" :rows="2" />
        </el-form-item>
      </el-form>
      <template #footer>
        <el-button @click="dialogVisible = false">{{ t('mdm.common.cancel') }}</el-button>
        <el-button type="primary" :loading="saving" @click="save">{{ t('mdm.common.save') }}</el-button>
      </template>
    </el-dialog>

      <ImpExpDialog
        v-model="importVisible"
        provider-key="mdm.category"
        :title="t('mdm.category.importTitle')"
        @imported="load"
      />
    </template>
  </ListPageLayout>
</template>
