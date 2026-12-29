<script setup lang="ts">
import { computed, nextTick, onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import { Expand, Fold, Plus } from '@element-plus/icons-vue'
import { useI18n } from 'vue-i18n'
import DictTag from '@/kernel/components/DictTag.vue'
import type { MenuNode } from '@/kernel/stores/auth'
import { AuditColumns, ListPageLayout, sortNumeric, useColumnConfig, type ColumnDef } from '@/kit'
import { createMenu, deleteMenu, listMenus, updateMenu } from '../../api/menu'

const { t } = useI18n()
const loading = ref(false)
const tree = ref<MenuNode[]>([])
const tableRef = ref<any>(null)
const dialogVisible = ref(false)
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

const listColumnDefs = computed<ColumnDef[]>(() => ([
  { key: 'name', label: t('system.menu.name'), locked: true },
  { key: 'menuType', label: t('system.menu.type') },
  { key: 'module', label: t('system.menu.module') },
  { key: 'path', label: t('system.menu.path') },
  { key: 'component', label: t('system.menu.component') },
  { key: 'perms', label: t('system.menu.perms') },
  { key: 'sort', label: t('common.sort') },
  { key: 'status', label: t('common.status') },
  { key: 'createdBy', label: t('common.createdBy'), defaultVisible: false },
  { key: 'createdAt', label: t('common.createdAt'), defaultVisible: false },
  { key: 'updatedBy', label: t('common.updatedBy'), defaultVisible: false },
  { key: 'updatedAt', label: t('common.updatedAt'), defaultVisible: false },
]))

const {
  visibleKeys: listVisibleKeys,
  isVisible: isColVisible,
  resetColumns: resetListColumns,
} = useColumnConfig('system.menu.list', listColumnDefs)

// ---------- 树形展开 / 收起状态 ----------
// 首次加载默认折叠（避免菜单与按钮权限节点过多时一次性渲染全部行导致卡顿）；
// 展开状态由 expandedKeys 自行维护，刷新数据（新增/编辑/删除）后重新套用，
// 避免更新菜单后已展开节点被重置。
const expandedKeys = ref<Set<string>>(new Set())

function collectExpandableRows(nodes: MenuNode[], out: MenuNode[] = []) {
  for (const n of nodes) {
    if (n.children && n.children.length > 0) {
      out.push(n)
      collectExpandableRows(n.children, out)
    }
  }
  return out
}

const expandableRows = computed(() => collectExpandableRows(tree.value))

const allExpanded = computed(
  () =>
    expandableRows.value.length > 0 &&
    expandableRows.value.every((row) => expandedKeys.value.has(row.id)),
)

function setExpanded(id: string, expanded: boolean) {
  const next = new Set(expandedKeys.value)
  if (expanded) next.add(id)
  else next.delete(id)
  expandedKeys.value = next
}

async function applyExpansion() {
  if (expandedKeys.value.size === 0) return
  await nextTick()
  const table = tableRef.value
  if (!table) return
  for (const row of collectExpandableRows(tree.value)) {
    if (expandedKeys.value.has(row.id)) {
      table.toggleRowExpansion(row, true)
    }
  }
}

function onExpandChange(row: MenuNode, expanded: boolean | MenuNode[]) {
  // 树形表格的 expand-change 第二参数为 boolean，普通展开行则为数组
  if (typeof expanded !== 'boolean') return
  setExpanded(row.id, expanded)
}

function toggleExpandAll() {
  const expand = !allExpanded.value
  const next = new Set(expandedKeys.value)
  for (const row of expandableRows.value) {
    if (expand) next.add(row.id)
    else next.delete(row.id)
  }
  expandedKeys.value = next
  const table = tableRef.value
  if (!table) return
  for (const row of expandableRows.value) {
    table.toggleRowExpansion(row, expand)
  }
}

async function load() {
  loading.value = true
  try {
    tree.value = (await listMenus()) || []
    await applyExpansion()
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
    if (form.parentId) {
      // 新增子菜单或移动父级后，确保目标父节点处于展开状态
      const next = new Set(expandedKeys.value)
      next.add(form.parentId)
      expandedKeys.value = next
    }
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
  const next = new Set(expandedKeys.value)
  next.delete(row.id)
  expandedKeys.value = next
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
      <el-button :icon="allExpanded ? Fold : Expand" :disabled="expandableRows.length === 0" @click="toggleExpandAll">
        {{ allExpanded ? t('system.menu.collapseAll') : t('system.menu.expandAll') }}
      </el-button>
    </template>

    <el-table
      ref="tableRef"
      :data="tree"
      v-loading="loading"
      height="100%"
      row-key="id"
      border
      @expand-change="onExpandChange"
    >
      <el-table-column v-if="isColVisible('name')" prop="name" :label="t('system.menu.name')" min-width="180" show-overflow-tooltip sortable />
      <el-table-column v-if="isColVisible('menuType')" prop="menuType" :label="t('system.menu.type')" width="100" sortable>
        <template #default="{ row }">
          <el-tag size="small" :type="row.menuType === 'D' ? 'warning' : row.menuType === 'M' ? 'primary' : 'info'">
            {{ row.menuType === 'D' ? t('system.menu.typeDir') : row.menuType === 'M' ? t('system.menu.typeMenu') : t('system.menu.typeButton') }}
          </el-tag>
        </template>
      </el-table-column>
      <el-table-column v-if="isColVisible('module')" prop="module" :label="t('system.menu.module')" width="100" sortable />
      <el-table-column v-if="isColVisible('path')" prop="path" :label="t('system.menu.path')" min-width="140" show-overflow-tooltip sortable />
      <el-table-column v-if="isColVisible('component')" prop="component" :label="t('system.menu.component')" min-width="160" show-overflow-tooltip sortable />
      <el-table-column v-if="isColVisible('perms')" prop="perms" :label="t('system.menu.perms')" min-width="170" show-overflow-tooltip sortable />
      <el-table-column v-if="isColVisible('sort')" prop="sort" :label="t('common.sort')" width="75" sortable :sort-method="sortNumeric('sort')" />
      <el-table-column v-if="isColVisible('status')" prop="status" :label="t('common.status')" width="95" sortable>
        <template #default="{ row }"><DictTag code="sys_common_status" :value="row.status" /></template>
      </el-table-column>
      <AuditColumns :is-visible="isColVisible" />
      <el-table-column :label="t('common.actions')" width="200" fixed="right">
        <template #default="{ row }">
          <div class="ba-row-actions">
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
