<script setup lang="ts">
import { onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { Plus, ArrowDown, ArrowUp } from '@element-plus/icons-vue'
import { useI18n } from 'vue-i18n'
import DictTag from '@/kernel/components/DictTag.vue'
import type { MenuNode } from '@/kernel/stores/auth'
import { ListPageLayout, useColumnConfig, type ColumnDef } from '@/erp-kit'
import { createMenu, deleteMenu, listMenus, updateMenu } from '@/modules/system/api'

const { t } = useI18n()
const loading = ref(false)
const tree = ref<MenuNode[]>([])
const expanded = ref(false)
const expandVersion = ref(0)
const dialogVisible = ref(false)

function toggleExpandAll() {
  expanded.value = !expanded.value
  expandVersion.value += 1
}
const editingId = ref('')
const saving = ref(false)

const form = reactive({
  parentId: null as string | null,
  menuType: 'M' as 'D' | 'M' | 'B',
  name: '',
  i18nKey: '',
  path: '',
  component: '',
  perms: '',
  icon: '',
  sort: 0,
  visible: true,
  status: 1,
})

const listColumnDefs: ColumnDef[] = [
  { key: 'name', label: t('system.menu.name'), locked: true },
  { key: 'menuType', label: t('system.menu.type') },
  { key: 'module', label: t('system.menu.module') },
  { key: 'path', label: t('system.menu.path') },
  { key: 'component', label: t('system.menu.component') },
  { key: 'perms', label: t('system.menu.perms') },
  { key: 'sort', label: t('common.sort') },
  { key: 'status', label: t('common.status') },
]

const {
  visibleKeys: listVisibleKeys,
  isVisible: isColVisible,
  resetColumns: resetListColumns,
} = useColumnConfig('system.menu.list', listColumnDefs)

async function load() {
  loading.value = true
  try {
    tree.value = (await listMenus()) || []
  } finally {
    loading.value = false
  }
}

function openCreate(parentId: string | null = null) {
  editingId.value = ''
  Object.assign(form, {
    parentId, menuType: parentId ? 'M' : 'D', name: '', i18nKey: '', path: '', component: '',
    perms: '', icon: '', sort: 0, visible: true, status: 1,
  })
  dialogVisible.value = true
}

function openEdit(row: MenuNode) {
  editingId.value = row.id
  Object.assign(form, {
    parentId: row.parentId || null,
    menuType: row.menuType,
    name: row.name,
    i18nKey: row.i18nKey || '',
    path: row.path,
    component: row.component,
    perms: row.perms,
    icon: row.icon,
    sort: row.sort,
    visible: row.visible,
    status: row.status,
  })
  dialogVisible.value = true
}

async function submit() {
  saving.value = true
  try {
    if (editingId.value) {
      await updateMenu(editingId.value, form)
      ElMessage.success(t('system.menu.updated'))
    } else {
      await createMenu(form)
      ElMessage.success(t('system.menu.created'))
    }
    dialogVisible.value = false
    await load()
  } finally {
    saving.value = false
  }
}

async function onDelete(row: MenuNode) {
  try {
    await ElMessageBox.confirm(t('system.menu.deleteConfirm', { name: row.name }), t('common.confirmTitle'), { type: 'warning' })
  } catch {
    return
  }
  await deleteMenu(row.id)
  ElMessage.success(t('common.deleted'))
  await load()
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
    <template #toolbar>
      <el-button v-perm="'system:menu:add'" type="primary" :icon="Plus" @click="openCreate(null)">{{ t('system.menu.addMenu') }}</el-button>
      <el-button :icon="expanded ? ArrowUp : ArrowDown" @click="toggleExpandAll">
        {{ expanded ? t('system.menu.collapseAll') : t('system.menu.expandAll') }}
      </el-button>
    </template>

    <el-table :key="expandVersion" :data="tree" v-loading="loading" height="100%" row-key="id" :default-expand-all="expanded" border>
      <el-table-column v-if="isColVisible('name')" prop="name" :label="t('system.menu.name')" min-width="180" show-overflow-tooltip />
      <el-table-column v-if="isColVisible('menuType')" prop="menuType" :label="t('system.menu.type')" width="100">
        <template #default="{ row }">
          <el-tag size="small" :type="row.menuType === 'D' ? 'warning' : row.menuType === 'M' ? 'primary' : 'info'">
            {{ row.menuType === 'D' ? t('system.menu.typeDir') : row.menuType === 'M' ? t('system.menu.typeMenu') : t('system.menu.typeButton') }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column v-if="isColVisible('module')" prop="module" :label="t('system.menu.module')" width="100" />
      <el-table-column v-if="isColVisible('path')" prop="path" :label="t('system.menu.path')" min-width="140" show-overflow-tooltip />
      <el-table-column v-if="isColVisible('component')" prop="component" :label="t('system.menu.component')" min-width="160" show-overflow-tooltip />
      <el-table-column v-if="isColVisible('perms')" prop="perms" :label="t('system.menu.perms')" min-width="170" show-overflow-tooltip />
      <el-table-column v-if="isColVisible('sort')" prop="sort" :label="t('common.sort')" width="75" />
      <el-table-column v-if="isColVisible('status')" :label="t('common.status')" width="95">
        <template #default="{ row }"><DictTag code="sys_common_status" :value="row.status" /></template>
      </el-table-column>
      <el-table-column :label="t('common.actions')" width="200" fixed="right">
        <template #default="{ row }">
          <div class="erp-row-actions">
            <el-button v-perm="'system:menu:add'" link type="primary" @click="openCreate(row.id)">{{ t('system.menu.addChild') }}</el-button>
            <el-button v-perm="'system:menu:edit'" link type="primary" @click="openEdit(row)">{{ t('common.edit') }}</el-button>
            <el-button v-perm="'system:menu:remove'" link type="danger" @click="onDelete(row)">{{ t('common.delete') }}</el-button>
          </div>
        </template>
      </el-table-column>
    </el-table>

    <template #extra>
      <el-dialog v-model="dialogVisible" :title="editingId ? t('system.menu.editMenu') : t('system.menu.addMenu')" width="560px">
        <el-form :model="form" label-width="120px">
          <el-form-item :label="t('system.menu.parentMenu')">
            <el-tree-select
              v-model="form.parentId"
              :data="tree"
              :props="{ label: 'name', value: 'id', children: 'children' }"
              check-strictly
              clearable
              class="w-full"
            />
          </el-form-item>
          <el-form-item :label="t('system.menu.type')">
            <el-radio-group v-model="form.menuType">
              <el-radio value="D">{{ t('system.menu.typeDir') }}</el-radio>
              <el-radio value="M">{{ t('system.menu.typeMenu') }}</el-radio>
              <el-radio value="B">{{ t('system.menu.typeButton') }}</el-radio>
            </el-radio-group>
          </el-form-item>
          <el-form-item :label="t('system.menu.name')" required><el-input v-model="form.name" /></el-form-item>
          <el-form-item v-if="form.menuType !== 'B'" :label="t('system.menu.i18nKey')">
            <el-input v-model="form.i18nKey" :placeholder="t('system.menu.i18nKeyPlaceholder')" />
          </el-form-item>
          <el-form-item v-if="form.menuType !== 'B'" :label="t('system.menu.path')"><el-input v-model="form.path" /></el-form-item>
          <el-form-item v-if="form.menuType === 'M'" :label="t('system.menu.component')">
            <el-input v-model="form.component" :placeholder="t('system.menu.componentPlaceholder')" />
          </el-form-item>
          <el-form-item :label="t('system.menu.perms')">
            <el-input v-model="form.perms" :placeholder="t('system.menu.permsPlaceholder')" />
          </el-form-item>
          <el-form-item v-if="form.menuType !== 'B'" :label="t('system.menu.icon')">
            <el-input v-model="form.icon" :placeholder="t('system.menu.iconPlaceholder')" />
          </el-form-item>
          <el-form-item :label="t('common.sort')"><el-input-number v-model="form.sort" :min="0" /></el-form-item>
          <el-form-item :label="t('common.status')">
            <el-radio-group v-model="form.status">
              <el-radio :value="1">{{ t('common.enabled') }}</el-radio>
              <el-radio :value="0">{{ t('common.disabled') }}</el-radio>
            </el-radio-group>
          </el-form-item>
        </el-form>
        <template #footer>
          <el-button @click="dialogVisible = false">{{ t('common.cancel') }}</el-button>
          <el-button type="primary" :loading="saving" @click="submit">{{ t('common.save') }}</el-button>
        </template>
      </el-dialog>
    </template>
  </ListPageLayout>
</template>
